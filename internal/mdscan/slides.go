package mdscan

import (
	"fmt"
	"strings"
)

// ExtractSlideSegments partitions blocks strictly at root BlockKindThematicBreak
// boundaries (EC-02). Consecutive thematic breaks produce valid empty slides.
func ExtractSlideSegments(blocks []Block) []SlideSegment {
	if len(blocks) == 0 {
		return nil
	}

	var slides []SlideSegment
	curIDs := []BlockID{}
	var curFirstBlock *Block
	var curHeadingTitle string
	var breakBeforeID BlockID

	flush := func(breakAfterID BlockID) {
		idx := len(slides)
		title := curHeadingTitle
		if title == "" && curFirstBlock != nil {
			title = extractFirstNonEmptyLineTitle(curFirstBlock.RawMarkdown, 60)
		}
		if title == "" {
			title = fmt.Sprintf("Slide %02d", idx+1)
		}
		slides = append(slides, SlideSegment{
			Index:         idx,
			Title:         title,
			BlockIDs:      curIDs,
			BreakBeforeID: breakBeforeID,
			BreakAfterID:  breakAfterID,
		})
		curIDs = []BlockID{}
		curFirstBlock = nil
		curHeadingTitle = ""
	}

	for i := range blocks {
		b := &blocks[i]
		if b.Kind == BlockKindThematicBreak {
			flush(b.ID)
			breakBeforeID = b.ID
			continue
		}
		if curFirstBlock == nil {
			curFirstBlock = b
		}
		if curHeadingTitle == "" && b.Kind == BlockKindHeading && b.Heading != nil {
			t := strings.TrimSpace(b.Heading.Text)
			if t != "" {
				curHeadingTitle = t
			}
		}
		curIDs = append(curIDs, b.ID)
	}
	flush("")

	return slides
}

func extractFirstNonEmptyLineTitle(raw string, maxRunes int) string {
	norm := normalizeEOL(raw)
	for _, line := range strings.Split(norm, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		runes := []rune(trimmed)
		if maxRunes > 0 && len(runes) > maxRunes {
			return strings.TrimSpace(string(runes[:maxRunes]))
		}
		return trimmed
	}
	return ""
}
