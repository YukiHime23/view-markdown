package mdpatch

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/antigravity/mdui/internal/mdscan"
)

func applyPatchStructuredSection(raw []byte, doc *mdscan.ParsedDocument, op PatchStructuredSectionOp) (PatchResult, error) {
	if doc == nil || op.HeadingBlockID == "" {
		return PatchResult{}, ErrBlockNotFound
	}

	if op.Title != nil && strings.ContainsAny(*op.Title, "\r\n") {
		return PatchResult{}, fmt.Errorf("%w: section title must be single-line", ErrInvalidArgument)
	}
	if op.KeyValues != nil {
		for _, kv := range *op.KeyValues {
			if strings.TrimSpace(kv.Key) == "" || strings.ContainsAny(kv.Key, "\r\n") {
				return PatchResult{}, fmt.Errorf("%w: invalid section key %q", ErrInvalidArgument, kv.Key)
			}
		}
	}

	headingBlk, sec, err := locateStructuredSection(doc, op.HeadingBlockID)
	if err != nil {
		return PatchResult{}, err
	}

	hRange, ok := doc.RangeIndex[sec.HeadingBlockID]
	if !ok {
		return PatchResult{}, fmt.Errorf("%w: missing range for %s", ErrBlockNotFound, sec.HeadingBlockID)
	}

	le := lineEndingForDoc(doc)
	var edits []byteEdit

	if op.Title != nil {
		newHeadingBytes := buildPatchedHeadingBytes(raw[hRange.Start:hRange.End], headingBlk.Heading, *op.Title, le)
		if !bytes.Equal(raw[hRange.Start:hRange.End], newHeadingBytes) {
			edits = append(edits, byteEdit{
				Start:       hRange.Start,
				End:         hRange.End,
				Replacement: newHeadingBytes,
			})
		}
	}

	hasOrigAttr := sec.AttrListBlockID != ""
	hasOrigBody := len(sec.BodyBlockIDs) > 0

	var attrRange mdscan.ByteRange
	if hasOrigAttr {
		r, ok := doc.RangeIndex[sec.AttrListBlockID]
		if !ok {
			return PatchResult{}, fmt.Errorf("%w: missing range for attr list %s", ErrBlockNotFound, sec.AttrListBlockID)
		}
		attrRange = r
	}

	var bodyRange mdscan.ByteRange
	if hasOrigBody {
		firstR, ok1 := doc.RangeIndex[sec.BodyBlockIDs[0]]
		lastR, ok2 := doc.RangeIndex[sec.BodyBlockIDs[len(sec.BodyBlockIDs)-1]]
		if !ok1 || !ok2 {
			return PatchResult{}, fmt.Errorf("%w: missing range for section body", ErrBlockNotFound)
		}
		bodyRange = mdscan.ByteRange{Start: firstR.Start, End: lastR.End}
	}

	mark := doc.Style.PreferredListMark
	if mark != '-' && mark != '*' && mark != '+' {
		mark = '-'
	}
	defaultBold := false
	if len(sec.KeyValues) > 0 {
		if m := sec.KeyValues[0].ListMark; m == '-' || m == '*' || m == '+' {
			mark = m
		}
		for _, kv := range sec.KeyValues {
			if kv.BoldKey {
				defaultBold = true
				break
			}
		}
	}

	if op.KeyValues != nil {
		for _, kv := range *op.KeyValues {
			bold := defaultBold
			if kv.BoldKey != nil {
				bold = *kv.BoldKey
			}
			if bold {
				if strings.Contains(kv.Key, "**") {
					return PatchResult{}, fmt.Errorf("%w: bold section key %q must not contain '**'", ErrInvalidArgument, kv.Key)
				}
			} else {
				if strings.ContainsRune(kv.Key, ':') {
					return PatchResult{}, fmt.Errorf("%w: unbolded section key %q must not contain ':'", ErrInvalidArgument, kv.Key)
				}
			}
		}
	}

	var kvStr string
	wantKV := false
	if op.KeyValues != nil && len(*op.KeyValues) > 0 {
		wantKV = true
		kvStr = formatSectionKeyValues(*op.KeyValues, mark, defaultBold, le)
	}

	var bodyTrimmed []byte
	wantBody := false
	if op.BodyMarkdown != nil {
		bodyTrimmed = trimOuterBlankLines([]byte(normalizeToLineEnding(*op.BodyMarkdown, le)))
		wantBody = len(bodyTrimmed) > 0
	}

	// Build non-overlapping edits for KeyValues and BodyMarkdown strictly at >= hRange.End.
	switch {
	case op.KeyValues == nil && op.BodyMarkdown == nil:
		// Title-only patch.

	case op.KeyValues != nil && op.BodyMarkdown == nil:
		if hasOrigAttr {
			if wantKV {
				rep := []byte(kvStr)
				if bytes.HasSuffix(raw[attrRange.Start:attrRange.End], []byte("\n")) {
					rep = append(rep, le...)
				}
				edits = append(edits, byteEdit{Start: attrRange.Start, End: attrRange.End, Replacement: rep})
			} else {
				delStart := deleteSpanStart(raw, hRange.End, attrRange, hasOrigBody)
				edits = append(edits, byteEdit{Start: delStart, End: attrRange.End, Replacement: nil})
			}
		} else if wantKV {
			ins := formatInsertionAfterAnchor(raw, hRange.End, []byte(kvStr), le, doc.Style.TrailingNewline)
			edits = append(edits, byteEdit{Start: hRange.End, End: hRange.End, Replacement: ins})
		}

	case op.KeyValues == nil && op.BodyMarkdown != nil:
		anchorEnd := hRange.End
		if hasOrigAttr {
			anchorEnd = attrRange.End
		}
		if hasOrigBody {
			if wantBody {
				rep := copyBytes(bodyTrimmed)
				if bytes.HasSuffix(raw[bodyRange.Start:bodyRange.End], []byte("\n")) {
					rep = append(rep, le...)
				}
				edits = append(edits, byteEdit{Start: bodyRange.Start, End: bodyRange.End, Replacement: rep})
			} else {
				delStart := deleteSpanStart(raw, anchorEnd, bodyRange, false)
				edits = append(edits, byteEdit{Start: delStart, End: bodyRange.End, Replacement: nil})
			}
		} else if wantBody {
			ins := formatInsertionAfterAnchor(raw, anchorEnd, bodyTrimmed, le, doc.Style.TrailingNewline)
			edits = append(edits, byteEdit{Start: anchorEnd, End: anchorEnd, Replacement: ins})
		}

	case op.KeyValues != nil && op.BodyMarkdown != nil:
		switch {
		case !hasOrigAttr && !hasOrigBody:
			combined := joinNonEmptySections([]byte(kvStr), bodyTrimmed, le)
			if len(combined) > 0 {
				ins := formatInsertionAfterAnchor(raw, hRange.End, combined, le, doc.Style.TrailingNewline)
				edits = append(edits, byteEdit{Start: hRange.End, End: hRange.End, Replacement: ins})
			}

		case hasOrigAttr && !hasOrigBody:
			combined := joinNonEmptySections([]byte(kvStr), bodyTrimmed, le)
			if len(combined) == 0 {
				delStart := deleteSpanStart(raw, hRange.End, attrRange, false)
				edits = append(edits, byteEdit{Start: delStart, End: attrRange.End, Replacement: nil})
			} else {
				rep := combined
				if attrRange.End < len(raw) || bytes.HasSuffix(raw[attrRange.Start:attrRange.End], []byte("\n")) || doc.Style.TrailingNewline {
					rep = append(rep, le...)
				}
				edits = append(edits, byteEdit{Start: attrRange.Start, End: attrRange.End, Replacement: rep})
			}

		case !hasOrigAttr && hasOrigBody:
			if !wantKV && !wantBody {
				delStart := deleteSpanStart(raw, hRange.End, bodyRange, false)
				edits = append(edits, byteEdit{Start: delStart, End: bodyRange.End, Replacement: nil})
			} else if wantKV && !wantBody {
				var buf bytes.Buffer
				if hRange.End > 0 && raw[hRange.End-1] != '\n' {
					buf.WriteString(le)
				}
				if !endsWithBlankLine(raw[:hRange.End]) {
					buf.WriteString(le)
				}
				buf.WriteString(kvStr)
				if bodyRange.End < len(raw) {
					buf.WriteString(le)
					if raw[bodyRange.End] != '\n' && raw[bodyRange.End] != '\r' {
						buf.WriteString(le)
					}
				} else if doc.Style.TrailingNewline {
					buf.WriteString(le)
				}
				edits = append(edits, byteEdit{Start: hRange.End, End: bodyRange.End, Replacement: buf.Bytes()})
			} else {
				if wantKV {
					ins := formatInsertionAfterAnchor(raw, hRange.End, []byte(kvStr), le, true)
					edits = append(edits, byteEdit{Start: hRange.End, End: hRange.End, Replacement: ins})
				}
				rep := copyBytes(bodyTrimmed)
				if bytes.HasSuffix(raw[bodyRange.Start:bodyRange.End], []byte("\n")) {
					rep = append(rep, le...)
				}
				edits = append(edits, byteEdit{Start: bodyRange.Start, End: bodyRange.End, Replacement: rep})
			}

		case hasOrigAttr && hasOrigBody:
			if !wantKV && !wantBody {
				delStart := deleteSpanStart(raw, hRange.End, attrRange, false)
				edits = append(edits, byteEdit{Start: delStart, End: bodyRange.End, Replacement: nil})
			} else {
				if wantKV {
					rep := []byte(kvStr)
					if wantBody || bodyRange.End < len(raw) || doc.Style.TrailingNewline {
						if bytes.HasSuffix(raw[attrRange.Start:attrRange.End], []byte("\n")) {
							rep = append(rep, le...)
						}
					}
					edits = append(edits, byteEdit{Start: attrRange.Start, End: attrRange.End, Replacement: rep})
				} else {
					delStart := deleteSpanStart(raw, hRange.End, attrRange, wantBody)
					edits = append(edits, byteEdit{Start: delStart, End: attrRange.End, Replacement: nil})
				}
				if wantBody {
					rep := copyBytes(bodyTrimmed)
					if bytes.HasSuffix(raw[bodyRange.Start:bodyRange.End], []byte("\n")) {
						rep = append(rep, le...)
					}
					edits = append(edits, byteEdit{Start: bodyRange.Start, End: bodyRange.End, Replacement: rep})
				} else {
					delStart := deleteSpanStart(raw, attrRange.End, bodyRange, false)
					edits = append(edits, byteEdit{Start: delStart, End: bodyRange.End, Replacement: nil})
				}
			}
		}
	}

	return splice(raw, edits)
}

func locateStructuredSection(doc *mdscan.ParsedDocument, headingID mdscan.BlockID) (*mdscan.Block, *mdscan.StructuredSection, error) {
	var headingBlk *mdscan.Block
	headingIdx := -1
	for i := range doc.Blocks {
		if doc.Blocks[i].ID == headingID {
			headingBlk = &doc.Blocks[i]
			headingIdx = i
			break
		}
	}
	if headingBlk == nil {
		return nil, nil, fmt.Errorf("%w: heading %s", ErrBlockNotFound, headingID)
	}
	if headingBlk.Kind != mdscan.BlockKindHeading || headingBlk.Heading == nil {
		return nil, nil, fmt.Errorf("%w: %s is not a heading", ErrInvalidBlockKind, headingID)
	}

	for gi := range doc.StructuredSectionGroups {
		grp := &doc.StructuredSectionGroups[gi]
		for si := range grp.Sections {
			if grp.Sections[si].HeadingBlockID == headingID {
				secCopy := grp.Sections[si]
				return headingBlk, &secCopy, nil
			}
		}
	}

	// Synthesize section bounds if heading exists outside a StructuredSectionGroup.
	lvl := headingBlk.Heading.Level
	sec := &mdscan.StructuredSection{
		HeadingBlockID: headingBlk.ID,
		Level:          lvl,
		Title:          headingBlk.Heading.Text,
	}
	for j := headingIdx + 1; j < len(doc.Blocks); j++ {
		nb := &doc.Blocks[j]
		if nb.Kind == mdscan.BlockKindThematicBreak {
			break
		}
		if nb.Kind == mdscan.BlockKindHeading && nb.Heading != nil && nb.Heading.Level <= lvl {
			break
		}
		sec.BodyBlockIDs = append(sec.BodyBlockIDs, nb.ID)
	}
	return headingBlk, sec, nil
}

func buildPatchedHeadingBytes(orig []byte, hb *mdscan.HeadingBlock, rawTitle string, le string) []byte {
	title := strings.TrimSpace(rawTitle)
	endedNL := len(orig) > 0 && orig[len(orig)-1] == '\n'

	if hb != nil && hb.Setext {
		lines := splitPhysicalLines(orig)
		if len(lines) >= 2 {
			underline := lines[len(lines)-1]
			var buf bytes.Buffer
			buf.WriteString(title)
			buf.WriteString(le)
			buf.WriteString(underline.content)
			if endedNL {
				buf.WriteString(le)
			}
			return buf.Bytes()
		}
	}

	// ATX heading: preserve leading spaces (up to 3) and exact '#' count.
	pos := 0
	for pos < len(orig) && pos < 3 && orig[pos] == ' ' {
		pos++
	}
	leadSpaces := string(orig[:pos])
	hashesStart := pos
	for pos < len(orig) && orig[pos] == '#' {
		pos++
	}
	hashes := string(orig[hashesStart:pos])
	if hashes == "" && hb != nil && hb.Level >= 1 && hb.Level <= 6 {
		hashes = strings.Repeat("#", hb.Level)
	}

	var buf bytes.Buffer
	buf.WriteString(leadSpaces)
	buf.WriteString(hashes)
	if title != "" {
		buf.WriteByte(' ')
		buf.WriteString(title)
	}
	if endedNL {
		buf.WriteString(le)
	}
	return buf.Bytes()
}

func formatSectionKeyValues(entries []SectionKeyValueEntry, mark byte, defaultBold bool, le string) string {
	lines := make([]string, 0, len(entries))
	for _, entry := range entries {
		bold := defaultBold
		if entry.BoldKey != nil {
			bold = *entry.BoldKey
		}
		k := strings.TrimSpace(entry.Key)
		v := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(entry.Value, "\r\n", " "), "\n", " "))
		if bold {
			if v == "" {
				lines = append(lines, fmt.Sprintf("%c **%s**:", mark, k))
			} else {
				lines = append(lines, fmt.Sprintf("%c **%s**: %s", mark, k, v))
			}
		} else {
			if v == "" {
				lines = append(lines, fmt.Sprintf("%c %s:", mark, k))
			} else {
				lines = append(lines, fmt.Sprintf("%c %s: %s", mark, k, v))
			}
		}
	}
	return strings.Join(lines, le)
}

func joinNonEmptySections(a, b []byte, le string) []byte {
	switch {
	case len(a) > 0 && len(b) > 0:
		out := make([]byte, 0, len(a)+len(le)*2+len(b))
		out = append(out, a...)
		out = append(out, le...)
		out = append(out, le...)
		out = append(out, b...)
		return out
	case len(a) > 0:
		return a
	case len(b) > 0:
		return b
	default:
		return nil
	}
}

func deleteSpanStart(raw []byte, prevEnd int, targetRange mdscan.ByteRange, hasFollowingInSameSection bool) int {
	if prevEnd <= targetRange.Start {
		if hasFollowingInSameSection || targetRange.End == len(raw) || raw[targetRange.End] == '\n' || raw[targetRange.End] == '\r' {
			return prevEnd
		}
	}
	return targetRange.Start
}

func formatInsertionAfterAnchor(raw []byte, anchorPos int, content []byte, le string, trailingNL bool) []byte {
	var buf bytes.Buffer
	if anchorPos > 0 && raw[anchorPos-1] != '\n' {
		buf.WriteString(le)
	}
	if !endsWithBlankLine(raw[:anchorPos]) {
		buf.WriteString(le)
	}
	buf.Write(content)
	if anchorPos < len(raw) {
		buf.WriteString(le)
		if raw[anchorPos] != '\n' && raw[anchorPos] != '\r' {
			buf.WriteString(le)
		}
	} else if trailingNL {
		buf.WriteString(le)
	}
	return buf.Bytes()
}
