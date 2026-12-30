package mdscan_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/testutil"
)

func readRepoFixture(t *testing.T, relSlash string) []byte {
	t.Helper()
	p := filepath.Join(testutil.RepoRoot(t), filepath.FromSlash(relSlash))
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read fixture %s: %v", p, err)
	}
	return b
}

func assertNoByteRangeInJSON(t *testing.T, doc *mdscan.ParsedDocument) {
	t.Helper()
	rawJSON, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("json.Marshal(doc) failed: %v", err)
	}
	var decoded any
	if err := json.Unmarshal(rawJSON, &decoded); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	var walk func(v any, path string)
	walk = func(v any, path string) {
		switch node := v.(type) {
		case map[string]any:
			for k, val := range node {
				if k == "RangeIndex" || k == "TaskMarkerIndex" || k == "ByteRange" || k == "Start" || k == "End" {
					t.Fatalf("ADR-0001 violation: forbidden key %q at %s", k, path)
				}
				walk(val, path+"."+k)
			}
		case []any:
			for _, val := range node {
				walk(val, path+"[]")
			}
		}
	}
	walk(decoded, "$")
}

func TestBuildKanbanSectionsForLevel(t *testing.T) {
	t.Run("EC01_fixture_notes_and_thematic_break_isolation", func(t *testing.T) {
		raw := readRepoFixture(t, "testdata/fixtures/mdscan/ec01_kanban_notes.md")
		doc, err := mdscan.Scan(raw, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertNoByteRangeInJSON(t, doc)

		autoSecs := mdscan.BuildKanbanSectionsForLevel(doc.Blocks, 0)
		h2Secs := mdscan.BuildKanbanSectionsForLevel(doc.Blocks, 2)
		if !reflect.DeepEqual(autoSecs, doc.KanbanSections) {
			t.Fatalf("BuildKanbanSectionsForLevel(0) != doc.KanbanSections:\ngot:  %+v\nwant: %+v", autoSecs, doc.KanbanSections)
		}
		if !reflect.DeepEqual(h2Secs, autoSecs) {
			t.Fatalf("BuildKanbanSectionsForLevel(2) != auto:\ngot:  %+v\nwant: %+v", h2Secs, autoSecs)
		}

		// Expect exactly 3 columns: Todo, Doing, Done. "Outside Slide" after --- has no tasks and must be isolated.
		if len(h2Secs) != 3 {
			t.Fatalf("got %d H2 sections, want 3: %+v", len(h2Secs), h2Secs)
		}
		if h2Secs[0].Title != "Todo" || h2Secs[1].Title != "Doing" || h2Secs[2].Title != "Done" {
			t.Fatalf("unexpected column titles: %+v", h2Secs)
		}
		if len(h2Secs[0].HeaderNoteIDs) != 1 {
			t.Fatalf("Todo HeaderNoteIDs len = %d, want 1", len(h2Secs[0].HeaderNoteIDs))
		}
		if len(h2Secs[0].TaskIDs) != 2 {
			t.Fatalf("Todo TaskIDs len = %d, want 2", len(h2Secs[0].TaskIDs))
		}
		if len(h2Secs[0].FooterNoteIDs) != 2 {
			t.Fatalf("Todo FooterNoteIDs len = %d, want 2", len(h2Secs[0].FooterNoteIDs))
		}
		if len(h2Secs[1].HeaderNoteIDs) != 1 || len(h2Secs[1].TaskIDs) != 2 || len(h2Secs[1].FooterNoteIDs) != 2 {
			t.Fatalf("unexpected Doing section partitions: %+v", h2Secs[1])
		}
		if len(h2Secs[2].HeaderNoteIDs) != 1 || len(h2Secs[2].TaskIDs) != 0 {
			t.Fatalf("unexpected Done section partitions: %+v", h2Secs[2])
		}

		// Explicit level 1 or 3 has no task lists directly in that segment under H1/H3.
		if gotH3 := mdscan.BuildKanbanSectionsForLevel(doc.Blocks, 3); len(gotH3) != 0 {
			t.Fatalf("expected 0 H3 sections, got %+v", gotH3)
		}
	})

	t.Run("multi_level_explicit_1_to_4_and_KanbanByLevel", func(t *testing.T) {
		src := strings.Join([]string{
			"# H1 Column A",
			"",
			"- [ ] H1 task",
			"",
			"---",
			"",
			"## H2 Backlog",
			"",
			"Header note H2.",
			"",
			"- [ ] H2 task 1",
			"",
			"Footer note H2.",
			"",
			"### H3 Sub-todo",
			"",
			"- [ ] H3 task 1",
			"",
			"### H3 Sub-done",
			"",
			"- [x] H3 task 2",
			"",
			"#### H4 Deep",
			"",
			"- [ ] H4 task 1",
			"",
			"---",
			"",
			"## Pure Prose Segment",
			"",
			"No tasks here.",
		}, "\n")

		doc, err := mdscan.Scan([]byte(src), nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertNoByteRangeInJSON(t, doc)

		cases := []struct {
			level      int
			wantTitles []string
		}{
			{level: 1, wantTitles: []string{"H1 Column A"}},
			{level: 2, wantTitles: []string{"H2 Backlog"}},
			{level: 3, wantTitles: []string{"H3 Sub-todo", "H3 Sub-done"}},
			{level: 4, wantTitles: []string{"H4 Deep"}},
		}

		for _, tc := range cases {
			secs := mdscan.BuildKanbanSectionsForLevel(doc.Blocks, tc.level)
			if len(secs) != len(tc.wantTitles) {
				t.Fatalf("level %d: got %d sections, want %d (%+v)", tc.level, len(secs), len(tc.wantTitles), secs)
			}
			for i, wantTitle := range tc.wantTitles {
				if secs[i].Title != wantTitle || secs[i].Level != tc.level {
					t.Fatalf("level %d[%d]: got (%q, lvl=%d), want (%q, lvl=%d)", tc.level, i, secs[i].Title, secs[i].Level, wantTitle, tc.level)
				}
			}
			if !reflect.DeepEqual(doc.KanbanByLevel[tc.level], secs) {
				t.Fatalf("doc.KanbanByLevel[%d] mismatch", tc.level)
			}
		}

		// Auto-detect should pick level 3 (2 direct task-owning headings) over levels 1/2/4 (1 each).
		auto := mdscan.BuildKanbanSectionsForLevel(doc.Blocks, 0)
		if len(auto) != 2 || auto[0].Level != 3 {
			t.Fatalf("auto-detected level = %+v, want level 3 with 2 columns", auto)
		}
	})
}

func TestExtractStructuredSectionGroups(t *testing.T) {
	t.Run("bold_unbolded_keys_url_timestamp_non_misclassification_and_nesting", func(t *testing.T) {
		src := strings.Join([]string{
			"# Architecture",
			"",
			"## Microservices",
			"",
			"### Auth Service",
			"",
			"- **Owner**: Team Core",
			"- **Tier**: P0",
			"- Port: 8443",
			"",
			"Handles JWT issuance.",
			"",
			"Second body paragraph.",
			"",
			"### Billing Service",
			"",
			"* Owner: Team Revenue",
			"* Tier: P1",
			"",
			"Handles invoices.",
			"",
			"## Nested H3 Container With H4 Cards",
			"",
			"### Cluster Alpha",
			"",
			"#### Node A",
			"",
			"- **Region**: ap-southeast-1",
			"",
			"Primary node.",
			"",
			"#### Node B",
			"",
			"- **Region**: us-east-1",
			"",
			"## False Positive Guardrails",
			"",
			"### Link And Timestamp Section",
			"",
			"- [Docs](https://example.com/docs)",
			"- https://status.example.com",
			"- Standup at 10:30",
			"- Sync at 10:30 tomorrow",
			"",
			"Body after non-attribute list.",
			"",
			"---",
			"",
			"## Post-Break Group",
			"",
			"### Single Card With Attrs",
			"",
			"+ Status: Ready",
		}, "\n")

		doc, err := mdscan.Scan([]byte(src), nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertNoByteRangeInJSON(t, doc)

		groups := doc.StructuredSectionGroups
		if !reflect.DeepEqual(groups, mdscan.ExtractStructuredSectionGroups(doc.Blocks)) {
			t.Fatal("doc.StructuredSectionGroups does not match ExtractStructuredSectionGroups")
		}

		// Expect 3 groups:
		// sections#0: Microservices -> [Auth Service, Billing Service] (H3)
		// sections#1: Cluster Alpha -> [Node A, Node B] (H4 innermost-first; Cluster Alpha & Nested H3 Container are NOT emitted as groups)
		// sections#2: Post-Break Group -> [Single Card With Attrs] (H3)
		// Link And Timestamp Section must NOT be emitted as an attribute list.
		if len(groups) != 3 {
			t.Fatalf("got %d groups, want 3: %+v", len(groups), groups)
		}

		g0 := groups[0]
		if g0.Anchor != "sections#0" || g0.Level != 3 || g0.ParentTitle != "Microservices" || len(g0.Sections) != 2 {
			t.Fatalf("unexpected group 0: %+v", g0)
		}
		auth := g0.Sections[0]
		if auth.Title != "Auth Service" || auth.AttrListBlockID == "" || len(auth.KeyValues) != 3 {
			t.Fatalf("unexpected Auth Service section: %+v", auth)
		}
		if !auth.KeyValues[0].BoldKey || auth.KeyValues[0].Key != "Owner" || auth.KeyValues[0].Value != "Team Core" || auth.KeyValues[0].ListMark != '-' {
			t.Fatalf("unexpected Auth KV[0]: %+v", auth.KeyValues[0])
		}
		if auth.KeyValues[2].BoldKey || auth.KeyValues[2].Key != "Port" || auth.KeyValues[2].Value != "8443" {
			t.Fatalf("unexpected Auth KV[2]: %+v", auth.KeyValues[2])
		}
		if len(auth.BodyBlockIDs) != 2 || auth.BodyMarkdown != "Handles JWT issuance.\n\nSecond body paragraph." {
			t.Fatalf("unexpected Auth body: ids=%v md=%q", auth.BodyBlockIDs, auth.BodyMarkdown)
		}

		billing := g0.Sections[1]
		if billing.KeyValues[0].BoldKey || billing.KeyValues[0].ListMark != '*' || billing.KeyValues[0].Value != "Team Revenue" {
			t.Fatalf("unexpected Billing KV[0]: %+v", billing.KeyValues[0])
		}

		g1 := groups[1]
		if g1.Anchor != "sections#1" || g1.Level != 4 || g1.ParentTitle != "Cluster Alpha" || len(g1.Sections) != 2 {
			t.Fatalf("unexpected group 1 (innermost H4): %+v", g1)
		}
		if g1.Sections[0].Title != "Node A" || g1.Sections[1].Title != "Node B" {
			t.Fatalf("unexpected H4 sections: %+v", g1.Sections)
		}

		g2 := groups[2]
		if g2.Anchor != "sections#2" || g2.Level != 3 || g2.ParentTitle != "Post-Break Group" || len(g2.Sections) != 1 {
			t.Fatalf("unexpected group 2: %+v", g2)
		}
		if g2.Sections[0].KeyValues[0].ListMark != '+' || g2.Sections[0].KeyValues[0].Key != "Status" {
			t.Fatalf("unexpected g2 KV: %+v", g2.Sections[0].KeyValues)
		}
	})

	t.Run("H2_siblings_under_H1_and_URL_timestamp_not_misclassified", func(t *testing.T) {
		cases := []struct {
			name      string
			md        string
			wantCount int
		}{
			{
				name: "valid_H2_pair_under_H1",
				md: "# Projects\n\n## Alpha\n\n- **Lead**: An\n\nDesc A\n\n## Beta\n\nNo attrs here.\n",
				wantCount: 1,
			},
			{
				name: "url_link_bullet_rejected",
				md: "## Links\n\n- [Homepage](https://example.com)\n\n## Mirrors\n\n- https://mirror.example.com:8080/path\n",
				wantCount: 0,
			},
			{
				name: "timestamp_bullet_rejected",
				md: "## Schedule\n\n- Daily standup 10:30\n\n## Notes\n\n- Meeting at 14:45 in Room B\n",
				wantCount: 0,
			},
			{
				name: "single_section_without_attrs_rejected",
				md: "## Lonely\n\nJust a paragraph.\n",
				wantCount: 0,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				doc, err := mdscan.Scan([]byte(tc.md), nil)
				if err != nil {
					t.Fatalf("Scan failed: %v", err)
				}
				if got := len(doc.StructuredSectionGroups); got != tc.wantCount {
					t.Fatalf("got %d groups, want %d (%+v)", got, tc.wantCount, doc.StructuredSectionGroups)
				}
			})
		}
	})
}

func TestExtractSlideSegments(t *testing.T) {
	t.Run("EC02_fixture", func(t *testing.T) {
		raw := readRepoFixture(t, "testdata/fixtures/mdscan/ec02_dashes.md")
		doc, err := mdscan.Scan(raw, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertNoByteRangeInJSON(t, doc)

		// ec02_dashes.md has 1 root thematic break near the end -> 2 slides.
		if len(doc.Slides) != 2 {
			t.Fatalf("got %d slides, want 2: %+v", len(doc.Slides), doc.Slides)
		}
		if doc.Slides[0].Title != "Setext H2 Heading" || doc.Slides[0].BreakBeforeID != "" || doc.Slides[0].BreakAfterID == "" {
			t.Fatalf("unexpected slide 0: %+v", doc.Slides[0])
		}
		if doc.Slides[1].BreakBeforeID != doc.Slides[0].BreakAfterID || doc.Slides[1].BreakAfterID != "" {
			t.Fatalf("unexpected slide 1 breaks: %+v", doc.Slides[1])
		}
	})

	t.Run("BOM_frontmatter_setext_fenced_consecutive_breaks_and_fallback_titles", func(t *testing.T) {
		bom := "\xEF\xBB\xBF"
		src := bom + strings.Join([]string{
			"---",
			"# YAML comment preserved",
			"title: Deck",
			"---",
			"",
			"Setext H2 Title",
			"---",
			"",
			"```markdown",
			"---",
			"inside_fence: true",
			"---",
			"```",
			"",
			"---",
			"",
			"Đoạn văn bản mở đầu rất dài dùng để kiểm tra giới hạn sáu mươi ký tự khi slide không có heading nào cả.",
			"",
			"---",
			"",
			"---",
			"",
			"# Final Slide",
		}, "\n")

		doc, err := mdscan.Scan([]byte(src), nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertNoByteRangeInJSON(t, doc)

		if !doc.Style.HasUTF8BOM || doc.Frontmatter == nil || !doc.Frontmatter.Valid {
			t.Fatalf("expected BOM and valid frontmatter: style=%+v fm=%+v", doc.Style, doc.Frontmatter)
		}

		// Slides:
		// 0: Setext H2 Title + fenced code
		// 1: Paragraph-only fallback title (<= 60 runes)
		// 2: Empty slide between consecutive ---
		// 3: # Final Slide
		if len(doc.Slides) != 4 {
			t.Fatalf("got %d slides, want 4: %+v", len(doc.Slides), doc.Slides)
		}
		if doc.Slides[0].Title != "Setext H2 Title" || len(doc.Slides[0].BlockIDs) != 2 {
			t.Fatalf("unexpected slide 0: %+v", doc.Slides[0])
		}
		if len([]rune(doc.Slides[1].Title)) > 60 || !strings.HasPrefix(doc.Slides[1].Title, "Đoạn văn bản") {
			t.Fatalf("unexpected slide 1 fallback title %q (runes=%d)", doc.Slides[1].Title, len([]rune(doc.Slides[1].Title)))
		}
		if len(doc.Slides[2].BlockIDs) != 0 || doc.Slides[2].Title != "Slide 03" {
			t.Fatalf("unexpected empty slide 2: %+v", doc.Slides[2])
		}
		if doc.Slides[3].Title != "Final Slide" || doc.Slides[3].BreakAfterID != "" {
			t.Fatalf("unexpected slide 3: %+v", doc.Slides[3])
		}
		if got := mdscan.ExtractSlideSegments(nil); got != nil {
			t.Fatalf("ExtractSlideSegments(nil) = %+v, want nil", got)
		}
	})
}
