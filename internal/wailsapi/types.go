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
