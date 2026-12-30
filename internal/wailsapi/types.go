package wailsapi

import (
	"errors"

	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/sidecar"
)

var (
	// ErrWindowUnavailable indicates Wails window creation is unavailable in this context.
	ErrWindowUnavailable = errors.New("wailsapi: window service unavailable")

	// ErrInvalidWindowRequest indicates a malformed or empty window request.
	ErrInvalidWindowRequest = errors.New("wailsapi: invalid window request")

	// ErrDirtySessionActive indicates an operation cannot proceed while an open session has unsaved changes.
	ErrDirtySessionActive = errors.New("wailsapi: save or close unsaved changes before deleting open file")
)

// FrontmatterEntryDTO represents a typed YAML frontmatter property mutation from the frontend.
type FrontmatterEntryDTO struct {
	Key           string `json:"key"`
	Kind          string `json:"kind"` // "string" | "number" | "bool" | "date" | "list" | "raw_yaml" | "null"
	Value         any    `json:"value"`
	PreserveStyle bool   `json:"preserveStyle"`
}

// FrontmatterPatchRequest carries structured upserts and deletions for YAML frontmatter.
type FrontmatterPatchRequest struct {
	Upserts   []FrontmatterEntryDTO `json:"upserts"`
	Deletions []string              `json:"deletions"`
}

// TablePatchRequest carries surgical cell, row, column, alignment, or row-order mutations for a GFM table.
type TablePatchRequest struct {
	BlockID        mdscan.BlockID         `json:"blockId"`
	CellEdits      []mdpatch.TableCellEdit  `json:"cellEdits,omitempty"`
	RowOps         []mdpatch.TableRowOp     `json:"rowOps,omitempty"`
	ColOps         []mdpatch.TableColOp     `json:"colOps,omitempty"`
	AlignmentOps   []mdpatch.TableAlignOp   `json:"alignmentOps,omitempty"`
	CommitRowOrder []int                  `json:"commitRowOrder,omitempty"`
}

// SplitWindowRequest configures opening a document in a secondary window with an initial lens.
type SplitWindowRequest struct {
	CanonicalPath string           `json:"canonicalPath"`
	InitialLens   sidecar.LensKind `json:"initialLens"`
	WorkspaceRoot string           `json:"workspaceRoot,omitempty"`
}

// WindowBootstrapDTO carries initial document and lens metadata for a newly opened secondary window.
type WindowBootstrapDTO struct {
	WindowID      string           `json:"windowId"`
	CanonicalPath string           `json:"canonicalPath"`
	InitialLens   sidecar.LensKind `json:"initialLens"`
	WorkspaceRoot string           `json:"workspaceRoot,omitempty"`
}

// KanbanMoveRequest moves a top-level Kanban task item across or within columns.
type KanbanMoveRequest struct {
	TaskBlockID          mdscan.BlockID `json:"taskBlockId"`
	TargetHeadingBlockID mdscan.BlockID `json:"targetHeadingBlockId"`
	TargetIndex          int            `json:"targetIndex"`
	HeadingLevel         int            `json:"headingLevel"`
}

// KanbanAddTaskRequest inserts a new task item under TargetHeadingBlockID.
type KanbanAddTaskRequest struct {
	TargetHeadingBlockID mdscan.BlockID `json:"targetHeadingBlockId"`
	Title                string         `json:"title"`
	TargetIndex          int            `json:"targetIndex"`
	HeadingLevel         int            `json:"headingLevel"`
}

// KanbanAddColumnRequest appends a new Kanban heading column.
type KanbanAddColumnRequest struct {
	AfterHeadingBlockID mdscan.BlockID `json:"afterHeadingBlockId"`
	Level               int            `json:"level"`
	Title               string         `json:"title"`
}

// StructuredSectionPatchRequest updates title, key-values, and/or body of a StructuredSection.
type StructuredSectionPatchRequest struct {
	HeadingBlockID mdscan.BlockID                  `json:"headingBlockId"`
	Title          *string                         `json:"title,omitempty"`
	KeyValues      *[]mdpatch.SectionKeyValueEntry `json:"keyValues,omitempty"`
	BodyMarkdown   *string                         `json:"bodyMarkdown,omitempty"`
}

// SlideInsertRequest inserts a new slide after AfterSlideIndex (-1..N-1).
type SlideInsertRequest struct {
	AfterSlideIndex int    `json:"afterSlideIndex"`
	ContentMarkdown string `json:"contentMarkdown"`
}
