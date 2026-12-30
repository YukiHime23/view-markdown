package session

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/fsatomic"
	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/sidecar"
)

type fakeBroadcaster struct {
	mu     sync.Mutex
	events []SessionEvent
	notify chan SessionEvent
}

func newFakeBroadcaster() *fakeBroadcaster {
	return &fakeBroadcaster{
		notify: make(chan SessionEvent, 128),
	}
}

func (b *fakeBroadcaster) Emit(eventName string, payload any) {
	ev, ok := payload.(SessionEvent)
	if !ok {
		ev = SessionEvent{
			EventName: eventName,
			Payload:   payload,
		}
	}
	b.mu.Lock()
	b.events = append(b.events, ev)
	b.mu.Unlock()

	select {
	case b.notify <- ev:
	default:
	}
}

func (b *fakeBroadcaster) snapshot() []SessionEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]SessionEvent, len(b.events))
	copy(out, b.events)
	return out
}

func (b *fakeBroadcaster) waitForEvent(t *testing.T, name string, timeout time.Duration) SessionEvent {
	t.Helper()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		select {
		case ev := <-b.notify:
			if ev.EventName == name {
				return ev
			}
		case <-deadline.C:
			t.Fatalf("timed out waiting for event %q; captured=%v", name, b.snapshot())
			return SessionEvent{}
		}
	}
}

func newTestEnv(t *testing.T, cfgMod func(*config.Config)) (*DocumentSessionManager, *fsatomic.MemoryAtomicStore, *sidecar.MemoryStateStore, *fakeBroadcaster) {
	t.Helper()
	cfg := &config.Config{
		AutosaveEnabled:  false,
		AutosaveDebounce: 50 * time.Millisecond,
		MaxRichFileBytes: 5 * 1024 * 1024,
	}
	if cfgMod != nil {
		cfgMod(cfg)
	}
	files := fsatomic.NewMemoryAtomicStore()
	store := sidecar.NewMemoryStateStore()
	bc := newFakeBroadcaster()
	mgr := NewManager(cfg, files, store, bc)
	t.Cleanup(func() {
		_ = mgr.CloseAll(context.Background())
		_ = store.Close()
	})
	return mgr, files, store, bc
}

func testSHA256(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestMultiSubscriberSharedSessionAndRefCount(t *testing.T) {
	mgr, files, _, bc := newTestEnv(t, nil)
	ctx := context.Background()

	pathA := filepath.Join(t.TempDir(), "notes.md")
	initial := []byte("# Title\n\n- [ ] Task one\n")
	files.SeedFile(pathA, initial)

	dtoA, err := mgr.Open(ctx, pathA, "win-a")
	if err != nil {
		t.Fatalf("Open win-a: %v", err)
	}
	if dtoA.Revision != 1 || dtoA.SubscriberCount != 1 || dtoA.Dirty {
		t.Fatalf("unexpected initial DTO: rev=%d subs=%d dirty=%v", dtoA.Revision, dtoA.SubscriberCount, dtoA.Dirty)
	}

	// Second subscriber opens the same file (test alternate path with clean/relative/case).
	pathAlt := filepath.Join(filepath.Dir(pathA), ".", "notes.md")
	dtoB, err := mgr.Open(ctx, pathAlt, "win-b")
	if err != nil {
		t.Fatalf("Open win-b: %v", err)
	}
	if dtoB.SessionID != dtoA.SessionID {
		t.Fatalf("expected shared sessionID, got %q vs %q", dtoA.SessionID, dtoB.SessionID)
	}
	if dtoB.SubscriberCount != 2 {
		t.Fatalf("expected SubscriberCount=2, got %d", dtoB.SubscriberCount)
	}

	// WinA mutates with baseRev=1 -> rev=2.
	var taskID mdscan.BlockID
	for _, blk := range dtoA.Document.Blocks {
		if blk.List != nil && len(blk.List.TaskItems) > 0 {
			taskID = blk.List.TaskItems[0].ID
			break
		}
	}
	if taskID == "" {
		t.Fatal("expected task block ID")
	}

	updated, err := mgr.ApplyMutation(ctx, dtoA.SessionID, 1, mdpatch.ToggleTaskOp{
		TaskBlockID: taskID,
		Checked:     true,
	})
	if err != nil {
		t.Fatalf("ApplyMutation: %v", err)
	}
	if updated.Revision != 2 || !updated.Dirty {
		t.Fatalf("unexpected updated state: rev=%d dirty=%v", updated.Revision, updated.Dirty)
	}

	ev := bc.waitForEvent(t, "session:updated", time.Second)
	if ev.SessionID != dtoA.SessionID || ev.Revision != 2 {
		t.Fatalf("unexpected session:updated event: %+v", ev)
	}

	// Stale baseRev rejected with ErrRevisionMismatch.
	if _, err := mgr.ApplyMutation(ctx, dtoA.SessionID, 1, mdpatch.ToggleTaskOp{
		TaskBlockID: taskID,
		Checked:     false,
	}); !errors.Is(err, ErrRevisionMismatch) {
		t.Fatalf("expected ErrRevisionMismatch, got %v", err)
	}

	// WinB saves, clearing dirty for shared session.
	receipt, err := mgr.Save(ctx, dtoB.SessionID)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if receipt.Revision != 2 {
		t.Fatalf("expected SaveReceipt revision=2, got %d", receipt.Revision)
	}
	savedEv := bc.waitForEvent(t, "session:saved", time.Second)
	savedDTO, ok := savedEv.Payload.(*SessionViewDTO)
	if !ok || savedDTO.Dirty {
		t.Fatalf("expected clean DTO in session:saved, got %#v", savedEv.Payload)
	}

	// Closing WinA keeps session alive for WinB.
	if err := mgr.CloseSubscriber(ctx, dtoA.SessionID, "win-a"); err != nil {
		t.Fatalf("CloseSubscriber win-a: %v", err)
	}
	if _, ok := mgr.AllowedRootsForSession(dtoA.SessionID); !ok {
		t.Fatal("session should remain active while win-b is subscribed")
	}

	// Watcher must still be active while WinB is open.
	files.SimulateExternalWrite(pathA, []byte("# Title\n\n- [x] External\n"))
	relEv := bc.waitForEvent(t, "session:reloaded", time.Second)
	if relEv.Revision != 3 {
		t.Fatalf("expected rev=3 after external reload, got %d", relEv.Revision)
	}

	// Closing WinB stops watcher and evicts session.
	if err := mgr.CloseSubscriber(ctx, dtoA.SessionID, "win-b"); err != nil {
		t.Fatalf("CloseSubscriber win-b: %v", err)
	}
	if _, ok := mgr.AllowedRootsForSession(dtoA.SessionID); ok {
		t.Fatal("session should be evicted after last subscriber closes")
	}
	if _, err := mgr.Save(ctx, dtoA.SessionID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound after eviction, got %v", err)
	}

	// External write after eviction must not emit any reload/conflict events.
	beforeCount := len(bc.snapshot())
	files.SimulateExternalWrite(pathA, []byte("# Title\n\n- [ ] After close\n"))
	time.Sleep(20 * time.Millisecond)
	if len(bc.snapshot()) != beforeCount {
		t.Fatalf("expected no events after watcher stopped, got %d -> %d", beforeCount, len(bc.snapshot()))
	}
}

func TestUndoRedoDirtyResetAndClearRedo(t *testing.T) {
	mgr, files, _, _ := newTestEnv(t, nil)
	ctx := context.Background()

	p := filepath.Join(t.TempDir(), "undo.md")
	files.SeedFile(p, []byte("# Heading\n\nParagraph 0.\n"))

	dto, err := mgr.Open(ctx, p, "win-1")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := mgr.Undo(ctx, dto.SessionID); !errors.Is(err, ErrNothingToUndo) {
		t.Fatalf("expected ErrNothingToUndo, got %v", err)
	}
	if _, err := mgr.Redo(ctx, dto.SessionID); !errors.Is(err, ErrNothingToRedo) {
		t.Fatalf("expected ErrNothingToRedo, got %v", err)
	}

	// Mutation 1
	dto, err = mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: "# Heading\n\nParagraph 1.\n",
	})
	if err != nil {
		t.Fatalf("Mutation 1: %v", err)
	}
	// Mutation 2
	dto, err = mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: "# Heading\n\nParagraph 2.\n",
	})
	if err != nil {
		t.Fatalf("Mutation 2: %v", err)
	}
	if !dto.Dirty || dto.Revision != 3 {
		t.Fatalf("expected dirty rev=3, got dirty=%v rev=%d", dto.Dirty, dto.Revision)
	}

	// Undo to Paragraph 1 -> still dirty.
	dto, err = mgr.Undo(ctx, dto.SessionID)
	if err != nil {
		t.Fatalf("Undo 1: %v", err)
	}
	if !dto.Dirty || !strings.Contains(dto.RawMarkdown, "Paragraph 1.") || dto.Revision != 4 {
		t.Fatalf("unexpected state after Undo 1: %+v", dto)
	}

	// Undo back to initial Paragraph 0 -> Dirty resets to false!
	dto, err = mgr.Undo(ctx, dto.SessionID)
	if err != nil {
		t.Fatalf("Undo 2: %v", err)
	}
	if dto.Dirty || !strings.Contains(dto.RawMarkdown, "Paragraph 0.") || dto.Revision != 5 {
		t.Fatalf("expected Dirty=false at saved content, got dirty=%v rev=%d raw=%q", dto.Dirty, dto.Revision, dto.RawMarkdown)
	}

	// Redo -> Paragraph 1, Dirty=true.
	dto, err = mgr.Redo(ctx, dto.SessionID)
	if err != nil {
		t.Fatalf("Redo 1: %v", err)
	}
	if !dto.Dirty || !strings.Contains(dto.RawMarkdown, "Paragraph 1.") || dto.Revision != 6 {
		t.Fatalf("unexpected state after Redo 1: %+v", dto)
	}

	// New mutation clears redo stack.
	dto, err = mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: "# Heading\n\nParagraph 3.\n",
	})
	if err != nil {
		t.Fatalf("Mutation 3: %v", err)
	}
	if _, err := mgr.Redo(ctx, dto.SessionID); !errors.Is(err, ErrNothingToRedo) {
		t.Fatalf("expected redo cleared after new mutation, got %v", err)
	}

	// Save at Paragraph 3, then mutate to Paragraph 4, then Undo -> back to Paragraph 3 (Dirty=false),
	// then Undo -> back to Paragraph 1 (Dirty=true because saved hash is Paragraph 3).
	if _, err := mgr.Save(ctx, dto.SessionID); err != nil {
		t.Fatalf("Save: %v", err)
	}
	dto, err = mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: "# Heading\n\nParagraph 4.\n",
	})
	if err != nil {
		t.Fatalf("Mutation 4: %v", err)
	}
	dto, err = mgr.Undo(ctx, dto.SessionID)
	if err != nil {
		t.Fatalf("Undo back to saved: %v", err)
	}
	if dto.Dirty {
		t.Fatal("expected Dirty=false when undone back to newly saved state")
	}
	dto, err = mgr.Undo(ctx, dto.SessionID)
	if err != nil {
		t.Fatalf("Undo before saved: %v", err)
	}
	if !dto.Dirty {
		t.Fatal("expected Dirty=true when undone past saved state")
	}
}

func TestHistoryCapsAndLargeFileGuard(t *testing.T) {
	// Test normal file 50-step cap via Manager.
	mgr, files, _, _ := newTestEnv(t, func(c *config.Config) {
		c.MaxRichFileBytes = 2048
	})
	ctx := context.Background()

	smallPath := filepath.Join(t.TempDir(), "small.md")
	files.SeedFile(smallPath, []byte("init\n"))
	dto, err := mgr.Open(ctx, smallPath, "win")
	if err != nil {
		t.Fatalf("Open small: %v", err)
	}
	if dto.IsLargeFile {
		t.Fatal("expected small file IsLargeFile=false")
	}
	if dto.UIState.ActiveLens != sidecar.LensDocument {
		t.Fatalf("expected default LensDocument for normal file, got %q", dto.UIState.ActiveLens)
	}

	for i := 1; i <= 55; i++ {
		dto, err = mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
			RawMarkdown: strings.Repeat("a", i) + "\n",
		})
		if err != nil {
			t.Fatalf("mutation %d: %v", i, err)
		}
	}
	undoCount := 0
	for {
		_, err := mgr.Undo(ctx, dto.SessionID)
		if errors.Is(err, ErrNothingToUndo) {
			break
		}
		if err != nil {
			t.Fatalf("Undo %d: %v", undoCount, err)
		}
		undoCount++
	}
	if undoCount != defaultMaxUndoSteps {
		t.Fatalf("expected %d undo steps retained, got %d", defaultMaxUndoSteps, undoCount)
	}

	// Test Large File Guard (> MaxRichFileBytes): IsLargeFile=true, default LensRaw, max 10 steps.
	largePath := filepath.Join(t.TempDir(), "large.md")
	largeContent := []byte(strings.Repeat("line\n", 500)) // 2500 bytes > 2048
	files.SeedFile(largePath, largeContent)
	largeDTO, err := mgr.Open(ctx, largePath, "win")
	if err != nil {
		t.Fatalf("Open large: %v", err)
	}
	if !largeDTO.IsLargeFile {
		t.Fatal("expected IsLargeFile=true")
	}
	if largeDTO.UIState.ActiveLens != sidecar.LensRaw {
		t.Fatalf("expected default LensRaw for large file, got %q", largeDTO.UIState.ActiveLens)
	}
	for i := 1; i <= 15; i++ {
		largeDTO, err = mgr.ApplyMutation(ctx, largeDTO.SessionID, largeDTO.Revision, mdpatch.ReplaceFullDocumentOp{
			RawMarkdown: string(largeContent) + strings.Repeat("x", i) + "\n",
		})
		if err != nil {
			t.Fatalf("large mutation %d: %v", i, err)
		}
	}
	largeUndoCount := 0
	for {
		_, err := mgr.Undo(ctx, largeDTO.SessionID)
		if errors.Is(err, ErrNothingToUndo) {
			break
		}
		if err != nil {
			t.Fatalf("large Undo: %v", err)
		}
		largeUndoCount++
	}
	if largeUndoCount != largeMaxUndoSteps {
		t.Fatalf("expected %d undo steps for large file, got %d", largeMaxUndoSteps, largeUndoCount)
	}

	// Direct historyStack byte-budget eviction check.
	var hs historyStack
	lim := historyLimits{maxSteps: 50, maxBytes: 100}
	hs.pushUndo(bytes.Repeat([]byte{'1'}, 40), lim)
	hs.pushUndo(bytes.Repeat([]byte{'2'}, 40), lim)
	hs.pushUndo(bytes.Repeat([]byte{'3'}, 40), lim)
	if len(hs.undo) != 2 || hs.undoBytes != 80 {
		t.Fatalf("expected oldest evicted to keep 80 <= 100 bytes, got len=%d bytes=%d", len(hs.undo), hs.undoBytes)
	}
	// Immediate prior step is always retained when single snapshot fits (<= maxBytes).
	hs.pushUndo(bytes.Repeat([]byte{'4'}, 100), lim)
	if len(hs.undo) != 1 || hs.undoBytes != 100 {
		t.Fatalf("expected single fitting 100-byte prior step kept, got len=%d bytes=%d", len(hs.undo), hs.undoBytes)
	}
}

func TestNoopMutationDoesNotDirtyOrPushUndo(t *testing.T) {
	mgr, files, _, bc := newTestEnv(t, nil)
	ctx := context.Background()

	p := filepath.Join(t.TempDir(), "noop.md")
	files.SeedFile(p, []byte("# Title\n\n- [x] Done\n"))

	dto, err := mgr.Open(ctx, p, "win")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	// Same full document content -> no-op.
	res, err := mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: dto.RawMarkdown,
	})
	if err != nil {
		t.Fatalf("Noop ReplaceFullDocumentOp: %v", err)
	}
	if res.Revision != 1 || res.Dirty {
		t.Fatalf("expected noop to keep rev=1 dirty=false, got rev=%d dirty=%v", res.Revision, res.Dirty)
	}

	// Toggle already checked task to Checked=true -> no-op.
	taskID := dto.Document.Blocks[1].List.TaskItems[0].ID
	res, err = mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ToggleTaskOp{
		TaskBlockID: taskID,
		Checked:     true,
	})
	if err != nil {
		t.Fatalf("Noop ToggleTaskOp: %v", err)
	}
	if res.Revision != 1 || res.Dirty {
		t.Fatalf("expected noop ToggleTaskOp to keep rev=1 dirty=false, got rev=%d dirty=%v", res.Revision, res.Dirty)
	}
	if _, err := mgr.Undo(ctx, dto.SessionID); !errors.Is(err, ErrNothingToUndo) {
		t.Fatalf("expected no undo step pushed on noop, got %v", err)
	}
	if len(bc.snapshot()) != 0 {
		t.Fatalf("expected 0 events emitted on noop, got %v", bc.snapshot())
	}
}

func TestBOMRoundTripEC03(t *testing.T) {
	mgr, files, _, _ := newTestEnv(t, nil)
	ctx := context.Background()

	p := filepath.Join(t.TempDir(), "bom.md")
	orig := append([]byte{0xEF, 0xBB, 0xBF}, []byte("# Tiêu đề\r\n\r\nNội dung UTF-8.\r\n")...)
	files.SeedFile(p, orig)

	dto, err := mgr.Open(ctx, p, "win")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !dto.HasUTF8BOM {
		t.Fatal("expected HasUTF8BOM=true")
	}
	if strings.HasPrefix(dto.RawMarkdown, "\xEF\xBB\xBF") {
		t.Fatal("expected DTO RawMarkdown to strip UTF-8 BOM")
	}
	if dto.RawMarkdown != "# Tiêu đề\r\n\r\nNội dung UTF-8.\r\n" {
		t.Fatalf("unexpected stripped RawMarkdown: %q", dto.RawMarkdown)
	}

	// Unmodified BOM-stripped ReplaceFullDocumentOp must be an exact No-op without dropping BOM!
	res, err := mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: dto.RawMarkdown,
	})
	if err != nil {
		t.Fatalf("ReplaceFullDocumentOp unmodified: %v", err)
	}
	if res.Revision != 1 || res.Dirty || !res.HasUTF8BOM {
		t.Fatalf("expected exact noop preserving BOM, got rev=%d dirty=%v bom=%v", res.Revision, res.Dirty, res.HasUTF8BOM)
	}

	// Modify BOM-stripped content and save -> BOM and CRLF preserved on disk.
	res, err = mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: "# Tiêu đề\r\n\r\nĐã sửa.\r\n",
	})
	if err != nil {
		t.Fatalf("ReplaceFullDocumentOp modified: %v", err)
	}
	if !res.HasUTF8BOM || !res.Dirty || res.Revision != 2 {
		t.Fatalf("unexpected modified BOM DTO: %+v", res)
	}
	if _, err := mgr.Save(ctx, dto.SessionID); err != nil {
		t.Fatalf("Save: %v", err)
	}
	diskBytes, _, err := files.Read(ctx, p)
	if err != nil {
		t.Fatalf("Read after save: %v", err)
	}
	expected := append([]byte{0xEF, 0xBB, 0xBF}, []byte("# Tiêu đề\r\n\r\nĐã sửa.\r\n")...)
	if !bytes.Equal(diskBytes, expected) {
		t.Fatalf("disk bytes mismatch:\ngot:  %q\nwant: %q", diskBytes, expected)
	}
}

func TestAutoSaveDebounceCancelAndSuppression(t *testing.T) {
	mgr, files, _, bc := newTestEnv(t, func(c *config.Config) {
		c.AutosaveEnabled = true
		c.AutosaveDebounce = 60 * time.Millisecond
	})
	ctx := context.Background()

	p := filepath.Join(t.TempDir(), "autosave.md")
	files.SeedFile(p, []byte("# Doc\n\nv0\n"))

	dto, err := mgr.Open(ctx, p, "win")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !dto.AutoSaveEnabled {
		t.Fatal("expected AutoSaveEnabled=true")
	}

	// Rapid burst of 3 mutations -> debounced into a single WriteAtomic.
	for i := 1; i <= 3; i++ {
		dto, err = mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
			RawMarkdown: "# Doc\n\nv" + string(rune('0'+i)) + "\n",
		})
		if err != nil {
			t.Fatalf("mutation %d: %v", i, err)
		}
		time.Sleep(15 * time.Millisecond)
	}

	savedEv := bc.waitForEvent(t, "session:saved", 2*time.Second)
	savedDTO := savedEv.Payload.(*SessionViewDTO)
	if savedDTO.Dirty {
		t.Fatal("expected Dirty=false after auto-save")
	}
	if got := files.WriteAttempts(p); got != 1 {
		t.Fatalf("expected 1 coalesced WriteAtomic, got %d", got)
	}

	// Manual Save cancels pending auto-save timer (so total writes increases by only 1).
	dto, err = mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: "# Doc\n\nv4\n",
	})
	if err != nil {
		t.Fatalf("mutation 4: %v", err)
	}
	if _, err := mgr.Save(ctx, dto.SessionID); err != nil {
		t.Fatalf("manual Save: %v", err)
	}
	time.Sleep(120 * time.Millisecond)
	if got := files.WriteAttempts(p); got != 2 {
		t.Fatalf("expected manual Save to cancel pending timer (total 2 writes), got %d", got)
	}

	// Entering external conflict suppresses & cancels pending auto-save.
	dto, err = mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: "# Doc\n\nv5-ram\n",
	})
	if err != nil {
		t.Fatalf("mutation 5: %v", err)
	}
	files.SimulateExternalWrite(p, []byte("# Doc\n\nv5-disk\n"))
	bc.waitForEvent(t, "session:conflict", time.Second)

	time.Sleep(120 * time.Millisecond)
	if got := files.WriteAttempts(p); got != 2 {
		t.Fatalf("expected conflict to suppress auto-save, got %d writes", got)
	}

	// Resolve via reload, then test SetAutoSave(false) and SetAutoSave(true) when dirty.
	relDTO, _, err := mgr.ResolveExternalConflict(ctx, dto.SessionID, ConflictReloadFromDisk)
	if err != nil {
		t.Fatalf("Resolve reload: %v", err)
	}
	bc.waitForEvent(t, "session:reloaded", time.Second)

	if err := mgr.SetAutoSave(ctx, dto.SessionID, false); err != nil {
		t.Fatalf("SetAutoSave false: %v", err)
	}
	dto, err = mgr.ApplyMutation(ctx, dto.SessionID, relDTO.Revision, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: "# Doc\n\nv6-dirty\n",
	})
	if err != nil {
		t.Fatalf("mutation 6: %v", err)
	}
	time.Sleep(120 * time.Millisecond)
	if got := files.WriteAttempts(p); got != 2 {
		t.Fatalf("expected no auto-save while disabled, got %d", got)
	}
	// Re-enabling while dirty schedules auto-save.
	if err := mgr.SetAutoSave(ctx, dto.SessionID, true); err != nil {
		t.Fatalf("SetAutoSave true: %v", err)
	}
	bc.waitForEvent(t, "session:saved", 2*time.Second)
	if got := files.WriteAttempts(p); got != 3 {
		t.Fatalf("expected auto-save after SetAutoSave(true) while dirty, got %d", got)
	}

	// External delete sets Orphaned and suppresses auto-save.
	files.SimulateExternalDelete(p)
	bc.waitForEvent(t, "session:orphaned", time.Second)
	time.Sleep(120 * time.Millisecond)
	if got := files.WriteAttempts(p); got != 3 {
		t.Fatalf("expected orphaned session not to auto-save, got %d", got)
	}
}

func TestExternalConflictStateMachineEC07(t *testing.T) {
	mgr, files, _, bc := newTestEnv(t, nil)
	ctx := context.Background()

	p := filepath.Join(t.TempDir(), "conflict.md")
	files.SeedFile(p, []byte("# Start\n\nClean.\n"))

	dto, err := mgr.Open(ctx, p, "win")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	// Resolving when no conflict -> ErrNoConflict.
	if _, _, err := mgr.ResolveExternalConflict(ctx, dto.SessionID, ConflictReloadFromDisk); !errors.Is(err, ErrNoConflict) {
		t.Fatalf("expected ErrNoConflict, got %v", err)
	}

	// 1. Clean + external modify -> auto reload.
	files.SimulateExternalWrite(p, []byte("# Start\n\nDisk v1.\n"))
	ev := bc.waitForEvent(t, "session:reloaded", time.Second)
	reloaded := ev.Payload.(*SessionViewDTO)
	if reloaded.Revision != 2 || reloaded.Dirty || !strings.Contains(reloaded.RawMarkdown, "Disk v1.") {
		t.Fatalf("unexpected auto-reload DTO: %+v", reloaded)
	}

	// 2. Dirty + external modify -> conflict -> InspectDiff -> ReloadFromDisk.
	dto, err = mgr.ApplyMutation(ctx, dto.SessionID, 2, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: "# Start\n\nRAM edit.\n",
	})
	if err != nil {
		t.Fatalf("ApplyMutation: %v", err)
	}
	diskV2 := []byte("# Start\n\nDisk v2.\n")
	files.SimulateExternalWrite(p, diskV2)

	confEv := bc.waitForEvent(t, "session:conflict", time.Second)
	confDTO := confEv.Payload.(*SessionViewDTO)
	if confDTO.Conflict == nil || !confDTO.Conflict.Active || confDTO.Conflict.ExternalSHA256 != testSHA256(diskV2) {
		t.Fatalf("unexpected conflict state: %+v", confDTO.Conflict)
	}

	// Blocked operations while conflict active.
	if _, err := mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{RawMarkdown: "x"}); !errors.Is(err, ErrConflictActive) {
		t.Fatalf("expected ErrConflictActive on ApplyMutation, got %v", err)
	}
	if _, err := mgr.Undo(ctx, dto.SessionID); !errors.Is(err, ErrConflictActive) {
		t.Fatalf("expected ErrConflictActive on Undo, got %v", err)
	}
	if _, err := mgr.Save(ctx, dto.SessionID); !errors.Is(err, ErrConflictActive) {
		t.Fatalf("expected ErrConflictActive on Save, got %v", err)
	}
	if _, _, err := mgr.ResolveExternalConflict(ctx, dto.SessionID, ConflictAction("bogus")); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("expected ErrInvalidAction, got %v", err)
	}

	// InspectDiff returns DiffPayload without clearing conflict.
	diffDTO, diff, err := mgr.ResolveExternalConflict(ctx, dto.SessionID, ConflictInspectDiff)
	if err != nil {
		t.Fatalf("InspectDiff: %v", err)
	}
	if diffDTO.Conflict == nil || !diffDTO.Conflict.Active {
		t.Fatal("InspectDiff must not clear active conflict")
	}
	if diff.DiskContent != string(diskV2) || diff.MemoryContent != "# Start\n\nRAM edit.\n" {
		t.Fatalf("unexpected DiffPayload contents: %+v", diff)
	}
	if diff.DiskSHA256 != testSHA256(diskV2) || diff.MemorySHA256 != testSHA256([]byte("# Start\n\nRAM edit.\n")) {
		t.Fatalf("unexpected DiffPayload hashes: %+v", diff)
	}

	// ReloadFromDisk clears conflict & dirty and adopts disk bytes.
	resReload, diffNil, err := mgr.ResolveExternalConflict(ctx, dto.SessionID, ConflictReloadFromDisk)
	if err != nil {
		t.Fatalf("ConflictReloadFromDisk: %v", err)
	}
	if diffNil != nil || resReload.Conflict != nil || resReload.Dirty || !strings.Contains(resReload.RawMarkdown, "Disk v2.") {
		t.Fatalf("unexpected ReloadFromDisk result: %+v", resReload)
	}
	bc.waitForEvent(t, "session:reloaded", time.Second)

	// 3. Dirty + external modify -> OverwriteDisk.
	dto, err = mgr.ApplyMutation(ctx, dto.SessionID, resReload.Revision, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: "# Start\n\nRAM wins.\n",
	})
	if err != nil {
		t.Fatalf("ApplyMutation before overwrite: %v", err)
	}
	files.SimulateExternalWrite(p, []byte("# Start\n\nDisk loses.\n"))
	bc.waitForEvent(t, "session:conflict", time.Second)

	resOverwrite, _, err := mgr.ResolveExternalConflict(ctx, dto.SessionID, ConflictOverwriteDisk)
	if err != nil {
		t.Fatalf("ConflictOverwriteDisk: %v", err)
	}
	if resOverwrite.Conflict != nil || resOverwrite.Dirty || resOverwrite.Orphaned {
		t.Fatalf("expected clean state after OverwriteDisk, got %+v", resOverwrite)
	}
	bc.waitForEvent(t, "session:saved", time.Second)

	diskAfterOverwrite, _, err := files.Read(ctx, p)
	if err != nil || string(diskAfterOverwrite) != "# Start\n\nRAM wins.\n" {
		t.Fatalf("expected RAM content on disk after OverwriteDisk, got %q (err=%v)", diskAfterOverwrite, err)
	}

	// 4. External delete -> Orphaned/Dirty -> Save recovers file.
	files.SimulateExternalDelete(p)
	orphEv := bc.waitForEvent(t, "session:orphaned", time.Second)
	orphDTO := orphEv.Payload.(*SessionViewDTO)
	if !orphDTO.Orphaned || !orphDTO.Dirty {
		t.Fatalf("expected Orphaned=true Dirty=true, got %+v", orphDTO)
	}
	if _, err := mgr.Save(ctx, dto.SessionID); err != nil {
		t.Fatalf("Save recovery from orphaned: %v", err)
	}
	recEv := bc.waitForEvent(t, "session:saved", time.Second)
	recDTO := recEv.Payload.(*SessionViewDTO)
	if recDTO.Orphaned || recDTO.Dirty {
		t.Fatalf("expected Orphaned=false Dirty=false after Save recovery, got %+v", recDTO)
	}
	recoveredBytes, _, err := files.Read(ctx, p)
	if err != nil || string(recoveredBytes) != "# Start\n\nRAM wins.\n" {
		t.Fatalf("expected recovered file on disk, got %q (err=%v)", recoveredBytes, err)
	}
}

func TestSidecarDriftReconciliationEC08(t *testing.T) {
	mgr, files, store, bc := newTestEnv(t, nil)
	ctx := context.Background()

	p := filepath.Join(t.TempDir(), "grid.md")
	docV1 := []byte("# Board\n\n| Name | Status |\n| --- | --- |\n| Alpha | Open |\n")
	receipt := files.SeedFile(p, docV1)

	// Pre-populate stale sidecar state referencing a dropped column "Priority" and dropped "table#1".
	staleState := sidecar.DocumentUIState{
		CanonicalPath:   receipt.CanonicalPath,
		LastContentHash: "stale-hash-from-earlier-commit",
		ActiveLens:      sidecar.LensDataGrid,
		KanbanHeadingLv: 3,
		SectionLenses:   map[string]string{"sec-1": "kanban"},
		GridViews: map[string]sidecar.GridViewConfig{
			"table#0": {
				Sort: []sidecar.GridSortRule{
					{Column: "Name", Direction: "asc"},
					{Column: "Priority", Direction: "desc"},
				},
				Filters: []sidecar.GridFilterRule{
					{Column: "Priority", Op: "eq", Value: "High"},
					{Column: "Status", Op: "eq", Value: "Open"},
				},
				HiddenColumns: []string{"Priority", "Status"},
			},
			"table#1": {
				Sort: []sidecar.GridSortRule{{Column: "Old", Direction: "asc"}},
			},
		},
		ScratchNotes: []sidecar.ScratchNote{
			{NoteID: "note-1", BlockAnchor: "heading:1", NoteText: "Keep me"},
		},
	}
	if err := store.Save(ctx, staleState); err != nil {
		t.Fatalf("seed sidecar: %v", err)
	}

	dto, err := mgr.Open(ctx, p, "win")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	if dto.UIState.ActiveLens != sidecar.LensDataGrid || dto.UIState.KanbanHeadingLv != 3 {
		t.Fatalf("expected lens and kanban level preserved, got %+v", dto.UIState)
	}
	if len(dto.UIState.ScratchNotes) != 1 || dto.UIState.ScratchNotes[0].NoteText != "Keep me" {
		t.Fatalf("expected scratch notes preserved, got %+v", dto.UIState.ScratchNotes)
	}
	if _, hasTable1 := dto.UIState.GridViews["table#1"]; hasTable1 {
		t.Fatal("expected dropped table#1 pruned")
	}
	gv0 := dto.UIState.GridViews["table#0"]
	if len(gv0.Sort) != 1 || gv0.Sort[0].Column != "Name" {
		t.Fatalf("expected stale sort column pruned, got %+v", gv0.Sort)
	}
	if len(gv0.Filters) != 1 || gv0.Filters[0].Column != "Status" {
		t.Fatalf("expected stale filter column pruned, got %+v", gv0.Filters)
	}
	if len(gv0.HiddenColumns) != 1 || gv0.HiddenColumns[0] != "Status" {
		t.Fatalf("expected stale hidden column pruned, got %+v", gv0.HiddenColumns)
	}
	if dto.UIState.LastContentHash != receipt.SHA256 {
		t.Fatalf("expected LastContentHash updated to %q, got %q", receipt.SHA256, dto.UIState.LastContentHash)
	}

	// Verify persisted cleaned state & TouchRecent.
	persisted, err := store.Get(ctx, receipt.CanonicalPath)
	if err != nil || persisted == nil {
		t.Fatalf("Get persisted: %v", err)
	}
	if persisted.LastContentHash != receipt.SHA256 || len(persisted.GridViews["table#0"].Sort) != 1 {
		t.Fatalf("expected reconciled state persisted in store, got %+v", persisted)
	}
	recents, err := store.ListRecent(ctx, 10)
	if err != nil || len(recents) != 1 || recents[0].CanonicalPath != receipt.CanonicalPath {
		t.Fatalf("expected TouchRecent on Open, got %+v (err=%v)", recents, err)
	}

	// UpdateUIState patches and persists cleanly.
	newLens := sidecar.LensKanban
	updatedUI, err := mgr.UpdateUIState(ctx, dto.SessionID, sidecar.UIStatePatch{
		ActiveLens:    &newLens,
		SectionLenses: map[string]string{"sec-1": "", "sec-2": "datagrid"},
	})
	if err != nil {
		t.Fatalf("UpdateUIState: %v", err)
	}
	if updatedUI.ActiveLens != sidecar.LensKanban || updatedUI.SectionLenses["sec-2"] != "datagrid" {
		t.Fatalf("unexpected UpdateUIState result: %+v", updatedUI)
	}
	if _, exists := updatedUI.SectionLenses["sec-1"]; exists {
		t.Fatal("expected sec-1 deleted via empty string patch")
	}

	// External modification drops column "Status" -> auto-reload reconciles sidecar again!
	docV2 := []byte("# Board\n\n| Name |\n| --- |\n| Alpha |\n")
	files.SimulateExternalWrite(p, docV2)
	relEv := bc.waitForEvent(t, "session:reloaded", time.Second)
	relDTO := relEv.Payload.(*SessionViewDTO)
	gv0After := relDTO.UIState.GridViews["table#0"]
	if len(gv0After.Filters) != 0 || len(gv0After.HiddenColumns) != 0 || len(gv0After.Sort) != 1 {
		t.Fatalf("expected Status column rules pruned on external reload, got %+v", gv0After)
	}
}

func TestAllowedRootsSessionDirAndJSONSafety(t *testing.T) {
	mgr, files, _, _ := newTestEnv(t, nil)
	ctx := context.Background()

	rootDir := t.TempDir()
	docPath := filepath.Join(rootDir, "docs", "guide.md")
	files.SeedFile(docPath, []byte("# Guide\n\nHello.\n"))

	dto, err := mgr.Open(ctx, docPath, "win")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	dir, ok := mgr.SessionDir(dto.SessionID)
	if !ok || dir != filepath.Dir(dto.CanonicalPath) {
		t.Fatalf("unexpected SessionDir: dir=%q ok=%v", dir, ok)
	}

	if err := mgr.RegisterWorkspaceRoot(dto.SessionID, rootDir); err != nil {
		t.Fatalf("RegisterWorkspaceRoot: %v", err)
	}
	// Duplicate registration is deduplicated.
	if err := mgr.RegisterWorkspaceRoot(dto.SessionID, rootDir); err != nil {
		t.Fatalf("RegisterWorkspaceRoot duplicate: %v", err)
	}

	roots, ok := mgr.AllowedRootsForSession(dto.SessionID)
	if !ok || len(roots) != 2 {
		t.Fatalf("expected 2 allowed roots (docDir + workspaceRoot), got %v (ok=%v)", roots, ok)
	}

	// Ensure JSON DTO contains no ByteRange / RangeIndex / TaskMarkerIndex (ADR-0001).
	rawJSON, err := json.Marshal(dto)
	if err != nil {
		t.Fatalf("json.Marshal(SessionViewDTO): %v", err)
	}
	s := string(rawJSON)
	for _, forbidden := range []string{"RangeIndex", "TaskMarkerIndex", "rangeIndex", "taskMarkerIndex"} {
		if strings.Contains(s, forbidden) {
			t.Fatalf("DTO JSON leaked forbidden field %q: %s", forbidden, s)
		}
	}
	if !strings.Contains(s, `"warnings":[]`) {
		t.Fatalf("expected non-null empty warnings array in JSON, got %s", s)
	}
}

func TestConcurrentAccessAndCloseAll(t *testing.T) {
	mgr, files, _, _ := newTestEnv(t, func(c *config.Config) {
		c.AutosaveEnabled = true
		c.AutosaveDebounce = 15 * time.Millisecond
	})
	ctx := context.Background()

	p := filepath.Join(t.TempDir(), "race.md")
	files.SeedFile(p, []byte("# Race\n\nInitial.\n"))

	var wg sync.WaitGroup
	// Concurrent Opens from multiple windows.
	sessionIDs := make(chan string, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			dto, err := mgr.Open(ctx, p, "win-"+string(rune('A'+idx)))
			if err == nil {
				sessionIDs <- dto.SessionID
			}
		}(i)
	}
	wg.Wait()
	close(sessionIDs)

	var sid string
	for id := range sessionIDs {
		if sid == "" {
			sid = id
		} else if sid != id {
			t.Fatalf("concurrent Open produced distinct session IDs: %q vs %q", sid, id)
		}
	}

	// Concurrent mutations, reads, UI updates, saves, and external writes.
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for step := 0; step < 15; step++ {
				_, _ = mgr.AllowedRootsForSession(sid)
				lens := sidecar.LensRaw
				_, _ = mgr.UpdateUIState(ctx, sid, sidecar.UIStatePatch{ActiveLens: &lens})
				_, _ = mgr.ApplyMutation(ctx, sid, uint64(step+1), mdpatch.ReplaceFullDocumentOp{
					RawMarkdown: "# Race\n\nStep " + string(rune('a'+worker)) + "\n",
				})
				if step%5 == 0 {
					_, _ = mgr.Save(ctx, sid)
				}
				if step%7 == 0 {
					_, _ = mgr.Undo(ctx, sid)
				}
			}
		}(g)
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 5; i++ {
			files.SimulateExternalWrite(p, []byte("# Race\n\nExt "+string(rune('0'+i))+"\n"))
			time.Sleep(5 * time.Millisecond)
		}
	}()

	wg.Wait()

	if err := mgr.CloseAll(ctx); err != nil {
		t.Fatalf("CloseAll: %v", err)
	}
	// Idempotent CloseAll and clean rejection afterwards.
	if err := mgr.CloseAll(ctx); err != nil {
		t.Fatalf("second CloseAll: %v", err)
	}
	if _, err := mgr.Open(ctx, p, "win-after"); !errors.Is(err, ErrManagerClosed) {
		t.Fatalf("expected ErrManagerClosed after CloseAll, got %v", err)
	}
}
