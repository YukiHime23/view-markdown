import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  Block,
  BlockKind,
  ParsedDocument,
  TableAlign,
  TableBlock
} from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import {
  DocumentUIState,
  GridFilterRule,
  GridSortRule,
  GridViewConfig,
  LensKind
} from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import { TablePatchRequest } from "../../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import { DataGridLens } from "./DataGridLens.tsx";

function makeTableBlock(
  id: string,
  headers: string[],
  rows: string[][],
  opts?: {
    alignments?: TableAlign[];
    extraCells?: number[];
  }
): Block {
  return new Block({
    ID: id,
    Kind: BlockKind.BlockKindTable,
    Table: new TableBlock({
      Headers: headers,
      Alignments: opts?.alignments ?? headers.map(() => TableAlign.TableAlignNone),
      Rows: rows,
      ExtraCells: opts?.extraCells ?? []
    })
  });
}

function makeDoc(blocks: Block[]): ParsedDocument {
  return new ParsedDocument({
    Blocks: blocks
  });
}

function makeUIState(gridViews?: Record<string, GridViewConfig>): DocumentUIState {
  return new DocumentUIState({
    canonicalPath: "/tmp/doc.md",
    activeLens: LensKind.LensDataGrid,
    gridViews: gridViews ?? {}
  });
}

describe("DataGridLens", () => {
  it("renders EC-06 empty state with 0 tables, does not auto-mutate, and wires return/template buttons", () => {
    const onReturnToDocument = vi.fn();
    const onAppendTemplate = vi.fn().mockResolvedValue(null);
    const onPatchTable = vi.fn().mockResolvedValue(null);
    const onUpdateGridView = vi.fn().mockResolvedValue(null);

    render(
      <DataGridLens
        sessionId="sess-1"
        revision={3}
        document={makeDoc([])}
        uiState={makeUIState()}
        onPatchTable={onPatchTable}
        onUpdateGridView={onUpdateGridView}
        onAppendTemplate={onAppendTemplate}
        onReturnToDocument={onReturnToDocument}
      />
    );

    expect(screen.getByTestId("datagrid-empty-state")).toBeInTheDocument();
    expect(onAppendTemplate).not.toHaveBeenCalled();
    expect(onPatchTable).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId("datagrid-return-document"));
    expect(onReturnToDocument).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByTestId("datagrid-append-template"));
    expect(onAppendTemplate).toHaveBeenCalledTimes(1);
    expect(onAppendTemplate.mock.calls[0][0]).toBe("sess-1");
    expect(onAppendTemplate.mock.calls[0][1]).toBe(3);
    expect(onAppendTemplate.mock.calls[0][2]).toContain("| Cột 1 | Cột 2 | Cột 3 |");
  });

  it("switches between table#0 and table#1 when multiple tables exist", async () => {
    const table0 = makeTableBlock("tbl-0", ["Tên", "Điểm"], [["An", "10"]]);
    const table1 = makeTableBlock("tbl-1", ["Mã", "Kho"], [["SP01", "Hà Nội"]]);

    render(
      <DataGridLens
        sessionId="sess-1"
        revision={1}
        document={makeDoc([table0, table1])}
        uiState={makeUIState()}
        onPatchTable={vi.fn().mockResolvedValue(null)}
        onUpdateGridView={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    expect(screen.getByTestId("datagrid-surface-0")).toBeInTheDocument();
    expect(screen.getByTestId("datagrid-cell-0-0")).toHaveTextContent("An");

    const selector = screen.getByTestId("datagrid-table-selector") as HTMLSelectElement;
    fireEvent.change(selector, { target: { value: "1" } });

    await waitFor(() => {
      expect(screen.getByTestId("datagrid-surface-1")).toBeInTheDocument();
    });
    expect(screen.getByTestId("datagrid-cell-0-0")).toHaveTextContent("SP01");
    expect(screen.getByTestId("datagrid-cell-0-1")).toHaveTextContent("Hà Nội");
  });

  it("updates Sidecar only on header sort click (no onPatchTable) and displays sidecar badge + enabled commit sort button", () => {
    const table0 = makeTableBlock(
      "tbl-0",
      ["Tên", "Điểm"],
      [
        ["An", "10"],
        ["Bình", "30"],
        ["Cường", "20"]
      ]
    );
    const onPatchTable = vi.fn().mockResolvedValue(null);
    const onUpdateGridView = vi.fn().mockResolvedValue(null);

    const { rerender } = render(
      <DataGridLens
        sessionId="sess-1"
        revision={2}
        document={makeDoc([table0])}
        uiState={makeUIState()}
        onPatchTable={onPatchTable}
        onUpdateGridView={onUpdateGridView}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    expect(screen.queryByTestId("datagrid-sidecar-badge")).not.toBeInTheDocument();
    expect(screen.getByTestId("button-commit-sort")).toBeDisabled();

    fireEvent.click(screen.getByTestId("datagrid-header-1"));

    expect(onPatchTable).not.toHaveBeenCalled();
    expect(onUpdateGridView).toHaveBeenCalledTimes(1);
    const [sid, key, cfg] = onUpdateGridView.mock.calls[0];
    expect(sid).toBe("sess-1");
    expect(key).toBe("table#0");
    expect(cfg.sort).toEqual([
      expect.objectContaining({ column: "Điểm", direction: "asc" })
    ]);

    // Re-render with persisted Sidecar GridViewConfig
    rerender(
      <DataGridLens
        sessionId="sess-1"
        revision={2}
        document={makeDoc([table0])}
        uiState={makeUIState({
          "table#0": cfg
        })}
        onPatchTable={onPatchTable}
        onUpdateGridView={onUpdateGridView}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    expect(screen.getByTestId("datagrid-sidecar-badge")).toBeInTheDocument();
    expect(screen.getByTestId("button-commit-sort")).toBeEnabled();
  });

  it("edits a cell while reverse-sorted and filtered, patching exact originalRowIndex and originalColIndex", async () => {
    const table0 = makeTableBlock(
      "tbl-0",
      ["Tên", "Trạng thái", "Ghi chú"],
      [
        ["An", "skip", "Ghi 0"],
        ["Bình", "keep", "Ghi 1"],
        ["Cường", "skip", "Ghi 2"],
        ["Dũng", "keep", "A \\| B<br>C"]
      ]
    );

    const onPatchTable = vi.fn().mockResolvedValue(null);
    const viewCfg = new GridViewConfig({
      sort: [new GridSortRule({ column: "Tên", direction: "desc" })],
      filters: [
        new GridFilterRule({ column: "Trạng thái", op: "equals", value: "keep" })
      ],
      hiddenColumns: ["Trạng thái"]
    });

    const { container } = render(
      <DataGridLens
        sessionId="sess-1"
        revision={5}
        document={makeDoc([table0])}
        uiState={makeUIState({ "table#0": viewCfg })}
        onPatchTable={onPatchTable}
        onUpdateGridView={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    // Reverse sort places Dũng (origRow=3) first, then Bình (origRow=1)
    const rows = Array.from(container.querySelectorAll("tbody tr")).map((tr) =>
      tr.getAttribute("data-row-index")
    );
    expect(rows).toEqual(["3", "1"]);

    // Column 1 ("Trạng thái") is hidden, so column "Ghi chú" is originalColIndex = 2
    const targetCell = screen.getByTestId("datagrid-cell-3-2");
    // Unescaped display in read mode
    expect(targetCell).toHaveTextContent("A | BC");

    fireEvent.doubleClick(targetCell);
    const input = screen.getByLabelText("Sửa ô hàng 4 cột Ghi chú") as HTMLInputElement;
    // Raw Markdown preserved in edit mode
    expect(input.value).toBe("A \\| B<br>C");

    fireEvent.change(input, { target: { value: "Đã sửa" } });
    fireEvent.keyDown(input, { key: "Enter" });

    await waitFor(() => {
      expect(onPatchTable).toHaveBeenCalledTimes(1);
    });

    const req = onPatchTable.mock.calls[0][2] as TablePatchRequest;
    expect(onPatchTable.mock.calls[0][0]).toBe("sess-1");
    expect(onPatchTable.mock.calls[0][1]).toBe(5);
    expect(req.blockId).toBe("tbl-0");
    expect(req.cellEdits).toHaveLength(1);
    expect(req.cellEdits?.[0]).toEqual(
      expect.objectContaining({
        Row: 3,
        Col: 2,
        Value: "Đã sửa"
      })
    );
  });

  it("commits full 0..N-1 row order on Commit Sort even when rows are filtered, then clears Sidecar sort", async () => {
    const table0 = makeTableBlock(
      "tbl-0",
      ["Tên", "Điểm", "Loại"],
      [
        ["Row0", "10", "keep"],
        ["Row1", "50", "hide"],
        ["Row2", "30", "keep"],
        ["Row3", "20", "hide"]
      ]
    );

    const onPatchTable = vi.fn().mockResolvedValue(null);
    const onUpdateGridView = vi.fn().mockResolvedValue(null);

    const viewCfg = new GridViewConfig({
      sort: [new GridSortRule({ column: "Điểm", direction: "desc" })],
      filters: [new GridFilterRule({ column: "Loại", op: "equals", value: "keep" })],
      hiddenColumns: ["Loại"]
    });

    render(
      <DataGridLens
        sessionId="sess-1"
        revision={7}
        document={makeDoc([table0])}
        uiState={makeUIState({ "table#0": viewCfg })}
        onPatchTable={onPatchTable}
        onUpdateGridView={onUpdateGridView}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    fireEvent.click(screen.getByTestId("button-commit-sort"));

    await waitFor(() => {
      expect(onPatchTable).toHaveBeenCalledTimes(1);
      expect(onUpdateGridView).toHaveBeenCalledTimes(1);
    });

    const req = onPatchTable.mock.calls[0][2] as TablePatchRequest;
    expect(req.blockId).toBe("tbl-0");
    // Descending by Điểm across ALL 4 rows: 50(1), 30(2), 20(3), 10(0)
    expect(req.commitRowOrder).toEqual([1, 2, 3, 0]);

    const [sid, tableKey, clearedCfg] = onUpdateGridView.mock.calls[0];
    expect(sid).toBe("sess-1");
    expect(tableKey).toBe("table#0");
    expect(clearedCfg.sort).toEqual([]);
    expect(clearedCfg.filters).toHaveLength(1);
    expect(clearedCfg.hiddenColumns).toEqual(["Loại"]);
  });

  it("supports header edit (Row: -1), + Hàng, + Cột, alignment change, and ExtraCells (EC-04) warning", async () => {
    const table0 = makeTableBlock(
      "tbl-0",
      ["Tên", "Điểm"],
      [
        ["An", "10"],
        ["Bình", "20"]
      ],
      { extraCells: [1] }
    );

    const onPatchTable = vi.fn().mockResolvedValue(null);

    render(
      <DataGridLens
        sessionId="sess-1"
        revision={9}
        document={makeDoc([table0])}
        uiState={makeUIState()}
        onPatchTable={onPatchTable}
        onUpdateGridView={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    // EC-04 ExtraCells banner & row warning
    expect(screen.getByTestId("datagrid-extra-cells-banner")).toBeInTheDocument();
    expect(screen.getByTestId("datagrid-row-warning-1")).toBeInTheDocument();
    expect(screen.queryByTestId("datagrid-row-warning-0")).not.toBeInTheDocument();

    // Header edit -> Row: -1
    fireEvent.doubleClick(screen.getByTestId("datagrid-header-0"));
    const headerInput = screen.getByLabelText("Sửa tiêu đề cột 1") as HTMLInputElement;
    fireEvent.change(headerInput, { target: { value: "Họ tên" } });
    fireEvent.keyDown(headerInput, { key: "Enter" });

    await waitFor(() => expect(onPatchTable).toHaveBeenCalledTimes(1));
    const headerReq = onPatchTable.mock.calls[0][2] as TablePatchRequest;
    expect(headerReq.cellEdits?.[0]).toEqual(
      expect.objectContaining({ Row: -1, Col: 0, Value: "Họ tên" })
    );

    // + Hàng
    fireEvent.click(screen.getByTestId("datagrid-add-row"));
    await waitFor(() => expect(onPatchTable).toHaveBeenCalledTimes(2));
    const addRowReq = onPatchTable.mock.calls[1][2] as TablePatchRequest;
    expect(addRowReq.rowOps?.[0]).toEqual(
      expect.objectContaining({ Kind: "insert", Index: 2, Cells: ["", ""] })
    );

    // + Cột
    fireEvent.click(screen.getByTestId("datagrid-add-col"));
    await waitFor(() => expect(onPatchTable).toHaveBeenCalledTimes(3));
    const addColReq = onPatchTable.mock.calls[2][2] as TablePatchRequest;
    expect(addColReq.colOps?.[0]).toEqual(
      expect.objectContaining({ Kind: "insert", Index: 2, Header: "Cột 3" })
    );

    // Alignment change via column menu
    fireEvent.click(screen.getByTestId("datagrid-col-menu-btn-0"));
    const menu = screen.getByTestId("datagrid-col-menu-0");
    const alignRightBtn = Array.from(menu.querySelectorAll("button")).find(
      (btn) => btn.textContent === "Phải"
    );
    expect(alignRightBtn).toBeDefined();
    fireEvent.click(alignRightBtn!);

    await waitFor(() => expect(onPatchTable).toHaveBeenCalledTimes(4));
    const alignReq = onPatchTable.mock.calls[3][2] as TablePatchRequest;
    expect(alignReq.alignmentOps?.[0]).toEqual(
      expect.objectContaining({ Col: 0, Align: TableAlign.TableAlignRight })
    );
  });

  it("virtualizes 5,000 rows (EC-10) keeping tbody tr count < 80 with jsdom fallback and handles scroll cleanly", () => {
    const rows5000 = Array.from({ length: 5000 }, (_, i) => [
      `Item ${i}`,
      String(i * 10)
    ]);
    const bigTable = makeTableBlock("tbl-5k", ["Name", "Value"], rows5000);

    const { container } = render(
      <DataGridLens
        sessionId="sess-5k"
        revision={1}
        document={makeDoc([bigTable])}
        uiState={makeUIState()}
        onPatchTable={vi.fn().mockResolvedValue(null)}
        onUpdateGridView={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    const initialTrs = container.querySelectorAll("tbody tr");
    expect(initialTrs.length).toBeGreaterThan(0);
    expect(initialTrs.length).toBeLessThan(80);
    expect(screen.getByTestId("datagrid-cell-0-0")).toHaveTextContent("Item 0");

    const scrollEl = screen.getByTestId("datagrid-scroll-container");
    Object.defineProperty(scrollEl, "scrollTop", {
      value: 34000,
      writable: true,
      configurable: true
    });
    fireEvent.scroll(scrollEl);

    const scrolledTrs = container.querySelectorAll("tbody tr");
    expect(scrolledTrs.length).toBeGreaterThan(0);
    expect(scrolledTrs.length).toBeLessThan(80);
    expect(screen.getByTestId("datagrid-cell-1000-0")).toHaveTextContent("Item 1000");
    expect(screen.queryByTestId("datagrid-cell-0-0")).not.toBeInTheDocument();
  });

  it("handles empty table (0 body rows) with sort/filter and keeps commitSort disabled", () => {
    const emptyTable = makeTableBlock("tbl-empty", ["Col A", "Col B"], []);
    const onPatchTable = vi.fn().mockResolvedValue(null);
    const onUpdateGridView = vi.fn().mockResolvedValue(null);

    const viewCfg = new GridViewConfig({
      sort: [new GridSortRule({ column: "Col A", direction: "asc" })],
      filters: [new GridFilterRule({ column: "Col B", op: "contains", value: "foo" })]
    });

    render(
      <DataGridLens
        sessionId="sess-empty"
        revision={1}
        document={makeDoc([emptyTable])}
        uiState={makeUIState({ "table#0": viewCfg })}
        onPatchTable={onPatchTable}
        onUpdateGridView={onUpdateGridView}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    expect(screen.getByText("Bảng chưa có hàng dữ liệu nào.")).toBeInTheDocument();
    expect(screen.getByTestId("datagrid-sidecar-badge")).toBeInTheDocument();
    expect(screen.getByTestId("button-commit-sort")).toBeDisabled();
    expect(onPatchTable).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId("datagrid-header-0"));
    expect(onUpdateGridView).toHaveBeenCalledTimes(1);
    expect(onPatchTable).not.toHaveBeenCalled();
  });

  it("commits full 0..N-1 row order with filtered subset + hiddenColumns + ExtraCells (EC-04)", async () => {
    const table0 = makeTableBlock(
      "tbl-extra",
      ["Tên", "Điểm", "Ẩn"],
      [
        ["B", "20", "keep"],
        ["A", "50", "hide"],
        ["C", "10", "keep"],
        ["D", "40", "hide"]
      ],
      { extraCells: [1, 3] }
    );

    const onPatchTable = vi.fn().mockResolvedValue(null);
    const onUpdateGridView = vi.fn().mockResolvedValue(null);
    const viewCfg = new GridViewConfig({
      sort: [new GridSortRule({ column: "Điểm", direction: "desc" })],
      filters: [new GridFilterRule({ column: "Ẩn", op: "equals", value: "keep" })],
      hiddenColumns: ["Ẩn"]
    });

    render(
      <DataGridLens
        sessionId="sess-extra"
        revision={4}
        document={makeDoc([table0])}
        uiState={makeUIState({ "table#0": viewCfg })}
        onPatchTable={onPatchTable}
        onUpdateGridView={onUpdateGridView}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    // ExtraCells banner indicates 2 rows have extra cells even when filtered out
    expect(screen.getByTestId("datagrid-extra-cells-banner")).toBeInTheDocument();
    expect(screen.queryByTestId("datagrid-row-warning-0")).not.toBeInTheDocument();

    fireEvent.click(screen.getByTestId("button-commit-sort"));
    await waitFor(() => expect(onPatchTable).toHaveBeenCalledTimes(1));

    const req = onPatchTable.mock.calls[0][2] as TablePatchRequest;
    // Full permutation of all 4 rows sorted by Điểm desc: 50(1), 40(3), 20(0), 10(2)
    expect(req.commitRowOrder).toEqual([1, 3, 0, 2]);
  });

  it("blocks protocol-relative //evil.com and backslash \\\\evil.com links in table cell rendering", () => {
    const table0 = makeTableBlock(
      "tbl-links",
      ["Link"],
      [
        ["[proto](//evil.com)"],
        ["[backslash](\\\\evil.com)"],
        ["[safe](https://example.com)"]
      ]
    );

    const { container } = render(
      <DataGridLens
        sessionId="sess-links"
        revision={1}
        document={makeDoc([table0])}
        uiState={makeUIState()}
        onPatchTable={vi.fn().mockResolvedValue(null)}
        onUpdateGridView={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    const anchors = Array.from(container.querySelectorAll("tbody a"));
    expect(anchors).toHaveLength(1);
    expect(anchors[0].getAttribute("href")).toBe("https://example.com");
    expect(screen.getByTestId("datagrid-cell-0-0")).toHaveTextContent("proto");
    expect(screen.getByTestId("datagrid-cell-1-0")).toHaveTextContent("backslash");
  });
});
