package wailsapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/session"
	"github.com/antigravity/mdui/internal/sidecar"
	"gopkg.in/yaml.v3"
)

var (
	// ErrSessionManagerUnavailable indicates SessionService was constructed without a session.Manager.
	ErrSessionManagerUnavailable = errors.New("wailsapi: session manager unavailable")
)

// SessionService exposes concrete, Wails-bindable document session methods to the frontend.
type SessionService struct {
	mu  sync.RWMutex
	mgr session.Manager
}

// NewSessionService creates a SessionService backed by mgr.
func NewSessionService(mgr session.Manager) *SessionService {
	return &SessionService{mgr: mgr}
}

// AttachSessionManager wires mgr into svc after single-instance initialization.
// It is a package-level function so Wails binding generation does not expose it to TypeScript.
func AttachSessionManager(svc *SessionService, mgr session.Manager) {
	if svc == nil {
		return
	}
	svc.mu.Lock()
	svc.mgr = mgr
	svc.mu.Unlock()
}

func (s *SessionService) manager() session.Manager {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	mgr := s.mgr
	s.mu.RUnlock()
	return mgr
}

// ServiceName returns the Wails v3 service name.
func (s *SessionService) ServiceName() string {
	return "SessionService"
}

// OpenFile opens path in the shared in-RAM session manager for windowID.
func (s *SessionService) OpenFile(ctx context.Context, path string, windowID string) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.Open(ctx, path, windowID)
}

// ReplaceRawMarkdown replaces the session's full Markdown text using optimistic concurrency on baseRev.
func (s *SessionService) ReplaceRawMarkdown(ctx context.Context, sessionID string, baseRev uint64, rawMarkdown string) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.ReplaceFullDocumentOp{
		RawMarkdown: rawMarkdown,
	})
}

// UpdateUIState updates out-of-band sidecar UI state for the session.
func (s *SessionService) UpdateUIState(ctx context.Context, sessionID string, patch sidecar.UIStatePatch) (*sidecar.DocumentUIState, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.UpdateUIState(ctx, sessionID, patch)
}

// Save atomically persists the current session contents to disk.
func (s *SessionService) Save(ctx context.Context, sessionID string) (*session.SaveReceiptDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.Save(ctx, sessionID)
}

// SetAutoSave enables or disables debounced auto-save for the session.
func (s *SessionService) SetAutoSave(ctx context.Context, sessionID string, enabled bool) error {
	mgr := s.manager()
	if mgr == nil {
		return ErrSessionManagerUnavailable
	}
	return mgr.SetAutoSave(ctx, sessionID, enabled)
}

// ResolveExternalConflict resolves or inspects an active external disk modification conflict.
func (s *SessionService) ResolveExternalConflict(ctx context.Context, sessionID string, action session.ConflictAction) (*session.SessionViewDTO, *session.DiffPayload, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, nil, ErrSessionManagerUnavailable
	}
	return mgr.ResolveExternalConflict(ctx, sessionID, action)
}

// Undo reverts the session to the previous snapshot in its undo stack.
func (s *SessionService) Undo(ctx context.Context, sessionID string) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.Undo(ctx, sessionID)
}

// Redo advances the session to the next snapshot in its redo stack.
func (s *SessionService) Redo(ctx context.Context, sessionID string) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.Redo(ctx, sessionID)
}

// CloseTab detaches windowID from sessionID, closing the session when the last tab disconnects.
func (s *SessionService) CloseTab(ctx context.Context, sessionID string, windowID string) error {
	mgr := s.manager()
	if mgr == nil {
		return ErrSessionManagerUnavailable
	}
	return mgr.CloseSubscriber(ctx, sessionID, windowID)
}

// ReplaceBlockMarkdown replaces the raw Markdown of a single structural block.
func (s *SessionService) ReplaceBlockMarkdown(ctx context.Context, sessionID string, baseRev uint64, blockID mdscan.BlockID, rawMarkdown string) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.ReplaceBlockMarkdownOp{
		BlockID:     blockID,
		RawMarkdown: rawMarkdown,
	})
}

// PatchFrontmatter applies typed property upserts and deletions to line-1 YAML frontmatter.
func (s *SessionService) PatchFrontmatter(ctx context.Context, sessionID string, baseRev uint64, req FrontmatterPatchRequest) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	upserts := make([]mdpatch.FrontmatterEntry, 0, len(req.Upserts))
	for _, entry := range req.Upserts {
		converted, err := convertFrontmatterEntryDTO(entry)
		if err != nil {
			return nil, err
		}
		upserts = append(upserts, converted)
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.PatchFrontmatterOp{
		Upserts:   upserts,
		Deletions: req.Deletions,
	})
}

// PatchTable applies surgical table edits (cell edits, row/col/alignment ops, or row order commit).
func (s *SessionService) PatchTable(ctx context.Context, sessionID string, baseRev uint64, req TablePatchRequest) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.PatchTableOp{
		BlockID:        req.BlockID,
		CellEdits:      req.CellEdits,
		RowOps:         req.RowOps,
		ColOps:         req.ColOps,
		AlignmentOps:   req.AlignmentOps,
		CommitRowOrder: req.CommitRowOrder,
	})
}

// ToggleTask toggles a task list item's checkbox between [ ] and [x].
func (s *SessionService) ToggleTask(ctx context.Context, sessionID string, baseRev uint64, taskBlockID mdscan.BlockID, checked bool) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.ToggleTaskOp{
		TaskBlockID: taskBlockID,
		Checked:     checked,
	})
}

// ChangeAlertType updates the [!TYPE] token on an existing GitHub Alert block.
func (s *SessionService) ChangeAlertType(ctx context.Context, sessionID string, baseRev uint64, blockID mdscan.BlockID, alertType string) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.PatchAlertTypeOp{
		BlockID:   blockID,
		AlertType: alertType,
	})
}

// AppendTemplate appends a Markdown snippet strictly at the end of the document.
func (s *SessionService) AppendTemplate(ctx context.Context, sessionID string, baseRev uint64, snippetMarkdown string) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.AppendMarkdownSnippetOp{
		SnippetMarkdown: snippetMarkdown,
	})
}

// MoveKanbanTask moves a top-level Kanban task item (and its subtree) to TargetIndex under TargetHeadingBlockID.
func (s *SessionService) MoveKanbanTask(ctx context.Context, sessionID string, baseRev uint64, req KanbanMoveRequest) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.MoveKanbanTaskOp{
		TaskBlockID:          req.TaskBlockID,
		TargetHeadingBlockID: req.TargetHeadingBlockID,
		TargetIndex:          req.TargetIndex,
		HeadingLevel:         req.HeadingLevel,
	})
}

// AddKanbanTask inserts a new top-level task item into a Kanban column.
func (s *SessionService) AddKanbanTask(ctx context.Context, sessionID string, baseRev uint64, req KanbanAddTaskRequest) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.AddKanbanTaskOp{
		TargetHeadingBlockID: req.TargetHeadingBlockID,
		Title:                req.Title,
		TargetIndex:          req.TargetIndex,
		HeadingLevel:         req.HeadingLevel,
	})
}

// AddKanbanColumn appends a new Kanban heading column.
func (s *SessionService) AddKanbanColumn(ctx context.Context, sessionID string, baseRev uint64, req KanbanAddColumnRequest) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.AddKanbanColumnOp{
		AfterHeadingBlockID: req.AfterHeadingBlockID,
		Level:               req.Level,
		Title:               req.Title,
	})
}

// PatchStructuredSection surgically updates a StructuredSection's title, Key: Value attributes, and/or body.
func (s *SessionService) PatchStructuredSection(ctx context.Context, sessionID string, baseRev uint64, req StructuredSectionPatchRequest) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.PatchStructuredSectionOp{
		HeadingBlockID: req.HeadingBlockID,
		Title:          req.Title,
		KeyValues:      req.KeyValues,
		BodyMarkdown:   req.BodyMarkdown,
	})
}

// ReorderSlides reorders root thematic-break slide segments according to slideOrder.
func (s *SessionService) ReorderSlides(ctx context.Context, sessionID string, baseRev uint64, slideOrder []int) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.ReorderSlidesOp{
		SlideOrder: slideOrder,
	})
}

// InsertSlide inserts a new slide segment after req.AfterSlideIndex (-1..N-1).
func (s *SessionService) InsertSlide(ctx context.Context, sessionID string, baseRev uint64, req SlideInsertRequest) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.InsertSlideOp{
		AfterSlideIndex: req.AfterSlideIndex,
		ContentMarkdown: req.ContentMarkdown,
	})
}

// DeleteSlide deletes the slide at slideIndex along with one adjacent root thematic break.
func (s *SessionService) DeleteSlide(ctx context.Context, sessionID string, baseRev uint64, slideIndex int) (*session.SessionViewDTO, error) {
	mgr := s.manager()
	if mgr == nil {
		return nil, ErrSessionManagerUnavailable
	}
	return mgr.ApplyMutation(ctx, sessionID, baseRev, mdpatch.DeleteSlideOp{
		SlideIndex: slideIndex,
	})
}

// RegisterWorkspaceRoot registers rootDir as an allowed local asset root for sessionID.
func (s *SessionService) RegisterWorkspaceRoot(ctx context.Context, sessionID string, rootDir string) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	mgr := s.manager()
	if mgr == nil {
		return ErrSessionManagerUnavailable
	}
	return mgr.RegisterWorkspaceRoot(sessionID, rootDir)
}

func convertFrontmatterEntryDTO(entry FrontmatterEntryDTO) (mdpatch.FrontmatterEntry, error) {
	if strings.TrimSpace(entry.Key) == "" {
		return mdpatch.FrontmatterEntry{}, fmt.Errorf("%w: frontmatter key must not be empty", mdpatch.ErrInvalidYAML)
	}

	var val any
	switch entry.Kind {
	case "raw_yaml":
		rawStr, ok := entry.Value.(string)
		if !ok {
			return mdpatch.FrontmatterEntry{}, fmt.Errorf("%w: raw_yaml value must be a string", mdpatch.ErrInvalidYAML)
		}
		var docNode yaml.Node
		if err := yaml.Unmarshal([]byte(rawStr), &docNode); err != nil {
			return mdpatch.FrontmatterEntry{}, fmt.Errorf("%w: %v", mdpatch.ErrInvalidYAML, err)
		}
		if docNode.Kind == 0 || len(docNode.Content) == 0 {
			return mdpatch.FrontmatterEntry{}, fmt.Errorf("%w: raw_yaml value is empty", mdpatch.ErrInvalidYAML)
		}
		val = docNode.Content[0]

	case "number":
		num, err := normalizeFrontmatterNumber(entry.Value)
		if err != nil {
			return mdpatch.FrontmatterEntry{}, err
		}
		val = num

	case "bool":
		b, ok := entry.Value.(bool)
		if !ok {
			return mdpatch.FrontmatterEntry{}, fmt.Errorf("%w: bool value must be boolean", mdpatch.ErrInvalidYAML)
		}
		val = b

	case "date":
		ds, ok := entry.Value.(string)
		if !ok || !isValidFrontmatterDate(ds) {
			return mdpatch.FrontmatterEntry{}, fmt.Errorf("%w: date value must be an ISO date or RFC3339 string", mdpatch.ErrInvalidYAML)
		}
		val = ds

	case "list":
		switch list := entry.Value.(type) {
		case nil:
			val = []any{}
		case []any:
			val = list
		case []string:
			out := make([]any, len(list))
			for i, item := range list {
				out[i] = item
			}
			val = out
		default:
			return mdpatch.FrontmatterEntry{}, fmt.Errorf("%w: list value must be an array", mdpatch.ErrInvalidYAML)
		}

	case "string":
		str, ok := entry.Value.(string)
		if !ok {
			return mdpatch.FrontmatterEntry{}, fmt.Errorf("%w: string value must be a string", mdpatch.ErrInvalidYAML)
		}
		val = str

	case "null":
		val = nil

	default:
		return mdpatch.FrontmatterEntry{}, fmt.Errorf("%w: unsupported frontmatter kind %q", mdpatch.ErrUnsupportedOp, entry.Kind)
	}

	return mdpatch.FrontmatterEntry{
		Key:           entry.Key,
		Value:         val,
		PreserveStyle: entry.PreserveStyle,
	}, nil
}

func normalizeFrontmatterNumber(raw any) (any, error) {
	switch v := raw.(type) {
	case int:
		return int64(v), nil
	case int64:
		return v, nil
	case int32:
		return int64(v), nil
	case uint:
		if uint64(v) <= math.MaxInt64 {
			return int64(v), nil
		}
		return float64(v), nil
	case uint64:
		if v <= math.MaxInt64 {
			return int64(v), nil
		}
		return float64(v), nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("%w: non-finite number", mdpatch.ErrInvalidYAML)
		}
		if math.Trunc(v) == v && v >= -9223372036854775808.0 && v < 9223372036854775808.0 {
			return int64(v), nil
		}
		return v, nil
	case float32:
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("%w: non-finite number", mdpatch.ErrInvalidYAML)
		}
		if math.Trunc(f) == f && f >= -9223372036854775808.0 && f < 9223372036854775808.0 {
			return int64(f), nil
		}
		return f, nil
	case json.Number:
		if iv, err := v.Int64(); err == nil {
			return iv, nil
		}
		if fv, err := v.Float64(); err == nil && !math.IsNaN(fv) && !math.IsInf(fv, 0) {
			return fv, nil
		}
		return nil, fmt.Errorf("%w: invalid json number %q", mdpatch.ErrInvalidYAML, v.String())
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return nil, fmt.Errorf("%w: empty number string", mdpatch.ErrInvalidYAML)
		}
		if iv, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return iv, nil
		}
		if fv, err := strconv.ParseFloat(trimmed, 64); err == nil && !math.IsNaN(fv) && !math.IsInf(fv, 0) {
			return fv, nil
		}
		return nil, fmt.Errorf("%w: invalid number %q", mdpatch.ErrInvalidYAML, v)
	default:
		return nil, fmt.Errorf("%w: invalid number type %T", mdpatch.ErrInvalidYAML, raw)
	}
}

func isValidFrontmatterDate(s string) bool {
	if len(s) == 10 && s[4] == '-' && s[7] == '-' {
		_, err := time.Parse("2006-01-02", s)
		return err == nil
	}
	if len(s) >= 20 && (s[10] == 'T' || s[10] == 't') {
		_, err := time.Parse(time.RFC3339Nano, s)
		return err == nil
	}
	return false
}
