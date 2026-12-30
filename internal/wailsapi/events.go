package wailsapi

import (
	"sync"

	"github.com/antigravity/mdui/internal/session"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Emitter abstracts event emission so WailsBroadcaster can be tested without a live Wails App.
type Emitter interface {
	Emit(eventName string, payload any)
}

// PathsEvent carries resolved filesystem paths and an optional targetWindowId so
// single-instance opens and native drops do not trigger unrelated open windows.
type PathsEvent struct {
	Paths          []string `json:"paths"`
	TargetWindowID string   `json:"targetWindowId,omitempty"`
}

// WailsBroadcaster adapts Wails v3 application events to session.EventBroadcaster.
// All methods are nil-safe and concurrency-safe.
type WailsBroadcaster struct {
	mu      sync.RWMutex
	app     *application.App
	emitter Emitter
}

var _ session.EventBroadcaster = (*WailsBroadcaster)(nil)

// NewWailsBroadcaster constructs a WailsBroadcaster bound to app (which may be nil
// initially and attached later via SetApp).
func NewWailsBroadcaster(app *application.App) *WailsBroadcaster {
	return &WailsBroadcaster{app: app}
}

// NewBroadcasterWithEmitter constructs a WailsBroadcaster backed by a custom Emitter.
func NewBroadcasterWithEmitter(emitter Emitter) *WailsBroadcaster {
	return &WailsBroadcaster{emitter: emitter}
}

// SetApp attaches or updates the Wails application instance used to emit events.
func (b *WailsBroadcaster) SetApp(app *application.App) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.app = app
	b.mu.Unlock()
}

// SetEmitter attaches or updates a custom Emitter (primarily for unit tests).
func (b *WailsBroadcaster) SetEmitter(emitter Emitter) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.emitter = emitter
	b.mu.Unlock()
}

// Emit forwards eventName and payload to the configured Emitter or Wails App.
func (b *WailsBroadcaster) Emit(eventName string, payload any) {
	if b == nil || eventName == "" {
		return
	}

	b.mu.RLock()
	emitter := b.emitter
	app := b.app
	b.mu.RUnlock()

	if emitter != nil {
		emitter.Emit(eventName, payload)
		return
	}
	if app != nil && app.Event != nil {
		app.Event.Emit(eventName, payload)
	}
}
