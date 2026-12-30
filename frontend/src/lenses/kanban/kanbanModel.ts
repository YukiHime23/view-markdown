import {
  BlockKind,
  KanbanSection,
  type Block,
  type BlockID,
  type ParsedDocument,
  type TaskItem
} from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";

export interface KanbanSubtaskEntry {
  item: TaskItem;
  depth: number;
}

export interface KanbanCardView {
  task: TaskItem;
  headingBlockId: BlockID;
  listBlockId: BlockID;
  rawMarkdown: string;
  subtaskDoneCount: number;
  subtaskTotalCount: number;
  subtasks: KanbanSubtaskEntry[];
}

export interface KanbanColumnView {
  headingBlock: Block | null;
  headingBlockId: BlockID;
  level: number;
  title: string;
  rawHeadingMarkdown: string;
  headerNoteBlocks: Block[];
  cards: KanbanCardView[];
  footerNoteBlocks: Block[];
}

export interface KanbanBoardModel {
  requestedLevel: number;
  autoDetectedLevel: number;
  effectiveLevel: number;
  columns: KanbanColumnView[];
  totalCardCount: number;
}

/**
 * Pure TypeScript mirror of mdscan.AutoDetectKanbanLevel for client-side fallback
 * when KanbanByLevel is not populated for a custom level.
 */
export function autoDetectKanbanLevel(blocks: Block[]): number {
  if (blocks.length === 0) return 0;

  const directHeadings = new Array<number>(7).fill(0);
  const directTasks = new Array<number>(7).fill(0);

  for (let i = 0; i < blocks.length; i++) {
    const b = blocks[i];
    if (b.Kind !== BlockKind.BlockKindHeading || !b.Heading) continue;
    const lvl = b.Heading.Level;
    if (lvl < 1 || lvl > 6) continue;

    let hasTask = false;
    let taskCnt = 0;
    for (let j = i + 1; j < blocks.length; j++) {
      const nb = blocks[j];
      if (
        nb.Kind === BlockKind.BlockKindHeading ||
        nb.Kind === BlockKind.BlockKindThematicBreak
      ) {
        break;
      }
      if (nb.Kind === BlockKind.BlockKindList && nb.List?.HasTasks) {
        hasTask = true;
        taskCnt += nb.List.TaskItems.length;
      }
    }
    if (hasTask) {
      directHeadings[lvl]++;
      directTasks[lvl] += taskCnt;
    }
  }

  let kanbanLevel = 0;
  for (let lvl = 1; lvl <= 6; lvl++) {
    if (
      directHeadings[lvl] > directHeadings[kanbanLevel] ||
      (directHeadings[lvl] === directHeadings[kanbanLevel] &&
        directHeadings[lvl] > 0 &&
        directTasks[lvl] > directTasks[kanbanLevel])
    ) {
      kanbanLevel = lvl;
    }
  }

  if (kanbanLevel !== 0) {
    return kanbanLevel;
  }

  const nestedHeadings = new Array<number>(7).fill(0);
  const nestedTasks = new Array<number>(7).fill(0);

  for (let i = 0; i < blocks.length; i++) {
    const b = blocks[i];
    if (b.Kind !== BlockKind.BlockKindHeading || !b.Heading) continue;
    const lvl = b.Heading.Level;
    if (lvl < 1 || lvl > 6) continue;

    let hasTask = false;
    let taskCnt = 0;
    for (let j = i + 1; j < blocks.length; j++) {
      const nb = blocks[j];
      if (nb.Kind === BlockKind.BlockKindThematicBreak) break;
      if (
        nb.Kind === BlockKind.BlockKindHeading &&
        nb.Heading &&
        nb.Heading.Level <= lvl
      ) {
        break;
      }
      if (nb.Kind === BlockKind.BlockKindList && nb.List?.HasTasks) {
        hasTask = true;
        taskCnt += nb.List.TaskItems.length;
      }
    }
    if (hasTask) {
      nestedHeadings[lvl]++;
      nestedTasks[lvl] += taskCnt;
    }
  }

  for (let lvl = 1; lvl <= 6; lvl++) {
    if (
      nestedHeadings[lvl] > nestedHeadings[kanbanLevel] ||
      (nestedHeadings[lvl] === nestedHeadings[kanbanLevel] &&
        nestedHeadings[lvl] > 0 &&
        nestedTasks[lvl] > nestedTasks[kanbanLevel])
    ) {
      kanbanLevel = lvl;
    }
  }

  return kanbanLevel;
}

/**
 * Pure TypeScript mirror of mdscan.BuildKanbanSectionsForLevel.
 */
export function deriveKanbanSectionsForLevel(
  blocks: Block[],
  headingLevel: number
): KanbanSection[] {
  if (blocks.length === 0) return [];
  const effective = headingLevel === 0 ? autoDetectKanbanLevel(blocks) : headingLevel;
  if (effective < 1 || effective > 6) return [];

  const segments: Array<{ start: number; end: number }> = [];
  let segStart = 0;
  for (let i = 0; i < blocks.length; i++) {
    if (blocks[i].Kind === BlockKind.BlockKindThematicBreak) {
      if (i > segStart) {
        segments.push({ start: segStart, end: i });
      }
      segStart = i + 1;
    }
  }
  if (segStart < blocks.length) {
    segments.push({ start: segStart, end: blocks.length });
  }

  const sections: KanbanSection[] = [];
  for (const seg of segments) {
    let segHasTaskAtLevel = false;
    for (let i = seg.start; i < seg.end; i++) {
      const b = blocks[i];
      if (
        b.Kind !== BlockKind.BlockKindHeading ||
        !b.Heading ||
        b.Heading.Level !== effective
      ) {
        continue;
      }
      for (let j = i + 1; j < seg.end; j++) {
        const nb = blocks[j];
        if (
          nb.Kind === BlockKind.BlockKindHeading &&
          nb.Heading &&
          nb.Heading.Level <= effective
        ) {
          break;
        }
        if (nb.Kind === BlockKind.BlockKindList && nb.List?.HasTasks) {
          segHasTaskAtLevel = true;
          break;
        }
      }
      if (segHasTaskAtLevel) break;
    }
    if (!segHasTaskAtLevel) continue;

    for (let i = seg.start; i < seg.end; i++) {
      const b = blocks[i];
      if (
        b.Kind !== BlockKind.BlockKindHeading ||
        !b.Heading ||
        b.Heading.Level !== effective
      ) {
        continue;
      }
      const sec = new KanbanSection({
        HeadingBlockID: b.ID,
        Level: effective,
        Title: b.Heading.Text,
        HeaderNoteIDs: [],
        TaskIDs: [],
        FooterNoteIDs: []
      });
      let seenTaskList = false;
      for (let j = i + 1; j < seg.end; j++) {
        const nb = blocks[j];
        if (
          nb.Kind === BlockKind.BlockKindHeading &&
          nb.Heading &&
          nb.Heading.Level <= effective
        ) {
          break;
        }
        if (nb.Kind === BlockKind.BlockKindList && nb.List?.HasTasks) {
          seenTaskList = true;
          for (const t of nb.List.TaskItems) {
            sec.TaskIDs.push(t.ID);
          }
        } else if (!seenTaskList) {
          sec.HeaderNoteIDs.push(nb.ID);
        } else {
          sec.FooterNoteIDs.push(nb.ID);
        }
      }
      sections.push(sec);
    }
  }

  return sections;
}

/**
 * Partitions resolved KanbanSections into contiguous clusters separated by
 * root ThematicBreak blocks or intervening non-Kanban parent headings.
 */
export function partitionKanbanClusters(
  blocks: Block[],
  sections: KanbanSection[]
): KanbanSection[][] {
  if (sections.length === 0) return [];

  const blockIndexById = new Map<BlockID, number>();
  const listBlockIdxByTaskId = new Map<BlockID, number>();
  for (let i = 0; i < blocks.length; i++) {
    const b = blocks[i];
    blockIndexById.set(b.ID, i);
    if (b.List?.TaskItems) {
      for (const t of b.List.TaskItems) {
        listBlockIdxByTaskId.set(t.ID, i);
      }
    }
  }

  const sectionSpanEnd = (sec: KanbanSection): number => {
    let maxIdx = blockIndexById.get(sec.HeadingBlockID) ?? -1;
    for (const id of sec.HeaderNoteIDs) {
      const idx = blockIndexById.get(id);
      if (idx !== undefined && idx > maxIdx) maxIdx = idx;
    }
    for (const tid of sec.TaskIDs) {
      const idx = listBlockIdxByTaskId.get(tid);
      if (idx !== undefined && idx > maxIdx) maxIdx = idx;
    }
    for (const id of sec.FooterNoteIDs) {
      const idx = blockIndexById.get(id);
      if (idx !== undefined && idx > maxIdx) maxIdx = idx;
    }
    return maxIdx;
  };

  const clusters: KanbanSection[][] = [];
  let current: KanbanSection[] = [sections[0]];
  let prevEnd = sectionSpanEnd(sections[0]);

  for (let i = 1; i < sections.length; i++) {
    const prev = sections[i - 1];
    const next = sections[i];
    const nextStart = blockIndexById.get(next.HeadingBlockID) ?? -1;

    let separated = prev.Level !== next.Level;
    if (!separated && prevEnd >= 0 && nextStart >= 0) {
      if (nextStart > prevEnd + 1) {
        separated = true;
      } else {
        for (let k = prevEnd + 1; k < nextStart; k++) {
          const between = blocks[k];
          if (
            between.Kind === BlockKind.BlockKindThematicBreak ||
            between.Kind === BlockKind.BlockKindHeading
          ) {
            separated = true;
            break;
          }
        }
      }
    }

    if (separated) {
      clusters.push(current);
      current = [next];
    } else {
      current.push(next);
    }
    prevEnd = sectionSpanEnd(next);
  }

  if (current.length > 0) {
    clusters.push(current);
  }
  return clusters;
}

function countSubtasks(items: TaskItem[]): { done: number; total: number } {
  let done = 0;
  let total = 0;
  for (const child of items) {
    total += 1;
    if (child.Checked) {
      done += 1;
    }
    if (child.Children && child.Children.length > 0) {
      const nested = countSubtasks(child.Children);
      done += nested.done;
      total += nested.total;
    }
  }
  return { done, total };
}

function flattenSubtasks(items: TaskItem[], depth = 1): KanbanSubtaskEntry[] {
  const out: KanbanSubtaskEntry[] = [];
  for (const child of items) {
    out.push({ item: child, depth });
    if (child.Children && child.Children.length > 0) {
      out.push(...flattenSubtasks(child.Children, depth + 1));
    }
  }
  return out;
}

function listMarkChar(mark: number | undefined): string {
  if (mark === 42) return "*";
  if (mark === 43) return "+";
  return "-";
}

function serializeTaskFallback(task: TaskItem, indentSpaces = 0): string {
  const indent = " ".repeat(indentSpaces);
  const mark = listMarkChar(task.ListMark);
  const check = task.Checked ? "x" : " ";
  const lines = [`${indent}${mark} [${check}] ${task.Text}`];
  if (task.Children && task.Children.length > 0) {
    for (const child of task.Children) {
      lines.push(serializeTaskFallback(child, indentSpaces + 2));
    }
  }
  return lines.join("\n");
}

function countLineIndent(line: string): number {
  let count = 0;
  for (let i = 0; i < line.length; i++) {
    if (line[i] === " ") {
      count += 1;
    } else if (line[i] === "\t") {
      count += 4;
    } else {
      break;
    }
  }
  return count;
}

function isTaskMarkerLine(line: string): boolean {
  return /^[ \t]*(?:[-*+]|\d+[.)])[ \t]+\[[ xX]\]/.test(line);
}

function isListItemMarkerLine(line: string): boolean {
  return /^[ \t]*(?:[-*+]|\d+[.)])[ \t]+/.test(line);
}

function extractTopLevelTaskRawMap(listBlock: Block): Map<BlockID, string> {
  const result = new Map<BlockID, string>();
  const items = listBlock.List?.TaskItems ?? [];
  if (items.length === 0 || !listBlock.RawMarkdown) {
    return result;
  }

  const normalized = listBlock.RawMarkdown.replace(/\r\n/g, "\n");
  const lines = normalized.split("\n");
  if (lines.length > 0 && lines[lines.length - 1] === "") {
    lines.pop();
  }

  let cursor = 0;
  for (const task of items) {
    let startIdx = -1;
    for (let l = cursor; l < lines.length; l++) {
      if (isTaskMarkerLine(lines[l]) && countLineIndent(lines[l]) === task.Indent) {
        startIdx = l;
        break;
      }
    }
    if (startIdx < 0) {
      result.set(task.ID, serializeTaskFallback(task, 0));
      continue;
    }

    let endIdx = lines.length - 1;
    let inFence = false;
    let fenceChar = "";
    let fenceLen = 0;
    for (let l = startIdx + 1; l < lines.length; l++) {
      const trimmed = lines[l].trimStart();
      if (!inFence) {
        const fenceMatch = trimmed.match(/^(`{3,}|~{3,})/);
        if (fenceMatch) {
          inFence = true;
          fenceChar = fenceMatch[1][0];
          fenceLen = fenceMatch[1].length;
          continue;
        }
        if (isListItemMarkerLine(lines[l]) && countLineIndent(lines[l]) <= task.Indent) {
          endIdx = l - 1;
          break;
        }
      } else {
        const closeRe = new RegExp(`^${fenceChar}{${fenceLen},}\\s*$`);
        if (closeRe.test(trimmed)) {
          inFence = false;
        }
      }
    }

    while (endIdx > startIdx && lines[endIdx].trim() === "") {
      endIdx--;
    }

    result.set(task.ID, lines.slice(startIdx, endIdx + 1).join("\n"));
    cursor = endIdx + 1;
  }

  return result;
}

/**
 * Formats a surgical replacement string for a Kanban column heading block
 * while preserving ATX hashes or Setext underline.
 */
export function formatHeadingReplacement(
  headingBlock: Block | null,
  level: number,
  nextTitle: string
): string {
  const cleanTitle = nextTitle.replace(/[\r\n]+/g, " ").trim();
  if (!cleanTitle) {
    return headingBlock?.RawMarkdown ?? "";
  }
  if (headingBlock?.Heading?.Setext) {
    const rawLines = headingBlock.RawMarkdown.replace(/\r\n/g, "\n").split("\n");
    const underline =
      rawLines.find((line, idx) => idx > 0 && /^(=+|-+)\s*$/.test(line)) ??
      (level === 1 ? "===" : "---");
    return `${cleanTitle}\n${underline}`;
  }
  const safeLevel = Math.min(6, Math.max(1, level || headingBlock?.Heading?.Level || 2));
  return `${"#".repeat(safeLevel)} ${cleanTitle}`;
}

/**
 * Filters a column's cards by a quick view-only search string across
 * card title and subtask titles.
 */
export function filterKanbanCards(
  cards: KanbanCardView[],
  query: string
): KanbanCardView[] {
  const q = query.trim().toLocaleLowerCase("vi");
  if (!q) return cards;
  return cards.filter((card) => {
    if (card.task.Text.toLocaleLowerCase("vi").includes(q)) {
      return true;
    }
    return card.subtasks.some((sub) =>
      sub.item.Text.toLocaleLowerCase("vi").includes(q)
    );
  });
}

/**
 * Pure projection building the KanbanBoardModel from ParsedDocument.
 * Supports auto-detected level (0) and explicit levels (1..4), plus optional
 * cluster scoping (scopeAnchorHeadingId) for Inline Kanban mode.
 */
export function buildKanbanBoardModel(
  document: ParsedDocument | null,
  headingLevel: number,
  scopeAnchorHeadingId?: BlockID
): KanbanBoardModel {
  if (!document) {
    return {
      requestedLevel: headingLevel,
      autoDetectedLevel: 0,
      effectiveLevel: headingLevel > 0 ? headingLevel : 0,
      columns: [],
      totalCardCount: 0
    };
  }

  const blocks = document.Blocks ?? [];
  const blockById = new Map<BlockID, Block>();
  const taskMap = new Map<
    BlockID,
    { task: TaskItem; listBlockId: BlockID; rawMarkdown: string }
  >();

  for (const blk of blocks) {
    blockById.set(blk.ID, blk);
    if (blk.Kind === BlockKind.BlockKindList && blk.List?.TaskItems?.length) {
      const rawMap = extractTopLevelTaskRawMap(blk);
      for (const task of blk.List.TaskItems) {
        taskMap.set(task.ID, {
          task,
          listBlockId: blk.ID,
          rawMarkdown: rawMap.get(task.ID) ?? serializeTaskFallback(task, 0)
        });
      }
    }
  }

  const autoSections =
    document.KanbanSections && document.KanbanSections.length > 0
      ? document.KanbanSections
      : deriveKanbanSectionsForLevel(blocks, 0);
  const autoDetectedLevel =
    autoSections[0]?.Level && autoSections[0].Level > 0
      ? autoSections[0].Level
      : autoDetectKanbanLevel(blocks);

  let resolvedSections: KanbanSection[];
  if (headingLevel === 0) {
    resolvedSections = autoSections;
  } else {
    const byLevelMap = document.KanbanByLevel as
      | Record<string, KanbanSection[] | undefined>
      | undefined;
    const fromBackend = byLevelMap?.[String(headingLevel)];
    resolvedSections =
      fromBackend && fromBackend.length > 0
        ? fromBackend
        : deriveKanbanSectionsForLevel(blocks, headingLevel);
  }

  if (scopeAnchorHeadingId) {
    const clusters = partitionKanbanClusters(blocks, resolvedSections);
    const matched = clusters.find((cluster) =>
      cluster.some((sec) => sec.HeadingBlockID === scopeAnchorHeadingId)
    );
    resolvedSections = matched ?? [];
  }

  let totalCardCount = 0;
  const columns: KanbanColumnView[] = resolvedSections.map((sec) => {
    const headingBlock = blockById.get(sec.HeadingBlockID) ?? null;
    const headerNoteBlocks = (sec.HeaderNoteIDs ?? [])
      .map((id) => blockById.get(id))
      .filter((b): b is Block => Boolean(b));
    const footerNoteBlocks = (sec.FooterNoteIDs ?? [])
      .map((id) => blockById.get(id))
      .filter((b): b is Block => Boolean(b));

    const cards: KanbanCardView[] = [];
    for (const taskId of sec.TaskIDs ?? []) {
      const entry = taskMap.get(taskId);
      if (!entry) continue;
      const children = entry.task.Children ?? [];
      const counts = countSubtasks(children);
      cards.push({
        task: entry.task,
        headingBlockId: sec.HeadingBlockID,
        listBlockId: entry.listBlockId,
        rawMarkdown: entry.rawMarkdown,
        subtaskDoneCount: counts.done,
        subtaskTotalCount: counts.total,
        subtasks: flattenSubtasks(children, 1)
      });
    }
    totalCardCount += cards.length;

    return {
      headingBlock,
      headingBlockId: sec.HeadingBlockID,
      level: sec.Level,
      title: sec.Title || headingBlock?.Heading?.Text || "",
      rawHeadingMarkdown: headingBlock?.RawMarkdown ?? "",
      headerNoteBlocks,
      cards,
      footerNoteBlocks
    };
  });

  const effectiveLevel =
    headingLevel > 0
      ? headingLevel
      : autoDetectedLevel > 0
        ? autoDetectedLevel
        : columns[0]?.level ?? 0;

  return {
    requestedLevel: headingLevel,
    autoDetectedLevel,
    effectiveLevel,
    columns,
    totalCardCount
  };
}
