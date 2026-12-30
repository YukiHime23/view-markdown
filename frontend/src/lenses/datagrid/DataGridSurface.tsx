import React, {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useMemo,
  useRef,
  useState,
  type ReactNode
} from "react";
import { TableAlign } from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import {
  TableAlignOp,
  TableCellEdit,
  TableColOp,
  TableRowOp
} from "../../../bindings/github.com/antigravity/mdui/internal/mdpatch/models.js";
import {
  GridFilterRule,
  GridSortRule,
  GridViewConfig
} from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import { TablePatchRequest } from "../../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import type {
  ActiveSurfaceHandle,
  InlineGridSlotProps
} from "../../shell/surfaceContracts.ts";
import {
  computeCommitRowOrder,
  projectTableView,
  unescapeTableCellDisplay
} from "./gridViewEngine.ts";
import "./datagrid.css";

export const DATAGRID_ROW_HEIGHT = 34;
export const DATAGRID_VIRTUALIZE_THRESHOLD = 200;
export const DATAGRID_OVERSCAN_ROWS = 12;
export const DATAGRID_FALLBACK_VIEWPORT_HEIGHT = 600;

const DEFAULT_COL_WIDTH = 160;
const MIN_COL_WIDTH = 80;
const MAX_COL_WIDTH = 640;

const FILTER_OPERATORS: Array<{ value: string; label: string }> = [
  { value: "contains", label: "Chứa" },
  { value: "equals", label: "Bằng" },
  { value: "not_contains", label: "Không chứa" },
  { value: "gt", label: "Lớn hơn" },
  { value: "lt", label: "Nhỏ hơn" },
  { value: "is_empty", label: "Trống" }
];

export interface DataGridSurfaceProps extends InlineGridSlotProps {
  mode?: "full" | "inline";
  headerExtra?: ReactNode;
  surfaceRef?: React.Ref<ActiveSurfaceHandle>;
}

interface EditingCell {
  row: number; // -1 for header, >= 0 for originalRowIndex
  col: number; // originalColIndex
}

function isSafeLinkHref(href: string): boolean {
  const trimmed = href.trim();
  if (!trimmed || /[\u0000-\u001f\u007f]/.test(trimmed)) return false;
  const lower = trimmed.toLowerCase();
  if (
    lower.startsWith("//") ||
    lower.startsWith("\\\\") ||
    lower.startsWith("\\") ||
    lower.startsWith("/\\")
  ) {
    return false;
  }
  if (
    lower.startsWith("javascript:") ||
    lower.startsWith("vbscript:") ||
    lower.startsWith("file:") ||
    lower.startsWith("data:")
  ) {
    return false;
  }
  return (
    lower.startsWith("http://") ||
    lower.startsWith("https://") ||
    lower.startsWith("mailto:") ||
    lower.startsWith("#") ||
    lower.startsWith("./") ||
    lower.startsWith("../") ||
    lower.startsWith("/")
  );
}

/**
 * Safely tokenizes a single line of inline Markdown (code, bold, italic,
 * strikethrough, safe links) into React elements without dangerouslySetInnerHTML.
 */
function renderInlineLine(line: string, keyPrefix: string): ReactNode[] {
  const out: ReactNode[] = [];
  let i = 0;
  let textBuf = "";
  let tokenIdx = 0;

  const flushText = () => {
    if (textBuf.length > 0) {
      out.push(textBuf);
      textBuf = "";
    }
  };

  while (i < line.length) {
    // 1. Escaped character (e.g. \*, \`, \\)
    if (line[i] === "\\" && i + 1 < line.length) {
      textBuf += line[i + 1];
      i += 2;
      continue;
    }

    // 2. Inline code `...`
    if (line[i] === "`") {
      let tickLen = 0;
      while (i + tickLen < line.length && line[i + tickLen] === "`") {
        tickLen++;
      }
      const closeMarker = "`".repeat(tickLen);
      const closeIdx = line.indexOf(closeMarker, i + tickLen);
      if (closeIdx > i + tickLen) {
        flushText();
        const codeContent = line.slice(i + tickLen, closeIdx);
        out.push(
          <code key={`${keyPrefix}-c-${tokenIdx++}`} className="datagrid-inline-code">
            {codeContent}
          </code>
        );
        i = closeIdx + tickLen;
        continue;
      }
    }

    // 3. Bold **...** or __...__
    if (
      (line[i] === "*" && line[i + 1] === "*") ||
      (line[i] === "_" && line[i + 1] === "_")
    ) {
      const marker = line.slice(i, i + 2);
      const closeIdx = line.indexOf(marker, i + 2);
      if (closeIdx > i + 2) {
        flushText();
        out.push(
          <strong key={`${keyPrefix}-b-${tokenIdx++}`}>
            {renderInlineLine(line.slice(i + 2, closeIdx), `${keyPrefix}-b${tokenIdx}`)}
          </strong>
        );
        i = closeIdx + 2;
        continue;
      }
    }

    // 4. Strikethrough ~~...~~
    if (line[i] === "~" && line[i + 1] === "~") {
      const closeIdx = line.indexOf("~~", i + 2);
      if (closeIdx > i + 2) {
        flushText();
        out.push(
          <del key={`${keyPrefix}-d-${tokenIdx++}`}>
            {renderInlineLine(line.slice(i + 2, closeIdx), `${keyPrefix}-d${tokenIdx}`)}
          </del>
        );
        i = closeIdx + 2;
        continue;
      }
    }

    // 5. Italic *...* or boundary-delimited _..._
    if (
      line[i] === "*" ||
      (line[i] === "_" && (i === 0 || !/\w/.test(line[i - 1])))
    ) {
      const ch = line[i];
      let closeIdx = -1;
      let searchFrom = i + 1;
      while (searchFrom < line.length) {
        const candidate = line.indexOf(ch, searchFrom);
        if (candidate < 0) break;
        if (line[candidate - 1] !== "\\") {
          if (
            ch === "*" ||
            candidate + 1 === line.length ||
            !/\w/.test(line[candidate + 1])
          ) {
            closeIdx = candidate;
            break;
          }
        }
        searchFrom = candidate + 1;
      }
      if (closeIdx > i + 1) {
        flushText();
        out.push(
          <em key={`${keyPrefix}-i-${tokenIdx++}`}>
            {renderInlineLine(line.slice(i + 1, closeIdx), `${keyPrefix}-i${tokenIdx}`)}
          </em>
        );
        i = closeIdx + 1;
        continue;
      }
    }

    // 6. Link [label](url)
    if (line[i] === "[") {
      const closeBracket = line.indexOf("]", i + 1);
      if (closeBracket > i + 1 && line[closeBracket + 1] === "(") {
        const closeParen = line.indexOf(")", closeBracket + 2);
        if (closeParen > closeBracket + 2) {
          const label = line.slice(i + 1, closeBracket);
          const href = line.slice(closeBracket + 2, closeParen).trim();
          flushText();
          if (isSafeLinkHref(href)) {
            out.push(
              <a
                key={`${keyPrefix}-a-${tokenIdx++}`}
                href={href}
                className="datagrid-inline-link"
                target="_blank"
                rel="noreferrer"
                onClick={(e) => e.stopPropagation()}
              >
                {renderInlineLine(label, `${keyPrefix}-a${tokenIdx}`)}
              </a>
            );
          } else {
            out.push(label);
          }
          i = closeParen + 1;
          continue;
        }
      }
    }

    textBuf += line[i];
    i++;
  }

  flushText();
  return out;
}

function renderSafeCellMarkdown(raw: string): ReactNode {
  if (!raw) return null;
  // Unescape escaped pipe first; split <br> / newlines into visual breaks
  const unescapedPipes = raw.replace(/\\\|/g, "|");
  const lines = unescapedPipes.split(/<br\s*\/?>|\r?\n/i);

  return lines.map((line, idx) => (
    <React.Fragment key={idx}>
      {idx > 0 && <br />}
      {renderInlineLine(line, `l${idx}`)}
    </React.Fragment>
  ));
}

function formatAlignmentLabel(align: TableAlign): string {
  switch (align) {
    case TableAlign.TableAlignLeft:
      return "Trái";
    case TableAlign.TableAlignCenter:
      return "Giữa";
    case TableAlign.TableAlignRight:
      return "Phải";
    default:
      return "Mặc định";
  }
}

export const DataGridSurface = forwardRef<ActiveSurfaceHandle, DataGridSurfaceProps>(
  function DataGridSurface(
    {
      sessionId,
      revision,
      block,
      tableIndex,
      gridConfig,
      readOnly,
      highlight,
      onPatchTable,
      onUpdateGridView,
      mode = "full",
      headerExtra,
      surfaceRef
    },
    ref
  ) {
    const table = block.Table;
    const tableKey = `table#${tableIndex}`;

    const [quickSearch, setQuickSearch] = useState<string>("");
    const [showFilterPopover, setShowFilterPopover] = useState<boolean>(false);
    const [showColumnsPopover, setShowColumnsPopover] = useState<boolean>(false);
    const [openColMenuIdx, setOpenColMenuIdx] = useState<number | null>(null);

    const [editingCell, setEditingCell] = useState<EditingCell | null>(null);
    const [selectedCell, setSelectedCell] = useState<EditingCell | null>(null);
    const [draftValue, setDraftValue] = useState<string>("");
    const [busy, setBusy] = useState<boolean>(false);
    const [colWidths, setColWidths] = useState<Record<number, number>>({});

    const [scrollTop, setScrollTop] = useState<number>(0);
    const [viewportHeight, setViewportHeight] = useState<number>(
      DATAGRID_FALLBACK_VIEWPORT_HEIGHT
    );

    const rootRef = useRef<HTMLDivElement | null>(null);
    const scrollContainerRef = useRef<HTMLDivElement | null>(null);
    const editInputRef = useRef<HTMLInputElement | null>(null);
    const editCancelledRef = useRef<boolean>(false);
    const commitQueueRef = useRef<Promise<void>>(Promise.resolve());
    const inFlightCommitRef = useRef<Promise<void> | null>(null);

    // Keep latest edit state in refs for imperative flush()
    const editingCellRef = useRef<EditingCell | null>(null);
    editingCellRef.current = editingCell;
    const draftValueRef = useRef<string>("");
    draftValueRef.current = draftValue;

    const projection = useMemo(() => {
      if (!table) {
        return {
          projectedRows: [],
          visibleCols: [],
          isReordered: false,
          hasActiveViewRules: false,
          numericCols: new Set<number>()
        };
      }
      return projectTableView(table, gridConfig, quickSearch);
    }, [table, gridConfig, quickSearch]);

    const extraCellsSet = useMemo(
      () => new Set<number>(table?.ExtraCells ?? []),
      [table?.ExtraCells]
    );

    // Reset editing state when block ID changes
    useEffect(() => {
      setEditingCell(null);
      setOpenColMenuIdx(null);
    }, [block.ID]);

    // Measure scroll container height with deterministic 600px fallback
    useEffect(() => {
      const el = scrollContainerRef.current;
      if (!el) return;

      const updateHeight = () => {
        const h = el.clientHeight;
        setViewportHeight(h > 0 ? h : DATAGRID_FALLBACK_VIEWPORT_HEIGHT);
      };

      updateHeight();

      if (typeof ResizeObserver !== "undefined") {
        const ro = new ResizeObserver(updateHeight);
        ro.observe(el);
        return () => ro.disconnect();
      }
      window.addEventListener("resize", updateHeight);
      return () => window.removeEventListener("resize", updateHeight);
    }, []);

    // Close popovers on outside click
    useEffect(() => {
      if (!showFilterPopover && !showColumnsPopover && openColMenuIdx === null) {
        return;
      }
      const handleDocClick = (e: MouseEvent) => {
        const target = e.target as HTMLElement | null;
        if (!target) return;
        if (target.closest("[data-datagrid-popover]")) return;
        setShowFilterPopover(false);
        setShowColumnsPopover(false);
        setOpenColMenuIdx(null);
      };
      document.addEventListener("mousedown", handleDocClick);
      return () => document.removeEventListener("mousedown", handleDocClick);
    }, [showFilterPopover, showColumnsPopover, openColMenuIdx]);

    // Focus input when entering edit mode
    useEffect(() => {
      if (editingCell && editInputRef.current) {
        editInputRef.current.focus();
        editInputRef.current.select();
      }
    }, [editingCell]);

    const getRawCellValue = useCallback(
      (row: number, col: number): string => {
        if (!table) return "";
        if (row === -1) {
          return table.Headers[col] ?? "";
        }
        return table.Rows[row]?.[col] ?? "";
      },
      [table]
    );

    const commitCellEdit = useCallback(
      (target: EditingCell | null, nextValue: string): Promise<void> => {
        if (!target || !table || readOnly) {
          setEditingCell(null);
          editingCellRef.current = null;
          return commitQueueRef.current;
        }
        const original = getRawCellValue(target.row, target.col);
        setEditingCell(null);
        editingCellRef.current = null;

        if (nextValue === original) {
          return commitQueueRef.current;
        }

        const run = commitQueueRef.current.then(async () => {
          await onPatchTable(
            sessionId,
            revision,
            new TablePatchRequest({
              blockId: block.ID,
              cellEdits: [
                new TableCellEdit({
                  Row: target.row,
                  Col: target.col,
                  Value: nextValue
                })
              ]
            })
          );
        });
        inFlightCommitRef.current = run;
        const settled = run.then(
          () => {
            if (inFlightCommitRef.current === run) {
              inFlightCommitRef.current = null;
            }
          },
          () => {
            if (inFlightCommitRef.current === run) {
              inFlightCommitRef.current = null;
            }
          }
        );
        commitQueueRef.current = settled;
        return run;
      },
      [block.ID, getRawCellValue, onPatchTable, readOnly, revision, sessionId, table]
    );

    const surfaceHandle = useMemo<ActiveSurfaceHandle>(
      () => ({
        flush: async () => {
          if (editingCellRef.current && !editCancelledRef.current) {
            await commitCellEdit(editingCellRef.current, draftValueRef.current);
            return;
          }
          if (inFlightCommitRef.current) {
            await inFlightCommitRef.current;
            return;
          }
          await commitQueueRef.current;
        },
        focus: () => {
          scrollContainerRef.current?.focus();
        }
      }),
      [commitCellEdit]
    );

    useImperativeHandle(ref, () => surfaceHandle, [surfaceHandle]);
    useImperativeHandle(surfaceRef, () => surfaceHandle, [surfaceHandle]);

    const startEditingCell = useCallback(
      (row: number, col: number) => {
        if (readOnly || !table) return;
        editCancelledRef.current = false;
        const raw = getRawCellValue(row, col);
        const target = { row, col };
        setSelectedCell(target);
        setEditingCell(target);
        setDraftValue(raw);
      },
      [getRawCellValue, readOnly, table]
    );

    const handleEditKeyDown = useCallback(
      async (e: React.KeyboardEvent<HTMLInputElement>) => {
        const current = editingCellRef.current;
        if (!current) return;

        if (e.key === "Escape") {
          e.preventDefault();
          e.stopPropagation();
          editCancelledRef.current = true;
          setEditingCell(null);
          editingCellRef.current = null;
          return;
        }

        if (e.key === "Enter") {
          e.preventDefault();
          e.stopPropagation();
          await commitCellEdit(current, draftValueRef.current);
          return;
        }

        if (e.key === "Tab") {
          e.preventDefault();
          e.stopPropagation();
          const currentDraft = draftValueRef.current;
          await commitCellEdit(current, currentDraft);

          const visCols = projection.visibleCols;
          const projRows = projection.projectedRows;
          if (visCols.length === 0) return;

          const colPos = visCols.findIndex((c) => c.originalColIndex === current.col);
          if (colPos < 0) return;

          if (current.row === -1) {
            const nextColPos = e.shiftKey ? colPos - 1 : colPos + 1;
            if (nextColPos >= 0 && nextColPos < visCols.length) {
              startEditingCell(-1, visCols[nextColPos].originalColIndex);
            } else if (!e.shiftKey && projRows.length > 0) {
              startEditingCell(projRows[0].originalRowIndex, visCols[0].originalColIndex);
            }
            return;
          }

          const rowPos = projRows.findIndex((r) => r.originalRowIndex === current.row);
          if (rowPos < 0) return;

          let nextColPos = e.shiftKey ? colPos - 1 : colPos + 1;
          let nextRowPos = rowPos;
          if (nextColPos >= visCols.length) {
            nextColPos = 0;
            nextRowPos = rowPos + 1;
          } else if (nextColPos < 0) {
            nextColPos = visCols.length - 1;
            nextRowPos = rowPos - 1;
          }

          if (nextRowPos >= 0 && nextRowPos < projRows.length) {
            startEditingCell(
              projRows[nextRowPos].originalRowIndex,
              visCols[nextColPos].originalColIndex
            );
          }
        }
      },
      [commitCellEdit, projection.projectedRows, projection.visibleCols, startEditingCell]
    );

    const updateGridConfig = useCallback(
      async (next: Partial<GridViewConfig>) => {
        const merged = new GridViewConfig({
          sort: next.sort ?? gridConfig?.sort ?? [],
          filters: next.filters ?? gridConfig?.filters ?? [],
          hiddenColumns: next.hiddenColumns ?? gridConfig?.hiddenColumns ?? []
        });
        await onUpdateGridView(sessionId, tableKey, merged);
      },
      [gridConfig?.filters, gridConfig?.hiddenColumns, gridConfig?.sort, onUpdateGridView, sessionId, tableKey]
    );

    const handleHeaderSortClick = useCallback(
      (colHeader: string, shiftKey: boolean) => {
        const currentSort = gridConfig?.sort ?? [];
        const existingIdx = currentSort.findIndex((s) => s.column === colHeader);

        let nextSort: GridSortRule[];
        if (shiftKey) {
          nextSort = currentSort.map((s) => new GridSortRule(s));
          if (existingIdx < 0) {
            nextSort.push(new GridSortRule({ column: colHeader, direction: "asc" }));
          } else if (nextSort[existingIdx].direction === "asc") {
            nextSort[existingIdx] = new GridSortRule({
              column: colHeader,
              direction: "desc"
            });
          } else {
            nextSort.splice(existingIdx, 1);
          }
        } else {
          if (existingIdx < 0) {
            nextSort = [new GridSortRule({ column: colHeader, direction: "asc" })];
          } else if (currentSort[existingIdx].direction === "asc") {
            nextSort = [new GridSortRule({ column: colHeader, direction: "desc" })];
          } else {
            nextSort = [];
          }
        }

        void updateGridConfig({ sort: nextSort });
      },
      [gridConfig?.sort, updateGridConfig]
    );

    const handleClearViewRules = useCallback(() => {
      setQuickSearch("");
      setShowFilterPopover(false);
      setShowColumnsPopover(false);
      void onUpdateGridView(
        sessionId,
        tableKey,
        new GridViewConfig({
          sort: [],
          filters: [],
          hiddenColumns: []
        })
      );
    }, [onUpdateGridView, sessionId, tableKey]);

    const handleCommitSort = useCallback(async () => {
      if (!table || !projection.isReordered || readOnly || busy) return;
      const commitRowOrder = computeCommitRowOrder(table, gridConfig);
      setBusy(true);
      try {
        await onPatchTable(
          sessionId,
          revision,
          new TablePatchRequest({
            blockId: block.ID,
            commitRowOrder
          })
        );
        await onUpdateGridView(
          sessionId,
          tableKey,
          new GridViewConfig({
            sort: [],
            filters: gridConfig?.filters ?? [],
            hiddenColumns: gridConfig?.hiddenColumns ?? []
          })
        );
      } finally {
        setBusy(false);
      }
    }, [
      block.ID,
      busy,
      gridConfig,
      onPatchTable,
      onUpdateGridView,
      projection.isReordered,
      readOnly,
      revision,
      sessionId,
      table,
      tableKey
    ]);

    const handleAddRow = useCallback(async () => {
      if (!table || readOnly || busy) return;
      setBusy(true);
      try {
        await onPatchTable(
          sessionId,
          revision,
          new TablePatchRequest({
            blockId: block.ID,
            rowOps: [
              new TableRowOp({
                Kind: "insert",
                Index: table.Rows.length,
                ToIndex: 0,
                Cells: new Array(table.Headers.length).fill("")
              })
            ]
          })
        );
      } finally {
        setBusy(false);
      }
    }, [block.ID, busy, onPatchTable, readOnly, revision, sessionId, table]);

    const handleDeleteRow = useCallback(
      async (originalRowIndex: number) => {
        if (!table || readOnly || busy) return;
        setBusy(true);
        try {
          await onPatchTable(
            sessionId,
            revision,
            new TablePatchRequest({
              blockId: block.ID,
              rowOps: [
                new TableRowOp({
                  Kind: "delete",
                  Index: originalRowIndex,
                  ToIndex: 0,
                  Cells: []
                })
              ]
            })
          );
        } finally {
          setBusy(false);
        }
      },
      [block.ID, busy, onPatchTable, readOnly, revision, sessionId, table]
    );

    const handleInsertColumn = useCallback(
      async (atIndex: number) => {
        if (!table || readOnly || busy) return;
        setOpenColMenuIdx(null);
        setBusy(true);
        try {
          await onPatchTable(
            sessionId,
            revision,
            new TablePatchRequest({
              blockId: block.ID,
              colOps: [
                new TableColOp({
                  Kind: "insert",
                  Index: atIndex,
                  ToIndex: 0,
                  Header: `Cột ${table.Headers.length + 1}`,
                  Align: TableAlign.TableAlignNone
                })
              ]
            })
          );
        } finally {
          setBusy(false);
        }
      },
      [block.ID, busy, onPatchTable, readOnly, revision, sessionId, table]
    );

    const handleMoveColumn = useCallback(
      async (fromIndex: number, toIndex: number) => {
        if (!table || readOnly || busy) return;
        if (toIndex < 0 || toIndex >= table.Headers.length || fromIndex === toIndex) return;
        setOpenColMenuIdx(null);
        setBusy(true);
        try {
          await onPatchTable(
            sessionId,
            revision,
            new TablePatchRequest({
              blockId: block.ID,
              colOps: [
                new TableColOp({
                  Kind: "move",
                  Index: fromIndex,
                  ToIndex: toIndex,
                  Header: "",
                  Align: TableAlign.$zero
                })
              ]
            })
          );
        } finally {
          setBusy(false);
        }
      },
      [block.ID, busy, onPatchTable, readOnly, revision, sessionId, table]
    );

    const handleDeleteColumn = useCallback(
      async (colIndex: number) => {
        if (!table || readOnly || busy || table.Headers.length <= 1) return;
        setOpenColMenuIdx(null);
        setBusy(true);
        try {
          await onPatchTable(
            sessionId,
            revision,
            new TablePatchRequest({
              blockId: block.ID,
              colOps: [
                new TableColOp({
                  Kind: "delete",
                  Index: colIndex,
                  ToIndex: 0,
                  Header: "",
                  Align: TableAlign.$zero
                })
              ]
            })
          );
        } finally {
          setBusy(false);
        }
      },
      [block.ID, busy, onPatchTable, readOnly, revision, sessionId, table]
    );

    const handleSetColumnAlign = useCallback(
      async (colIndex: number, align: TableAlign) => {
        if (!table || readOnly || busy) return;
        setOpenColMenuIdx(null);
        setBusy(true);
        try {
          await onPatchTable(
            sessionId,
            revision,
            new TablePatchRequest({
              blockId: block.ID,
              alignmentOps: [
                new TableAlignOp({
                  Col: colIndex,
                  Align: align
                })
              ]
            })
          );
        } finally {
          setBusy(false);
        }
      },
      [block.ID, busy, onPatchTable, readOnly, revision, sessionId, table]
    );

    const handleToggleHiddenColumn = useCallback(
      (headerName: string) => {
        const currentHidden = gridConfig?.hiddenColumns ?? [];
        const exists = currentHidden.includes(headerName);
        const nextHidden = exists
          ? currentHidden.filter((c) => c !== headerName)
          : [...currentHidden, headerName];
        void updateGridConfig({ hiddenColumns: nextHidden });
      },
      [gridConfig?.hiddenColumns, updateGridConfig]
    );

    const handleStartResize = useCallback(
      (e: React.MouseEvent<HTMLSpanElement>, colIdx: number) => {
        e.preventDefault();
        e.stopPropagation();
        const startX = e.clientX;
        const startWidth = colWidths[colIdx] ?? DEFAULT_COL_WIDTH;

        const onMouseMove = (moveEvt: MouseEvent) => {
          const nextWidth = Math.max(
            MIN_COL_WIDTH,
            Math.min(MAX_COL_WIDTH, startWidth + (moveEvt.clientX - startX))
          );
          setColWidths((prev) => ({ ...prev, [colIdx]: nextWidth }));
        };

        const onMouseUp = () => {
          window.removeEventListener("mousemove", onMouseMove);
          window.removeEventListener("mouseup", onMouseUp);
        };

        window.addEventListener("mousemove", onMouseMove);
        window.addEventListener("mouseup", onMouseUp);
      },
      [colWidths]
    );

    // Filter builder helpers
    const filters = gridConfig?.filters ?? [];
    const hiddenColumns = gridConfig?.hiddenColumns ?? [];
    const sortRules = gridConfig?.sort ?? [];

    const handleAddFilterRule = useCallback(() => {
      if (!table || table.Headers.length === 0) return;
      const nextFilters = [
        ...filters.map((f) => new GridFilterRule(f)),
        new GridFilterRule({
          column: table.Headers[0] ?? "",
          op: "contains",
          value: ""
        })
      ];
      void updateGridConfig({ filters: nextFilters });
    }, [filters, table, updateGridConfig]);

    const handleUpdateFilterRule = useCallback(
      (idx: number, patch: Partial<GridFilterRule>) => {
        const nextFilters = filters.map((f, i) =>
          i === idx ? new GridFilterRule({ ...f, ...patch }) : new GridFilterRule(f)
        );
        void updateGridConfig({ filters: nextFilters });
      },
      [filters, updateGridConfig]
    );

    const handleRemoveFilterRule = useCallback(
      (idx: number) => {
        const nextFilters = filters
          .filter((_, i) => i !== idx)
          .map((f) => new GridFilterRule(f));
        void updateGridConfig({ filters: nextFilters });
      },
      [filters, updateGridConfig]
    );

    if (!table) {
      return null;
    }

    const isSyncFlashing =
      highlight != null &&
      highlight.revision === revision &&
      (!highlight.blockId || highlight.blockId === block.ID);

    // Virtualization math (EC-10)
    const totalProjected = projection.projectedRows.length;
    const shouldVirtualize = totalProjected > DATAGRID_VIRTUALIZE_THRESHOLD;
    const effectiveViewportHeight =
      viewportHeight > 0 ? viewportHeight : DATAGRID_FALLBACK_VIEWPORT_HEIGHT;
    const maxScrollTop = Math.max(
      0,
      totalProjected * DATAGRID_ROW_HEIGHT - effectiveViewportHeight
    );
    const clampedScrollTop = Math.min(scrollTop, maxScrollTop);

    let startIndex = 0;
    let endIndex = totalProjected;
    let topSpacerHeight = 0;
    let bottomSpacerHeight = 0;

    if (shouldVirtualize) {
      const firstVisible = Math.floor(clampedScrollTop / DATAGRID_ROW_HEIGHT);
      const visibleCount = Math.ceil(effectiveViewportHeight / DATAGRID_ROW_HEIGHT);
      startIndex = Math.max(0, firstVisible - DATAGRID_OVERSCAN_ROWS);
      endIndex = Math.min(
        totalProjected,
        firstVisible + visibleCount + DATAGRID_OVERSCAN_ROWS
      );
      topSpacerHeight = startIndex * DATAGRID_ROW_HEIGHT;
      bottomSpacerHeight = Math.max(0, (totalProjected - endIndex) * DATAGRID_ROW_HEIGHT);
    }

    const renderedRows = projection.projectedRows.slice(startIndex, endIndex);
    const colSpanAll = Math.max(1, projection.visibleCols.length + 1);

    return (
      <div
        ref={rootRef}
        className={`datagrid-surface ${
          mode === "inline" ? "is-inline" : "is-full"
        } ${isSyncFlashing ? "is-sync-flash" : ""}`}
        data-testid={`datagrid-surface-${tableIndex}`}
      >
        {/* Toolbar */}
        <div className="datagrid-toolbar" role="toolbar" aria-label="Công cụ bảng dữ liệu">
          <div className="datagrid-toolbar-group">
            {headerExtra}

            <div className="datagrid-search-wrap">
              <input
                type="text"
                className="datagrid-search-input"
                value={quickSearch}
                onChange={(e) => setQuickSearch(e.target.value)}
                placeholder="Tìm kiếm trong bảng..."
                aria-label="Tìm kiếm trong bảng"
                data-testid="datagrid-quick-search"
              />
              {quickSearch && (
                <button
                  type="button"
                  className="datagrid-search-clear"
                  onClick={() => setQuickSearch("")}
                  aria-label="Xóa tìm kiếm"
                  title="Xóa tìm kiếm"
                >
                  ×
                </button>
              )}
            </div>

            {/* Filter builder popover */}
            <div className="datagrid-popover-anchor" data-datagrid-popover="true">
              <button
                type="button"
                className={`mdui-btn mdui-btn-sm ${
                  filters.length > 0 ? "is-active-filter" : ""
                }`}
                onClick={() => {
                  setShowFilterPopover((v) => !v);
                  setShowColumnsPopover(false);
                  setOpenColMenuIdx(null);
                }}
                aria-expanded={showFilterPopover}
                data-testid="datagrid-filter-btn"
              >
                Bộ lọc{filters.length > 0 ? ` (${filters.length})` : ""}
              </button>

              {showFilterPopover && (
                <div
                  className="datagrid-popover datagrid-filter-popover"
                  role="dialog"
                  aria-label="Trình tạo bộ lọc"
                  data-testid="datagrid-filter-popover"
                >
                  <div className="datagrid-popover-header">
                    <span>Bộ lọc điều kiện (Sidecar-only)</span>
                    {filters.length > 0 && (
                      <button
                        type="button"
                        className="mdui-btn mdui-btn-ghost mdui-btn-sm"
                        onClick={() => void updateGridConfig({ filters: [] })}
                      >
                        Xóa hết
                      </button>
                    )}
                  </div>

                  {filters.length === 0 ? (
                    <div className="datagrid-popover-empty">
                      Chưa có điều kiện lọc nào.
                    </div>
                  ) : (
                    <div className="datagrid-filter-list">
                      {filters.map((rule, idx) => (
                        <div key={idx} className="datagrid-filter-row">
                          <select
                            aria-label={`Cột lọc ${idx + 1}`}
                            value={rule.column}
                            onChange={(e) =>
                              handleUpdateFilterRule(idx, { column: e.target.value })
                            }
                          >
                            {table.Headers.map((h, colIdx) => (
                              <option key={colIdx} value={h}>
                                {h || `Cột ${colIdx + 1}`}
                              </option>
                            ))}
                          </select>

                          <select
                            aria-label={`Toán tử lọc ${idx + 1}`}
                            value={rule.op}
                            onChange={(e) =>
                              handleUpdateFilterRule(idx, { op: e.target.value })
                            }
                          >
                            {FILTER_OPERATORS.map((op) => (
                              <option key={op.value} value={op.value}>
                                {op.label}
                              </option>
                            ))}
                          </select>

                          {rule.op !== "is_empty" && (
                            <input
                              type="text"
                              aria-label={`Giá trị lọc ${idx + 1}`}
                              value={rule.value}
                              placeholder="Giá trị..."
                              onChange={(e) =>
                                handleUpdateFilterRule(idx, { value: e.target.value })
                              }
                            />
                          )}

                          <button
                            type="button"
                            className="mdui-icon-btn"
                            aria-label={`Xóa điều kiện lọc ${idx + 1}`}
                            onClick={() => handleRemoveFilterRule(idx)}
                          >
                            ×
                          </button>
                        </div>
                      ))}
                    </div>
                  )}

                  <div className="datagrid-popover-footer">
                    <button
                      type="button"
                      className="mdui-btn mdui-btn-sm"
                      onClick={handleAddFilterRule}
                      data-testid="datagrid-add-filter-rule"
                    >
                      + Thêm điều kiện
                    </button>
                  </div>
                </div>
              )}
            </div>

            {/* Hidden columns toggle menu */}
            <div className="datagrid-popover-anchor" data-datagrid-popover="true">
              <button
                type="button"
                className={`mdui-btn mdui-btn-sm ${
                  hiddenColumns.length > 0 ? "is-active-filter" : ""
                }`}
                onClick={() => {
                  setShowColumnsPopover((v) => !v);
                  setShowFilterPopover(false);
                  setOpenColMenuIdx(null);
                }}
                aria-expanded={showColumnsPopover}
                data-testid="datagrid-columns-btn"
              >
                Cột ẩn{hiddenColumns.length > 0 ? ` (${hiddenColumns.length})` : ""}
              </button>

              {showColumnsPopover && (
                <div
                  className="datagrid-popover datagrid-columns-popover"
                  role="dialog"
                  aria-label="Ẩn hoặc hiện cột"
                  data-testid="datagrid-columns-popover"
                >
                  <div className="datagrid-popover-header">
                    <span>Hiển thị cột</span>
                    {hiddenColumns.length > 0 && (
                      <button
                        type="button"
                        className="mdui-btn mdui-btn-ghost mdui-btn-sm"
                        onClick={() => void updateGridConfig({ hiddenColumns: [] })}
                      >
                        Hiện tất cả
                      </button>
                    )}
                  </div>
                  <div className="datagrid-columns-list">
                    {table.Headers.map((h, idx) => {
                      const isHidden = hiddenColumns.includes(h);
                      return (
                        <label key={idx} className="datagrid-column-toggle">
                          <input
                            type="checkbox"
                            checked={!isHidden}
                            onChange={() => handleToggleHiddenColumn(h)}
                          />
                          <span>{h || `Cột ${idx + 1}`}</span>
                        </label>
                      );
                    })}
                  </div>
                </div>
              )}
            </div>

            <button
              type="button"
              className="mdui-btn mdui-btn-sm"
              disabled={readOnly || busy}
              onClick={() => void handleAddRow()}
              data-testid="datagrid-add-row"
            >
              + Hàng
            </button>

            <button
              type="button"
              className="mdui-btn mdui-btn-sm"
              disabled={readOnly || busy}
              onClick={() => void handleInsertColumn(table.Headers.length)}
              data-testid="datagrid-add-col"
            >
              + Cột
            </button>
          </div>

          <div className="datagrid-toolbar-group">
            {projection.hasActiveViewRules && (
              <span
                className="mdui-pill mdui-pill-sidecar datagrid-sidecar-badge"
                data-testid="datagrid-sidecar-badge"
              >
                <span>Lọc/Sắp xếp trên View (Sidecar)</span>
                <button
                  type="button"
                  className="datagrid-badge-clear"
                  onClick={handleClearViewRules}
                  aria-label="Xóa quy tắc View Sidecar"
                  title="Khôi phục hiển thị gốc"
                  data-testid="datagrid-sidecar-clear"
                >
                  ×
                </button>
              </span>
            )}

            <button
              type="button"
              className="mdui-btn mdui-btn-sm datagrid-commit-sort-btn"
              disabled={!projection.isReordered || readOnly || busy}
              onClick={() => void handleCommitSort()}
              data-testid="button-commit-sort"
              title={
                projection.isReordered
                  ? "Ghi thứ tự các hàng hiện tại vào file Markdown"
                  : "Bảng đang ở đúng thứ tự file gốc"
              }
            >
              Áp dụng thứ tự vào file
            </button>
          </div>
        </div>

        {/* Row count & metadata strip */}
        <div className="datagrid-meta-strip">
          <span className="tabular-nums">
            {totalProjected} / {table.Rows.length} hàng · {projection.visibleCols.length} /{" "}
            {table.Headers.length} cột
          </span>
          {table.ExtraCells && table.ExtraCells.length > 0 && (
            <span className="datagrid-extra-summary" data-testid="datagrid-extra-cells-banner">
              ⚠ {table.ExtraCells.length} hàng có ô thừa vượt số cột tiêu đề (EC-04)
            </span>
          )}
        </div>

        {/* Table Scroll Viewport */}
        <div
          ref={scrollContainerRef}
          className="datagrid-scroll"
          tabIndex={0}
          onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
          data-testid="datagrid-scroll-container"
        >
          <table className="datagrid-table" role="grid">
            <thead>
              <tr>
                {projection.visibleCols.map((vc, visIdx) => {
                  const origCol = vc.originalColIndex;
                  const sortIdx = sortRules.findIndex((s) => s.column === vc.header);
                  const sortRule = sortIdx >= 0 ? sortRules[sortIdx] : null;
                  const isEditingHeader =
                    editingCell?.row === -1 && editingCell?.col === origCol;
                  const widthPx = colWidths[origCol] ?? DEFAULT_COL_WIDTH;
                  const align = table.Alignments[origCol] ?? TableAlign.TableAlignNone;
                  const isNumeric = projection.numericCols.has(origCol);
                  const alignClass =
                    align === TableAlign.TableAlignRight ||
                    (align === TableAlign.TableAlignNone && isNumeric)
                      ? "align-right"
                      : align === TableAlign.TableAlignCenter
                        ? "align-center"
                        : "align-left";

                  return (
                    <th
                      key={origCol}
                      scope="col"
                      style={{ width: widthPx, minWidth: widthPx }}
                      className={`datagrid-th ${alignClass} ${
                        visIdx === 0 ? "datagrid-col-sticky" : ""
                      } ${isEditingHeader ? "is-editing" : ""} ${
                        sortRule ? "is-sorted" : ""
                      }`}
                      aria-sort={
                        sortRule?.direction === "asc"
                          ? "ascending"
                          : sortRule?.direction === "desc"
                            ? "descending"
                            : "none"
                      }
                    >
                      {isEditingHeader ? (
                        <input
                          ref={editInputRef}
                          type="text"
                          className="datagrid-cell-input"
                          value={draftValue}
                          aria-label={`Sửa tiêu đề cột ${origCol + 1}`}
                          onChange={(e) => setDraftValue(e.target.value)}
                          onKeyDown={(e) => void handleEditKeyDown(e)}
                          onBlur={() => {
                            if (!editCancelledRef.current) {
                              void commitCellEdit(editingCellRef.current, draftValueRef.current);
                            }
                          }}
                        />
                      ) : (
                        <div className="datagrid-th-inner">
                          <button
                            type="button"
                            className="datagrid-th-sort-btn"
                            onClick={(e) =>
                              handleHeaderSortClick(vc.header, e.shiftKey)
                            }
                            onDoubleClick={(e) => {
                              e.stopPropagation();
                              startEditingCell(-1, origCol);
                            }}
                            title="Click: sắp xếp (Shift+Click: đa cột) · Double-click: đổi tên"
                            data-testid={`datagrid-header-${origCol}`}
                          >
                            <span className="datagrid-th-label">
                              {vc.header || `Cột ${origCol + 1}`}
                            </span>
                            <span
                              className={`datagrid-sort-indicator ${
                                sortRule ? "is-active" : ""
                              }`}
                            >
                              {sortRule?.direction === "asc"
                                ? "↑"
                                : sortRule?.direction === "desc"
                                  ? "↓"
                                  : "↕"}
                              {sortRules.length > 1 && sortRule && (
                                <span className="datagrid-sort-order">
                                  {sortIdx + 1}
                                </span>
                              )}
                            </span>
                          </button>

                          <div
                            className="datagrid-popover-anchor"
                            data-datagrid-popover="true"
                          >
                            <button
                              type="button"
                              className="datagrid-th-menu-btn"
                              aria-label={`Menu cột ${vc.header || origCol + 1}`}
                              data-testid={`datagrid-col-menu-btn-${origCol}`}
                              onClick={(e) => {
                                e.stopPropagation();
                                setShowFilterPopover(false);
                                setShowColumnsPopover(false);
                                setOpenColMenuIdx((cur) =>
                                  cur === origCol ? null : origCol
                                );
                              }}
                            >
                              ⋮
                            </button>

                            {openColMenuIdx === origCol && (
                              <div
                                className="datagrid-popover datagrid-col-menu"
                                role="menu"
                                data-testid={`datagrid-col-menu-${origCol}`}
                              >
                                <div className="datagrid-menu-section-label">
                                  Căn lề ({formatAlignmentLabel(align)})
                                </div>
                                <div className="datagrid-menu-align-row">
                                  <button
                                    type="button"
                                    role="menuitem"
                                    disabled={readOnly || busy}
                                    className={
                                      align === TableAlign.TableAlignLeft
                                        ? "is-selected"
                                        : ""
                                    }
                                    onClick={() =>
                                      void handleSetColumnAlign(
                                        origCol,
                                        TableAlign.TableAlignLeft
                                      )
                                    }
                                  >
                                    Trái
                                  </button>
                                  <button
                                    type="button"
                                    role="menuitem"
                                    disabled={readOnly || busy}
                                    className={
                                      align === TableAlign.TableAlignCenter
                                        ? "is-selected"
                                        : ""
                                    }
                                    onClick={() =>
                                      void handleSetColumnAlign(
                                        origCol,
                                        TableAlign.TableAlignCenter
                                      )
                                    }
                                  >
                                    Giữa
                                  </button>
                                  <button
                                    type="button"
                                    role="menuitem"
                                    disabled={readOnly || busy}
                                    className={
                                      align === TableAlign.TableAlignRight
                                        ? "is-selected"
                                        : ""
                                    }
                                    onClick={() =>
                                      void handleSetColumnAlign(
                                        origCol,
                                        TableAlign.TableAlignRight
                                      )
                                    }
                                  >
                                    Phải
                                  </button>
                                </div>

                                <div className="datagrid-menu-divider" />

                                <button
                                  type="button"
                                  role="menuitem"
                                  disabled={readOnly}
                                  onClick={() => {
                                    setOpenColMenuIdx(null);
                                    startEditingCell(-1, origCol);
                                  }}
                                >
                                  Đổi tên cột
                                </button>
                                <button
                                  type="button"
                                  role="menuitem"
                                  disabled={readOnly || busy}
                                  onClick={() => void handleInsertColumn(origCol)}
                                >
                                  Chèn cột bên trái
                                </button>
                                <button
                                  type="button"
                                  role="menuitem"
                                  disabled={readOnly || busy}
                                  onClick={() => void handleInsertColumn(origCol + 1)}
                                >
                                  Chèn cột bên phải
                                </button>
                                <button
                                  type="button"
                                  role="menuitem"
                                  disabled={readOnly || busy || origCol === 0}
                                  onClick={() =>
                                    void handleMoveColumn(origCol, origCol - 1)
                                  }
                                >
                                  Di chuyển sang trái
                                </button>
                                <button
                                  type="button"
                                  role="menuitem"
                                  disabled={
                                    readOnly ||
                                    busy ||
                                    origCol >= table.Headers.length - 1
                                  }
                                  onClick={() =>
                                    void handleMoveColumn(origCol, origCol + 1)
                                  }
                                >
                                  Di chuyển sang phải
                                </button>

                                <div className="datagrid-menu-divider" />

                                <button
                                  type="button"
                                  role="menuitem"
                                  onClick={() => {
                                    setOpenColMenuIdx(null);
                                    handleToggleHiddenColumn(vc.header);
                                  }}
                                >
                                  Ẩn cột (Sidecar)
                                </button>
                                <button
                                  type="button"
                                  role="menuitem"
                                  className="is-danger"
                                  disabled={
                                    readOnly || busy || table.Headers.length <= 1
                                  }
                                  onClick={() => void handleDeleteColumn(origCol)}
                                >
                                  Xóa cột
                                </button>
                              </div>
                            )}
                          </div>

                          <span
                            role="separator"
                            aria-orientation="vertical"
                            aria-label={`Thay đổi độ rộng cột ${vc.header || origCol + 1}`}
                            className="datagrid-col-resizer"
                            onMouseDown={(e) => handleStartResize(e, origCol)}
                            onClick={(e) => e.stopPropagation()}
                          />
                        </div>
                      )}
                    </th>
                  );
                })}
                <th scope="col" className="datagrid-th datagrid-th-actions">
                  Hành động
                </th>
              </tr>
            </thead>

            <tbody>
              {projection.visibleCols.length === 0 ? (
                <tr>
                  <td colSpan={colSpanAll} className="datagrid-empty-row">
                    Tất cả cột đang bị ẩn trên View.{" "}
                    <button
                      type="button"
                      className="mdui-btn mdui-btn-sm"
                      onClick={() => void updateGridConfig({ hiddenColumns: [] })}
                    >
                      Hiện tất cả cột
                    </button>
                  </td>
                </tr>
              ) : renderedRows.length === 0 ? (
                <tr>
                  <td colSpan={colSpanAll} className="datagrid-empty-row">
                    {table.Rows.length === 0
                      ? "Bảng chưa có hàng dữ liệu nào."
                      : "Không có hàng nào khớp điều kiện lọc."}
                  </td>
                </tr>
              ) : (
                <>
                  {topSpacerHeight > 0 && (
                    <tr aria-hidden="true" className="datagrid-spacer-row">
                      <td
                        colSpan={colSpanAll}
                        style={{ height: topSpacerHeight, padding: 0, border: 0 }}
                      />
                    </tr>
                  )}

                  {renderedRows.map((projRow) => {
                    const origRow = projRow.originalRowIndex;
                    const hasExtraCells = extraCellsSet.has(origRow);

                    return (
                      <tr
                        key={origRow}
                        className={`datagrid-tr ${
                          hasExtraCells ? "is-extra-cells-warning" : ""
                        }`}
                        data-row-index={origRow}
                      >
                        {projection.visibleCols.map((vc, visIdx) => {
                          const origCol = vc.originalColIndex;
                          const rawCell = projRow.cells[visIdx] ?? "";
                          const isEditing =
                            editingCell?.row === origRow && editingCell?.col === origCol;
                          const isSelected =
                            selectedCell?.row === origRow && selectedCell?.col === origCol;
                          const isNumeric = projection.numericCols.has(origCol);
                          const align =
                            table.Alignments[origCol] ?? TableAlign.TableAlignNone;
                          const alignClass =
                            align === TableAlign.TableAlignRight ||
                            (align === TableAlign.TableAlignNone && isNumeric)
                              ? "align-right"
                              : align === TableAlign.TableAlignCenter
                                ? "align-center"
                                : "align-left";
                          const widthPx = colWidths[origCol] ?? DEFAULT_COL_WIDTH;

                          return (
                            <td
                              key={origCol}
                              style={{ width: widthPx, minWidth: widthPx }}
                              tabIndex={isEditing ? -1 : 0}
                              className={`datagrid-td ${alignClass} ${
                                isNumeric ? "is-numeric" : ""
                              } ${visIdx === 0 ? "datagrid-col-sticky" : ""} ${
                                isEditing ? "is-editing" : ""
                              } ${isSelected ? "is-selected" : ""}`}
                              data-testid={`datagrid-cell-${origRow}-${origCol}`}
                              onClick={() =>
                                setSelectedCell({ row: origRow, col: origCol })
                              }
                              onDoubleClick={() => startEditingCell(origRow, origCol)}
                              onKeyDown={(e) => {
                                if (isEditing) return;
                                if (e.key === "Enter" || e.key === "F2") {
                                  e.preventDefault();
                                  startEditingCell(origRow, origCol);
                                }
                              }}
                              title={unescapeTableCellDisplay(rawCell)}
                            >
                              {isEditing ? (
                                <input
                                  ref={editInputRef}
                                  type="text"
                                  className="datagrid-cell-input"
                                  value={draftValue}
                                  aria-label={`Sửa ô hàng ${origRow + 1} cột ${
                                    vc.header || origCol + 1
                                  }`}
                                  onChange={(e) => setDraftValue(e.target.value)}
                                  onKeyDown={(e) => void handleEditKeyDown(e)}
                                  onBlur={() => {
                                    if (!editCancelledRef.current) {
                                      void commitCellEdit(
                                        editingCellRef.current,
                                        draftValueRef.current
                                      );
                                    }
                                  }}
                                />
                              ) : (
                                <div className="datagrid-cell-content">
                                  {renderSafeCellMarkdown(rawCell)}
                                </div>
                              )}
                            </td>
                          );
                        })}

                        <td className="datagrid-td datagrid-td-actions">
                          {hasExtraCells && (
                            <span
                              className="datagrid-row-warning"
                              data-testid={`datagrid-row-warning-${origRow}`}
                              title="Hàng này có số ô vượt quá số cột tiêu đề (EC-04)"
                              aria-label="Cảnh báo hàng có ô thừa"
                            >
                              ⚠
                            </span>
                          )}
                          <button
                            type="button"
                            className="mdui-icon-btn datagrid-row-delete-btn"
                            disabled={readOnly || busy}
                            onClick={() => void handleDeleteRow(origRow)}
                            aria-label={`Xóa hàng ${origRow + 1}`}
                            title={`Xóa hàng ${origRow + 1}`}
                            data-testid={`datagrid-delete-row-${origRow}`}
                          >
                            ×
                          </button>
                        </td>
                      </tr>
                    );
                  })}

                  {bottomSpacerHeight > 0 && (
                    <tr aria-hidden="true" className="datagrid-spacer-row">
                      <td
                        colSpan={colSpanAll}
                        style={{ height: bottomSpacerHeight, padding: 0, border: 0 }}
                      />
                    </tr>
                  )}
                </>
              )}
            </tbody>
          </table>
        </div>
      </div>
    );
  }
);
