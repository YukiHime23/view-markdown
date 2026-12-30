package mdscan

import "sort"

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

type lineIndex struct {
	raw        []byte
	lineStarts []int
	numLines   int
}

func detectBaseStyleAndLines(raw []byte) (FileStyle, *lineIndex) {
	hasBOM := len(raw) >= 3 && raw[0] == utf8BOM[0] && raw[1] == utf8BOM[1] && raw[2] == utf8BOM[2]

	estLines := len(raw)/40 + 2
	if estLines < 16 {
		estLines = 16
	}
	lineStarts := make([]int, 1, estLines)
	lineStarts[0] = 0

	var lfCount, crlfCount int
	for i := 0; i < len(raw); i++ {
		b := raw[i]
		if b == '\r' && i+1 < len(raw) && raw[i+1] == '\n' {
			crlfCount++
			i++
			lineStarts = append(lineStarts, i+1)
		} else if b == '\n' {
			lfCount++
			lineStarts = append(lineStarts, i+1)
		}
	}

	lineEnding := "\n"
	if crlfCount > lfCount {
		lineEnding = "\r\n"
	}

	trailingNL := len(raw) > 0 && raw[len(raw)-1] == '\n'
	numLines := len(lineStarts)
	if trailingNL && numLines > 0 {
		numLines--
	}

	style := FileStyle{
		HasUTF8BOM:         hasBOM,
		LineEnding:         lineEnding,
		LFCount:            lfCount,
		CRLFCount:          crlfCount,
		MixedLineEndings:   lfCount > 0 && crlfCount > 0,
		PreferredListMark:  '-',
		PreferredFenceChar: '`',
		TrailingNewline:    trailingNL,
	}

	idx := &lineIndex{
		raw:        raw,
		lineStarts: lineStarts,
		numLines:   numLines,
	}
	return style, idx
}

// lineOf returns the 0-based line index containing byte offset pos.
func (li *lineIndex) lineOf(pos int) int {
	if li.numLines <= 0 {
		return 0
	}
	if pos <= 0 {
		return 0
	}
	if pos >= len(li.raw) {
		return li.numLines - 1
	}
	i := sort.Search(li.numLines, func(i int) bool {
		return li.lineStarts[i] > pos
	})
	if i <= 0 {
		return 0
	}
	return i - 1
}

// lineStart returns the inclusive start byte offset of 0-based line idx.
func (li *lineIndex) lineStart(lineIdx int) int {
	if lineIdx <= 0 {
		return 0
	}
	if lineIdx >= li.numLines {
		return len(li.raw)
	}
	return li.lineStarts[lineIdx]
}

// lineEndWithNL returns the exclusive end byte offset of 0-based line idx,
// including its trailing '\n' / '\r\n' if present.
func (li *lineIndex) lineEndWithNL(lineIdx int) int {
	if lineIdx < 0 {
		return 0
	}
	if lineIdx+1 < len(li.lineStarts) {
		return li.lineStarts[lineIdx+1]
	}
	return len(li.raw)
}

// lineContent returns the slice of 0-based line idx without trailing '\r' or '\n'.
func (li *lineIndex) lineContent(lineIdx int) []byte {
	start := li.lineStart(lineIdx)
	end := li.lineEndWithNL(lineIdx)
	if end > start && li.raw[end-1] == '\n' {
		end--
	}
	if end > start && li.raw[end-1] == '\r' {
		end--
	}
	if start >= end {
		return nil
	}
	return li.raw[start:end]
}

// lineRangeForByteRange computes the 1-based inclusive LineRange for a half-open ByteRange.
func (li *lineIndex) lineRangeForByteRange(r ByteRange) LineRange {
	if li.numLines == 0 {
		return LineRange{StartLine: 1, EndLine: 1}
	}
	startLine := li.lineOf(r.Start) + 1
	endPos := r.End - 1
	if endPos < r.Start {
		endPos = r.Start
	}
	endLine := li.lineOf(endPos) + 1
	return LineRange{
		StartLine: startLine,
		EndLine:   endLine,
	}
}

func pickPreferredListMark(counts [3]int) byte {
	// Order of indices: 0 -> '-', 1 -> '*', 2 -> '+'
	bestIdx := 0
	if counts[1] > counts[bestIdx] {
		bestIdx = 1
	}
	if counts[2] > counts[bestIdx] {
		bestIdx = 2
	}
	switch bestIdx {
	case 1:
		return '*'
	case 2:
		return '+'
	default:
		return '-'
	}
}

func pickPreferredFenceChar(counts [2]int) byte {
	// 0 -> '`', 1 -> '~'
	if counts[1] > counts[0] {
		return '~'
	}
	return '`'
}
