package mdpatch_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/testutil"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%x", sum[:])
}

func scanMust(t *testing.T, raw []byte) *mdscan.ParsedDocument {
	t.Helper()
	doc, err := mdscan.Scan(raw, nil)
	if err != nil {
		t.Fatalf("mdscan.Scan failed: %v", err)
	}
	return doc
}

func assertOnlyTouchedChanged(t *testing.T, raw []byte, res mdpatch.PatchResult) {
	t.Helper()

	if len(res.Touched) == 0 {
		if !bytes.Equal(res.NewBytes, raw) {
			t.Fatalf("Touched is empty, but NewBytes differs from raw")
		}
		return
	}

	for i, r := range res.Touched {
		if r.Start < 0 || r.End < r.Start || r.End > len(raw) {
			t.Fatalf("Touched[%d] out of bounds: [%d,%d) for len(raw)=%d", i, r.Start, r.End, len(raw))
		}
		if i > 0 {
			prev := res.Touched[i-1]
			if r.Start < prev.End {
				t.Fatalf("Touched[%d] [%d,%d) overlaps Touched[%d] [%d,%d)", i, r.Start, r.End, i-1, prev.Start, prev.End)
			}
		}
	}

	var untouched [][]byte
	cursor := 0
	for _, r := range res.Touched {
		untouched = append(untouched, raw[cursor:r.Start])
		cursor = r.End
	}
	untouched = append(untouched, raw[cursor:])

	prefix := untouched[0]
	suffix := untouched[len(untouched)-1]

	if !bytes.HasPrefix(res.NewBytes, prefix) {
		t.Fatalf("NewBytes prefix mismatch outside first touched range [0,%d)", res.Touched[0].Start)
	}
	if !bytes.HasSuffix(res.NewBytes, suffix) {
		t.Fatalf("NewBytes suffix mismatch outside last touched range [%d,%d)", res.Touched[len(res.Touched)-1].End, len(raw))
	}
	if len(res.NewBytes) < len(prefix)+len(suffix) {
		t.Fatalf("NewBytes too short (%d) to contain untouched prefix (%d) and suffix (%d)", len(res.NewBytes), len(prefix), len(suffix))
	}

	mid := res.NewBytes[len(prefix) : len(res.NewBytes)-len(suffix)]
	searchFrom := 0
	for i := 1; i < len(untouched)-1; i++ {
		seg := untouched[i]
		idx := bytes.Index(mid[searchFrom:], seg)
		if idx < 0 {
			t.Fatalf("intermediate untouched segment %d (len %d) missing or altered in NewBytes", i, len(seg))
		}
		searchFrom += idx + len(seg)
	}
}

func findHeadingByTitle(doc *mdscan.ParsedDocument, level int, title string) mdscan.BlockID {
	for _, b := range doc.Blocks {
		if b.Kind == mdscan.BlockKindHeading && b.Heading != nil && b.Heading.Level == level && b.Heading.Text == title {
			return b.ID
		}
	}
	return ""
}

func findTaskIDBySubstring(doc *mdscan.ParsedDocument, substr string) mdscan.BlockID {
	for _, b := range doc.Blocks {
		if b.List == nil {
			continue
		}
		for _, item := range b.List.TaskItems {
			if strings.Contains(item.Text, substr) {
				return item.ID
			}
		}
	}
	return ""
}

func TestMoveKanbanTaskOp_ExplicitHeadingLevelAndEC01(t *testing.T) {
	// Fixture has H2 columns (auto-detected because 3 H2 columns vs 2 H3 columns)
	// AND H3 sub-columns with HeaderNote and FooterNote (EC-01).
	raw := []byte(strings.Join([]string{
		"# Board",
		"",
		"## H2 Col A",
		"",
		"- [ ] H2 task A",
		"",
		"## H2 Col B",
		"",
		"- [ ] H2 task B",
		"",
		"## H2 Col C",
		"",
		"- [ ] H2 task C",
		"",
		"---",
		"",
		"### H3 Todo",
		"",
		"Header note H3 Todo.",
		"",
		"- [ ] H3 task one",
		"  - [ ] Nested subtask",
		"  ```go",
		"  println(\"ok\")",
		"  ```",
		"- [x] H3 task two",
		"",
		"Footer note H3 Todo.",
		"",
		"### H3 Doing",
		"",
		"Header note H3 Doing.",
		"",
		"* [ ] Existing H3 doing task",
		"",
		"Footer note H3 Doing.",
		"",
		"### H3 Empty",
		"",
		"Empty col header note.",
		"",
		"> Empty col footer quote.",
	}, "\n") + "\n")

	doc := scanMust(t, raw)
	// Confirm auto-detect chose H2 (3 columns), not H3.
	if len(doc.KanbanSections) == 0 || doc.KanbanSections[0].Level != 2 {
		t.Fatalf("expected auto-detect level 2, got %+v", doc.KanbanSections)
	}

	taskOneID := findTaskIDBySubstring(doc, "H3 task one")
	doingID := findHeadingByTitle(doc, 3, "H3 Doing")
	emptyID := findHeadingByTitle(doc, 3, "H3 Empty")
	if taskOneID == "" || doingID == "" || emptyID == "" {
		t.Fatal("failed to locate H3 task or headings")
	}

	// Without explicit HeadingLevel (0 = auto H2), moving H3 task fails with ErrInvalidBlockKind.
	if _, err := mdpatch.Apply(raw, doc, mdpatch.MoveKanbanTaskOp{
		TaskBlockID:          taskOneID,
		TargetHeadingBlockID: doingID,
		TargetIndex:          0,
		HeadingLevel:         0,
	}); !errors.Is(err, mdpatch.ErrInvalidBlockKind) {
		t.Fatalf("auto level move of H3 task: got err %v, want ErrInvalidBlockKind", err)
	}

	// With explicit HeadingLevel: 3, move H3 task one (with subtree) into H3 Doing before existing task.
	res, err := mdpatch.Apply(raw, doc, mdpatch.MoveKanbanTaskOp{
		TaskBlockID:          taskOneID,
		TargetHeadingBlockID: doingID,
		TargetIndex:          0,
		HeadingLevel:         3,
	})
	if err != nil {
		t.Fatalf("explicit HeadingLevel=3 move failed: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, res)

	got := string(res.NewBytes)
	// Target list uses '*', so moved task adopts '*'.
	if !strings.Contains(got, "Header note H3 Doing.\n\n* [ ] H3 task one\n  - [ ] Nested subtask") {
		t.Fatalf("moved task or HeaderNote misplaced in Doing:\n%s", got)
	}
	if !strings.Contains(got, "Header note H3 Todo.\n\n- [x] H3 task two\n\nFooter note H3 Todo.") {
		t.Fatalf("Todo HeaderNote/FooterNote or remaining task damaged:\n%s", got)
	}
	if !strings.Contains(got, "Footer note H3 Doing.") {
		t.Fatalf("Doing FooterNote missing:\n%s", got)
	}

	// Also move from EC-01 fixture using RepoRoot to an empty column with notes.
	ec01Path := filepath.Join(testutil.RepoRoot(t), "testdata", "fixtures", "mdscan", "ec01_kanban_notes.md")
	ec01Raw, err := os.ReadFile(ec01Path)
	if err != nil {
		t.Fatalf("read ec01 fixture: %v", err)
	}
	ec01Doc := scanMust(t, ec01Raw)
	taskBID := findTaskIDBySubstring(ec01Doc, "Task B")
	doneID := findHeadingByTitle(ec01Doc, 2, "Done")
	res2, err := mdpatch.Apply(ec01Raw, ec01Doc, mdpatch.MoveKanbanTaskOp{
		TaskBlockID:          taskBID,
		TargetHeadingBlockID: doneID,
		TargetIndex:          0,
		HeadingLevel:         2,
	})
	if err != nil {
		t.Fatalf("EC01 move to empty Done failed: %v", err)
	}
	assertOnlyTouchedChanged(t, ec01Raw, res2)
	if !strings.Contains(string(res2.NewBytes), "No tasks yet in Done.\n\n- [x] Task B\n\n---") {
		t.Fatalf("EC01 Done note or thematic break isolation broken:\n%s", string(res2.NewBytes))
	}
}

func TestAddKanbanTaskAndColumnOps(t *testing.T) {
	t.Run("AddKanbanTaskOp_preserves_notes_list_mark_and_CRLF", func(t *testing.T) {
		le := "\r\n"
		raw := []byte(strings.Join([]string{
			"## Todo",
			"",
			"Header note.",
			"",
			"* [ ] First asterisk task",
			"",
			"Footer note.",
			"",
			"## Empty",
			"",
			"Empty header note.",
		}, le) + le)

		doc := scanMust(t, raw)
		todoID := findHeadingByTitle(doc, 2, "Todo")
		emptyID := findHeadingByTitle(doc, 2, "Empty")

		// Append at end (-1) in Todo: uses '*', sits before Footer note, preserves CRLF.
		res, err := mdpatch.Apply(raw, doc, mdpatch.AddKanbanTaskOp{
			TargetHeadingBlockID: todoID,
			Title:                "Second task",
			TargetIndex:          -1,
			HeadingLevel:         2,
		})
		if err != nil {
			t.Fatalf("AddKanbanTaskOp append failed: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, res)
		wantLine := "* [ ] First asterisk task\r\n* [ ] Second task\r\n\r\nFooter note."
		if !strings.Contains(string(res.NewBytes), wantLine) {
			t.Fatalf("expected %q in:\n%q", wantLine, string(res.NewBytes))
		}
		if bytes.Contains(bytes.ReplaceAll(res.NewBytes, []byte("\r\n"), nil), []byte("\n")) {
			t.Fatal("bare LF introduced in CRLF document")
		}

		// Add to Empty column (synthesized section with HeaderNote) at EOF without trailing newline.
		doc2 := scanMust(t, res.NewBytes)
		res2, err := mdpatch.Apply(res.NewBytes, doc2, mdpatch.AddKanbanTaskOp{
			TargetHeadingBlockID: emptyID,
			Title:                "First in Empty",
			TargetIndex:          0,
			HeadingLevel:         2,
		})
		if err != nil {
			t.Fatalf("AddKanbanTaskOp into empty column failed: %v", err)
		}
		assertOnlyTouchedChanged(t, res.NewBytes, res2)
		if !strings.Contains(string(res2.NewBytes), "Empty header note.\r\n\r\n* [ ] First in Empty\r\n") {
			t.Fatalf("unexpected insertion in Empty column:\n%q", string(res2.NewBytes))
		}

		// Validation errors.
		for _, badTitle := range []string{"", "   ", "Line1\nLine2", "Line1\rLine2"} {
			if _, err := mdpatch.Apply(raw, doc, mdpatch.AddKanbanTaskOp{
				TargetHeadingBlockID: todoID,
				Title:                badTitle,
				TargetIndex:          0,
			}); !errors.Is(err, mdpatch.ErrInvalidArgument) {
				t.Fatalf("bad title %q: got %v, want ErrInvalidArgument", badTitle, err)
			}
		}
	})

	t.Run("AddKanbanColumnOp_after_column_and_at_EOF", func(t *testing.T) {
		raw := []byte("## Todo\n\n- [ ] A\n\n## Done\n\n- [x] B\n")
		doc := scanMust(t, raw)
		todoID := findHeadingByTitle(doc, 2, "Todo")

		// Insert after Todo with Level 0 (inferred 2).
		res, err := mdpatch.Apply(raw, doc, mdpatch.AddKanbanColumnOp{
			AfterHeadingBlockID: todoID,
			Level:               0,
			Title:               "In Progress",
		})
		if err != nil {
			t.Fatalf("AddKanbanColumnOp after Todo failed: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, res)
		want := "## Todo\n\n- [ ] A\n\n## In Progress\n\n## Done\n\n- [x] B\n"
		if string(res.NewBytes) != want {
			t.Fatalf("got:\n%q\nwant:\n%q", string(res.NewBytes), want)
		}

		// Append at EOF with explicit Level 3.
		doc2 := scanMust(t, res.NewBytes)
		res2, err := mdpatch.Apply(res.NewBytes, doc2, mdpatch.AddKanbanColumnOp{
			AfterHeadingBlockID: "",
			Level:               3,
			Title:               "Archive",
		})
		if err != nil {
			t.Fatalf("AddKanbanColumnOp at EOF failed: %v", err)
		}
		assertOnlyTouchedChanged(t, res.NewBytes, res2)
		if !strings.HasSuffix(string(res2.NewBytes), "\n\n### Archive\n") {
			t.Fatalf("unexpected EOF column output:\n%q", string(res2.NewBytes))
		}

		// Validation errors.
		if _, err := mdpatch.Apply(raw, doc, mdpatch.AddKanbanColumnOp{Title: "   "}); !errors.Is(err, mdpatch.ErrInvalidArgument) {
			t.Fatalf("blank column title: got %v, want ErrInvalidArgument", err)
		}
		if _, err := mdpatch.Apply(raw, doc, mdpatch.AddKanbanColumnOp{Level: 7, Title: "Bad"}); !errors.Is(err, mdpatch.ErrInvalidArgument) {
			t.Fatalf("invalid level 7: got %v, want ErrInvalidArgument", err)
		}
	})
}

func TestPatchStructuredSectionOp(t *testing.T) {
	t.Run("preserves_BoldKey_ListMark_Unicode_NFC_NFD_ZWJ_and_untouched_siblings", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			le   string
		}{
			{name: "LF", le: "\n"},
			{name: "CRLF", le: "\r\n"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				nfdWord := "Tie\u0302\u0301ng Vie\u0323\u0302t"
				siblingBefore := strings.Join([]string{
					"### Dịch vụ Đầu (Untouched)",
					"",
					"- **Owner**: Team Alpha",
					"- **Emoji**: 👨‍👩‍👧‍👦",
					"",
					"Đoạn mô tả giữ nguyên 100%.",
				}, tc.le)
				targetBlock := strings.Join([]string{
					"### Dịch vụ Auth",
					"",
					"* **Owner**: Team Core",
					"* **Tier**: P0",
					"",
					"Thân cũ với " + nfdWord + " và 👨‍👩‍👧‍👦.",
				}, tc.le)
				siblingAfter := strings.Join([]string{
					"### Dịch vụ Cuối (Untouched)",
					"",
					"- Owner: Team Omega",
					"",
					"Giữ nguyên byte từng ký tự.",
				}, tc.le)

				raw := []byte("# Hệ thống" + tc.le + tc.le + siblingBefore + tc.le + tc.le + targetBlock + tc.le + tc.le + siblingAfter + tc.le)
				doc := scanMust(t, raw)

				authID := findHeadingByTitle(doc, 3, "Dịch vụ Auth")
				if authID == "" {
					t.Fatal("missing Dịch vụ Auth heading")
				}

				newTitle := "Dịch vụ Auth v2 (NFC: Đà Nẵng 👨‍👩‍👧‍👦)"
				falseVal := false
				newKVs := []mdpatch.SectionKeyValueEntry{
					{Key: "Owner", Value: "Team Security"},           // inherits BoldKey=true from section
					{Key: "Latency", Value: "12ms", BoldKey: &falseVal}, // explicit unbolded override
				}
				newBody := "Mô tả mới " + nfdWord + ".\n\nĐoạn hai 👨‍👩‍👧‍👦."

				res, err := mdpatch.Apply(raw, doc, mdpatch.PatchStructuredSectionOp{
					HeadingBlockID: authID,
					Title:          &newTitle,
					KeyValues:      &newKVs,
					BodyMarkdown:   &newBody,
				})
				if err != nil {
					t.Fatalf("PatchStructuredSectionOp failed: %v", err)
				}
				assertOnlyTouchedChanged(t, raw, res)

				got := string(res.NewBytes)
				// Untouched siblings must be 100% byte-identical.
				if !strings.Contains(got, siblingBefore) {
					t.Fatalf("siblingBefore altered:\n%q", got)
				}
				if !strings.Contains(got, siblingAfter) {
					t.Fatalf("siblingAfter altered:\n%q", got)
				}
				// Verify ListMark '*', BoldKey preservation & override, NFD, ZWJ, and line endings.
				expectedTarget := strings.Join([]string{
					"### " + newTitle,
					"",
					"* **Owner**: Team Security",
					"* Latency: 12ms",
					"",
					"Mô tả mới " + nfdWord + ".",
					"",
					"Đoạn hai 👨‍👩‍👧‍👦.",
				}, tc.le)
				if !strings.Contains(got, expectedTarget) {
					t.Fatalf("unexpected patched target:\ngot:\n%q\nwant substring:\n%q", got, expectedTarget)
				}
				if tc.le == "\r\n" {
					if bytes.Contains(bytes.ReplaceAll(res.NewBytes, []byte("\r\n"), nil), []byte("\n")) {
						t.Fatal("bare LF found in CRLF output")
					}
				}
			})
		}
	})

	t.Run("clear_add_and_validation_errors", func(t *testing.T) {
		raw := []byte("## Group\n\n### Card A\n\n- Key: Val\n\nBody A.\n\n### Card B\n\nJust body B.\n")
		doc := scanMust(t, raw)
		cardAID := findHeadingByTitle(doc, 3, "Card A")

		// Validation rejections.
		badTitles := []string{"Line1\nLine2", "Line1\rLine2"}
		for _, bt := range badTitles {
			btCopy := bt
			if _, err := mdpatch.Apply(raw, doc, mdpatch.PatchStructuredSectionOp{
				HeadingBlockID: cardAID,
				Title:          &btCopy,
			}); !errors.Is(err, mdpatch.ErrInvalidArgument) {
				t.Fatalf("multiline title %q: got %v, want ErrInvalidArgument", bt, err)
			}
		}

		badKeys := []string{"", "   ", "bad:key", "line\nkey", "line\rkey"}
		for _, bk := range badKeys {
			kvs := []mdpatch.SectionKeyValueEntry{{Key: bk, Value: "x"}}
			if _, err := mdpatch.Apply(raw, doc, mdpatch.PatchStructuredSectionOp{
				HeadingBlockID: cardAID,
				KeyValues:      &kvs,
			}); !errors.Is(err, mdpatch.ErrInvalidArgument) {
				t.Fatalf("bad key %q: got %v, want ErrInvalidArgument", bk, err)
			}
		}

		// Clear KeyValues and BodyMarkdown on Card A.
		emptyKVs := []mdpatch.SectionKeyValueEntry{}
		emptyBody := ""
		resClear, err := mdpatch.Apply(raw, doc, mdpatch.PatchStructuredSectionOp{
			HeadingBlockID: cardAID,
			KeyValues:      &emptyKVs,
			BodyMarkdown:   &emptyBody,
		})
		if err != nil {
			t.Fatalf("clear Card A failed: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, resClear)
		if !strings.Contains(string(resClear.NewBytes), "### Card B\n\nJust body B.\n") {
			t.Fatalf("Card B altered when clearing Card A:\n%q", string(resClear.NewBytes))
		}

		// Add KeyValues to Card B which had none.
		doc2 := scanMust(t, resClear.NewBytes)
		cardBID2 := findHeadingByTitle(doc2, 3, "Card B")
		addKVs := []mdpatch.SectionKeyValueEntry{{Key: "State", Value: "Open"}}
		resAdd, err := mdpatch.Apply(resClear.NewBytes, doc2, mdpatch.PatchStructuredSectionOp{
			HeadingBlockID: cardBID2,
			KeyValues:      &addKVs,
		})
		if err != nil {
			t.Fatalf("add KVs to Card B failed: %v", err)
		}
		assertOnlyTouchedChanged(t, resClear.NewBytes, resAdd)
		if !strings.Contains(string(resAdd.NewBytes), "### Card B\n\n- State: Open\n\nJust body B.\n") {
			t.Fatalf("unexpected Card B after adding KVs:\n%q", string(resAdd.NewBytes))
		}
	})
}

func TestSlideOps_ReorderInsertDelete(t *testing.T) {
	bom := "\xEF\xBB\xBF"
	buildDeck := func(le string, trailingNL bool) []byte {
		fm := strings.Join([]string{
			"---",
			"# Important YAML comment",
			"title: \"Phase 3 Deck\"",
			"author: Team",
			"---",
		}, le)
		slide0 := strings.Join([]string{
			"Setext H2 Slide Zero",
			"---",
			"",
			"```markdown",
			"---",
			"fenced_dash: true",
			"---",
			"```",
		}, le)
		slide1 := "# Slide One\n\nBody one."
		if le == "\r\n" {
			slide1 = strings.ReplaceAll(slide1, "\n", "\r\n")
		}
		slide2 := "# Slide Two\n\nBody two."
		if le == "\r\n" {
			slide2 = strings.ReplaceAll(slide2, "\n", "\r\n")
		}

		out := fm + le + le + slide0 + le + le + "---" + le + le + slide1 + le + le + "---" + le + le + slide2
		if trailingNL {
			out += le
		}
		return []byte(bom + out)
	}

	t.Run("ReorderSlidesOp_identity_SHA256_and_reordered_preserves_BOM_FM_Setext_fenced", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			le         string
			trailingNL bool
		}{
			{name: "LF_trailing", le: "\n", trailingNL: true},
			{name: "CRLF_no_trailing", le: "\r\n", trailingNL: false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				raw := buildDeck(tc.le, tc.trailingNL)
				origHash := sha256Hex(raw)
				doc := scanMust(t, raw)
				if len(doc.Slides) != 3 {
					t.Fatalf("got %d slides, want 3", len(doc.Slides))
				}

				// Identity permutation -> SHA-256 identical, 0 touched.
				idRes, err := mdpatch.Apply(raw, doc, mdpatch.ReorderSlidesOp{SlideOrder: []int{0, 1, 2}})
				if err != nil {
					t.Fatalf("identity reorder failed: %v", err)
				}
				if len(idRes.Touched) != 0 || sha256Hex(idRes.NewBytes) != origHash {
					t.Fatalf("identity reorder modified bytes or touched ranges")
				}

				// Reorder [2, 0, 1].
				res, err := mdpatch.Apply(raw, doc, mdpatch.ReorderSlidesOp{SlideOrder: []int{2, 0, 1}})
				if err != nil {
					t.Fatalf("reorder [2,0,1] failed: %v", err)
				}
				assertOnlyTouchedChanged(t, raw, res)

				got := res.NewBytes
				if !bytes.HasPrefix(got, []byte(bom+"---"+tc.le+"# Important YAML comment")) {
					t.Fatalf("BOM or YAML frontmatter + comment damaged:\n%q", string(got[:120]))
				}
				if bytes.HasSuffix(got, []byte(tc.le)) != tc.trailingNL {
					t.Fatalf("trailingNL mismatch: got %v, want %v", bytes.HasSuffix(got, []byte(tc.le)), tc.trailingNL)
				}

				docAfter := scanMust(t, got)
				if len(docAfter.Slides) != 3 {
					t.Fatalf("after reorder got %d slides, want 3", len(docAfter.Slides))
				}
				if docAfter.Slides[0].Title != "Slide Two" ||
					docAfter.Slides[1].Title != "Setext H2 Slide Zero" ||
					docAfter.Slides[2].Title != "Slide One" {
					t.Fatalf("unexpected slide order after reorder: %+v", docAfter.Slides)
				}
				// Ensure fenced --- inside slide zero stayed intact.
				if !strings.Contains(string(got), "```markdown"+tc.le+"---"+tc.le+"fenced_dash: true"+tc.le+"---"+tc.le+"```") {
					t.Fatalf("fenced --- inside slide 0 corrupted:\n%s", string(got))
				}

				// Invalid permutations rejected.
				for _, bad := range [][]int{{0, 1}, {0, 0, 1}, {0, 1, 9}} {
					if _, err := mdpatch.Apply(raw, doc, mdpatch.ReorderSlidesOp{SlideOrder: bad}); !errors.Is(err, mdpatch.ErrInvalidTargetIndex) {
						t.Fatalf("bad order %v: got %v, want ErrInvalidTargetIndex", bad, err)
					}
				}
			})
		}
	})

	t.Run("InsertSlideOp_positions_-1_0_and_N-1", func(t *testing.T) {
		raw := buildDeck("\n", true)

		// AfterSlideIndex: -1 (before slide 0, after BOM+FM)
		doc := scanMust(t, raw)
		resPre, err := mdpatch.Apply(raw, doc, mdpatch.InsertSlideOp{
			AfterSlideIndex: -1,
			ContentMarkdown: "# Cover Slide\n\nIntro",
		})
		if err != nil {
			t.Fatalf("InsertSlide(-1) failed: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, resPre)
		if !bytes.HasPrefix(resPre.NewBytes, []byte(bom+"---\n# Important YAML comment")) {
			t.Fatal("BOM + frontmatter altered on InsertSlide(-1)")
		}
		docPre := scanMust(t, resPre.NewBytes)
		if len(docPre.Slides) != 4 || docPre.Slides[0].Title != "Cover Slide" || docPre.Slides[1].Title != "Setext H2 Slide Zero" {
			t.Fatalf("unexpected slides after InsertSlide(-1): %+v", docPre.Slides)
		}

		// AfterSlideIndex: 0 (middle insertion)
		resMid, err := mdpatch.Apply(raw, doc, mdpatch.InsertSlideOp{
			AfterSlideIndex: 0,
			ContentMarkdown: "Paragraph ending without heading",
		})
		if err != nil {
			t.Fatalf("InsertSlide(0) failed: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, resMid)
		docMid := scanMust(t, resMid.NewBytes)
		if len(docMid.Slides) != 4 || docMid.Slides[1].Title != "Paragraph ending without heading" {
			t.Fatalf("unexpected slides after InsertSlide(0) (EC-02 Setext check): %+v", docMid.Slides)
		}

		// AfterSlideIndex: N-1 (append at end)
		resEnd, err := mdpatch.Apply(raw, doc, mdpatch.InsertSlideOp{
			AfterSlideIndex: len(doc.Slides) - 1,
			ContentMarkdown: "# Appendix Slide",
		})
		if err != nil {
			t.Fatalf("InsertSlide(N-1) failed: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, resEnd)
		docEnd := scanMust(t, resEnd.NewBytes)
		if len(docEnd.Slides) != 4 || docEnd.Slides[3].Title != "Appendix Slide" {
			t.Fatalf("unexpected slides after InsertSlide(N-1): %+v", docEnd.Slides)
		}

		// Out of range rejected.
		if _, err := mdpatch.Apply(raw, doc, mdpatch.InsertSlideOp{AfterSlideIndex: 3, ContentMarkdown: "x"}); !errors.Is(err, mdpatch.ErrInvalidTargetIndex) {
			t.Fatalf("out of range InsertSlide: got %v, want ErrInvalidTargetIndex", err)
		}
	})

	t.Run("DeleteSlideOp_first_middle_last_and_ErrCannotDeleteLastSlide", func(t *testing.T) {
		raw := buildDeck("\n", true)

		// Delete first (index 0)
		doc := scanMust(t, raw)
		res0, err := mdpatch.Apply(raw, doc, mdpatch.DeleteSlideOp{SlideIndex: 0})
		if err != nil {
			t.Fatalf("DeleteSlide(0) failed: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, res0)
		if !bytes.HasPrefix(res0.NewBytes, []byte(bom+"---\n# Important YAML comment")) {
			t.Fatal("BOM + frontmatter damaged on DeleteSlide(0)")
		}
		doc0 := scanMust(t, res0.NewBytes)
		if len(doc0.Slides) != 2 || doc0.Slides[0].Title != "Slide One" || doc0.Slides[1].Title != "Slide Two" {
			t.Fatalf("unexpected slides after DeleteSlide(0): %+v", doc0.Slides)
		}

		// Delete middle (index 1) from original 3-slide deck
		resMid, err := mdpatch.Apply(raw, doc, mdpatch.DeleteSlideOp{SlideIndex: 1})
		if err != nil {
			t.Fatalf("DeleteSlide(1) failed: %v", err)
		}
		assertOnlyTouchedChanged(t, raw, resMid)
		docMid := scanMust(t, resMid.NewBytes)
		if len(docMid.Slides) != 2 || docMid.Slides[0].Title != "Setext H2 Slide Zero" || docMid.Slides[1].Title != "Slide Two" {
			t.Fatalf("unexpected slides after DeleteSlide(1): %+v", docMid.Slides)
		}

		// Delete last (index 1 of 2-slide docMid)
		resLast, err := mdpatch.Apply(resMid.NewBytes, docMid, mdpatch.DeleteSlideOp{SlideIndex: 1})
		if err != nil {
			t.Fatalf("DeleteSlide(last) failed: %v", err)
		}
		assertOnlyTouchedChanged(t, resMid.NewBytes, resLast)
		docLast := scanMust(t, resLast.NewBytes)
		if len(docLast.Slides) != 1 || docLast.Slides[0].Title != "Setext H2 Slide Zero" {
			t.Fatalf("unexpected slides after DeleteSlide(last): %+v", docLast.Slides)
		}

		// Deleting the last remaining slide must return ErrCannotDeleteLastSlide.
		if _, err := mdpatch.Apply(resLast.NewBytes, docLast, mdpatch.DeleteSlideOp{SlideIndex: 0}); !errors.Is(err, mdpatch.ErrCannotDeleteLastSlide) {
			t.Fatalf("delete last remaining slide: got %v, want ErrCannotDeleteLastSlide", err)
		}
	})
}
