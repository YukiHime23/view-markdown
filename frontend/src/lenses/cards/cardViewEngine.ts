import {
  BlockKind,
  type ParsedDocument,
  type SectionKeyValue,
  type StructuredSection,
  type StructuredSectionGroup,
  type TableBlock
} from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { CardViewConfig } from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";

export type CardSourceKind = "table" | "sections";

export interface CardAttribute {
  key: string;
  value: string;
  rawValue: string;
  colIndex?: number;
  boldKey: boolean;
  listMark?: number;
}

export interface DashboardCardItem {
  cardId: string;
  sourceKey: string;
  sourceKind: CardSourceKind;
  title: string;
  rawTitle: string;
  attributes: CardAttribute[];
  bodyMarkdown: string;
  /** Original 0-based body row index for table-backed cards. */
  originalRowIndex?: number;
  /** Heading block ID for heading-backed cards. */
  headingBlockId?: string;
  /** Attribute list block ID for heading-backed cards (empty if none). */
  attrListBlockId?: string;
  /** Section heading level (2..4) for heading-backed cards. */
  sectionLevel?: number;
}

export interface DashboardCardSource {
  sourceKey: string;
  kind: CardSourceKind;
  label: string;
  blockId?: string;
  tableIndex?: number;
  titleColumnLabel: string;
  attributeKeys: string[];
  cards: DashboardCardItem[];
  /** Preserved for table-backed + Thêm mục */
  tableColumnCount?: number;
  /** Preserved for heading-backed + Thêm mục */
  sectionLevel?: number;
  parentTitle?: string;
  defaultBoldKey?: boolean;
  defaultListMark?: number;
}

export interface CardFacetValue {
  value: string;
  count: number;
}

export interface CardAttributeFacet {
  key: string;
  values: CardFacetValue[];
}

export function unescapeTableCell(raw: string): string {
  if (!raw) return "";
  return raw.replace(/\\\|/g, "|").replace(/<br\s*\/?>/gi, "\n");
}

/**
 * Strips Vietnamese diacritics (including đ/Đ) and folds to NFC lowercase for
 * accent-insensitive fallback matching.
 */
export function normalizeVietnameseFold(input: string): string {
  if (!input) return "";
  return input
    .normalize("NFC")
    .replace(/đ/g, "d")
    .replace(/Đ/g, "D")
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLocaleLowerCase("vi");
}

function normalizeExactVi(input: string): string {
  return input.normalize("NFC").toLocaleLowerCase("vi");
}

export function matchesVietnameseSearch(haystack: string, rawQuery: string): boolean {
  const trimmed = rawQuery.trim();
  if (!trimmed) return true;
  if (!haystack) return false;

  const needleExact = normalizeExactVi(trimmed);
  const hayExact = normalizeExactVi(haystack);
  if (hayExact.includes(needleExact)) {
    return true;
  }

  const needleFold = normalizeVietnameseFold(trimmed);
  const hayFold = normalizeVietnameseFold(haystack);
  // If user typed unaccented text (e.g. "dang lam"), or fallback across diacritic variants,
  // allow folded Vietnamese comparison.
  if (needleFold === needleExact) {
    return hayFold.includes(needleFold);
  }
  return hayFold.includes(needleFold);
}

function buildTableCardSource(
  blockId: string,
  tableIndex: number,
  table: TableBlock
): DashboardCardSource {
  const headers = table.Headers ?? [];
  const rows = table.Rows ?? [];
  const sourceKey = `table#${tableIndex}`;
  const titleColumnLabel = headers[0] || "Tiêu đề";

  const attributeKeys: string[] = [];
  const seenKeys = new Set<string>();
  for (let c = 1; c < headers.length; c++) {
    const keyName = headers[c] || `Cột ${c + 1}`;
    if (!seenKeys.has(keyName)) {
      seenKeys.add(keyName);
      attributeKeys.push(keyName);
    }
  }

  const cards: DashboardCardItem[] = rows.map((row, rowIdx) => {
    const rawTitle = row?.[0] ?? "";
    const attributes: CardAttribute[] = [];
    for (let c = 1; c < headers.length; c++) {
      const keyName = headers[c] || `Cột ${c + 1}`;
      const rawVal = row?.[c] ?? "";
      attributes.push({
        key: keyName,
        value: unescapeTableCell(rawVal),
        rawValue: rawVal,
        colIndex: c,
        boldKey: false
      });
    }
    return {
      cardId: `${sourceKey}:row#${rowIdx}`,
      sourceKey,
      sourceKind: "table",
      title: unescapeTableCell(rawTitle),
      rawTitle,
      attributes,
      bodyMarkdown: "",
      originalRowIndex: rowIdx
    };
  });

  const previewHeaders = headers.slice(0, 3).filter(Boolean).join(", ");
  const label = previewHeaders
    ? `Bảng #${tableIndex + 1} (${previewHeaders})`
    : `Bảng #${tableIndex + 1}`;

  return {
    sourceKey,
    kind: "table",
    label,
    blockId,
    tableIndex,
    titleColumnLabel,
    attributeKeys,
    cards,
    tableColumnCount: headers.length
  };
}

function buildSectionCardSource(
  group: StructuredSectionGroup,
  fallbackIndex: number
): DashboardCardSource {
  const sourceKey = group.Anchor || `sections#${fallbackIndex}`;
  const sections: StructuredSection[] = group.Sections ?? [];

  const attributeKeys: string[] = [];
  const seenKeys = new Set<string>();
  let boldVotes = 0;
  let totalKvs = 0;
  let preferredMark = 0;

  for (const sec of sections) {
    for (const kv of sec.KeyValues ?? []) {
      totalKvs++;
      if (kv.BoldKey) boldVotes++;
      if (!preferredMark && kv.ListMark) preferredMark = kv.ListMark;
      if (kv.Key && !seenKeys.has(kv.Key)) {
        seenKeys.add(kv.Key);
        attributeKeys.push(kv.Key);
      }
    }
  }

  const cards: DashboardCardItem[] = sections.map((sec) => {
    const attributes: CardAttribute[] = (sec.KeyValues ?? []).map(
      (kv: SectionKeyValue) => ({
        key: kv.Key,
        value: kv.Value,
        rawValue: kv.Value,
        boldKey: Boolean(kv.BoldKey),
        listMark: kv.ListMark
      })
    );
    return {
      cardId: `section:${sec.HeadingBlockID}`,
      sourceKey,
      sourceKind: "sections",
      title: sec.Title,
      rawTitle: sec.Title,
      attributes,
      bodyMarkdown: sec.BodyMarkdown ?? "",
      headingBlockId: sec.HeadingBlockID,
      attrListBlockId: sec.AttrListBlockID,
      sectionLevel: sec.Level
    };
  });

  const levelLabel = group.Level > 0 ? `H${group.Level}` : "Tiểu mục";
  const label = group.ParentTitle
    ? `${group.ParentTitle} (${levelLabel} · ${cards.length} mục)`
    : `Tiểu mục ${levelLabel} (${cards.length} mục)`;

  return {
    sourceKey,
    kind: "sections",
    label,
    titleColumnLabel: "Tiêu đề tiểu mục",
    attributeKeys,
    cards,
    sectionLevel: group.Level || 3,
    parentTitle: group.ParentTitle,
    defaultBoldKey: totalKvs > 0 ? boldVotes > 0 : true,
    defaultListMark: preferredMark || 45 // '-'
  };
}

/**
 * Normalizes all Table-backed (`table#<idx>`) and Heading-backed (`sections#<idx>`)
 * structures in a ParsedDocument into unified `DashboardCardSource[]`.
 */
export function buildCardSources(
  document: ParsedDocument | null | undefined
): DashboardCardSource[] {
  if (!document) return [];
  const sources: DashboardCardSource[] = [];

  let tableIdx = 0;
  for (const blk of document.Blocks ?? []) {
    if (blk.Kind === BlockKind.BlockKindTable && blk.Table != null) {
      sources.push(buildTableCardSource(blk.ID, tableIdx, blk.Table));
      tableIdx++;
    }
  }

  const groups = document.StructuredSectionGroups ?? [];
  for (let i = 0; i < groups.length; i++) {
    const grp = groups[i];
    if ((grp.Sections ?? []).length > 0) {
      sources.push(buildSectionCardSource(grp, i));
    }
  }

  return sources;
}

/**
 * Extracts distinct non-empty attribute values per filterable key for multi-chip filtering.
 */
export function buildAttributeFacets(
  source: DashboardCardSource | null | undefined
): CardAttributeFacet[] {
  if (!source) return [];
  const facets: CardAttributeFacet[] = [];

  for (const key of source.attributeKeys) {
    const counts = new Map<string, { display: string; count: number }>();
    for (const card of source.cards) {
      const seenInCard = new Set<string>();
      for (const attr of card.attributes) {
        if (attr.key !== key) continue;
        const trimmed = attr.value.trim();
        if (!trimmed) continue;
        const normKey = normalizeExactVi(trimmed);
        if (seenInCard.has(normKey)) continue;
        seenInCard.add(normKey);

        const existing = counts.get(normKey);
        if (existing) {
          existing.count += 1;
        } else {
          counts.set(normKey, { display: trimmed, count: 1 });
        }
      }
    }

    if (counts.size > 0) {
      const values: CardFacetValue[] = Array.from(counts.values()).map((entry) => ({
        value: entry.display,
        count: entry.count
      }));
      facets.push({ key, values });
    }
  }

  return facets;
}

export function cardMatchesQuery(card: DashboardCardItem, query: string): boolean {
  if (!query.trim()) return true;
  if (matchesVietnameseSearch(card.title, query)) return true;
  if (matchesVietnameseSearch(card.bodyMarkdown, query)) return true;
  for (const attr of card.attributes) {
    if (matchesVietnameseSearch(attr.key, query)) return true;
    if (matchesVietnameseSearch(attr.value, query)) return true;
  }
  return false;
}

export function cardMatchesAttributeFilters(
  card: DashboardCardItem,
  attributeFilters?: { [_ in string]?: string[] } | null
): boolean {
  if (!attributeFilters) return true;

  for (const [filterKey, selectedValues] of Object.entries(attributeFilters)) {
    if (!selectedValues || selectedValues.length === 0) continue;

    const normalizedSelected = new Set(
      selectedValues.map((v) => normalizeExactVi(v.trim())).filter(Boolean)
    );
    if (normalizedSelected.size === 0) continue;

    let matchedKey = false;
    for (const attr of card.attributes) {
      if (attr.key !== filterKey) continue;
      const valNorm = normalizeExactVi(attr.value.trim());
      if (normalizedSelected.has(valNorm)) {
        matchedKey = true;
        break;
      }
    }
    if (!matchedKey) {
      return false;
    }
  }

  return true;
}

export function filterCards(
  source: DashboardCardSource | null | undefined,
  config?: CardViewConfig | null
): DashboardCardItem[] {
  if (!source) return [];
  const query = config?.searchQuery ?? "";
  const attrFilters = config?.attributeFilters;

  return source.cards.filter(
    (card) =>
      cardMatchesQuery(card, query) &&
      cardMatchesAttributeFilters(card, attrFilters)
  );
}

export function hasActiveCardFilters(config?: CardViewConfig | null): boolean {
  if (!config) return false;
  if ((config.searchQuery ?? "").trim() !== "") return true;
  if (config.attributeFilters) {
    for (const vals of Object.values(config.attributeFilters)) {
      if (vals && vals.length > 0) return true;
    }
  }
  return false;
}

export function buildNewSectionTemplate(source: DashboardCardSource): string {
  const level = Math.min(6, Math.max(1, source.sectionLevel ?? 3));
  const hashes = "#".repeat(level);
  const mark =
    source.defaultListMark === 42
      ? "*"
      : source.defaultListMark === 43
        ? "+"
        : "-";
  const bold = source.defaultBoldKey ?? true;
  const keys =
    source.attributeKeys.length > 0
      ? source.attributeKeys.slice(0, 4)
      : ["Trạng thái", "Phụ trách"];

  const attrLines = keys.map((k, idx) => {
    const sampleVal = idx === 0 ? "Mới" : "";
    return bold
      ? `${mark} **${k}**:${sampleVal ? ` ${sampleVal}` : ""}`
      : `${mark} ${k}:${sampleVal ? ` ${sampleVal}` : ""}`;
  });

  return `${hashes} Mục mới\n\n${attrLines.join("\n")}\n\nMô tả chi tiết.`;
}
