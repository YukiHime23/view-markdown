package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/fsatomic"
	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/sidecar"
)

func TestRegression_ConcurrentLifecycleRaceStress(t *testing.T) {
	cfg := &config.Config{
		AutosaveEnabled:  true,
		AutosaveDebounce: 25 * time.Millisecond,
		MaxRichFileBytes: 5 * 1024 * 1024,
	}
	files := fsatomic.NewMemoryAtomicStore()
	store := sidecar.NewMemoryStateStore()
	bc := newFakeBroadcaster()
	mgr := NewManager(cfg, files, store, bc)
	defer func() {
		_ = mgr.CloseAll(context.Background())
		_ = store.Close()
	}()

	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "concurrent.md")
	files.SeedFile(p, []byte("# Title\n\n- [ ] Task A\n- [ ] Task B\n"))

	dto0, err := mgr.Open(ctx, p, "win-0")
	if err != nil {
		t.Fatalf("initial Open: %v", err)
	}
	sessionID := dto0.SessionID

	const workers = 8
	const iters = 25
	var wg sync.WaitGroup
	var errCount atomic.Int64

	// Concurrent Open / CloseSubscriber / ApplyMutation / Save / Undo / Redo / UpdateUIState / AllowedRoots
	for w := 0; w < workers; w++ {
		w := w
		wg.Add(1)
		go func() {
			defer wg.Done()
			subID := fmt.Sprintf("win-%d", w+1)
			for i := 0; i < iters; i++ {
				dto, err := mgr.Open(ctx, p, subID)
				if err != nil {
					if !errors.Is(err, ErrManagerClosed) {
						errCount.Add(1)
					}
					continue
				}

				switch i % 5 {
				case 0:
					_, err = mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
						RawMarkdown: fmt.Sprintf("# Title\n\n- [ ] Task A\n- [ ] Task B\n\nEdit %d-%d\n", w, i),
					})
					if err != nil && !errors.Is(err, ErrRevisionMismatch) && !errors.Is(err, ErrConflictActive) && !errors.Is(err, ErrSessionNotFound) {
						errCount.Add(1)
					}
				case 1:
					lens := sidecar.LensRaw
					if i%2 == 0 {
						lens = sidecar.LensDocument
					}
					_, err = mgr.UpdateUIState(ctx, dto.SessionID, sidecar.UIStatePatch{
						ActiveLens: &lens,
					})
					if err != nil && !errors.Is(err, ErrSessionNotFound) {
						errCount.Add(1)
					}
				case 2:
					_, err = mgr.Undo(ctx, dto.SessionID)
					if err != nil && !errors.Is(err, ErrNothingToUndo) && !errors.Is(err, ErrConflictActive) && !errors.Is(err, ErrSessionNotFound) {
						errCount.Add(1)
					}
				case 3:
					_, err = mgr.Redo(ctx, dto.SessionID)
					if err != nil && !errors.Is(err, ErrNothingToRedo) && !errors.Is(err, ErrConflictActive) && !errors.Is(err, ErrSessionNotFound) {
						errCount.Add(1)
					}
				case 4:
					_, err = mgr.Save(ctx, dto.SessionID)
					if err != nil && !errors.Is(err, ErrConflictActive) && !errors.Is(err, ErrSessionNotFound) {
						errCount.Add(1)
					}
				}

				_, _ = mgr.AllowedRootsForSession(sessionID)
				if i%4 == 0 {
					_ = mgr.CloseSubscriber(ctx, dto.SessionID, subID)
				}
			}
		}()
	}
	wg.Wait()

	if c := errCount.Load(); c != 0 {
		t.Fatalf("unexpected non-contract errors during concurrent stress: %d", c)
	}

	// Re-open or verify win-0 still healthy
	if _, ok := mgr.AllowedRootsForSession(sessionID); !ok {
		t.Fatal("win-0 should have kept session alive")
	}
}

func TestRegression_EC07RealOSAndSQLiteConflictSuppressesAutoSave(t *testing.T) {
	dir := t.TempDir()
	stateDir := filepath.Join(dir, "state")
	docPath := filepath.Join(dir, "real-ec07.md")
	initial := []byte("# Real OS File\r\n\r\nInitial content.\r\n")
	if err := os.WriteFile(docPath, initial, 0o644); err != nil {
		t.Fatalf("write initial: %v", err)
	}

	ctx := context.Background()
	store, err := sidecar.OpenSQLite(ctx, stateDir, 2000)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer store.Close()

	files := fsatomic.NewOSAtomicStore(300*time.Millisecond, 30*time.Millisecond)
	bc := newFakeBroadcaster()
	cfg := &config.Config{
		AutosaveEnabled:  true,
		AutosaveDebounce: 250 * time.Millisecond,
		MaxRichFileBytes: 5 * 1024 * 1024,
	}
	mgr := NewManager(cfg, files, store, bc)
	defer func() {
		_ = mgr.CloseAll(context.Background())
	}()

	dto, err := mgr.Open(ctx, docPath, "win-main")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	// Make RAM dirty (arms 250ms auto-save debounce).
	ramContent := "# Real OS File\n\nRAM dirty edit (must not overwrite external!).\n"
	dto, err = mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: ramContent,
	})
	if err != nil {
		t.Fatalf("ApplyMutation: %v", err)
	}
	if !dto.Dirty {
		t.Fatal("expected dirty=true")
	}

	// Before auto-save debounce fires, an external process writes to disk.
	extContent := []byte("# Real OS File\r\n\r\nExternal Git pull content.\r\n")
	tmpExt := filepath.Join(dir, ".ext-tmp")
	if err := os.WriteFile(tmpExt, extContent, 0o644); err != nil {
		t.Fatalf("write ext tmp: %v", err)
	}
	if err := os.Rename(tmpExt, docPath); err != nil {
		t.Fatalf("rename ext tmp: %v", err)
	}

	confEv := bc.waitForEvent(t, "session:conflict", 3*time.Second)
	confDTO := confEv.Payload.(*SessionViewDTO)
	if confDTO.Conflict == nil || !confDTO.Conflict.Active {
		t.Fatalf("expected active conflict, got %+v", confDTO.Conflict)
	}

	// Wait well past auto-save debounce (250ms) and confirm disk still has external bytes.
	time.Sleep(400 * time.Millisecond)
	onDisk, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(onDisk) != string(extContent) {
		t.Fatalf("auto-save overwrote external disk change!\ngot:  %q\nwant: %q", string(onDisk), string(extContent))
	}

	// InspectDiff sees both external and RAM contents accurately.
	_, diff, err := mgr.ResolveExternalConflict(ctx, dto.SessionID, ConflictInspectDiff)
	if err != nil {
		t.Fatalf("InspectDiff: %v", err)
	}
	if diff.DiskContent != string(extContent) || !strings.Contains(diff.MemoryContent, "RAM dirty edit") {
		t.Fatalf("unexpected diff payload: %+v", diff)
	}

	// ReloadFromDisk restores clean state with external disk content.
	reloaded, _, err := mgr.ResolveExternalConflict(ctx, dto.SessionID, ConflictReloadFromDisk)
	if err != nil {
		t.Fatalf("ReloadFromDisk: %v", err)
	}
	if reloaded.Dirty || reloaded.Conflict != nil || !strings.Contains(reloaded.RawMarkdown, "External Git pull content.") {
		t.Fatalf("unexpected reloaded DTO: %+v", reloaded)
	}
}
