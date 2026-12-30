package mdscan

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var (
	reBoldKeyBullet     = regexp.MustCompile(`^([ \t]*)([-*+])[ \t]+\*\*([^*\r\n:][^*\r\n]*?)\*\*[ \t]*:(?:[ \t]+(.*)|[ \t]*)$`)
	reUnboldedKeyBullet = regexp.MustCompile(`^([ \t]*)([-*+])[ \t]+([^:\r\n\[\]]+?)[ \t]*:(?:[ \t]+(.*)|[ \t]*)$`)
)

// ExtractStructuredSectionGroups detects contiguous sibling heading runs (H4 -> H3 -> H2)
// with leading "- Key: Value" or "- **Key**: Value" attribute lists in O(len(blocks)).
func ExtractStructuredSectionGroups(blocks []Block) []StructuredSectionGroup {
	if len(blocks) == 0 {
		return nil
	}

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

	type emittedGroup struct {
		firstBlockIdx int
		group         StructuredSectionGroup
	}

	consumed := make([]bool, len(blocks))
	var emitted []emittedGroup

	for _, seg := range segments {
		for k := 4; k >= 2; k-- {
			var curParentID BlockID
			curParentTitle := ""

			i := seg.start
			for i < seg.end {
				b := &blocks[i]
				if b.Kind == BlockKindHeading && b.Heading != nil && b.Heading.Level < k {
					curParentID = b.ID
					curParentTitle = b.Heading.Text
					i++
					continue
				}

				if consumed[i] || b.Kind != BlockKindHeading || b.Heading == nil || b.Heading.Level != k {
					i++
					continue
				}

				// Collect maximal contiguous run of unconsumed level-k headings under
				// the same enclosing parent heading (< k) within this segment.
				var runHeadingIdxs []int
				j := i
				for j < seg.end {
					nb := &blocks[j]
					if nb.Kind == BlockKindHeading && nb.Heading != nil && nb.Heading.Level < k {
						break
					}
					if !consumed[j] && nb.Kind == BlockKindHeading && nb.Heading != nil && nb.Heading.Level == k {
						runHeadingIdxs = append(runHeadingIdxs, j)
					}
					j++
				}
				runEndLimit := j

				sections := make([]StructuredSection, 0, len(runHeadingIdxs))
				type span struct{ start, end int }
				spans := make([]span, 0, len(runHeadingIdxs))
				hasAnyKV := false

				for _, hIdx := range runHeadingIdxs {
					hb := &blocks[hIdx]
					scopeEnd := hIdx + 1
					for scopeEnd < runEndLimit {
						if consumed[scopeEnd] {
							break
						}
						sb := &blocks[scopeEnd]
						if sb.Kind == BlockKindThematicBreak {
							break
						}
						if sb.Kind == BlockKindHeading && sb.Heading != nil && sb.Heading.Level <= k {
							break
						}
						scopeEnd++
					}

					sec := StructuredSection{
						HeadingBlockID: hb.ID,
						Level:          hb.Heading.Level,
						Title:          hb.Heading.Text,
					}

					bodyStartIdx := hIdx + 1
					if bodyStartIdx < scopeEnd {
						if kvs, ok := parseAttrListBlock(&blocks[bodyStartIdx]); ok {
							sec.AttrListBlockID = blocks[bodyStartIdx].ID
							sec.KeyValues = kvs
							hasAnyKV = true
							bodyStartIdx++
						}
					}

					if bodyStartIdx < scopeEnd {
						sec.BodyBlockIDs = make([]BlockID, 0, scopeEnd-bodyStartIdx)
						var bodyParts []string
						for bi := bodyStartIdx; bi < scopeEnd; bi++ {
							sec.BodyBlockIDs = append(sec.BodyBlockIDs, blocks[bi].ID)
							part := strings.TrimRight(normalizeEOL(blocks[bi].RawMarkdown), "\n")
							bodyParts = append(bodyParts, part)
						}
						sec.BodyMarkdown = strings.Join(bodyParts, "\n\n")
					}

					sections = append(sections, sec)
					spans = append(spans, span{start: hIdx, end: scopeEnd})
				}

				if (len(sections) >= 2 && hasAnyKV) || (len(sections) == 1 && sections[0].AttrListBlockID != "") {
					for _, sp := range spans {
						for idx := sp.start; idx < sp.end; idx++ {
							consumed[idx] = true
						}
					}
					emitted = append(emitted, emittedGroup{
						firstBlockIdx: runHeadingIdxs[0],
						group: StructuredSectionGroup{
							ParentTitle:     curParentTitle,
							ParentHeadingID: curParentID,
							Level:           k,
							Sections:        sections,
						},
					})
				}

				i = runEndLimit
			}
		}
	}

	if len(emitted) == 0 {
		return nil
	}

	sort.Slice(emitted, func(i, j int) bool {
		return emitted[i].firstBlockIdx < emitted[j].firstBlockIdx
	})

	groups := make([]StructuredSectionGroup, len(emitted))
	for idx, item := range emitted {
		g := item.group
		g.Anchor = fmt.Sprintf("sections#%d", idx)
		groups[idx] = g
	}
	return groups
}

func parseAttrListBlock(b *Block) ([]SectionKeyValue, bool) {
	if b == nil || b.Kind != BlockKindList || b.List == nil || b.List.Ordered || b.List.HasTasks {
		return nil, false
	}

	norm := strings.TrimRight(normalizeEOL(b.RawMarkdown), "\n")
	if norm == "" {
		return nil, false
	}
	lines := strings.Split(norm, "\n")

	baseIndent := ""
	foundBase := false
	var kvs []SectionKeyValue

	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		ws := leadingIndentString(line)
		if !foundBase {
			baseIndent = ws
			foundBase = true
		}

		if len(ws) < len(baseIndent) {
			return nil, false
		}
		if ws != baseIndent {
			if len(ws) == len(baseIndent) {
				return nil, false
			}
			// Deeper indented continuation or nested line; only top-level bullet lines
			// at the list's base indent are required to parse as Key: Value.
			continue
		}

		kv, ok := parseTopLevelAttrLine(line)
		if !ok {
			return nil, false
		}
		kvs = append(kvs, kv)
	}

	if len(kvs) == 0 {
		return nil, false
	}
	return kvs, true
}

func parseTopLevelAttrLine(line string) (SectionKeyValue, bool) {
	if m := reBoldKeyBullet.FindStringSubmatch(line); m != nil {
		key := strings.TrimSpace(m[3])
		if key == "" || strings.Contains(key, "://") {
			return SectionKeyValue{}, false
		}
		return SectionKeyValue{
			Key:      key,
			Value:    strings.TrimSpace(m[4]),
			BoldKey:  true,
			ListMark: m[2][0],
		}, true
	}

	if m := reUnboldedKeyBullet.FindStringSubmatch(line); m != nil {
		key := strings.TrimSpace(m[3])
		if key == "" || strings.Contains(key, "://") {
			return SectionKeyValue{}, false
		}
		return SectionKeyValue{
			Key:      key,
			Value:    strings.TrimSpace(m[4]),
			BoldKey:  false,
			ListMark: m[2][0],
		}, true
	}

	return SectionKeyValue{}, false
}

func leadingIndentString(s string) string {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return s[:i]
}
