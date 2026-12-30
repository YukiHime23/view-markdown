package mdscan

// BlockID uniquely and stably identifies a structural block or task item
// within a ParsedDocument.
type BlockID string

// ByteRange represents a half-open UTF-8 byte interval [Start, End) on raw input.
// It must never be serialized to the frontend (ADR-0001).
type ByteRange struct {
	Start int
	End   int
}

// LineRange represents a 1-based inclusive line interval [StartLine, EndLine].
type LineRange struct {
	StartLine int
	EndLine   int
}

// FileStyle captures the formatting conventions observed in the source file
// so surgical patches preserve local style.
type FileStyle struct {
	HasUTF8BOM         bool
	LineEnding         string // "\n" or "\r\n" (majority, default "\n")
	LFCount            int
	CRLFCount          int
	MixedLineEndings   bool
	PreferredListMark  byte // '-', '*', '+', default '-'
	PreferredFenceChar byte // '`', '~', default '`'
	TrailingNewline    bool
}

// BlockKind enumerates top-level and task block kinds produced by Scan.
type BlockKind string

const (
	BlockKindHeading       BlockKind = "heading"
	BlockKindParagraph     BlockKind = "paragraph"
	BlockKindList          BlockKind = "list"
	BlockKindTaskItem      BlockKind = "task_item"
	BlockKindTable         BlockKind = "table"
	BlockKindBlockquote    BlockKind = "blockquote"
	BlockKindAlert         BlockKind = "alert"
	BlockKindCodeBlock     BlockKind = "code_block"
	BlockKindMathBlock     BlockKind = "math_block"
	BlockKindThematicBreak BlockKind = "thematic_break"
	BlockKindRawHTML       BlockKind = "raw_html"
	BlockKindUnknown       BlockKind = "unknown"
)

// FrontmatterField represents a single parsed key/value entry from YAML frontmatter.
type FrontmatterField struct {
	Key     string
	Kind    string // "string" | "number" | "bool" | "date" | "list" | "map" | "null"
	Value   any
	RawYAML string
}

// FrontmatterBlock holds the line-1 YAML frontmatter block metadata and fields.
type FrontmatterBlock struct {
	ID               BlockID
	RawYAML          string
	ClosingDelimiter string // "---" or "..."
	Valid            bool
	ParseError       string
	Fields           []FrontmatterField
}

// TableAlign represents GFM column alignment.
type TableAlign string

const (
	TableAlignNone   TableAlign = "none"
	TableAlignLeft   TableAlign = "left"
	TableAlignCenter TableAlign = "center"
	TableAlignRight  TableAlign = "right"
)

// TableBlock holds normalized GFM table data.
type TableBlock struct {
	Headers    []string
	Alignments []TableAlign
	Rows       [][]string
	ExtraCells []int // 0-based body row indices exceeding len(Headers)
}

// TaskItem represents a task list item and its nested child task items.
type TaskItem struct {
	ID       BlockID
	Checked  bool
	ListMark byte
	Text     string
	Indent   int
	Depth    int
	Children []TaskItem
}

// ListBlock holds list metadata and extracted top-level task items.
type ListBlock struct {
	Ordered   bool
	ListMark  byte
	HasTasks  bool
	TaskItems []TaskItem
}

// AlertBlock holds a GitHub Alert callout (> [!NOTE|TIP|IMPORTANT|WARNING|CAUTION]).
type AlertBlock struct {
	AlertType string // NOTE | TIP | IMPORTANT | WARNING | CAUTION
	Body      string
}

// CodeBlock holds a fenced or indented code block.
type CodeBlock struct {
	Language  string
	FenceChar byte
	IsMermaid bool
	Content   string
}

// MathBlock holds a display math block (e.g. $$...$$).
type MathBlock struct {
	Content      string
	RawDelimiter string
}

// HeadingBlock holds an ATX or Setext heading.
type HeadingBlock struct {
	Level  int
	Text   string
	Setext bool
}

// Block is a typed DTO representing a single top-level Markdown block.
// It intentionally contains NO ByteRange fields (ADR-0001).
type Block struct {
	ID            BlockID
	Kind          BlockKind
	Lines         LineRange
	RawMarkdown   string
	IsPassthrough bool
	Heading       *HeadingBlock
	Table         *TableBlock
	List          *ListBlock
	Alert         *AlertBlock
	Code          *CodeBlock
	Math          *MathBlock
}

// KanbanSection partitions blocks under a Kanban heading H_k until the next
// heading <= k or a root thematic break (EC-01).
type KanbanSection struct {
	HeadingBlockID BlockID
	Level          int
	Title          string
	HeaderNoteIDs  []BlockID
	TaskIDs        []BlockID
	FooterNoteIDs  []BlockID
}

// SectionKeyValue represents a single "- Key: Value" or "- **Key**: Value"
// attribute line in a StructuredSection's leading attribute list.
type SectionKeyValue struct {
	Key      string
	Value    string
	BoldKey  bool
	ListMark byte // '-', '*', '+'
}

// StructuredSection represents a sibling heading section with optional leading
// Key: Value attributes and trailing Markdown body blocks (Lens 4).
type StructuredSection struct {
	HeadingBlockID  BlockID
	Level           int
	Title           string
	AttrListBlockID BlockID // empty if this sibling has no leading Key: Value list
	KeyValues       []SectionKeyValue
	BodyBlockIDs    []BlockID
	BodyMarkdown    string
}

// StructuredSectionGroup groups contiguous sibling StructuredSections of the
// same heading level under a common enclosing parent heading (or root).
type StructuredSectionGroup struct {
	Anchor          string // "sections#0", "sections#1", ...
	ParentTitle     string
	ParentHeadingID BlockID
	Level           int // 2..4
	Sections        []StructuredSection
}

// SlideSegment represents a single slide partitioned by root thematic breaks (Lens 5).
type SlideSegment struct {
	Index         int
	Title         string
	BlockIDs      []BlockID
	BreakBeforeID BlockID // empty on slide 0
	BreakAfterID  BlockID // empty on last slide
}

// ScanWarning reports non-fatal anomalies detected during scanning.
type ScanWarning struct {
	Code    string
	Message string
	BlockID BlockID
	Line    int
}

// ParsedDocument is the full scan result of a Markdown file.
// RangeIndex and TaskMarkerIndex stay strictly on the Go side (json:"-").
type ParsedDocument struct {
	Style                   FileStyle
	Frontmatter             *FrontmatterBlock
	Blocks                  []Block
	KanbanSections          []KanbanSection
	KanbanByLevel           map[int][]KanbanSection `json:",omitempty"`
	StructuredSectionGroups []StructuredSectionGroup
	Slides                  []SlideSegment
	Warnings                []ScanWarning
	RangeIndex              map[BlockID]ByteRange `json:"-"`
	TaskMarkerIndex         map[BlockID]ByteRange `json:"-"`
}
