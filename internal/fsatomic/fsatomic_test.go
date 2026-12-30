package fsatomic

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%q): %v", dir, err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".mdui-tmp-") {
			t.Fatalf("unexpected leftover temp file in %q: %s", dir, e.Name())
		}
	}
}

func TestOSAtomicStore_RoundTripAndModePreservation(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store := NewOSAtomicStore(500*time.Millisecond, 50*time.Millisecond)
	ctx := context.Background()

	target := filepath.Join(dir, "note.md")
	canon, err := store.Canonicalize(target)
	if err != nil {
		t.Fatalf("Canonicalize: %v", err)
	}

	// Reading non-existent file returns ErrNotFound.
	if _, _, err := store.Read(ctx, canon); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	initial := []byte("# Xin chào 👨‍👩‍👧‍👦\r\nLine 2\r\n")
	receipt1, err := store.WriteAtomic(ctx, canon, initial)
	if err != nil {
		t.Fatalf("WriteAtomic initial: %v", err)
	}
	if receipt1.CanonicalPath != canon {
		t.Fatalf("receipt CanonicalPath = %q, want %q", receipt1.CanonicalPath, canon)
	}
	if receipt1.SHA256 != sha256Hex(initial) {
		t.Fatalf("receipt SHA256 = %q, want %q", receipt1.SHA256, sha256Hex(initial))
	}
	if receipt1.Size != int64(len(initial)) {
		t.Fatalf("receipt Size = %d, want %d", receipt1.Size, len(initial))
	}
	assertNoTempFiles(t, dir)

	// Set restrictive permissions on Unix and verify they are preserved across atomic overwrite.
	if runtime.GOOS != "windows" {
		if err := os.Chmod(canon, 0600); err != nil {
			t.Fatalf("Chmod: %v", err)
		}
	}

	updated := []byte("# Updated content\nSecond line\n")
	receipt2, err := store.WriteAtomic(ctx, canon, updated)
	if err != nil {
		t.Fatalf("WriteAtomic updated: %v", err)
	}
	if receipt2.SHA256 != sha256Hex(updated) {
		t.Fatalf("receipt2 SHA256 mismatch")
	}
	assertNoTempFiles(t, dir)

	got, readReceipt, err := store.Read(ctx, canon)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !bytes.Equal(got, updated) {
		t.Fatalf("Read bytes = %q, want %q", got, updated)
	}
	if readReceipt.SHA256 != receipt2.SHA256 {
		t.Fatalf("Read SHA256 = %q, want %q", readReceipt.SHA256, receipt2.SHA256)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(canon)
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		if info.Mode().Perm() != 0600 {
			t.Fatalf("mode = %o, want 0600", info.Mode().Perm())
		}
	}

	// Failed WriteAtomic (target is a directory) must leave zero temp files.
	subDir := filepath.Join(dir, "subdir")
	if err := os.Mkdir(subDir, 0755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	if _, err := store.WriteAtomic(ctx, subDir, []byte("bad")); err == nil {
		t.Fatalf("expected error writing to directory")
	}
	assertNoTempFiles(t, dir)
}

func TestMemoryAtomicStore_LockRetryAndTimeout(t *testing.T) {
	t.Parallel()

	store := NewMemoryAtomicStore()
	store.SetRetryPolicy(120*time.Millisecond, 5*time.Millisecond)
	ctx := context.Background()

	canon, err := store.Canonicalize(filepath.Join(t.TempDir(), "doc.md"))
	if err != nil {
		t.Fatalf("Canonicalize: %v", err)
	}

	seed := []byte("original-content")
	store.SeedFile(canon, seed)

	// Case 1: 3 transient lock failures then succeed within timeout.
	store.InjectLockFailures(canon, 3)
	next := []byte("updated-after-retry")
	receipt, err := store.WriteAtomic(ctx, canon, next)
	if err != nil {
		t.Fatalf("WriteAtomic after 3 lock retries failed: %v", err)
	}
	if receipt.SHA256 != sha256Hex(next) {
		t.Fatalf("unexpected SHA256: %s", receipt.SHA256)
	}
	if attempts := store.WriteAttempts(canon); attempts != 4 {
		t.Fatalf("WriteAttempts = %d, want 4", attempts)
	}

	// Case 2: Lock persists beyond retryTimeout -> ErrFileLocked and old content intact.
	store.InjectLockFailures(canon, 1000)
	_, err = store.WriteAtomic(ctx, canon, []byte("should-not-overwrite"))
	if !errors.Is(err, ErrFileLocked) {
		t.Fatalf("expected ErrFileLocked, got %v", err)
	}

	got, _, err := store.Read(ctx, canon)
	if err != nil {
		t.Fatalf("Read after failed write: %v", err)
	}
	if !bytes.Equal(got, next) {
		t.Fatalf("content changed on locked error: got %q, want %q", got, next)
	}
}

func TestMemoryAtomicStore_WatcherEventsAndSelfWriteSuppression(t *testing.T) {
	t.Parallel()

	store := NewMemoryAtomicStore()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	canon, err := store.Canonicalize(filepath.Join(t.TempDir(), "board.md"))
	if err != nil {
		t.Fatalf("Canonicalize: %v", err)
	}

	events := make(chan WatchEvent, 8)
	stop, err := store.Watch(ctx, canon, func(ev WatchEvent) {
		events <- ev
	})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	defer stop()

	// Self-write via WriteAtomic must not emit external watch events.
	if _, err := store.WriteAtomic(ctx, canon, []byte("v1")); err != nil {
		t.Fatalf("WriteAtomic: %v", err)
	}

	// External write with identical hash recorded via RecordSavedHash must also be suppressed.
	v2 := []byte("v2-self")
	store.RecordSavedHash(canon, sha256Hex(v2))
	store.SimulateExternalWrite(canon, v2)

	select {
	case ev := <-events:
		t.Fatalf("unexpected watch event on self-write: %+v", ev)
	default:
	}

	// True external write emits WatchModified.
	v3 := []byte("v3-external")
	store.SimulateExternalWrite(canon, v3)
	ev := <-events
	if ev.Kind != WatchModified || ev.DiskSHA256 != sha256Hex(v3) {
		t.Fatalf("unexpected modified event: %+v", ev)
	}

	// External rename emits WatchRenamed.
	renamedPath, _ := store.Canonicalize(filepath.Join(filepath.Dir(canon), "board-renamed.md"))
	store.SimulateExternalRename(canon, renamedPath)
	ev = <-events
	if ev.Kind != WatchRenamed || ev.CanonicalPath != canon {
		t.Fatalf("unexpected rename event: %+v", ev)
	}

	// External delete emits WatchDeleted.
	store.SeedFile(canon, []byte("back"))
	store.SimulateExternalDelete(canon)
	ev = <-events
	if ev.Kind != WatchDeleted || ev.DiskSHA256 != "" {
		t.Fatalf("unexpected delete event: %+v", ev)
	}
}

func TestOSAtomicStore_ExternalAtomicRenameDetected(t *testing.T) {
	dir := t.TempDir()
	store := NewOSAtomicStore(500*time.Millisecond, 60*time.Millisecond)
	ctx := context.Background()

	target := filepath.Join(dir, "doc.md")
	canon, err := store.Canonicalize(target)
	if err != nil {
		t.Fatalf("Canonicalize: %v", err)
	}
	if _, err := store.WriteAtomic(ctx, canon, []byte("initial\n")); err != nil {
		t.Fatalf("WriteAtomic: %v", err)
	}

	events := make(chan WatchEvent, 16)
	stop, err := store.Watch(ctx, canon, func(ev WatchEvent) {
		events <- ev
	})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	defer stop()

	// Give fsnotify a moment to attach before performing external rename.
	time.Sleep(30 * time.Millisecond)

	// Simulate VS Code / Git atomic save: write temp file in same dir, then os.Rename over target.
	extData := []byte("edited by vscode atomic rename\n")
	extTmp := filepath.Join(dir, ".vscode-tmp-123")
	if err := os.WriteFile(extTmp, extData, 0644); err != nil {
		t.Fatalf("WriteFile extTmp: %v", err)
	}
	if err := os.Rename(extTmp, canon); err != nil {
		t.Fatalf("Rename extTmp -> canon: %v", err)
	}

	select {
	case ev := <-events:
		if ev.Kind != WatchModified {
			t.Fatalf("Kind = %q, want %q", ev.Kind, WatchModified)
		}
		if ev.DiskSHA256 != sha256Hex(extData) {
			t.Fatalf("DiskSHA256 = %q, want %q", ev.DiskSHA256, sha256Hex(extData))
		}
		if ev.CanonicalPath != canon {
			t.Fatalf("CanonicalPath = %q, want %q", ev.CanonicalPath, canon)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for WatchModified after external atomic rename")
	}

	// Ensure no duplicate events arrive after debounce settled.
	select {
	case extra := <-events:
		t.Fatalf("unexpected extra event after single atomic rename: %+v", extra)
	case <-time.After(150 * time.Millisecond):
	}
}

func TestOSAtomicStore_DebounceBurstCoalescing(t *testing.T) {
	dir := t.TempDir()
	store := NewOSAtomicStore(500*time.Millisecond, 150*time.Millisecond)
	ctx := context.Background()

	target := filepath.Join(dir, "burst.md")
	canon, err := store.Canonicalize(target)
	if err != nil {
		t.Fatalf("Canonicalize: %v", err)
	}
	if _, err := store.WriteAtomic(ctx, canon, []byte("seed\n")); err != nil {
		t.Fatalf("WriteAtomic: %v", err)
	}

	var mu sync.Mutex
	var received []WatchEvent
	stop, err := store.Watch(ctx, canon, func(ev WatchEvent) {
		mu.Lock()
		received = append(received, ev)
		mu.Unlock()
	})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	defer stop()

	time.Sleep(30 * time.Millisecond)

	var lastPayload []byte
	for i := 0; i < 10; i++ {
		lastPayload = []byte(fmt.Sprintf("burst write #%d\n", i))
		if err := os.WriteFile(canon, lastPayload, 0644); err != nil {
			t.Fatalf("WriteFile burst %d: %v", i, err)
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Wait past debounce + margin.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		count := len(received)
		mu.Unlock()
		if count >= 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Wait an extra debounce window to be sure no second event fires.
	time.Sleep(220 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 {
		t.Fatalf("expected 1 coalesced event, got %d: %+v", len(received), received)
	}
	if received[0].Kind != WatchModified {
		t.Fatalf("Kind = %q, want %q", received[0].Kind, WatchModified)
	}
	if received[0].DiskSHA256 != sha256Hex(lastPayload) {
		t.Fatalf("DiskSHA256 = %q, want %q", received[0].DiskSHA256, sha256Hex(lastPayload))
	}
}

func TestOSAtomicStore_SelfWriteSuppression(t *testing.T) {
	dir := t.TempDir()
	store := NewOSAtomicStore(500*time.Millisecond, 60*time.Millisecond)
	ctx := context.Background()

	target := filepath.Join(dir, "self.md")
	canon, err := store.Canonicalize(target)
	if err != nil {
		t.Fatalf("Canonicalize: %v", err)
	}
	if _, err := store.WriteAtomic(ctx, canon, []byte("initial\n")); err != nil {
		t.Fatalf("WriteAtomic initial: %v", err)
	}

	events := make(chan WatchEvent, 16)
	stop, err := store.Watch(ctx, canon, func(ev WatchEvent) {
		events <- ev
	})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	defer stop()

	time.Sleep(30 * time.Millisecond)

	// Multiple self-writes via WriteAtomic must produce zero conflict/modified events.
	for i := 0; i < 3; i++ {
		if _, err := store.WriteAtomic(ctx, canon, []byte(fmt.Sprintf("self-save-%d\n", i))); err != nil {
			t.Fatalf("WriteAtomic %d: %v", i, err)
		}
		time.Sleep(20 * time.Millisecond)
	}

	select {
	case ev := <-events:
		t.Fatalf("false-positive watch event on self-write: %+v", ev)
	case <-time.After(220 * time.Millisecond):
	}

	// External touch with identical bytes also suppressed via lastSavedSHA256.
	sameBytes := []byte("self-save-2\n")
	if err := os.WriteFile(canon, sameBytes, 0644); err != nil {
		t.Fatalf("WriteFile identical: %v", err)
	}
	select {
	case ev := <-events:
		t.Fatalf("false-positive watch event on identical content write: %+v", ev)
	case <-time.After(200 * time.Millisecond):
	}

	// External write with different bytes MUST fire.
	diffBytes := []byte("external-change\n")
	if err := os.WriteFile(canon, diffBytes, 0644); err != nil {
		t.Fatalf("WriteFile different: %v", err)
	}
	select {
	case ev := <-events:
		if ev.Kind != WatchModified || ev.DiskSHA256 != sha256Hex(diffBytes) {
			t.Fatalf("unexpected event: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for external modification")
	}
}

func TestOSAtomicStore_ExternalDeleteAndRecreate(t *testing.T) {
	dir := t.TempDir()
	store := NewOSAtomicStore(500*time.Millisecond, 60*time.Millisecond)
	ctx := context.Background()

	target := filepath.Join(dir, "delete-me.md")
	canon, err := store.Canonicalize(target)
	if err != nil {
		t.Fatalf("Canonicalize: %v", err)
	}
	content := []byte("stay safe\n")
	if _, err := store.WriteAtomic(ctx, canon, content); err != nil {
		t.Fatalf("WriteAtomic: %v", err)
	}

	events := make(chan WatchEvent, 16)
	stop, err := store.Watch(ctx, canon, func(ev WatchEvent) {
		events <- ev
	})
	if err != nil {
		t.Fatalf("Watch: %v", err)
	}
	defer stop()

	time.Sleep(30 * time.Millisecond)

	if err := os.Remove(canon); err != nil {
		t.Fatalf("Remove: %v", err)
	}

	select {
	case ev := <-events:
		if ev.Kind != WatchDeleted {
			t.Fatalf("Kind = %q, want %q", ev.Kind, WatchDeleted)
		}
		if ev.DiskSHA256 != "" {
			t.Fatalf("DiskSHA256 = %q, want empty", ev.DiskSHA256)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for WatchDeleted")
	}

	// Recreating the file externally with the same bytes should emit WatchModified
	// because WatchDeleted cleared lastSavedSHA256.
	if err := os.WriteFile(canon, content, 0644); err != nil {
		t.Fatalf("WriteFile recreate: %v", err)
	}
	select {
	case ev := <-events:
		if ev.Kind != WatchModified || ev.DiskSHA256 != sha256Hex(content) {
			t.Fatalf("unexpected recreate event: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for WatchModified on recreate")
	}
}

func TestOSAtomicStore_Canonicalize(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	store := NewOSAtomicStore(500*time.Millisecond, 50*time.Millisecond)

	if _, err := store.Canonicalize("   "); err == nil {
		t.Fatalf("expected error on blank path")
	}

	sub := filepath.Join(dir, "MixedCaseDir")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	filePath := filepath.Join(sub, "README.md")
	if err := os.WriteFile(filePath, []byte("hello"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Relative dot-segment path resolves to the exact same canonical path.
	relVariant := filepath.Join(sub, "..", "MixedCaseDir", ".", "README.md")
	c1, err := store.Canonicalize(filePath)
	if err != nil {
		t.Fatalf("Canonicalize(filePath): %v", err)
	}
	c2, err := store.Canonicalize(relVariant)
	if err != nil {
		t.Fatalf("Canonicalize(relVariant): %v", err)
	}
	if c1 != c2 {
		t.Fatalf("canonical mismatch: %q vs %q", c1, c2)
	}

	// Non-existent target under existing dir resolves parent canonically.
	nonExistent := filepath.Join(sub, "..", "MixedCaseDir", "future.md")
	cNew, err := store.Canonicalize(nonExistent)
	if err != nil {
		t.Fatalf("Canonicalize(nonExistent): %v", err)
	}
	if filepath.Dir(cNew) != filepath.Dir(c1) || filepath.Base(cNew) != "future.md" {
		t.Fatalf("unexpected non-existent canonical path: %q (dir of existing=%q)", cNew, filepath.Dir(c1))
	}

	// Windows drive-letter and filename casing normalization.
	if runtime.GOOS == "windows" {
		altCase := strings.ToLower(filePath[:1]) + filePath[1:]
		altCase = strings.ReplaceAll(altCase, "MixedCaseDir", "mixedcasedir")
		altCase = strings.ReplaceAll(altCase, "README.md", "readme.md")
		c3, err := store.Canonicalize(altCase)
		if err != nil {
			t.Fatalf("Canonicalize(altCase): %v", err)
		}
		if c3 != c1 {
			t.Fatalf("Windows casing canonicalization mismatch: got %q, want %q", c3, c1)
		}
	}

	// Symlink canonicalization (if OS permissions allow creating symlinks).
	linkPath := filepath.Join(dir, "link-readme.md")
	if err := os.Symlink(filePath, linkPath); err == nil {
		cLink, err := store.Canonicalize(linkPath)
		if err != nil {
			t.Fatalf("Canonicalize(linkPath): %v", err)
		}
		if cLink != c1 {
			t.Fatalf("symlink canonicalization mismatch: got %q, want %q", cLink, c1)
		}
	}
}

func TestOSAtomicStore_WatcherStopNoGoroutineLeak(t *testing.T) {
	dir := t.TempDir()
	store := NewOSAtomicStore(500*time.Millisecond, 40*time.Millisecond)
	target := filepath.Join(dir, "leakcheck.md")
	if err := os.WriteFile(target, []byte("x"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Warm up runtime and record baseline goroutines.
	runtime.GC()
	time.Sleep(20 * time.Millisecond)
	baseline := runtime.NumGoroutine()

	for i := 0; i < 5; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		stop, err := store.Watch(ctx, target, func(WatchEvent) {})
		if err != nil {
			cancel()
			t.Fatalf("Watch iter %d: %v", i, err)
		}
		// Trigger an event so the debounce timer is armed before stopping.
		_ = os.WriteFile(target, []byte(fmt.Sprintf("iter-%d", i)), 0644)
		time.Sleep(10 * time.Millisecond)
		stop()
		stop() // idempotent stop
		cancel()
	}

	deadline := time.Now().Add(1 * time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= baseline {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("goroutine leak detected: baseline=%d current=%d", baseline, runtime.NumGoroutine())
}

func TestOSAtomicStore_WindowsLockRetryAndTimeout(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows sharing-violation lock test only runs on Windows")
	}

	dir := t.TempDir()
	ctx := context.Background()
	target := filepath.Join(dir, "locked.md")
	initial := []byte("locked-initial\n")
	if err := os.WriteFile(target, initial, 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Case 1: Hold an open file handle (no FILE_SHARE_DELETE) briefly, then release
	// within retryTimeout -> WriteAtomic retries MoveFileEx and succeeds.
	storeOK := NewOSAtomicStore(600*time.Millisecond, 50*time.Millisecond)
	canon, err := storeOK.Canonicalize(target)
	if err != nil {
		t.Fatalf("Canonicalize: %v", err)
	}

	lockHandle, err := os.Open(canon)
	if err != nil {
		t.Fatalf("Open lock handle: %v", err)
	}

	go func() {
		time.Sleep(90 * time.Millisecond)
		_ = lockHandle.Close()
	}()

	next := []byte("updated-after-windows-lock\n")
	receipt, err := storeOK.WriteAtomic(ctx, canon, next)
	if err != nil {
		t.Fatalf("WriteAtomic with transient Windows lock failed: %v", err)
	}
	if receipt.SHA256 != sha256Hex(next) {
		t.Fatalf("SHA256 mismatch: got %q, want %q", receipt.SHA256, sha256Hex(next))
	}
	assertNoTempFiles(t, dir)

	// Case 2: Hold lock longer than retryTimeout -> returns ErrFileLocked, keeps old content,
	// and cleans up temp file.
	storeShort := NewOSAtomicStore(80*time.Millisecond, 50*time.Millisecond)
	lockHandle2, err := os.Open(canon)
	if err != nil {
		t.Fatalf("Open lock handle 2: %v", err)
	}
	defer lockHandle2.Close()

	_, err = storeShort.WriteAtomic(ctx, canon, []byte("should-fail-locked\n"))
	if !errors.Is(err, ErrFileLocked) {
		t.Fatalf("expected ErrFileLocked, got %v", err)
	}
	assertNoTempFiles(t, dir)

	got, _, err := storeShort.Read(ctx, canon)
	if err != nil {
		t.Fatalf("Read after locked error: %v", err)
	}
	if !bytes.Equal(got, next) {
		t.Fatalf("target content changed after ErrFileLocked: got %q, want %q", got, next)
	}
}

