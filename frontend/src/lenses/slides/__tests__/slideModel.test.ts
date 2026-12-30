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
  CodeBlock,
  FrontmatterBlock,
  HeadingBlock,
  ParsedDocument,
  SlideSegment,
  TableAlign,
  TableBlock
} from "../../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import { buildSlideDeckModel, formatSlideNumber } from "../slideModel.ts";

describe("slideModel", () => {
  it("maps Slides + Blocks safely (EC-02 Setext H2 & fenced ---) and computes content flags", () => {
    const setextHeading = new Block({
      ID: "b-setext",
      Kind: BlockKind.BlockKindHeading,
      RawMarkdown: "Kiến trúc hệ thống\n---",
      Heading: new HeadingBlock({ Level: 2, Text: "Kiến trúc hệ thống", Setext: true })
    });
    const fencedWithDashes = new Block({
      ID: "b-fence",
      Kind: BlockKind.BlockKindCodeBlock,
      RawMarkdown: "```markdown\n---\n```",
      Code: new CodeBlock({ Language: "markdown", Content: "---", IsMermaid: false })
    });
    const mermaidBlk = new Block({
      ID: "b-mermaid",
      Kind: BlockKind.BlockKindCodeBlock,
      RawMarkdown: "```mermaid\ngraph TD; A-->B;\n```",
      Code: new CodeBlock({ Language: "mermaid", Content: "graph TD; A-->B;", IsMermaid: true })
    });
    const tblBlk = new Block({
      ID: "b-tbl",
      Kind: BlockKind.BlockKindTable,
      Table: new TableBlock({
        Headers: ["Cột", "Ảnh"],
        Alignments: [TableAlign.TableAlignNone, TableAlign.TableAlignNone],
        Rows: [["1", "![icon](./a.png)"]]
      })
    });

    const doc = new ParsedDocument({
      Frontmatter: new FrontmatterBlock({
        ID: "fm-1",
        RawYAML: "title: Deck\n",
        ClosingDelimiter: "---",
        Valid: true
      }),
      Blocks: [setextHeading, fencedWithDashes, mermaidBlk, tblBlk],
      Slides: [
        new SlideSegment({
          Index: 0,
          Title: "Kiến trúc hệ thống",
          BlockIDs: ["b-setext", "b-fence"],
          BreakBeforeID: "",
          BreakAfterID: "hr-1"
        }),
        new SlideSegment({
          Index: 1,
          Title: "",
          BlockIDs: ["b-mermaid", "b-tbl"],
          BreakBeforeID: "hr-1",
          BreakAfterID: "hr-2"
        }),
        new SlideSegment({
          Index: 2,
          Title: "",
          BlockIDs: [],
          BreakBeforeID: "hr-2",
          BreakAfterID: ""
        })
      ]
    });

    const slides = buildSlideDeckModel(doc);
    expect(slides).toHaveLength(3);

    expect(slides[0].slideNumberLabel).toBe("01");
    expect(slides[0].title).toBe("Kiến trúc hệ thống");
    expect(slides[0].blocks.map((b) => b.ID)).toEqual(["b-setext", "b-fence"]);
    expect(slides[0].hasCode).toBe(true);
    expect(slides[0].hasMermaid).toBe(false);

    expect(slides[1].slideNumberLabel).toBe("02");
    expect(slides[1].hasMermaid).toBe(true);
    expect(slides[1].hasTable).toBe(true);
    expect(slides[1].hasImage).toBe(true);

    expect(slides[2].slideNumberLabel).toBe("03");
    expect(slides[2].title).toBe("Slide 03");
  });

  it("falls back to single Slide 01 when Slides is empty and Blocks is non-empty, and returns [] for empty doc", () => {
    expect(buildSlideDeckModel(null)).toEqual([]);
    expect(buildSlideDeckModel(new ParsedDocument({ Blocks: [], Slides: [] }))).toEqual([]);

    const doc = new ParsedDocument({
      Blocks: [
        new Block({
          ID: "p-only",
          Kind: BlockKind.BlockKindParagraph,
          RawMarkdown: "Đoạn mở đầu không có dấu ngắt trang"
        })
      ],
      Slides: []
    });

    const slides = buildSlideDeckModel(doc);
    expect(slides).toHaveLength(1);
    expect(slides[0].slideNumberLabel).toBe("01");
    expect(slides[0].title).toBe("Đoạn mở đầu không có dấu ngắt trang");
    expect(formatSlideNumber(9)).toBe("10");
  });
});
