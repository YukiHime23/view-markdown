package mdpatch

import (
	"errors"

	"github.com/antigravity/mdui/internal/mdscan"
)

var (
	ErrBlockNotFound         = errors.New("mdpatch: block not found")
	ErrInvalidBlockKind      = errors.New("mdpatch: invalid block kind")
	ErrInvalidTargetIndex    = errors.New("mdpatch: invalid target index")
	ErrInvalidYAML           = errors.New("mdpatch: invalid yaml frontmatter")
	ErrOverlappingEdits      = errors.New("mdpatch: overlapping byte edits")
	ErrUnsupportedOp         = errors.New("mdpatch: unsupported mutation op")
	ErrInvalidArgument       = errors.New("mdpatch: invalid argument")
	ErrCannotDeleteLastSlide = errors.New("mdpatch: cannot delete the last remaining slide")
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
// to TargetIndex under TargetHeadingBlockID. HeadingLevel == 0 uses auto-detected
// Kanban sections; 1..6 resolves columns at that explicit heading level.
type MoveKanbanTaskOp struct {
	TaskBlockID          mdscan.BlockID
	TargetHeadingBlockID mdscan.BlockID
	TargetIndex          int
	HeadingLevel         int // 0 = auto, 1..6 = explicit
}

func (MoveKanbanTaskOp) opKind() string { return "move_kanban_task" }

// AddKanbanTaskOp inserts a new top-level task item under TargetHeadingBlockID
// at TargetIndex (-1 or len(TaskIDs) appends at end), preserving HeaderNoteIDs and FooterNoteIDs.
type AddKanbanTaskOp struct {
	TargetHeadingBlockID mdscan.BlockID
	Title                string
	TargetIndex          int // -1 or len = append at end of task list
	HeadingLevel         int // 0 = auto, 1..6 = explicit
}

func (AddKanbanTaskOp) opKind() string { return "add_kanban_task" }

// AddKanbanColumnOp appends a new Kanban heading column after AfterHeadingBlockID
// (or at the end of the document if empty).
type AddKanbanColumnOp struct {
	AfterHeadingBlockID mdscan.BlockID // empty = append at end of document
	Level               int            // 0 = infer from doc.KanbanSections else 2; 1..6 explicit
	Title               string
}

func (AddKanbanColumnOp) opKind() string { return "add_kanban_column" }

// SectionKeyValueEntry represents a single Key: Value entry for PatchStructuredSectionOp.
type SectionKeyValueEntry struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	BoldKey *bool  `json:"boldKey,omitempty"` // nil = preserve section's existing style
}

// PatchStructuredSectionOp surgically updates Title, KeyValues, and/or BodyMarkdown
// of a StructuredSection identified by HeadingBlockID.
type PatchStructuredSectionOp struct {
	HeadingBlockID mdscan.BlockID
	Title          *string
	KeyValues      *[]SectionKeyValueEntry
	BodyMarkdown   *string
}

func (PatchStructuredSectionOp) opKind() string { return "patch_structured_section" }

// ReorderSlidesOp reorders the root thematic-break slides according to SlideOrder (permutation 0..N-1).
type ReorderSlidesOp struct {
	SlideOrder []int
}

func (ReorderSlidesOp) opKind() string { return "reorder_slides" }

// InsertSlideOp inserts a new slide after AfterSlideIndex (-1..N-1).
type InsertSlideOp struct {
	AfterSlideIndex int // -1..N-1
	ContentMarkdown string
}

func (InsertSlideOp) opKind() string { return "insert_slide" }

// DeleteSlideOp deletes SlideIndex (0..N-1) and one adjacent root thematic break.
// Returns ErrCannotDeleteLastSlide when len(doc.Slides) <= 1.
type DeleteSlideOp struct {
	SlideIndex int // 0..N-1
}

func (DeleteSlideOp) opKind() string { return "delete_slide" }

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
