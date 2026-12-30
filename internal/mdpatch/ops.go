package mdpatch

import (
	"errors"

	"github.com/antigravity/mdui/internal/mdscan"
)

var (
	ErrBlockNotFound      = errors.New("mdpatch: block not found")
	ErrInvalidBlockKind   = errors.New("mdpatch: invalid block kind")
	ErrInvalidTargetIndex = errors.New("mdpatch: invalid target index")
	ErrInvalidYAML        = errors.New("mdpatch: invalid yaml frontmatter")
	ErrOverlappingEdits   = errors.New("mdpatch: overlapping byte edits")
	ErrUnsupportedOp      = errors.New("mdpatch: unsupported mutation op")
)

// MutationOp is a sealed interface implemented by all deterministic Markdown patch ops.
type MutationOp interface {
	opKind() string
}

// PatchResult returns the patched Markdown bytes and the sorted, non-overlapping
// byte ranges on the original raw input that were replaced or deleted.
type PatchResult struct {
	NewBytes []byte
	Touched  []mdscan.ByteRange
}

// ReplaceFullDocumentOp replaces the entire document text (e.g. from Raw Markdown editor)
// using a line-level diff/splice that preserves untouched line endings and bytes.
type ReplaceFullDocumentOp struct {
	RawMarkdown string
}

func (ReplaceFullDocumentOp) opKind() string { return "replace_full_document" }

// ReplaceBlockMarkdownOp replaces the raw Markdown slice of a single block identified by BlockID.
type ReplaceBlockMarkdownOp struct {
	BlockID     mdscan.BlockID
	RawMarkdown string
}

func (ReplaceBlockMarkdownOp) opKind() string { return "replace_block_markdown" }

// FrontmatterEntry represents a key/value pair to insert or update in YAML frontmatter.
type FrontmatterEntry struct {
	Key           string
	Value         any
	PreserveStyle bool
}

// PatchFrontmatterOp applies surgical upserts and deletions to line-1 YAML frontmatter.
type PatchFrontmatterOp struct {
	Upserts   []FrontmatterEntry
	Deletions []string
}

func (PatchFrontmatterOp) opKind() string { return "patch_frontmatter" }

// TableCellEdit updates a single cell in a GFM table.
// Row == -1 targets the header row; Row >= 0 targets a 0-based body row.
type TableCellEdit struct {
	Row   int
	Col   int
	Value string
}

// TableRowOp performs a structural row mutation ("insert", "delete", or "move").
type TableRowOp struct {
	Kind    string // "insert" | "delete" | "move"
	Index   int
	ToIndex int
	Cells   []string
}

// TableColOp performs a structural column mutation ("insert", "delete", or "move").
type TableColOp struct {
	Kind    string // "insert" | "delete" | "move"
	Index   int
	ToIndex int
	Header  string
	Align   mdscan.TableAlign
}

// TableAlignOp updates the alignment of a single table column.
type TableAlignOp struct {
	Col   int
	Align mdscan.TableAlign
}

// PatchTableOp applies cell edits and/or structural row/column/alignment ops to a GFM table.
type PatchTableOp struct {
	BlockID        mdscan.BlockID
	CellEdits      []TableCellEdit
	RowOps         []TableRowOp
	ColOps         []TableColOp
	AlignmentOps   []TableAlignOp
	CommitRowOrder []int
}

func (PatchTableOp) opKind() string { return "patch_table" }

// ToggleTaskOp toggles a task item's checkbox between [ ] and [x].
type ToggleTaskOp struct {
	TaskBlockID mdscan.BlockID
	Checked     bool
}

func (ToggleTaskOp) opKind() string { return "toggle_task" }

// MoveKanbanTaskOp moves a top-level Kanban task item (and its indented subtree)
// to TargetIndex under TargetHeadingBlockID.
type MoveKanbanTaskOp struct {
	TaskBlockID          mdscan.BlockID
	TargetHeadingBlockID mdscan.BlockID
	TargetIndex          int
}

func (MoveKanbanTaskOp) opKind() string { return "move_kanban_task" }

// PatchAlertTypeOp changes the alert type token ([!NOTE|TIP|IMPORTANT|WARNING|CAUTION])
// on an existing BlockKindAlert block.
type PatchAlertTypeOp struct {
	BlockID   mdscan.BlockID
	AlertType string
}

func (PatchAlertTypeOp) opKind() string { return "patch_alert_type" }

// AppendMarkdownSnippetOp appends a Markdown snippet strictly at the end of the document
// while preserving line endings, blank-line separation, and trailing newline style.
type AppendMarkdownSnippetOp struct {
	SnippetMarkdown string
}

func (AppendMarkdownSnippetOp) opKind() string { return "append_markdown_snippet" }
