import { createRef } from "react";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  Block,
  BlockKind,
  HeadingBlock,
  ParsedDocument,
  SlideSegment
} from "../../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { SlideInsertRequest } from "../../../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import type { ActiveSurfaceHandle } from "../../../shell/surfaceContracts.ts";
import { SlideDeckLens } from "../SlideDeckLens.tsx";

function makeHeading(id: string, level: number, text: string): Block {
  return new Block({
    ID: id,
    Kind: BlockKind.BlockKindHeading,
    RawMarkdown: `${"#".repeat(level)} ${text}`,
    Heading: new HeadingBlock({ Level: level, Text: text, Setext: false })
  });
}

function makeParagraph(id: string, text: string): Block {
  return new Block({
    ID: id,
    Kind: BlockKind.BlockKindParagraph,
    RawMarkdown: text
  });
}

function makeThreeSlideDoc(suffix = ""): ParsedDocument {
  const b0h = makeHeading("s0-h", 1, `Slide 1${suffix}`);
  const b0p = makeParagraph("s0-p", `Nội dung slide 1${suffix}`);
  const b1h = makeHeading("s1-h", 2, `Slide 2${suffix}`);
  const b1p = makeParagraph("s1-p", `Nội dung slide 2${suffix}`);
  const b2h = makeHeading("s2-h", 2, `Slide 3${suffix}`);
  const b2p = makeParagraph("s2-p", `Nội dung slide 3${suffix}`);

  return new ParsedDocument({
    Blocks: [b0h, b0p, b1h, b1p, b2h, b2p],
    Slides: [
      new SlideSegment({
        Index: 0,
        Title: `Slide 1${suffix}`,
        BlockIDs: ["s0-h", "s0-p"],
        BreakBeforeID: "",
        BreakAfterID: "hr-0"
      }),
      new SlideSegment({
        Index: 1,
        Title: `Slide 2${suffix}`,
        BlockIDs: ["s1-h", "s1-p"],
        BreakBeforeID: "hr-0",
        BreakAfterID: "hr-1"
      }),
      new SlideSegment({
        Index: 2,
        Title: `Slide 3${suffix}`,
        BlockIDs: ["s2-h", "s2-p"],
        BreakBeforeID: "hr-1",
        BreakAfterID: ""
      })
    ]
  });
}

function makeSingleSlideDoc(): ParsedDocument {
  return new ParsedDocument({
    Blocks: [makeHeading("only-h", 1, "Slide duy nhất")],
    Slides: [
      new SlideSegment({
        Index: 0,
        Title: "Slide duy nhất",
        BlockIDs: ["only-h"]
      })
    ]
  });
}

describe("SlideDeckLens", () => {
  it("renders EmptyLensState (EC-06) for empty document and wires return/template buttons", () => {
    const onReturnToDocument = vi.fn();
    const onAppendTemplate = vi.fn().mockResolvedValue(null);

    render(
      <SlideDeckLens
        sessionId="sess-empty"
        revision={1}
        document={new ParsedDocument({ Blocks: [], Slides: [] })}
        onReorderSlides={vi.fn().mockResolvedValue(null)}
        onInsertSlide={vi.fn().mockResolvedValue(null)}
        onDeleteSlide={vi.fn().mockResolvedValue(null)}
        onReplaceBlockMarkdown={vi.fn().mockResolvedValue(null)}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={onAppendTemplate}
        onReturnToDocument={onReturnToDocument}
      />
    );

    expect(screen.getByTestId("slides-empty-state")).toBeInTheDocument();
    expect(onAppendTemplate).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId("slides-return-document"));
    expect(onReturnToDocument).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByTestId("slides-append-template"));
    expect(onAppendTemplate).toHaveBeenCalledTimes(1);
    expect(onAppendTemplate.mock.calls[0][0]).toBe("sess-empty");
    expect(onAppendTemplate.mock.calls[0][1]).toBe(1);
    expect(onAppendTemplate.mock.calls[0][2]).toContain("---");
  });

  it("renders 01..0N thumbnails, switches via click and ArrowRight/ArrowLeft, and preserves active slide across updates", async () => {
    const doc = makeThreeSlideDoc();
    const { rerender } = render(
      <SlideDeckLens
        sessionId="sess-1"
        revision={1}
        document={doc}
        onReorderSlides={vi.fn().mockResolvedValue(null)}
        onInsertSlide={vi.fn().mockResolvedValue(null)}
        onDeleteSlide={vi.fn().mockResolvedValue(null)}
        onReplaceBlockMarkdown={vi.fn().mockResolvedValue(null)}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    expect(screen.getByTestId("slide-thumb-0")).toHaveTextContent("01");
    expect(screen.getByTestId("slide-thumb-1")).toHaveTextContent("02");
    expect(screen.getByTestId("slide-thumb-2")).toHaveTextContent("03");
    expect(screen.getByTestId("slide-counter")).toHaveTextContent("01 / 03");

    // Click thumbnail 02
    fireEvent.click(within(screen.getByTestId("slide-thumb-1")).getByRole("option"));
    await waitFor(() => {
      expect(screen.getByTestId("slide-counter")).toHaveTextContent("02 / 03");
    });
    expect(screen.getByTestId("slide-stage")).toHaveTextContent("Nội dung slide 2");

    // ArrowRight -> slide 03, ArrowLeft -> slide 02
    fireEvent.keyDown(window, { key: "ArrowRight" });
    await waitFor(() => {
      expect(screen.getByTestId("slide-counter")).toHaveTextContent("03 / 03");
    });
    fireEvent.keyDown(window, { key: "ArrowLeft" });
    await waitFor(() => {
      expect(screen.getByTestId("slide-counter")).toHaveTextContent("02 / 03");
    });

    // Simulate session:updated from another window -> active slide 02 stays preserved
    rerender(
      <SlideDeckLens
        sessionId="sess-1"
        revision={2}
        document={makeThreeSlideDoc(" (sync)")}
        onReorderSlides={vi.fn().mockResolvedValue(null)}
        onInsertSlide={vi.fn().mockResolvedValue(null)}
        onDeleteSlide={vi.fn().mockResolvedValue(null)}
        onReplaceBlockMarkdown={vi.fn().mockResolvedValue(null)}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    expect(screen.getByTestId("slide-counter")).toHaveTextContent("02 / 03");
    expect(screen.getByTestId("slide-stage")).toHaveTextContent("Nội dung slide 2 (sync)");
  });

  it("supports + Thêm Slide, reorder via drag-drop and Alt+ArrowDown, and disables delete when slides.length <= 1", async () => {
    const onInsertSlide = vi.fn().mockResolvedValue(null);
    const onReorderSlides = vi.fn().mockResolvedValue(null);
    const onDeleteSlide = vi.fn().mockResolvedValue(null);

    const { rerender } = render(
      <SlideDeckLens
        sessionId="sess-1"
        revision={4}
        document={makeThreeSlideDoc()}
        onReorderSlides={onReorderSlides}
        onInsertSlide={onInsertSlide}
        onDeleteSlide={onDeleteSlide}
        onReplaceBlockMarkdown={vi.fn().mockResolvedValue(null)}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    // + Thêm Slide
    fireEvent.click(screen.getByTestId("slide-add-btn"));
    await waitFor(() => {
      expect(onInsertSlide).toHaveBeenCalledTimes(1);
    });
    const insertReq = onInsertSlide.mock.calls[0][2] as SlideInsertRequest;
    expect(insertReq.afterSlideIndex).toBe(0);
    expect(insertReq.contentMarkdown).toContain("# Slide mới");

    // Reorder via Alt+ArrowDown on slide 0 -> [1, 0, 2]
    const thumb0Btn = within(screen.getByTestId("slide-thumb-0")).getByRole("option");
    fireEvent.keyDown(thumb0Btn, { key: "ArrowDown", altKey: true });
    await waitFor(() => {
      expect(onReorderSlides).toHaveBeenCalledWith("sess-1", 4, [1, 0, 2]);
    });

    // Reorder via drag-drop: drag slide 2 onto slide 0 -> [2, 0, 1]
    const dt = {
      types: ["text/plain"],
      effectAllowed: "move",
      dropEffect: "move",
      setData: vi.fn(),
      getData: vi.fn().mockReturnValue("2")
    };
    fireEvent.dragStart(screen.getByTestId("slide-thumb-2"), { dataTransfer: dt });
    fireEvent.dragOver(screen.getByTestId("slide-thumb-0"), { dataTransfer: dt });
    fireEvent.drop(screen.getByTestId("slide-thumb-0"), { dataTransfer: dt });
    await waitFor(() => {
      expect(onReorderSlides).toHaveBeenCalledWith("sess-1", 4, [2, 0, 1]);
    });

    // Delete slide 1 with confirmation modal
    fireEvent.click(screen.getByTestId("slide-delete-btn-1"));
    expect(screen.getByTestId("slide-delete-confirm-dialog")).toBeInTheDocument();
    fireEvent.click(screen.getByTestId("slide-delete-confirm"));
    await waitFor(() => {
      expect(onDeleteSlide).toHaveBeenCalledWith("sess-1", 4, 1);
    });

    // Delete button is disabled when slides.length <= 1
    rerender(
      <SlideDeckLens
        sessionId="sess-1"
        revision={5}
        document={makeSingleSlideDoc()}
        onReorderSlides={onReorderSlides}
        onInsertSlide={onInsertSlide}
        onDeleteSlide={onDeleteSlide}
        onReplaceBlockMarkdown={vi.fn().mockResolvedValue(null)}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );
    expect(screen.getByTestId("slide-delete-btn-0")).toBeDisabled();
  });

  it("edits a block directly on 16:9 SlideStage and commits via flush()", async () => {
    const onReplaceBlockMarkdown = vi.fn().mockResolvedValue(null);
    const lensRef = createRef<ActiveSurfaceHandle>();

    render(
      <SlideDeckLens
        ref={lensRef}
        sessionId="sess-1"
        revision={10}
        document={makeThreeSlideDoc()}
        onReorderSlides={vi.fn().mockResolvedValue(null)}
        onInsertSlide={vi.fn().mockResolvedValue(null)}
        onDeleteSlide={vi.fn().mockResolvedValue(null)}
        onReplaceBlockMarkdown={onReplaceBlockMarkdown}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    const stage = screen.getByTestId("slide-stage");
    const paragraphEl = stage.querySelector('[data-block-id="s0-p"]') as HTMLElement;
    expect(paragraphEl).toBeTruthy();

    fireEvent.click(paragraphEl);
    const editor = screen.getByTestId("block-prose-editor-s0-p");
    const textarea = editor.querySelector("textarea") as HTMLTextAreaElement;
    fireEvent.change(textarea, { target: { value: "Nội dung đã sửa trên Slide" } });
    expect(onReplaceBlockMarkdown).not.toHaveBeenCalled();

    await lensRef.current?.flush();

    expect(onReplaceBlockMarkdown).toHaveBeenCalledTimes(1);
    expect(onReplaceBlockMarkdown).toHaveBeenCalledWith(
      "sess-1",
      10,
      "s0-p",
      "Nội dung đã sửa trên Slide"
    );
  });

  it("flushes pending edits on Trình chiếu (F5), enters .is-presenting, advances with ArrowRight, and exits with Esc", async () => {
    const onReplaceBlockMarkdown = vi.fn().mockResolvedValue(null);

    render(
      <SlideDeckLens
        sessionId="sess-1"
        revision={11}
        document={makeThreeSlideDoc()}
        onReorderSlides={vi.fn().mockResolvedValue(null)}
        onInsertSlide={vi.fn().mockResolvedValue(null)}
        onDeleteSlide={vi.fn().mockResolvedValue(null)}
        onReplaceBlockMarkdown={onReplaceBlockMarkdown}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    // Start editing a block before pressing Trình chiếu (F5)
    const stage = screen.getByTestId("slide-stage");
    fireEvent.click(stage.querySelector('[data-block-id="s0-h"]') as HTMLElement);
    const textarea = screen
      .getByTestId("block-prose-editor-s0-h")
      .querySelector("textarea") as HTMLTextAreaElement;
    fireEvent.change(textarea, { target: { value: "# Slide 1 Đã Lưu" } });

    fireEvent.click(screen.getByTestId("slide-present-btn"));

    await waitFor(() => {
      expect(onReplaceBlockMarkdown).toHaveBeenCalledWith(
        "sess-1",
        11,
        "s0-h",
        "# Slide 1 Đã Lưu"
      );
      expect(screen.getByTestId("slides-lens")).toHaveClass("is-presenting");
    });

    expect(screen.getByTestId("slide-stage")).toHaveClass("is-presenting");
    expect(screen.queryByTestId("slide-thumbnail-rail")).not.toBeInTheDocument();
    expect(screen.getByTestId("slides-present-hud")).toBeInTheDocument();

    // Advance slide with ArrowRight in presentation mode
    fireEvent.keyDown(window, { key: "ArrowRight" });
    await waitFor(() => {
      expect(screen.getByTestId("slide-counter")).toHaveTextContent("02 / 03");
    });

    // Exit presentation mode with Escape back to active slide (02 / 03)
    fireEvent.keyDown(window, { key: "Escape" });
    await waitFor(() => {
      expect(screen.getByTestId("slides-lens")).not.toHaveClass("is-presenting");
    });
    expect(screen.getByTestId("slide-thumbnail-rail")).toBeInTheDocument();
    expect(screen.getByTestId("slide-counter")).toHaveTextContent("02 / 03");
  });
});
