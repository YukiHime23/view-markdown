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
  HeadingBlock,
  KanbanSection,
  ListBlock,
  ParsedDocument,
  TaskItem
} from "../../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import {
  autoDetectKanbanLevel,
  buildKanbanBoardModel,
  deriveKanbanSectionsForLevel,
  filterKanbanCards,
  formatHeadingReplacement,
  partitionKanbanClusters
} from "../kanbanModel.ts";

function makeHeading(id: string, level: number, text: string, setext = false): Block {
  return new Block({
    ID: id,
    Kind: BlockKind.BlockKindHeading,
    RawMarkdown: setext ? `${text}\n${level === 1 ? "===" : "---"}` : `${"#".repeat(level)} ${text}`,
    Heading: new HeadingBlock({ Level: level, Text: text, Setext: setext })
  });
}

function makeParagraph(id: string, text: string): Block {
  return new Block({
    ID: id,
    Kind: BlockKind.BlockKindParagraph,
    RawMarkdown: text
  });
}

function makeThematicBreak(id: string): Block {
  return new Block({
    ID: id,
    Kind: BlockKind.BlockKindThematicBreak,
    RawMarkdown: "---"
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

describe("kanbanModel", () => {
  it("auto-detects H2 columns, preserves EC-01 header/footer notes, and computes subtask counts", () => {
    const hTodo = makeHeading("h-todo", 2, "Cần làm");
    const headerNote = makeParagraph("p-head", "Ghi chú đầu cột quan trọng");
    const childDone = makeTask("t-1-1", "Subtask xong", true);
    const childOpen = makeTask("t-1-2", "Subtask mở", false);
    const task1 = makeTask("t-1", "Task chính", false, [childDone, childOpen]);
    const listTodo = makeTaskList(
      "l-todo",
      [task1],
      "- [ ] Task chính\n  - [x] Subtask xong\n  - [ ] Subtask mở"
    );
    const footerNote = makeParagraph("p-foot", "Ghi chú cuối cột");

    const hDone = makeHeading("h-done", 2, "Hoàn thành");
    const task2 = makeTask("t-2", "Đã xong", true);
    const listDone = makeTaskList("l-done", [task2]);

    const doc = new ParsedDocument({
      Blocks: [hTodo, headerNote, listTodo, footerNote, hDone, listDone],
      KanbanSections: [
        new KanbanSection({
          HeadingBlockID: "h-todo",
          Level: 2,
          Title: "Cần làm",
          HeaderNoteIDs: ["p-head"],
          TaskIDs: ["t-1"],
          FooterNoteIDs: ["p-foot"]
        }),
        new KanbanSection({
          HeadingBlockID: "h-done",
          Level: 2,
          Title: "Hoàn thành",
          HeaderNoteIDs: [],
          TaskIDs: ["t-2"],
          FooterNoteIDs: []
        })
      ]
    });

    const model = buildKanbanBoardModel(doc, 0);
    expect(model.autoDetectedLevel).toBe(2);
    expect(model.effectiveLevel).toBe(2);
    expect(model.columns).toHaveLength(2);
    expect(model.totalCardCount).toBe(2);

    const col0 = model.columns[0];
    expect(col0.title).toBe("Cần làm");
    expect(col0.headerNoteBlocks.map((b) => b.ID)).toEqual(["p-head"]);
    expect(col0.footerNoteBlocks.map((b) => b.ID)).toEqual(["p-foot"]);
    expect(col0.cards).toHaveLength(1);
    expect(col0.cards[0].subtaskDoneCount).toBe(1);
    expect(col0.cards[0].subtaskTotalCount).toBe(2);
    expect(col0.cards[0].rawMarkdown).toContain("- [ ] Task chính");
  });

  it("switches to H3 via kanbanHeadingLv = 3 using KanbanByLevel or client derivation", () => {
    const h2 = makeHeading("h2-main", 2, "Sprint 1");
    const h3a = makeHeading("h3-a", 3, "Backend");
    const list3a = makeTaskList("l-3a", [makeTask("t-3a", "API endpoint")]);
    const h3b = makeHeading("h3-b", 3, "Frontend");
    const list3b = makeTaskList("l-3b", [makeTask("t-3b", "Kanban UI", true)]);

    const docWithByLevel = new ParsedDocument({
      Blocks: [h2, h3a, list3a, h3b, list3b],
      KanbanSections: [
        new KanbanSection({
          HeadingBlockID: "h2-main",
          Level: 2,
          Title: "Sprint 1",
          TaskIDs: ["t-3a", "t-3b"]
        })
      ],
      KanbanByLevel: {
        "2": [
          new KanbanSection({
            HeadingBlockID: "h2-main",
            Level: 2,
            Title: "Sprint 1",
            TaskIDs: ["t-3a", "t-3b"]
          })
        ],
        "3": [
          new KanbanSection({
            HeadingBlockID: "h3-a",
            Level: 3,
            Title: "Backend",
            TaskIDs: ["t-3a"]
          }),
          new KanbanSection({
            HeadingBlockID: "h3-b",
            Level: 3,
            Title: "Frontend",
            TaskIDs: ["t-3b"]
          })
        ]
      }
    });

    const modelH3 = buildKanbanBoardModel(docWithByLevel, 3);
    expect(modelH3.effectiveLevel).toBe(3);
    expect(modelH3.columns.map((c) => c.title)).toEqual(["Backend", "Frontend"]);
    expect(modelH3.columns[0].cards.map((c) => c.task.ID)).toEqual(["t-3a"]);
    expect(modelH3.columns[1].cards.map((c) => c.task.ID)).toEqual(["t-3b"]);

    // Also verify pure client derivation when KanbanByLevel is omitted
    const docWithoutByLevel = new ParsedDocument({
      Blocks: [h2, h3a, list3a, h3b, list3b]
    });
    expect(autoDetectKanbanLevel(docWithoutByLevel.Blocks)).toBe(3);
    const fallbackModel = buildKanbanBoardModel(docWithoutByLevel, 3);
    expect(fallbackModel.columns.map((c) => c.title)).toEqual(["Backend", "Frontend"]);
  });

  it("isolates segments across thematic breaks so headings without tasks after --- are excluded", () => {
    const blocks: Block[] = [
      makeHeading("h-1", 2, "Todo"),
      makeTaskList("l-1", [makeTask("t-1", "Task 1")]),
      makeHeading("h-2", 2, "Done"),
      makeTaskList("l-2", [makeTask("t-2", "Task 2", true)]),
      makeThematicBreak("hr-1"),
      makeHeading("h-prose", 2, "Ghi chú phát hành"),
      makeParagraph("p-prose", "Đây chỉ là văn xuôi sau dấu ngắt trang.")
    ];

    const sections = deriveKanbanSectionsForLevel(blocks, 2);
    expect(sections.map((s) => s.HeadingBlockID)).toEqual(["h-1", "h-2"]);

    // Partitioning clusters separates clusters across thematic breaks or intervening headings
    const blocksTwoClusters: Block[] = [
      ...blocks,
      makeHeading("h-3", 2, "Backlog"),
      makeTaskList("l-3", [makeTask("t-3", "Task 3")])
    ];
    const allSecs = deriveKanbanSectionsForLevel(blocksTwoClusters, 2);
    expect(allSecs.map((s) => s.HeadingBlockID)).toEqual(["h-1", "h-2", "h-prose", "h-3"]);

    const clusters = partitionKanbanClusters(blocksTwoClusters, allSecs);
    expect(clusters).toHaveLength(2);
    expect(clusters[0].map((s) => s.HeadingBlockID)).toEqual(["h-1", "h-2"]);
    expect(clusters[1].map((s) => s.HeadingBlockID)).toEqual(["h-prose", "h-3"]);

    const doc = new ParsedDocument({
      Blocks: blocksTwoClusters,
      KanbanSections: allSecs
    });
    const scoped = buildKanbanBoardModel(doc, 0, "h-3");
    expect(scoped.columns.map((c) => c.headingBlockId)).toEqual(["h-prose", "h-3"]);
  });

  it("formats ATX and Setext heading replacements and filters cards in Vietnamese", () => {
    const atx = makeHeading("h-atx", 3, "Cũ");
    expect(formatHeadingReplacement(atx, 3, "Mới\nnhất")).toBe("### Mới nhất");

    const setext = makeHeading("h-setext", 2, "Tiêu đề cũ", true);
    expect(formatHeadingReplacement(setext, 2, "Tiêu đề mới")).toBe("Tiêu đề mới\n---");

    const doc = new ParsedDocument({
      Blocks: [
        makeHeading("h1", 2, "Todo"),
        makeTaskList("l1", [
          makeTask("t1", "Kiểm thử tiếng Việt", false, [
            makeTask("t1-sub", "Viết unit test", false)
          ]),
          makeTask("t2", "Tối ưu hóa hiệu năng", false)
        ])
      ]
    });
    const board = buildKanbanBoardModel(doc, 0);
    const filteredByTitle = filterKanbanCards(board.columns[0].cards, "HIỆU NĂNG");
    expect(filteredByTitle.map((c) => c.task.ID)).toEqual(["t2"]);

    const filteredBySubtask = filterKanbanCards(board.columns[0].cards, "unit test");
    expect(filteredBySubtask.map((c) => c.task.ID)).toEqual(["t1"]);
  });
});
