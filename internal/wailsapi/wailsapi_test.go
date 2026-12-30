package wailsapi_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/fsatomic"
	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/session"
	"github.com/antigravity/mdui/internal/sidecar"
	"github.com/antigravity/mdui/internal/wailsapi"
)

type recordedEvent struct {
	name    string
	payload any
}

type fakeEmitter struct {
	mu     sync.Mutex
	events []recordedEvent
}

func (f *fakeEmitter) Emit(eventName string, payload any) {
	f.mu.Lock()
	f.events = append(f.events, recordedEvent{name: eventName, payload: payload})
	f.mu.Unlock()
}

func (f *fakeEmitter) snapshot() []recordedEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]recordedEvent, len(f.events))
	copy(out, f.events)
	return out
}

type fakeSessionManager struct {
	openCalled       bool
	openPath         string
	openWindowID     string
	openDTO          *session.SessionViewDTO
	openErr          error

	applyCalled   bool
	applySessID   string
	applyBaseRev  uint64
	applyOp       mdpatch.MutationOp
	applyDTO      *session.SessionViewDTO
	applyErr      error

	uiCalled   bool
	uiSessID   string
	uiPatch    sidecar.UIStatePatch
	uiResult   *sidecar.DocumentUIState
	uiErr      error

	saveCalled  bool
	saveSessID  string
	saveReceipt *session.SaveReceiptDTO
	saveErr     error

	autoSaveCalled  bool
	autoSaveSessID  string
	autoSaveEnabled bool
	autoSaveErr     error

	conflictCalled bool
	conflictSessID string
	conflictAction session.ConflictAction
	conflictDTO    *session.SessionViewDTO
	conflictDiff   *session.DiffPayload
	conflictErr    error

	undoCalled bool
	undoSessID string
	undoDTO    *session.SessionViewDTO
	undoErr    error

	redoCalled bool
	redoSessID string
	redoDTO    *session.SessionViewDTO
	redoErr    error

	closeCalled   bool
	closeSessID   string
	closeWindowID string
	closeErr      error

	sessionDirs map[string]string
}

func (f *fakeSessionManager) Open(_ context.Context, path string, subscriberWindowID string) (*session.SessionViewDTO, error) {
	f.openCalled = true
	f.openPath = path
	f.openWindowID = subscriberWindowID
	return f.openDTO, f.openErr
}

func (f *fakeSessionManager) ApplyMutation(_ context.Context, sessionID string, baseRev uint64, op mdpatch.MutationOp) (*session.SessionViewDTO, error) {
	f.applyCalled = true
	f.applySessID = sessionID
	f.applyBaseRev = baseRev
	f.applyOp = op
	return f.applyDTO, f.applyErr
}

func (f *fakeSessionManager) UpdateUIState(_ context.Context, sessionID string, patch sidecar.UIStatePatch) (*sidecar.DocumentUIState, error) {
	f.uiCalled = true
	f.uiSessID = sessionID
	f.uiPatch = patch
	return f.uiResult, f.uiErr
}

func (f *fakeSessionManager) Save(_ context.Context, sessionID string) (*session.SaveReceiptDTO, error) {
	f.saveCalled = true
	f.saveSessID = sessionID
	return f.saveReceipt, f.saveErr
}

func (f *fakeSessionManager) SetAutoSave(_ context.Context, sessionID string, enabled bool) error {
	f.autoSaveCalled = true
	f.autoSaveSessID = sessionID
	f.autoSaveEnabled = enabled
	return f.autoSaveErr
}

func (f *fakeSessionManager) ResolveExternalConflict(_ context.Context, sessionID string, action session.ConflictAction) (*session.SessionViewDTO, *session.DiffPayload, error) {
	f.conflictCalled = true
	f.conflictSessID = sessionID
	f.conflictAction = action
	return f.conflictDTO, f.conflictDiff, f.conflictErr
}

func (f *fakeSessionManager) Undo(_ context.Context, sessionID string) (*session.SessionViewDTO, error) {
	f.undoCalled = true
	f.undoSessID = sessionID
	return f.undoDTO, f.undoErr
}

func (f *fakeSessionManager) Redo(_ context.Context, sessionID string) (*session.SessionViewDTO, error) {
	f.redoCalled = true
	f.redoSessID = sessionID
	return f.redoDTO, f.redoErr
}

func (f *fakeSessionManager) AllowedRootsForSession(string) ([]string, bool) {
	return nil, false
}

func (f *fakeSessionManager) RegisterWorkspaceRoot(string, string) error {
	return nil
}

func (f *fakeSessionManager) SessionDir(sessionID string) (string, bool) {
	if f.sessionDirs == nil {
		return "", false
	}
	dir, ok := f.sessionDirs[sessionID]
	return dir, ok
}

func (f *fakeSessionManager) CloseSubscriber(_ context.Context, sessionID string, subscriberWindowID string) error {
	f.closeCalled = true
	f.closeSessID = sessionID
	f.closeWindowID = subscriberWindowID
	return f.closeErr
}

func (f *fakeSessionManager) CloseAll(context.Context) error {
	return nil
}

type fakeDialogProvider struct {
	filePath string
	fileErr  error
	dirPath  string
	dirErr   error
}

func (f *fakeDialogProvider) PickMarkdownFile(context.Context) (string, error) {
	return f.filePath, f.fileErr
}

func (f *fakeDialogProvider) PickWorkspaceFolder(context.Context) (string, error) {
	return f.dirPath, f.dirErr
}

type failingRecentStore struct {
	sidecar.StateStore
	touchErr  error
	listErr   error
	relocErr  error
}

func (f *failingRecentStore) TouchRecent(ctx context.Context, entry sidecar.RecentWorkspace) error {
	if f.touchErr != nil {
		return f.touchErr
	}
	return f.StateStore.TouchRecent(ctx, entry)
}

func (f *failingRecentStore) ListRecent(ctx context.Context, limit int) ([]sidecar.RecentWorkspace, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.StateStore.ListRecent(ctx, limit)
}

func (f *failingRecentStore) Relocate(ctx context.Context, oldPath, newPath string) error {
	if f.relocErr != nil {
		return f.relocErr
	}
	return f.StateStore.Relocate(ctx, oldPath, newPath)
}

func TestWailsBroadcaster(t *testing.T) {
	var nilB *wailsapi.WailsBroadcaster
	nilB.Emit("session:updated", "ignored")

	b := wailsapi.NewWailsBroadcaster(nil)
	b.Emit("session:updated", "no-panic-when-app-nil")

	emitter := &fakeEmitter{}
	b.SetEmitter(emitter)
	b.Emit("", "empty-name-ignored")
	b.Emit("session:updated", map[string]string{"id": "s1"})

	events := emitter.snapshot()
	if len(events) != 1 {
		t.Fatalf("expected 1 emitted event, got %d", len(events))
	}
	if events[0].name != "session:updated" {
		t.Fatalf("unexpected event name: %q", events[0].name)
	}

	b2 := wailsapi.NewBroadcasterWithEmitter(emitter)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			b2.Emit("session:saved", idx)
		}(i)
	}
	wg.Wait()

	if got := len(emitter.snapshot()); got != 9 {
		t.Fatalf("expected 9 total events, got %d", got)
	}
}

func TestSessionServiceForwardingAndErrors(t *testing.T) {
	ctx := context.Background()

	unwired := wailsapi.NewSessionService(nil)
	if _, err := unwired.OpenFile(ctx, "a.md", "main"); !errors.Is(err, wailsapi.ErrSessionManagerUnavailable) {
		t.Fatalf("expected ErrSessionManagerUnavailable, got %v", err)
	}

	wantDTO := &session.SessionViewDTO{
		SessionID:   "sess-1",
		FileName:    "notes.md",
		Revision:    2,
		RawMarkdown: "# Hello",
	}
	wantReceipt := &session.SaveReceiptDTO{
		SessionID: "sess-1",
		Revision:  2,
		SHA256:    "abc123",
	}
	wantDiff := &session.DiffPayload{
		SessionID:     "sess-1",
		DiskContent:   "disk",
		MemoryContent: "mem",
	}
	wantUI := &sidecar.DocumentUIState{
		CanonicalPath: "/tmp/notes.md",
		ActiveLens:    sidecar.LensRaw,
	}

	mgr := &fakeSessionManager{
		openDTO:     wantDTO,
		applyDTO:    wantDTO,
		uiResult:    wantUI,
		saveReceipt: wantReceipt,
		conflictDTO: wantDTO,
		conflictDiff: wantDiff,
		undoDTO:     wantDTO,
		redoDTO:     wantDTO,
	}

	svc := wailsapi.NewSessionService(nil)
	wailsapi.AttachSessionManager(svc, mgr)

	if svc.ServiceName() != "SessionService" {
		t.Fatalf("unexpected service name %q", svc.ServiceName())
	}

	gotOpen, err := svc.OpenFile(ctx, "/tmp/notes.md", "win-1")
	if err != nil || gotOpen != wantDTO || !mgr.openCalled || mgr.openPath != "/tmp/notes.md" || mgr.openWindowID != "win-1" {
		t.Fatalf("OpenFile mismatch: dto=%v err=%v mgr=%+v", gotOpen, err, mgr)
	}

	gotReplace, err := svc.ReplaceRawMarkdown(ctx, "sess-1", 1, "# Updated")
	if err != nil || gotReplace != wantDTO || !mgr.applyCalled || mgr.applySessID != "sess-1" || mgr.applyBaseRev != 1 {
		t.Fatalf("ReplaceRawMarkdown mismatch: dto=%v err=%v mgr=%+v", gotReplace, err, mgr)
	}
	op, ok := mgr.applyOp.(mdpatch.ReplaceFullDocumentOp)
	if !ok || op.RawMarkdown != "# Updated" {
		t.Fatalf("expected ReplaceFullDocumentOp{RawMarkdown: '# Updated'}, got %#v", mgr.applyOp)
	}

	lens := sidecar.LensRaw
	gotUI, err := svc.UpdateUIState(ctx, "sess-1", sidecar.UIStatePatch{ActiveLens: &lens})
	if err != nil || gotUI != wantUI || !mgr.uiCalled || mgr.uiSessID != "sess-1" {
		t.Fatalf("UpdateUIState mismatch: ui=%v err=%v", gotUI, err)
	}

	gotSave, err := svc.Save(ctx, "sess-1")
	if err != nil || gotSave != wantReceipt || !mgr.saveCalled || mgr.saveSessID != "sess-1" {
		t.Fatalf("Save mismatch: receipt=%v err=%v", gotSave, err)
	}

	if err := svc.SetAutoSave(ctx, "sess-1", true); err != nil || !mgr.autoSaveCalled || !mgr.autoSaveEnabled {
		t.Fatalf("SetAutoSave mismatch: err=%v enabled=%v", err, mgr.autoSaveEnabled)
	}

	gotConflictDTO, gotDiff, err := svc.ResolveExternalConflict(ctx, "sess-1", session.ConflictInspectDiff)
	if err != nil || gotConflictDTO != wantDTO || gotDiff != wantDiff || mgr.conflictAction != session.ConflictInspectDiff {
		t.Fatalf("ResolveExternalConflict mismatch: dto=%v diff=%v err=%v", gotConflictDTO, gotDiff, err)
	}

	gotUndo, err := svc.Undo(ctx, "sess-1")
	if err != nil || gotUndo != wantDTO || !mgr.undoCalled {
		t.Fatalf("Undo mismatch: dto=%v err=%v", gotUndo, err)
	}

	gotRedo, err := svc.Redo(ctx, "sess-1")
	if err != nil || gotRedo != wantDTO || !mgr.redoCalled {
		t.Fatalf("Redo mismatch: dto=%v err=%v", gotRedo, err)
	}

	if err := svc.CloseTab(ctx, "sess-1", "win-1"); err != nil || !mgr.closeCalled || mgr.closeWindowID != "win-1" {
		t.Fatalf("CloseTab mismatch: err=%v", err)
	}

	// Verify error propagation.
	sentinel := errors.New("boom")
	mgr.applyErr = sentinel
	if _, err := svc.ReplaceRawMarkdown(ctx, "sess-1", 2, "x"); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error propagation, got %v", err)
	}
}

func TestWorkspaceServiceOperationsAndSidecarRelocation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	store := sidecar.NewMemoryStateStore()
	defer store.Close()

	cfg := &config.Config{AssetRelDir: "assets"}
	dialogs := &fakeDialogProvider{
		filePath: filepath.Join(root, "picked.md"),
		dirPath:  root,
	}

	svc := wailsapi.NewWorkspaceService(cfg, nil, nil, dialogs)
	wailsapi.AttachWorkspaceDeps(svc, store, nil, nil, []string{filepath.Join(root, "startup.md")})

	if svc.ServiceName() != "WorkspaceService" {
		t.Fatalf("unexpected service name %q", svc.ServiceName())
	}

	startup, err := svc.GetStartupPaths(ctx)
	if err != nil || len(startup) != 1 || startup[0] != filepath.Join(root, "startup.md") {
		t.Fatalf("GetStartupPaths mismatch: %v, err=%v", startup, err)
	}
	// Idempotent on second call (React StrictMode compatibility).
	startup2, err := svc.GetStartupPaths(ctx)
	if err != nil || !reflect.DeepEqual(startup, startup2) {
		t.Fatalf("GetStartupPaths should be idempotent: %v vs %v (err=%v)", startup, startup2, err)
	}

	// CreateFile & OpenWorkspace
	createdPath, err := svc.CreateFile(ctx, root, "notes/todo")
	if err != nil {
		t.Fatalf("CreateFile failed: %v", err)
	}
	if filepath.Ext(createdPath) != ".md" {
		t.Fatalf("expected .md extension, got %q", createdPath)
	}

	tree, err := svc.OpenWorkspace(ctx, root)
	if err != nil {
		t.Fatalf("OpenWorkspace failed: %v", err)
	}
	if !tree.IsDir || len(tree.Children) != 1 {
		t.Fatalf("unexpected workspace tree: %+v", tree)
	}

	recent, err := svc.ListRecent(ctx, 10)
	if err != nil {
		t.Fatalf("ListRecent failed: %v", err)
	}
	if len(recent) != 1 || recent[0].EntryKind != "folder" || recent[0].CanonicalPath != tree.AbsPath {
		t.Fatalf("expected folder recent entry %q, got %+v", tree.AbsPath, recent)
	}

	filteredTree, err := svc.GetTree(ctx, root, "todo")
	if err != nil || len(filteredTree.Children) != 1 {
		t.Fatalf("GetTree filter failed: tree=%+v err=%v", filteredTree, err)
	}

	// Seed sidecar UI state for createdPath, then RenameFile and confirm sidecar.Relocate moved it.
	if err := store.Save(ctx, sidecar.DocumentUIState{
		CanonicalPath:   createdPath,
		LastContentHash: "hash-1",
		ActiveLens:      sidecar.LensKanban,
		KanbanHeadingLv: 2,
		UpdatedAt:       time.Now().UTC(),
	}); err != nil {
		t.Fatalf("store.Save failed: %v", err)
	}

	renamedPath, err := svc.RenameFile(ctx, root, "notes/todo.md", "notes/done.md")
	if err != nil {
		t.Fatalf("RenameFile failed: %v", err)
	}
	if oldState, err := store.Get(ctx, createdPath); err != nil || oldState != nil {
		t.Fatalf("expected old sidecar state removed, got state=%v err=%v", oldState, err)
	}
	newState, err := store.Get(ctx, renamedPath)
	if err != nil || newState == nil || newState.ActiveLens != sidecar.LensKanban {
		t.Fatalf("expected relocated sidecar state at %q, got state=%+v err=%v", renamedPath, newState, err)
	}

	// DeleteFile
	if err := svc.DeleteFile(ctx, root, "notes/done.md"); err != nil {
		t.Fatalf("DeleteFile failed: %v", err)
	}
	if _, err := os.Stat(renamedPath); !os.IsNotExist(err) {
		t.Fatalf("expected deleted file to not exist, stat err=%v", err)
	}

	// Dialog forwarding
	pickedFile, err := svc.PickMarkdownFile(ctx)
	if err != nil || pickedFile != dialogs.filePath {
		t.Fatalf("PickMarkdownFile mismatch: %q, err=%v", pickedFile, err)
	}
	pickedDir, err := svc.PickWorkspaceFolder(ctx)
	if err != nil || pickedDir != dialogs.dirPath {
		t.Fatalf("PickWorkspaceFolder mismatch: %q, err=%v", pickedDir, err)
	}
}

func TestWorkspaceServiceImportDroppedMediaIntegration(t *testing.T) {
	ctx := context.Background()
	wsDir := t.TempDir()
	extDir := t.TempDir()

	docPath := filepath.Join(wsDir, "doc.md")
	if err := os.WriteFile(docPath, []byte("# Title\n"), 0o644); err != nil {
		t.Fatalf("write doc.md: %v", err)
	}

	imgPath := filepath.Join(extDir, "diagram.png")
	// Minimal PNG header bytes.
	if err := os.WriteFile(imgPath, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, 0o644); err != nil {
		t.Fatalf("write diagram.png: %v", err)
	}

	cfg := &config.Config{
		AssetRelDir:      "assets",
		AutosaveDebounce: 500 * time.Millisecond,
		WatcherDebounce:  50 * time.Millisecond,
		MaxRichFileBytes: 5 * 1024 * 1024,
	}
	files := fsatomic.NewOSAtomicStore(200*time.Millisecond, 50*time.Millisecond)
	store := sidecar.NewMemoryStateStore()
	defer store.Close()

	mgr := session.NewManager(cfg, files, store, wailsapi.NewWailsBroadcaster(nil))
	defer func() { _ = mgr.CloseAll(context.Background()) }()

	dto, err := mgr.Open(ctx, docPath, "win-1")
	if err != nil {
		t.Fatalf("mgr.Open failed: %v", err)
	}

	svc := wailsapi.NewWorkspaceService(cfg, store, mgr, nil)
	imported, err := svc.ImportDroppedMedia(ctx, dto.SessionID, []string{imgPath})
	if err != nil {
		t.Fatalf("ImportDroppedMedia failed: %v", err)
	}
	if len(imported) != 1 || imported[0] != "./assets/diagram.png" {
		t.Fatalf("unexpected imported paths: %v", imported)
	}

	copiedPath := filepath.Join(wsDir, "assets", "diagram.png")
	if _, err := os.Stat(copiedPath); err != nil {
		t.Fatalf("expected copied image at %q: %v", copiedPath, err)
	}

	if _, err := svc.ImportDroppedMedia(ctx, "missing-session", []string{imgPath}); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound, got %v", err)
	}
}

func TestWorkspaceServiceErrorPropagation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	touchErr := errors.New("touch failed")
	listErr := errors.New("list failed")
	relocErr := errors.New("relocate failed")

	memStore := sidecar.NewMemoryStateStore()
	defer memStore.Close()

	failStore := &failingRecentStore{
		StateStore: memStore,
		touchErr:   touchErr,
		listErr:    listErr,
		relocErr:   relocErr,
	}

	svc := wailsapi.NewWorkspaceService(nil, failStore, nil, nil)

	if _, err := svc.OpenWorkspace(ctx, root); !errors.Is(err, touchErr) {
		t.Fatalf("expected touchErr from OpenWorkspace, got %v", err)
	}
	if _, err := svc.ListRecent(ctx, 5); !errors.Is(err, listErr) {
		t.Fatalf("expected listErr from ListRecent, got %v", err)
	}

	p, err := svc.CreateFile(ctx, root, "a.md")
	if err != nil {
		t.Fatalf("CreateFile: %v", err)
	}
	if err := memStore.Save(ctx, sidecar.DocumentUIState{
		CanonicalPath: p,
		ActiveLens:    sidecar.LensDocument,
		UpdatedAt:     time.Now().UTC(),
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := svc.RenameFile(ctx, root, "a.md", "b.md"); !errors.Is(err, relocErr) {
		t.Fatalf("expected relocErr from RenameFile, got %v", err)
	}

	// Unwired dialog & store checks.
	bare := wailsapi.NewWorkspaceService(nil, nil, nil, nil)
	if _, err := bare.ListRecent(ctx, 5); !errors.Is(err, wailsapi.ErrStoreUnavailable) {
		t.Fatalf("expected ErrStoreUnavailable, got %v", err)
	}
	if _, err := bare.PickMarkdownFile(ctx); !errors.Is(err, wailsapi.ErrDialogUnavailable) {
		t.Fatalf("expected ErrDialogUnavailable, got %v", err)
	}
	if _, err := bare.PickWorkspaceFolder(ctx); !errors.Is(err, wailsapi.ErrDialogUnavailable) {
		t.Fatalf("expected ErrDialogUnavailable, got %v", err)
	}
	if _, err := bare.ImportDroppedMedia(ctx, "s1", nil); !errors.Is(err, wailsapi.ErrSessionManagerUnavailable) {
		t.Fatalf("expected ErrSessionManagerUnavailable, got %v", err)
	}
}
