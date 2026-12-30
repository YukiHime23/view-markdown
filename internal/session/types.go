package session

import (
	"context"
	"errors"
	"time"

	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/sidecar"
)

var (
	ErrSessionNotFound  = errors.New("session: session not found")
	ErrRevisionMismatch = errors.New("session: revision mismatch")
	ErrConflictActive   = errors.New("session: external conflict is active")
	ErrNothingToUndo    = errors.New("session: nothing to undo")
	ErrNothingToRedo    = errors.New("session: nothing to redo")
	ErrInvalidAction    = errors.New("session: invalid conflict action")
	ErrNoConflict       = errors.New("session: no active conflict")
	ErrManagerClosed    = errors.New("session: manager is closed")
)

// EventBroadcaster delivers session lifecycle and mutation events to UI subscribers.
type EventBroadcaster interface {
	Emit(eventName string, payload any)
}

// ConflictState records an unresolved external disk modification against dirty RAM state.
type ConflictState struct {
	Active         bool      `json:"active"`
	ExternalSHA256 string    `json:"externalSha256"`
	DetectedAt     time.Time `json:"detectedAt"`
}

// ConflictAction enumerates user resolutions for an active external conflict.
type ConflictAction string

const (
	ConflictReloadFromDisk ConflictAction = "reload"
	ConflictOverwriteDisk  ConflictAction = "overwrite"
	ConflictInspectDiff    ConflictAction = "diff"
)

// DiffPayload carries disk vs RAM content for conflict inspection.
type DiffPayload struct {
	SessionID     string `json:"sessionId"`
	DiskContent   string `json:"diskContent"`
	MemoryContent string `json:"memoryContent"`
	DiskSHA256    string `json:"diskSha256"`
	MemorySHA256  string `json:"memorySha256"`
}

// SessionViewDTO is the serializable view state returned to frontend windows.
type SessionViewDTO struct {
	SessionID       string                  `json:"sessionId"`
	CanonicalPath   string                  `json:"canonicalPath"`
	FileName        string                  `json:"fileName"`
	Revision        uint64                  `json:"revision"`
	Dirty           bool                    `json:"dirty"`
	Orphaned        bool                    `json:"orphaned"`
	IsLargeFile     bool                    `json:"isLargeFile"`
	RawMarkdown     string                  `json:"rawMarkdown"`
	HasUTF8BOM      bool                    `json:"hasUtf8Bom"`
	Style           mdscan.FileStyle        `json:"style"`
	Document        *mdscan.ParsedDocument  `json:"document"`
	UIState         sidecar.DocumentUIState `json:"uiState"`
	Conflict        *ConflictState          `json:"conflict,omitempty"`
	SubscriberCount int                     `json:"subscriberCount"`
	AutoSaveEnabled bool                    `json:"autoSaveEnabled"`
	Warnings        []mdscan.ScanWarning    `json:"warnings"`
}

// SaveReceiptDTO summarizes a completed atomic save operation.
type SaveReceiptDTO struct {
	SessionID     string    `json:"sessionId"`
	CanonicalPath string    `json:"canonicalPath"`
	Revision      uint64    `json:"revision"`
	SHA256        string    `json:"sha256"`
	Size          int64     `json:"size"`
	SavedAt       time.Time `json:"savedAt"`
}

// SessionEvent wraps real-time session updates emitted via EventBroadcaster.
type SessionEvent struct {
	EventName string `json:"eventName"`
	SessionID string `json:"sessionId"`
	Revision  uint64 `json:"revision"`
	Payload   any    `json:"payload"`
}

// Manager coordinates in-RAM document sessions, optimistic concurrency, undo/redo,
// auto-save, sidecar reconciliation, and external conflict resolution.
type Manager interface {
	Open(ctx context.Context, path string, subscriberWindowID string) (*SessionViewDTO, error)
	ApplyMutation(ctx context.Context, sessionID string, baseRev uint64, op mdpatch.MutationOp) (*SessionViewDTO, error)
	UpdateUIState(ctx context.Context, sessionID string, patch sidecar.UIStatePatch) (*sidecar.DocumentUIState, error)
	Save(ctx context.Context, sessionID string) (*SaveReceiptDTO, error)
	SetAutoSave(ctx context.Context, sessionID string, enabled bool) error
	ResolveExternalConflict(ctx context.Context, sessionID string, action ConflictAction) (*SessionViewDTO, *DiffPayload, error)
	Undo(ctx context.Context, sessionID string) (*SessionViewDTO, error)
	Redo(ctx context.Context, sessionID string) (*SessionViewDTO, error)
	AllowedRootsForSession(sessionID string) ([]string, bool)
	RegisterWorkspaceRoot(sessionID string, rootDir string) error
	SessionDir(sessionID string) (string, bool)
	CloseSubscriber(ctx context.Context, sessionID string, subscriberWindowID string) error
	CloseAll(ctx context.Context) error
}
