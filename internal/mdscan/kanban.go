package mdscan

// AutoDetectKanbanLevel inspects blocks and returns the heading level (1..6)
// that owns the most task lists directly (or indirectly as fallback),
// breaking ties by total top-level task item count. Returns 0 if none found.
func AutoDetectKanbanLevel(blocks []Block) int {
	if len(blocks) == 0 {
		return 0
	}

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

	if kanbanLevel != 0 {
		return kanbanLevel
	}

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

	return kanbanLevel
}

// BuildKanbanSectionsForLevel partitions blocks into Kanban columns for the given
// headingLevel (0 = auto-detect via AutoDetectKanbanLevel, 1..6 = explicit level).
// Within each root thematic-break segment, sections are emitted iff at least one
// heading at that level in the segment owns a task list.
func BuildKanbanSectionsForLevel(blocks []Block, headingLevel int) []KanbanSection {
	if len(blocks) == 0 {
		return nil
	}
	if headingLevel == 0 {
		headingLevel = AutoDetectKanbanLevel(blocks)
	}
	if headingLevel < 1 || headingLevel > 6 {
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

	var sections []KanbanSection
	for _, seg := range segments {
		segHasTaskAtLevel := false
		for i := seg.start; i < seg.end; i++ {
			b := &blocks[i]
			if b.Kind != BlockKindHeading || b.Heading == nil || b.Heading.Level != headingLevel {
				continue
			}
			for j := i + 1; j < seg.end; j++ {
				nb := &blocks[j]
				if nb.Kind == BlockKindHeading && nb.Heading != nil && nb.Heading.Level <= headingLevel {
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
			if b.Kind != BlockKindHeading || b.Heading == nil || b.Heading.Level != headingLevel {
				continue
			}
			sec := KanbanSection{
				HeadingBlockID: b.ID,
				Level:          headingLevel,
				Title:          b.Heading.Text,
			}
			seenTaskList := false
			for j := i + 1; j < seg.end; j++ {
				nb := &blocks[j]
				if nb.Kind == BlockKindHeading && nb.Heading != nil && nb.Heading.Level <= headingLevel {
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
