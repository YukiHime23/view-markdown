package mdpatch

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/antigravity/mdui/internal/mdscan"
)

func TestRegression_NastyComboRoundTripAndSurgicalLocality(t *testing.T) {
	nfd := "Vie\u0323\u0302t Nam"
	zwj := "👨\u200d👩\u200d👧\u200d👦"

	// Nasty combination: BOM + CRLF + "..." frontmatter + Setext H2 + --- inside ~~~ +
	// uneven table + <details> + $$math$$ + Kanban with HeaderNotes/FooterNotes + EOF no trailing NL
	raw := []byte("\xEF\xBB\xBF" +
		"---\r\n" +
		"# keep this comment\r\n" +
		"title: \"Nasty " + nfd + "\"\r\n" +
		"tags: [a, b]\r\n" +
		"...\r\n" +
		"\r\n" +
		"Setext Section\r\n" +
		"---\r\n" +
		"\r\n" +
		"~~~\r\n" +
		"---\r\n" +
		"code " + zwj + "\r\n" +
		"~~~\r\n" +
		"\r\n" +
		"| H1 | H2 | H3 |\r\n" +
		"| :--- | :---: | ---: |\r\n" +
		"| `a | b` | esc \\| p | " + nfd + " |\r\n" +
		"| missing |\r\n" +
		"\r\n" +
		"<details>\r\n" +
		"<summary>Raw HTML</summary>\r\n" +
		"Body " + zwj + "\r\n" +
		"</details>\r\n" +
		"\r\n" +
		"$$x^2 + y^2 = z^2$$\r\n" +
		"\r\n" +
		"## Todo\r\n" +
		"\r\n" +
		"Todo header note.\r\n" +
		"\r\n" +
		"- [ ] Task Alpha " + zwj + "\r\n" +
		"  - [ ] Sub Alpha\r\n" +
		"- [x] Task Beta " + nfd + "\r\n" +
		"\r\n" +
		"Todo footer note.\r\n" +
		"\r\n" +
		"## Doing\r\n" +
		"\r\n" +
		"Doing header note.\r\n" +
		"\r\n" +
		"* [ ] Doing One\r\n" +
		"\r\n" +
		"Doing footer note at EOF without newline")

	origHash := sha256Hex(raw)
	doc := scanMust(t, raw)

	// 1. No-op SHA-256 identity
	resNoop, err := Apply(raw, doc, ReplaceFullDocumentOp{RawMarkdown: strings.ReplaceAll(string(raw), "\r\n", "\n")})
	if err != nil {
		t.Fatalf("noop ReplaceFullDocumentOp err: %v", err)
	}
	if sha256Hex(resNoop.NewBytes) != origHash || len(resNoop.Touched) != 0 {
		t.Fatalf("No-op SHA-256 failed on nasty combo")
	}

	// 2. Patch frontmatter -> body bytes untouched
	resFM, err := Apply(raw, doc, PatchFrontmatterOp{
		Upserts: []FrontmatterEntry{{Key: "status", Value: "verified"}},
	})
	if err != nil {
		t.Fatalf("PatchFrontmatterOp err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, resFM)
	if !bytes.HasPrefix(resFM.NewBytes, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("UTF-8 BOM lost")
	}
	if !strings.Contains(string(resFM.NewBytes), "# keep this comment\r\n") {
		t.Fatalf("YAML comment lost")
	}
	if !strings.Contains(string(resFM.NewBytes), "\r\n...\r\n") {
		t.Fatalf("closing '...' delimiter lost")
	}

	// 3. Patch uneven table short cell -> only that line touched
	doc2 := scanMust(t, resFM.NewBytes)
	var tblID mdscan.BlockID
	for _, b := range doc2.Blocks {
		if b.Kind == mdscan.BlockKindTable {
			tblID = b.ID
			break
		}
	}
	resTbl, err := Apply(resFM.NewBytes, doc2, PatchTableOp{
		BlockID: tblID,
		CellEdits: []TableCellEdit{
			{Row: 1, Col: 2, Value: "x | y `p | q`"},
		},
	})
	if err != nil {
		t.Fatalf("PatchTableOp err: %v", err)
	}
	assertOnlyTouchedChanged(t, resFM.NewBytes, resTbl)
	if !strings.Contains(string(resTbl.NewBytes), "| missing |  | x \\| y `p | q` |\r\n") {
		t.Fatalf("uneven table patch mismatch:\n%s", string(resTbl.NewBytes))
	}

	// 4. Move Kanban Task Alpha from Todo ('-') to Doing ('*') with HeaderNotes & FooterNotes & EOF no trailing NL
	doc3 := scanMust(t, resTbl.NewBytes)
	var todo, doing mdscan.KanbanSection
	for _, sec := range doc3.KanbanSections {
		if sec.Title == "Todo" {
			todo = sec
		} else if sec.Title == "Doing" {
			doing = sec
		}
	}
	if todo.HeadingBlockID == "" || doing.HeadingBlockID == "" || len(todo.TaskIDs) == 0 {
		t.Fatalf("expected Todo (with tasks) and Doing KanbanSections, got %+v", doc3.KanbanSections)
	}
	resMove, err := Apply(resTbl.NewBytes, doc3, MoveKanbanTaskOp{
		TaskBlockID:          todo.TaskIDs[0],
		TargetHeadingBlockID: doing.HeadingBlockID,
		TargetIndex:          1,
	})
	if err != nil {
		t.Fatalf("MoveKanbanTaskOp err: %v", err)
	}
	assertOnlyTouchedChanged(t, resTbl.NewBytes, resMove)

	outMove := string(resMove.NewBytes)
	if !strings.Contains(outMove, "* [ ] Doing One\r\n* [ ] Task Alpha "+zwj+"\r\n  - [ ] Sub Alpha\r\n\r\nDoing footer note at EOF without newline") {
		t.Fatalf("Kanban move output unexpected:\n%q", outMove)
	}
	if !strings.Contains(outMove, "Todo header note.") || !strings.Contains(outMove, "Todo footer note.") || !strings.Contains(outMove, "Doing header note.") {
		t.Fatalf("lost header/footer notes:\n%s", outMove)
	}
	if strings.HasSuffix(outMove, "\n") {
		t.Fatalf("expected EOF without trailing newline to be preserved, got trailing newline")
	}
}

func TestRegression_KanbanMoveEOFAndEmptyTargetEdgeCases(t *testing.T) {
	t.Run("move_task_sitting_at_eof_without_newline_to_earlier_column", func(t *testing.T) {
		raw := []byte("## Todo\n\n- [ ] A\n\n## Doing\n\n- [ ] B")
		doc := scanMust(t, raw)
		todo := doc.KanbanSections[0]
		doing := doc.KanbanSections[1]

		res, err := Apply(raw, doc, MoveKanbanTaskOp{
			TaskBlockID:          doing.TaskIDs[0],
			TargetHeadingBlockID: todo.HeadingBlockID,
			TargetIndex:          1,
		})
		if err != nil {
			t.Fatalf("MoveKanbanTaskOp err: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, res)
		doc2 := scanMust(t, res.NewBytes)
		if len(doc2.KanbanSections[0].TaskIDs) != 2 {
			t.Fatalf("expected 2 tasks in Todo, got %d; raw=%q", len(doc2.KanbanSections[0].TaskIDs), string(res.NewBytes))
		}
		if !strings.Contains(string(res.NewBytes), "- [ ] A\n- [ ] B\n") {
			t.Fatalf("unexpected moved task formatting: %q", string(res.NewBytes))
		}
	})

	t.Run("move_task_into_empty_column_at_eof_without_newline", func(t *testing.T) {
		raw := []byte("## Todo\n\n- [ ] A\n- [ ] B\n\n## Done\n\nNothing yet")
		doc := scanMust(t, raw)
		todo := doc.KanbanSections[0]
		done := doc.KanbanSections[1]

		res, err := Apply(raw, doc, MoveKanbanTaskOp{
			TaskBlockID:          todo.TaskIDs[0],
			TargetHeadingBlockID: done.HeadingBlockID,
			TargetIndex:          0,
		})
		if err != nil {
			t.Fatalf("MoveKanbanTaskOp err: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, res)
		want := "## Todo\n\n- [ ] B\n\n## Done\n\nNothing yet\n\n- [ ] A"
		if string(res.NewBytes) != want {
			t.Fatalf("got %q, want %q", string(res.NewBytes), want)
		}
	})

	t.Run("move_task_into_empty_column_with_header_and_footer_no_tasks", func(t *testing.T) {
		// Empty target column with only heading (at EOF without newline)
		raw := []byte("## Todo\n\n- [ ] A\n- [ ] B\n\n## Done")
		doc := scanMust(t, raw)
		todo := doc.KanbanSections[0]
		var doneID mdscan.BlockID
		for _, b := range doc.Blocks {
			if b.Kind == mdscan.BlockKindHeading && b.Heading != nil && b.Heading.Text == "Done" {
				doneID = b.ID
			}
		}
		res, err := Apply(raw, doc, MoveKanbanTaskOp{
			TaskBlockID:          todo.TaskIDs[0],
			TargetHeadingBlockID: doneID,
			TargetIndex:          0,
		})
		if err != nil {
			t.Fatalf("MoveKanbanTaskOp err: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, res)
		want := "## Todo\n\n- [ ] B\n\n## Done\n\n- [ ] A"
		if string(res.NewBytes) != want {
			t.Fatalf("got %q, want %q", string(res.NewBytes), want)
		}
	})

	t.Run("move_task_same_column_last_at_eof_no_trailing_nl", func(t *testing.T) {
		raw := []byte("## Todo\n\n- [ ] A\n- [ ] B\n- [ ] C")
		doc := scanMust(t, raw)
		todo := doc.KanbanSections[0]

		res, err := Apply(raw, doc, MoveKanbanTaskOp{
			TaskBlockID:          todo.TaskIDs[0],
			TargetHeadingBlockID: todo.HeadingBlockID,
			TargetIndex:          3,
		})
		if err != nil {
			t.Fatalf("MoveKanbanTaskOp err: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, res)
		doc2 := scanMust(t, res.NewBytes)
		if len(doc2.KanbanSections[0].TaskIDs) != 3 {
			t.Fatalf("expected 3 tasks after move, got %d; out=%q", len(doc2.KanbanSections[0].TaskIDs), string(res.NewBytes))
		}
		want := "## Todo\n\n- [ ] B\n- [ ] C\n- [ ] A"
		if string(res.NewBytes) != want {
			t.Fatalf("got %q, want %q", string(res.NewBytes), want)
		}
	})
}

func TestRegression_EmptyAndCommentOnlyFrontmatterAndInvalidYAMLIsolation(t *testing.T) {
	t.Run("empty_frontmatter_upsert", func(t *testing.T) {
		raw := []byte("---\n---\n\n# Heading\n")
		doc := scanMust(t, raw)
		res, err := Apply(raw, doc, PatchFrontmatterOp{
			Upserts: []FrontmatterEntry{{Key: "title", Value: "Added"}},
		})
		if err != nil {
			t.Fatalf("PatchFrontmatterOp err: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, res)
		if string(res.NewBytes) != "---\ntitle: Added\n---\n\n# Heading\n" {
			t.Fatalf("got %q", string(res.NewBytes))
		}
	})

	t.Run("comment_only_frontmatter_upsert", func(t *testing.T) {
		raw := []byte("---\n# keep comment\n---\n\n# Heading\n")
		doc := scanMust(t, raw)
		res, err := Apply(raw, doc, PatchFrontmatterOp{
			Upserts: []FrontmatterEntry{{Key: "title", Value: "Added"}},
		})
		if err != nil {
			t.Fatalf("PatchFrontmatterOp err: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, res)
		// Verify document remains valid and parseable
		doc2 := scanMust(t, res.NewBytes)
		if doc2.Frontmatter == nil || !doc2.Frontmatter.Valid || len(doc2.Frontmatter.Fields) != 1 {
			t.Fatalf("unexpected frontmatter after upsert: %+v", doc2.Frontmatter)
		}
	})

	t.Run("invalid_yaml_does_not_block_body_patches", func(t *testing.T) {
		raw := []byte("---\nbad: [unclosed\n---\n\n- [ ] Task 1\n")
		doc := scanMust(t, raw)
		if doc.Frontmatter == nil || doc.Frontmatter.Valid {
			t.Fatalf("expected invalid frontmatter")
		}
		taskID := doc.Blocks[0].List.TaskItems[0].ID
		res, err := Apply(raw, doc, ToggleTaskOp{TaskBlockID: taskID, Checked: true})
		if err != nil {
			t.Fatalf("ToggleTaskOp failed with invalid frontmatter: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, res)
		if !strings.HasPrefix(string(res.NewBytes), "---\nbad: [unclosed\n---\n") {
			t.Fatalf("invalid frontmatter bytes were modified: %q", string(res.NewBytes))
		}
	})
}

func TestRegression_ReplaceFullDocumentLargeMyersAndEdgeCases(t *testing.T) {
	// Trigger myersMatches path: midM * midN > 250000 (600 * 600 = 360000)
	var oldSB, newSB strings.Builder
	oldSB.WriteString("# Prefix\r\n")
	newSB.WriteString("# Prefix\n")
	for i := 0; i < 600; i++ {
		if i%50 == 0 {
			fmt.Fprintf(&oldSB, "old-line-%d\r\n", i)
			fmt.Fprintf(&newSB, "new-line-%d\n", i)
		} else {
			fmt.Fprintf(&oldSB, "shared-line-%d\r\n", i)
			fmt.Fprintf(&newSB, "shared-line-%d\n", i)
		}
	}
	oldSB.WriteString("Suffix line")
	newSB.WriteString("Suffix line")

	raw := []byte(oldSB.String())
	doc := scanMust(t, raw)
	res, err := Apply(raw, doc, ReplaceFullDocumentOp{RawMarkdown: newSB.String()})
	if err != nil {
		t.Fatalf("large ReplaceFullDocumentOp err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, res)
	want := strings.ReplaceAll(newSB.String(), "\n", "\r\n")
	if string(res.NewBytes) != want {
		t.Fatalf("Myers fallback output mismatch (len got=%d want=%d)", len(res.NewBytes), len(want))
	}
	// Prefix and majority of shared lines must stay untouched -> multiple small touched ranges, not 1 giant range
	if len(res.Touched) < 5 {
		t.Fatalf("expected surgical touched ranges from Myers diff, got %d", len(res.Touched))
	}

	// Delete all content to empty
	resEmpty, err := Apply(raw, doc, ReplaceFullDocumentOp{RawMarkdown: ""})
	if err != nil {
		t.Fatalf("empty ReplaceFullDocumentOp err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, resEmpty)
	if len(resEmpty.NewBytes) != 0 {
		t.Fatalf("expected 0 bytes, got %d", len(resEmpty.NewBytes))
	}

	// Add content to empty doc
	docEmpty := scanMust(t, []byte{})
	resFromEmpty, err := Apply([]byte{}, docEmpty, ReplaceFullDocumentOp{RawMarkdown: "hello"})
	if err != nil {
		t.Fatalf("from empty err: %v", err)
	}
	if string(resFromEmpty.NewBytes) != "hello" {
		t.Fatalf("got %q, want hello", string(resFromEmpty.NewBytes))
	}
}

func TestRegression_PatchTableNoBodyRowsAndEOFNoNewline(t *testing.T) {
	// Table at EOF without trailing newline, with no body rows initially
	raw := []byte("# Doc\r\n\r\n| A | B |\r\n| --- | --- |")
	doc := scanMust(t, raw)
	tblID := doc.Blocks[1].ID

	// Insert row at end of header-only table at EOF without trailing newline
	res1, err := Apply(raw, doc, PatchTableOp{
		BlockID: tblID,
		RowOps:  []TableRowOp{{Kind: "insert", Index: 0, Cells: []string{"1", "2"}}},
	})
	if err != nil {
		t.Fatalf("insert row err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, res1)
	if string(res1.NewBytes) != "# Doc\r\n\r\n| A | B |\r\n| --- | --- |\r\n| 1 | 2 |" {
		t.Fatalf("got %q", string(res1.NewBytes))
	}

	// Edit cell on row 0 at EOF without trailing newline
	doc2 := scanMust(t, res1.NewBytes)
	res2, err := Apply(res1.NewBytes, doc2, PatchTableOp{
		BlockID:   doc2.Blocks[1].ID,
		CellEdits: []TableCellEdit{{Row: 0, Col: 1, Value: "x | y"}},
	})
	if err != nil {
		t.Fatalf("cell edit err: %v", err)
	}
	assertOnlyTouchedChanged(t, res1.NewBytes, res2)
	if string(res2.NewBytes) != "# Doc\r\n\r\n| A | B |\r\n| --- | --- |\r\n| 1 | x \\| y |" {
		t.Fatalf("got %q", string(res2.NewBytes))
	}

	// Delete last row at EOF without trailing newline
	doc3 := scanMust(t, res2.NewBytes)
	res3, err := Apply(res2.NewBytes, doc3, PatchTableOp{
		BlockID: doc3.Blocks[1].ID,
		RowOps:  []TableRowOp{{Kind: "delete", Index: 0}},
	})
	if err != nil {
		t.Fatalf("delete row err: %v", err)
	}
	assertOnlyTouchedChanged(t, res2.NewBytes, res3)
	if string(res3.NewBytes) != string(raw) {
		t.Fatalf("round-trip delete back to header-only table mismatch:\ngot:  %q\nwant: %q", string(res3.NewBytes), string(raw))
	}
}

func TestRegression_FuzzLikeMixedOpsInvariants(t *testing.T) {
	nfd := "Vie\u0323\u0302t"
	zwj := "👨\u200d👩\u200d👧\u200d👦"

	cur := []byte("\xEF\xBB\xBF" +
		"---\r\n" +
		"# comment\r\n" +
		"title: \"Fuzz " + nfd + "\"\r\n" +
		"tags: [one, two]\r\n" +
		"...\r\n\r\n" +
		"| Name | Val | Note |\r\n" +
		"| :--- | :---: | ---: |\r\n" +
		"| r0 | `a | b` | " + zwj + " |\r\n" +
		"| r1 | c |\r\n\r\n" +
		"<details><summary>Keep</summary>HTML</details>\r\n\r\n" +
		"## Todo\r\n\r\nHeader A\r\n\r\n" +
		"- [ ] T1 " + nfd + "\r\n  - [ ] Sub1\r\n" +
		"- [ ] T2 " + zwj + "\r\n\r\nFooter A\r\n\r\n" +
		"## Doing\r\n\r\nHeader B\r\n\r\n" +
		"* [x] T3\r\n\r\nFooter B")

	for step := 0; step < 24; step++ {
		doc := scanMust(t, cur)

		// Verify No-op identity at every intermediate state
		noop, err := Apply(cur, doc, ReplaceFullDocumentOp{
			RawMarkdown: strings.ReplaceAll(string(cur), "\r\n", "\n"),
		})
		if err != nil {
			t.Fatalf("step %d noop err: %v", step, err)
		}
		if sha256Hex(noop.NewBytes) != sha256Hex(cur) || len(noop.Touched) != 0 {
			t.Fatalf("step %d noop SHA-256 mismatch", step)
		}

		var op MutationOp
		switch step % 5 {
		case 0:
			op = PatchFrontmatterOp{
				Upserts: []FrontmatterEntry{
					{Key: "step", Value: step},
					{Key: "title", Value: fmt.Sprintf("Fuzz %s #%d", nfd, step), PreserveStyle: true},
				},
			}
		case 1:
			var tblID mdscan.BlockID
			for _, b := range doc.Blocks {
				if b.Kind == mdscan.BlockKindTable {
					tblID = b.ID
					break
				}
			}
			op = PatchTableOp{
				BlockID: tblID,
				CellEdits: []TableCellEdit{
					{Row: step % 2, Col: 1, Value: fmt.Sprintf("v|%d `x|y`", step)},
				},
			}
		case 2:
			var tid mdscan.BlockID
			for _, b := range doc.Blocks {
				if b.List != nil && len(b.List.TaskItems) > 0 {
					tid = b.List.TaskItems[0].ID
					break
				}
			}
			op = ToggleTaskOp{TaskBlockID: tid, Checked: step%2 == 0}
		case 3:
			var todo, doing mdscan.KanbanSection
			for _, s := range doc.KanbanSections {
				if s.Title == "Todo" {
					todo = s
				} else if s.Title == "Doing" {
					doing = s
				}
			}
			if len(todo.TaskIDs) > 1 {
				op = MoveKanbanTaskOp{
					TaskBlockID:          todo.TaskIDs[len(todo.TaskIDs)-1],
					TargetHeadingBlockID: doing.HeadingBlockID,
					TargetIndex:          0,
				}
			} else {
				op = MoveKanbanTaskOp{
					TaskBlockID:          doing.TaskIDs[0],
					TargetHeadingBlockID: todo.HeadingBlockID,
					TargetIndex:          len(todo.TaskIDs),
				}
			}
		case 4:
			var paraID mdscan.BlockID
			for _, b := range doc.Blocks {
				if b.Kind == mdscan.BlockKindParagraph && strings.Contains(b.RawMarkdown, "Header A") {
					paraID = b.ID
					break
				}
			}
			if paraID != "" {
				op = ReplaceBlockMarkdownOp{
					BlockID:     paraID,
					RawMarkdown: fmt.Sprintf("Header A step %d %s", step, zwj),
				}
			} else {
				op = PatchFrontmatterOp{Upserts: []FrontmatterEntry{{Key: "step", Value: step}}}
			}
		}

		res, err := Apply(cur, doc, op)
		if err != nil {
			t.Fatalf("step %d (%T) failed: %v", step, op, err)
		}
		assertOnlyTouchedChanged(t, cur, res)
		cur = res.NewBytes

		// Ensure BOM, HTML details, and Footer B at EOF without trailing newline survive every step
		out := string(cur)
		if !bytes.HasPrefix(cur, []byte{0xEF, 0xBB, 0xBF}) {
			t.Fatalf("step %d lost UTF-8 BOM", step)
		}
		if !strings.Contains(out, "<details><summary>Keep</summary>HTML</details>") {
			t.Fatalf("step %d corrupted raw HTML", step)
		}
		if !strings.HasSuffix(out, "Footer B") {
			t.Fatalf("step %d corrupted EOF Footer B: %q", step, out[max(0, len(out)-40):])
		}
	}
}

func TestRegression_ConsecutiveEmptySlidesDeleteOrReorderCreatesFakeFrontmatter(t *testing.T) {
	raw := []byte("# S0\n\n---\n\n---\n\n---\n\n# S3\n")

	t.Run("delete_first_slide_before_consecutive_breaks", func(t *testing.T) {
		doc := scanMust(t, raw)
		if doc.Frontmatter != nil || len(doc.Slides) != 4 {
			t.Fatalf("unexpected initial scan: fm=%+v slides=%d", doc.Frontmatter, len(doc.Slides))
		}
		res, err := Apply(raw, doc, DeleteSlideOp{SlideIndex: 0})
		if err != nil {
			t.Fatalf("DeleteSlideOp(0) err: %v", err)
		}
		docAfter := scanMust(t, res.NewBytes)
		if docAfter.Frontmatter != nil {
			t.Fatalf("DeleteSlideOp(0) turned consecutive empty slides into fake Frontmatter: fm=%+v slides=%d raw=%q",
				docAfter.Frontmatter, len(docAfter.Slides), string(res.NewBytes))
		}
		if len(docAfter.Slides) != 3 {
			t.Fatalf("expected 3 slides remaining after deleting 1 of 4, got %d; raw=%q",
				len(docAfter.Slides), string(res.NewBytes))
		}
	})

	t.Run("reorder_empty_slides_to_front_creates_fake_frontmatter", func(t *testing.T) {
		doc := scanMust(t, raw)
		res, err := Apply(raw, doc, ReorderSlidesOp{SlideOrder: []int{1, 2, 0, 3}})
		if err != nil {
			t.Fatalf("ReorderSlidesOp err: %v", err)
		}
		docAfter := scanMust(t, res.NewBytes)
		if docAfter.Frontmatter != nil {
			t.Fatalf("ReorderSlidesOp moving empty slides to start turned them into fake Frontmatter: fm=%+v slides=%d raw=%q",
				docAfter.Frontmatter, len(docAfter.Slides), string(res.NewBytes))
		}
		if len(docAfter.Slides) != 4 {
			t.Fatalf("expected 4 slides after reorder, got %d; raw=%q", len(docAfter.Slides), string(res.NewBytes))
		}
	})
}

func TestRegression_PatchStructuredSection_BoldKeyColonMismatch(t *testing.T) {
	raw := []byte("## Schedule\n\n### Morning\n\n- **Time 10:30**: Standup\n- **Owner**: Team A\n\nNotes.\n")
	doc := scanMust(t, raw)
	if len(doc.StructuredSectionGroups) != 1 || len(doc.StructuredSectionGroups[0].Sections) != 1 {
		t.Fatalf("expected 1 structured section, got %+v", doc.StructuredSectionGroups)
	}
	sec := doc.StructuredSectionGroups[0].Sections[0]

	kvs := make([]SectionKeyValueEntry, 0, len(sec.KeyValues))
	for _, kv := range sec.KeyValues {
		b := kv.BoldKey
		kvs = append(kvs, SectionKeyValueEntry{Key: kv.Key, Value: kv.Value, BoldKey: &b})
	}
	newBody := "Updated notes."
	res, err := Apply(raw, doc, PatchStructuredSectionOp{
		HeadingBlockID: sec.HeadingBlockID,
		KeyValues:      &kvs,
		BodyMarkdown:   &newBody,
	})
	if err != nil {
		t.Fatalf("mdscan accepted key %q in StructuredSection, but mdpatch rejected it: %v", sec.KeyValues[0].Key, err)
	}
	assertOnlyTouchedChanged(t, raw, res)
}

func TestRegression_PatchStructuredSection_AddKVClearBodyNoTrailingNewline(t *testing.T) {
	raw := []byte("### Sec 1\n\n- A: 1\n\n### Sec 2\n\nOld Body")
	doc := scanMust(t, raw)
	var sec2ID mdscan.BlockID
	for _, b := range doc.Blocks {
		if b.Kind == mdscan.BlockKindHeading && b.Heading != nil && b.Heading.Text == "Sec 2" {
			sec2ID = b.ID
			break
		}
	}
	kvs := []SectionKeyValueEntry{{Key: "B", Value: "2"}}
	emptyBody := ""
	res, err := Apply(raw, doc, PatchStructuredSectionOp{
		HeadingBlockID: sec2ID,
		KeyValues:      &kvs,
		BodyMarkdown:   &emptyBody,
	})
	if err != nil {
		t.Fatalf("PatchStructuredSectionOp err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, res)
	if strings.HasSuffix(string(res.NewBytes), "\n") {
		t.Fatalf("added trailing newline at EOF when original had TrailingNewline=false: %q", string(res.NewBytes))
	}
}
