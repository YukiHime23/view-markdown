import { createRef } from "react";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  Block,
  BlockKind,
  ParsedDocument,
  SectionKeyValue,
  StructuredSection,
  StructuredSectionGroup,
  TableAlign,
  TableBlock
} from "../../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import {
  CardViewConfig,
  DocumentUIState,
  LensKind
} from "../../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import type {
  StructuredSectionPatchRequest,
  TablePatchRequest
} from "../../../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import type { ActiveSurfaceHandle } from "../../../shell/surfaceContracts.ts";
import { CardDashboardLens } from "../CardDashboardLens.tsx";

function makeTableBlock(
  id: string,
  headers: string[],
  rows: string[][]
): Block {
  return new Block({
    ID: id,
    Kind: BlockKind.BlockKindTable,
    Table: new TableBlock({
      Headers: headers,
      Alignments: headers.map(() => TableAlign.TableAlignNone),
      Rows: rows
    })
  });
}

function makeUIState(cardViews?: Record<string, CardViewConfig>): DocumentUIState {
  return new DocumentUIState({
    canonicalPath: "/tmp/cards.md",
    activeLens: LensKind.LensCards,
    cardViews: cardViews ?? {}
  });
}

function makeHeadingDoc(): ParsedDocument {
  return new ParsedDocument({
    Blocks: [],
    StructuredSectionGroups: [
      new StructuredSectionGroup({
        Anchor: "sections#0",
        ParentTitle: "Dịch vụ hệ thống",
        ParentHeadingID: "h2-services",
        Level: 3,
        Sections: [
          new StructuredSection({
            HeadingBlockID: "h3-auth",
            Level: 3,
            Title: "Dịch vụ Auth",
            AttrListBlockID: "list-auth",
            KeyValues: [
              new SectionKeyValue({ Key: "Trạng thái", Value: "Đang làm", BoldKey: true, ListMark: 45 }),
              new SectionKeyValue({ Key: "Phụ trách", Value: "An", BoldKey: true, ListMark: 45 })
            ],
            BodyBlockIDs: ["p-auth"],
            BodyMarkdown: "Mô tả ban đầu."
          }),
          new StructuredSection({
            HeadingBlockID: "h3-billing",
            Level: 3,
            Title: "Dịch vụ Billing",
            AttrListBlockID: "list-billing",
            KeyValues: [
              new SectionKeyValue({ Key: "Trạng thái", Value: "Hoàn thành", BoldKey: false, ListMark: 45 }),
              new SectionKeyValue({ Key: "Phụ trách", Value: "Bình", BoldKey: false, ListMark: 45 })
            ],
            BodyBlockIDs: ["p-billing"],
            BodyMarkdown: "Xử lý hóa đơn."
          })
        ]
      })
    ]
  });
}

describe("CardDashboardLens", () => {
  it("renders EmptyLensState (EC-06) on empty or plain-prose document without mutating", () => {
    const proseDoc = new ParsedDocument({
      Blocks: [
        new Block({
          ID: "p-1",
          Kind: BlockKind.BlockKindParagraph,
          RawMarkdown: "Chỉ có văn xuôi bình thường."
        })
      ]
    });
    const onAppendTemplate = vi.fn().mockResolvedValue(null);
    const onReturnToDocument = vi.fn();

    render(
      <CardDashboardLens
        sessionId="sess-1"
        revision={2}
        document={proseDoc}
        uiState={makeUIState()}
        onPatchTable={vi.fn().mockResolvedValue(null)}
        onPatchStructuredSection={vi.fn().mockResolvedValue(null)}
        onUpdateCardView={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={onAppendTemplate}
        onReturnToDocument={onReturnToDocument}
      />
    );

    expect(screen.getByTestId("cards-empty-state")).toBeInTheDocument();
    expect(onAppendTemplate).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId("cards-return-document"));
    expect(onReturnToDocument).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByTestId("cards-append-template"));
    expect(onAppendTemplate).toHaveBeenCalledTimes(1);
    expect(onAppendTemplate.mock.calls[0][0]).toBe("sess-1");
    expect(onAppendTemplate.mock.calls[0][1]).toBe(2);
    expect(onAppendTemplate.mock.calls[0][2]).toContain("### Mục mẫu");
  });

  it("persists search input & attribute chip clicks to Sidecar only via onUpdateCardView (never mutates doc)", () => {
    const doc = new ParsedDocument({
      Blocks: [
        makeTableBlock(
          "tbl-0",
          ["Tên", "Trạng thái", "Phụ trách"],
          [
            ["Mục 1", "Đang làm", "An"],
            ["Mục 2", "Hoàn thành", "Bình"]
          ]
        )
      ]
    });
    const onUpdateCardView = vi.fn().mockResolvedValue(null);
    const onPatchTable = vi.fn().mockResolvedValue(null);
    const onPatchStructuredSection = vi.fn().mockResolvedValue(null);

    render(
      <CardDashboardLens
        sessionId="sess-1"
        revision={3}
        document={doc}
        uiState={makeUIState()}
        onPatchTable={onPatchTable}
        onPatchStructuredSection={onPatchStructuredSection}
        onUpdateCardView={onUpdateCardView}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    fireEvent.change(screen.getByTestId("cards-search-input"), {
      target: { value: "Mục 2" }
    });

    expect(onUpdateCardView).toHaveBeenCalledTimes(1);
    expect(onUpdateCardView.mock.calls[0][0]).toBe("sess-1");
    expect(onUpdateCardView.mock.calls[0][1]).toBe("table#0");
    expect(onUpdateCardView.mock.calls[0][2]).toEqual(
      expect.objectContaining({ searchQuery: "Mục 2" })
    );
    expect(screen.getByTestId("cards-sidecar-filter-badge")).toBeInTheDocument();

    fireEvent.click(screen.getByTestId("cards-chip-Trạng thái-Hoàn thành"));
    expect(onUpdateCardView).toHaveBeenCalledTimes(2);
    expect(onUpdateCardView.mock.calls[1][2]).toEqual(
      expect.objectContaining({
        searchQuery: "Mục 2",
        attributeFilters: { "Trạng thái": ["Hoàn thành"] }
      })
    );

    expect(onPatchTable).not.toHaveBeenCalled();
    expect(onPatchStructuredSection).not.toHaveBeenCalled();
  });

  it("edits a Table-backed card in CardDetailDrawer while filtered and targets exact originalRowIndex", async () => {
    const doc = new ParsedDocument({
      Blocks: [
        makeTableBlock(
          "tbl-0",
          ["Tên", "Trạng thái", "Ghi chú"],
          [
            ["Mục 0", "Ẩn", "Ghi chú 0"],
            ["Mục 1", "Ẩn", "Ghi chú 1"],
            ["Mục cần sửa", "Hiện", "Ghi chú cũ"]
          ]
        )
      ]
    });

    const onPatchTable = vi.fn().mockResolvedValue(null);
    const viewCfg = new CardViewConfig({
      searchQuery: "can sua",
      attributeFilters: { "Trạng thái": ["Hiện"] }
    });

    render(
      <CardDashboardLens
        sessionId="sess-1"
        revision={6}
        document={doc}
        uiState={makeUIState({ "table#0": viewCfg })}
        onPatchTable={onPatchTable}
        onPatchStructuredSection={vi.fn().mockResolvedValue(null)}
        onUpdateCardView={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    // Only row 2 is visible after filtering
    expect(screen.getByTestId("cards-count")).toHaveTextContent("1/3 thẻ");
    const targetCard = screen.getByTestId("dashboard-card-table#0:row#2");
    fireEvent.click(targetCard.querySelector("button")!);

    await waitFor(() => {
      expect(screen.getByTestId("card-detail-drawer")).toBeInTheDocument();
    });

    const noteInput = screen.getByTestId("card-drawer-attr-val-1") as HTMLInputElement;
    fireEvent.change(noteInput, { target: { value: "Ghi chú đã cập nhật" } });
    fireEvent.keyDown(noteInput, { key: "Enter" });

    await waitFor(() => {
      expect(onPatchTable).toHaveBeenCalledTimes(1);
    });
    const req = onPatchTable.mock.calls[0][2] as TablePatchRequest;
    expect(onPatchTable.mock.calls[0][0]).toBe("sess-1");
    expect(onPatchTable.mock.calls[0][1]).toBe(6);
    expect(req.blockId).toBe("tbl-0");
    expect(req.cellEdits).toEqual([
      expect.objectContaining({
        Row: 2,
        Col: 2,
        Value: "Ghi chú đã cập nhật"
      })
    ]);
  });

  it("edits Heading-backed card (title, new Key: Value, body markdown) and sends atomic onPatchStructuredSection via ref.current.flush() preserving boldKey", async () => {
    const doc = makeHeadingDoc();
    const onPatchStructuredSection = vi.fn().mockResolvedValue(null);
    const lensRef = createRef<ActiveSurfaceHandle>();

    render(
      <CardDashboardLens
        ref={lensRef}
        sessionId="sess-sec"
        revision={8}
        document={doc}
        uiState={makeUIState()}
        onPatchTable={vi.fn().mockResolvedValue(null)}
        onPatchStructuredSection={onPatchStructuredSection}
        onUpdateCardView={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    const authCard = screen.getByTestId("dashboard-card-section:h3-auth");
    fireEvent.click(authCard.querySelector("button")!);
    await waitFor(() => {
      expect(screen.getByTestId("card-detail-drawer")).toBeInTheDocument();
    });

    // Edit title, add a Key: Value attribute, and edit body markdown without blurring
    fireEvent.change(screen.getByTestId("card-drawer-title-input"), {
      target: { value: "Dịch vụ Auth v2" }
    });

    fireEvent.click(screen.getByTestId("card-drawer-add-attr"));
    fireEvent.change(screen.getByTestId("card-drawer-attr-key-2"), {
      target: { value: "Độ ưu tiên" }
    });
    fireEvent.change(screen.getByTestId("card-drawer-attr-val-2"), {
      target: { value: "P0" }
    });

    fireEvent.change(screen.getByTestId("card-drawer-body-input"), {
      target: { value: "Mô tả cập nhật đầy đủ." }
    });

    expect(onPatchStructuredSection).not.toHaveBeenCalled();

    await lensRef.current?.flush();

    expect(onPatchStructuredSection).toHaveBeenCalledTimes(1);
    expect(onPatchStructuredSection.mock.calls[0][0]).toBe("sess-sec");
    expect(onPatchStructuredSection.mock.calls[0][1]).toBe(8);

    const req = onPatchStructuredSection.mock.calls[0][2] as StructuredSectionPatchRequest;
    expect(req.headingBlockId).toBe("h3-auth");
    expect(req.title).toBe("Dịch vụ Auth v2");
    expect(req.bodyMarkdown).toBe("Mô tả cập nhật đầy đủ.");
    expect(req.keyValues).toEqual([
      expect.objectContaining({ key: "Trạng thái", value: "Đang làm", boldKey: true }),
      expect.objectContaining({ key: "Phụ trách", value: "An", boldKey: true }),
      expect.objectContaining({ key: "Độ ưu tiên", value: "P0", boldKey: true })
    ]);
  });

  it("virtualizes 300 cards (> 200) keeping mounted DOM card nodes bounded (EC-10)", () => {
    const rows300 = Array.from({ length: 300 }, (_, i) => [
      `Mục #${i}`,
      i % 2 === 0 ? "Mở" : "Đóng"
    ]);
    const doc = new ParsedDocument({
      Blocks: [makeTableBlock("tbl-300", ["Tên", "Trạng thái"], rows300)]
    });

    const { container } = render(
      <CardDashboardLens
        sessionId="sess-300"
        revision={1}
        document={doc}
        uiState={makeUIState()}
        onPatchTable={vi.fn().mockResolvedValue(null)}
        onPatchStructuredSection={vi.fn().mockResolvedValue(null)}
        onUpdateCardView={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    const mountedCards = container.querySelectorAll('[data-testid^="dashboard-card-"]');
    expect(mountedCards.length).toBeGreaterThan(0);
    expect(mountedCards.length).toBeLessThan(60);
    expect(screen.getByTestId("cards-count")).toHaveTextContent("300/300 thẻ");
    expect(screen.getByTestId("dashboard-card-table#0:row#0")).toBeInTheDocument();
    expect(screen.queryByTestId("dashboard-card-table#0:row#299")).not.toBeInTheDocument();

    // Scroll down to end of virtualized grid
    const scrollEl = screen.getByTestId("cards-grid-scroll");
    Object.defineProperty(scrollEl, "scrollTop", {
      value: 20000,
      writable: true,
      configurable: true
    });
    fireEvent.scroll(scrollEl);

    const scrolledCards = container.querySelectorAll('[data-testid^="dashboard-card-"]');
    expect(scrolledCards.length).toBeGreaterThan(0);
    expect(scrolledCards.length).toBeLessThan(60);
    expect(screen.getByTestId("dashboard-card-table#0:row#299")).toBeInTheDocument();
    expect(screen.queryByTestId("dashboard-card-table#0:row#0")).not.toBeInTheDocument();
  });

  it("allows ':' in attribute Key when boldKey is true (e.g. 'Time 10:30'), rejects '**' on boldKey, and rejects ':' when unbolded", async () => {
    const doc = makeHeadingDoc();
    const onPatchStructuredSection = vi.fn().mockResolvedValue(null);
    const lensRef = createRef<ActiveSurfaceHandle>();

    render(
      <CardDashboardLens
        ref={lensRef}
        sessionId="sess-colon"
        revision={4}
        document={doc}
        uiState={makeUIState()}
        onPatchTable={vi.fn().mockResolvedValue(null)}
        onPatchStructuredSection={onPatchStructuredSection}
        onUpdateCardView={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    // 1. Unbolded section (h3-billing, boldKey: false): ':' in Key is rejected
    fireEvent.click(screen.getByTestId("dashboard-card-section:h3-billing").querySelector("button")!);
    await waitFor(() => {
      expect(screen.getByTestId("card-detail-drawer")).toBeInTheDocument();
    });

    fireEvent.change(screen.getByTestId("card-drawer-attr-key-0"), {
      target: { value: "Time 10:30" }
    });
    await lensRef.current?.flush();

    expect(screen.getByTestId("card-drawer-error")).toHaveTextContent(":");
    expect(onPatchStructuredSection).not.toHaveBeenCalled();

    // 2. Bolded section (h3-auth, boldKey: true): 'Time 10:30' saves cleanly
    fireEvent.click(screen.getByTestId("dashboard-card-section:h3-auth").querySelector("button")!);
    await waitFor(() => {
      expect(screen.getByTestId("card-drawer-title-input")).toHaveValue("Dịch vụ Auth");
    });

    fireEvent.click(screen.getByTestId("card-drawer-add-attr"));
    fireEvent.change(screen.getByTestId("card-drawer-attr-key-2"), {
      target: { value: "Time 10:30" }
    });
    fireEvent.change(screen.getByTestId("card-drawer-attr-val-2"), {
      target: { value: "Triển khai" }
    });
    await lensRef.current?.flush();

    expect(screen.queryByTestId("card-drawer-error")).not.toBeInTheDocument();
    expect(onPatchStructuredSection).toHaveBeenCalledTimes(1);
    const req = onPatchStructuredSection.mock.calls[0][2] as StructuredSectionPatchRequest;
    expect(req.headingBlockId).toBe("h3-auth");
    expect(req.keyValues).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ key: "Time 10:30", value: "Triển khai", boldKey: true })
      ])
    );

    // 3. Bolded key containing '**' is rejected
    fireEvent.change(screen.getByTestId("card-drawer-attr-key-2"), {
      target: { value: "Bad**Key" }
    });
    await lensRef.current?.flush();

    expect(screen.getByTestId("card-drawer-error")).toHaveTextContent("**");
    expect(onPatchStructuredSection).toHaveBeenCalledTimes(1);
  });
});
