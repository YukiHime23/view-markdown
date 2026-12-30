import { describe, expect, it, vi } from "vitest";

vi.mock("@wailsio/runtime", () => ({
  Create: {
    Any: (v: unknown) => v,
    Array: () => (v: unknown) => v ?? [],
    Map: () => (v: unknown) => v ?? {},
    Nullable: () => (v: unknown) => v ?? null
  }
}));
import {
  TableAlign,
  TableBlock
} from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import {
  GridFilterRule,
  GridSortRule,
  GridViewConfig
} from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import {
  computeCommitRowOrder,
  detectNumericColumns,
  parseNumericValue,
  projectTableView,
  unescapeTableCellDisplay
} from "./gridViewEngine.ts";

function makeTable(
  headers: string[],
  rows: string[][],
  alignments?: TableAlign[]
): TableBlock {
  return new TableBlock({
    Headers: headers,
    Alignments: alignments ?? headers.map(() => TableAlign.TableAlignNone),
    Rows: rows,
    ExtraCells: []
  });
}

describe("gridViewEngine", () => {
  describe("unescapeTableCellDisplay & numeric detection", () => {
    it("unescapes escaped pipes and <br> tags without mutating source", () => {
      expect(unescapeTableCellDisplay("a \\| b<br>c<br />d")).toBe("a | b\nc\nd");
      expect(parseNumericValue("1,250.5")).toBe(1250.5);
      expect(parseNumericValue("-42")).toBe(-42);
      expect(parseNumericValue("2026-01-01")).toBeNull();
      expect(parseNumericValue("100 kg")).toBeNull();
    });

    it("detects purely numeric columns even with empty cells", () => {
      const table = makeTable(
        ["Tên", "Điểm", "Ghi chú"],
        [
          ["An", "10", "Tốt"],
          ["Bình", "", "123"],
          ["Cường", "2.5", "Khá"]
        ]
      );
      const numeric = detectNumericColumns(table);
      expect(numeric.has(0)).toBe(false);
      expect(numeric.has(1)).toBe(true);
      expect(numeric.has(2)).toBe(false);
    });
  });

  describe("sorting (numeric, Vietnamese Intl.Collator, multi-column, tie stability)", () => {
    it("sorts numeric columns numerically rather than lexicographically", () => {
      const table = makeTable(
        ["Item", "Score"],
        [
          ["r0", "100"],
          ["r1", "20"],
          ["r2", "3"],
          ["r3", "-5"],
          ["r4", ""]
        ]
      );

      const asc = projectTableView(
        table,
        new GridViewConfig({
          sort: [new GridSortRule({ column: "Score", direction: "asc" })]
        })
      );
      // Empty cells always sink to the bottom
      expect(asc.projectedRows.map((r) => r.cells[0])).toEqual([
        "r3",
        "r2",
        "r1",
        "r0",
        "r4"
      ]);
      expect(asc.projectedRows.map((r) => r.originalRowIndex)).toEqual([3, 2, 1, 0, 4]);
      expect(asc.isReordered).toBe(true);

      const desc = projectTableView(
        table,
        new GridViewConfig({
          sort: [new GridSortRule({ column: "Score", direction: "desc" })]
        })
      );
      expect(desc.projectedRows.map((r) => r.cells[0])).toEqual([
        "r0",
        "r1",
        "r2",
        "r3",
        "r4"
      ]);
    });

    it("sorts Vietnamese strings with Intl.Collator('vi') handling Đ, Ệ, Ổ, Ắ", () => {
      const table = makeTable(
        ["Từ", "ID"],
        [
          ["Ổ khóa", "0"],
          ["Đèn", "1"],
          ["Ệch", "2"],
          ["Ắp", "3"],
          ["Dê", "4"]
        ]
      );

      const res = projectTableView(
        table,
        new GridViewConfig({
          sort: [new GridSortRule({ column: "Từ", direction: "asc" })]
        })
      );

      const collator = new Intl.Collator("vi", {
        numeric: true,
        sensitivity: "base"
      });
      const expected = ["Ổ khóa", "Đèn", "Ệch", "Ắp", "Dê"].sort((a, b) =>
        collator.compare(a, b)
      );

      expect(res.projectedRows.map((r) => r.cells[0])).toEqual(expected);
      // Specifically verify Vietnamese alphabet order: Ắ < D < Đ < Ệ < Ổ
      expect(res.projectedRows.map((r) => r.cells[0])).toEqual([
        "Ắp",
        "Dê",
        "Đèn",
        "Ệch",
        "Ổ khóa"
      ]);
    });

    it("supports multi-column sort and preserves tie stability via originalRowIndex", () => {
      const table = makeTable(
        ["Nhóm", "Ưu tiên", "Tên"],
        [
          ["B", "2", "Hàng 0"],
          ["A", "10", "Hàng 1"],
          ["A", "2", "Hàng 2"],
          ["A", "2", "Hàng 3"],
          ["B", "1", "Hàng 4"]
        ]
      );

      const res = projectTableView(
        table,
        new GridViewConfig({
          sort: [
            new GridSortRule({ column: "Nhóm", direction: "asc" }),
            new GridSortRule({ column: "Ưu tiên", direction: "desc" })
          ]
        })
      );

      // Group A: 10 (idx 1), then 2 (idx 2 before idx 3 by tie stability)
      // Group B: 2 (idx 0), then 1 (idx 4)
      expect(res.projectedRows.map((r) => r.originalRowIndex)).toEqual([1, 2, 3, 0, 4]);
    });
  });

  describe("filtering, quick search, and hiddenColumns", () => {
    const sampleTable = makeTable(
      ["Tên", "Điểm", "Trạng thái", "Ghi chú"],
      [
        ["Nguyễn Văn An", "85", "Đạt", "Xuất sắc"],
        ["Trần Thị Bình", "40", "Trượt", ""],
        ["Lê Hoàng Cường", "100", "Đạt", "Thủ khoa \\| A1"],
        ["Phạm Minh Dũng", "", "Chờ", "Bổ sung hồ sơ"]
      ]
    );

    it.each([
      {
        name: "contains (case-insensitive)",
        rule: new GridFilterRule({ column: "Tên", op: "contains", value: "hoàng" }),
        expectedRows: [2]
      },
      {
        name: "equals (exact string match)",
        rule: new GridFilterRule({ column: "Trạng thái", op: "equals", value: "đạt" }),
        expectedRows: [0, 2]
      },
      {
        name: "equals (numeric match)",
        rule: new GridFilterRule({ column: "Điểm", op: "equals", value: "85.0" }),
        expectedRows: [0]
      },
      {
        name: "not_contains",
        rule: new GridFilterRule({ column: "Trạng thái", op: "not_contains", value: "Đạt" }),
        expectedRows: [1, 3]
      },
      {
        name: "gt (numeric)",
        rule: new GridFilterRule({ column: "Điểm", op: "gt", value: "80" }),
        expectedRows: [0, 2]
      },
      {
        name: "lt (numeric)",
        rule: new GridFilterRule({ column: "Điểm", op: "lt", value: "85" }),
        expectedRows: [1]
      },
      {
        name: "is_empty",
        rule: new GridFilterRule({ column: "Ghi chú", op: "is_empty", value: "" }),
        expectedRows: [1]
      }
    ])("applies filter predicate: $name", ({ rule, expectedRows }) => {
      const res = projectTableView(
        sampleTable,
        new GridViewConfig({ filters: [rule] })
      );
      expect(res.projectedRows.map((r) => r.originalRowIndex)).toEqual(expectedRows);
      expect(res.hasActiveViewRules).toBe(true);
    });

    it("combines filter rules with quickSearch (including unescaped cells) and hiddenColumns", () => {
      const res = projectTableView(
        sampleTable,
        new GridViewConfig({
          filters: [new GridFilterRule({ column: "Trạng thái", op: "equals", value: "Đạt" })],
          hiddenColumns: ["Điểm", "Trạng thái"]
        }),
        "A1"
      );

      expect(res.visibleCols).toEqual([
        { originalColIndex: 0, header: "Tên" },
        { originalColIndex: 3, header: "Ghi chú" }
      ]);
      expect(res.projectedRows).toEqual([
        {
          originalRowIndex: 2,
          cells: ["Lê Hoàng Cường", "Thủ khoa \\| A1"]
        }
      ]);
      expect(res.hasActiveViewRules).toBe(true);
      expect(res.isReordered).toBe(false);
    });
  });

  describe("computeCommitRowOrder", () => {
    it("returns full 0..N-1 permutation without dropping or duplicating rows even when filters hide rows", () => {
      const table = makeTable(
        ["Tên", "Điểm", "Loại"],
        [
          ["Đạt", "10", "keep"],
          ["An", "50", "hide"],
          ["Cường", "30", "keep"],
          ["Bình", "20", "hide"],
          ["Ếch", "40", "keep"]
        ]
      );

      const config = new GridViewConfig({
        sort: [new GridSortRule({ column: "Điểm", direction: "desc" })],
        filters: [new GridFilterRule({ column: "Loại", op: "equals", value: "keep" })]
      });

      const projected = projectTableView(table, config, "Cường");
      // Projected view only shows row 2 because of filter + quickSearch
      expect(projected.projectedRows.map((r) => r.originalRowIndex)).toEqual([2]);

      // Commit row order MUST include all 5 rows (0..4) sorted by Điểm desc: 50(1), 40(4), 30(2), 20(3), 10(0)
      const commitOrder = computeCommitRowOrder(table, config);
      expect(commitOrder).toEqual([1, 4, 2, 3, 0]);
      expect(commitOrder).toHaveLength(table.Rows.length);
      expect([...commitOrder].sort((a, b) => a - b)).toEqual([0, 1, 2, 3, 4]);
    });

    it("returns identity 0..N-1 when no sort rules are active", () => {
      const table = makeTable(["A"], [["1"], ["2"], ["3"]]);
      expect(computeCommitRowOrder(table, null)).toEqual([0, 1, 2]);
    });

    it("handles empty table (0 body rows) for sort, filter, hiddenColumns, and computeCommitRowOrder", () => {
      const emptyTable = makeTable(["Col A", "Col B"], []);
      const cfg = new GridViewConfig({
        sort: [new GridSortRule({ column: "Col A", direction: "desc" })],
        filters: [new GridFilterRule({ column: "Col B", op: "contains", value: "x" })],
        hiddenColumns: ["Col B"]
      });
      const res = projectTableView(emptyTable, cfg, "query");
      expect(res.projectedRows).toEqual([]);
      expect(res.visibleCols).toEqual([{ originalColIndex: 0, header: "Col A" }]);
      expect(res.isReordered).toBe(false);
      expect(res.hasActiveViewRules).toBe(true);
      expect(res.numericCols.size).toBe(0);
      expect(computeCommitRowOrder(emptyTable, cfg)).toEqual([]);
    });
  });
});
