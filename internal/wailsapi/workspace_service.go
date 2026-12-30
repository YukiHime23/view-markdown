package wailsapi

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/fsatomic"
	"github.com/antigravity/mdui/internal/session"
	"github.com/antigravity/mdui/internal/sidecar"
	"github.com/antigravity/mdui/internal/workspace"
	"github.com/wailsapp/wails/v3/pkg/application"
)

var (
	// ErrStoreUnavailable indicates WorkspaceService has no configured sidecar.StateStore.
	ErrStoreUnavailable = errors.New("wailsapi: state store unavailable")

	// ErrDialogUnavailable indicates native file/folder dialogs are unavailable in this context.
	ErrDialogUnavailable = errors.New("wailsapi: native dialog unavailable")
)

// DialogProvider abstracts native file/folder selection dialogs for testing.
type DialogProvider interface {
	PickMarkdownFile(ctx context.Context) (string, error)
	PickWorkspaceFolder(ctx context.Context) (string, error)
}

// SessionPathRelocator is optionally implemented by session.Manager to coordinate
// in-RAM session relocation when a workspace file is renamed.
type SessionPathRelocator interface {
	RelocateOpenSession(ctx context.Context, oldPath string, renameFn func() (string, error)) (string, error)
}

// SessionDeleteCoordinator is optionally implemented by session.Manager to block
// dirty deletes and close clean open sessions before deleting a workspace file.
type SessionDeleteCoordinator interface {
	CloseOpenSessionForDelete(ctx context.Context, path string, deleteFn func() error) error
}

// WorkspaceService exposes workspace tree, file CRUD, media import, recent items,
// startup CLI paths, and native file/folder dialogs to the Wails v3 frontend.
type WorkspaceService struct {
	assetRelDir string
	dialogs     DialogProvider

	mu           sync.RWMutex
	store        sidecar.StateStore
	sessionMgr   session.Manager
	app          *application.App
	startupPaths []string
	trash        workspace.TrashMover
}

// NewWorkspaceService creates a WorkspaceService wired to cfg, store, sessionMgr, and optional dialogs.
func NewWorkspaceService(
	cfg *config.Config,
	store sidecar.StateStore,
	sessionMgr session.Manager,
	dialogs DialogProvider,
) *WorkspaceService {
	assetRelDir := config.DefaultAssetRelDir
	if cfg != nil && cfg.AssetRelDir != "" {
		assetRelDir = cfg.AssetRelDir
	}
	return &WorkspaceService{
		assetRelDir:  assetRelDir,
		store:        store,
		sessionMgr:   sessionMgr,
		dialogs:      dialogs,
		startupPaths: []string{},
		trash:        workspace.OSTrashMover{},
	}
}

// AttachTrashMover wires a custom workspace.TrashMover (for testing without touching OS Trash).
// It is a package-level function so Wails binding generation does not expose it to TypeScript.
func AttachTrashMover(svc *WorkspaceService, mover workspace.TrashMover) {
	if svc == nil {
		return
	}
	svc.mu.Lock()
	if mover == nil {
		svc.trash = workspace.OSTrashMover{}
	} else {
		svc.trash = mover
	}
	svc.mu.Unlock()
}

// AttachWorkspaceDeps wires store, sessionMgr, app, and startupPaths into svc after
// single-instance initialization. It is a package-level function so Wails binding
// generation does not expose internal Go types to TypeScript.
func AttachWorkspaceDeps(
	svc *WorkspaceService,
	store sidecar.StateStore,
	sessionMgr session.Manager,
	app *application.App,
	startupPaths []string,
) {
	if svc == nil {
		return
	}
	cloned := make([]string, 0, len(startupPaths))
	for _, p := range startupPaths {
		if p != "" {
			cloned = append(cloned, p)
		}
	}
	svc.mu.Lock()
	svc.store = store
	svc.sessionMgr = sessionMgr
	svc.app = app
	svc.startupPaths = cloned
	svc.mu.Unlock()
}

// ServiceName returns the Wails v3 service name.
func (w *WorkspaceService) ServiceName() string {
	return "WorkspaceService"
}

// GetStartupPaths returns the CLI startup file/folder paths supplied when the app launched.
func (w *WorkspaceService) GetStartupPaths(ctx context.Context) ([]string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if w == nil {
		return []string{}, nil
	}
	w.mu.RLock()
	out := slices.Clone(w.startupPaths)
	w.mu.RUnlock()
	if out == nil {
		return []string{}, nil
	}
	return out, nil
}

// OpenWorkspace scans dirPath and records it in recent workspaces as a folder.
func (w *WorkspaceService) OpenWorkspace(ctx context.Context, dirPath string) (*workspace.FileTreeNode, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	tree, err := workspace.ScanTree(dirPath, "")
	if err != nil {
		return nil, err
	}

	store := w.getStore()
	if store != nil {
		if err := store.TouchRecent(ctx, sidecar.RecentWorkspace{
			CanonicalPath: tree.AbsPath,
			EntryKind:     "folder",
			LastOpenedAt:  time.Now().UTC(),
		}); err != nil {
			return nil, err
		}
	}
	return tree, nil
}

// GetTree scans rootDir and filters Markdown files by filter.
func (w *WorkspaceService) GetTree(ctx context.Context, rootDir string, filter string) (*workspace.FileTreeNode, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return workspace.ScanTree(rootDir, filter)
}

// CreateFile creates a new Markdown file at relPath inside rootDir.
func (w *WorkspaceService) CreateFile(ctx context.Context, rootDir string, relPath string) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	return workspace.CreateMarkdownFile(rootDir, relPath)
}

// RenameFile renames oldRelPath to newRelPath inside rootDir, coordinates any open
// in-RAM session, and relocates sidecar UI state from the old canonical path to the new canonical path.
func (w *WorkspaceService) RenameFile(ctx context.Context, rootDir string, oldRelPath string, newRelPath string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	oldEval := resolveExistingFileCanonicalPath(rootDir, oldRelPath)
	osCanon := fsatomic.NewOSAtomicStore(0, 0)
	var oldOS string
	if oldEval != "" {
		if c, err := osCanon.Canonicalize(oldEval); err == nil {
			oldOS = c
		}
	}

	doRename := func() (string, error) {
		return workspace.RenameFile(rootDir, oldRelPath, newRelPath)
	}

	var (
		newCanon string
		err      error
	)
	mgr := w.getSessionManager()
	if relocator, ok := mgr.(SessionPathRelocator); ok && oldEval != "" {
		newCanon, err = relocator.RelocateOpenSession(ctx, oldEval, doRename)
	} else {
		newCanon, err = doRename()
	}
	if err != nil {
		return "", err
	}

	store := w.getStore()
	if store != nil && newCanon != "" {
		if oldEval != "" && oldEval != newCanon {
			if st, getErr := store.Get(ctx, oldEval); getErr == nil && st != nil {
				if err := store.Relocate(ctx, oldEval, newCanon); err != nil {
					return "", fmt.Errorf("wailsapi: file renamed to %q but relocate sidecar failed: %w", newCanon, err)
				}
				return newCanon, nil
			}
		}
		if oldOS != "" && oldOS != oldEval {
			newOS := newCanon
			if c, err := osCanon.Canonicalize(newCanon); err == nil {
				newOS = c
			}
			if oldOS != newOS {
				if st, getErr := store.Get(ctx, oldOS); getErr == nil && st != nil {
					if err := store.Relocate(ctx, oldOS, newOS); err != nil {
						return "", fmt.Errorf("wailsapi: file renamed to %q but relocate sidecar failed: %w", newCanon, err)
					}
				}
			}
		}
	}
	return newCanon, nil
}

// DeleteFile moves relPath inside rootDir to the OS Recycle Bin / Trash (or attached TrashMover),
// blocking deletion if an open session has unsaved edits and closing clean open sessions before removing.
func (w *WorkspaceService) DeleteFile(ctx context.Context, rootDir string, relPath string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	mover := w.getTrashMover()
	doDelete := func() error {
		return workspace.DeleteFileWithTrash(rootDir, relPath, mover)
	}

	targetPath := resolveContainedRegularFilePath(rootDir, relPath)
	mgr := w.getSessionManager()
	if coordinator, ok := mgr.(SessionDeleteCoordinator); ok && targetPath != "" {
		err := coordinator.CloseOpenSessionForDelete(ctx, targetPath, doDelete)
		if errors.Is(err, session.ErrDirtySessionActive) {
			return ErrDirtySessionActive
		}
		return err
	}
	return doDelete()
}

// ImportDroppedMedia copies dropped image files into the active session's relative asset folder.
func (w *WorkspaceService) ImportDroppedMedia(ctx context.Context, sessionID string, externalPaths []string) ([]string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	mgr := w.getSessionManager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}

	sessionDir, ok := mgr.SessionDir(sessionID)
	if !ok {
		return nil, session.ErrSessionNotFound
	}
	return workspace.ImportDroppedMedia(sessionDir, w.assetRelDir, externalPaths)
}

// PasteClipboardImage validates a base64-encoded clipboard image, saves it into the active
// session's relative asset folder, and returns its POSIX relative Markdown link path.
func (w *WorkspaceService) PasteClipboardImage(ctx context.Context, sessionID string, base64Data string, mimeType string) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}

	mediaType := strings.ToLower(strings.TrimSpace(mimeType))
	if semi := strings.IndexByte(mediaType, ';'); semi >= 0 {
		mediaType = strings.TrimSpace(mediaType[:semi])
	}
	var ext string
	switch mediaType {
	case "image/png":
		ext = ".png"
	case "image/jpeg":
		ext = ".jpg"
	case "image/webp":
		ext = ".webp"
	case "image/gif":
		ext = ".gif"
	default:
		return "", fmt.Errorf("%w: unsupported clipboard mime type %q", workspace.ErrUnsupportedMedia, mimeType)
	}

	payload := strings.TrimSpace(base64Data)
	if strings.HasPrefix(strings.ToLower(payload), "data:") {
		comma := strings.IndexByte(payload, ',')
		if comma < 0 {
			return "", fmt.Errorf("%w: malformed clipboard data URL", workspace.ErrUnsupportedMedia)
		}
		header := strings.ToLower(payload[:comma])
		if !strings.Contains(header, ";base64") {
			return "", fmt.Errorf("%w: clipboard data URL must be base64 encoded", workspace.ErrUnsupportedMedia)
		}
		payload = strings.TrimSpace(payload[comma+1:])
	}

	if payload == "" || base64.StdEncoding.DecodedLen(len(payload)) > workspace.MaxClipboardImageBytes+2 {
		return "", fmt.Errorf("%w: invalid clipboard image payload length", workspace.ErrUnsupportedMedia)
	}

	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return "", fmt.Errorf("%w: invalid base64 clipboard image: %v", workspace.ErrUnsupportedMedia, err)
	}
	if len(decoded) == 0 || len(decoded) > workspace.MaxClipboardImageBytes {
		return "", fmt.Errorf("%w: clipboard image size %d exceeds limit", workspace.ErrUnsupportedMedia, len(decoded))
	}

	mgr := w.getSessionManager()
	if mgr == nil {
		return "", ErrSessionManagerUnavailable
	}
	sessionDir, ok := mgr.SessionDir(sessionID)
	if !ok {
		return "", session.ErrSessionNotFound
	}
	return workspace.SaveClipboardImage(sessionDir, w.assetRelDir, decoded, ext, time.Now())
}

// ListRecent returns up to limit recently opened files and folders.
func (w *WorkspaceService) ListRecent(ctx context.Context, limit int) ([]sidecar.RecentWorkspace, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store := w.getStore()
	if store == nil {
		return nil, ErrStoreUnavailable
	}
	return store.ListRecent(ctx, limit)
}

// PickMarkdownFile opens a native file picker restricted to Markdown files.
func (w *WorkspaceService) PickMarkdownFile(ctx context.Context) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	if w == nil {
		return "", ErrDialogUnavailable
	}
	if w.dialogs != nil {
		return w.dialogs.PickMarkdownFile(ctx)
	}

	w.mu.RLock()
	app := w.app
	w.mu.RUnlock()
	if app == nil || app.Dialog == nil {
		return "", ErrDialogUnavailable
	}

	return app.Dialog.OpenFile().
		SetTitle("Open Markdown File").
		AddFilter("Markdown Files (*.md, *.markdown)", "*.md;*.markdown").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		PromptForSingleSelection()
}

// PickWorkspaceFolder opens a native folder picker for opening a workspace directory.
func (w *WorkspaceService) PickWorkspaceFolder(ctx context.Context) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	if w == nil {
		return "", ErrDialogUnavailable
	}
	if w.dialogs != nil {
		return w.dialogs.PickWorkspaceFolder(ctx)
	}

	w.mu.RLock()
	app := w.app
	w.mu.RUnlock()
	if app == nil || app.Dialog == nil {
		return "", ErrDialogUnavailable
	}

	return app.Dialog.OpenFile().
		SetTitle("Open Workspace Folder").
		CanChooseFiles(false).
		CanChooseDirectories(true).
		PromptForSingleSelection()
}

func (w *WorkspaceService) getStore() sidecar.StateStore {
	if w == nil {
		return nil
	}
	w.mu.RLock()
	s := w.store
	w.mu.RUnlock()
	return s
}

func (w *WorkspaceService) getSessionManager() session.Manager {
	if w == nil {
		return nil
	}
	w.mu.RLock()
	m := w.sessionMgr
	w.mu.RUnlock()
	return m
}

func (w *WorkspaceService) getTrashMover() workspace.TrashMover {
	if w == nil {
		return workspace.OSTrashMover{}
	}
	w.mu.RLock()
	t := w.trash
	w.mu.RUnlock()
	if t == nil {
		return workspace.OSTrashMover{}
	}
	return t
}

func resolveExistingFileCanonicalPath(rootDir string, relPath string) string {
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" || filepath.IsAbs(trimmed) || filepath.VolumeName(trimmed) != "" {
		return ""
	}
	for _, seg := range strings.FieldsFunc(trimmed, func(r rune) bool { return r == '/' || r == '\\' }) {
		if seg == ".." {
			return ""
		}
	}

	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return ""
	}
	canonRoot := absRoot
	if resolvedRoot, err := filepath.EvalSymlinks(absRoot); err == nil {
		canonRoot = resolvedRoot
	}

	candidate := filepath.Clean(filepath.Join(canonRoot, filepath.FromSlash(trimmed)))
	rel, err := filepath.Rel(canonRoot, candidate)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	if _, err := os.Lstat(candidate); err != nil {
		return candidate
	}
	if resolved, err := filepath.EvalSymlinks(candidate); err == nil {
		return resolved
	}
	return candidate
}

func resolveContainedRegularFilePath(rootDir string, relPath string) string {
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" || filepath.IsAbs(trimmed) || filepath.VolumeName(trimmed) != "" {
		return ""
	}
	for _, seg := range strings.FieldsFunc(trimmed, func(r rune) bool { return r == '/' || r == '\\' }) {
		if seg == ".." {
			return ""
		}
	}

	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return ""
	}
	canonRoot := absRoot
	if resolvedRoot, err := filepath.EvalSymlinks(absRoot); err == nil {
		canonRoot = resolvedRoot
	}

	candidate := filepath.Clean(filepath.Join(canonRoot, filepath.FromSlash(trimmed)))
	rel, err := filepath.Rel(canonRoot, candidate)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}

	info, err := os.Lstat(candidate)
	if err != nil || info.IsDir() {
		return ""
	}
	if info.Mode()&os.ModeSymlink != 0 {
		resolved, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			return ""
		}
		resRel, err := filepath.Rel(canonRoot, resolved)
		if err != nil || resRel == "." || resRel == ".." || strings.HasPrefix(resRel, ".."+string(filepath.Separator)) {
			return ""
		}
		if statInfo, err := os.Stat(resolved); err != nil || statInfo.IsDir() {
			return ""
		}
		return resolved
	}
	if resolved, err := filepath.EvalSymlinks(candidate); err == nil {
		return resolved
	}
	return candidate
}
