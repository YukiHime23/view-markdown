package mdscan

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRegression_NastyComboDocumentAndADR0001(t *testing.T) {
	nfd := "Vie\u0323\u0302t Nam"
	zwj := "👨\u200d👩\u200d👧\u200d👦"

	// Combine: UTF-8 BOM + CRLF + empty frontmatter + Setext H2 + fenced ~~~ with --- +
	// uneven table with \| and `a | b` + <details> raw HTML + $$math$$ + Kanban with Header/FooterNotes + no trailing NL
	rawStr := "\xEF\xBB\xBF" +
		"---\r\n" +
		"---\r\n" +
		"\r\n" +
		"Setext " + nfd + "\r\n" +
		"---\r\n" +
		"\r\n" +
		"~~~\r\n" +
		"---\r\n" +
		"inside tilde fence " + zwj + "\r\n" +
		"~~~\r\n" +
		"\r\n" +
		"| Col1 | Col2 | Col3 |\r\n" +
		"| :--- | :---: | ---: |\r\n" +
		"| `a | b` | esc \\| pipe | " + nfd + " |\r\n" +
		"| short |\r\n" +
		"| extra1 | extra2 | extra3 | extra4 |\r\n" +
		"\r\n" +
		"<details>\r\n" +
		"<summary>Toggle " + zwj + "</summary>\r\n" +
		"\r\n" +
		"Hidden body\r\n" +
		"</details>\r\n" +
		"\r\n" +
		"$$E = mc^2 + \\alpha$$\r\n" +
		"\r\n" +
		"$$\r\n" +
		"a^2 + b^2 = c^2\r\n" +
		"$$\r\n" +
		"\r\n" +
		"## Todo\r\n" +
		"\r\n" +
		"Header note " + nfd + "\r\n" +
		"\r\n" +
		"- [ ] Task 1 " + zwj + "\r\n" +
		"  - [x] Subtask 1a\r\n" +
		"- [X] Task 2 " + nfd + "\r\n" +
		"\r\n" +
		"Footer note without trailing newline"

	raw := []byte(rawStr)
	doc, err := Scan(raw, nil)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	assertDocInvariants(t, raw, doc)

	if !doc.Style.HasUTF8BOM || doc.Style.LineEnding != "\r\n" || doc.Style.TrailingNewline {
		t.Fatalf("unexpected style: %+v", doc.Style)
	}
	if doc.Frontmatter == nil || !doc.Frontmatter.Valid || doc.Frontmatter.RawYAML != "" {
		t.Fatalf("expected valid empty frontmatter, got %+v", doc.Frontmatter)
	}

	// Verify ADR-0001: raw JSON string must not contain forbidden offset field names anywhere.
	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	jsonText := string(jsonBytes)
	for _, forbidden := range []string{`"RangeIndex"`, `"TaskMarkerIndex"`, `"ByteRange"`, `"Start"`, `"End"`} {
		if strings.Contains(jsonText, forbidden) {
			t.Fatalf("ADR-0001 violation: JSON output contains %s", forbidden)
		}
	}

	// Verify Setext H2 was parsed as Heading, not ThematicBreak.
	if len(doc.Blocks) == 0 || doc.Blocks[0].Kind != BlockKindHeading || !doc.Blocks[0].Heading.Setext || doc.Blocks[0].Heading.Level != 2 {
		t.Fatalf("expected first block to be Setext H2, got %+v", doc.Blocks[0])
	}

	// Verify --- inside ~~~ did not create a ThematicBreak.
	for _, b := range doc.Blocks {
		if b.Kind == BlockKindThematicBreak {
			t.Fatalf("unexpected ThematicBreak block (--- inside ~~~ leaked?): %+v", b)
		}
	}
}

func TestRegression_SetextHeadingInsideBlockquoteAndUnclosedFence(t *testing.T) {
	t.Run("setext_h2_inside_blockquote", func(t *testing.T) {
		raw := []byte("> Quoted Title\n> ---\n\nOutside paragraph.\n")
		doc, err := Scan(raw, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertDocInvariants(t, raw, doc)
		if len(doc.Blocks) != 2 {
			t.Fatalf("expected 2 blocks, got %d: %+v", len(doc.Blocks), doc.Blocks)
		}
		if doc.Blocks[0].RawMarkdown != "> Quoted Title\n> ---\n" {
			t.Fatalf("blockquote with setext heading truncated:\ngot:  %q\nwant: %q", doc.Blocks[0].RawMarkdown, "> Quoted Title\n> ---\n")
		}
	})

	t.Run("unclosed_fence_without_info_at_eof", func(t *testing.T) {
		raw := []byte("# Head\n\n~~~\n---\nline2")
		doc, err := Scan(raw, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertDocInvariants(t, raw, doc)
		if len(doc.Blocks) != 2 {
			t.Fatalf("expected 2 blocks, got %d: %+v", len(doc.Blocks), doc.Blocks)
		}
		if doc.Blocks[1].Kind != BlockKindCodeBlock {
			t.Fatalf("expected code block, got %+v", doc.Blocks[1])
		}
		if doc.Blocks[1].RawMarkdown != "~~~\n---\nline2" {
			t.Fatalf("unclosed fence RawMarkdown truncated:\ngot:  %q\nwant: %q", doc.Blocks[1].RawMarkdown, "~~~\n---\nline2")
		}
	})

	t.Run("unclosed_fence_empty_at_eof", func(t *testing.T) {
		raw := []byte("~~~\n")
		doc, err := Scan(raw, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertDocInvariants(t, raw, doc)
		if len(doc.Blocks) != 1 || doc.Blocks[0].Kind != BlockKindCodeBlock {
			t.Fatalf("expected 1 code block, got %+v", doc.Blocks)
		}
		if doc.Blocks[0].RawMarkdown != "~~~\n" {
			t.Fatalf("got %q, want %q", doc.Blocks[0].RawMarkdown, "~~~\n")
		}
	})

	t.Run("empty_heading_and_empty_fence_no_info", func(t *testing.T) {
		raw := []byte("~~~\n\n---\n~~~\n")
		doc, err := Scan(raw, nil)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		assertDocInvariants(t, raw, doc)
		if len(doc.Blocks) != 1 || doc.Blocks[0].Kind != BlockKindCodeBlock {
			t.Fatalf("expected 1 code block, got %+v", doc.Blocks)
		}
		if doc.Blocks[0].RawMarkdown != "~~~\n\n---\n~~~\n" {
			t.Fatalf("got %q", doc.Blocks[0].RawMarkdown)
		}
	})
}
