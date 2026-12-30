package mdpatch

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/antigravity/mdui/internal/mdscan"
)

func slideBodyStart(raw []byte, doc *mdscan.ParsedDocument) int {
	if doc != nil && doc.Frontmatter != nil {
		if r, ok := doc.RangeIndex[doc.Frontmatter.ID]; ok {
			return r.End
		}
	}
	if (doc != nil && doc.Style.HasUTF8BOM) || (len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF) {
		return 3
	}
	return 0
}

// trimOuterBlankLines strips leading blank lines and trailing blank lines /
// trailing single line ending while preserving internal bytes and indentation.
func trimOuterBlankLines(b []byte) []byte {
	lines := splitPhysicalLines(b)
	start := 0
	for start < len(lines) && len(bytes.TrimSpace([]byte(lines[start].content))) == 0 {
		start++
	}
	end := len(lines)
	for end > start && len(bytes.TrimSpace([]byte(lines[end-1].content))) == 0 {
		end--
	}
	if start >= end {
		return nil
	}
	firstOff := lines[start].start
	lastLine := lines[end-1]
	lastOff := lastLine.end - len(lastLine.eol)
	if lastOff <= firstOff {
		return nil
	}
	return copyBytes(b[firstOff:lastOff])
}

func firstNonBlankOffset(b []byte, from, limit int) int {
	if from < 0 {
		from = 0
	}
	if limit > len(b) {
		limit = len(b)
	}
	if from >= limit {
		return limit
	}
	lines := splitPhysicalLines(b[from:limit])
	for _, ln := range lines {
		if len(bytes.TrimSpace([]byte(ln.content))) > 0 {
			return from + ln.start
		}
	}
	return limit
}

func trimmedEndOffset(b []byte, from, limit int) int {
	if from >= limit {
		return from
	}
	lines := splitPhysicalLines(b[from:limit])
	end := len(lines)
	for end > 0 && len(bytes.TrimSpace([]byte(lines[end-1].content))) == 0 {
		end--
	}
	if end == 0 {
		return from
	}
	last := lines[end-1]
	return from + last.end - len(last.eol)
}

func applyReorderSlides(raw []byte, doc *mdscan.ParsedDocument, op ReorderSlidesOp) (PatchResult, error) {
	if doc == nil {
		return PatchResult{}, ErrBlockNotFound
	}
	n := len(doc.Slides)
	if len(op.SlideOrder) != n {
		return PatchResult{}, fmt.Errorf("%w: slideOrder length %d does not match %d slides", ErrInvalidTargetIndex, len(op.SlideOrder), n)
	}

	seen := make([]bool, n)
	identity := true
	for i, idx := range op.SlideOrder {
		if idx < 0 || idx >= n || seen[idx] {
			return PatchResult{}, fmt.Errorf("%w: invalid slideOrder permutation", ErrInvalidTargetIndex)
		}
		seen[idx] = true
		if idx != i {
			identity = false
		}
	}
	if n <= 1 || identity {
		return noopResult(raw), nil
	}

	bodyStart := slideBodyStart(raw, doc)
	le := lineEndingForDoc(doc)

	trimmedSlides := make([][]byte, n)
	for i := 0; i < n; i++ {
		sStart := bodyStart
		if i > 0 {
			r, ok := doc.RangeIndex[doc.Slides[i].BreakBeforeID]
			if !ok {
				return PatchResult{}, fmt.Errorf("%w: missing break before slide %d", ErrBlockNotFound, i)
			}
			sStart = r.End
		}
		sEnd := len(raw)
		if i < n-1 {
			r, ok := doc.RangeIndex[doc.Slides[i].BreakAfterID]
			if !ok {
				return PatchResult{}, fmt.Errorf("%w: missing break after slide %d", ErrBlockNotFound, i)
			}
			sEnd = r.Start
		}
		trimmedSlides[i] = trimOuterBlankLines(raw[sStart:sEnd])
	}

	firstContent := firstNonBlankOffset(raw, bodyStart, len(raw))
	leadingGap := raw[bodyStart:firstContent]

	var buf bytes.Buffer
	for pos, origIdx := range op.SlideOrder {
		sSlice := trimmedSlides[origIdx]
		if pos == 0 {
			buf.Write(leadingGap)
			buf.Write(sSlice)
			continue
		}

		prevSlice := trimmedSlides[op.SlideOrder[pos-1]]
		if len(prevSlice) > 0 {
			buf.WriteString(le)
			buf.WriteString(le)
		} else if pos > 1 || len(leadingGap) > 0 {
			// Previous break already wrote one le, or leadingGap ended with le;
			// ensure blank line separation between consecutive "---" breaks.
			if buf.Len() > 0 && buf.Bytes()[buf.Len()-1] == '\n' {
				buf.WriteString(le)
			} else {
				buf.WriteString(le)
				buf.WriteString(le)
			}
		}

		buf.WriteString("---")
		if len(sSlice) > 0 {
			buf.WriteString(le)
			buf.WriteString(le)
			buf.Write(sSlice)
		} else {
			buf.WriteString(le)
		}
	}

	out := buf.Bytes()
	if doc.Frontmatter == nil && startsWithFrontmatterFence(out) {
		out = append([]byte(le), out...)
	}
	if doc.Style.TrailingNewline {
		if len(out) == 0 || out[len(out)-1] != '\n' {
			out = append(out, le...)
		}
	} else {
		out = trimTrailingLineEnding(out)
	}

	return splice(raw, []byteEdit{{
		Start:       bodyStart,
		End:         len(raw),
		Replacement: out,
	}})
}

func applyInsertSlide(raw []byte, doc *mdscan.ParsedDocument, op InsertSlideOp) (PatchResult, error) {
	if doc == nil {
		return PatchResult{}, ErrBlockNotFound
	}
	n := len(doc.Slides)
	if n == 0 {
		if op.AfterSlideIndex != -1 && op.AfterSlideIndex != 0 {
			return PatchResult{}, fmt.Errorf("%w: afterSlideIndex %d out of range for empty document", ErrInvalidTargetIndex, op.AfterSlideIndex)
		}
	} else if op.AfterSlideIndex < -1 || op.AfterSlideIndex > n-1 {
		return PatchResult{}, fmt.Errorf("%w: afterSlideIndex %d out of range [-1,%d]", ErrInvalidTargetIndex, op.AfterSlideIndex, n-1)
	}

	le := lineEndingForDoc(doc)
	content := op.ContentMarkdown
	if strings.TrimSpace(content) == "" {
		content = "# Slide mới"
	}
	normContent := trimOuterBlankLines([]byte(normalizeToLineEnding(content, le)))
	bodyStart := slideBodyStart(raw, doc)

	if n == 0 {
		var buf bytes.Buffer
		if len(raw) > bodyStart && raw[len(raw)-1] != '\n' {
			buf.WriteString(le)
		}
		buf.Write(normContent)
		if doc.Style.TrailingNewline {
			buf.WriteString(le)
		}
		return splice(raw, []byteEdit{{
			Start:       len(raw),
			End:         len(raw),
			Replacement: buf.Bytes(),
		}})
	}

	if op.AfterSlideIndex == -1 {
		s0End := len(raw)
		if n > 1 {
			r, ok := doc.RangeIndex[doc.Slides[0].BreakAfterID]
			if !ok {
				return PatchResult{}, fmt.Errorf("%w: missing break after slide 0", ErrBlockNotFound)
			}
			s0End = r.Start
		}
		insPos := firstNonBlankOffset(raw, bodyStart, s0End)
		var buf bytes.Buffer
		buf.Write(normContent)
		buf.WriteString(le)
		buf.WriteString(le)
		buf.WriteString("---")
		buf.WriteString(le)
		buf.WriteString(le)
		return splice(raw, []byteEdit{{
			Start:       insPos,
			End:         insPos,
			Replacement: buf.Bytes(),
		}})
	}

	if op.AfterSlideIndex < n-1 {
		sepRange, ok := doc.RangeIndex[doc.Slides[op.AfterSlideIndex].BreakAfterID]
		if !ok {
			return PatchResult{}, fmt.Errorf("%w: missing break after slide %d", ErrBlockNotFound, op.AfterSlideIndex)
		}
		sStart := bodyStart
		if op.AfterSlideIndex > 0 {
			br, ok := doc.RangeIndex[doc.Slides[op.AfterSlideIndex].BreakBeforeID]
			if !ok {
				return PatchResult{}, fmt.Errorf("%w: missing break before slide %d", ErrBlockNotFound, op.AfterSlideIndex)
			}
			sStart = br.End
		}
		trimmedEnd := trimmedEndOffset(raw, sStart, sepRange.Start)
		var buf bytes.Buffer
		if trimmedEnd > bodyStart {
			if raw[trimmedEnd-1] != '\n' {
				buf.WriteString(le)
			}
			if !endsWithBlankLine(raw[:trimmedEnd]) {
				buf.WriteString(le)
			}
		}
		buf.WriteString("---")
		buf.WriteString(le)
		buf.WriteString(le)
		buf.Write(normContent)
		buf.WriteString(le)
		buf.WriteString(le)
		return splice(raw, []byteEdit{{
			Start:       trimmedEnd,
			End:         sepRange.Start,
			Replacement: buf.Bytes(),
		}})
	}

	// AfterSlideIndex == n-1
	sStart := bodyStart
	if n > 1 {
		br, ok := doc.RangeIndex[doc.Slides[n-1].BreakBeforeID]
		if !ok {
			return PatchResult{}, fmt.Errorf("%w: missing break before last slide", ErrBlockNotFound)
		}
		sStart = br.End
	}
	trimmedEnd := trimmedEndOffset(raw, sStart, len(raw))
	var buf bytes.Buffer
	if trimmedEnd > bodyStart {
		if raw[trimmedEnd-1] != '\n' {
			buf.WriteString(le)
		}
		if !endsWithBlankLine(raw[:trimmedEnd]) {
			buf.WriteString(le)
		}
	}
	buf.WriteString("---")
	buf.WriteString(le)
	buf.WriteString(le)
	buf.Write(normContent)
	if doc.Style.TrailingNewline {
		buf.WriteString(le)
	}
	return splice(raw, []byteEdit{{
		Start:       trimmedEnd,
		End:         len(raw),
		Replacement: buf.Bytes(),
	}})
}

func applyDeleteSlide(raw []byte, doc *mdscan.ParsedDocument, op DeleteSlideOp) (PatchResult, error) {
	if doc == nil {
		return PatchResult{}, ErrBlockNotFound
	}
	n := len(doc.Slides)
	if n <= 1 {
		return PatchResult{}, ErrCannotDeleteLastSlide
	}
	if op.SlideIndex < 0 || op.SlideIndex >= n {
		return PatchResult{}, fmt.Errorf("%w: slideIndex %d out of range [0,%d)", ErrInvalidTargetIndex, op.SlideIndex, n)
	}

	bodyStart := slideBodyStart(raw, doc)
	le := lineEndingForDoc(doc)

	if op.SlideIndex == 0 {
		sep0, ok := doc.RangeIndex[doc.Slides[0].BreakAfterID]
		if !ok {
			return PatchResult{}, fmt.Errorf("%w: missing break after slide 0", ErrBlockNotFound)
		}
		s0Start := firstNonBlankOffset(raw, bodyStart, sep0.Start)
		if s0Start == sep0.Start {
			s0Start = bodyStart
		}
		nextLimit := len(raw)
		if n > 2 {
			sep1, ok := doc.RangeIndex[doc.Slides[1].BreakAfterID]
			if !ok {
				return PatchResult{}, fmt.Errorf("%w: missing break after slide 1", ErrBlockNotFound)
			}
			nextLimit = sep1.Start
		}
		nextStart := firstNonBlankOffset(raw, sep0.End, nextLimit)
		if nextStart == nextLimit && nextLimit == len(raw) && s0Start == bodyStart {
			nextStart = len(raw)
		}
		var rep []byte
		if doc.Frontmatter == nil && s0Start == bodyStart && nextStart < len(raw) && startsWithFrontmatterFence(raw[nextStart:]) {
			rep = []byte(le)
		}
		return splice(raw, []byteEdit{{
			Start:       s0Start,
			End:         nextStart,
			Replacement: rep,
		}})
	}

	if op.SlideIndex < n-1 {
		sepBefore, ok := doc.RangeIndex[doc.Slides[op.SlideIndex].BreakBeforeID]
		if !ok {
			return PatchResult{}, fmt.Errorf("%w: missing break before slide %d", ErrBlockNotFound, op.SlideIndex)
		}
		sepAfter, ok := doc.RangeIndex[doc.Slides[op.SlideIndex].BreakAfterID]
		if !ok {
			return PatchResult{}, fmt.Errorf("%w: missing break after slide %d", ErrBlockNotFound, op.SlideIndex)
		}
		return splice(raw, []byteEdit{{
			Start:       sepBefore.Start,
			End:         sepAfter.Start,
			Replacement: nil,
		}})
	}

	// op.SlideIndex == n-1
	sepBefore, ok := doc.RangeIndex[doc.Slides[n-1].BreakBeforeID]
	if !ok {
		return PatchResult{}, fmt.Errorf("%w: missing break before last slide", ErrBlockNotFound)
	}
	prevStart := bodyStart
	if n > 2 {
		prevBr, ok := doc.RangeIndex[doc.Slides[n-2].BreakBeforeID]
		if !ok {
			return PatchResult{}, fmt.Errorf("%w: missing break before slide %d", ErrBlockNotFound, n-2)
		}
		prevStart = prevBr.End
	}
	trimmedPrevEnd := trimmedEndOffset(raw, prevStart, sepBefore.Start)
	var rep []byte
	if doc.Style.TrailingNewline && trimmedPrevEnd > bodyStart {
		rep = []byte(le)
	}
	return splice(raw, []byteEdit{{
		Start:       trimmedPrevEnd,
		End:         len(raw),
		Replacement: rep,
	}})
}

func startsWithFrontmatterFence(b []byte) bool {
	if len(b) < 3 {
		return false
	}
	end := len(b)
	for i := 0; i < len(b); i++ {
		if b[i] == '\n' {
			end = i
			break
		}
	}
	line := bytes.TrimSuffix(b[:end], []byte("\r"))
	line = bytes.TrimRight(line, " \t")
	return bytes.Equal(line, []byte("---"))
}
