package sidecar

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
)

var (
	// ErrInvalidArgument indicates a missing or invalid input value.
	ErrInvalidArgument = errors.New("sidecar: invalid argument")
	// ErrStoreClosed indicates an operation was attempted after Close.
	ErrStoreClosed = errors.New("sidecar: store is closed")
	// ErrConflict indicates a uniqueness constraint violation (for example duplicate ScratchNote NoteID across documents).
	ErrConflict = errors.New("sidecar: conflict")
)

// LensKind identifies the active visual representation of a Markdown document.
type LensKind string

const (
	LensDocument LensKind = "wysiwyg"
	LensKanban   LensKind = "kanban"
	LensDataGrid LensKind = "datagrid"
	LensCards    LensKind = "cards"
	LensSlides   LensKind = "slides"
	LensRaw      LensKind = "raw"
)

// GridSortRule defines a view-level sort rule for a Data Grid table.
type GridSortRule struct {
	Column    string `json:"column"`
	Direction string `json:"direction"`
}

// GridFilterRule defines a view-level filter predicate for a Data Grid table.
type GridFilterRule struct {
	Column string `json:"column"`
	Op     string `json:"op"`
	Value  string `json:"value"`
}

// GridViewConfig stores view-only Data Grid state keyed by table anchor (e.g. "table#0").
type GridViewConfig struct {
	Sort          []GridSortRule   `json:"sort,omitempty"`
	Filters       []GridFilterRule `json:"filters,omitempty"`
	HiddenColumns []string         `json:"hiddenColumns,omitempty"`
}

// CardViewConfig stores view-only Card Dashboard search and attribute filter state
// keyed by source anchor (e.g. "table#0" or "sections#0").
type CardViewConfig struct {
	SearchQuery      string              `json:"searchQuery,omitempty"`
	AttributeFilters map[string][]string `json:"attributeFilters,omitempty"`
}

// ScratchNote stores an out-of-band UI note attached to a document or block anchor.
type ScratchNote struct {
	NoteID      string    `json:"noteId"`
	BlockAnchor string    `json:"blockAnchor"`
	NoteText    string    `json:"noteText"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// DocumentUIState holds all out-of-band UI state for a single canonical Markdown file path.
type DocumentUIState struct {
	CanonicalPath   string                    `json:"canonicalPath"`
	LastContentHash string                    `json:"lastContentHash"`
	ActiveLens      LensKind                  `json:"activeLens"`
	SectionLenses   map[string]string         `json:"sectionLenses"`
	KanbanHeadingLv int                       `json:"kanbanHeadingLv"`
	GridViews       map[string]GridViewConfig `json:"gridViews"`
	CardViews       map[string]CardViewConfig `json:"cardViews"`
	ScratchNotes    []ScratchNote             `json:"scratchNotes"`
	UpdatedAt       time.Time                 `json:"updatedAt"`
}

// UIStatePatch represents a partial update to DocumentUIState.
type UIStatePatch struct {
	ActiveLens      *LensKind                 `json:"activeLens,omitempty"`
	SectionLenses   map[string]string         `json:"sectionLenses,omitempty"`
	KanbanHeadingLv *int                      `json:"kanbanHeadingLv,omitempty"`
	GridViews       map[string]GridViewConfig `json:"gridViews,omitempty"`
	CardViews       map[string]CardViewConfig `json:"cardViews,omitempty"`
	ScratchNotes    *[]ScratchNote            `json:"scratchNotes,omitempty"`
}

// RecentWorkspace represents a recently opened file or folder workspace.
type RecentWorkspace struct {
	CanonicalPath string    `json:"canonicalPath"`
	EntryKind     string    `json:"entryKind"`
	LastOpenedAt  time.Time `json:"lastOpenedAt"`
}

// DocumentSchema describes table columns, structured section attribute keys, and heading levels
// extracted from a parsed document without introducing an import cycle with internal/mdscan.
// Table keys follow "table#<0-based-table-index>" and section keys follow "sections#<0-based-group-index>".
type DocumentSchema struct {
	Tables        map[string][]string
	SectionAttrs  map[string][]string
	HeadingLevels []int
}

// StateStore persists and retrieves out-of-band document UI state and recent workspaces.
//
// Get returns (nil, nil) when no state has been saved for canonicalPath.
type StateStore interface {
	Get(ctx context.Context, canonicalPath string) (*DocumentUIState, error)
	Save(ctx context.Context, state DocumentUIState) error
	Relocate(ctx context.Context, oldCanonicalPath, newCanonicalPath string) error
	ListRecent(ctx context.Context, limit int) ([]RecentWorkspace, error)
	TouchRecent(ctx context.Context, entry RecentWorkspace) error
	Close() error
}

func normalizeTimestamp(t time.Time, fallback time.Time) time.Time {
	if t.IsZero() {
		t = fallback
	}
	return t.UTC().Truncate(time.Millisecond)
}

func cloneGridViewConfig(cfg GridViewConfig) GridViewConfig {
	return GridViewConfig{
		Sort:          slices.Clone(cfg.Sort),
		Filters:       slices.Clone(cfg.Filters),
		HiddenColumns: slices.Clone(cfg.HiddenColumns),
	}
}

func cloneCardViewConfig(cfg CardViewConfig) CardViewConfig {
	var filters map[string][]string
	if len(cfg.AttributeFilters) > 0 {
		filters = make(map[string][]string, len(cfg.AttributeFilters))
		for k, vals := range cfg.AttributeFilters {
			filters[k] = slices.Clone(vals)
		}
	}
	return CardViewConfig{
		SearchQuery:      cfg.SearchQuery,
		AttributeFilters: filters,
	}
}

func cloneDocumentUIState(s *DocumentUIState) *DocumentUIState {
	if s == nil {
		return nil
	}
	out := *s
	if s.SectionLenses != nil {
		out.SectionLenses = maps.Clone(s.SectionLenses)
	} else {
		out.SectionLenses = make(map[string]string)
	}
	if s.GridViews != nil {
		out.GridViews = make(map[string]GridViewConfig, len(s.GridViews))
		for k, v := range s.GridViews {
			out.GridViews[k] = cloneGridViewConfig(v)
		}
	} else {
		out.GridViews = make(map[string]GridViewConfig)
	}
	if s.CardViews != nil {
		out.CardViews = make(map[string]CardViewConfig, len(s.CardViews))
		for k, v := range s.CardViews {
			out.CardViews[k] = cloneCardViewConfig(v)
		}
	} else {
		out.CardViews = make(map[string]CardViewConfig)
	}
	if s.ScratchNotes != nil {
		out.ScratchNotes = slices.Clone(s.ScratchNotes)
	} else {
		out.ScratchNotes = []ScratchNote{}
	}
	return &out
}

func normalizeAndValidateState(state DocumentUIState, now time.Time) (DocumentUIState, error) {
	if state.CanonicalPath == "" {
		return DocumentUIState{}, fmt.Errorf("%w: canonicalPath must not be empty", ErrInvalidArgument)
	}
	if state.ActiveLens == "" {
		state.ActiveLens = LensDocument
	}
	out := *cloneDocumentUIState(&state)
	out.UpdatedAt = normalizeTimestamp(state.UpdatedAt, now)

	seenNotes := make(map[string]struct{}, len(out.ScratchNotes))
	for i := range out.ScratchNotes {
		note := &out.ScratchNotes[i]
		if note.NoteID == "" {
			return DocumentUIState{}, fmt.Errorf("%w: scratch note noteId must not be empty", ErrInvalidArgument)
		}
		if _, dup := seenNotes[note.NoteID]; dup {
			return DocumentUIState{}, fmt.Errorf("%w: duplicate scratch note noteId %q", ErrInvalidArgument, note.NoteID)
		}
		seenNotes[note.NoteID] = struct{}{}
		note.CreatedAt = normalizeTimestamp(note.CreatedAt, out.UpdatedAt)
		note.UpdatedAt = normalizeTimestamp(note.UpdatedAt, note.CreatedAt)
	}
	return out, nil
}

func normalizeAndValidateRecent(entry RecentWorkspace, now time.Time) (RecentWorkspace, error) {
	if entry.CanonicalPath == "" {
		return RecentWorkspace{}, fmt.Errorf("%w: canonicalPath must not be empty", ErrInvalidArgument)
	}
	if entry.EntryKind != "file" && entry.EntryKind != "folder" {
		return RecentWorkspace{}, fmt.Errorf("%w: entryKind must be 'file' or 'folder', got %q", ErrInvalidArgument, entry.EntryKind)
	}
	entry.LastOpenedAt = normalizeTimestamp(entry.LastOpenedAt, now)
	return entry, nil
}
