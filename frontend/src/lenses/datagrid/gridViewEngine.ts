import type { TableBlock } from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type {
  GridFilterRule,
  GridSortRule,
  GridViewConfig
} from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";

export interface ProjectedRow {
  originalRowIndex: number;
  cells: string[];
}

export interface VisibleCol {
  originalColIndex: number;
  header: string;
}

export interface TableProjectionResult {
  projectedRows: ProjectedRow[];
  visibleCols: VisibleCol[];
  isReordered: boolean;
  hasActiveViewRules: boolean;
  numericCols: Set<number>;
}

const viCollator = new Intl.Collator("vi", {
  numeric: true,
  sensitivity: "base"
});

const PLAIN_NUMBER_RE = /^[+-]?(?:\d+(?:\.\d+)?|\.\d+)$/;
const GROUPED_NUMBER_RE = /^[+-]?\d{1,3}(?:,\d{3})+(?:\.\d+)?$/;

/**
 * Unescapes GFM table cell text for display, search, sorting, and filtering.
 * Converts escaped pipes (`\|`) to `|` and `<br>` tags to `\n`.
 */
export function unescapeTableCellDisplay(raw: string): string {
  if (!raw) return "";
  return raw
    .replace(/\\\|/g, "|")
    .replace(/<br\s*\/?>/gi, "\n");
}

/**
 * Parses a cell value as a finite number if it is a clean numeric string.
 * Rejects dates, units, version strings, or arbitrary text.
 */
export function parseNumericValue(raw: string): number | null {
  const trimmed = unescapeTableCellDisplay(raw).trim();
  if (!trimmed) return null;

  let normalized: string | null = null;
  if (PLAIN_NUMBER_RE.test(trimmed)) {
    normalized = trimmed;
  } else if (GROUPED_NUMBER_RE.test(trimmed)) {
    normalized = trimmed.replace(/,/g, "");
  }

  if (normalized === null) return null;
  const num = Number(normalized);
  return Number.isFinite(num) ? num : null;
}

/**
 * Detects columns whose non-empty cells are all valid finite numbers.
 * Returns a Set of 0-based original column indices.
 */
export function detectNumericColumns(table: TableBlock): Set<number> {
  const headers = table.Headers ?? [];
  const rows = table.Rows ?? [];
  const numericCols = new Set<number>();

  for (let colIdx = 0; colIdx < headers.length; colIdx++) {
    let hasNonEmpty = false;
    let allNumeric = true;

    for (let rowIdx = 0; rowIdx < rows.length; rowIdx++) {
      const raw = rows[rowIdx]?.[colIdx] ?? "";
      const trimmed = unescapeTableCellDisplay(raw).trim();
      if (trimmed === "") {
        continue;
      }
      hasNonEmpty = true;
      if (parseNumericValue(raw) === null) {
        allNumeric = false;
        break;
      }
    }

    if (hasNonEmpty && allNumeric) {
      numericCols.add(colIdx);
    }
  }

  return numericCols;
}

/**
 * Resolves a column name or `col:<idx>` key to a 0-based original column index.
 */
export function resolveColumnIndex(headers: string[], columnKeyOrName: string): number {
  const direct = headers.indexOf(columnKeyOrName);
  if (direct >= 0) {
    return direct;
  }
  if (columnKeyOrName.startsWith("col:")) {
    const parsed = Number.parseInt(columnKeyOrName.slice(4), 10);
    if (Number.isInteger(parsed) && parsed >= 0 && parsed < headers.length) {
      return parsed;
    }
  }
  return -1;
}

function buildHiddenColumnSet(
  headers: string[],
  hiddenColumns?: string[]
): Set<number> {
  const hidden = new Set<number>();
  if (!hiddenColumns || hiddenColumns.length === 0) {
    return hidden;
  }

  for (const key of hiddenColumns) {
    let matchedAny = false;
    for (let i = 0; i < headers.length; i++) {
      if (headers[i] === key) {
        hidden.add(i);
        matchedAny = true;
      }
    }
    if (!matchedAny && key.startsWith("col:")) {
      const parsed = Number.parseInt(key.slice(4), 10);
      if (Number.isInteger(parsed) && parsed >= 0 && parsed < headers.length) {
        hidden.add(parsed);
      }
    }
  }

  return hidden;
}

function matchesFilterRule(
  rawCell: string,
  rule: GridFilterRule,
  isNumericCol: boolean
): boolean {
  const cellText = unescapeTableCellDisplay(rawCell);
  const val = rule.value ?? "";

  switch (rule.op) {
    case "is_empty":
      return cellText.trim() === "";

    case "contains":
      if (val === "") return true;
      return cellText.toLocaleLowerCase("vi").includes(val.toLocaleLowerCase("vi"));

    case "not_contains":
      if (val === "") return true;
      return !cellText.toLocaleLowerCase("vi").includes(val.toLocaleLowerCase("vi"));

    case "equals": {
      const cellTrimmed = cellText.trim();
      const valTrimmed = val.trim();
      if (
        cellTrimmed.toLocaleLowerCase("vi") === valTrimmed.toLocaleLowerCase("vi")
      ) {
        return true;
      }
      if (isNumericCol && valTrimmed !== "") {
        const numCell = parseNumericValue(rawCell);
        const numVal = parseNumericValue(valTrimmed);
        if (numCell !== null && numVal !== null) {
          return numCell === numVal;
        }
      }
      return false;
    }

    case "gt": {
      const valTrimmed = val.trim();
      if (valTrimmed === "") return true;
      if (cellText.trim() === "") return false;
      const numCell = parseNumericValue(rawCell);
      const numVal = parseNumericValue(valTrimmed);
      if (numCell !== null && numVal !== null) {
        return numCell > numVal;
      }
      return viCollator.compare(cellText.trim(), valTrimmed) > 0;
    }

    case "lt": {
      const valTrimmed = val.trim();
      if (valTrimmed === "") return true;
      if (cellText.trim() === "") return false;
      const numCell = parseNumericValue(rawCell);
      const numVal = parseNumericValue(valTrimmed);
      if (numCell !== null && numVal !== null) {
        return numCell < numVal;
      }
      return viCollator.compare(cellText.trim(), valTrimmed) < 0;
    }

    default:
      return true;
  }
}

function compareRowsBySortRules(
  rowA: string[],
  origIdxA: number,
  rowB: string[],
  origIdxB: number,
  headers: string[],
  sortRules: GridSortRule[],
  numericCols: Set<number>
): number {
  for (let i = 0; i < sortRules.length; i++) {
    const rule = sortRules[i];
    const colIdx = resolveColumnIndex(headers, rule.column);
    if (colIdx < 0) continue;

    const dir = rule.direction === "desc" ? -1 : 1;
    const rawA = rowA[colIdx] ?? "";
    const rawB = rowB[colIdx] ?? "";
    const textA = unescapeTableCellDisplay(rawA).trim();
    const textB = unescapeTableCellDisplay(rawB).trim();

    const emptyA = textA === "";
    const emptyB = textB === "";
    if (emptyA && emptyB) continue;
    if (emptyA) return 1;
    if (emptyB) return -1;

    if (numericCols.has(colIdx)) {
      const numA = parseNumericValue(rawA);
      const numB = parseNumericValue(rawB);
      if (numA !== null && numB !== null) {
        const diff = numA - numB;
        if (diff !== 0) {
          return dir * diff;
        }
        continue;
      }
    }

    const cmp = viCollator.compare(textA, textB);
    if (cmp !== 0) {
      return dir * cmp;
    }
  }

  return origIdxA - origIdxB;
}

/**
 * Computes a complete permutation `0..N-1` across ALL `table.Rows` for
 * `PatchTableOp.CommitRowOrder`. Even when filters or quick search are active,
 * every row index `0..N-1` appears exactly once so no filtered-out rows are
 * ever dropped when committing row order to the Markdown file.
 */
export function computeCommitRowOrder(
  table: TableBlock,
  config?: GridViewConfig | null
): number[] {
  const rows = table.Rows ?? [];
  const indices = rows.map((_, idx) => idx);
  const sortRules = config?.sort ?? [];

  if (sortRules.length === 0 || rows.length <= 1) {
    return indices;
  }

  const headers = table.Headers ?? [];
  const numericCols = detectNumericColumns(table);

  indices.sort((a, b) =>
    compareRowsBySortRules(
      rows[a] ?? [],
      a,
      rows[b] ?? [],
      b,
      headers,
      sortRules,
      numericCols
    )
  );

  return indices;
}

/**
 * Pure projection of a GFM TableBlock under Sidecar `GridViewConfig` and an
 * optional quick-search query. Never mutates the input TableBlock.
 */
export function projectTableView(
  table: TableBlock,
  config?: GridViewConfig | null,
  quickSearch = ""
): TableProjectionResult {
  const headers = table.Headers ?? [];
  const rows = table.Rows ?? [];
  const sortRules = config?.sort ?? [];
  const filterRules = config?.filters ?? [];
  const hiddenColumns = config?.hiddenColumns ?? [];

  const numericCols = detectNumericColumns(table);
  const hiddenSet = buildHiddenColumnSet(headers, hiddenColumns);

  const visibleCols: VisibleCol[] = [];
  for (let colIdx = 0; colIdx < headers.length; colIdx++) {
    if (!hiddenSet.has(colIdx)) {
      visibleCols.push({
        originalColIndex: colIdx,
        header: headers[colIdx] ?? ""
      });
    }
  }

  const searchNeedle = quickSearch.trim().toLocaleLowerCase("vi");
  const projectedRows: ProjectedRow[] = [];

  for (let rowIdx = 0; rowIdx < rows.length; rowIdx++) {
    const rawRow = rows[rowIdx] ?? [];

    // 1. Predicate filters (AND)
    let matchesAllFilters = true;
    for (let f = 0; f < filterRules.length; f++) {
      const rule = filterRules[f];
      const colIdx = resolveColumnIndex(headers, rule.column);
      if (colIdx < 0) continue;
      if (!matchesFilterRule(rawRow[colIdx] ?? "", rule, numericCols.has(colIdx))) {
        matchesAllFilters = false;
        break;
      }
    }
    if (!matchesAllFilters) continue;

    // 2. Quick search across row cells
    if (searchNeedle !== "") {
      let found = false;
      for (let c = 0; c < headers.length; c++) {
        const display = unescapeTableCellDisplay(rawRow[c] ?? "").toLocaleLowerCase("vi");
        if (display.includes(searchNeedle)) {
          found = true;
          break;
        }
      }
      if (!found) continue;
    }

    projectedRows.push({
      originalRowIndex: rowIdx,
      cells: visibleCols.map((vc) => rawRow[vc.originalColIndex] ?? "")
    });
  }

  // 3. Multi-column sort
  if (sortRules.length > 0 && projectedRows.length > 1) {
    projectedRows.sort((a, b) =>
      compareRowsBySortRules(
        rows[a.originalRowIndex] ?? [],
        a.originalRowIndex,
        rows[b.originalRowIndex] ?? [],
        b.originalRowIndex,
        headers,
        sortRules,
        numericCols
      )
    );
  }

  const commitOrder = computeCommitRowOrder(table, config);
  const isReordered = commitOrder.some((origIdx, pos) => origIdx !== pos);
  const hasActiveViewRules =
    sortRules.length > 0 ||
    filterRules.length > 0 ||
    hiddenColumns.length > 0 ||
    searchNeedle !== "";

  return {
    projectedRows,
    visibleCols,
    isReordered,
    hasActiveViewRules,
    numericCols
  };
}
