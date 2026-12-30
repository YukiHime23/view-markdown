package mdpatch

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/testutil"
)

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%x", sum[:])
}

func assertOnlyTouchedChanged(t *testing.T, raw []byte, res PatchResult) {
	t.Helper()

	if len(res.Touched) == 0 {
		if !bytes.Equal(res.NewBytes, raw) {
			t.Fatalf("Touched is empty, but NewBytes differs from raw")
		}
		return
	}

	// Validate Touched ranges are sorted, non-overlapping, and in bounds.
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

	// Collect all untouched slices from raw.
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

	// Verify every intermediate untouched slice appears in exact order between prefix and suffix.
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

func scanMust(t *testing.T, raw []byte) *mdscan.ParsedDocument {
	t.Helper()
	doc, err := mdscan.Scan(raw, nil)
	if err != nil {
		t.Fatalf("mdscan.Scan failed: %v", err)
	}
	return doc
}

func readFixture(t *testing.T, relParts ...string) []byte {
	t.Helper()
	root := testutil.RepoRoot(t)
	p := filepath.Join(append([]string{root}, relParts...)...)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", p, err)
	}
	return b
}

func TestNoopIdentityAcrossAllFixtures(t *testing.T) {
	root := testutil.RepoRoot(t)
	fixtureDir := filepath.Join(root, "testdata", "fixtures", "mdscan")
	entries, err := os.ReadDir(fixtureDir)
	if err != nil {
		t.Fatalf("ReadDir(%s): %v", fixtureDir, err)
	}

	type sample struct {
		name string
		raw  []byte
	}
	var samples []sample
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		samples = append(samples, sample{
			name: e.Name(),
			raw:  readFixture(t, "testdata", "fixtures", "mdscan", e.Name()),
		})
	}
	samples = append(samples,
		sample{name: "sample-smoke.md", raw: readFixture(t, "testdata", "fixtures", "sample-smoke.md")},
		sample{name: "empty", raw: []byte{}},
		sample{name: "bom-only", raw: []byte{0xEF, 0xBB, 0xBF}},
		sample{name: "crlf-no-trailing-nl", raw: []byte("# Title\r\n\r\nBody line")},
		sample{name: "mixed-eol", raw: []byte("# Title\r\n\n- [ ] One\r\n- [x] Two\n")},
	)

	for _, s := range samples {
		t.Run(s.name, func(t *testing.T) {
			origCopy := append([]byte(nil), s.raw...)
			origHash := sha256Hex(s.raw)
			doc := scanMust(t, s.raw)

			// 1. ReplaceFullDocumentOp with exact string
			res, err := Apply(s.raw, doc, ReplaceFullDocumentOp{RawMarkdown: string(s.raw)})
			if err != nil {
				t.Fatalf("ReplaceFullDocumentOp exact err: %v", err)
			}
			if len(res.Touched) != 0 || sha256Hex(res.NewBytes) != origHash || !bytes.Equal(res.NewBytes, s.raw) {
				t.Fatalf("exact ReplaceFullDocumentOp was not a SHA-256 no-op")
			}

			// 2. ReplaceFullDocumentOp with LF-normalized string (simulating CodeMirror 6)
			lfText := strings.ReplaceAll(string(s.raw), "\r\n", "\n")
			resLF, err := Apply(s.raw, doc, ReplaceFullDocumentOp{RawMarkdown: lfText})
			if err != nil {
				t.Fatalf("ReplaceFullDocumentOp LF-normalized err: %v", err)
			}
			if len(resLF.Touched) != 0 || sha256Hex(resLF.NewBytes) != origHash || !bytes.Equal(resLF.NewBytes, s.raw) {
				t.Fatalf("LF-normalized ReplaceFullDocumentOp mutated CRLF/mixed bytes")
			}

			// 3. Empty PatchFrontmatterOp
			resFM, err := Apply(s.raw, doc, PatchFrontmatterOp{})
			if err != nil {
				t.Fatalf("empty PatchFrontmatterOp err: %v", err)
			}
			if len(resFM.Touched) != 0 || sha256Hex(resFM.NewBytes) != origHash {
				t.Fatalf("empty PatchFrontmatterOp was not a no-op")
			}

			// 4. Empty PatchTableOp for any tables
			for _, blk := range doc.Blocks {
				if blk.Kind == mdscan.BlockKindTable {
					resTbl, err := Apply(s.raw, doc, PatchTableOp{BlockID: blk.ID})
					if err != nil {
						t.Fatalf("empty PatchTableOp err: %v", err)
					}
					if len(resTbl.Touched) != 0 || sha256Hex(resTbl.NewBytes) != origHash {
						t.Fatalf("empty PatchTableOp was not a no-op")
					}
				}
			}

			// Verify caller slice wasn't mutated
			if !bytes.Equal(s.raw, origCopy) {
				t.Fatalf("caller raw slice was mutated")
			}
		})
	}
}

func TestSpliceValidationAndImmutability(t *testing.T) {
	raw := []byte("0123456789")
	orig := append([]byte(nil), raw...)

	if _, err := splice(raw, []byteEdit{
		{Start: 1, End: 5, Replacement: []byte("ab")},
		{Start: 4, End: 7, Replacement: []byte("cd")},
	}); !errors.Is(err, ErrOverlappingEdits) {
		t.Fatalf("expected ErrOverlappingEdits for overlapping ranges, got %v", err)
	}

	if _, err := splice(raw, []byteEdit{
		{Start: 3, End: 3, Replacement: []byte("x")},
		{Start: 3, End: 3, Replacement: []byte("y")},
	}); !errors.Is(err, ErrOverlappingEdits) {
		t.Fatalf("expected ErrOverlappingEdits for duplicate zero-length insert, got %v", err)
	}

	if _, err := splice(raw, []byteEdit{
		{Start: -1, End: 2, Replacement: []byte("x")},
	}); !errors.Is(err, ErrOverlappingEdits) {
		t.Fatalf("expected ErrOverlappingEdits for negative start, got %v", err)
	}

	if _, err := splice(raw, []byteEdit{
		{Start: 8, End: 12, Replacement: []byte("x")},
	}); !errors.Is(err, ErrOverlappingEdits) {
		t.Fatalf("expected ErrOverlappingEdits for end > len(raw), got %v", err)
	}

	res, err := splice(raw, []byteEdit{
		{Start: 2, End: 4, Replacement: []byte("XX")},
	})
	if err != nil {
		t.Fatalf("unexpected splice err: %v", err)
	}
	res.NewBytes[0] = 'Z'
	if !bytes.Equal(raw, orig) {
		t.Fatalf("mutating PatchResult.NewBytes mutated raw")
	}

	if _, err := Apply(raw, nil, nil); !errors.Is(err, ErrUnsupportedOp) {
		t.Fatalf("expected ErrUnsupportedOp for nil op, got %v", err)
	}
}

func TestReplaceFullDocumentCRLFAndMixedLocality(t *testing.T) {
	// Mixed line endings: line 0 CRLF, line 1 LF, line 2 CRLF, line 3 LF (no trailing NL)
	raw := []byte("# Title\r\nLine two\nLine three\r\nLine four")
	doc := scanMust(t, raw)

	// CM6 sends LF-normalized text with only Line two changed.
	cm6 := "# Title\nLine 2 edited\nLine three\nLine four"
	res, err := Apply(raw, doc, ReplaceFullDocumentOp{RawMarkdown: cm6})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, res)

	want := "# Title\r\nLine 2 edited\r\nLine three\r\nLine four"
	if string(res.NewBytes) != want {
		t.Fatalf("got %q, want %q", string(res.NewBytes), want)
	}
	if len(res.Touched) != 1 {
		t.Fatalf("expected 1 touched range, got %d: %+v", len(res.Touched), res.Touched)
	}

	// Trailing newline added / removed on CRLF file
	rawNoNL := []byte("alpha\r\nbeta")
	docNoNL := scanMust(t, rawNoNL)
	resAddNL, err := Apply(rawNoNL, docNoNL, ReplaceFullDocumentOp{RawMarkdown: "alpha\nbeta\n"})
	if err != nil {
		t.Fatalf("add trailing NL err: %v", err)
	}
	assertOnlyTouchedChanged(t, rawNoNL, resAddNL)
	if string(resAddNL.NewBytes) != "alpha\r\nbeta\r\n" {
		t.Fatalf("add trailing NL got %q", string(resAddNL.NewBytes))
	}

	resDelNL, err := Apply(resAddNL.NewBytes, scanMust(t, resAddNL.NewBytes), ReplaceFullDocumentOp{RawMarkdown: "alpha\nbeta"})
	if err != nil {
		t.Fatalf("del trailing NL err: %v", err)
	}
	assertOnlyTouchedChanged(t, resAddNL.NewBytes, resDelNL)
	if string(resDelNL.NewBytes) != string(rawNoNL) {
		t.Fatalf("del trailing NL got %q, want %q", string(resDelNL.NewBytes), string(rawNoNL))
	}

	// Append line at EOF without trailing newline
	resAppend, err := Apply(rawNoNL, docNoNL, ReplaceFullDocumentOp{RawMarkdown: "alpha\nbeta\ngamma"})
	if err != nil {
		t.Fatalf("append EOF err: %v", err)
	}
	assertOnlyTouchedChanged(t, rawNoNL, resAppend)
	if string(resAppend.NewBytes) != "alpha\r\nbeta\r\ngamma" {
		t.Fatalf("append EOF got %q", string(resAppend.NewBytes))
	}

	// Regression: modify final line without trailing newline (LF and CRLF) must not
	// concatenate the previous line by deleting its EOL.
	regCases := []struct {
		name string
		raw  []byte
		new  string
		want string
	}{
		{
			name: "lf_final_line_modified_no_trailing_nl",
			raw:  []byte("alpha\nbeta"),
			new:  "alpha\nbeta2",
			want: "alpha\nbeta2",
		},
		{
			name: "crlf_final_line_modified_no_trailing_nl_in_new",
			raw:  []byte("alpha\r\nbeta\r\n"),
			new:  "alpha\nbeta2",
			want: "alpha\r\nbeta2",
		},
		{
			name: "lf_pure_eof_deletion_removes_prev_trailing_nl",
			raw:  []byte("alpha\nbeta"),
			new:  "alpha",
			want: "alpha",
		},
		{
			name: "crlf_pure_eof_deletion_preserves_prev_trailing_nl",
			raw:  []byte("alpha\r\nbeta\r\n"),
			new:  "alpha\n",
			want: "alpha\r\n",
		},
	}
	for _, tc := range regCases {
		t.Run(tc.name, func(t *testing.T) {
			d := scanMust(t, tc.raw)
			r, err := Apply(tc.raw, d, ReplaceFullDocumentOp{RawMarkdown: tc.new})
			if err != nil {
				t.Fatalf("Apply(%s) err: %v", tc.name, err)
			}
			assertOnlyTouchedChanged(t, tc.raw, r)
			if string(r.NewBytes) != tc.want {
				t.Fatalf("%s: got %q, want %q", tc.name, string(r.NewBytes), tc.want)
			}
		})
	}
}

func TestReplaceBlockMarkdownPreservesRawHTMLAndCRLF(t *testing.T) {
	raw := readFixture(t, "testdata", "fixtures", "mdscan", "ec05_raw_html.md")
	doc := scanMust(t, raw)

	var lastParaID, detailsID mdscan.BlockID
	for _, b := range doc.Blocks {
		if b.Kind == mdscan.BlockKindRawHTML && strings.Contains(b.RawMarkdown, "<details>") {
			detailsID = b.ID
		}
		if b.Kind == mdscan.BlockKindParagraph && strings.Contains(b.RawMarkdown, "Regular paragraph") {
			lastParaID = b.ID
		}
	}
	if detailsID == "" || lastParaID == "" {
		t.Fatalf("expected details and paragraph blocks in ec05_raw_html.md")
	}

	res, err := Apply(raw, doc, ReplaceBlockMarkdownOp{
		BlockID:     lastParaID,
		RawMarkdown: "Updated paragraph next to raw HTML.",
	})
	if err != nil {
		t.Fatalf("ReplaceBlockMarkdownOp err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, res)

	newDoc := scanMust(t, res.NewBytes)
	detailsRangeOrig := doc.RangeIndex[detailsID]
	var foundDetails bool
	for _, b := range newDoc.Blocks {
		if b.Kind == mdscan.BlockKindRawHTML && strings.Contains(b.RawMarkdown, "<details>") {
			foundDetails = true
			if b.RawMarkdown != string(raw[detailsRangeOrig.Start:detailsRangeOrig.End]) {
				t.Fatalf("raw HTML block bytes changed")
			}
		}
	}
	if !foundDetails {
		t.Fatalf("raw HTML block missing after edit")
	}

	// CRLF normalization inside ReplaceBlockMarkdownOp
	crlfRaw := []byte("# Heading\r\n\r\nFirst para\r\n\r\nSecond para\r\n")
	crlfDoc := scanMust(t, crlfRaw)
	firstParaID := crlfDoc.Blocks[1].ID

	// No-op when LF text equals CRLF block after normalization
	resNoop, err := Apply(crlfRaw, crlfDoc, ReplaceBlockMarkdownOp{
		BlockID:     firstParaID,
		RawMarkdown: "First para\n",
	})
	if err != nil {
		t.Fatalf("CRLF no-op err: %v", err)
	}
	if len(resNoop.Touched) != 0 {
		t.Fatalf("expected no-op for LF equivalent of CRLF block, got %+v", resNoop.Touched)
	}

	resEdit, err := Apply(crlfRaw, crlfDoc, ReplaceBlockMarkdownOp{
		BlockID:     firstParaID,
		RawMarkdown: "Line A\nLine B",
	})
	if err != nil {
		t.Fatalf("CRLF edit err: %v", err)
	}
	assertOnlyTouchedChanged(t, crlfRaw, resEdit)
	if !strings.Contains(string(resEdit.NewBytes), "Line A\r\nLine B\r\n") {
		t.Fatalf("expected CRLF inside replaced block, got %q", string(resEdit.NewBytes))
	}

	if _, err := Apply(raw, doc, ReplaceBlockMarkdownOp{BlockID: "missing:0#0", RawMarkdown: "x"}); !errors.Is(err, ErrBlockNotFound) {
		t.Fatalf("expected ErrBlockNotFound, got %v", err)
	}
}

func TestPatchFrontmatterCommentsStylesBOMAndFinalDelete(t *testing.T) {
	// BOM + CRLF + comments + inline sequence + block sequence + nested map + "..." closing delim
	raw := []byte("\xEF\xBB\xBF---\r\n" +
		"# Header comment\r\n" +
		"title: \"Original Title\"\r\n" +
		"tags: [go, markdown] # inline tags comment\r\n" +
		"items:\r\n" +
		"  - alpha\r\n" +
		"  - beta\r\n" +
		"meta:\r\n" +
		"  owner: core\r\n" +
		"...\r\n\r\n" +
		"# Body Heading\r\n\r\nBody text with Tiếng Việt and 👨‍👩‍👧‍👦.\r\n")

	doc := scanMust(t, raw)
	res, err := Apply(raw, doc, PatchFrontmatterOp{
		Upserts: []FrontmatterEntry{
			{Key: "title", Value: "Updated Title", PreserveStyle: true},
			{Key: "tags", Value: []string{"go", "gfm", "yaml"}, PreserveStyle: true},
			{Key: "items", Value: []string{"alpha", "gamma"}},
			{Key: "published", Value: true},
		},
	})
	if err != nil {
		t.Fatalf("PatchFrontmatterOp err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, res)

	out := string(res.NewBytes)
	if !strings.HasPrefix(out, "\xEF\xBB\xBF---\r\n") {
		t.Fatalf("lost UTF-8 BOM or CRLF opening")
	}
	if !strings.Contains(out, "# Header comment\r\n") {
		t.Fatalf("lost head comment in frontmatter: %s", out)
	}
	if !strings.Contains(out, "# inline tags comment\r\n") {
		t.Fatalf("lost inline comment in frontmatter: %s", out)
	}
	if !strings.Contains(out, "title: \"Updated Title\"\r\n") {
		t.Fatalf("did not preserve double-quoted style: %s", out)
	}
	if !strings.Contains(out, "tags: [go, gfm, yaml]") {
		t.Fatalf("did not preserve inline flow sequence style: %s", out)
	}
	if !strings.Contains(out, "items:\r\n  - alpha\r\n  - gamma\r\n") {
		t.Fatalf("did not preserve block sequence style: %s", out)
	}
	if !strings.Contains(out, "\r\n...\r\n") {
		t.Fatalf("did not preserve closing delimiter '...': %s", out)
	}

	// Delete keys one by one until final remaining key is removed
	doc2 := scanMust(t, res.NewBytes)
	resDel, err := Apply(res.NewBytes, doc2, PatchFrontmatterOp{
		Deletions: []string{"title", "tags", "items", "meta", "published"},
	})
	if err != nil {
		t.Fatalf("delete all keys err: %v", err)
	}
	assertOnlyTouchedChanged(t, res.NewBytes, resDel)

	if !bytes.HasPrefix(resDel.NewBytes, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("expected UTF-8 BOM to remain after deleting final frontmatter key")
	}
	docAfterDel := scanMust(t, resDel.NewBytes)
	if docAfterDel.Frontmatter != nil {
		t.Fatalf("expected nil Frontmatter after deleting final key, got %+v", docAfterDel.Frontmatter)
	}
	if !strings.Contains(string(resDel.NewBytes), "# Body Heading\r\n\r\nBody text with Tiếng Việt and 👨‍👩‍👧‍👦.\r\n") {
		t.Fatalf("body changed after removing frontmatter: %q", string(resDel.NewBytes))
	}

	// Absent frontmatter with BOM: insert right after BOM
	noFM := []byte("\xEF\xBB\xBF# Only Heading\r\n\r\nBody\r\n")
	docNoFM := scanMust(t, noFM)
	resCreate, err := Apply(noFM, docNoFM, PatchFrontmatterOp{
		Upserts: []FrontmatterEntry{
			{Key: "title", Value: "Created"},
			{Key: "count", Value: 3},
		},
	})
	if err != nil {
		t.Fatalf("create frontmatter err: %v", err)
	}
	assertOnlyTouchedChanged(t, noFM, resCreate)
	wantPrefix := "\xEF\xBB\xBF---\r\ntitle: Created\r\ncount: 3\r\n---\r\n\r\n# Only Heading\r\n"
	if !strings.HasPrefix(string(resCreate.NewBytes), wantPrefix) {
		t.Fatalf("created frontmatter mismatch:\ngot:  %q\nwant prefix: %q", string(resCreate.NewBytes), wantPrefix)
	}

	// Invalid YAML returns ErrInvalidYAML
	badYAML := []byte("---\ntitle: [unclosed\n---\n\n# Body\n")
	badDoc := scanMust(t, badYAML)
	if _, err := Apply(badYAML, badDoc, PatchFrontmatterOp{
		Upserts: []FrontmatterEntry{{Key: "a", Value: 1}},
	}); !errors.Is(err, ErrInvalidYAML) {
		t.Fatalf("expected ErrInvalidYAML, got %v", err)
	}
}

func TestPatchTable500RowsLocalityAndEdgeCases(t *testing.T) {
	// Build a 500-row table
	var sb strings.Builder
	sb.WriteString("# Large Table\n\n| ID | Name | Notes |\n| :--- | :---: | ---: |\n")
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&sb, "| %d | Item %d | ok |\n", i, i)
	}
	sb.WriteString("\nFooter paragraph.\n")
	raw := []byte(sb.String())
	doc := scanMust(t, raw)

	var tblID mdscan.BlockID
	for _, b := range doc.Blocks {
		if b.Kind == mdscan.BlockKindTable {
			tblID = b.ID
			break
		}
	}
	if tblID == "" {
		t.Fatal("table block not found")
	}

	// Edit 1 cell in row 250 with pipe + inline code + <br>
	res, err := Apply(raw, doc, PatchTableOp{
		BlockID: tblID,
		CellEdits: []TableCellEdit{
			{Row: 250, Col: 1, Value: "a | b and `c | d` line1<br>line2"},
		},
	})
	if err != nil {
		t.Fatalf("PatchTableOp cell edit err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, res)

	if len(res.Touched) != 1 {
		t.Fatalf("expected 1 touched range (single row), got %d", len(res.Touched))
	}
	touchedStr := string(raw[res.Touched[0].Start:res.Touched[0].End])
	if touchedStr != "| 250 | Item 250 | ok |" {
		t.Fatalf("expected touched range to be exact row 250, got %q", touchedStr)
	}

	newDoc := scanMust(t, res.NewBytes)
	var newTbl *mdscan.TableBlock
	for _, b := range newDoc.Blocks {
		if b.Kind == mdscan.BlockKindTable {
			newTbl = b.Table
			break
		}
	}
	if newTbl == nil || newTbl.Rows[250][1] != `a \| b and `+"`c | d`"+` line1<br>line2` {
		t.Fatalf("unexpected edited cell value: %+v", newTbl.Rows[250])
	}

	// Test ec04_tables.md: short row padding + already-escaped pipe not double-escaped
	rawEC04 := readFixture(t, "testdata", "fixtures", "mdscan", "ec04_tables.md")
	docEC04 := scanMust(t, rawEC04)
	tblEC04ID := docEC04.Blocks[1].ID

	resShort, err := Apply(rawEC04, docEC04, PatchTableOp{
		BlockID: tblEC04ID,
		CellEdits: []TableCellEdit{
			{Row: 1, Col: 2, Value: "filled"},
			{Row: 1, Col: 0, Value: `already \| escaped`},
			{Row: -1, Col: 0, Value: "Col A | One"},
		},
	})
	if err != nil {
		t.Fatalf("ec04 cell edit err: %v", err)
	}
	assertOnlyTouchedChanged(t, rawEC04, resShort)
	outEC04 := string(resShort.NewBytes)
	if !strings.Contains(outEC04, `| Col A \| One | Col B | Col C |`) {
		t.Fatalf("header edit mismatch: %s", outEC04)
	}
	if !strings.Contains(outEC04, `| already \| escaped | short | filled |`) {
		t.Fatalf("short row padding / no double-escape mismatch: %s", outEC04)
	}

	// Structural ops: AlignmentOps, RowOps, ColOps
	resAlign, err := Apply(rawEC04, docEC04, PatchTableOp{
		BlockID:      tblEC04ID,
		AlignmentOps: []TableAlignOp{{Col: 0, Align: mdscan.TableAlignRight}},
	})
	if err != nil {
		t.Fatalf("AlignmentOps err: %v", err)
	}
	assertOnlyTouchedChanged(t, rawEC04, resAlign)
	if !strings.Contains(string(resAlign.NewBytes), "| ---: | :---: | ---: |") {
		t.Fatalf("alignment op mismatch: %s", string(resAlign.NewBytes))
	}

	resStruct, err := Apply(rawEC04, docEC04, PatchTableOp{
		BlockID: tblEC04ID,
		RowOps: []TableRowOp{
			{Kind: "insert", Index: 0, Cells: []string{"new0", "x|y", "z"}},
			{Kind: "move", Index: 1, ToIndex: 3},
		},
		ColOps: []TableColOp{
			{Kind: "insert", Index: 1, Header: "Added", Align: mdscan.TableAlignCenter},
			{Kind: "delete", Index: 3},
		},
	})
	if err != nil {
		t.Fatalf("structural table ops err: %v", err)
	}
	assertOnlyTouchedChanged(t, rawEC04, resStruct)
	structDoc := scanMust(t, resStruct.NewBytes)
	st := structDoc.Blocks[1].Table
	if len(st.Headers) != 3 || st.Headers[1] != "Added" || st.Alignments[1] != mdscan.TableAlignCenter {
		t.Fatalf("unexpected headers/alignments after col ops: %+v %+v", st.Headers, st.Alignments)
	}
	if len(st.Rows) != 5 || st.Rows[0][0] != "new0" || st.Rows[0][2] != `x\|y` {
		t.Fatalf("unexpected rows after structural ops: %+v", st.Rows)
	}

	// Error cases
	if _, err := Apply(rawEC04, docEC04, PatchTableOp{
		BlockID: docEC04.Blocks[0].ID, // heading, not table
		CellEdits: []TableCellEdit{{Row: 0, Col: 0, Value: "x"}},
	}); !errors.Is(err, ErrInvalidBlockKind) {
		t.Fatalf("expected ErrInvalidBlockKind, got %v", err)
	}
	if _, err := Apply(rawEC04, docEC04, PatchTableOp{
		BlockID:   tblEC04ID,
		CellEdits: []TableCellEdit{{Row: 99, Col: 0, Value: "x"}},
	}); !errors.Is(err, ErrInvalidTargetIndex) {
		t.Fatalf("expected ErrInvalidTargetIndex, got %v", err)
	}
}

func TestToggleTaskTopLevelNestedAndUnicode(t *testing.T) {
	raw := readFixture(t, "testdata", "fixtures", "mdscan", "ec01_kanban_notes.md")
	doc := scanMust(t, raw)

	// Task A (top-level) and Subtask A1 (nested) and Task D (uppercase X)
	var taskAID, subTaskID, taskDID mdscan.BlockID
	for _, b := range doc.Blocks {
		if b.List != nil {
			for _, ti := range b.List.TaskItems {
				if strings.Contains(ti.Text, "Task A") {
					taskAID = ti.ID
					if len(ti.Children) > 0 {
						subTaskID = ti.Children[0].ID
					}
				}
				if strings.Contains(ti.Text, "Task D") {
					taskDID = ti.ID
				}
			}
		}
	}
	if taskAID == "" || subTaskID == "" || taskDID == "" {
		t.Fatalf("missing expected tasks in ec01_kanban_notes.md")
	}

	// Toggle top-level Task A -> checked
	res1, err := Apply(raw, doc, ToggleTaskOp{TaskBlockID: taskAID, Checked: true})
	if err != nil {
		t.Fatalf("toggle Task A err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, res1)
	if len(res1.Touched) != 1 || res1.Touched[0].End-res1.Touched[0].Start > 3 {
		t.Fatalf("expected single 1-3 byte touch, got %+v", res1.Touched)
	}
	if !strings.Contains(string(res1.NewBytes), "- [x] Task A") {
		t.Fatalf("Task A not checked")
	}

	// Toggle nested Subtask A1 -> checked
	doc2 := scanMust(t, res1.NewBytes)
	// Lookup Subtask A1 in new doc
	var subID2 mdscan.BlockID
	for _, b := range doc2.Blocks {
		if b.List != nil {
			for _, ti := range b.List.TaskItems {
				if strings.Contains(ti.Text, "Task A") && len(ti.Children) > 0 {
					subID2 = ti.Children[0].ID
				}
			}
		}
	}
	res2, err := Apply(res1.NewBytes, doc2, ToggleTaskOp{TaskBlockID: subID2, Checked: true})
	if err != nil {
		t.Fatalf("toggle nested subtask err: %v", err)
	}
	assertOnlyTouchedChanged(t, res1.NewBytes, res2)
	if !strings.Contains(string(res2.NewBytes), "  - [x] Subtask A1") {
		t.Fatalf("nested subtask not checked")
	}

	// No-op when already checked
	resNoop, err := Apply(res2.NewBytes, scanMust(t, res2.NewBytes), ToggleTaskOp{TaskBlockID: taskAID, Checked: true})
	if err != nil {
		t.Fatalf("toggle no-op err: %v", err)
	}
	if len(resNoop.Touched) != 0 {
		t.Fatalf("expected no-op when already checked, got %+v", resNoop.Touched)
	}

	// Uppercase [X] -> [x] and [X] -> [ ]
	resUpperToLower, err := Apply(raw, doc, ToggleTaskOp{TaskBlockID: taskDID, Checked: true})
	if err != nil {
		t.Fatalf("toggle [X]->[x] err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, resUpperToLower)
	if !strings.Contains(string(resUpperToLower.NewBytes), "* [x] Task D uppercase X") {
		t.Fatalf("expected [X] normalized to [x]")
	}

	resUpperToSpace, err := Apply(raw, doc, ToggleTaskOp{TaskBlockID: taskDID, Checked: false})
	if err != nil {
		t.Fatalf("toggle [X]->[ ] err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, resUpperToSpace)
	if !strings.Contains(string(resUpperToSpace.NewBytes), "* [ ] Task D uppercase X") {
		t.Fatalf("expected [X] toggled to [ ]")
	}

	// Unicode NFC + Emoji ZWJ
	rawUni := readFixture(t, "testdata", "fixtures", "mdscan", "ec03_unicode_nfc_nfd.md")
	docUni := scanMust(t, rawUni)
	uniTaskID := docUni.Blocks[2].List.TaskItems[0].ID
	resUni, err := Apply(rawUni, docUni, ToggleTaskOp{TaskBlockID: uniTaskID, Checked: true})
	if err != nil {
		t.Fatalf("toggle unicode task err: %v", err)
	}
	assertOnlyTouchedChanged(t, rawUni, resUni)
	if !strings.Contains(string(resUni.NewBytes), "- [x] Công việc với 👨‍👩‍👧‍👦 và Tiếng Việt") {
		t.Fatalf("unicode task corrupted: %s", string(resUni.NewBytes))
	}

	// Non-task block -> ErrInvalidBlockKind
	if _, err := Apply(raw, doc, ToggleTaskOp{TaskBlockID: doc.Blocks[0].ID, Checked: true}); !errors.Is(err, ErrInvalidBlockKind) {
		t.Fatalf("expected ErrInvalidBlockKind, got %v", err)
	}
}

func TestMoveKanbanTaskAcrossAndWithinColumnsEC01(t *testing.T) {
	raw := readFixture(t, "testdata", "fixtures", "mdscan", "ec01_kanban_notes.md")
	doc := scanMust(t, raw)

	if len(doc.KanbanSections) < 3 {
		t.Fatalf("expected >= 3 kanban sections, got %d", len(doc.KanbanSections))
	}
	todo := doc.KanbanSections[0]
	doing := doc.KanbanSections[1]
	done := doc.KanbanSections[2]

	taskAID := todo.TaskIDs[0]
	taskBID := todo.TaskIDs[1]
	subtaskA1ID := doc.Blocks[3].List.TaskItems[0].Children[0].ID

	// 1. Move Task A (with subtask, sub-bullet, fenced code block) from Todo ('-') to Doing ('*') at index 1
	res, err := Apply(raw, doc, MoveKanbanTaskOp{
		TaskBlockID:          taskAID,
		TargetHeadingBlockID: doing.HeadingBlockID,
		TargetIndex:          1,
	})
	if err != nil {
		t.Fatalf("MoveKanbanTaskOp Todo->Doing err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, res)

	out := string(res.NewBytes)
	// Leading marker adjusted to '*' while nested sub-bullets stay '-'
	wantMoved := "* [ ] Task A\n  - [ ] Subtask A1\n  - Plain sub-bullet under Task A\n  ```go\n  fmt.Println(\"inside task A\")\n  ```\n"
	if !strings.Contains(out, "* [ ] Task C with asterisk\n"+wantMoved+"* [X] Task D uppercase X") {
		t.Fatalf("moved task placement or marker adjustment failed:\n%s", out)
	}
	// HeaderNotes & FooterNotes preserved
	for _, preserved := range []string{
		"Header note before tasks.",
		"Footer note paragraph after tasks.",
		"> Footer blockquote after tasks.",
		"Column intro note.",
		"### Subheading inside Doing",
		"Subheading note stays in FooterNoteIDs because level 3 > 2.",
		"## Outside Slide",
		"Should not be part of Done.",
	} {
		if !strings.Contains(out, preserved) {
			t.Fatalf("lost note %q after Kanban move", preserved)
		}
	}

	// 2. Move Task B from Todo into empty Done column (has HeaderNote "No tasks yet in Done." before "---")
	doc2 := scanMust(t, res.NewBytes)
	resDone, err := Apply(res.NewBytes, doc2, MoveKanbanTaskOp{
		TaskBlockID:          taskBID,
		TargetHeadingBlockID: done.HeadingBlockID,
		TargetIndex:          0,
	})
	if err != nil {
		t.Fatalf("MoveKanbanTaskOp -> empty Done err: %v", err)
	}
	assertOnlyTouchedChanged(t, res.NewBytes, resDone)
	outDone := string(resDone.NewBytes)
	if !strings.Contains(outDone, "No tasks yet in Done.\n\n- [x] Task B\n\n---") {
		t.Fatalf("empty target column insert failed:\n%s", outDone)
	}

	// 3. Same-section move: Todo [Task A, Task B] -> move Task A to TargetIndex=2 (after Task B)
	resSame, err := Apply(raw, doc, MoveKanbanTaskOp{
		TaskBlockID:          taskAID,
		TargetHeadingBlockID: todo.HeadingBlockID,
		TargetIndex:          2,
	})
	if err != nil {
		t.Fatalf("same-section move err: %v", err)
	}
	assertOnlyTouchedChanged(t, raw, resSame)
	docSame := scanMust(t, resSame.NewBytes)
	if docSame.KanbanSections[0].TaskIDs[0] == taskAID {
		t.Fatalf("expected Task B to be first after moving Task A to end")
	}

	// Same-section no-op at srcTaskIdx and srcTaskIdx+1
	for _, idx := range []int{0, 1} {
		resNoop, err := Apply(raw, doc, MoveKanbanTaskOp{
			TaskBlockID:          taskAID,
			TargetHeadingBlockID: todo.HeadingBlockID,
			TargetIndex:          idx,
		})
		if err != nil || len(resNoop.Touched) != 0 {
			t.Fatalf("expected no-op for same-section idx=%d, err=%v touched=%+v", idx, err, resNoop.Touched)
		}
	}

	// 4. Error checks
	if _, err := Apply(raw, doc, MoveKanbanTaskOp{
		TaskBlockID:          subtaskA1ID,
		TargetHeadingBlockID: doing.HeadingBlockID,
		TargetIndex:          0,
	}); !errors.Is(err, ErrInvalidBlockKind) {
		t.Fatalf("expected ErrInvalidBlockKind for nested subtask, got %v", err)
	}

	if _, err := Apply(raw, doc, MoveKanbanTaskOp{
		TaskBlockID:          taskAID,
		TargetHeadingBlockID: doing.HeadingBlockID,
		TargetIndex:          99,
	}); !errors.Is(err, ErrInvalidTargetIndex) {
		t.Fatalf("expected ErrInvalidTargetIndex for out-of-range index, got %v", err)
	}

	if _, err := Apply(raw, doc, MoveKanbanTaskOp{
		TaskBlockID:          taskAID,
		TargetHeadingBlockID: todo.HeaderNoteIDs[0], // paragraph, not heading
		TargetIndex:          0,
	}); !errors.Is(err, ErrInvalidBlockKind) {
		t.Fatalf("expected ErrInvalidBlockKind for non-heading target, got %v", err)
	}

	if _, err := Apply(raw, doc, MoveKanbanTaskOp{
		TaskBlockID:          "task_item:missing#0",
		TargetHeadingBlockID: doing.HeadingBlockID,
		TargetIndex:          0,
	}); !errors.Is(err, ErrBlockNotFound) {
		t.Fatalf("expected ErrBlockNotFound, got %v", err)
	}

	// 5. Heading with FooterNote and NO existing tasks (synthesize/empty column test)
	noTaskTarget := []byte("## Todo\n\n- [ ] Move me\n\n## Backlog\n\nBacklog footer note.\n")
	docNoTaskTarget := scanMust(t, noTaskTarget)
	resBacklog, err := Apply(noTaskTarget, docNoTaskTarget, MoveKanbanTaskOp{
		TaskBlockID:          docNoTaskTarget.KanbanSections[0].TaskIDs[0],
		TargetHeadingBlockID: docNoTaskTarget.Blocks[2].ID, // ## Backlog
		TargetIndex:          0,
	})
	if err != nil {
		t.Fatalf("move to heading without tasks err: %v", err)
	}
	assertOnlyTouchedChanged(t, noTaskTarget, resBacklog)
	if !strings.Contains(string(resBacklog.NewBytes), "- [ ] Move me") {
		t.Fatalf("task missing in target heading without existing tasks: %s", string(resBacklog.NewBytes))
	}

	// 6. EOF without trailing newline: move first task to end
	eofNoNL := []byte("## Todo\n\n- [ ] First\n- [ ] Second")
	docEOF := scanMust(t, eofNoNL)
	resEOF, err := Apply(eofNoNL, docEOF, MoveKanbanTaskOp{
		TaskBlockID:          docEOF.KanbanSections[0].TaskIDs[0],
		TargetHeadingBlockID: docEOF.KanbanSections[0].HeadingBlockID,
		TargetIndex:          2,
	})
	if err != nil {
		t.Fatalf("move to EOF without trailing NL err: %v", err)
	}
	assertOnlyTouchedChanged(t, eofNoNL, resEOF)
	if string(resEOF.NewBytes) != "## Todo\n\n- [ ] Second\n- [ ] First" {
		t.Fatalf("unexpected EOF move result: %q", string(resEOF.NewBytes))
	}
}

type customUnsupportedOp struct{}

func (customUnsupportedOp) opKind() string { return "custom_unsupported" }

func TestUnsupportedOpAndLargeFullDocMyersDiff(t *testing.T) {
	raw := []byte("# Title\n")
	doc := scanMust(t, raw)
	if _, err := Apply(raw, doc, customUnsupportedOp{}); !errors.Is(err, ErrUnsupportedOp) {
		t.Fatalf("expected ErrUnsupportedOp, got %v", err)
	}

	// >600 lines changed in middle to exercise myersMatches path (>250,000 cell DP threshold)
	var origSB, newSB strings.Builder
	for i := 0; i < 650; i++ {
		fmt.Fprintf(&origSB, "line %d original\r\n", i)
		if i%2 == 0 {
			fmt.Fprintf(&newSB, "line %d original\n", i)
		} else {
			fmt.Fprintf(&newSB, "line %d modified\n", i)
		}
	}
	largeRaw := []byte(origSB.String())
	largeDoc := scanMust(t, largeRaw)
	res, err := Apply(largeRaw, largeDoc, ReplaceFullDocumentOp{RawMarkdown: newSB.String()})
	if err != nil {
		t.Fatalf("large ReplaceFullDocumentOp err: %v", err)
	}
	assertOnlyTouchedChanged(t, largeRaw, res)
	if strings.Contains(string(res.NewBytes), "\nline 1 modified\r\n") == false {
		t.Fatalf("expected CRLF normalized modified line in large doc")
	}
}
