import {
  BlockKind,
  type Block,
  type BlockID,
  type ParsedDocument,
  type SlideSegment
} from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";

export interface SlideViewItem {
  index: number;
  slideNumberLabel: string;
  title: string;
  blocks: Block[];
  hasTable: boolean;
  hasCode: boolean;
  hasImage: boolean;
  hasMermaid: boolean;
  breakBeforeId: BlockID;
  breakAfterId: BlockID;
}

const IMAGE_SYNTAX_RE = /!\[[^\]]*\]\([^)]+\)/;
const HTML_IMG_TAG_RE = /<img\b/i;

export function formatSlideNumber(index: number): string {
  return String(index + 1).padStart(2, "0");
}

function stripHeadingMarkers(rawMarkdown: string): string {
  const trimmed = rawMarkdown.trim();
  const atx = trimmed.match(/^#{1,6}\s+(.*?)(?:\s+#+\s*)?$/);
  if (atx) return atx[1].trim();
  const lines = trimmed.split(/\r?\n/);
  if (lines.length >= 2 && /^(=+|-+)\s*$/.test(lines[1])) {
    return lines[0].trim();
  }
  return trimmed;
}

function truncateTitle(text: string, maxChars = 60): string {
  const chars = Array.from(text.trim());
  if (chars.length <= maxChars) return chars.join("");
  return `${chars.slice(0, maxChars - 1).join("").trimEnd()}…`;
}

function deriveFallbackTitle(blocks: Block[], index: number): string {
  for (const b of blocks) {
    if (b.Kind === BlockKind.BlockKindHeading) {
      const headingText = b.Heading?.Text?.trim() || stripHeadingMarkers(b.RawMarkdown);
      if (headingText) {
        return truncateTitle(headingText);
      }
    }
  }

  for (const b of blocks) {
    const lines = b.RawMarkdown.split(/\r?\n/);
    for (const line of lines) {
      const cleaned = line
        .trim()
        .replace(/^[-*+]\s+(?:\[[ xX]\]\s+)?/, "")
        .replace(/^\d+[.)]\s+/, "")
        .replace(/^>\s?/, "")
        .trim();
      if (cleaned) {
        return truncateTitle(cleaned);
      }
    }
  }

  return `Slide ${formatSlideNumber(index)}`;
}

function hasImageInBlock(block: Block): boolean {
  if (IMAGE_SYNTAX_RE.test(block.RawMarkdown)) {
    return true;
  }
  if (
    (block.Kind === BlockKind.BlockKindRawHTML || block.IsPassthrough) &&
    HTML_IMG_TAG_RE.test(block.RawMarkdown)
  ) {
    return true;
  }
  if (block.Table) {
    for (const h of block.Table.Headers ?? []) {
      if (IMAGE_SYNTAX_RE.test(h)) return true;
    }
    for (const row of block.Table.Rows ?? []) {
      for (const cell of row) {
        if (IMAGE_SYNTAX_RE.test(cell)) return true;
      }
    }
  }
  return false;
}

function computeContentFlags(blocks: Block[]): {
  hasTable: boolean;
  hasCode: boolean;
  hasImage: boolean;
  hasMermaid: boolean;
} {
  let hasTable = false;
  let hasCode = false;
  let hasImage = false;
  let hasMermaid = false;

  for (const b of blocks) {
    if (b.Kind === BlockKind.BlockKindTable) {
      hasTable = true;
    } else if (b.Kind === BlockKind.BlockKindCodeBlock) {
      if (b.Code?.IsMermaid) {
        hasMermaid = true;
      } else {
        hasCode = true;
      }
    }
    if (!hasImage && hasImageInBlock(b)) {
      hasImage = true;
    }
  }

  return { hasTable, hasCode, hasImage, hasMermaid };
}

function mapSegmentToSlideItem(
  seg: SlideSegment,
  arrayIndex: number,
  blockMap: Map<BlockID, Block>
): SlideViewItem {
  const index = typeof seg.Index === "number" && seg.Index >= 0 ? seg.Index : arrayIndex;
  const resolvedBlocks: Block[] = [];
  for (const id of seg.BlockIDs ?? []) {
    const blk = blockMap.get(id);
    if (blk) {
      resolvedBlocks.push(blk);
    }
  }

  const title = seg.Title?.trim() || deriveFallbackTitle(resolvedBlocks, index);
  const flags = computeContentFlags(resolvedBlocks);

  return {
    index,
    slideNumberLabel: formatSlideNumber(index),
    title,
    blocks: resolvedBlocks,
    ...flags,
    breakBeforeId: seg.BreakBeforeID ?? "",
    breakAfterId: seg.BreakAfterID ?? ""
  };
}

/**
 * Projects a ParsedDocument into an ordered list of 16:9 SlideViewItems.
 * Falls back to treating all Blocks as Slide 01 if Slides is empty while Blocks is non-empty.
 */
export function buildSlideDeckModel(document: ParsedDocument | null): SlideViewItem[] {
  if (!document) return [];

  const allBlocks = document.Blocks ?? [];
  const rawSlides = document.Slides ?? [];

  if (allBlocks.length === 0 && rawSlides.length === 0) {
    return [];
  }

  const blockMap = new Map<BlockID, Block>();
  for (const blk of allBlocks) {
    blockMap.set(blk.ID, blk);
  }

  if (rawSlides.length > 0) {
    return rawSlides.map((seg, idx) => mapSegmentToSlideItem(seg, idx, blockMap));
  }

  // Fallback: all blocks as Slide 01 when Slides is empty and Blocks.length > 0.
  const flags = computeContentFlags(allBlocks);
  return [
    {
      index: 0,
      slideNumberLabel: "01",
      title: deriveFallbackTitle(allBlocks, 0),
      blocks: allBlocks,
      ...flags,
      breakBeforeId: "",
      breakAfterId: ""
    }
  ];
}
