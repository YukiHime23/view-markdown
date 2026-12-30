import { createRef } from "react";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import {
  Block,
  BlockKind,
  HeadingBlock,
  KanbanSection,
  ListBlock,
  ParsedDocument,
  TaskItem
} from "../../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import {
  DocumentUIState,
  LensKind
} from "../../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import type { KanbanMoveRequest } from "../../../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import type { ActiveSurfaceHandle } from "../../../shell/surfaceContracts.ts";
import { KanbanLens } from "../KanbanLens.tsx";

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

function makeTask(
  id: string,
  text: string,
  checked = false,
  children: TaskItem[] = []
): TaskItem {
  return new TaskItem({
    ID: id,
    Text: text,
    Checked: checked,
    ListMark: 45,
    Indent: 0,
    Depth: 0,
    Children: children
  });
}

function makeTaskList(id: string, tasks: TaskItem[], rawMarkdown?: string): Block {
  return new Block({
    ID: id,
    Kind: BlockKind.BlockKindList,
    RawMarkdown:
      rawMarkdown ??
      tasks.map((t) => `- [${t.Checked ? "x" : " "}] ${t.Text}`).join("\n"),
    List: new ListBlock({
      Ordered: false,
      ListMark: 45,
      HasTasks: true,
      TaskItems: tasks
    })
  });
}

function makeUIState(kanbanHeadingLv = 0): DocumentUIState {
  return new DocumentUIState({
    canonicalPath: "/tmp/kanban.md",
    activeLens: LensKind.LensKanban,
    kanbanHeadingLv
  });
}

function createSampleKanbanDoc(): ParsedDocument {
  const hTodo = makeHeading("h-todo", 2, "Todo");
  const headNote = makeParagraph("p-head", "Lưu ý trước khi làm");
  const sub1 = makeTask("t-sub-1", "Viết test con", false);
  const task1 = makeTask("t-1", "Xây dựng Kanban", false, [sub1]);
  const listTodo = makeTaskList(
    "l-todo",
    [task1],
    "- [ ] Xây dựng Kanban\n  - [ ] Viết test con"
  );
  const footNote = makeParagraph("p-foot", "Ghi chú cuối cột Todo");

  const hDoing = makeHeading("h-doing", 2, "Doing");
  const task2 = makeTask("t-2", "Kiểm thử tích hợp", false);
  const listDoing = makeTaskList("l-doing", [task2]);

  return new ParsedDocument({
    Blocks: [hTodo, headNote, listTodo, footNote, hDoing, listDoing],
    KanbanSections: [
      new KanbanSection({
        HeadingBlockID: "h-todo",
        Level: 2,
        Title: "Todo",
        HeaderNoteIDs: ["p-head"],
        TaskIDs: ["t-1"],
        FooterNoteIDs: ["p-foot"]
      }),
      new KanbanSection({
        HeadingBlockID: "h-doing",
        Level: 2,
        Title: "Doing",
        HeaderNoteIDs: [],
        TaskIDs: ["t-2"],
        FooterNoteIDs: []
      })
    ]
  });
}

describe("KanbanLens", () => {
  it("renders EmptyLensState (EC-06) on prose document with 0 tasks without mutating and wires template button", () => {
    const proseDoc = new ParsedDocument({
      Blocks: [
        makeHeading("h-1", 1, "Tài liệu văn xuôi"),
        makeParagraph("p-1", "Không có task list nào ở đây.")
      ]
    });

    const onAppendTemplate = vi.fn().mockResolvedValue(null);
    const onReturnToDocument = vi.fn();
    const onMoveKanbanTask = vi.fn().mockResolvedValue(null);
    const onReplaceBlockMarkdown = vi.fn().mockResolvedValue(null);

    render(
      <KanbanLens
        sessionId="sess-1"
        revision={4}
        document={proseDoc}
        uiState={makeUIState(0)}
        onMoveKanbanTask={onMoveKanbanTask}
        onAddKanbanTask={vi.fn().mockResolvedValue(null)}
        onAddKanbanColumn={vi.fn().mockResolvedValue(null)}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onReplaceBlockMarkdown={onReplaceBlockMarkdown}
        onUpdateKanbanHeadingLv={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={onAppendTemplate}
        onReturnToDocument={onReturnToDocument}
      />
    );

    expect(screen.getByTestId("kanban-empty-state")).toBeInTheDocument();
    expect(onAppendTemplate).not.toHaveBeenCalled();
    expect(onMoveKanbanTask).not.toHaveBeenCalled();
    expect(onReplaceBlockMarkdown).not.toHaveBeenCalled();

    fireEvent.click(screen.getByTestId("kanban-return-document"));
    expect(onReturnToDocument).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByTestId("kanban-append-template"));
    expect(onAppendTemplate).toHaveBeenCalledTimes(1);
    expect(onAppendTemplate.mock.calls[0][0]).toBe("sess-1");
    expect(onAppendTemplate.mock.calls[0][1]).toBe(4);
    expect(onAppendTemplate.mock.calls[0][2]).toContain("## Cần làm");
  });

  it("keeps toolbar mounted with 'Quay về Tự động' when kanbanHeadingLv points to an empty level (H3 when tasks are H2)", async () => {
    const doc = createSampleKanbanDoc();
    const onUpdateKanbanHeadingLv = vi.fn().mockResolvedValue(null);

    render(
      <KanbanLens
        sessionId="sess-1"
        revision={2}
        document={doc}
        uiState={makeUIState(3)}
        onMoveKanbanTask={vi.fn().mockResolvedValue(null)}
        onAddKanbanTask={vi.fn().mockResolvedValue(null)}
        onAddKanbanColumn={vi.fn().mockResolvedValue(null)}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onReplaceBlockMarkdown={vi.fn().mockResolvedValue(null)}
        onUpdateKanbanHeadingLv={onUpdateKanbanHeadingLv}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    expect(screen.queryByTestId("kanban-empty-state")).not.toBeInTheDocument();
    expect(screen.getByTestId("kanban-board-surface")).toBeInTheDocument();
    expect(screen.getByTestId("kanban-heading-level-select")).toBeInTheDocument();
    expect(screen.getByTestId("kanban-explicit-level-empty")).toBeInTheDocument();

    const backBtn = screen.getByTestId("kanban-back-to-auto-btn");
    expect(backBtn).toHaveTextContent("Quay về Tự động");
    fireEvent.click(backBtn);

    await waitFor(() => {
      expect(onUpdateKanbanHeadingLv).toHaveBeenCalledWith("sess-1", 0);
    });
  });

  it("switches heading level via Sidecar-only onUpdateKanbanHeadingLv without mutating document", async () => {
    const doc = createSampleKanbanDoc();
    const onUpdateKanbanHeadingLv = vi.fn().mockResolvedValue(null);
    const onReplaceBlockMarkdown = vi.fn().mockResolvedValue(null);
    const onMoveKanbanTask = vi.fn().mockResolvedValue(null);

    render(
      <KanbanLens
        sessionId="sess-1"
        revision={2}
        document={doc}
        uiState={makeUIState(0)}
        onMoveKanbanTask={onMoveKanbanTask}
        onAddKanbanTask={vi.fn().mockResolvedValue(null)}
        onAddKanbanColumn={vi.fn().mockResolvedValue(null)}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onReplaceBlockMarkdown={onReplaceBlockMarkdown}
        onUpdateKanbanHeadingLv={onUpdateKanbanHeadingLv}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    fireEvent.change(screen.getByTestId("kanban-heading-level-select"), {
      target: { value: "3" }
    });

    await waitFor(() => {
      expect(onUpdateKanbanHeadingLv).toHaveBeenCalledWith("sess-1", 3);
    });
    expect(onReplaceBlockMarkdown).not.toHaveBeenCalled();
    expect(onMoveKanbanTask).not.toHaveBeenCalled();
  });

  it("toggles parent and child subtask checkboxes with exact TaskItem IDs", async () => {
    const doc = createSampleKanbanDoc();
    const onToggleTask = vi.fn().mockResolvedValue(null);

    render(
      <KanbanLens
        sessionId="sess-1"
        revision={5}
        document={doc}
        uiState={makeUIState(0)}
        onMoveKanbanTask={vi.fn().mockResolvedValue(null)}
        onAddKanbanTask={vi.fn().mockResolvedValue(null)}
        onAddKanbanColumn={vi.fn().mockResolvedValue(null)}
        onToggleTask={onToggleTask}
        onReplaceBlockMarkdown={vi.fn().mockResolvedValue(null)}
        onUpdateKanbanHeadingLv={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    const parentCheckbox = screen.getByLabelText("Đánh dấu hoàn thành Xây dựng Kanban");
    fireEvent.click(parentCheckbox);

    await waitFor(() => {
      expect(onToggleTask).toHaveBeenCalledWith("sess-1", 5, "t-1", true);
    });

    // Expand card detail to toggle child subtask
    fireEvent.click(screen.getByTestId("kanban-card-expand-t-1"));
    const detail = screen.getByTestId("kanban-card-detail-t-1");
    const childCheckbox = detail.querySelector('input[type="checkbox"]') as HTMLInputElement;
    expect(childCheckbox).toBeTruthy();
    fireEvent.click(childCheckbox);

    await waitFor(() => {
      expect(onToggleTask).toHaveBeenCalledWith("sess-1", 5, "t-sub-1", true);
    });
  });

  it("moves task across columns via mouse drag-drop AND keyboard (Space + ArrowRight + Enter) while keeping EC-01 header/footer notes visible", async () => {
    const doc = createSampleKanbanDoc();
    const onMoveKanbanTask = vi.fn().mockResolvedValue(null);

    render(
      <KanbanLens
        sessionId="sess-1"
        revision={7}
        document={doc}
        uiState={makeUIState(2)}
        onMoveKanbanTask={onMoveKanbanTask}
        onAddKanbanTask={vi.fn().mockResolvedValue(null)}
        onAddKanbanColumn={vi.fn().mockResolvedValue(null)}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onReplaceBlockMarkdown={vi.fn().mockResolvedValue(null)}
        onUpdateKanbanHeadingLv={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    // Verify EC-01 header and footer notes are rendered
    expect(screen.getByTestId("kanban-header-note-0")).toHaveTextContent("Lưu ý trước khi làm");
    expect(screen.getByTestId("kanban-footer-note-0")).toHaveTextContent("Ghi chú cuối cột Todo");

    const card1 = screen.getByTestId("kanban-card-t-1");
    const col1 = screen.getByTestId("kanban-column-1");

    // 1. Mouse Drag & Drop from Todo -> Doing
    const dataTransfer = {
      types: ["text/plain"],
      effectAllowed: "move",
      dropEffect: "move",
      setData: vi.fn(),
      getData: vi.fn().mockReturnValue("t-1")
    };
    fireEvent.dragStart(card1, { dataTransfer });
    fireEvent.dragOver(col1, { dataTransfer });
    fireEvent.drop(col1, { dataTransfer });

    await waitFor(() => {
      expect(onMoveKanbanTask).toHaveBeenCalledTimes(1);
    });
    const dragReq = onMoveKanbanTask.mock.calls[0][2] as KanbanMoveRequest;
    expect(onMoveKanbanTask.mock.calls[0][0]).toBe("sess-1");
    expect(onMoveKanbanTask.mock.calls[0][1]).toBe(7);
    expect(dragReq).toEqual(
      expect.objectContaining({
        taskBlockId: "t-1",
        targetHeadingBlockId: "h-doing",
        targetIndex: 1,
        headingLevel: 2
      })
    );

    // 2. Keyboard Move: Space -> ArrowRight -> Enter
    card1.focus();
    fireEvent.keyDown(card1, { key: " " });
    expect(card1).toHaveAttribute("aria-grabbed", "true");
    fireEvent.keyDown(card1, { key: "ArrowRight" });
    fireEvent.keyDown(card1, { key: "Enter" });

    await waitFor(() => {
      expect(onMoveKanbanTask).toHaveBeenCalledTimes(2);
    });
    const kbReq = onMoveKanbanTask.mock.calls[1][2] as KanbanMoveRequest;
    expect(kbReq).toEqual(
      expect.objectContaining({
        taskBlockId: "t-1",
        targetHeadingBlockId: "h-doing",
        targetIndex: 0,
        headingLevel: 2
      })
    );

    // EC-01 notes remain intact and visible
    expect(screen.getByTestId("kanban-header-note-0")).toHaveTextContent("Lưu ý trước khi làm");
    expect(screen.getByTestId("kanban-footer-note-0")).toHaveTextContent("Ghi chú cuối cột Todo");
  });

  it("commits pending card edit via ref.current.flush() using onReplaceBlockMarkdown", async () => {
    const doc = createSampleKanbanDoc();
    const onReplaceBlockMarkdown = vi.fn().mockResolvedValue(null);
    const lensRef = createRef<ActiveSurfaceHandle>();

    render(
      <KanbanLens
        ref={lensRef}
        sessionId="sess-1"
        revision={9}
        document={doc}
        uiState={makeUIState(0)}
        onMoveKanbanTask={vi.fn().mockResolvedValue(null)}
        onAddKanbanTask={vi.fn().mockResolvedValue(null)}
        onAddKanbanColumn={vi.fn().mockResolvedValue(null)}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onReplaceBlockMarkdown={onReplaceBlockMarkdown}
        onUpdateKanbanHeadingLv={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    fireEvent.click(screen.getByTestId("kanban-card-edit-t-1"));
    const editor = screen.getByTestId("block-prose-editor-t-1");
    const textarea = editor.querySelector("textarea") as HTMLTextAreaElement;
    expect(textarea).toBeTruthy();

    fireEvent.change(textarea, {
      target: { value: "- [ ] Xây dựng Kanban v2\n  - [ ] Viết test con" }
    });
    expect(onReplaceBlockMarkdown).not.toHaveBeenCalled();

    await lensRef.current?.flush();

    expect(onReplaceBlockMarkdown).toHaveBeenCalledTimes(1);
    expect(onReplaceBlockMarkdown).toHaveBeenCalledWith(
      "sess-1",
      9,
      "t-1",
      "- [ ] Xây dựng Kanban v2\n  - [ ] Viết test con"
    );
  });

  it("virtualizes columns with 500 cards (> 150) keeping mounted card DOM nodes < 60 (EC-10)", () => {
    const tasks500 = Array.from({ length: 500 }, (_, idx) =>
      makeTask(`t-${idx}`, `Thẻ công việc #${idx}`)
    );
    const doc = new ParsedDocument({
      Blocks: [makeHeading("h-big", 2, "Backlog"), makeTaskList("l-big", tasks500)],
      KanbanSections: [
        new KanbanSection({
          HeadingBlockID: "h-big",
          Level: 2,
          Title: "Backlog",
          TaskIDs: tasks500.map((t) => t.ID)
        })
      ]
    });

    const { container } = render(
      <KanbanLens
        sessionId="sess-big"
        revision={1}
        document={doc}
        uiState={makeUIState(0)}
        onMoveKanbanTask={vi.fn().mockResolvedValue(null)}
        onAddKanbanTask={vi.fn().mockResolvedValue(null)}
        onAddKanbanColumn={vi.fn().mockResolvedValue(null)}
        onToggleTask={vi.fn().mockResolvedValue(null)}
        onReplaceBlockMarkdown={vi.fn().mockResolvedValue(null)}
        onUpdateKanbanHeadingLv={vi.fn().mockResolvedValue(null)}
        onAppendTemplate={vi.fn().mockResolvedValue(null)}
        onReturnToDocument={vi.fn()}
      />
    );

    const mountedCards = container.querySelectorAll(".kanban-card");
    expect(mountedCards.length).toBeGreaterThan(0);
    expect(mountedCards.length).toBeLessThan(60);
    expect(screen.getByTestId("kanban-col-count-0")).toHaveTextContent("500");
    expect(screen.getByTestId("kanban-card-t-0")).toBeInTheDocument();
    expect(screen.queryByTestId("kanban-card-t-499")).not.toBeInTheDocument();

    // Scroll down near the bottom of the 500-card column
    const listEl = screen.getByRole("list", { name: "Thẻ trong cột Backlog" });
    Object.defineProperty(listEl, "scrollTop", {
      value: 43000,
      writable: true,
      configurable: true
    });
    fireEvent.scroll(listEl);

    const scrolledCards = container.querySelectorAll(".kanban-card");
    expect(scrolledCards.length).toBeGreaterThan(0);
    expect(scrolledCards.length).toBeLessThan(60);
    expect(screen.getByTestId("kanban-card-t-499")).toBeInTheDocument();
    expect(screen.queryByTestId("kanban-card-t-0")).not.toBeInTheDocument();
  });
});
