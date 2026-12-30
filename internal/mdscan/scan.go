package mdscan

import (
	"bytes"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// sharedParser is stateless and safe for concurrent Scan calls.
var sharedParser = goldmark.New(
	goldmark.WithExtensions(
		extension.GFM,
	),
	goldmark.WithParserOptions(
		parser.WithBlockParsers(
			util.Prioritized(&mathBlockParser{}, 650),
		),
	),
)

// Scan parses raw UTF-8 Markdown bytes into a ParsedDocument with FileStyle,
// optional line-1 Frontmatter, typed Blocks, KanbanSections, Warnings, and
// Go-only RangeIndex / TaskMarkerIndex.
func Scan(raw []byte, prev *ParsedDocument) (*ParsedDocument, error) {
	style, li := detectBaseStyleAndLines(raw)

	doc := &ParsedDocument{
		Style:           style,
		Blocks:          []Block{},
		RangeIndex:      make(map[BlockID]ByteRange),
		TaskMarkerIndex: make(map[BlockID]ByteRange),
	}

	if len(raw) == 0 || (style.HasUTF8BOM && len(raw) == len(utf8BOM)) {
		return doc, nil
	}

	fm, fmRange, hasFM, bodyStart, fmWarnings := parseFrontmatter(raw, style.HasUTF8BOM, li)
	if hasFM {
		doc.Frontmatter = fm
	}
	if len(fmWarnings) > 0 {
		doc.Warnings = append(doc.Warnings, fmWarnings...)
	}

	body := raw[bodyStart:]
	reader := text.NewReader(body)
	root := sharedParser.Parser().Parse(reader)

	sc := &scanner{
		raw:       raw,
		bodyStart: bodyStart,
		li:        li,
	}

	estBlocks := root.ChildCount()
	doc.Blocks = make([]Block, 0, estBlocks)
	doc.RangeIndex = make(map[BlockID]ByteRange, estBlocks+8)
	metas := make([]blockBuildMeta, 0, estBlocks)
	curMinLine := 0
	if bodyStart > 0 {
		curMinLine = li.lineOf(bodyStart)
	}
	totalMaxLine := li.numLines - 1
	if totalMaxLine < 0 {
		totalMaxLine = 0
	}

	for node := root.FirstChild(); node != nil; node = node.NextSibling() {
		maxLine := totalMaxLine
		for next := node.NextSibling(); next != nil; next = next.NextSibling() {
			if nextL := sc.firstKnownLine(next); nextL >= 0 {
				if nextL-1 < maxLine {
					maxLine = nextL - 1
				}
				break
			}
		}
		if maxLine < curMinLine {
			maxLine = totalMaxLine
		}

		sLine, eLine, ok := sc.computeNodeBounds(node, curMinLine, maxLine)
		if !ok {
			continue
		}
		if sLine < curMinLine {
			sLine = curMinLine
		}
		if eLine < sLine {
			eLine = sLine
		}
		curMinLine = eLine + 1

		br := ByteRange{
			Start: li.lineStart(sLine),
			End:   li.lineEndWithNL(eLine),
		}
		if br.Start < bodyStart {
			br.Start = bodyStart
		}
		if br.End < br.Start {
			br.End = br.Start
		}

		blk, meta := sc.buildBlock(node, sLine, eLine, br)
		doc.Blocks = append(doc.Blocks, blk)
		metas = append(metas, meta)
	}

	doc.Style.PreferredListMark = pickPreferredListMark(sc.listMarkCounts)
	doc.Style.PreferredFenceChar = pickPreferredFenceChar(sc.fenceCharCounts)

	// Assign stable BlockIDs (with prev prefix/suffix alignment)
	assignBlockIDs(doc, prev)

	// Populate RangeIndex, TaskMarkerIndex, and fixup warning BlockIDs
	if hasFM && doc.Frontmatter != nil {
		doc.RangeIndex[doc.Frontmatter.ID] = fmRange
		for i := range doc.Warnings {
			if doc.Warnings[i].Code == "FRONTMATTER_INVALID_YAML" && doc.Warnings[i].BlockID == "" {
				doc.Warnings[i].BlockID = doc.Frontmatter.ID
			}
		}
	}

	for i := range doc.Blocks {
		b := &doc.Blocks[i]
		m := &metas[i]
		doc.RangeIndex[b.ID] = m.blockRange

		if b.List != nil && len(b.List.TaskItems) > 0 {
			sc.recordTaskRanges(b.List.TaskItems, b.Lines.StartLine-1, b.Lines.EndLine-1, doc.RangeIndex, doc.TaskMarkerIndex)
		}

		if len(m.extraRows) > 0 {
			for _, rowIdx := range m.extraRows {
				doc.Warnings = append(doc.Warnings, ScanWarning{
					Code:    "TABLE_EXTRA_CELLS",
					Message: "table row has more cells than header columns",
					BlockID: b.ID,
					Line:    m.headerLine + 1 + 2 + rowIdx, // 1-based line of body row
				})
			}
		}
	}

	doc.KanbanSections = buildKanbanSections(doc.Blocks)
	return doc, nil
}

type scanner struct {
	raw             []byte
	bodyStart       int
	li              *lineIndex
	listMarkCounts  [3]int // '-', '*', '+'
	fenceCharCounts [2]int // '`', '~'
}

type blockBuildMeta struct {
	blockRange ByteRange
	extraRows  []int
	headerLine int
}

// buildBlock constructs a Block DTO (without ByteRange) and returns internal
// range/warning metadata.
func (sc *scanner) buildBlock(node ast.Node, sLine, eLine int, br ByteRange) (Block, blockBuildMeta) {
	meta := blockBuildMeta{
		blockRange: br,
	}

	blk := Block{
		Lines:       sc.li.lineRangeForByteRange(br),
		RawMarkdown: string(sc.raw[br.Start:br.End]),
	}

	switch n := node.(type) {
	case *ast.Heading:
		blk.Kind = BlockKindHeading
		setext := !isATXHeadingLine(sc.li.lineContent(sLine))
		textStr := sc.extractHeadingText(n, sLine, eLine, setext)
		blk.Heading = &HeadingBlock{
			Level:  n.Level,
			Text:   textStr,
			Setext: setext,
		}

	case *ast.Paragraph:
		if sc.isStandaloneRawHTMLParagraph(n) {
			blk.Kind = BlockKindRawHTML
			blk.IsPassthrough = true
		} else {
			blk.Kind = BlockKindParagraph
		}

	case *ast.List:
		blk.Kind = BlockKindList
		listBlk := sc.extractListBlock(n, sLine, eLine)
		blk.List = listBlk

	case *east.Table:
		blk.Kind = BlockKindTable
		tbl, extraRows := sc.parseTableBlock(sLine, eLine)
		blk.Table = tbl
		meta.extraRows = extraRows
		meta.headerLine = sLine

	case *ast.Blockquote:
		if alertType, alertBody, isAlert := sc.detectGitHubAlert(sLine, eLine); isAlert {
			blk.Kind = BlockKindAlert
			blk.Alert = &AlertBlock{
				AlertType: alertType,
				Body:      alertBody,
			}
		} else {
			blk.Kind = BlockKindBlockquote
		}

	case *ast.FencedCodeBlock:
		blk.Kind = BlockKindCodeBlock
		fenceChar := sc.detectFenceChar(sLine)
		if fenceChar == '`' {
			sc.fenceCharCounts[0]++
		} else if fenceChar == '~' {
			sc.fenceCharCounts[1]++
		}
		lang := ""
		if n.Info != nil {
			lang = string(n.Language(sc.raw[sc.bodyStart:]))
		}
		content := sc.extractLinesContent(n.Lines())
		content = strings.TrimSuffix(content, "\n")
		blk.Code = &CodeBlock{
			Language:  lang,
			FenceChar: fenceChar,
			IsMermaid: strings.EqualFold(lang, "mermaid"),
			Content:   content,
		}

	case *ast.CodeBlock:
		blk.Kind = BlockKindCodeBlock
		content := sc.extractLinesContent(n.Lines())
		content = strings.TrimSuffix(content, "\n")
		blk.Code = &CodeBlock{
			Language:  "",
			FenceChar: 0,
			IsMermaid: false,
			Content:   content,
		}

	case *mathBlockNode:
		blk.Kind = BlockKindMathBlock
		content := sc.extractMathContent(n, sLine, eLine)
		blk.Math = &MathBlock{
			Content:      content,
			RawDelimiter: n.delimiter,
		}

	case *ast.ThematicBreak:
		blk.Kind = BlockKindThematicBreak

	case *ast.HTMLBlock:
		blk.Kind = BlockKindRawHTML
		blk.IsPassthrough = true

	default:
		blk.Kind = BlockKindUnknown
		blk.IsPassthrough = true
	}

	return blk, meta
}

func (sc *scanner) segStartLine(seg text.Segment) int {
	return sc.li.lineOf(sc.bodyStart + seg.Start)
}

func (sc *scanner) segEndLine(seg text.Segment) int {
	pos := sc.bodyStart + seg.Stop - 1
	if seg.Stop <= seg.Start {
		pos = sc.bodyStart + seg.Start
	}
	return sc.li.lineOf(pos)
}

func (sc *scanner) firstKnownLine(n ast.Node) int {
	if mb, ok := n.(*mathBlockNode); ok {
		return sc.li.lineOf(sc.bodyStart + mb.startOffset)
	}
	if n.Type() == ast.TypeBlock {
		if lines := n.Lines(); lines != nil && lines.Len() > 0 {
			l := sc.segStartLine(lines.At(0))
			if _, isFence := n.(*ast.FencedCodeBlock); isFence {
				if l > 0 {
					l--
				}
			}
			return l
		}
		if fc, ok := n.(*ast.FencedCodeBlock); ok && fc.Info != nil {
			return sc.segStartLine(fc.Info.Segment)
		}
		if hb, ok := n.(*ast.HTMLBlock); ok && hb.ClosureLine.Stop > hb.ClosureLine.Start {
			return sc.segStartLine(hb.ClosureLine)
		}
	}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if l := sc.firstKnownLine(c); l >= 0 {
			return l
		}
	}
	return -1
}

func (sc *scanner) computeNodeBounds(n ast.Node, minLine, maxLine int) (int, int, bool) {
	switch node := n.(type) {
	case *mathBlockNode:
		sL := sc.li.lineOf(sc.bodyStart + node.startOffset)
		endPos := sc.bodyStart + node.endOffset - 1
		if endPos < sc.bodyStart+node.startOffset {
			endPos = sc.bodyStart + node.startOffset
		}
		eL := sc.li.lineOf(endPos)
		return sL, eL, true

	case *ast.Paragraph, *ast.TextBlock, *ast.CodeBlock:
		lines := node.Lines()
		if lines == nil || lines.Len() == 0 {
			return 0, 0, false
		}
		sL := sc.segStartLine(lines.At(0))
		eL := sc.segEndLine(lines.At(lines.Len() - 1))
		return sL, eL, true

	case *ast.Heading:
		lines := node.Lines()
		if lines != nil && lines.Len() > 0 {
			sL := sc.segStartLine(lines.At(0))
			eL := sc.segEndLine(lines.At(lines.Len() - 1))
			if !isATXHeadingLine(sc.li.lineContent(sL)) && eL+1 <= maxLine {
				if isSetextUnderline(sc.li.lineContent(eL + 1)) {
					eL++
				}
			}
			return sL, eL, true
		}
		for l := minLine; l <= maxLine; l++ {
			if isATXHeadingLine(stripLeadingContainerSpaces(sc.li.lineContent(l))) {
				return l, l, true
			}
		}
		return 0, 0, false

	case *ast.FencedCodeBlock:
		openLine := -1
		if node.Info != nil {
			openLine = sc.segStartLine(node.Info.Segment)
		} else if node.Lines() != nil && node.Lines().Len() > 0 {
			openLine = sc.segStartLine(node.Lines().At(0)) - 1
		} else {
			for l := minLine; l <= maxLine; l++ {
				if _, _, ok := parseFenceOpen(stripContainerPrefixes(sc.li.lineContent(l))); ok {
					openLine = l
					break
				}
			}
		}
		if openLine < 0 {
			return 0, 0, false
		}
		fChar, fLen, ok := parseFenceOpen(stripContainerPrefixes(sc.li.lineContent(openLine)))
		if !ok {
			fChar = '`'
			fLen = 3
		}
		searchFrom := openLine + 1
		if node.Lines() != nil && node.Lines().Len() > 0 {
			searchFrom = sc.segEndLine(node.Lines().At(node.Lines().Len()-1)) + 1
		}
		closeLine := searchFrom - 1
		if closeLine < openLine {
			closeLine = openLine
		}
		for l := searchFrom; l <= maxLine; l++ {
			stripped := stripContainerPrefixes(sc.li.lineContent(l))
			if isFenceClose(stripped, fChar, fLen) {
				closeLine = l
				break
			}
			// If inside a blockquote, stop if line leaves blockquote
			if bytes.Contains(sc.li.lineContent(openLine), []byte(">")) {
				// handled naturally if maxLine is bounded by blockquote
			}
		}
		return openLine, closeLine, true

	case *ast.HTMLBlock:
		hasStart := false
		var sL, eL int
		if node.Lines() != nil && node.Lines().Len() > 0 {
			sL = sc.segStartLine(node.Lines().At(0))
			eL = sc.segEndLine(node.Lines().At(node.Lines().Len() - 1))
			hasStart = true
		}
		if node.ClosureLine.Stop > node.ClosureLine.Start {
			cs := sc.segStartLine(node.ClosureLine)
			ce := sc.segEndLine(node.ClosureLine)
			if !hasStart || cs < sL {
				sL = cs
				hasStart = true
			}
			if ce > eL {
				eL = ce
			}
		}
		return sL, eL, hasStart

	case *east.Table:
		firstLine := -1
		numBodyRows := 0
		rowIdx := 0
		for c := node.FirstChild(); c != nil; c = c.NextSibling() {
			isHeader := c.Kind() == east.KindTableHeader
			if !isHeader {
				numBodyRows++
			}
			if firstLine < 0 {
				for cell := c.FirstChild(); cell != nil; cell = cell.NextSibling() {
					if cell.Lines() != nil && cell.Lines().Len() > 0 {
						cellLine := sc.segStartLine(cell.Lines().At(0))
						if isHeader {
							firstLine = cellLine
						} else {
							firstLine = cellLine - 2 - rowIdx
						}
						break
					}
				}
			}
			if !isHeader {
				rowIdx++
			}
		}
		if firstLine < 0 {
			for l := minLine; l <= maxLine; l++ {
				if len(bytes.TrimSpace(sc.li.lineContent(l))) > 0 {
					firstLine = l
					break
				}
			}
		}
		if firstLine < 0 {
			return 0, 0, false
		}
		lastLine := firstLine + 1 + numBodyRows
		if lastLine > maxLine {
			lastLine = maxLine
		}
		return firstLine, lastLine, true

	case *ast.ThematicBreak:
		for l := minLine; l <= maxLine; l++ {
			if isThematicBreakLine(stripContainerPrefixes(sc.li.lineContent(l))) {
				return l, l, true
			}
		}
		return 0, 0, false

	case *ast.Blockquote:
		bqStart := -1
		for l := minLine; l <= maxLine; l++ {
			if startsWithBlockquoteMarker(sc.li.lineContent(l)) {
				bqStart = l
				break
			}
		}
		if bqStart < 0 {
			return 0, 0, false
		}
		bqEnd := bqStart
		cur := bqStart
		for c := node.FirstChild(); c != nil; c = c.NextSibling() {
			_, ce, ok := sc.computeNodeBounds(c, cur, maxLine)
			if ok {
				if ce > bqEnd {
					bqEnd = ce
				}
				cur = ce + 1
			}
		}
		// Include any trailing '>' lines belonging to this blockquote
		for l := bqEnd + 1; l <= maxLine; l++ {
			if startsWithBlockquoteMarker(sc.li.lineContent(l)) {
				bqEnd = l
			} else {
				break
			}
		}
		return bqStart, bqEnd, true

	case *ast.List:
		first := true
		var listStart, listEnd int
		cur := minLine
		for c := node.FirstChild(); c != nil; c = c.NextSibling() {
			cs, ce, ok := sc.computeNodeBounds(c, cur, maxLine)
			if ok {
				if first {
					listStart = cs
					first = false
				}
				if ce > listEnd {
					listEnd = ce
				}
				cur = ce + 1
			}
		}
		return listStart, listEnd, !first

	case *ast.ListItem:
		itemStart := -1
		for l := minLine; l <= maxLine; l++ {
			if startsWithListMarker(sc.li.lineContent(l)) {
				itemStart = l
				break
			}
		}
		if itemStart < 0 {
			return 0, 0, false
		}
		itemEnd := itemStart
		cur := itemStart
		for c := node.FirstChild(); c != nil; c = c.NextSibling() {
			_, ce, ok := sc.computeNodeBounds(c, cur, maxLine)
			if ok {
				if ce > itemEnd {
					itemEnd = ce
				}
				cur = ce + 1
			}
		}
		return itemStart, itemEnd, true
	}

	return 0, 0, false
}

func (sc *scanner) extractHeadingText(n *ast.Heading, sLine, eLine int, setext bool) string {
	if n.Lines() != nil && n.Lines().Len() > 0 {
		rawText := sc.extractLinesContent(n.Lines())
		rawText = strings.TrimRight(rawText, "\r\n")
		if setext {
			return strings.TrimSpace(rawText)
		}
		return strings.TrimSpace(rawText)
	}
	if setext && sLine <= eLine {
		return strings.TrimSpace(string(sc.li.lineContent(sLine)))
	}
	return ""
}

func (sc *scanner) extractLinesContent(segs *text.Segments) string {
	if segs == nil || segs.Len() == 0 {
		return ""
	}
	var sb strings.Builder
	body := sc.raw[sc.bodyStart:]
	for i := 0; i < segs.Len(); i++ {
		seg := segs.At(i)
		chunk := string(body[seg.Start:seg.Stop])
		if strings.ContainsRune(chunk, '\r') {
			chunk = strings.ReplaceAll(chunk, "\r\n", "\n")
		}
		sb.WriteString(chunk)
	}
	return sb.String()
}

func (sc *scanner) extractMathContent(n *mathBlockNode, sLine, eLine int) string {
	if n.singleLine {
		line := bytes.TrimSpace(sc.li.lineContent(sLine))
		line = bytes.TrimPrefix(line, []byte(n.delimiter))
		line = bytes.TrimSuffix(line, []byte(n.delimiter))
		return strings.TrimSpace(string(line))
	}
	var sb strings.Builder
	for l := sLine + 1; l <= eLine; l++ {
		c := sc.li.lineContent(l)
		if l == eLine && isMathCloseLine(c) {
			break
		}
		if sb.Len() > 0 {
			sb.WriteByte('\n')
		}
		sb.Write(c)
	}
	return strings.TrimSpace(sb.String())
}

func (sc *scanner) isStandaloneRawHTMLParagraph(p *ast.Paragraph) bool {
	if p.FirstChild() == nil {
		return false
	}
	allHTML := true
	hasHTML := false
	for c := p.FirstChild(); c != nil; c = c.NextSibling() {
		switch node := c.(type) {
		case *ast.RawHTML:
			hasHTML = true
		case *ast.Text:
			seg := node.Segment
			txt := sc.raw[sc.bodyStart+seg.Start : sc.bodyStart+seg.Stop]
			if len(bytes.TrimSpace(txt)) > 0 {
				allHTML = false
			}
		default:
			allHTML = false
		}
	}
	if allHTML && hasHTML {
		return true
	}

	// Check standalone inline HTML element wrapper like <kbd>Ctrl</kbd>
	firstHTML, okFirst := p.FirstChild().(*ast.RawHTML)
	lastHTML, okLast := p.LastChild().(*ast.RawHTML)
	if !okFirst || !okLast || firstHTML == lastHTML {
		return false
	}
	openTag := extractHTMLTagName(sc.rawHTMLBytes(firstHTML), false)
	closeTag := extractHTMLTagName(sc.rawHTMLBytes(lastHTML), true)
	return openTag != "" && strings.EqualFold(openTag, closeTag)
}

func (sc *scanner) rawHTMLBytes(h *ast.RawHTML) []byte {
	if h == nil || h.Segments == nil || h.Segments.Len() == 0 {
		return nil
	}
	var out []byte
	body := sc.raw[sc.bodyStart:]
	for i := 0; i < h.Segments.Len(); i++ {
		seg := h.Segments.At(i)
		out = append(out, body[seg.Start:seg.Stop]...)
	}
	return out
}

func extractHTMLTagName(b []byte, closing bool) string {
	b = bytes.TrimSpace(b)
	if len(b) < 3 || b[0] != '<' || b[len(b)-1] != '>' {
		return ""
	}
	b = b[1 : len(b)-1]
	if closing {
		if len(b) == 0 || b[0] != '/' {
			return ""
		}
		b = bytes.TrimSpace(b[1:])
	} else {
		if len(b) == 0 || b[0] == '/' || b[0] == '!' || b[0] == '?' {
			return ""
		}
	}
	i := 0
	for i < len(b) && ((b[i] >= 'a' && b[i] <= 'z') || (b[i] >= 'A' && b[i] <= 'Z') || (b[i] >= '0' && b[i] <= '9') || b[i] == '-') {
		i++
	}
	if i == 0 {
		return ""
	}
	return string(b[:i])
}

func (sc *scanner) detectFenceChar(sLine int) byte {
	line := stripContainerPrefixes(sc.li.lineContent(sLine))
	if len(line) > 0 && (line[0] == '`' || line[0] == '~') {
		return line[0]
	}
	return '`'
}

func (sc *scanner) detectGitHubAlert(sLine, eLine int) (string, string, bool) {
	first := stripSingleBlockquotePrefix(sc.li.lineContent(sLine))
	trimmed := strings.TrimSpace(string(first))
	if !strings.HasPrefix(trimmed, "[!") || !strings.HasSuffix(trimmed, "]") {
		return "", "", false
	}
	kind := strings.ToUpper(trimmed[2 : len(trimmed)-1])
	switch kind {
	case "NOTE", "TIP", "IMPORTANT", "WARNING", "CAUTION":
	default:
		return "", "", false
	}

	var bodyLines []string
	for l := sLine + 1; l <= eLine; l++ {
		stripped := stripSingleBlockquotePrefix(sc.li.lineContent(l))
		bodyLines = append(bodyLines, string(stripped))
	}
	body := strings.TrimSpace(strings.Join(bodyLines, "\n"))
	return kind, body, true
}

func (sc *scanner) parseTableBlock(sLine, eLine int) (*TableBlock, []int) {
	headers := splitGFMTableRow(sc.li.lineContent(sLine))
	colCount := len(headers)

	alignments := make([]TableAlign, colCount)
	for i := range alignments {
		alignments[i] = TableAlignNone
	}
	if sLine+1 <= eLine {
		delimCells := splitGFMTableRow(sc.li.lineContent(sLine + 1))
		for i := 0; i < colCount && i < len(delimCells); i++ {
			alignments[i] = parseTableAlign(delimCells[i])
		}
	}

	numBody := eLine - (sLine + 1)
	if numBody < 0 {
		numBody = 0
	}
	rows := make([][]string, 0, numBody)
	var extraRows []int
	for l := sLine + 2; l <= eLine; l++ {
		rowIdx := l - (sLine + 2)
		cells := splitGFMTableRow(sc.li.lineContent(l), colCount)
		if len(cells) > colCount {
			extraRows = append(extraRows, rowIdx)
			cells = cells[:colCount]
		} else if len(cells) < colCount {
			padded := make([]string, colCount)
			copy(padded, cells)
			cells = padded
		}
		rows = append(rows, cells)
	}

	return &TableBlock{
		Headers:    headers,
		Alignments: alignments,
		Rows:       rows,
		ExtraCells: extraRows,
	}, extraRows
}

func splitGFMTableRow(line []byte, capHint ...int) []string {
	b := bytes.Trim(line, " \t")
	if len(b) == 0 {
		return nil
	}
	if b[0] == '|' {
		b = b[1:]
	}
	if len(b) > 0 && b[len(b)-1] == '|' && !isEscapedIndex(b, len(b)-1) {
		b = b[:len(b)-1]
	}

	capVal := 4
	if len(capHint) > 0 && capHint[0] > capVal {
		capVal = capHint[0]
	}
	cells := make([]string, 0, capVal)
	cellStart := 0
	for i := 0; i < len(b); {
		if b[i] == '`' {
			tickLen := 0
			for i+tickLen < len(b) && b[i+tickLen] == '`' {
				tickLen++
			}
			if closePos := findClosingBackticks(b, i+tickLen, tickLen); closePos >= 0 {
				i = closePos + tickLen
				continue
			}
			i += tickLen
			continue
		}
		if b[i] == '\\' && i+1 < len(b) {
			i += 2
			continue
		}
		if b[i] == '|' {
			cells = append(cells, strings.Trim(string(b[cellStart:i]), " \t"))
			cellStart = i + 1
		}
		i++
	}
	cells = append(cells, strings.Trim(string(b[cellStart:]), " \t"))
	return cells
}

func isEscapedIndex(b []byte, idx int) bool {
	bs := 0
	for i := idx - 1; i >= 0 && b[i] == '\\'; i-- {
		bs++
	}
	return bs%2 == 1
}

func findClosingBackticks(b []byte, from int, tickLen int) int {
	for i := from; i < len(b); {
		if b[i] == '`' {
			run := 0
			for i+run < len(b) && b[i+run] == '`' {
				run++
			}
			if run == tickLen {
				return i
			}
			i += run
			continue
		}
		i++
	}
	return -1
}

func parseTableAlign(cell string) TableAlign {
	c := strings.TrimSpace(cell)
	left := strings.HasPrefix(c, ":")
	right := strings.HasSuffix(c, ":")
	switch {
	case left && right:
		return TableAlignCenter
	case left:
		return TableAlignLeft
	case right:
		return TableAlignRight
	default:
		return TableAlignNone
	}
}

func (sc *scanner) extractListBlock(list *ast.List, sLine, eLine int) *ListBlock {
	lb := &ListBlock{
		Ordered:  list.IsOrdered(),
		ListMark: list.Marker,
	}
	items, hasTasks := sc.extractTaskItemsFromList(list, sLine, eLine, 0)
	lb.HasTasks = hasTasks
	lb.TaskItems = items
	return lb
}

func (sc *scanner) extractTaskItemsFromList(list *ast.List, sLine, eLine, depth int) ([]TaskItem, bool) {
	var tasks []TaskItem
	hasTasks := false
	cur := sLine

	for c := list.FirstChild(); c != nil; c = c.NextSibling() {
		liNode, ok := c.(*ast.ListItem)
		if !ok {
			continue
		}
		if !list.IsOrdered() {
			switch list.Marker {
			case '-':
				sc.listMarkCounts[0]++
			case '*':
				sc.listMarkCounts[1]++
			case '+':
				sc.listMarkCounts[2]++
			}
		}

		is, ie, boundsOK := sc.computeNodeBounds(liNode, cur, eLine)
		if !boundsOK {
			continue
		}
		cur = ie + 1

		checked, isTask, markerEnd := sc.inspectListItemTask(liNode, is)
		var children []TaskItem
		childHasTasks := false
		childCur := is
		for sub := liNode.FirstChild(); sub != nil; sub = sub.NextSibling() {
			ss, se, sok := sc.computeNodeBounds(sub, childCur, ie)
			if sok {
				childCur = se + 1
				if subList, isSubList := sub.(*ast.List); isSubList {
					subTasks, subHas := sc.extractTaskItemsFromList(subList, ss, se, depth+1)
					if subHas {
						childHasTasks = true
						children = append(children, subTasks...)
					}
				}
			}
		}

		if isTask {
			hasTasks = true
			indent := countIndent(sc.li.lineContent(is))
			textStr := sc.extractTaskItemText(liNode, markerEnd)
			tasks = append(tasks, TaskItem{
				Checked:  checked,
				ListMark: list.Marker,
				Text:     textStr,
				Indent:   indent,
				Depth:    depth,
				Children: children,
			})
		} else if childHasTasks {
			hasTasks = true
			tasks = append(tasks, children...)
		}
	}

	return tasks, hasTasks
}

func (sc *scanner) inspectListItemTask(liNode *ast.ListItem, itemLine int) (checked bool, isTask bool, markerEnd int) {
	first := liNode.FirstChild()
	if first == nil {
		return false, false, 0
	}
	if first.FirstChild() == nil {
		return false, false, 0
	}
	cb, ok := first.FirstChild().(*east.TaskCheckBox)
	if !ok {
		return false, false, 0
	}
	_, mEnd, found := sc.findTaskMarkerOnLine(itemLine)
	if !found {
		return cb.IsChecked, true, 0
	}
	return cb.IsChecked, true, mEnd
}

func (sc *scanner) findTaskMarkerOnLine(lineIdx int) (int, int, bool) {
	start := sc.li.lineStart(lineIdx)
	end := sc.li.lineEndWithNL(lineIdx)
	if end > start && sc.raw[end-1] == '\n' {
		end--
	}
	if end > start && sc.raw[end-1] == '\r' {
		end--
	}
	pos := start
	for pos < end && (sc.raw[pos] == ' ' || sc.raw[pos] == '\t') {
		pos++
	}
	if pos >= end {
		return 0, 0, false
	}
	// Skip unordered marker (-, *, +) or ordered marker (digits + . or ))
	if sc.raw[pos] == '-' || sc.raw[pos] == '*' || sc.raw[pos] == '+' {
		pos++
	} else if sc.raw[pos] >= '0' && sc.raw[pos] <= '9' {
		for pos < end && sc.raw[pos] >= '0' && sc.raw[pos] <= '9' {
			pos++
		}
		if pos < end && (sc.raw[pos] == '.' || sc.raw[pos] == ')') {
			pos++
		} else {
			return 0, 0, false
		}
	} else {
		return 0, 0, false
	}
	for pos < end && (sc.raw[pos] == ' ' || sc.raw[pos] == '\t') {
		pos++
	}
	if pos+2 < end && sc.raw[pos] == '[' &&
		(sc.raw[pos+1] == ' ' || sc.raw[pos+1] == 'x' || sc.raw[pos+1] == 'X') &&
		sc.raw[pos+2] == ']' {
		return pos, pos + 3, true
	}
	return 0, 0, false
}

func (sc *scanner) extractTaskItemText(liNode *ast.ListItem, markerEnd int) string {
	first := liNode.FirstChild()
	if first == nil || first.Lines() == nil || first.Lines().Len() == 0 {
		return ""
	}
	lines := first.Lines()
	firstSeg := lines.At(0)
	lastSeg := lines.At(lines.Len() - 1)
	s := sc.bodyStart + firstSeg.Start
	if markerEnd > s {
		s = markerEnd
	}
	e := sc.bodyStart + lastSeg.Stop
	if e < s {
		return ""
	}
	txt := normalizeEOL(string(sc.raw[s:e]))
	return strings.TrimSpace(txt)
}

func (sc *scanner) recordTaskRanges(items []TaskItem, sLine, eLine int, rangeIdx map[BlockID]ByteRange, markerIdx map[BlockID]ByteRange) {
	// Walk the line range sequentially to match each TaskItem's exact line span and 3-byte marker.
	// Using AST order isn't needed if we match directly or walk line by line, OR better:
	// we can track bounds using the item's Indent and Depth, or walk the AST list again!
	// Let's match by walking lines sequentially from sLine to eLine with indent stack.
	sc.recordTaskRangesSeq(items, sLine, eLine, rangeIdx, markerIdx)
}

func (sc *scanner) recordTaskRangesSeq(items []TaskItem, sLine, eLine int, rangeIdx map[BlockID]ByteRange, markerIdx map[BlockID]ByteRange) {
	cur := sLine
	for i := range items {
		t := &items[i]
		// Find the line in [cur, eLine] that has this task's marker at its indent
		foundLine := -1
		var mStart, mEnd int
		for l := cur; l <= eLine; l++ {
			ms, me, ok := sc.findTaskMarkerOnLine(l)
			if ok && countIndent(sc.li.lineContent(l)) == t.Indent {
				foundLine = l
				mStart = ms
				mEnd = me
				break
			}
		}
		if foundLine < 0 {
			continue
		}
		markerIdx[t.ID] = ByteRange{Start: mStart, End: mEnd}

		// Determine where this task item ends: right before the next sibling item at indent <= t.Indent
		// (outside fenced code blocks!) or eLine.
		itemEndLine := eLine
		inFence := false
		var fChar byte
		var fLen int
		for l := foundLine + 1; l <= eLine; l++ {
			c := sc.li.lineContent(l)
			stripped := stripContainerPrefixes(c)
			if !inFence {
				if fc, fl, ok := parseFenceOpen(stripped); ok {
					inFence = true
					fChar = fc
					fLen = fl
					continue
				}
			} else {
				if isFenceClose(stripped, fChar, fLen) {
					inFence = false
				}
				continue
			}

			if len(bytes.TrimSpace(c)) == 0 {
				continue
			}
			ind := countIndent(c)
			if ind <= t.Indent && startsWithUnquotedListMarker(c) {
				itemEndLine = l - 1
				break
			}
		}
		// Trim trailing blank lines from task item span if they sit between sibling items
		for itemEndLine > foundLine && len(bytes.TrimSpace(sc.li.lineContent(itemEndLine))) == 0 {
			// Only trim trailing blank line if there is a next sibling or if list itself didn't end with it
			if itemEndLine < eLine {
				itemEndLine--
			} else {
				break
			}
		}

		rangeIdx[t.ID] = ByteRange{
			Start: sc.li.lineStart(foundLine),
			End:   sc.li.lineEndWithNL(itemEndLine),
		}

		if len(t.Children) > 0 && foundLine < itemEndLine {
			sc.recordTaskRangesSeq(t.Children, foundLine+1, itemEndLine, rangeIdx, markerIdx)
		}
		cur = itemEndLine + 1
	}
}

func buildKanbanSections(blocks []Block) []KanbanSection {
	if len(blocks) == 0 {
		return nil
	}

	// Choose the heading level k that owns the most task lists directly (before any subheading).
	var directHeadings [7]int
	var directTasks [7]int
	for i := range blocks {
		b := &blocks[i]
		if b.Kind != BlockKindHeading || b.Heading == nil {
			continue
		}
		lvl := b.Heading.Level
		if lvl < 1 || lvl > 6 {
			continue
		}
		hasTask := false
		taskCnt := 0
		for j := i + 1; j < len(blocks); j++ {
			nb := &blocks[j]
			if nb.Kind == BlockKindHeading || nb.Kind == BlockKindThematicBreak {
				break
			}
			if nb.Kind == BlockKindList && nb.List != nil && nb.List.HasTasks {
				hasTask = true
				taskCnt += len(nb.List.TaskItems)
			}
		}
		if hasTask {
			directHeadings[lvl]++
			directTasks[lvl] += taskCnt
		}
	}

	kanbanLevel := 0
	for lvl := 1; lvl <= 6; lvl++ {
		if directHeadings[lvl] > directHeadings[kanbanLevel] ||
			(directHeadings[lvl] == directHeadings[kanbanLevel] && directHeadings[lvl] > 0 && directTasks[lvl] > directTasks[kanbanLevel]) {
			kanbanLevel = lvl
		}
	}

	// Fallback: check indirect ownership (until heading <= lvl or thematic_break)
	if kanbanLevel == 0 {
		var nestedHeadings [7]int
		var nestedTasks [7]int
		for i := range blocks {
			b := &blocks[i]
			if b.Kind != BlockKindHeading || b.Heading == nil {
				continue
			}
			lvl := b.Heading.Level
			if lvl < 1 || lvl > 6 {
				continue
			}
			hasTask := false
			taskCnt := 0
			for j := i + 1; j < len(blocks); j++ {
				nb := &blocks[j]
				if nb.Kind == BlockKindThematicBreak {
					break
				}
				if nb.Kind == BlockKindHeading && nb.Heading != nil && nb.Heading.Level <= lvl {
					break
				}
				if nb.Kind == BlockKindList && nb.List != nil && nb.List.HasTasks {
					hasTask = true
					taskCnt += len(nb.List.TaskItems)
				}
			}
			if hasTask {
				nestedHeadings[lvl]++
				nestedTasks[lvl] += taskCnt
			}
		}
		for lvl := 1; lvl <= 6; lvl++ {
			if nestedHeadings[lvl] > nestedHeadings[kanbanLevel] ||
				(nestedHeadings[lvl] == nestedHeadings[kanbanLevel] && nestedHeadings[lvl] > 0 && nestedTasks[lvl] > nestedTasks[kanbanLevel]) {
				kanbanLevel = lvl
			}
		}
	}

	if kanbanLevel == 0 {
		return nil
	}

	// Partition blocks into root thematic-break segments so non-task slides
	// after "---" are not treated as empty Kanban columns.
	type segRange struct {
		start int
		end   int
	}
	var segments []segRange
	segStart := 0
	for i := range blocks {
		if blocks[i].Kind == BlockKindThematicBreak {
			if i > segStart {
				segments = append(segments, segRange{start: segStart, end: i})
			}
			segStart = i + 1
		}
	}
	if segStart < len(blocks) {
		segments = append(segments, segRange{start: segStart, end: len(blocks)})
	}

	var sections []KanbanSection
	for _, seg := range segments {
		segHasTaskAtLevel := false
		for i := seg.start; i < seg.end; i++ {
			b := &blocks[i]
			if b.Kind != BlockKindHeading || b.Heading == nil || b.Heading.Level != kanbanLevel {
				continue
			}
			for j := i + 1; j < seg.end; j++ {
				nb := &blocks[j]
				if nb.Kind == BlockKindHeading && nb.Heading != nil && nb.Heading.Level <= kanbanLevel {
					break
				}
				if nb.Kind == BlockKindList && nb.List != nil && nb.List.HasTasks {
					segHasTaskAtLevel = true
					break
				}
			}
			if segHasTaskAtLevel {
				break
			}
		}
		if !segHasTaskAtLevel {
			continue
		}

		for i := seg.start; i < seg.end; i++ {
			b := &blocks[i]
			if b.Kind != BlockKindHeading || b.Heading == nil || b.Heading.Level != kanbanLevel {
				continue
			}
			sec := KanbanSection{
				HeadingBlockID: b.ID,
				Level:          kanbanLevel,
				Title:          b.Heading.Text,
			}
			seenTaskList := false
			for j := i + 1; j < seg.end; j++ {
				nb := &blocks[j]
				if nb.Kind == BlockKindHeading && nb.Heading != nil && nb.Heading.Level <= kanbanLevel {
					break
				}
				if nb.Kind == BlockKindList && nb.List != nil && nb.List.HasTasks {
					seenTaskList = true
					for _, t := range nb.List.TaskItems {
						sec.TaskIDs = append(sec.TaskIDs, t.ID)
					}
				} else {
					if !seenTaskList {
						sec.HeaderNoteIDs = append(sec.HeaderNoteIDs, nb.ID)
					} else {
						sec.FooterNoteIDs = append(sec.FooterNoteIDs, nb.ID)
					}
				}
			}
			sections = append(sections, sec)
		}
	}
	return sections
}

// --- Custom Math Block Parser ($$...$$) ---

var kindMathBlock = ast.NewNodeKind("MathBlock")

type mathBlockNode struct {
	ast.BaseBlock
	delimiter   string
	startOffset int
	endOffset   int
	singleLine  bool
}

func (n *mathBlockNode) Kind() ast.NodeKind { return kindMathBlock }
func (n *mathBlockNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

type mathBlockParser struct{}

func (p *mathBlockParser) Trigger() []byte {
	return []byte{'$'}
}

func (p *mathBlockParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, segment := reader.PeekLine()
	pos := 0
	spaces := 0
	for pos < len(line) && line[pos] == ' ' {
		spaces++
		pos++
	}
	if spaces > 3 || pos+2 > len(line) || line[pos] != '$' || line[pos+1] != '$' {
		return nil, parser.NoChildren
	}

	rest := bytes.TrimRight(line[pos+2:], " \t\r\n")
	if len(rest) == 0 {
		// Opening line of a multi-line $$ ... $$ math block
		node := &mathBlockNode{
			delimiter:   "$$",
			startOffset: segment.Start,
			endOffset:   segment.Stop,
		}
		reader.AdvanceToEOL()
		return node, parser.NoChildren
	}

	// Single-line $$ ... $$ math block (must end with unescaped $$)
	if len(rest) >= 2 && bytes.HasSuffix(rest, []byte("$$")) && !isEscapedIndex(rest, len(rest)-2) {
		node := &mathBlockNode{
			delimiter:   "$$",
			startOffset: segment.Start,
			endOffset:   segment.Stop,
			singleLine:  true,
		}
		reader.AdvanceToEOL()
		return node, parser.NoChildren
	}

	return nil, parser.NoChildren
}

func (p *mathBlockParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	mb := node.(*mathBlockNode)
	if mb.singleLine {
		return parser.Close
	}
	line, segment := reader.PeekLine()
	mb.endOffset = segment.Stop
	reader.AdvanceToEOL()
	if isMathCloseLine(line) {
		return parser.Close
	}
	mb.Lines().Append(segment)
	return parser.Continue | parser.NoChildren
}

func (p *mathBlockParser) Close(node ast.Node, reader text.Reader, pc parser.Context) {}
func (p *mathBlockParser) CanInterruptParagraph() bool                                { return true }
func (p *mathBlockParser) CanAcceptIndentedLine() bool                                { return false }

func isMathCloseLine(line []byte) bool {
	pos := 0
	spaces := 0
	for pos < len(line) && line[pos] == ' ' {
		spaces++
		pos++
	}
	if spaces > 3 || pos+2 > len(line) || line[pos] != '$' || line[pos+1] != '$' {
		return false
	}
	rest := bytes.TrimRight(line[pos+2:], " \t\r\n")
	return len(rest) == 0
}

// --- Line classification helpers ---

func countIndent(line []byte) int {
	n := 0
	for _, b := range line {
		if b == ' ' {
			n++
		} else if b == '\t' {
			n += 4
		} else {
			break
		}
	}
	return n
}

func stripLeadingContainerSpaces(line []byte) []byte {
	return bytes.TrimLeft(line, " \t")
}

func stripContainerPrefixes(line []byte) []byte {
	b := line
	for {
		b = bytes.TrimLeft(b, " \t")
		if len(b) > 0 && b[0] == '>' {
			b = b[1:]
			continue
		}
		break
	}
	return b
}

func stripSingleBlockquotePrefix(line []byte) []byte {
	b := line
	for i := 0; i < 3 && len(b) > 0 && b[0] == ' '; i++ {
		b = b[1:]
	}
	if len(b) > 0 && b[0] == '>' {
		b = b[1:]
		if len(b) > 0 && b[0] == ' ' {
			b = b[1:]
		}
	}
	return b
}

func startsWithBlockquoteMarker(line []byte) bool {
	b := line
	for i := 0; i < 3 && len(b) > 0 && b[0] == ' '; i++ {
		b = b[1:]
	}
	return len(b) > 0 && b[0] == '>'
}

func startsWithListMarker(line []byte) bool {
	return startsWithUnquotedListMarker(stripContainerPrefixes(line))
}

func startsWithUnquotedListMarker(line []byte) bool {
	b := bytes.TrimLeft(line, " \t")
	if len(b) == 0 {
		return false
	}
	if b[0] == '-' || b[0] == '*' || b[0] == '+' {
		return len(b) == 1 || b[1] == ' ' || b[1] == '\t'
	}
	i := 0
	for i < len(b) && i < 9 && b[i] >= '0' && b[i] <= '9' {
		i++
	}
	if i > 0 && i < len(b) && (b[i] == '.' || b[i] == ')') {
		return i+1 == len(b) || b[i+1] == ' ' || b[i+1] == '\t'
	}
	return false
}

func isATXHeadingLine(line []byte) bool {
	b := line
	for i := 0; i < 3 && len(b) > 0 && b[0] == ' '; i++ {
		b = b[1:]
	}
	hashes := 0
	for hashes < len(b) && b[hashes] == '#' {
		hashes++
	}
	if hashes < 1 || hashes > 6 {
		return false
	}
	return hashes == len(b) || b[hashes] == ' ' || b[hashes] == '\t'
}

func isSetextUnderline(line []byte) bool {
	b := bytes.TrimSpace(line)
	if len(b) == 0 {
		return false
	}
	ch := b[0]
	if ch != '=' && ch != '-' {
		return false
	}
	for _, c := range b {
		if c != ch {
			return false
		}
	}
	return true
}

func isThematicBreakLine(line []byte) bool {
	b := bytes.TrimSpace(line)
	if len(b) < 3 {
		return false
	}
	ch := b[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	count := 0
	for _, c := range b {
		if c == ch {
			count++
		} else if c != ' ' && c != '\t' {
			return false
		}
	}
	return count >= 3
}

func parseFenceOpen(line []byte) (byte, int, bool) {
	if len(line) < 3 {
		return 0, 0, false
	}
	ch := line[0]
	if ch != '`' && ch != '~' {
		return 0, 0, false
	}
	n := 0
	for n < len(line) && line[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	if ch == '`' {
		// CommonMark: backtick info strings cannot contain backticks
		for _, c := range line[n:] {
			if c == '`' {
				return 0, 0, false
			}
		}
	}
	return ch, n, true
}

func isFenceClose(line []byte, fChar byte, minLen int) bool {
	b := bytes.TrimRight(line, " \t")
	if len(b) < minLen {
		return false
	}
	for _, c := range b {
		if c != fChar {
			return false
		}
	}
	return true
}

// Unused unicode import safeguard if needed later.
var _ = unicode.IsSpace
