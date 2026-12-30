package mdpatch

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"github.com/antigravity/mdui/internal/mdscan"
)

type byteEdit struct {
	Start       int
	End         int
	Replacement []byte
}

// Apply executes a structural MutationOp against raw Markdown bytes and its
// corresponding ParsedDocument, returning a copy of the patched bytes and the
// touched byte ranges on raw. It never mutates the caller's raw slice.
func Apply(raw []byte, doc *mdscan.ParsedDocument, op MutationOp) (PatchResult, error) {
	if op == nil {
		return PatchResult{}, ErrUnsupportedOp
	}

	switch o := op.(type) {
	case ReplaceFullDocumentOp:
		return applyReplaceFullDocument(raw, doc, o)
	case ReplaceBlockMarkdownOp:
		return applyReplaceBlockMarkdown(raw, doc, o)
	case PatchFrontmatterOp:
		return applyPatchFrontmatter(raw, doc, o)
	case PatchTableOp:
		return applyPatchTable(raw, doc, o)
	case ToggleTaskOp:
		return applyToggleTask(raw, doc, o)
	case MoveKanbanTaskOp:
		return applyMoveKanbanTask(raw, doc, o)
	case AddKanbanTaskOp:
		return applyAddKanbanTask(raw, doc, o)
	case AddKanbanColumnOp:
		return applyAddKanbanColumn(raw, doc, o)
	case PatchStructuredSectionOp:
		return applyPatchStructuredSection(raw, doc, o)
	case ReorderSlidesOp:
		return applyReorderSlides(raw, doc, o)
	case InsertSlideOp:
		return applyInsertSlide(raw, doc, o)
	case DeleteSlideOp:
		return applyDeleteSlide(raw, doc, o)
	case PatchAlertTypeOp:
		return applyPatchAlertType(raw, doc, o)
	case AppendMarkdownSnippetOp:
		return applyAppendMarkdownSnippet(raw, doc, o)
	default:
		return PatchResult{}, fmt.Errorf("%w: %T", ErrUnsupportedOp, op)
	}
}

func copyBytes(b []byte) []byte {
	if b == nil {
		return []byte{}
	}
	out := make([]byte, len(b))
	copy(out, b)
	return out
}

func noopResult(raw []byte) PatchResult {
	return PatchResult{
		NewBytes: copyBytes(raw),
		Touched:  nil,
	}
}

func lineEndingForDoc(doc *mdscan.ParsedDocument) string {
	if doc != nil && doc.Style.LineEnding == "\r\n" {
		return "\r\n"
	}
	return "\n"
}

func normalizeToLineEnding(s string, le string) string {
	norm := strings.ReplaceAll(s, "\r\n", "\n")
	if le == "\r\n" {
		return strings.ReplaceAll(norm, "\n", "\r\n")
	}
	return norm
}

func normalizeToLF(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	return strings.ReplaceAll(s, "\r\n", "\n")
}

// splice applies sorted, non-overlapping byteEdits to raw without mutating raw.
// Edits that are exact no-ops (bytes.Equal(raw[Start:End], Replacement)) are skipped.
func splice(raw []byte, edits []byteEdit) (PatchResult, error) {
	if len(edits) == 0 {
		return noopResult(raw), nil
	}

	sorted := make([]byteEdit, len(edits))
	copy(sorted, edits)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Start != sorted[j].Start {
			return sorted[i].Start < sorted[j].Start
		}
		return sorted[i].End < sorted[j].End
	})

	for i, e := range sorted {
		if e.Start < 0 || e.End < e.Start || e.End > len(raw) {
			return PatchResult{}, fmt.Errorf("%w: out of bounds [%d,%d) for len %d", ErrOverlappingEdits, e.Start, e.End, len(raw))
		}
		if i > 0 {
			prev := sorted[i-1]
			if e.Start < prev.End {
				return PatchResult{}, fmt.Errorf("%w: [%d,%d) overlaps [%d,%d)", ErrOverlappingEdits, prev.Start, prev.End, e.Start, e.End)
			}
			if e.Start == prev.Start && e.End == prev.End && e.Start == e.End {
				return PatchResult{}, fmt.Errorf("%w: duplicate zero-length insertion at %d", ErrOverlappingEdits, e.Start)
			}
		}
	}

	effective := make([]byteEdit, 0, len(sorted))
	totalDelta := 0
	for _, e := range sorted {
		if bytes.Equal(raw[e.Start:e.End], e.Replacement) {
			continue
		}
		effective = append(effective, e)
		totalDelta += len(e.Replacement) - (e.End - e.Start)
	}

	if len(effective) == 0 {
		return noopResult(raw), nil
	}

	newLen := len(raw) + totalDelta
	out := make([]byte, 0, newLen)
	touched := make([]mdscan.ByteRange, 0, len(effective))

	cursor := 0
	for _, e := range effective {
		if e.Start > cursor {
			out = append(out, raw[cursor:e.Start]...)
		}
		out = append(out, e.Replacement...)
		touched = append(touched, mdscan.ByteRange{Start: e.Start, End: e.End})
		cursor = e.End
	}
	if cursor < len(raw) {
		out = append(out, raw[cursor:]...)
	}

	return PatchResult{
		NewBytes: out,
		Touched:  touched,
	}, nil
}

func applyReplaceBlockMarkdown(raw []byte, doc *mdscan.ParsedDocument, op ReplaceBlockMarkdownOp) (PatchResult, error) {
	if doc == nil || op.BlockID == "" {
		return PatchResult{}, ErrBlockNotFound
	}
	r, ok := doc.RangeIndex[op.BlockID]
	if !ok {
		return PatchResult{}, fmt.Errorf("%w: %s", ErrBlockNotFound, op.BlockID)
	}
	if r.Start < 0 || r.End < r.Start || r.End > len(raw) {
		return PatchResult{}, fmt.Errorf("%w: invalid range for %s", ErrOverlappingEdits, op.BlockID)
	}

	le := lineEndingForDoc(doc)
	orig := raw[r.Start:r.End]
	norm := normalizeToLineEnding(op.RawMarkdown, le)

	// Preserve block's trailing line ending if original ended with a newline and
	// non-empty replacement omitted it so adjacent blocks never fuse together.
	if len(norm) > 0 && !strings.HasSuffix(norm, "\n") && len(orig) > 0 && orig[len(orig)-1] == '\n' {
		norm += le
	}

	rep := []byte(norm)
	if bytes.Equal(orig, rep) {
		return noopResult(raw), nil
	}

	return splice(raw, []byteEdit{{
		Start:       r.Start,
		End:         r.End,
		Replacement: rep,
	}})
}

type physLine struct {
	start   int
	end     int
	content string
	eol     string
}

func splitPhysicalLines(b []byte) []physLine {
	if len(b) == 0 {
		return nil
	}
	lines := make([]physLine, 0, len(b)/32+1)
	start := 0
	for i := 0; i < len(b); i++ {
		if b[i] == '\r' && i+1 < len(b) && b[i+1] == '\n' {
			lines = append(lines, physLine{
				start:   start,
				end:     i + 2,
				content: string(b[start:i]),
				eol:     "\r\n",
			})
			i++
			start = i + 1
		} else if b[i] == '\n' {
			lines = append(lines, physLine{
				start:   start,
				end:     i + 1,
				content: string(b[start:i]),
				eol:     "\n",
			})
			start = i + 1
		}
	}
	if start < len(b) {
		lines = append(lines, physLine{
			start:   start,
			end:     len(b),
			content: string(b[start:]),
			eol:     "",
		})
	}
	return lines
}

type lineMatch struct {
	ri int
	ni int
}

func applyReplaceFullDocument(raw []byte, doc *mdscan.ParsedDocument, op ReplaceFullDocumentOp) (PatchResult, error) {
	if op.RawMarkdown == string(raw) {
		return noopResult(raw), nil
	}

	le := lineEndingForDoc(doc)
	rawLines := splitPhysicalLines(raw)
	normNew := normalizeToLF(op.RawMarkdown)
	newLines := splitPhysicalLines([]byte(normNew))

	m := len(rawLines)
	n := len(newLines)

	// Fast check: identical content and trailing newline presence.
	if m == n {
		allEqual := true
		for i := 0; i < m; i++ {
			if rawLines[i].content != newLines[i].content {
				allEqual = false
				break
			}
		}
		if allEqual {
			if m == 0 {
				return noopResult(raw), nil
			}
			rawTrailing := rawLines[m-1].eol != ""
			newTrailing := newLines[n-1].eol != ""
			if rawTrailing == newTrailing {
				return noopResult(raw), nil
			}
		}
	}

	matches := diffLineMatches(rawLines, newLines)

	var edits []byteEdit
	prevRI := 0
	prevNI := 0

	// Append sentinel (m, n) to process trailing gap uniformly.
	sentMatches := append(matches, lineMatch{ri: m, ni: n})

	for _, match := range sentMatches {
		ri := match.ri
		ni := match.ni

		if prevRI < ri || prevNI < ni {
			editStart := len(raw)
			if prevRI < m {
				editStart = rawLines[prevRI].start
			}
			editEnd := len(raw)
			if ri < m {
				editEnd = rawLines[ri].start
			}

			var repBuf bytes.Buffer
			// If inserting strictly at EOF after a line without trailing EOL, emit LE first.
			if prevRI == m && m > 0 && rawLines[m-1].eol == "" && prevNI < ni {
				repBuf.WriteString(le)
			}

			for j := prevNI; j < ni; j++ {
				repBuf.WriteString(newLines[j].content)
				if j < n-1 || newLines[j].eol != "" {
					repBuf.WriteString(le)
				}
			}

			// If lines at EOF were deleted (prevNI == ni) so the previous matched raw line
			// becomes the new last line without a trailing newline, strip its trailing EOL
			// as part of this deletion edit.
			if prevNI == ni && ni == n && n > 0 && newLines[n-1].eol == "" && prevRI > 0 && prevRI < m {
				lastMatched := rawLines[prevRI-1]
				if lastMatched.eol != "" && editStart == lastMatched.end {
					editStart -= len(lastMatched.eol)
				}
			}

			edits = append(edits, byteEdit{
				Start:       editStart,
				End:         editEnd,
				Replacement: repBuf.Bytes(),
			})
		}

		// Handle trailing EOL mismatch on the very last line when both m-1 and n-1 matched.
		if ri == m-1 && ni == n-1 && m > 0 && n > 0 {
			rawEOL := rawLines[ri].eol
			newEOL := newLines[ni].eol
			if rawEOL == "" && newEOL != "" {
				edits = append(edits, byteEdit{
					Start:       len(raw),
					End:         len(raw),
					Replacement: []byte(le),
				})
			} else if rawEOL != "" && newEOL == "" {
				edits = append(edits, byteEdit{
					Start:       rawLines[ri].end - len(rawEOL),
					End:         rawLines[ri].end,
					Replacement: nil,
				})
			}
		}

		prevRI = ri + 1
		prevNI = ni + 1
	}

	return splice(raw, edits)
}

func diffLineMatches(rawLines, newLines []physLine) []lineMatch {
	m := len(rawLines)
	n := len(newLines)

	// 1. Common prefix
	prefix := 0
	for prefix < m && prefix < n && rawLines[prefix].content == newLines[prefix].content {
		prefix++
	}

	// 2. Common suffix
	suffix := 0
	for prefix+suffix < m && prefix+suffix < n &&
		rawLines[m-1-suffix].content == newLines[n-1-suffix].content {
		suffix++
	}

	matches := make([]lineMatch, 0, prefix+suffix+16)
	for i := 0; i < prefix; i++ {
		matches = append(matches, lineMatch{ri: i, ni: i})
	}

	midM := m - prefix - suffix
	midN := n - prefix - suffix
	if midM > 0 && midN > 0 {
		var midMatches []lineMatch
		if int64(midM)*int64(midN) <= 250000 {
			midMatches = lcsMatches(rawLines[prefix:m-suffix], newLines[prefix:n-suffix], prefix, prefix)
		} else {
			midMatches = myersMatches(rawLines[prefix:m-suffix], newLines[prefix:n-suffix], prefix, prefix, 1024)
		}
		matches = append(matches, midMatches...)
	}

	for s := 0; s < suffix; s++ {
		matches = append(matches, lineMatch{
			ri: m - suffix + s,
			ni: n - suffix + s,
		})
	}

	return matches
}

func lcsMatches(a, b []physLine, aOff, bOff int) []lineMatch {
	m := len(a)
	n := len(b)
	dp := make([]int, (m+1)*(n+1))
	stride := n + 1

	for i := m - 1; i >= 0; i-- {
		row := i * stride
		nextRow := (i + 1) * stride
		for j := n - 1; j >= 0; j-- {
			if a[i].content == b[j].content {
				dp[row+j] = dp[nextRow+j+1] + 1
			} else if dp[nextRow+j] >= dp[row+j+1] {
				dp[row+j] = dp[nextRow+j]
			} else {
				dp[row+j] = dp[row+j+1]
			}
		}
	}

	out := make([]lineMatch, 0, dp[0])
	i, j := 0, 0
	for i < m && j < n {
		if a[i].content == b[j].content {
			out = append(out, lineMatch{ri: aOff + i, ni: bOff + j})
			i++
			j++
		} else if dp[(i+1)*stride+j] >= dp[i*stride+j+1] {
			i++
		} else {
			j++
		}
	}
	return out
}

func myersMatches(a, b []physLine, aOff, bOff, maxD int) []lineMatch {
	m := len(a)
	n := len(b)
	maxSteps := m + n
	if maxSteps > maxD {
		maxSteps = maxD
	}
	offset := maxSteps
	v := make([]int, 2*maxSteps+1)
	trace := make([][]int, 0, 64)

	foundD := -1
	for d := 0; d <= maxSteps; d++ {
		snap := make([]int, len(v))
		copy(snap, v)
		trace = append(trace, snap)

		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < m && y < n && a[x].content == b[y].content {
				x++
				y++
			}
			v[offset+k] = x
			if x >= m && y >= n {
				foundD = d
				break
			}
		}
		if foundD >= 0 {
			break
		}
	}

	if foundD < 0 {
		return nil
	}

	var rev []lineMatch
	x, y := m, n
	for d := foundD; d > 0; d-- {
		prevV := trace[d]
		k := x - y
		var prevK int
		if k == -d || (k != d && prevV[offset+k-1] < prevV[offset+k+1]) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := prevV[offset+prevK]
		prevY := prevX - prevK

		for x > prevX && y > prevY {
			x--
			y--
			rev = append(rev, lineMatch{ri: aOff + x, ni: bOff + y})
		}
		x = prevX
		y = prevY
	}
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, lineMatch{ri: aOff + x, ni: bOff + y})
	}

	for l, r := 0, len(rev)-1; l < r; l, r = l+1, r-1 {
		rev[l], rev[r] = rev[r], rev[l]
	}
	return rev
}
