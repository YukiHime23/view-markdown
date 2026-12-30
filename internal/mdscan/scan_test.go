package mdscan

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/antigravity/mdui/internal/testutil"
)

func loadFixture(t *testing.T, rel string) []byte {
	t.Helper()
	p := filepath.Join(testutil.RepoRoot(t), filepath.FromSlash(rel))
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read fixture %s: %v", p, err)
	}
	return data
}

// assertDocInvariants verifies ADR-0001 and range monotonicity/UTF-8 invariants on every Scan output.
func assertDocInvariants(t *testing.T, raw []byte, doc *ParsedDocument) {
	t.Helper()
	if doc == nil {
		t.Fatal("doc is nil")
	}
	if doc.RangeIndex == nil {
		t.Fatal("RangeIndex must be non-nil")
	}
	if doc.TaskMarkerIndex == nil {
		t.Fatal("TaskMarkerIndex must be non-nil")
	}

	// ADR-0001: JSON serialization must NEVER leak byte offsets (RangeIndex/TaskMarkerIndex/Start/End)
	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("json.Marshal(doc) failed: %v", err)
	}
	var rawMap map[string]any
	if err := json.Unmarshal(jsonBytes, &rawMap); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	for _, forbidden := range []string{"RangeIndex", "TaskMarkerIndex", "ByteRange"} {
		if _, exists := rawMap[forbidden]; exists {
			t.Fatalf("ADR-0001 violation: forbidden key %q leaked into JSON", forbidden)
		}
	}
	// Check no object in JSON has "Start" or "End" byte offset keys
	var checkNoStartEnd func(v any, path string)
	checkNoStartEnd = func(v any, path string) {
		switch tv := v.(type) {
		case map[string]any:
			for k, val := range tv {
				if k == "Start" || k == "End" || k == "ByteRange" {
					t.Fatalf("ADR-0001 violation: key %q leaked at %s", k, path)
				}
				checkNoStartEnd(val, path+"."+k)
			}
		case []any:
			for i, val := range tv {
				checkNoStartEnd(val, path+"[]")
				_ = i
			}
		}
	}
	checkNoStartEnd(rawMap, "$")

	validInputUTF8 := utf8.Valid(raw)
	seenIDs := make(map[BlockID]bool)

	minAllowed := 0
	if doc.Frontmatter != nil {
		if doc.Frontmatter.ID == "" {
			t.Fatal("Frontmatter.ID must not be empty")
		}
		seenIDs[doc.Frontmatter.ID] = true
		r, ok := doc.RangeIndex[doc.Frontmatter.ID]
		if !ok {
			t.Fatalf("missing RangeIndex entry for Frontmatter.ID %q", doc.Frontmatter.ID)
		}
		if r.Start < 0 || r.Start > r.End || r.End > len(raw) {
			t.Fatalf("Frontmatter ByteRange out of bounds: %+v (len=%d)", r, len(raw))
		}
		if validInputUTF8 && !utf8.Valid(raw[r.Start:r.End]) {
			t.Fatalf("Frontmatter ByteRange splits UTF-8 rune: %+v", r)
		}
		minAllowed = r.End
	}

	prevEnd := minAllowed
	for i, b := range doc.Blocks {
		if b.ID == "" {
			t.Fatalf("block %d has empty ID", i)
		}
		if seenIDs[b.ID] {
			t.Fatalf("duplicate BlockID %q", b.ID)
		}
		seenIDs[b.ID] = true

		r, ok := doc.RangeIndex[b.ID]
		if !ok {
			t.Fatalf("block %d (%s) missing from RangeIndex", i, b.ID)
		}
		if r.Start < prevEnd || r.Start > r.End || r.End > len(raw) {
			t.Fatalf("block %d (%s) non-monotonic/overlapping range %+v (prevEnd=%d, len=%d)", i, b.ID, r, prevEnd, len(raw))
		}
		if validInputUTF8 && !utf8.Valid(raw[r.Start:r.End]) {
			t.Fatalf("block %d (%s) range %+v produces invalid UTF-8", i, b.ID, r)
		}
		if b.RawMarkdown != string(raw[r.Start:r.End]) {
			t.Fatalf("block %d (%s) RawMarkdown mismatch:\ngot:  %q\nwant: %q", i, b.ID, b.RawMarkdown, string(raw[r.Start:r.End]))
		}
		if b.Lines.StartLine < 1 || b.Lines.EndLine < b.Lines.StartLine {
			t.Fatalf("block %d (%s) invalid LineRange: %+v", i, b.ID, b.Lines)
		}
		prevEnd = r.End

		if b.List != nil {
			var checkTasks func(items []TaskItem, parentRange ByteRange)
			checkTasks = func(items []TaskItem, parentRange ByteRange) {
				prevTaskEnd := parentRange.Start
				for _, item := range items {
					if item.ID == "" {
						t.Fatalf("TaskItem %q has empty ID", item.Text)
					}
					if seenIDs[item.ID] {
						t.Fatalf("duplicate TaskItem ID %q", item.ID)
					}
					seenIDs[item.ID] = true

					tr, hasTR := doc.RangeIndex[item.ID]
					if !hasTR {
						t.Fatalf("TaskItem %q (%s) missing from RangeIndex", item.Text, item.ID)
					}
					if tr.Start < prevTaskEnd || tr.Start > tr.End || tr.End > parentRange.End {
						t.Fatalf("TaskItem %q (%s) range %+v out of parent bounds %+v (prevTaskEnd=%d)", item.Text, item.ID, tr, parentRange, prevTaskEnd)
					}
					if validInputUTF8 && !utf8.Valid(raw[tr.Start:tr.End]) {
						t.Fatalf("TaskItem %q (%s) range %+v invalid UTF-8", item.Text, item.ID, tr)
					}

					mr, hasMR := doc.TaskMarkerIndex[item.ID]
					if !hasMR {
						t.Fatalf("TaskItem %q (%s) missing from TaskMarkerIndex", item.Text, item.ID)
					}
					if mr.End-mr.Start != 3 {
						t.Fatalf("TaskMarkerIndex[%s] len = %d, want 3", item.ID, mr.End-mr.Start)
					}
					if mr.Start < tr.Start || mr.End > tr.End {
						t.Fatalf("TaskMarkerIndex[%s] %+v outside task range %+v", item.ID, mr, tr)
					}
					markerStr := string(raw[mr.Start:mr.End])
					if markerStr != "[ ]" && markerStr != "[x]" && markerStr != "[X]" {
						t.Fatalf("TaskMarkerIndex[%s] = %q, want [ ]/[x]/[X]", item.ID, markerStr)
					}
					prevTaskEnd = tr.End
					if len(item.Children) > 0 {
						checkTasks(item.Children, tr)
					}
				}
			}
			checkTasks(b.List.TaskItems, r)
		}
	}
}

func TestScanFixturesInvariants(t *testing.T) {
	fixtures := []string{
		"testdata/fixtures/sample-smoke.md",
		"testdata/fixtures/mdscan/complex_mix.md",
		"testdata/fixtures/mdscan/ec01_kanban_notes.md",
		"testdata/fixtures/mdscan/ec02_dashes.md",
		"testdata/fixtures/mdscan/ec03_unicode_nfc_nfd.md",
		"testdata/fixtures/mdscan/ec04_tables.md",
		"testdata/fixtures/mdscan/ec05_raw_html.md",
	}
	for _, f := range fixtures {
		t.Run(filepath.Base(f), func(t *testing.T) {
			raw := loadFixture(t, f)
			doc, err := Scan(raw, nil)
			if err != nil {
				t.Fatalf("Scan failed: %v", err)
			}
			assertDocInvariants(t, raw, doc)
		})
	}
}

func TestScanComplexMix(t *testing.T) {
	raw := loadFixture(t, "testdata/fixtures/mdscan/complex_mix.md")
	doc, err := Scan(raw, nil)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	assertDocInvariants(t, raw, doc)

	if doc.Frontmatter == nil || !doc.Frontmatter.Valid {
		t.Fatalf("expected valid frontmatter, got %+v", doc.Frontmatter)
	}
	if doc.Frontmatter.ClosingDelimiter != "---" {
		t.Fatalf("ClosingDelimiter = %q, want ---", doc.Frontmatter.ClosingDelimiter)
	}

	expectedKinds := map[string]string{
		"title":     "string",
		"version":   "number",
		"published": "bool",
		"date":      "date",
		"tags":      "list",
		"meta":      "map",
	}
	gotFields := make(map[string]FrontmatterField)
	for _, f := range doc.Frontmatter.Fields {
		gotFields[f.Key] = f
	}
	for k, wantKind := range expectedKinds {
		f, ok := gotFields[k]
		if !ok {
			t.Fatalf("missing frontmatter field %q", k)
		}
		if f.Kind != wantKind {
			t.Fatalf("field %q kind = %q, want %q", k, f.Kind, wantKind)
		}
	}

	var sawAlert, sawBQ, sawTable, sawMermaid, sawMath, sawHTML, sawHR bool
	for _, b := range doc.Blocks {
		switch b.Kind {
		case BlockKindAlert:
			sawAlert = true
			if b.Alert == nil || b.Alert.AlertType != "NOTE" {
				t.Fatalf("unexpected alert: %+v", b.Alert)
			}
			if !strings.Contains(b.Alert.Body, "Second line of alert.") {
				t.Fatalf("unexpected alert body: %q", b.Alert.Body)
			}
		case BlockKindBlockquote:
			sawBQ = true
		case BlockKindTable:
			sawTable = true
		case BlockKindCodeBlock:
			if b.Code != nil && b.Code.IsMermaid {
				sawMermaid = true
			}
		case BlockKindMathBlock:
			sawMath = true
			if b.Math == nil || b.Math.Content != "E = mc^2" || b.Math.RawDelimiter != "$$" {
				t.Fatalf("unexpected math block: %+v", b.Math)
			}
		case BlockKindRawHTML:
			sawHTML = true
			if !b.IsPassthrough {
				t.Fatal("raw_html must have IsPassthrough=true")
			}
		case BlockKindThematicBreak:
			sawHR = true
		}
	}
	if !sawAlert || !sawBQ || !sawTable || !sawMermaid || !sawMath || !sawHTML || !sawHR {
		t.Fatalf("missing expected block kinds: alert=%v bq=%v table=%v mermaid=%v math=%v html=%v hr=%v",
			sawAlert, sawBQ, sawTable, sawMermaid, sawMath, sawHTML, sawHR)
	}
}

func TestEC01KanbanHeaderFooterNotes(t *testing.T) {
	raw := loadFixture(t, "testdata/fixtures/mdscan/ec01_kanban_notes.md")
	doc, err := Scan(raw, nil)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	assertDocInvariants(t, raw, doc)

	if len(doc.KanbanSections) != 3 {
		t.Fatalf("got %d KanbanSections, want 3 (Todo, Doing, Done): %+v", len(doc.KanbanSections), doc.KanbanSections)
	}

	todo := doc.KanbanSections[0]
	if todo.Title != "Todo" || todo.Level != 2 {
		t.Fatalf("unexpected Todo section: %+v", todo)
	}
	if len(todo.HeaderNoteIDs) != 1 || len(todo.TaskIDs) != 2 || len(todo.FooterNoteIDs) != 2 {
		t.Fatalf("Todo partition mismatch: header=%d tasks=%d footer=%d",
			len(todo.HeaderNoteIDs), len(todo.TaskIDs), len(todo.FooterNoteIDs))
	}

	// Verify Task A's full range includes its nested subtask, plain sub-bullet, and nested code block
	var taskA *TaskItem
	for _, b := range doc.Blocks {
		if b.Kind == BlockKindList && b.List != nil && len(b.List.TaskItems) > 0 && b.List.TaskItems[0].Text == "Task A" {
			taskA = &b.List.TaskItems[0]
			break
		}
	}
	if taskA == nil {
		t.Fatal("Task A not found")
	}
	taskARange := doc.RangeIndex[taskA.ID]
	taskASlice := string(raw[taskARange.Start:taskARange.End])
	if !strings.Contains(taskASlice, "Subtask A1") || !strings.Contains(taskASlice, "Plain sub-bullet") || !strings.Contains(taskASlice, `fmt.Println("inside task A")`) {
		t.Fatalf("Task A range did not capture full subtree:\n%s", taskASlice)
	}
	if strings.Contains(taskASlice, "Task B") {
		t.Fatalf("Task A range leaked into Task B:\n%s", taskASlice)
	}
	if len(taskA.Children) != 1 || taskA.Children[0].Text != "Subtask A1" || taskA.Children[0].Depth != 1 {
		t.Fatalf("unexpected Task A children: %+v", taskA.Children)
	}
	if _, ok := doc.TaskMarkerIndex[taskA.Children[0].ID]; !ok {
		t.Fatal("nested TaskItem missing from TaskMarkerIndex")
	}

	doing := doc.KanbanSections[1]
	if doing.Title != "Doing" || len(doing.HeaderNoteIDs) != 1 || len(doing.TaskIDs) != 2 || len(doing.FooterNoteIDs) != 2 {
		t.Fatalf("Doing partition mismatch: %+v", doing)
	}

	done := doc.KanbanSections[2]
	if done.Title != "Done" || len(done.HeaderNoteIDs) != 1 || len(done.TaskIDs) != 0 || len(done.FooterNoteIDs) != 0 {
		t.Fatalf("Done partition mismatch (must stop at thematic_break): %+v", done)
	}
}

func TestEC02DashesVariants(t *testing.T) {
	raw := loadFixture(t, "testdata/fixtures/mdscan/ec02_dashes.md")
	doc, err := Scan(raw, nil)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	assertDocInvariants(t, raw, doc)

	if doc.Frontmatter == nil || !doc.Frontmatter.Valid || doc.Frontmatter.ClosingDelimiter != "..." {
		t.Fatalf("expected frontmatter closed by ..., got %+v", doc.Frontmatter)
	}
	if doc.Style.PreferredFenceChar != '`' {
		// Equal 1 ``` and 1 ~~~ -> default '`'
		t.Fatalf("PreferredFenceChar = %c, want `", doc.Style.PreferredFenceChar)
	}

	// Blocks: Setext H2, Paragraph, Fenced ```, Fenced ~~~, ThematicBreak, Paragraph
	if len(doc.Blocks) != 6 {
		t.Fatalf("got %d blocks, want 6", len(doc.Blocks))
	}
	if doc.Blocks[0].Kind != BlockKindHeading || doc.Blocks[0].Heading == nil || !doc.Blocks[0].Heading.Setext || doc.Blocks[0].Heading.Level != 2 {
		t.Fatalf("block 0 should be Setext H2, got %+v", doc.Blocks[0])
	}
	if doc.Blocks[2].Kind != BlockKindCodeBlock || doc.Blocks[2].Code.FenceChar != '`' {
		t.Fatalf("block 2 should be backtick code block, got %+v", doc.Blocks[2])
	}
	if doc.Blocks[3].Kind != BlockKindCodeBlock || doc.Blocks[3].Code.FenceChar != '~' {
		t.Fatalf("block 3 should be tilde code block, got %+v", doc.Blocks[3])
	}
	if doc.Blocks[4].Kind != BlockKindThematicBreak {
		t.Fatalf("block 4 should be thematic_break, got %+v", doc.Blocks[4])
	}

	// Also test invalid YAML frontmatter
	invalidYAML := []byte("---\ntitle: [unclosed\n---\n\n# Body\n")
	docInv, err := Scan(invalidYAML, nil)
	if err != nil {
		t.Fatalf("invalid YAML should not return fatal error: %v", err)
	}
	assertDocInvariants(t, invalidYAML, docInv)
	if docInv.Frontmatter == nil || docInv.Frontmatter.Valid || docInv.Frontmatter.ParseError == "" {
		t.Fatalf("expected invalid frontmatter with ParseError, got %+v", docInv.Frontmatter)
	}
	if len(docInv.Warnings) == 0 {
		t.Fatal("expected ScanWarning for invalid YAML")
	}
	if len(docInv.Blocks) != 1 || docInv.Blocks[0].Kind != BlockKindHeading {
		t.Fatalf("expected body heading despite invalid YAML, got %+v", docInv.Blocks)
	}

	// Unclosed --- at line 1 is thematic break, not frontmatter
	unclosed := []byte("---\n\n# Heading\n")
	docUnclosed, err := Scan(unclosed, nil)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	assertDocInvariants(t, unclosed, docUnclosed)
	if docUnclosed.Frontmatter != nil {
		t.Fatalf("unclosed --- should not be frontmatter, got %+v", docUnclosed.Frontmatter)
	}
	if len(docUnclosed.Blocks) != 2 || docUnclosed.Blocks[0].Kind != BlockKindThematicBreak {
		t.Fatalf("expected thematic break + heading, got %+v", docUnclosed.Blocks)
	}
}

func TestEC03EdgeInputsAndEncodings(t *testing.T) {
	t.Run("zero_byte", func(t *testing.T) {
		doc, err := Scan([]byte{}, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertDocInvariants(t, []byte{}, doc)
		if len(doc.Blocks) != 0 || doc.Frontmatter != nil || doc.Style.LineEnding != "\n" || doc.Style.TrailingNewline {
			t.Fatalf("unexpected zero-byte doc: %+v", doc)
		}
	})

	t.Run("bom_only", func(t *testing.T) {
		raw := []byte{0xEF, 0xBB, 0xBF}
		doc, err := Scan(raw, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertDocInvariants(t, raw, doc)
		if !doc.Style.HasUTF8BOM || len(doc.Blocks) != 0 || doc.Style.TrailingNewline {
			t.Fatalf("unexpected BOM-only doc: %+v", doc)
		}
	})

	t.Run("bom_crlf_frontmatter_nfd_zwj_no_trailing_nl", func(t *testing.T) {
		// NFD "ệ" = 'e' + U+0323 (\xCC\xA3) + U+0302 (\xCC\x82)
		nfd := "Vie\u0323\u0302t Nam"
		zwj := "👨\u200d👩\u200d👧\u200d👦"
		content := "\xEF\xBB\xBF---\r\ntitle: " + nfd + "\r\n---\r\n\r\n# " + zwj + "\r\n\r\n* [ ] Task " + nfd
		raw := []byte(content)
		doc, err := Scan(raw, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertDocInvariants(t, raw, doc)
		if !doc.Style.HasUTF8BOM || doc.Style.LineEnding != "\r\n" || doc.Style.MixedLineEndings || doc.Style.TrailingNewline {
			t.Fatalf("unexpected style: %+v", doc.Style)
		}
		if doc.Style.PreferredListMark != '*' {
			t.Fatalf("PreferredListMark = %c, want *", doc.Style.PreferredListMark)
		}
		if doc.Frontmatter == nil || !doc.Frontmatter.Valid {
			t.Fatalf("expected valid BOM frontmatter, got %+v", doc.Frontmatter)
		}
		fmRange := doc.RangeIndex[doc.Frontmatter.ID]
		if fmRange.Start != 3 {
			t.Fatalf("BOM frontmatter Start = %d, want 3", fmRange.Start)
		}
	})

	t.Run("mixed_line_endings", func(t *testing.T) {
		raw := []byte("# H1\r\n\r\nLine 1\nLine 2\n\n- item\n")
		doc, err := Scan(raw, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertDocInvariants(t, raw, doc)
		if doc.Style.CRLFCount != 2 || doc.Style.LFCount != 4 || !doc.Style.MixedLineEndings || doc.Style.LineEnding != "\n" {
			t.Fatalf("unexpected mixed EOL style: %+v", doc.Style)
		}
	})
}

func TestEC04UnevenTables(t *testing.T) {
	raw := loadFixture(t, "testdata/fixtures/mdscan/ec04_tables.md")
	doc, err := Scan(raw, nil)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	assertDocInvariants(t, raw, doc)

	var tbl *TableBlock
	for _, b := range doc.Blocks {
		if b.Kind == BlockKindTable {
			tbl = b.Table
			break
		}
	}
	if tbl == nil {
		t.Fatal("table block not found")
	}
	if len(tbl.Headers) != 3 {
		t.Fatalf("got %d headers, want 3: %#v", len(tbl.Headers), tbl.Headers)
	}
	if tbl.Alignments[0] != TableAlignLeft || tbl.Alignments[1] != TableAlignCenter || tbl.Alignments[2] != TableAlignRight {
		t.Fatalf("unexpected alignments: %#v", tbl.Alignments)
	}
	if len(tbl.Rows) != 4 {
		t.Fatalf("got %d rows, want 4", len(tbl.Rows))
	}
	// Row 0: inline markdown preserved
	if tbl.Rows[0][0] != "**bold**" || tbl.Rows[0][1] != "`a | b`" || tbl.Rows[0][2] != "line1<br>line2" {
		t.Fatalf("row 0 mismatch: %#v", tbl.Rows[0])
	}
	// Row 1: escaped pipe + short row padded with ""
	if tbl.Rows[1][0] != `escaped \| pipe` || tbl.Rows[1][1] != "short" || tbl.Rows[1][2] != "" {
		t.Fatalf("row 1 mismatch: %#v", tbl.Rows[1])
	}
	// Row 2: extra cell recorded in ExtraCells + TABLE_EXTRA_CELLS warning
	if len(tbl.ExtraCells) != 1 || tbl.ExtraCells[0] != 2 {
		t.Fatalf("ExtraCells = %#v, want [2]", tbl.ExtraCells)
	}
	foundWarn := false
	for _, w := range doc.Warnings {
		if w.Code == "TABLE_EXTRA_CELLS" && w.Line == 7 {
			foundWarn = true
		}
	}
	if !foundWarn {
		t.Fatalf("expected TABLE_EXTRA_CELLS warning on line 7, got %+v", doc.Warnings)
	}
}

func TestEC05RawHTMLAndMathVariants(t *testing.T) {
	raw := loadFixture(t, "testdata/fixtures/mdscan/ec05_raw_html.md")
	doc, err := Scan(raw, nil)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	assertDocInvariants(t, raw, doc)

	htmlCount := 0
	for _, b := range doc.Blocks {
		if b.Kind == BlockKindRawHTML {
			htmlCount++
			if !b.IsPassthrough {
				t.Fatal("RawHTML block must have IsPassthrough=true")
			}
		}
	}
	if htmlCount < 4 {
		t.Fatalf("expected >= 4 RawHTML blocks (<details>, <kbd>, <div>, <!-- -->), got %d", htmlCount)
	}

	// Test single-line math block followed immediately by heading
	mathInput := []byte("$$a^2 + b^2 = c^2$$\n# After Math\n")
	mdoc, err := Scan(mathInput, nil)
	if err != nil {
		t.Fatalf("Scan math failed: %v", err)
	}
	assertDocInvariants(t, mathInput, mdoc)
	if len(mdoc.Blocks) != 2 || mdoc.Blocks[0].Kind != BlockKindMathBlock || mdoc.Blocks[1].Kind != BlockKindHeading {
		t.Fatalf("expected [math_block, heading], got %+v", mdoc.Blocks)
	}
	if mdoc.Blocks[0].Math.Content != "a^2 + b^2 = c^2" {
		t.Fatalf("math content = %q", mdoc.Blocks[0].Math.Content)
	}

	// Test multi-line math block followed immediately by heading (no blank line)
	mathMulti := []byte("$$\nx + y = z\n$$\n# After Multi Math\n")
	mdoc2, err := Scan(mathMulti, nil)
	if err != nil {
		t.Fatalf("Scan multi-line math failed: %v", err)
	}
	assertDocInvariants(t, mathMulti, mdoc2)
	if len(mdoc2.Blocks) != 2 || mdoc2.Blocks[0].Kind != BlockKindMathBlock || mdoc2.Blocks[1].Kind != BlockKindHeading {
		t.Fatalf("expected [math_block, heading] for multi-line math, got %+v", mdoc2.Blocks)
	}
	if mdoc2.Blocks[0].Math.Content != "x + y = z" {
		t.Fatalf("multi math content = %q", mdoc2.Blocks[0].Math.Content)
	}
}

func TestBlockIDStabilityWithPrev(t *testing.T) {
	orig := []byte("# Title\n\nParagraph 1.\n\nParagraph 2.\n\n- [ ] Task one\n- [ ] Task two\n\nEnd paragraph.\n")
	doc1, err := Scan(orig, nil)
	if err != nil {
		t.Fatalf("Scan 1 failed: %v", err)
	}
	assertDocInvariants(t, orig, doc1)

	// Edit middle paragraph only
	edited := []byte("# Title\n\nParagraph 1.\n\nParagraph 2 EDITED.\n\n- [ ] Task one\n- [ ] Task two\n\nEnd paragraph.\n")
	doc2, err := Scan(edited, doc1)
	if err != nil {
		t.Fatalf("Scan 2 failed: %v", err)
	}
	assertDocInvariants(t, edited, doc2)

	if len(doc1.Blocks) != len(doc2.Blocks) {
		t.Fatalf("block count changed: %d vs %d", len(doc1.Blocks), len(doc2.Blocks))
	}
	for i := range doc1.Blocks {
		if doc1.Blocks[i].ID != doc2.Blocks[i].ID {
			t.Fatalf("block %d ID changed: %s -> %s", i, doc1.Blocks[i].ID, doc2.Blocks[i].ID)
		}
	}

	// Insert a block in the middle; prefix and suffix blocks keep exact IDs
	inserted := []byte("# Title\n\nParagraph 1.\n\nInserted block.\n\nParagraph 2.\n\n- [ ] Task one\n- [ ] Task two\n\nEnd paragraph.\n")
	doc3, err := Scan(inserted, doc1)
	if err != nil {
		t.Fatalf("Scan 3 failed: %v", err)
	}
	assertDocInvariants(t, inserted, doc3)

	if doc3.Blocks[0].ID != doc1.Blocks[0].ID || doc3.Blocks[1].ID != doc1.Blocks[1].ID {
		t.Fatal("prefix BlockIDs changed after middle insert")
	}
	if doc3.Blocks[len(doc3.Blocks)-1].ID != doc1.Blocks[len(doc1.Blocks)-1].ID ||
		doc3.Blocks[len(doc3.Blocks)-2].ID != doc1.Blocks[len(doc1.Blocks)-2].ID {
		t.Fatal("suffix BlockIDs changed after middle insert")
	}
}

func TestAdditionalBoundaryEdgeCases(t *testing.T) {
	t.Run("setext_h1_empty_fence_unclosed_fence_eof", func(t *testing.T) {
		raw := []byte("Main Title\n===\n\n```\n```\n\n# \n\n```go\nunclosed := true")
		doc, err := Scan(raw, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertDocInvariants(t, raw, doc)
		if len(doc.Blocks) != 4 {
			t.Fatalf("got %d blocks, want 4: %+v", len(doc.Blocks), doc.Blocks)
		}
		if doc.Blocks[0].Kind != BlockKindHeading || !doc.Blocks[0].Heading.Setext || doc.Blocks[0].Heading.Level != 1 {
			t.Fatalf("block 0 should be Setext H1, got %+v", doc.Blocks[0])
		}
		if doc.Blocks[1].Kind != BlockKindCodeBlock || doc.Blocks[1].Code.Content != "" {
			t.Fatalf("block 1 should be empty fenced code, got %+v", doc.Blocks[1])
		}
		if doc.Blocks[2].Kind != BlockKindHeading || doc.Blocks[2].Heading.Level != 1 {
			t.Fatalf("block 2 should be empty ATX H1, got %+v", doc.Blocks[2])
		}
		if doc.Blocks[3].Kind != BlockKindCodeBlock || doc.Blocks[3].Code.Language != "go" || doc.Blocks[3].Code.Content != "unclosed := true" {
			t.Fatalf("block 3 should be unclosed go fenced code, got %+v", doc.Blocks[3])
		}
	})

	t.Run("deeply_nested_tasks_3_levels", func(t *testing.T) {
		raw := []byte("- [ ] L0\n  - [x] L1\n    - [X] L2\n")
		doc, err := Scan(raw, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertDocInvariants(t, raw, doc)
		if len(doc.Blocks) != 1 || doc.Blocks[0].List == nil || len(doc.Blocks[0].List.TaskItems) != 1 {
			t.Fatalf("unexpected blocks: %+v", doc.Blocks)
		}
		l0 := doc.Blocks[0].List.TaskItems[0]
		if l0.Depth != 0 || len(l0.Children) != 1 {
			t.Fatalf("unexpected l0: %+v", l0)
		}
		l1 := l0.Children[0]
		if l1.Depth != 1 || !l1.Checked || len(l1.Children) != 1 {
			t.Fatalf("unexpected l1: %+v", l1)
		}
		l2 := l1.Children[0]
		if l2.Depth != 2 || !l2.Checked {
			t.Fatalf("unexpected l2: %+v", l2)
		}
	})

	t.Run("alert_all_types_case_insensitive", func(t *testing.T) {
		raw := []byte("> [!tip]\n> Use `Scan`.\n\n> [!CAUTION]\n> Watch out.\n")
		doc, err := Scan(raw, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertDocInvariants(t, raw, doc)
		if len(doc.Blocks) != 2 {
			t.Fatalf("got %d blocks, want 2", len(doc.Blocks))
		}
		if doc.Blocks[0].Kind != BlockKindAlert || doc.Blocks[0].Alert.AlertType != "TIP" {
			t.Fatalf("unexpected block 0: %+v", doc.Blocks[0])
		}
		if doc.Blocks[1].Kind != BlockKindAlert || doc.Blocks[1].Alert.AlertType != "CAUTION" {
			t.Fatalf("unexpected block 1: %+v", doc.Blocks[1])
		}
	})
}

func build1MiBMarkdown() []byte {
	// Realistic 1 MiB document (~15,000 lines, ~70 bytes/line) mixing headings,
	// Vietnamese/emoji prose, task lists, GFM tables, and fenced code blocks.
	chunk := "## Section Heading: Architectural Specification & Operations\n\n" +
		"Paragraph with **Tiếng Việt có dấu** (Đà Nẵng, phở bò, kiểm thử tự động) and emoji 👨‍👩‍👧‍👦 plus `inline code` and detailed technical notes explaining surgical byte splicing.\n\n" +
		"- [ ] Task alpha with detailed checklist description and verification criteria for surgical patching\n" +
		"  - [x] Subtask beta validating UTF-8 boundaries and BOM handling across Windows CRLF files\n" +
		"- [ ] Task gamma ensuring deterministic BlockID stability across incremental edits\n\n" +
		"| Module Name | Primary Responsibility | Alignment | Verification Status |\n" +
		"| :--- | :--- | :---: | ---: |\n" +
		"| `internal/mdscan` | AST scanning, FileStyle detection, and byte ranges | `a | b` | Verified |\n" +
		"| `internal/mdpatch` | Surgical byte-range patching and YAML preservation | `c | d` | Planned |\n\n" +
		"```go\nfunc scanAndVerify(raw []byte) error {\n\tdoc, err := Scan(raw, nil)\n\treturn err\n}\n```\n\n"

	var buf bytes.Buffer
	buf.Grow(1024*1024 + len(chunk))
	buf.WriteString("---\ntitle: Benchmark 1MiB\nversion: 1\n---\n\n")
	for buf.Len() < 1024*1024 {
		buf.WriteString(chunk)
	}
	return buf.Bytes()
}

func BenchmarkScan1MiB(b *testing.B) {
	raw := build1MiBMarkdown()
	b.SetBytes(int64(len(raw)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := Scan(raw, nil)
		if err != nil {
			b.Fatal(err)
		}
		if len(doc.Blocks) == 0 {
			b.Fatal("empty blocks")
		}
	}
}
