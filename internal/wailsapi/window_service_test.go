package wailsapi_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/antigravity/mdui/internal/fsatomic"
	"github.com/antigravity/mdui/internal/session"
	"github.com/antigravity/mdui/internal/sidecar"
	"github.com/antigravity/mdui/internal/wailsapi"
)

type windowRecordedEvent struct {
	name    string
	payload any
}

type windowRecordingEmitter struct {
	mu     sync.Mutex
	events []windowRecordedEvent
}

func (r *windowRecordingEmitter) Emit(eventName string, payload any) {
	r.mu.Lock()
	r.events = append(r.events, windowRecordedEvent{
		name:    eventName,
		payload: payload,
	})
	r.mu.Unlock()
}

func (r *windowRecordingEmitter) clear() {
	r.mu.Lock()
	r.events = nil
	r.mu.Unlock()
}

func (r *windowRecordingEmitter) countByName(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	count := 0
	for _, ev := range r.events {
		if ev.name == name {
			count++
		}
	}
	return count
}

func (r *windowRecordingEmitter) lastSessionEvent(name string) (session.SessionEvent, *session.SessionViewDTO, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.events) - 1; i >= 0; i-- {
		if r.events[i].name != name {
			continue
		}
		se, ok := r.events[i].payload.(session.SessionEvent)
		if !ok {
			return session.SessionEvent{}, nil, false
		}
		dto, _ := se.Payload.(*session.SessionViewDTO)
		return se, dto, true
	}
	return session.SessionEvent{}, nil, false
}

func newTestCoordinator(t *testing.T) (
	rootDir string,
	emitter *windowRecordingEmitter,
	mgr *session.DocumentSessionManager,
	winSvc *wailsapi.WindowService,
	wsSvc *wailsapi.WorkspaceService,
	sessSvc *wailsapi.SessionService,
) {
	t.Helper()

	rootDir = t.TempDir()
	files := fsatomic.NewOSAtomicStore(250*time.Millisecond, 20*time.Millisecond)
	store := sidecar.NewMemoryStateStore()
	emitter = &windowRecordingEmitter{}
	broadcaster := wailsapi.NewBroadcasterWithEmitter(emitter)

	mgr = session.NewManager(nil, files, store, broadcaster)
	t.Cleanup(func() {
		_ = mgr.CloseAll(context.Background())
		_ = store.Close()
	})

	winSvc = wailsapi.NewWindowService(nil, nil, mgr, broadcaster)
	wsSvc = wailsapi.NewWorkspaceService(nil, store, mgr, nil)
	sessSvc = wailsapi.NewSessionService(mgr)
	return rootDir, emitter, mgr, winSvc, wsSvc, sessSvc
}

func writeTestMarkdown(t *testing.T, dir, relName, content string) string {
	t.Helper()
	full := filepath.Join(dir, relName)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", filepath.Dir(full), err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %q: %v", full, err)
	}
	return full
}

func TestWindowService_OpenSplitWindowAndBootstrapIdempotency(t *testing.T) {
	ctx := context.Background()
	rootDir, _, _, winSvc, _, _ := newTestCoordinator(t)
	docPath := writeTestMarkdown(t, rootDir, "guide.md", "# Guide\n")

	if _, err := winSvc.OpenSplitWindow(ctx, wailsapi.SplitWindowRequest{
		CanonicalPath: "   ",
		InitialLens:   sidecar.LensDataGrid,
	}); !errors.Is(err, wailsapi.ErrInvalidWindowRequest) {
		t.Fatalf("expected ErrInvalidWindowRequest for empty CanonicalPath, got %v", err)
	}

	if dto, err := winSvc.GetWindowBootstrap(ctx, "win-main"); err != nil || dto != nil {
		t.Fatalf("expected (nil, nil) for win-main, got (%+v, %v)", dto, err)
	}
	if dto, err := winSvc.GetWindowBootstrap(ctx, "win-unknown"); err != nil || dto != nil {
		t.Fatalf("expected (nil, nil) for unknown windowId, got (%+v, %v)", dto, err)
	}

	winID, err := winSvc.OpenSplitWindow(ctx, wailsapi.SplitWindowRequest{
		CanonicalPath: docPath,
		InitialLens:   sidecar.LensDataGrid,
		WorkspaceRoot: rootDir,
	})
	if err != nil {
		t.Fatalf("OpenSplitWindow failed: %v", err)
	}
	if winID == "" || winID == "win-main" {
		t.Fatalf("expected unique secondary window ID, got %q", winID)
	}

	// React StrictMode double-mount calls GetWindowBootstrap twice; must remain idempotent.
	first, err := winSvc.GetWindowBootstrap(ctx, winID)
	if err != nil || first == nil {
		t.Fatalf("first GetWindowBootstrap failed: dto=%+v err=%v", first, err)
	}
	second, err := winSvc.GetWindowBootstrap(ctx, winID)
	if err != nil || second == nil {
		t.Fatalf("second GetWindowBootstrap failed: dto=%+v err=%v", second, err)
	}

	for _, got := range []*wailsapi.WindowBootstrapDTO{first, second} {
		if got.WindowID != winID {
			t.Errorf("WindowID = %q, want %q", got.WindowID, winID)
		}
		if got.CanonicalPath != docPath {
			t.Errorf("CanonicalPath = %q, want %q", got.CanonicalPath, docPath)
		}
		if got.InitialLens != sidecar.LensDataGrid {
			t.Errorf("InitialLens = %q, want %q", got.InitialLens, sidecar.LensDataGrid)
		}
		if got.WorkspaceRoot != rootDir {
			t.Errorf("WorkspaceRoot = %q, want %q", got.WorkspaceRoot, rootDir)
		}
	}

	// Default InitialLens falls back to LensDocument when omitted.
	winIDDefault, err := winSvc.OpenSplitWindow(ctx, wailsapi.SplitWindowRequest{
		CanonicalPath: docPath,
	})
	if err != nil {
		t.Fatalf("OpenSplitWindow default lens failed: %v", err)
	}
	defBoot, err := winSvc.GetWindowBootstrap(ctx, winIDDefault)
	if err != nil || defBoot == nil {
		t.Fatalf("GetWindowBootstrap default failed: dto=%+v err=%v", defBoot, err)
	}
	if defBoot.InitialLens != sidecar.LensDocument {
		t.Errorf("default InitialLens = %q, want %q", defBoot.InitialLens, sidecar.LensDocument)
	}
}

func TestWindowService_MultiWindowSubscriberBroadcastAndCleanup(t *testing.T) {
	ctx := context.Background()
	rootDir, emitter, mgr, winSvc, _, sessSvc := newTestCoordinator(t)
	docPath := writeTestMarkdown(t, rootDir, "shared.md", "# Shared\n\nBody\n")

	win2, err := winSvc.OpenSplitWindow(ctx, wailsapi.SplitWindowRequest{
		CanonicalPath: docPath,
		InitialLens:   sidecar.LensDataGrid,
	})
	if err != nil {
		t.Fatalf("OpenSplitWindow: %v", err)
	}

	dto1, err := sessSvc.OpenFile(ctx, docPath, "win-main")
	if err != nil {
		t.Fatalf("OpenFile win-main: %v", err)
	}
	if dto1.SubscriberCount != 1 {
		t.Fatalf("SubscriberCount after 1st open = %d, want 1", dto1.SubscriberCount)
	}

	emitter.clear()
	dto2, err := sessSvc.OpenFile(ctx, docPath, win2)
	if err != nil {
		t.Fatalf("OpenFile win-2: %v", err)
	}
	if dto2.SessionID != dto1.SessionID {
		t.Fatalf("expected shared sessionId %q, got %q", dto1.SessionID, dto2.SessionID)
	}
	if dto2.SubscriberCount != 2 {
		t.Fatalf("SubscriberCount after 2nd open = %d, want 2", dto2.SubscriberCount)
	}

	if _, joinDTO, ok := emitter.lastSessionEvent("session:subscribers"); !ok || joinDTO == nil {
		t.Fatalf("expected session:subscribers broadcast when 2nd window joined")
	} else if joinDTO.SubscriberCount != 2 {
		t.Fatalf("join broadcast SubscriberCount = %d, want 2", joinDTO.SubscriberCount)
	}

	// Closing secondary window reduces SubscriberCount 2 -> 1 and notifies remaining window.
	emitter.clear()
	if err := wailsapi.CleanupWindow(winSvc, ctx, win2); err != nil {
		t.Fatalf("CleanupWindow(%s): %v", win2, err)
	}
	if boot, err := winSvc.GetWindowBootstrap(ctx, win2); err != nil || boot != nil {
		t.Fatalf("expected bootstrap cleared after CleanupWindow, got (%+v, %v)", boot, err)
	}

	if _, leaveDTO, ok := emitter.lastSessionEvent("session:subscribers"); !ok || leaveDTO == nil {
		t.Fatalf("expected session:subscribers broadcast after secondary window close")
	} else if leaveDTO.SubscriberCount != 1 {
		t.Fatalf("leave broadcast SubscriberCount = %d, want 1", leaveDTO.SubscriberCount)
	}

	// Closing primary window reduces SubscriberCount 1 -> 0 and evicts session cleanly.
	emitter.clear()
	if err := mgr.CloseWindowSubscribers(ctx, "win-main"); err != nil {
		t.Fatalf("CloseWindowSubscribers(win-main): %v", err)
	}
	if emitter.countByName("session:subscribers") != 0 || emitter.countByName("session:updated") != 0 {
		t.Fatalf("did not expect session:subscribers or session:updated when last subscriber closed")
	}
	if _, err := sessSvc.Save(ctx, dto1.SessionID); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound after all subscribers closed, got %v", err)
	}
}

func TestWorkspaceService_RenameFileCoordinatesDirtyMultiWindowSession(t *testing.T) {
	ctx := context.Background()
	rootDir, emitter, _, _, wsSvc, sessSvc := newTestCoordinator(t)
	oldPath := writeTestMarkdown(t, rootDir, "draft.md", "# Draft\n\nInitial\n")

	dto1, err := sessSvc.OpenFile(ctx, oldPath, "win-main")
	if err != nil {
		t.Fatalf("OpenFile win-main: %v", err)
	}
	if _, err := sessSvc.OpenFile(ctx, oldPath, "win-2"); err != nil {
		t.Fatalf("OpenFile win-2: %v", err)
	}

	// Persist sidecar preference to verify sidecar relocation alongside rename.
	gridLens := sidecar.LensDataGrid
	if _, err := sessSvc.UpdateUIState(ctx, dto1.SessionID, sidecar.UIStatePatch{
		ActiveLens: &gridLens,
	}); err != nil {
		t.Fatalf("UpdateUIState: %v", err)
	}

	const editedMarkdown = "# Draft\n\nUnsaved RAM edit\n"
	dirtyDTO, err := sessSvc.ReplaceRawMarkdown(ctx, dto1.SessionID, dto1.Revision, editedMarkdown)
	if err != nil {
		t.Fatalf("ReplaceRawMarkdown: %v", err)
	}
	if !dirtyDTO.Dirty || dirtyDTO.Revision != 2 {
		t.Fatalf("expected dirty rev 2, got dirty=%v rev=%d", dirtyDTO.Dirty, dirtyDTO.Revision)
	}

	emitter.clear()
	newCanon, err := wsSvc.RenameFile(ctx, rootDir, "draft.md", "renamed.md")
	if err != nil {
		t.Fatalf("RenameFile failed: %v", err)
	}

	// Give fsnotify debounce window time to fire if watcher was NOT properly stopped.
	time.Sleep(60 * time.Millisecond)

	if emitter.countByName("session:orphaned") != 0 {
		t.Fatalf("expected 0 session:orphaned events during coordinated rename, got %d", emitter.countByName("session:orphaned"))
	}

	if _, err := os.Stat(oldPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected old file %q removed, stat err=%v", oldPath, err)
	}
	if _, err := os.Stat(newCanon); err != nil {
		t.Fatalf("expected renamed file %q on disk, stat err=%v", newCanon, err)
	}

	_, updDTO, ok := emitter.lastSessionEvent("session:updated")
	if !ok || updDTO == nil {
		t.Fatalf("expected session:updated event after RenameFile")
	}
	if updDTO.CanonicalPath != newCanon || updDTO.FileName != "renamed.md" {
		t.Errorf("updated path/name = (%q, %q), want (%q, %q)", updDTO.CanonicalPath, updDTO.FileName, newCanon, "renamed.md")
	}
	if !updDTO.Dirty || updDTO.Revision != dirtyDTO.Revision {
		t.Errorf("expected dirty=%v rev=%d preserved, got dirty=%v rev=%d", true, dirtyDTO.Revision, updDTO.Dirty, updDTO.Revision)
	}
	if updDTO.RawMarkdown != editedMarkdown {
		t.Errorf("RawMarkdown = %q, want %q", updDTO.RawMarkdown, editedMarkdown)
	}
	if updDTO.SubscriberCount != 2 {
		t.Errorf("SubscriberCount = %d, want 2", updDTO.SubscriberCount)
	}
	if updDTO.UIState.CanonicalPath != newCanon || updDTO.UIState.ActiveLens != sidecar.LensDataGrid {
		t.Errorf("UIState not relocated cleanly: %+v", updDTO.UIState)
	}
}

func TestWorkspaceService_DeleteFileBlocksDirtyAndClosesCleanSession(t *testing.T) {
	ctx := context.Background()
	rootDir, emitter, _, _, wsSvc, sessSvc := newTestCoordinator(t)
	docPath := writeTestMarkdown(t, rootDir, "remove-me.md", "# Remove\n")

	dto, err := sessSvc.OpenFile(ctx, docPath, "win-main")
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}

	// Dirty open session must block deletion with ErrDirtySessionActive.
	dirtyDTO, err := sessSvc.ReplaceRawMarkdown(ctx, dto.SessionID, dto.Revision, "# Remove\n\nDirty\n")
	if err != nil {
		t.Fatalf("ReplaceRawMarkdown: %v", err)
	}
	if err := wsSvc.DeleteFile(ctx, rootDir, "remove-me.md"); !errors.Is(err, wailsapi.ErrDirtySessionActive) {
		t.Fatalf("expected ErrDirtySessionActive on dirty DeleteFile, got %v", err)
	}
	if _, err := os.Stat(docPath); err != nil {
		t.Fatalf("dirty DeleteFile must keep file on disk, stat err=%v", err)
	}

	// Save to clear dirty state, then delete cleanly.
	if _, err := sessSvc.Save(ctx, dirtyDTO.SessionID); err != nil {
		t.Fatalf("Save: %v", err)
	}
	emitter.clear()

	if err := wsSvc.DeleteFile(ctx, rootDir, "remove-me.md"); err != nil {
		t.Fatalf("clean DeleteFile failed: %v", err)
	}

	time.Sleep(60 * time.Millisecond)

	if _, err := os.Stat(docPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected deleted file removed from disk, stat err=%v", err)
	}
	if emitter.countByName("session:orphaned") != 0 {
		t.Fatalf("expected 0 session:orphaned events on coordinated delete, got %d", emitter.countByName("session:orphaned"))
	}
	closedEv, closedDTO, ok := emitter.lastSessionEvent("session:closed")
	if !ok || closedDTO == nil {
		t.Fatalf("expected session:closed event after clean DeleteFile")
	}
	if closedEv.SessionID != dto.SessionID || closedDTO.SessionID != dto.SessionID {
		t.Errorf("closed SessionID = (%q, %q), want %q", closedEv.SessionID, closedDTO.SessionID, dto.SessionID)
	}

	// Session must already be evicted.
	if _, err := sessSvc.Save(ctx, dto.SessionID); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound after DeleteFile eviction, got %v", err)
	}
}
