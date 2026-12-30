package mdpatch_test

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/mdscan"
)

func build200RowTableDoc(le string, trailingNL bool) ([]byte, string, string) {
	prefix := strings.Join([]string{
		"# Title Header",
		"",
		"Introductory paragraph in tiếng Việt: xin chào thế giới.",
		"",
	}, le)
	tableHeader := "| ID | Name | Score |"
	tableDelim := "| :--- | :--- | ---: |"

	var tbl strings.Builder
	tbl.WriteString(tableHeader)
	tbl.WriteString(le)
	tbl.WriteString(tableDelim)
	for i := 0; i < 200; i++ {
		tbl.WriteString(le)
		fmt.Fprintf(&tbl, "| %03d | Item-%03d | %d |", i, i, i*10)
	}

	suffix := strings.Join([]string{
		"",
		"## Footer Section",
		"",
		"Closing paragraph untouched.",
	}, le)

	var full strings.Builder
	full.WriteString(prefix)
	full.WriteString(tbl.String())
	full.WriteString(le)
	full.WriteString(suffix)
	if trailingNL {
		full.WriteString(le)
	}
	return []byte(full.String()), prefix + tableHeader + le + tableDelim, suffix + func() string {
		if trailingNL {
			return le
		}
		return ""
	}()
}

func TestPatchTableCommitRowOrder(t *testing.T) {
	cases := []struct {
		name       string
		le         string
		trailingNL bool
	}{
		{name: "LF_with_trailing_newline", le: "\n", trailingNL: true},
		{name: "LF_without_trailing_newline", le: "\n", trailingNL: false},
		{name: "CRLF_with_trailing_newline", le: "\r\n", trailingNL: true},
		{name: "CRLF_without_trailing_newline", le: "\r\n", trailingNL: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, expectedBeforeBody, expectedSuffix := build200RowTableDoc(tc.le, tc.trailingNL)
			rawOrig := append([]byte(nil), raw...)

			doc, err := mdscan.Scan(raw, nil)
			if err != nil {
				t.Fatalf("Scan failed: %v", err)
			}

			var tableID mdscan.BlockID
			for _, b := range doc.Blocks {
				if b.Kind == mdscan.BlockKindTable {
					tableID = b.ID
					break
				}
			}
			if tableID == "" {
				t.Fatal("expected table block")
			}

			// Reverse all 200 rows.
			order := make([]int, 200)
			for i := 0; i < 200; i++ {
				order[i] = 199 - i
			}

			res, err := mdpatch.Apply(raw, doc, mdpatch.PatchTableOp{
				BlockID:        tableID,
				CommitRowOrder: order,
			})
			if err != nil {
				t.Fatalf("CommitRowOrder failed: %v", err)
			}

			// Original slice must not be mutated.
			if !bytes.Equal(raw, rawOrig) {
				t.Fatal("input raw slice was mutated")
			}

			if len(res.Touched) != 1 {
				t.Fatalf("expected 1 touched range, got %d", len(res.Touched))
			}

			touched := res.Touched[0]
			// Everything before touched.Start must be 100% identical byte-for-byte,
			// including prefix blocks, table header, and table delimiter row.
			if !bytes.Equal(raw[:touched.Start], []byte(expectedBeforeBody+tc.le)) {
				t.Fatalf("bytes before touched range altered:\ngot:  %q\nwant: %q", string(raw[:touched.Start]), expectedBeforeBody+tc.le)
			}
			if !bytes.Equal(res.NewBytes[:touched.Start], raw[:touched.Start]) {
				t.Fatal("output prefix before touched.Start does not match original")
			}

			// Everything after touched.End (surrounding blocks + EOF newline convention) must be 100% identical.
			if !bytes.Equal(raw[touched.End:], []byte(expectedSuffix)) {
				t.Fatalf("bytes after touched range do not match expected suffix:\ngot:  %q\nwant: %q", string(raw[touched.End:]), expectedSuffix)
			}
			tailLen := len(raw) - touched.End
			if !bytes.Equal(res.NewBytes[len(res.NewBytes)-tailLen:], raw[touched.End:]) {
				t.Fatal("output suffix after touched range does not match original")
			}

			// Verify trailing newline convention preserved.
			gotHasNL := bytes.HasSuffix(res.NewBytes, []byte(tc.le))
			if gotHasNL != tc.trailingNL {
				t.Fatalf("trailing newline mismatch: got %v, want %v", gotHasNL, tc.trailingNL)
			}
			if tc.le == "\r\n" {
				// Ensure no bare LF inside the table rows.
				withoutCRLF := bytes.ReplaceAll(res.NewBytes, []byte("\r\n"), nil)
				if bytes.Contains(withoutCRLF, []byte("\n")) {
					t.Fatal("found bare LF in CRLF document")
				}
			}

			// Rescan and verify row order.
			newDoc, err := mdscan.Scan(res.NewBytes, nil)
			if err != nil {
				t.Fatalf("rescan failed: %v", err)
			}
			var newTbl *mdscan.TableBlock
			for _, b := range newDoc.Blocks {
				if b.Kind == mdscan.BlockKindTable {
					newTbl = b.Table
					break
				}
			}
			if newTbl == nil || len(newTbl.Rows) != 200 {
				t.Fatalf("expected 200 rows after rescan, got %v", newTbl)
			}
			if newTbl.Rows[0][0] != "199" || newTbl.Rows[199][0] != "000" {
				t.Fatalf("unexpected row order: first=%q last=%q", newTbl.Rows[0][0], newTbl.Rows[199][0])
			}
		})
	}
}

func TestPatchTableCommitRowOrderWithoutTrailingSuffixEOF(t *testing.T) {
	for _, tc := range []struct {
		name       string
		le         string
		trailingNL bool
	}{
		{name: "LF_no_trailing_nl_at_eof", le: "\n", trailingNL: false},
		{name: "LF_trailing_nl_at_eof", le: "\n", trailingNL: true},
		{name: "CRLF_no_trailing_nl_at_eof", le: "\r\n", trailingNL: false},
		{name: "CRLF_trailing_nl_at_eof", le: "\r\n", trailingNL: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := []string{
				"| A | B |",
				"| - | - |",
				"| 1 | one |",
				"| 2 | two |",
				"| 3 | three |",
			}
			src := strings.Join(lines, tc.le)
			if tc.trailingNL {
				src += tc.le
			}
			raw := []byte(src)
			doc, err := mdscan.Scan(raw, nil)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			tableID := doc.Blocks[0].ID

			res, err := mdpatch.Apply(raw, doc, mdpatch.PatchTableOp{
				BlockID:        tableID,
				CommitRowOrder: []int{2, 0, 1},
			})
			if err != nil {
				t.Fatalf("Apply: %v", err)
			}

			wantLines := []string{
				"| A | B |",
				"| - | - |",
				"| 3 | three |",
				"| 1 | one |",
				"| 2 | two |",
			}
			want := strings.Join(wantLines, tc.le)
			if tc.trailingNL {
				want += tc.le
			}
			if string(res.NewBytes) != want {
				t.Fatalf("got %q, want %q", string(res.NewBytes), want)
			}
		})
	}
}

func TestPatchTableCommitRowOrderValidationAndNoop(t *testing.T) {
	raw := []byte("| K | V |\n| - | - |\n| a | 1 |\n| b | 2 |\n| c | 3 |\n")
	doc, err := mdscan.Scan(raw, nil)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	tableID := doc.Blocks[0].ID

	// Identity permutation -> Noop
	res, err := mdpatch.Apply(raw, doc, mdpatch.PatchTableOp{
		BlockID:        tableID,
		CommitRowOrder: []int{0, 1, 2},
	})
	if err != nil {
		t.Fatalf("identity CommitRowOrder error: %v", err)
	}
	if len(res.Touched) != 0 {
		t.Fatalf("expected 0 touched ranges for identity permutation, got %d", len(res.Touched))
	}
	if !bytes.Equal(res.NewBytes, raw) {
		t.Fatal("identity permutation altered bytes")
	}

	// Invalid permutations -> ErrInvalidTargetIndex
	invalidOrders := [][]int{
		{0, 1},          // wrong length (too short)
		{0, 1, 2, 3},    // wrong length (too long)
		{0, 0, 2},       // duplicate index
		{0, 1, 3},       // out-of-range positive
		{0, -1, 2},      // out-of-range negative
	}
	for _, ord := range invalidOrders {
		_, err := mdpatch.Apply(raw, doc, mdpatch.PatchTableOp{
			BlockID:        tableID,
			CommitRowOrder: ord,
		})
		if !errors.Is(err, mdpatch.ErrInvalidTargetIndex) {
			t.Fatalf("order %v: got err %v, want ErrInvalidTargetIndex", ord, err)
		}
	}

	// Mixing CommitRowOrder with other table ops -> ErrUnsupportedOp
	mixOps := []mdpatch.PatchTableOp{
		{
			BlockID:        tableID,
			CommitRowOrder: []int{2, 1, 0},
			CellEdits:      []mdpatch.TableCellEdit{{Row: 0, Col: 0, Value: "x"}},
		},
		{
			BlockID:        tableID,
			CommitRowOrder: []int{2, 1, 0},
			RowOps:         []mdpatch.TableRowOp{{Kind: "delete", Index: 0}},
		},
		{
			BlockID:        tableID,
			CommitRowOrder: []int{2, 1, 0},
			ColOps:         []mdpatch.TableColOp{{Kind: "delete", Index: 0}},
		},
		{
			BlockID:        tableID,
			CommitRowOrder: []int{2, 1, 0},
			AlignmentOps:   []mdpatch.TableAlignOp{{Col: 0, Align: mdscan.TableAlignCenter}},
		},
	}
	for i, op := range mixOps {
		_, err := mdpatch.Apply(raw, doc, op)
		if !errors.Is(err, mdpatch.ErrUnsupportedOp) {
			t.Fatalf("mix case %d: got err %v, want ErrUnsupportedOp", i, err)
		}
	}
}

func TestPatchAlertTypeOp(t *testing.T) {
	body := strings.Join([]string{
		"# Heading",
		"",
		"> [!NOTE]",
		"> Dòng tiếng Việt: kiểm tra cảnh báo đa dòng.",
		"> ```go",
		"> fmt.Println(\"kept\")",
		"> ```",
		"> Kết thúc ghi chú.",
		"",
		"Paragraph after alert.",
		"",
	}, "\n")
	raw := []byte(body)
	doc, err := mdscan.Scan(raw, nil)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}

	var alertID, paraID mdscan.BlockID
	for _, b := range doc.Blocks {
		if b.Kind == mdscan.BlockKindAlert {
			alertID = b.ID
		}
		if b.Kind == mdscan.BlockKindParagraph {
			paraID = b.ID
		}
	}
	if alertID == "" || paraID == "" {
		t.Fatalf("missing expected blocks: alert=%q para=%q", alertID, paraID)
	}

	// Change NOTE -> WARNING, CAUTION, lowercase "tip"
	targets := []struct {
		input    string
		expected string
	}{
		{input: "WARNING", expected: "[!WARNING]"},
		{input: "CAUTION", expected: "[!CAUTION]"},
		{input: "tip", expected: "[!TIP]"},
	}

	curBytes := raw
	curDoc := doc
	for _, tc := range targets {
		res, err := mdpatch.Apply(curBytes, curDoc, mdpatch.PatchAlertTypeOp{
			BlockID:   alertID,
			AlertType: tc.input,
		})
		if err != nil {
			t.Fatalf("PatchAlertTypeOp(%q): %v", tc.input, err)
		}
		if len(res.Touched) != 1 {
			t.Fatalf("expected 1 touched range, got %d", len(res.Touched))
		}
		tr := res.Touched[0]
		oldTok := string(curBytes[tr.Start:tr.End])
		if !strings.HasPrefix(oldTok, "[!") || !strings.HasSuffix(oldTok, "]") {
			t.Fatalf("touched slice %q is not solely the [!TYPE] token", oldTok)
		}
		// Ensure bytes outside the [!TYPE] token (blockquote body, UTF-8, code fences) are untouched.
		if !bytes.Equal(res.NewBytes[:tr.Start], curBytes[:tr.Start]) {
			t.Fatal("bytes before [!TYPE] token changed")
		}
		newTokEnd := tr.Start + len(tc.expected)
		if string(res.NewBytes[tr.Start:newTokEnd]) != tc.expected {
			t.Fatalf("got token %q, want %q", string(res.NewBytes[tr.Start:newTokEnd]), tc.expected)
		}
		if !bytes.Equal(res.NewBytes[newTokEnd:], curBytes[tr.End:]) {
			t.Fatal("blockquote body or trailing blocks changed")
		}

		curBytes = res.NewBytes
		curDoc, err = mdscan.Scan(curBytes, nil)
		if err != nil {
			t.Fatalf("rescan: %v", err)
		}
		for _, b := range curDoc.Blocks {
			if b.Kind == mdscan.BlockKindAlert {
				alertID = b.ID
				break
			}
		}
	}

	// Same type -> Noop (case-insensitive)
	noopRes, err := mdpatch.Apply(curBytes, curDoc, mdpatch.PatchAlertTypeOp{
		BlockID:   alertID,
		AlertType: "tip",
	})
	if err != nil {
		t.Fatalf("noop PatchAlertTypeOp: %v", err)
	}
	if len(noopRes.Touched) != 0 {
		t.Fatalf("expected 0 touched ranges on noop, got %d", len(noopRes.Touched))
	}
	if !bytes.Equal(noopRes.NewBytes, curBytes) {
		t.Fatal("noop altered bytes")
	}

	// Invalid type -> ErrUnsupportedOp
	for _, badType := range []string{"DANGER", "INFO", ""} {
		_, err := mdpatch.Apply(curBytes, curDoc, mdpatch.PatchAlertTypeOp{
			BlockID:   alertID,
			AlertType: badType,
		})
		if !errors.Is(err, mdpatch.ErrUnsupportedOp) {
			t.Fatalf("badType %q: got %v, want ErrUnsupportedOp", badType, err)
		}
	}

	// Non-alert block -> ErrInvalidBlockKind
	_, err = mdpatch.Apply(curBytes, curDoc, mdpatch.PatchAlertTypeOp{
		BlockID:   paraID,
		AlertType: "NOTE",
	})
	if !errors.Is(err, mdpatch.ErrInvalidBlockKind) {
		t.Fatalf("non-alert block: got %v, want ErrInvalidBlockKind", err)
	}

	// Missing block -> ErrBlockNotFound
	_, err = mdpatch.Apply(curBytes, curDoc, mdpatch.PatchAlertTypeOp{
		BlockID:   "blk-does-not-exist",
		AlertType: "NOTE",
	})
	if !errors.Is(err, mdpatch.ErrBlockNotFound) {
		t.Fatalf("missing block: got %v, want ErrBlockNotFound", err)
	}
}

func TestAppendMarkdownSnippetOp(t *testing.T) {
	snippet := "| Col A | Col B |\n| --- | --- |\n| x | y |\n"
	snippetCRLF := "| Col A | Col B |\r\n| --- | --- |\r\n| x | y |\r\n"

	cases := []struct {
		name string
		raw  []byte
		want []byte
	}{
		{
			name: "empty_doc",
			raw:  []byte{},
			want: []byte(snippet),
		},
		{
			name: "utf8_bom_only",
			raw:  []byte{0xEF, 0xBB, 0xBF},
			want: append([]byte{0xEF, 0xBB, 0xBF}, []byte(snippet)...),
		},
		{
			name: "doc_without_trailing_newline",
			raw:  []byte("# Hello\n\nBody"),
			want: []byte("# Hello\n\nBody\n\n| Col A | Col B |\n| --- | --- |\n| x | y |"),
		},
		{
			name: "doc_with_single_trailing_newline",
			raw:  []byte("# Hello\n"),
			want: []byte("# Hello\n\n" + snippet),
		},
		{
			name: "doc_with_blank_line_at_eof",
			raw:  []byte("# Hello\n\n"),
			want: []byte("# Hello\n\n" + snippet),
		},
		{
			name: "doc_with_crlf_and_trailing_newline",
			raw:  []byte("# Hello\r\n\r\nBody\r\n"),
			want: []byte("# Hello\r\n\r\nBody\r\n\r\n" + snippetCRLF),
		},
		{
			name: "doc_with_crlf_without_trailing_newline",
			raw:  []byte("# Hello\r\n\r\nBody"),
			want: []byte("# Hello\r\n\r\nBody\r\n\r\n| Col A | Col B |\r\n| --- | --- |\r\n| x | y |"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := mdscan.Scan(tc.raw, nil)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			res, err := mdpatch.Apply(tc.raw, doc, mdpatch.AppendMarkdownSnippetOp{
				SnippetMarkdown: snippet,
			})
			if err != nil {
				t.Fatalf("Apply: %v", err)
			}
			if !bytes.Equal(res.NewBytes[:len(tc.raw)], tc.raw) {
				t.Fatal("preceding bytes were modified")
			}
			if !bytes.Equal(res.NewBytes, tc.want) {
				t.Fatalf("got:\n%q\nwant:\n%q", string(res.NewBytes), string(tc.want))
			}
			if len(res.Touched) != 1 || res.Touched[0].Start != len(tc.raw) || res.Touched[0].End != len(tc.raw) {
				t.Fatalf("expected insertion range [%d,%d), got %+v", len(tc.raw), len(tc.raw), res.Touched)
			}
		})
	}

	// Whitespace-only snippet -> Noop
	raw := []byte("# Existing\n")
	doc, err := mdscan.Scan(raw, nil)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	for _, ws := range []string{"", "   ", "\n\t\r\n"} {
		res, err := mdpatch.Apply(raw, doc, mdpatch.AppendMarkdownSnippetOp{
			SnippetMarkdown: ws,
		})
		if err != nil {
			t.Fatalf("whitespace snippet %q: %v", ws, err)
		}
		if len(res.Touched) != 0 || !bytes.Equal(res.NewBytes, raw) {
			t.Fatalf("whitespace snippet %q should be noop", ws)
		}
	}
}
