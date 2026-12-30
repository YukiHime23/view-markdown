package mdpatch

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/antigravity/mdui/internal/mdscan"
)

func applyPatchTable(raw []byte, doc *mdscan.ParsedDocument, op PatchTableOp) (PatchResult, error) {
	if doc == nil || op.BlockID == "" {
		return PatchResult{}, ErrBlockNotFound
	}
	var blk *mdscan.Block
	for i := range doc.Blocks {
		if doc.Blocks[i].ID == op.BlockID {
			blk = &doc.Blocks[i]
			break
		}
	}
	if blk == nil {
		return PatchResult{}, fmt.Errorf("%w: %s", ErrBlockNotFound, op.BlockID)
	}
	if blk.Kind != mdscan.BlockKindTable || blk.Table == nil {
		return PatchResult{}, fmt.Errorf("%w: expected table, got %s", ErrInvalidBlockKind, blk.Kind)
	}

	if len(op.CellEdits) == 0 && len(op.RowOps) == 0 && len(op.ColOps) == 0 && len(op.AlignmentOps) == 0 && len(op.CommitRowOrder) == 0 {
		return noopResult(raw), nil
	}

	if len(op.CommitRowOrder) > 0 && (len(op.CellEdits) > 0 || len(op.RowOps) > 0 || len(op.ColOps) > 0 || len(op.AlignmentOps) > 0) {
		return PatchResult{}, fmt.Errorf("%w: commitRowOrder cannot be combined with other table ops", ErrUnsupportedOp)
	}

	tblRange, ok := doc.RangeIndex[op.BlockID]
	if !ok {
		return PatchResult{}, fmt.Errorf("%w: missing range for %s", ErrBlockNotFound, op.BlockID)
	}
	if tblRange.Start < 0 || tblRange.End < tblRange.Start || tblRange.End > len(raw) {
		return PatchResult{}, fmt.Errorf("%w: invalid table range", ErrOverlappingEdits)
	}

	lines := splitPhysicalLines(raw[tblRange.Start:tblRange.End])
	if len(lines) < 2 {
		return PatchResult{}, fmt.Errorf("%w: table has fewer than 2 lines", ErrInvalidBlockKind)
	}
	// Adjust physLine offsets to be absolute byte offsets in raw.
	for i := range lines {
		lines[i].start += tblRange.Start
		lines[i].end += tblRange.Start
	}

	numCols := len(blk.Table.Headers)
	numBodyRows := len(lines) - 2

	// Standalone CommitRowOrder path: reorder body rows surgically.
	if len(op.CommitRowOrder) > 0 {
		return patchTableCommitRowOrder(raw, lines, numBodyRows, lineEndingForDoc(doc), op.CommitRowOrder)
	}

	// Fast surgical path 1: CellEdits only -> patch ONLY the targeted physical lines.
	if len(op.RowOps) == 0 && len(op.ColOps) == 0 && len(op.AlignmentOps) == 0 && len(op.CommitRowOrder) == 0 {
		return patchTableCellsOnly(raw, lines, numCols, numBodyRows, op.CellEdits)
	}

	// Fast surgical path 2: AlignmentOps only -> patch ONLY delimiter line (line 1).
	if len(op.CellEdits) == 0 && len(op.RowOps) == 0 && len(op.ColOps) == 0 && len(op.CommitRowOrder) == 0 {
		return patchTableAlignmentsOnly(raw, lines, blk.Table.Alignments, op.AlignmentOps)
	}

	// General path: apply CellEdits -> RowOps -> ColOps -> AlignmentOps on working table state.
	le := lineEndingForDoc(doc)
	headers := make([]string, len(blk.Table.Headers))
	copy(headers, blk.Table.Headers)
	alignments := make([]mdscan.TableAlign, len(blk.Table.Alignments))
	copy(alignments, blk.Table.Alignments)
	rows := make([][]string, len(blk.Table.Rows))
	for i, r := range blk.Table.Rows {
		cp := make([]string, len(headers))
		copy(cp, r)
		rows[i] = cp
	}

	for _, ce := range op.CellEdits {
		if ce.Col < 0 || ce.Col >= len(headers) {
			return PatchResult{}, fmt.Errorf("%w: col %d out of range [0,%d)", ErrInvalidTargetIndex, ce.Col, len(headers))
		}
		escaped := escapeTableCell(ce.Value)
		if ce.Row == -1 {
			headers[ce.Col] = escaped
		} else if ce.Row >= 0 && ce.Row < len(rows) {
			rows[ce.Row][ce.Col] = escaped
		} else {
			return PatchResult{}, fmt.Errorf("%w: row %d out of range [-1,%d)", ErrInvalidTargetIndex, ce.Row, len(rows))
		}
	}

	// Fast surgical path 3: Single RowOps insert or delete without CellEdits/ColOps/AlignmentOps/CommitRowOrder
	// when there is only 1 RowOp and it's insert or delete, we can touch ONLY 1 line!
	if len(op.CellEdits) == 0 && len(op.ColOps) == 0 && len(op.AlignmentOps) == 0 && len(op.CommitRowOrder) == 0 && len(op.RowOps) == 1 {
		ro := op.RowOps[0]
		if ro.Kind == "delete" {
			if ro.Index < 0 || ro.Index >= len(rows) {
				return PatchResult{}, fmt.Errorf("%w: row delete index %d out of range [0,%d)", ErrInvalidTargetIndex, ro.Index, len(rows))
			}
			targetLine := lines[2+ro.Index]
			delStart := targetLine.start
			delEnd := targetLine.end
			if 2+ro.Index == len(lines)-1 && targetLine.eol == "" {
				prevLine := lines[len(lines)-2]
				delStart -= len(prevLine.eol)
			}
			return splice(raw, []byteEdit{{Start: delStart, End: delEnd, Replacement: nil}})
		}
		if ro.Kind == "insert" {
			if ro.Index < 0 || ro.Index > len(rows) {
				return PatchResult{}, fmt.Errorf("%w: row insert index %d out of range [0,%d]", ErrInvalidTargetIndex, ro.Index, len(rows))
			}
			style := detectTableRowStyle(lines[0].content, lines[1].content, lines[2:])
			newCells := normalizeNewRowCells(ro.Cells, len(headers))
			rendered := formatTableRow(newCells, style)
			if ro.Index < len(rows) {
				insPos := lines[2+ro.Index].start
				return splice(raw, []byteEdit{{Start: insPos, End: insPos, Replacement: []byte(rendered + le)}})
			}
			// Insert at end of table
			lastLine := lines[len(lines)-1]
			insPos := lastLine.end
			var rep string
			if lastLine.eol == "" {
				rep = le + rendered
			} else {
				rep = rendered + le
			}
			return splice(raw, []byteEdit{{Start: insPos, End: insPos, Replacement: []byte(rep)}})
		}
	}

	for _, ro := range op.RowOps {
		switch ro.Kind {
		case "insert":
			if ro.Index < 0 || ro.Index > len(rows) {
				return PatchResult{}, fmt.Errorf("%w: row insert index %d out of range [0,%d]", ErrInvalidTargetIndex, ro.Index, len(rows))
			}
			newRow := normalizeNewRowCells(ro.Cells, len(headers))
			rows = append(rows, nil)
			copy(rows[ro.Index+1:], rows[ro.Index:])
			rows[ro.Index] = newRow
		case "delete":
			if ro.Index < 0 || ro.Index >= len(rows) {
				return PatchResult{}, fmt.Errorf("%w: row delete index %d out of range [0,%d)", ErrInvalidTargetIndex, ro.Index, len(rows))
			}
			rows = append(rows[:ro.Index], rows[ro.Index+1:]...)
		case "move":
			if ro.Index < 0 || ro.Index >= len(rows) || ro.ToIndex < 0 || ro.ToIndex >= len(rows) {
				return PatchResult{}, fmt.Errorf("%w: row move %d -> %d out of range [0,%d)", ErrInvalidTargetIndex, ro.Index, ro.ToIndex, len(rows))
			}
			if ro.Index != ro.ToIndex {
				moved := rows[ro.Index]
				rows = append(rows[:ro.Index], rows[ro.Index+1:]...)
				rows = append(rows, nil)
				copy(rows[ro.ToIndex+1:], rows[ro.ToIndex:])
				rows[ro.ToIndex] = moved
			}
		default:
			return PatchResult{}, fmt.Errorf("%w: row op %q", ErrUnsupportedOp, ro.Kind)
		}
	}

	for _, co := range op.ColOps {
		switch co.Kind {
		case "insert":
			if co.Index < 0 || co.Index > len(headers) {
				return PatchResult{}, fmt.Errorf("%w: col insert index %d out of range [0,%d]", ErrInvalidTargetIndex, co.Index, len(headers))
			}
			align := co.Align
			if align == "" {
				align = mdscan.TableAlignNone
			}
			if !isValidTableAlign(align) {
				return PatchResult{}, fmt.Errorf("%w: alignment %q", ErrUnsupportedOp, align)
			}
			headers = insertStringAt(headers, co.Index, escapeTableCell(co.Header))
			alignments = insertAlignAt(alignments, co.Index, align)
			for i := range rows {
				rows[i] = insertStringAt(rows[i], co.Index, "")
			}
		case "delete":
			if co.Index < 0 || co.Index >= len(headers) || len(headers) <= 1 {
				return PatchResult{}, fmt.Errorf("%w: col delete index %d", ErrInvalidTargetIndex, co.Index)
			}
			headers = append(headers[:co.Index], headers[co.Index+1:]...)
			alignments = append(alignments[:co.Index], alignments[co.Index+1:]...)
			for i := range rows {
				rows[i] = append(rows[i][:co.Index], rows[i][co.Index+1:]...)
			}
		case "move":
			if co.Index < 0 || co.Index >= len(headers) || co.ToIndex < 0 || co.ToIndex >= len(headers) {
				return PatchResult{}, fmt.Errorf("%w: col move %d -> %d out of range [0,%d)", ErrInvalidTargetIndex, co.Index, co.ToIndex, len(headers))
			}
			if co.Index != co.ToIndex {
				headers = moveString(headers, co.Index, co.ToIndex)
				alignments = moveAlign(alignments, co.Index, co.ToIndex)
				for i := range rows {
					rows[i] = moveString(rows[i], co.Index, co.ToIndex)
				}
			}
		default:
			return PatchResult{}, fmt.Errorf("%w: col op %q", ErrUnsupportedOp, co.Kind)
		}
	}

	for _, ao := range op.AlignmentOps {
		if ao.Col < 0 || ao.Col >= len(headers) {
			return PatchResult{}, fmt.Errorf("%w: align col %d out of range [0,%d)", ErrInvalidTargetIndex, ao.Col, len(headers))
		}
		if !isValidTableAlign(ao.Align) {
			return PatchResult{}, fmt.Errorf("%w: alignment %q", ErrUnsupportedOp, ao.Align)
		}
		alignments[ao.Col] = ao.Align
	}

	style := detectTableRowStyle(lines[0].content, lines[1].content, lines[2:])
	hadTrailingNL := lines[len(lines)-1].eol != ""
	serialized := serializeTable(headers, alignments, rows, style, le, hadTrailingNL)

	if bytes.Equal(raw[tblRange.Start:tblRange.End], serialized) {
		return noopResult(raw), nil
	}

	return splice(raw, []byteEdit{{
		Start:       tblRange.Start,
		End:         tblRange.End,
		Replacement: serialized,
	}})
}

func patchTableCommitRowOrder(raw []byte, lines []physLine, numBodyRows int, le string, order []int) (PatchResult, error) {
	if len(order) != numBodyRows {
		return PatchResult{}, fmt.Errorf("%w: commitRowOrder length %d != row count %d", ErrInvalidTargetIndex, len(order), numBodyRows)
	}
	seen := make([]bool, numBodyRows)
	identity := true
	for i, idx := range order {
		if idx < 0 || idx >= numBodyRows || seen[idx] {
			return PatchResult{}, fmt.Errorf("%w: invalid commitRowOrder index %d at %d", ErrInvalidTargetIndex, idx, i)
		}
		seen[idx] = true
		if idx != i {
			identity = false
		}
	}
	if identity {
		return noopResult(raw), nil
	}

	var buf bytes.Buffer
	for i, idx := range order {
		if i > 0 {
			buf.WriteString(le)
		}
		buf.WriteString(lines[2+idx].content)
	}
	buf.WriteString(lines[len(lines)-1].eol)

	return splice(raw, []byteEdit{{
		Start:       lines[2].start,
		End:         lines[len(lines)-1].end,
		Replacement: buf.Bytes(),
	}})
}

func patchTableCellsOnly(raw []byte, lines []physLine, numCols, numBodyRows int, edits []TableCellEdit) (PatchResult, error) {
	byLine := make(map[int][]TableCellEdit)
	lineOrder := make([]int, 0, len(edits))

	for _, ce := range edits {
		if ce.Col < 0 || ce.Col >= numCols {
			return PatchResult{}, fmt.Errorf("%w: col %d out of range [0,%d)", ErrInvalidTargetIndex, ce.Col, numCols)
		}
		var lineIdx int
		if ce.Row == -1 {
			lineIdx = 0
		} else if ce.Row >= 0 && ce.Row < numBodyRows {
			lineIdx = 2 + ce.Row
		} else {
			return PatchResult{}, fmt.Errorf("%w: row %d out of range [-1,%d)", ErrInvalidTargetIndex, ce.Row, numBodyRows)
		}
		if _, exists := byLine[lineIdx]; !exists {
			lineOrder = append(lineOrder, lineIdx)
		}
		byLine[lineIdx] = append(byLine[lineIdx], ce)
	}

	style := detectTableRowStyle(lines[0].content, lines[1].content, lines[2:])
	byteEdits := make([]byteEdit, 0, len(lineOrder))

	for _, lineIdx := range lineOrder {
		pl := lines[lineIdx]
		updated := patchSingleTableRowLine(pl.content, numCols, byLine[lineIdx], style)
		if updated == pl.content {
			continue
		}
		contentEnd := pl.end - len(pl.eol)
		byteEdits = append(byteEdits, byteEdit{
			Start:       pl.start,
			End:         contentEnd,
			Replacement: []byte(updated),
		})
	}

	return splice(raw, byteEdits)
}

func patchTableAlignmentsOnly(raw []byte, lines []physLine, curAligns []mdscan.TableAlign, alignOps []TableAlignOp) (PatchResult, error) {
	aligns := make([]mdscan.TableAlign, len(curAligns))
	copy(aligns, curAligns)

	for _, ao := range alignOps {
		if ao.Col < 0 || ao.Col >= len(aligns) {
			return PatchResult{}, fmt.Errorf("%w: align col %d out of range [0,%d)", ErrInvalidTargetIndex, ao.Col, len(aligns))
		}
		if !isValidTableAlign(ao.Align) {
			return PatchResult{}, fmt.Errorf("%w: alignment %q", ErrUnsupportedOp, ao.Align)
		}
		aligns[ao.Col] = ao.Align
	}

	style := detectTableRowStyle(lines[0].content, lines[1].content, lines[2:])
	delimLine := lines[1]
	newDelim := patchDelimiterRowLine(delimLine.content, aligns, style)
	if newDelim == delimLine.content {
		return noopResult(raw), nil
	}

	return splice(raw, []byteEdit{{
		Start:       delimLine.start,
		End:         delimLine.end - len(delimLine.eol),
		Replacement: []byte(newDelim),
	}})
}

type tableRowStyle struct {
	indent      string
	leadingPipe bool
	trailingPip bool
	spacePad    bool
	colWidths   []int
	paddedTable bool
}

func detectTableRowStyle(headerLine, delimLine string, bodyLines []physLine) tableRowStyle {
	trimmedLeft := strings.TrimLeft(headerLine, " \t")
	indent := headerLine[:len(headerLine)-len(trimmedLeft)]
	trimmed := strings.TrimRight(trimmedLeft, " \t")

	leadingPipe := strings.HasPrefix(trimmed, "|")
	trailingPipe := len(trimmed) > 1 && strings.HasSuffix(trimmed, "|") && !isEscapedStr(trimmed, len(trimmed)-1)

	slots := splitRowRawSlots(headerLine)
	spacePad := true
	if len(slots) > 0 {
		hasSpace := false
		for _, s := range slots {
			if strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") {
				hasSpace = true
				break
			}
		}
		spacePad = hasSpace
	}

	// Detect if table columns were padded uniformly across header/delim/body.
	delimSlots := splitRowRawSlots(delimLine)
	paddedTable := false
	colWidths := make([]int, len(slots))
	for i := range slots {
		w := len(strings.Trim(slots[i], " \t"))
		if w < 3 {
			w = 3
		}
		colWidths[i] = w
	}
	if len(delimSlots) == len(slots) && len(bodyLines) > 0 {
		firstBody := splitRowRawSlots(bodyLines[0].content)
		if len(firstBody) == len(slots) {
			allMatch := true
			for i := range slots {
				if len(slots[i]) != len(delimSlots[i]) || len(slots[i]) != len(firstBody[i]) {
					allMatch = false
					break
				}
			}
			if allMatch && len(slots) > 0 {
				paddedTable = true
				for i := range slots {
					w := len(strings.Trim(slots[i], " \t"))
					if spacePad && len(slots[i]) >= 2 {
						w = len(slots[i]) - 2
					}
					if w < 3 {
						w = 3
					}
					colWidths[i] = w
				}
			}
		}
	}

	return tableRowStyle{
		indent:      indent,
		leadingPipe: leadingPipe,
		trailingPip: trailingPipe,
		spacePad:    spacePad,
		colWidths:   colWidths,
		paddedTable: paddedTable,
	}
}

func patchSingleTableRowLine(line string, numCols int, edits []TableCellEdit, style tableRowStyle) string {
	trimmedLeft := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(trimmedLeft)]
	trimmedRight := strings.TrimRight(trimmedLeft, " \t")
	trailingWS := trimmedLeft[len(trimmedRight):]

	hasLeadPipe := strings.HasPrefix(trimmedRight, "|")
	hasTrailPipe := len(trimmedRight) > 1 && strings.HasSuffix(trimmedRight, "|") && !isEscapedStr(trimmedRight, len(trimmedRight)-1)

	slots := splitRowRawSlots(line)
	for len(slots) < numCols {
		if style.spacePad {
			slots = append(slots, "  ")
		} else {
			slots = append(slots, "")
		}
	}

	for _, ce := range edits {
		escaped := escapeTableCell(ce.Value)
		oldSlot := slots[ce.Col]
		if strings.Trim(oldSlot, " \t") == escaped {
			continue
		}
		if style.spacePad {
			// Preserve trailing padding if original slot was padded wider and new text fits.
			if len(oldSlot) >= len(escaped)+2 && strings.HasSuffix(oldSlot, "  ") {
				padRight := len(oldSlot) - 1 - len(escaped)
				slots[ce.Col] = " " + escaped + strings.Repeat(" ", padRight)
			} else {
				slots[ce.Col] = " " + escaped + " "
			}
		} else {
			slots[ce.Col] = escaped
		}
	}

	var sb strings.Builder
	sb.WriteString(indent)
	if hasLeadPipe || style.leadingPipe {
		sb.WriteByte('|')
	}
	for i, s := range slots {
		if i > 0 {
			sb.WriteByte('|')
		}
		sb.WriteString(s)
	}
	if hasTrailPipe || style.trailingPip {
		sb.WriteByte('|')
	}
	sb.WriteString(trailingWS)
	return sb.String()
}

func patchDelimiterRowLine(line string, aligns []mdscan.TableAlign, style tableRowStyle) string {
	trimmedLeft := strings.TrimLeft(line, " \t")
	indent := line[:len(line)-len(trimmedLeft)]
	trimmedRight := strings.TrimRight(trimmedLeft, " \t")
	trailingWS := trimmedLeft[len(trimmedRight):]

	hasLeadPipe := strings.HasPrefix(trimmedRight, "|")
	hasTrailPipe := len(trimmedRight) > 1 && strings.HasSuffix(trimmedRight, "|") && !isEscapedStr(trimmedRight, len(trimmedRight)-1)

	slots := splitRowRawSlots(line)
	for len(slots) < len(aligns) {
		slots = append(slots, " --- ")
	}

	for i, align := range aligns {
		oldSlot := slots[i]
		trimmedCell := strings.Trim(oldSlot, " \t")
		width := len(trimmedCell)
		if width < 3 {
			width = 3
		}
		token := formatAlignDashToken(align, width)
		if style.spacePad {
			slots[i] = " " + token + " "
		} else {
			slots[i] = token
		}
	}

	var sb strings.Builder
	sb.WriteString(indent)
	if hasLeadPipe || style.leadingPipe {
		sb.WriteByte('|')
	}
	for i, s := range slots {
		if i > 0 {
			sb.WriteByte('|')
		}
		sb.WriteString(s)
	}
	if hasTrailPipe || style.trailingPip {
		sb.WriteByte('|')
	}
	sb.WriteString(trailingWS)
	return sb.String()
}

func serializeTable(headers []string, aligns []mdscan.TableAlign, rows [][]string, style tableRowStyle, le string, trailingNL bool) []byte {
	numCols := len(headers)
	widths := make([]int, numCols)
	if style.paddedTable {
		for c := 0; c < numCols; c++ {
			w := len(headers[c])
			if w < 3 {
				w = 3
			}
			for _, r := range rows {
				if c < len(r) && len(r[c]) > w {
					w = len(r[c])
				}
			}
			widths[c] = w
		}
	}

	var buf bytes.Buffer
	writeRow := func(cells []string) {
		buf.WriteString(style.indent)
		if style.leadingPipe {
			buf.WriteByte('|')
		}
		for c := 0; c < numCols; c++ {
			if c > 0 {
				buf.WriteByte('|')
			}
			val := ""
			if c < len(cells) {
				val = cells[c]
			}
			if style.spacePad {
				buf.WriteByte(' ')
				buf.WriteString(val)
				if style.paddedTable && widths[c] > len(val) {
					buf.WriteString(strings.Repeat(" ", widths[c]-len(val)))
				}
				buf.WriteByte(' ')
			} else {
				buf.WriteString(val)
			}
		}
		if style.trailingPip {
			buf.WriteByte('|')
		}
	}

	writeRow(headers)
	buf.WriteString(le)

	// Delimiter row
	delimCells := make([]string, numCols)
	for c := 0; c < numCols; c++ {
		w := 3
		if style.paddedTable && widths[c] > w {
			w = widths[c]
		}
		delimCells[c] = formatAlignDashToken(aligns[c], w)
	}
	writeRow(delimCells)

	for _, r := range rows {
		buf.WriteString(le)
		writeRow(r)
	}

	if trailingNL {
		buf.WriteString(le)
	}
	return buf.Bytes()
}

func formatTableRow(cells []string, style tableRowStyle) string {
	var sb strings.Builder
	sb.WriteString(style.indent)
	if style.leadingPipe {
		sb.WriteByte('|')
	}
	for c, val := range cells {
		if c > 0 {
			sb.WriteByte('|')
		}
		if style.spacePad {
			sb.WriteByte(' ')
			sb.WriteString(val)
			if style.paddedTable && c < len(style.colWidths) && style.colWidths[c] > len(val) {
				sb.WriteString(strings.Repeat(" ", style.colWidths[c]-len(val)))
			}
			sb.WriteByte(' ')
		} else {
			sb.WriteString(val)
		}
	}
	if style.trailingPip {
		sb.WriteByte('|')
	}
	return sb.String()
}

func formatAlignDashToken(align mdscan.TableAlign, width int) string {
	if width < 3 {
		width = 3
	}
	switch align {
	case mdscan.TableAlignLeft:
		return ":" + strings.Repeat("-", width-1)
	case mdscan.TableAlignRight:
		return strings.Repeat("-", width-1) + ":"
	case mdscan.TableAlignCenter:
		if width < 3 {
			width = 3
		}
		return ":" + strings.Repeat("-", width-2) + ":"
	default:
		return strings.Repeat("-", width)
	}
}

func splitRowRawSlots(line string) []string {
	b := strings.Trim(line, " \t")
	if len(b) == 0 {
		return nil
	}
	if b[0] == '|' {
		b = b[1:]
	}
	if len(b) > 0 && b[len(b)-1] == '|' && !isEscapedStr(b, len(b)-1) {
		b = b[:len(b)-1]
	}

	var slots []string
	start := 0
	for i := 0; i < len(b); {
		if b[i] == '`' {
			tickLen := 0
			for i+tickLen < len(b) && b[i+tickLen] == '`' {
				tickLen++
			}
			if closePos := findClosingBackticksStr(b, i+tickLen, tickLen); closePos >= 0 {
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
			slots = append(slots, b[start:i])
			start = i + 1
		}
		i++
	}
	slots = append(slots, b[start:])
	return slots
}

// escapeTableCell escapes unescaped '|' outside inline code spans (`...`)
// and converts raw newlines to <br>, while preserving existing <br> and \|.
func escapeTableCell(val string) string {
	s := strings.ReplaceAll(val, "\r\n", "<br>")
	s = strings.ReplaceAll(s, "\n", "<br>")

	var sb strings.Builder
	sb.Grow(len(s) + 4)

	for i := 0; i < len(s); {
		if s[i] == '`' {
			tickLen := 0
			for i+tickLen < len(s) && s[i+tickLen] == '`' {
				tickLen++
			}
			if closePos := findClosingBackticksStr(s, i+tickLen, tickLen); closePos >= 0 {
				sb.WriteString(s[i : closePos+tickLen])
				i = closePos + tickLen
				continue
			}
			sb.WriteString(s[i : i+tickLen])
			i += tickLen
			continue
		}
		if s[i] == '\\' && i+1 < len(s) {
			sb.WriteByte('\\')
			sb.WriteByte(s[i+1])
			i += 2
			continue
		}
		if s[i] == '|' {
			sb.WriteString(`\|`)
			i++
			continue
		}
		sb.WriteByte(s[i])
		i++
	}

	return strings.Trim(sb.String(), " \t")
}

func findClosingBackticksStr(s string, from int, tickLen int) int {
	for i := from; i < len(s); {
		if s[i] == '`' {
			run := 0
			for i+run < len(s) && s[i+run] == '`' {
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

func isEscapedStr(s string, idx int) bool {
	bs := 0
	for i := idx - 1; i >= 0 && s[i] == '\\'; i-- {
		bs++
	}
	return bs%2 == 1
}

func normalizeNewRowCells(cells []string, numCols int) []string {
	out := make([]string, numCols)
	for i := 0; i < numCols && i < len(cells); i++ {
		out[i] = escapeTableCell(cells[i])
	}
	return out
}

func isValidTableAlign(a mdscan.TableAlign) bool {
	switch a {
	case mdscan.TableAlignNone, mdscan.TableAlignLeft, mdscan.TableAlignCenter, mdscan.TableAlignRight:
		return true
	default:
		return false
	}
}

func insertStringAt(s []string, idx int, val string) []string {
	s = append(s, "")
	copy(s[idx+1:], s[idx:])
	s[idx] = val
	return s
}

func insertAlignAt(s []mdscan.TableAlign, idx int, val mdscan.TableAlign) []mdscan.TableAlign {
	s = append(s, "")
	copy(s[idx+1:], s[idx:])
	s[idx] = val
	return s
}

func moveString(s []string, from, to int) []string {
	val := s[from]
	s = append(s[:from], s[from+1:]...)
	return insertStringAt(s, to, val)
}

func moveAlign(s []mdscan.TableAlign, from, to int) []mdscan.TableAlign {
	val := s[from]
	s = append(s[:from], s[from+1:]...)
	return insertAlignAt(s, to, val)
}
