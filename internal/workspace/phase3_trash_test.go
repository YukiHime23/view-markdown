package workspace_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/fsatomic"
	"github.com/antigravity/mdui/internal/session"
	"github.com/antigravity/mdui/internal/sidecar"
	"github.com/antigravity/mdui/internal/wailsapi"
	"github.com/antigravity/mdui/internal/workspace"
)

type mockTrashMover struct {
	mu       sync.Mutex
	trashDir string
	moved    []string
	err      error
}

func (m *mockTrashMover) MoveToTrash(absPath string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.moved = append(m.moved, absPath)
	if m.trashDir != "" {
		dst := filepath.Join(m.trashDir, filepath.Base(absPath))
		return os.Rename(absPath, dst)
	}
	return os.Remove(absPath)
}

func (m *mockTrashMover) paths() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.moved))
	copy(out, m.moved)
	return out
}

type trashTestEmitter struct {
	mu     sync.Mutex
	events []string
}

func (e *trashTestEmitter) Emit(eventName string, _ any) {
	e.mu.Lock()
	e.events = append(e.events, eventName)
	e.mu.Unlock()
}

func (e *trashTestEmitter) hasEvent(name string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, ev := range e.events {
		if ev == name {
			return true
		}
	}
	return false
}

func TestDeleteFileWithTrash_ContainmentAndMockMover(t *testing.T) {
	root := t.TempDir()
	outsideDir := t.TempDir()
	trashDir := t.TempDir()

	// Create valid nested file, directory, and outside file.
	nestedFile := filepath.Join(root, "notes", "spec.md")
	if err := os.MkdirAll(filepath.Dir(nestedFile), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(nestedFile, []byte("# Spec\n"), 0o644); err != nil {
		t.Fatalf("WriteFile nested: %v", err)
	}

	subDir := filepath.Join(root, "folder")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("MkdirAll subDir: %v", err)
	}

	outsideFile := filepath.Join(outsideDir, "secret.md")
	if err := os.WriteFile(outsideFile, []byte("# Secret\n"), 0o644); err != nil {
		t.Fatalf("WriteFile outside: %v", err)
	}

	mover := &mockTrashMover{trashDir: trashDir}

	// 1. Reject traversal, absolute path, directory, missing file without invoking mover.
	rejectCases := []struct {
		name    string
		relPath string
		wantErr error
	}{
		{name: "parent_escape", relPath: "../secret.md", wantErr: workspace.ErrPathEscape},
		{name: "nested_parent_escape", relPath: "notes/../../secret.md", wantErr: workspace.ErrPathEscape},
		{name: "backslash_escape", relPath: `notes\..\..\secret.md`, wantErr: workspace.ErrPathEscape},
		{name: "absolute_path", relPath: outsideFile, wantErr: workspace.ErrPathEscape},
		{name: "directory_target", relPath: "folder", wantErr: workspace.ErrInvalidName},
		{name: "root_dot", relPath: ".", wantErr: workspace.ErrInvalidName},
		{name: "empty_path", relPath: "", wantErr: workspace.ErrInvalidName},
		{name: "missing_file", relPath: "notes/missing.md", wantErr: workspace.ErrNotFound},
	}

	for _, tc := range rejectCases {
		t.Run(tc.name, func(t *testing.T) {
			err := workspace.DeleteFileWithTrash(root, tc.relPath, mover)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("DeleteFileWithTrash(%q) err = %v, want %v", tc.relPath, err, tc.wantErr)
			}
			if len(mover.paths()) != 0 {
				t.Fatalf("mover should not have been called for rejected path %q", tc.relPath)
			}
		})
	}

	// Symlink escape check (skip if symlinks unsupported on host).
	symlinkPath := filepath.Join(root, "escape-link.md")
	if err := os.Symlink(outsideFile, symlinkPath); err == nil {
		err := workspace.DeleteFileWithTrash(root, "escape-link.md", mover)
		if !errors.Is(err, workspace.ErrPathEscape) {
			t.Fatalf("symlink escape err = %v, want ErrPathEscape", err)
		}
		if len(mover.paths()) != 0 {
			t.Fatal("mover called on symlink escape")
		}
		if _, statErr := os.Stat(outsideFile); statErr != nil {
			t.Fatalf("outside target should remain untouched: %v", statErr)
		}
	}

	// 2. Valid delete calls mover with canonical target path and moves file to isolated trashDir.
	if err := workspace.DeleteFileWithTrash(root, "notes/spec.md", mover); err != nil {
		t.Fatalf("valid DeleteFileWithTrash failed: %v", err)
	}
	moved := mover.paths()
	if len(moved) != 1 {
		t.Fatalf("expected 1 moved call, got %d", len(moved))
	}
	if _, err := os.Stat(nestedFile); !os.IsNotExist(err) {
		t.Fatalf("expected %s removed from workspace, err=%v", nestedFile, err)
	}
	if _, err := os.Stat(filepath.Join(trashDir, "spec.md")); err != nil {
		t.Fatalf("expected spec.md in isolated mock trashDir: %v", err)
	}

	// 3. Mover error propagation.
	failFile := filepath.Join(root, "fail.md")
	if err := os.WriteFile(failFile, []byte("# Fail\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("mock trash failure")
	failMover := &mockTrashMover{err: boom}
	if err := workspace.DeleteFileWithTrash(root, "fail.md", failMover); !errors.Is(err, boom) {
		t.Fatalf("expected wrapped boom error, got %v", err)
	}
	if _, err := os.Stat(failFile); err != nil {
		t.Fatalf("file should still exist when mover fails: %v", err)
	}
}

func TestWorkspaceServiceDeleteFile_SessionCoordinationWithMockTrash(t *testing.T) {
	ctx := context.Background()
	wsRoot := t.TempDir()
	trashDir := t.TempDir()

	dirtyDoc := filepath.Join(wsRoot, "dirty.md")
	cleanDoc := filepath.Join(wsRoot, "clean.md")
	unopenedDoc := filepath.Join(wsRoot, "unopened.md")
	for _, p := range []string{dirtyDoc, cleanDoc, unopenedDoc} {
		if err := os.WriteFile(p, []byte("# Doc\n\nInitial.\n"), 0o644); err != nil {
			t.Fatalf("WriteFile %s: %v", p, err)
		}
	}

	files := fsatomic.NewOSAtomicStore(0, 0)
	store := sidecar.NewMemoryStateStore()
	emitter := &trashTestEmitter{}
	broadcaster := wailsapi.NewBroadcasterWithEmitter(emitter)
	cfg := &config.Config{
		AssetRelDir:      config.DefaultAssetRelDir,
		MaxRichFileBytes: config.DefaultMaxRichFileBytes,
		AutosaveDebounce: 50,
	}
	mgr := session.NewManager(cfg, files, store, broadcaster)
	t.Cleanup(func() {
		_ = mgr.CloseAll(context.Background())
		_ = store.Close()
	})

	sessSvc := wailsapi.NewSessionService(mgr)
	wsSvc := wailsapi.NewWorkspaceService(cfg, store, mgr, nil)
	mover := &mockTrashMover{trashDir: trashDir}
	wailsapi.AttachTrashMover(wsSvc, mover)

	// Open dirtyDoc and make an unsaved edit.
	dirtyView, err := sessSvc.OpenFile(ctx, dirtyDoc, "win-1")
	if err != nil {
		t.Fatalf("OpenFile dirtyDoc: %v", err)
	}
	dirtyView, err = sessSvc.AppendTemplate(ctx, dirtyView.SessionID, dirtyView.Revision, "Unsaved paragraph.")
	if err != nil {
		t.Fatalf("AppendTemplate dirtyDoc: %v", err)
	}
	if !dirtyView.Dirty {
		t.Fatal("expected dirtyView.Dirty == true")
	}

	// Attempt to delete dirty open file -> ErrDirtySessionActive, mover NOT called, file stays on disk.
	if err := wsSvc.DeleteFile(ctx, wsRoot, "dirty.md"); !errors.Is(err, wailsapi.ErrDirtySessionActive) {
		t.Fatalf("DeleteFile dirty open doc: got %v, want ErrDirtySessionActive", err)
	}
	if len(mover.paths()) != 0 {
		t.Fatal("mock trash mover must not be called when dirty session blocks delete")
	}
	if _, err := os.Stat(dirtyDoc); err != nil {
		t.Fatalf("dirty.md must still exist on disk: %v", err)
	}

	// Open cleanDoc (leave clean) -> DeleteFile closes open session cleanly and trashes file.
	cleanView, err := sessSvc.OpenFile(ctx, cleanDoc, "win-1")
	if err != nil {
		t.Fatalf("OpenFile cleanDoc: %v", err)
	}
	if cleanView.Dirty {
		t.Fatal("expected cleanView.Dirty == false")
	}

	if err := wsSvc.DeleteFile(ctx, wsRoot, "clean.md"); err != nil {
		t.Fatalf("DeleteFile clean open doc failed: %v", err)
	}
	if !emitter.hasEvent("session:closed") {
		t.Fatal("expected session:closed event after deleting clean open file")
	}
	if _, err := os.Stat(cleanDoc); !os.IsNotExist(err) {
		t.Fatalf("expected clean.md moved to trash, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(trashDir, "clean.md")); err != nil {
		t.Fatalf("expected clean.md in isolated mock trashDir: %v", err)
	}

	// Verify closed session rejects further mutations.
	if _, err := sessSvc.AppendTemplate(ctx, cleanView.SessionID, cleanView.Revision, "after delete"); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound for deleted open session, got %v", err)
	}

	// Delete unopened file directly via WorkspaceService.
	if err := wsSvc.DeleteFile(ctx, wsRoot, "unopened.md"); err != nil {
		t.Fatalf("DeleteFile unopened.md failed: %v", err)
	}
	if len(mover.paths()) != 2 {
		t.Fatalf("expected 2 trashed files total, got %d", len(mover.paths()))
	}
}
