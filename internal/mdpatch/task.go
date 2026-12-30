package mdpatch

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/antigravity/mdui/internal/mdscan"
)

func applyToggleTask(raw []byte, doc *mdscan.ParsedDocument, op ToggleTaskOp) (PatchResult, error) {
	if doc == nil || op.TaskBlockID == "" {
		return PatchResult{}, ErrBlockNotFound
	}

	r, ok := doc.TaskMarkerIndex[op.TaskBlockID]
	if !ok {
		if _, exists := doc.RangeIndex[op.TaskBlockID]; exists {
			return PatchResult{}, fmt.Errorf("%w: %s is not a task item", ErrInvalidBlockKind, op.TaskBlockID)
		}
		return PatchResult{}, fmt.Errorf("%w: %s", ErrBlockNotFound, op.TaskBlockID)
	}

	if r.Start < 0 || r.End != r.Start+3 || r.End > len(raw) {
		return PatchResult{}, fmt.Errorf("%w: invalid task marker range for %s", ErrOverlappingEdits, op.TaskBlockID)
	}
	if raw[r.Start] != '[' || raw[r.End-1] != ']' {
		return PatchResult{}, fmt.Errorf("%w: unexpected task marker bytes at %s", ErrInvalidBlockKind, op.TaskBlockID)
	}

	target := byte(' ')
	if op.Checked {
		target = 'x'
	}

	cur := raw[r.Start+1]
	if cur == target {
		return noopResult(raw), nil
	}

	return splice(raw, []byteEdit{{
		Start:       r.Start + 1,
		End:         r.Start + 2,
		Replacement: []byte{target},
	}})
}

func resolveKanbanSections(doc *mdscan.ParsedDocument, headingLevel int) []mdscan.KanbanSection {
	if doc == nil {
		return nil
	}
	if headingLevel == 0 {
		return doc.KanbanSections
	}
	if doc.KanbanByLevel != nil {
		if secs, ok := doc.KanbanByLevel[headingLevel]; ok {
			return secs
		}
	}
	return mdscan.BuildKanbanSectionsForLevel(doc.Blocks, headingLevel)
}

func applyMoveKanbanTask(raw []byte, doc *mdscan.ParsedDocument, op MoveKanbanTaskOp) (PatchResult, error) {
	if doc == nil || op.TaskBlockID == "" || op.TargetHeadingBlockID == "" {
		return PatchResult{}, ErrBlockNotFound
	}
	if op.HeadingLevel < 0 || op.HeadingLevel > 6 {
		return PatchResult{}, fmt.Errorf("%w: headingLevel %d out of range [0,6]", ErrInvalidArgument, op.HeadingLevel)
	}

	srcRange, ok := doc.RangeIndex[op.TaskBlockID]
	if !ok {
		return PatchResult{}, fmt.Errorf("%w: task %s", ErrBlockNotFound, op.TaskBlockID)
	}

	sections := resolveKanbanSections(doc, op.HeadingLevel)

	// Verify TaskBlockID is a top-level task in resolved Kanban sections.
	srcSecIdx := -1
	srcTaskIdx := -1
	for si := range sections {
		sec := &sections[si]
		for ti, tid := range sec.TaskIDs {
			if tid == op.TaskBlockID {
				srcSecIdx = si
				srcTaskIdx = ti
				break
			}
		}
		if srcSecIdx >= 0 {
			break
		}
	}
	if srcSecIdx < 0 {
		return PatchResult{}, fmt.Errorf("%w: %s is not a top-level Kanban task", ErrInvalidBlockKind, op.TaskBlockID)
	}

	// Locate TargetHeadingBlockID: prefer matching KanbanSection, otherwise synthesize
	// boundaries from a valid BlockKindHeading in doc.Blocks.
	var targetSec *mdscan.KanbanSection
	targetSecIdx := -1
	for si := range sections {
		if sections[si].HeadingBlockID == op.TargetHeadingBlockID {
			targetSec = &sections[si]
			targetSecIdx = si
			break
		}
	}

	if targetSec == nil {
		synth, err := synthesizeKanbanSection(doc, op.TargetHeadingBlockID)
		if err != nil {
			return PatchResult{}, err
		}
		targetSec = synth
	}

	targetTaskCount := len(targetSec.TaskIDs)
	if op.TargetIndex < 0 || op.TargetIndex > targetTaskCount {
		return PatchResult{}, fmt.Errorf("%w: target index %d out of range [0,%d]", ErrInvalidTargetIndex, op.TargetIndex, targetTaskCount)
	}

	// Same-section no-op check: moving task before itself (srcTaskIdx) or
	// immediately after itself (srcTaskIdx+1) leaves order identical.
	if targetSecIdx == srcSecIdx && (op.TargetIndex == srcTaskIdx || op.TargetIndex == srcTaskIdx+1) {
		return noopResult(raw), nil
	}

	if srcRange.Start < 0 || srcRange.End < srcRange.Start || srcRange.End > len(raw) {
		return PatchResult{}, fmt.Errorf("%w: invalid source task range", ErrOverlappingEdits)
	}

	le := lineEndingForDoc(doc)
	taskBytes := copyBytes(raw[srcRange.Start:srcRange.End])

	// Determine target list marker if target section already has tasks.
	if targetTaskCount > 0 {
		refIdx := op.TargetIndex
		if refIdx >= targetTaskCount {
			refIdx = targetTaskCount - 1
		}
		if refMark, hasMark := findTaskListMarker(doc, raw, targetSec.TaskIDs[refIdx]); hasMark {
			adjustLeadingListMarker(taskBytes, refMark)
		}
	}

	// Determine insertion byte offset on raw.
	var insPos int
	var prependLE bool
	var ensureTrailingLE = true
	var trimTrailingLEAtEOF bool

	if targetTaskCount > 0 {
		if op.TargetIndex < targetTaskCount {
			targetTaskRange, ok := doc.RangeIndex[targetSec.TaskIDs[op.TargetIndex]]
			if !ok {
				return PatchResult{}, fmt.Errorf("%w: target task %s", ErrBlockNotFound, targetSec.TaskIDs[op.TargetIndex])
			}
			insPos = targetTaskRange.Start
		} else {
			lastTaskRange, ok := doc.RangeIndex[targetSec.TaskIDs[targetTaskCount-1]]
			if !ok {
				return PatchResult{}, fmt.Errorf("%w: target task %s", ErrBlockNotFound, targetSec.TaskIDs[targetTaskCount-1])
			}
			insPos = lastTaskRange.End
			if insPos > 0 && raw[insPos-1] != '\n' {
				prependLE = true
			}
			if insPos == len(raw) && !doc.Style.TrailingNewline {
				ensureTrailingLE = false
				trimTrailingLEAtEOF = true
			}
		}
	} else {
		// Target heading has no existing tasks: insert after HeaderNoteIDs and before FooterNoteIDs.
		anchorID := targetSec.HeadingBlockID
		if len(targetSec.HeaderNoteIDs) > 0 {
			anchorID = targetSec.HeaderNoteIDs[len(targetSec.HeaderNoteIDs)-1]
		}
		anchorRange, ok := doc.RangeIndex[anchorID]
		if !ok {
			return PatchResult{}, fmt.Errorf("%w: anchor %s", ErrBlockNotFound, anchorID)
		}
		insPos = anchorRange.End
		// Add a blank line separator after the heading / header note when inserting a new list,
		// unless there is already a blank line ending right at insPos.
		if !endsWithBlankLine(raw[:insPos]) {
			prependLE = true
		}
		if insPos == len(raw) && !doc.Style.TrailingNewline {
			ensureTrailingLE = false
			trimTrailingLEAtEOF = true
		}
	}

	var insBuf bytes.Buffer
	if prependLE {
		// If raw[insPos-1] != '\n' we need one LE to terminate the preceding line plus
		// blank-line separation if inserting into an empty section; otherwise one LE.
		if insPos > 0 && raw[insPos-1] != '\n' {
			insBuf.WriteString(le)
		}
		if targetTaskCount == 0 {
			insBuf.WriteString(le)
		}
	}

	payload := taskBytes
	if trimTrailingLEAtEOF {
		payload = trimTrailingLineEnding(payload)
	} else if ensureTrailingLE && (len(payload) == 0 || payload[len(payload)-1] != '\n') {
		payload = append(payload, le...)
	}
	insBuf.Write(payload)

	// Cut source task range. If source task sat at EOF without trailing newline and
	// we are inserting elsewhere, also clean up any dangling newline? No: keep
	// surrounding lines outside srcRange untouched unless srcRange has no EOL and
	// preceding line does; raw[srcRange.Start:srcRange.End] already starts at lineStart.
	cutEdit := byteEdit{
		Start:       srcRange.Start,
		End:         srcRange.End,
		Replacement: nil,
	}
	insEdit := byteEdit{
		Start:       insPos,
		End:         insPos,
		Replacement: insBuf.Bytes(),
	}

	return splice(raw, []byteEdit{cutEdit, insEdit})
}

func applyAddKanbanTask(raw []byte, doc *mdscan.ParsedDocument, op AddKanbanTaskOp) (PatchResult, error) {
	if doc == nil || op.TargetHeadingBlockID == "" {
		return PatchResult{}, ErrBlockNotFound
	}
	if op.HeadingLevel < 0 || op.HeadingLevel > 6 {
		return PatchResult{}, fmt.Errorf("%w: headingLevel %d out of range [0,6]", ErrInvalidArgument, op.HeadingLevel)
	}
	if strings.ContainsAny(op.Title, "\r\n") {
		return PatchResult{}, fmt.Errorf("%w: task title must be single-line", ErrInvalidArgument)
	}
	title := strings.TrimSpace(op.Title)
	if title == "" {
		return PatchResult{}, fmt.Errorf("%w: task title must not be blank", ErrInvalidArgument)
	}

	sections := resolveKanbanSections(doc, op.HeadingLevel)
	var targetSec *mdscan.KanbanSection
	for si := range sections {
		if sections[si].HeadingBlockID == op.TargetHeadingBlockID {
			targetSec = &sections[si]
			break
		}
	}
	if targetSec == nil {
		synth, err := synthesizeKanbanSection(doc, op.TargetHeadingBlockID)
		if err != nil {
			return PatchResult{}, err
		}
		targetSec = synth
	}

	targetTaskCount := len(targetSec.TaskIDs)
	targetIdx := op.TargetIndex
	if targetIdx == -1 {
		targetIdx = targetTaskCount
	}
	if targetIdx < 0 || targetIdx > targetTaskCount {
		return PatchResult{}, fmt.Errorf("%w: target index %d out of range [0,%d]", ErrInvalidTargetIndex, op.TargetIndex, targetTaskCount)
	}

	mark := doc.Style.PreferredListMark
	if mark != '-' && mark != '*' && mark != '+' {
		mark = '-'
	}
	if targetTaskCount > 0 {
		refIdx := targetIdx
		if refIdx >= targetTaskCount {
			refIdx = targetTaskCount - 1
		}
		if refMark, hasMark := findTaskListMarker(doc, raw, targetSec.TaskIDs[refIdx]); hasMark {
			mark = refMark
		}
	}

	le := lineEndingForDoc(doc)
	taskBytes := []byte(fmt.Sprintf("%c [ ] %s", mark, title))

	var insPos int
	var prependLE bool
	ensureTrailingLE := true
	trimTrailingLEAtEOF := false

	if targetTaskCount > 0 {
		if targetIdx < targetTaskCount {
			targetTaskRange, ok := doc.RangeIndex[targetSec.TaskIDs[targetIdx]]
			if !ok {
				return PatchResult{}, fmt.Errorf("%w: target task %s", ErrBlockNotFound, targetSec.TaskIDs[targetIdx])
			}
			insPos = targetTaskRange.Start
		} else {
			lastTaskRange, ok := doc.RangeIndex[targetSec.TaskIDs[targetTaskCount-1]]
			if !ok {
				return PatchResult{}, fmt.Errorf("%w: target task %s", ErrBlockNotFound, targetSec.TaskIDs[targetTaskCount-1])
			}
			insPos = lastTaskRange.End
			if insPos > 0 && raw[insPos-1] != '\n' {
				prependLE = true
			}
			if insPos == len(raw) && !doc.Style.TrailingNewline {
				ensureTrailingLE = false
				trimTrailingLEAtEOF = true
			}
		}
	} else {
		anchorID := targetSec.HeadingBlockID
		if len(targetSec.HeaderNoteIDs) > 0 {
			anchorID = targetSec.HeaderNoteIDs[len(targetSec.HeaderNoteIDs)-1]
		}
		anchorRange, ok := doc.RangeIndex[anchorID]
		if !ok {
			return PatchResult{}, fmt.Errorf("%w: anchor %s", ErrBlockNotFound, anchorID)
		}
		insPos = anchorRange.End
		if !endsWithBlankLine(raw[:insPos]) {
			prependLE = true
		}
		if insPos == len(raw) && !doc.Style.TrailingNewline {
			ensureTrailingLE = false
			trimTrailingLEAtEOF = true
		}
	}

	var insBuf bytes.Buffer
	if prependLE {
		if insPos > 0 && raw[insPos-1] != '\n' {
			insBuf.WriteString(le)
		}
		if targetTaskCount == 0 {
			insBuf.WriteString(le)
		}
	}

	payload := taskBytes
	if trimTrailingLEAtEOF {
		payload = trimTrailingLineEnding(payload)
	} else if ensureTrailingLE && (len(payload) == 0 || payload[len(payload)-1] != '\n') {
		payload = append(payload, le...)
	}
	insBuf.Write(payload)

	return splice(raw, []byteEdit{{
		Start:       insPos,
		End:         insPos,
		Replacement: insBuf.Bytes(),
	}})
}

func applyAddKanbanColumn(raw []byte, doc *mdscan.ParsedDocument, op AddKanbanColumnOp) (PatchResult, error) {
	if doc == nil {
		return PatchResult{}, ErrBlockNotFound
	}
	if strings.ContainsAny(op.Title, "\r\n") {
		return PatchResult{}, fmt.Errorf("%w: column title must be single-line", ErrInvalidArgument)
	}
	title := strings.TrimSpace(op.Title)
	if title == "" {
		return PatchResult{}, fmt.Errorf("%w: column title must not be blank", ErrInvalidArgument)
	}

	level := op.Level
	if level == 0 {
		if len(doc.KanbanSections) > 0 && doc.KanbanSections[0].Level >= 1 && doc.KanbanSections[0].Level <= 6 {
			level = doc.KanbanSections[0].Level
		} else {
			level = 2
		}
	}
	if level < 1 || level > 6 {
		return PatchResult{}, fmt.Errorf("%w: column level %d out of range [1,6]", ErrInvalidArgument, level)
	}

	headingLine := strings.Repeat("#", level) + " " + title
	if op.AfterHeadingBlockID == "" {
		return applyAppendMarkdownSnippet(raw, doc, AppendMarkdownSnippetOp{
			SnippetMarkdown: headingLine,
		})
	}

	afterIdx := -1
	for i := range doc.Blocks {
		if doc.Blocks[i].ID == op.AfterHeadingBlockID {
			afterIdx = i
			break
		}
	}
	if afterIdx < 0 {
		return PatchResult{}, fmt.Errorf("%w: heading %s", ErrBlockNotFound, op.AfterHeadingBlockID)
	}
	afterBlk := &doc.Blocks[afterIdx]
	if afterBlk.Kind != mdscan.BlockKindHeading || afterBlk.Heading == nil {
		return PatchResult{}, fmt.Errorf("%w: %s is not a heading", ErrInvalidBlockKind, op.AfterHeadingBlockID)
	}

	afterLevel := afterBlk.Heading.Level
	scopeEnd := afterIdx + 1
	for scopeEnd < len(doc.Blocks) {
		nb := &doc.Blocks[scopeEnd]
		if nb.Kind == mdscan.BlockKindThematicBreak {
			break
		}
		if nb.Kind == mdscan.BlockKindHeading && nb.Heading != nil && nb.Heading.Level <= afterLevel {
			break
		}
		scopeEnd++
	}
	lastBlk := &doc.Blocks[scopeEnd-1]
	lastRange, ok := doc.RangeIndex[lastBlk.ID]
	if !ok {
		return PatchResult{}, fmt.Errorf("%w: missing range for %s", ErrBlockNotFound, lastBlk.ID)
	}

	insPos := lastRange.End
	if insPos == len(raw) {
		return applyAppendMarkdownSnippet(raw, doc, AppendMarkdownSnippetOp{
			SnippetMarkdown: headingLine,
		})
	}

	le := lineEndingForDoc(doc)
	var buf bytes.Buffer
	if insPos > 0 && raw[insPos-1] != '\n' {
		buf.WriteString(le)
	}
	if !endsWithBlankLine(raw[:insPos]) {
		buf.WriteString(le)
	}
	buf.WriteString(headingLine)
	buf.WriteString(le)
	if raw[insPos] != '\n' && raw[insPos] != '\r' {
		buf.WriteString(le)
	}

	return splice(raw, []byteEdit{{
		Start:       insPos,
		End:         insPos,
		Replacement: buf.Bytes(),
	}})
}

func synthesizeKanbanSection(doc *mdscan.ParsedDocument, headingID mdscan.BlockID) (*mdscan.KanbanSection, error) {
	headingIdx := -1
	for i := range doc.Blocks {
		if doc.Blocks[i].ID == headingID {
			headingIdx = i
			break
		}
	}
	if headingIdx < 0 {
		if _, exists := doc.RangeIndex[headingID]; exists {
			return nil, fmt.Errorf("%w: %s is not a heading", ErrInvalidBlockKind, headingID)
		}
		return nil, fmt.Errorf("%w: heading %s", ErrBlockNotFound, headingID)
	}

	hb := &doc.Blocks[headingIdx]
	if hb.Kind != mdscan.BlockKindHeading || hb.Heading == nil {
		return nil, fmt.Errorf("%w: %s is not a heading", ErrInvalidBlockKind, headingID)
	}

	sec := &mdscan.KanbanSection{
		HeadingBlockID: hb.ID,
		Level:          hb.Heading.Level,
		Title:          hb.Heading.Text,
	}
	seenTaskList := false
	for j := headingIdx + 1; j < len(doc.Blocks); j++ {
		nb := &doc.Blocks[j]
		if nb.Kind == mdscan.BlockKindThematicBreak {
			break
		}
		if nb.Kind == mdscan.BlockKindHeading && nb.Heading != nil && nb.Heading.Level <= hb.Heading.Level {
			break
		}
		if nb.Kind == mdscan.BlockKindList && nb.List != nil && nb.List.HasTasks {
			seenTaskList = true
			for _, t := range nb.List.TaskItems {
				sec.TaskIDs = append(sec.TaskIDs, t.ID)
			}
		} else if !seenTaskList {
			sec.HeaderNoteIDs = append(sec.HeaderNoteIDs, nb.ID)
		} else {
			sec.FooterNoteIDs = append(sec.FooterNoteIDs, nb.ID)
		}
	}
	return sec, nil
}

func findTaskListMarker(doc *mdscan.ParsedDocument, raw []byte, taskID mdscan.BlockID) (byte, bool) {
	for i := range doc.Blocks {
		b := &doc.Blocks[i]
		if b.List != nil {
			for _, t := range b.List.TaskItems {
				if t.ID == taskID {
					if t.ListMark == '-' || t.ListMark == '*' || t.ListMark == '+' {
						return t.ListMark, true
					}
				}
			}
		}
	}
	if r, ok := doc.RangeIndex[taskID]; ok && r.Start >= 0 && r.End <= len(raw) {
		for p := r.Start; p < r.End; p++ {
			c := raw[p]
			if c == ' ' || c == '\t' {
				continue
			}
			if c == '-' || c == '*' || c == '+' {
				return c, true
			}
			break
		}
	}
	return 0, false
}

func adjustLeadingListMarker(taskBytes []byte, targetMark byte) {
	if targetMark != '-' && targetMark != '*' && targetMark != '+' {
		return
	}
	for i := 0; i < len(taskBytes); i++ {
		c := taskBytes[i]
		if c == ' ' || c == '\t' {
			continue
		}
		if c == '-' || c == '*' || c == '+' {
			taskBytes[i] = targetMark
		}
		return
	}
}

func endsWithBlankLine(b []byte) bool {
	if len(b) >= 2 && b[len(b)-1] == '\n' && b[len(b)-2] == '\n' {
		return true
	}
	if len(b) >= 4 && b[len(b)-1] == '\n' && b[len(b)-2] == '\r' && b[len(b)-3] == '\n' && b[len(b)-4] == '\r' {
		return true
	}
	return false
}

func trimTrailingLineEnding(b []byte) []byte {
	b = bytes.TrimSuffix(b, []byte("\n"))
	b = bytes.TrimSuffix(b, []byte("\r"))
	return b
}
