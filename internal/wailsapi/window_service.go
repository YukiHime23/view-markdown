package wailsapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/session"
	"github.com/antigravity/mdui/internal/sidecar"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// WindowSubscriberCleaner is optionally implemented by session.Manager to detach
// all open sessions subscribed to a closing window.
type WindowSubscriberCleaner interface {
	CloseWindowSubscribers(ctx context.Context, windowID string) error
}

// WindowService manages secondary split windows, their idempotent bootstrap payloads,
// scoped file drops, and subscriber cleanup on window close.
type WindowService struct {
	mu          sync.RWMutex
	cfg         *config.Config
	app         *application.App
	sessionMgr  session.Manager
	broadcaster *WailsBroadcaster
	bootstraps  map[string]WindowBootstrapDTO
}

// NewWindowService creates a WindowService with optional cfg, app, sessionMgr, and broadcaster.
func NewWindowService(
	cfg *config.Config,
	app *application.App,
	sessionMgr session.Manager,
	broadcaster *WailsBroadcaster,
) *WindowService {
	return &WindowService{
		cfg:         cfg,
		app:         app,
		sessionMgr:  sessionMgr,
		broadcaster: broadcaster,
		bootstraps:  make(map[string]WindowBootstrapDTO),
	}
}

// AttachWindowDeps wires app, sessionMgr, and broadcaster into svc after single-instance
// initialization. Package-level so Wails binding generation does not expose internal types.
func AttachWindowDeps(
	svc *WindowService,
	app *application.App,
	sessionMgr session.Manager,
	broadcaster *WailsBroadcaster,
) {
	if svc == nil {
		return
	}
	svc.mu.Lock()
	svc.app = app
	svc.sessionMgr = sessionMgr
	svc.broadcaster = broadcaster
	svc.mu.Unlock()
}

// CleanupWindow cleans up bootstrap state and detaches session subscribers for windowID.
func CleanupWindow(svc *WindowService, ctx context.Context, windowID string) error {
	if svc == nil {
		return nil
	}
	return svc.handleWindowClosing(ctx, windowID)
}

// ServiceName returns the Wails v3 service name.
func (w *WindowService) ServiceName() string {
	return "WindowService"
}

// OpenSplitWindow records an idempotent bootstrap entry for req and, when a Wails
// Application is attached, opens a new secondary WebviewWindow at "/?windowId=<id>".
func (w *WindowService) OpenSplitWindow(ctx context.Context, req SplitWindowRequest) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	if w == nil {
		return "", ErrWindowUnavailable
	}

	canonPath := strings.TrimSpace(req.CanonicalPath)
	if canonPath == "" {
		return "", ErrInvalidWindowRequest
	}

	initialLens := req.InitialLens
	if initialLens == "" {
		initialLens = sidecar.LensDocument
	}

	windowID := newWindowID()
	bootstrap := WindowBootstrapDTO{
		WindowID:      windowID,
		CanonicalPath: canonPath,
		InitialLens:   initialLens,
		WorkspaceRoot: strings.TrimSpace(req.WorkspaceRoot),
	}

	w.mu.Lock()
	if w.bootstraps == nil {
		w.bootstraps = make(map[string]WindowBootstrapDTO)
	}
	w.bootstraps[windowID] = bootstrap
	app := w.app
	cfg := w.cfg
	w.mu.Unlock()

	if app != nil && app.Window != nil {
		width := config.DefaultWindowWidth
		height := config.DefaultWindowHeight
		if cfg != nil {
			if cfg.WindowWidth > 0 {
				width = cfg.WindowWidth
			}
			if cfg.WindowHeight > 0 {
				height = cfg.WindowHeight
			}
		}

		win := app.Window.NewWithOptions(application.WebviewWindowOptions{
			Title:          filepath.Base(canonPath) + " — mdui",
			Width:          width,
			Height:         height,
			MinWidth:       640,
			MinHeight:      420,
			EnableFileDrop: true,
			URL:            "/?windowId=" + url.QueryEscape(windowID),
		})

		if win != nil {
			win.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
				if event == nil || event.Context() == nil {
					return
				}
				cleaned := normalizeDroppedPaths(event.Context().DroppedFiles())
				if len(cleaned) == 0 {
					return
				}
				if b := w.getBroadcaster(); b != nil {
					b.Emit("window:files-dropped", PathsEvent{
						Paths:          cleaned,
						TargetWindowID: windowID,
					})
				}
			})

			win.OnWindowEvent(events.Common.WindowClosing, func(_ *application.WindowEvent) {
				closeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				_ = w.handleWindowClosing(closeCtx, windowID)
			})
		}
	}

	return windowID, nil
}

// GetWindowBootstrap idempotently returns the bootstrap payload for windowID, or nil
// for the primary window ("win-main") or unknown window IDs.
func (w *WindowService) GetWindowBootstrap(ctx context.Context, windowID string) (*WindowBootstrapDTO, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if w == nil || windowID == "" || windowID == "win-main" {
		return nil, nil
	}

	w.mu.RLock()
	dto, ok := w.bootstraps[windowID]
	w.mu.RUnlock()
	if !ok {
		return nil, nil
	}
	copyDTO := dto
	return &copyDTO, nil
}

func (w *WindowService) handleWindowClosing(ctx context.Context, windowID string) error {
	if ctx == nil {
		ctx = context.Background()
	}

	w.mu.Lock()
	delete(w.bootstraps, windowID)
	mgr := w.sessionMgr
	w.mu.Unlock()

	if cleaner, ok := mgr.(WindowSubscriberCleaner); ok {
		return cleaner.CloseWindowSubscribers(ctx, windowID)
	}
	return nil
}

func (w *WindowService) getBroadcaster() *WailsBroadcaster {
	if w == nil {
		return nil
	}
	w.mu.RLock()
	b := w.broadcaster
	w.mu.RUnlock()
	return b
}

func normalizeDroppedPaths(rawPaths []string) []string {
	out := make([]string, 0, len(rawPaths))
	seen := make(map[string]struct{}, len(rawPaths))
	for _, raw := range rawPaths {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		candidate := filepath.FromSlash(trimmed)
		if abs, err := filepath.Abs(candidate); err == nil {
			candidate = abs
		}
		candidate = filepath.Clean(candidate)
		if _, dup := seen[candidate]; dup {
			continue
		}
		seen[candidate] = struct{}{}
		out = append(out, candidate)
	}
	return out
}

func newWindowID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("win-%d", time.Now().UnixNano())
	}
	return "win-" + hex.EncodeToString(b[:])
}
