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
  Block,
  BlockKind,
  ParsedDocument,
  SectionKeyValue,
  StructuredSection,
  StructuredSectionGroup,
  TableAlign,
  TableBlock
} from "../../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import { CardViewConfig } from "../../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import {
  buildAttributeFacets,
  buildCardSources,
  filterCards,
  hasActiveCardFilters,
  matchesVietnameseSearch
} from "../cardViewEngine.ts";

function makeTableDoc(): ParsedDocument {
  const tbl = new Block({
    ID: "tbl-0",
    Kind: BlockKind.BlockKindTable,
    Table: new TableBlock({
      Headers: ["Tính năng", "Trạng thái", "Phụ trách"],
      Alignments: [
        TableAlign.TableAlignNone,
        TableAlign.TableAlignNone,
        TableAlign.TableAlignNone
      ],
      Rows: [
        ["Đăng nhập SSO", "Đang làm", "An"],
        ["Xuất báo cáo \\| PDF", "Hoàn thành", "Bình"],
        ["Tìm kiếm tiếng Việt", "Đang làm", "Cường"],
        ["Đồng bộ đa cửa sổ", "Hoàn thành", "An"]
      ]
    })
  });

  const group = new StructuredSectionGroup({
    Anchor: "sections#0",
    ParentTitle: "Kiến trúc dịch vụ",
    ParentHeadingID: "h2-arch",
    Level: 3,
    Sections: [
      new StructuredSection({
        HeadingBlockID: "h3-auth",
        Level: 3,
        Title: "Dịch vụ Xác thực",
        AttrListBlockID: "list-auth",
        KeyValues: [
          new SectionKeyValue({ Key: "Trạng thái", Value: "Đang làm", BoldKey: true, ListMark: 45 }),
          new SectionKeyValue({ Key: "Phụ trách", Value: "Đức", BoldKey: true, ListMark: 45 })
        ],
        BodyBlockIDs: ["p-auth"],
        BodyMarkdown: "Hỗ trợ đăng nhập đa nhân tố."
      }),
      new StructuredSection({
        HeadingBlockID: "h3-sync",
        Level: 3,
        Title: "Dịch vụ Đồng bộ",
        AttrListBlockID: "list-sync",
        KeyValues: [
          new SectionKeyValue({ Key: "Trạng thái", Value: "Sẵn sàng", BoldKey: false, ListMark: 42 }),
          new SectionKeyValue({ Key: "Phụ trách", Value: "An", BoldKey: false, ListMark: 42 })
        ],
        BodyBlockIDs: ["p-sync"],
        BodyMarkdown: "Đẩy sự kiện tức thời."
      })
    ]
  });

  return new ParsedDocument({
    Blocks: [tbl],
    StructuredSectionGroups: [group]
  });
}

describe("cardViewEngine", () => {
  it("projects both Table-backed (table#0) and Heading-backed (sections#0) sources with metadata preserved", () => {
    const doc = makeTableDoc();
    const sources = buildCardSources(doc);
    expect(sources).toHaveLength(2);

    const tableSrc = sources[0];
    expect(tableSrc.sourceKey).toBe("table#0");
    expect(tableSrc.kind).toBe("table");
    expect(tableSrc.attributeKeys).toEqual(["Trạng thái", "Phụ trách"]);
    expect(tableSrc.cards).toHaveLength(4);
    expect(tableSrc.cards[1].title).toBe("Xuất báo cáo | PDF");
    expect(tableSrc.cards[1].rawTitle).toBe("Xuất báo cáo \\| PDF");
    expect(tableSrc.cards[1].originalRowIndex).toBe(1);

    const secSrc = sources[1];
    expect(secSrc.sourceKey).toBe("sections#0");
    expect(secSrc.kind).toBe("sections");
    expect(secSrc.cards).toHaveLength(2);
    expect(secSrc.cards[0].headingBlockId).toBe("h3-auth");
    expect(secSrc.cards[0].attrListBlockId).toBe("list-auth");
    expect(secSrc.cards[0].attributes[0].boldKey).toBe(true);
    expect(secSrc.cards[1].attributes[0].boldKey).toBe(false);
    expect(secSrc.cards[0].bodyMarkdown).toBe("Hỗ trợ đăng nhập đa nhân tố.");
  });

  it("supports Vietnamese diacritic & unaccented search, multi-chip AND/OR filtering, and preserves originalRowIndex", () => {
    const doc = makeTableDoc();
    const sources = buildCardSources(doc);
    const tableSrc = sources[0];
    const secSrc = sources[1];

    expect(matchesVietnameseSearch("Đồng bộ đa cửa sổ", "dong bo")).toBe(true);
    expect(matchesVietnameseSearch("Đăng nhập SSO", "đăng nhập")).toBe(true);

    // Search unaccented Vietnamese + multi-chip filter (AND across keys, OR within key)
    const cfg = new CardViewConfig({
      searchQuery: "dang nhap",
      attributeFilters: {
        "Trạng thái": ["Đang làm", "Hoàn thành"],
        "Phụ trách": ["An"]
      }
    });
    const matchedTable = filterCards(tableSrc, cfg);
    expect(matchedTable).toHaveLength(1);
    expect(matchedTable[0].title).toBe("Đăng nhập SSO");
    expect(matchedTable[0].originalRowIndex).toBe(0);

    // Filter preserving non-zero originalRowIndex
    const filteredRow2 = filterCards(
      tableSrc,
      new CardViewConfig({
        searchQuery: "tieng viet",
        attributeFilters: { "Trạng thái": ["Đang làm"] }
      })
    );
    expect(filteredRow2).toHaveLength(1);
    expect(filteredRow2[0].originalRowIndex).toBe(2);

    // Search inside Heading-backed bodyMarkdown & Vietnamese đ/Đ
    const filteredSec = filterCards(
      secSrc,
      new CardViewConfig({
        searchQuery: "da nhan to",
        attributeFilters: { "Phụ trách": ["Đức"] }
      })
    );
    expect(filteredSec).toHaveLength(1);
    expect(filteredSec[0].headingBlockId).toBe("h3-auth");
  });

  it("builds attribute facets and detects active filters", () => {
    const sources = buildCardSources(makeTableDoc());
    const facets = buildAttributeFacets(sources[0]);
    expect(facets).toEqual([
      {
        key: "Trạng thái",
        values: [
          { value: "Đang làm", count: 2 },
          { value: "Hoàn thành", count: 2 }
        ]
      },
      {
        key: "Phụ trách",
        values: [
          { value: "An", count: 2 },
          { value: "Bình", count: 1 },
          { value: "Cường", count: 1 }
        ]
      }
    ]);

    expect(hasActiveCardFilters(new CardViewConfig({ searchQuery: "", attributeFilters: {} }))).toBe(false);
    expect(hasActiveCardFilters(new CardViewConfig({ searchQuery: "abc" }))).toBe(true);
    expect(
      hasActiveCardFilters(new CardViewConfig({ attributeFilters: { "Trạng thái": ["Đang làm"] } }))
    ).toBe(true);
  });
});
