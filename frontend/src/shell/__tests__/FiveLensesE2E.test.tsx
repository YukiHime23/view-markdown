import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  Block,
  BlockKind,
  FileStyle,
  FrontmatterBlock,
  FrontmatterField,
  HeadingBlock,
  KanbanSection,
  ListBlock,
  ParsedDocument,
  SectionKeyValue,
  SlideSegment,
  StructuredSection,
  StructuredSectionGroup,
  TableAlign,
  TableBlock,
  TaskItem
} from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import { SessionViewDTO } from "../../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import {
  CardViewConfig,
  DocumentUIState,
  LensKind,
  UIStatePatch
} from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import { AppShell } from "../AppShell.tsx";

type EventHandler = (ev: { data?: unknown }) => void;

const {
  eventHandlers,
  mockSessionService,
  mockWindowService,
  mockWorkspaceService
} = vi.hoisted(() => ({
  eventHandlers: new Map<string, Set<EventHandler>>(),
  mockSessionService: {
    OpenFile: vi.fn(),
    ReplaceRawMarkdown: vi.fn(),
    ReplaceBlockMarkdown: vi.fn(),
    ToggleTask: vi.fn(),
    ChangeAlertType: vi.fn(),
    AppendTemplate: vi.fn(),
    PatchFrontmatter: vi.fn(),
    PatchTable: vi.fn(),
    MoveKanbanTask: vi.fn(),
    AddKanbanTask: vi.fn(),
    AddKanbanColumn: vi.fn(),
    PatchStructuredSection: vi.fn(),
    ReorderSlides: vi.fn(),
    InsertSlide: vi.fn(),
    DeleteSlide: vi.fn(),
    RegisterWorkspaceRoot: vi.fn().mockResolvedValue(undefined),
    UpdateUIState: vi.fn(),
    Save: vi.fn(),
    SetAutoSave: vi.fn(),
    ResolveExternalConflict: vi.fn(),
    Undo: vi.fn(),
    Redo: vi.fn(),
    CloseTab: vi.fn()
  },
  mockWindowService: {
    OpenSplitWindow: vi.fn(),
    GetWindowBootstrap: vi.fn()
  },
  mockWorkspaceService: {
    GetStartupPaths: vi.fn(),
    OpenWorkspace: vi.fn(),
    GetTree: vi.fn(),
    CreateFile: vi.fn(),
    RenameFile: vi.fn(),
    DeleteFile: vi.fn(),
    ImportDroppedMedia: vi.fn(),
    PasteClipboardImage: vi.fn(),
    ListRecent: vi.fn(),
    PickMarkdownFile: vi.fn(),
    PickWorkspaceFolder: vi.fn()
  }
}));

function emitWailsEvent(eventName: string, data: unknown) {
  const handlers = eventHandlers.get(eventName);
  if (!handlers) return;
  for (const handler of [...handlers]) {
    handler({ data });
  }
}

vi.mock("@wailsio/runtime", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@wailsio/runtime")>();
  return {
    ...actual,
    Events: {
      ...actual.Events,
      On: (eventName: string, handler: EventHandler) => {
        let set = eventHandlers.get(eventName);
        if (!set) {
          set = new Set();
          eventHandlers.set(eventName, set);
        }
        set.add(handler);
        return () => {
          set?.delete(handler);
        };
      }
    }
  };
});

vi.mock("../../../bindings/github.com/antigravity/mdui/internal/wailsapi/index.js", () => ({
  SessionService: mockSessionService,
  WindowService: mockWindowService,
  WorkspaceService: mockWorkspaceService
}));

function makeFiveLensDoc(suffix = ""): ParsedDocument {
  const hTodo = new Block({
    ID: "h-todo",
    Kind: BlockKind.BlockKindHeading,
    RawMarkdown: "## Todo",
    Heading: new HeadingBlock({ Level: 2, Text: "Todo" })
  });
  const listTodo = new Block({
    ID: "l-todo",
    Kind: BlockKind.BlockKindList,
    RawMarkdown: `- [ ] Tác vụ 1${suffix}`,
    List: new ListBlock({
      HasTasks: true,
      ListMark: 45,
      TaskItems: [
        new TaskItem({ ID: "t-1", Text: `Tác vụ 1${suffix}`, Checked: false })
      ]
    })
  });
  const hDoing = new Block({
    ID: "h-doing",
    Kind: BlockKind.BlockKindHeading,
    RawMarkdown: "## Doing",
    Heading: new HeadingBlock({ Level: 2, Text: "Doing" })
  });
  const listDoing = new Block({
    ID: "l-doing",
    Kind: BlockKind.BlockKindList,
    RawMarkdown: "- [ ] Tác vụ 2",
    List: new ListBlock({
      HasTasks: true,
      ListMark: 45,
      TaskItems: [new TaskItem({ ID: "t-2", Text: "Tác vụ 2", Checked: false })]
    })
  });
  const tbl = new Block({
    ID: "tbl-0",
    Kind: BlockKind.BlockKindTable,
    Table: new TableBlock({
      Headers: ["Tính năng", "Trạng thái"],
      Alignments: [TableAlign.TableAlignNone, TableAlign.TableAlignNone],
      Rows: [[`Auth${suffix}`, "Đang làm"]]
    })
  });
  const hr = new Block({
    ID: "hr-1",
    Kind: BlockKind.BlockKindThematicBreak,
    RawMarkdown: "---"
  });
  const slide2Heading = new Block({
    ID: "s2-h",
    Kind: BlockKind.BlockKindHeading,
    RawMarkdown: `## Slide Hai${suffix}`,
    Heading: new HeadingBlock({ Level: 2, Text: `Slide Hai${suffix}` })
  });

  return new ParsedDocument({
    Style: new FileStyle({ LineEnding: "\n", LFCount: 20 }),
    Frontmatter: new FrontmatterBlock({
      ID: "fm-1",
      RawYAML: `title: 5 Lenses${suffix}\n`,
      ClosingDelimiter: "---",
      Valid: true,
      Fields: [
        new FrontmatterField({
          Key: "title",
          Kind: "string",
          Value: `5 Lenses${suffix}`
        })
      ]
    }),
    Blocks: [hTodo, listTodo, hDoing, listDoing, tbl, hr, slide2Heading],
    KanbanSections: [
      new KanbanSection({
        HeadingBlockID: "h-todo",
        Level: 2,
        Title: "Todo",
        TaskIDs: ["t-1"]
      }),
      new KanbanSection({
        HeadingBlockID: "h-doing",
        Level: 2,
        Title: "Doing",
        TaskIDs: ["t-2"]
      })
    ],
    StructuredSectionGroups: [
      new StructuredSectionGroup({
        Anchor: "sections#0",
        ParentTitle: "Kiến trúc",
        Level: 3,
        Sections: [
          new StructuredSection({
            HeadingBlockID: "h3-api",
            Level: 3,
            Title: `API Gateway${suffix}`,
            AttrListBlockID: "l-api",
            KeyValues: [
              new SectionKeyValue({
                Key: "Phụ trách",
                Value: "An",
                BoldKey: true,
                ListMark: 45
              })
            ],
            BodyMarkdown: "Cổng kết nối chính"
          })
        ]
      })
    ],
    Slides: [
      new SlideSegment({
        Index: 0,
        Title: "Slide Một",
        BlockIDs: ["h-todo", "l-todo", "tbl-0"],
        BreakBeforeID: "",
        BreakAfterID: "hr-1"
      }),
      new SlideSegment({
        Index: 1,
        Title: `Slide Hai${suffix}`,
        BlockIDs: ["s2-h"],
        BreakBeforeID: "hr-1",
        BreakAfterID: ""
      })
    ]
  });
}

function makeSessionDTO(overrides: Partial<SessionViewDTO> = {}): SessionViewDTO {
  return new SessionViewDTO({
    sessionId: "sess-5l",
    canonicalPath: "C:/repo/5lenses.md",
    fileName: "5lenses.md",
    revision: 1,
    dirty: false,
    orphaned: false,
    isLargeFile: false,
    rawMarkdown: "---\ntitle: 5 Lenses\n---\n\n## Todo\n- [ ] Tác vụ 1\n",
    style: new FileStyle({ LineEnding: "\n", LFCount: 20 }),
    document: makeFiveLensDoc(),
    uiState: new DocumentUIState({
      canonicalPath: "C:/repo/5lenses.md",
      activeLens: LensKind.LensDocument
    }),
    subscriberCount: 2,
    autoSaveEnabled: false,
    ...overrides
  });
}

describe("FiveLensesE2E (M3.5 — 5 Lenses + Raw + Dual-Window Live Sync)", () => {
  beforeEach(() => {
    eventHandlers.clear();
    vi.clearAllMocks();
    window.localStorage.clear();
    window.history.replaceState({}, "", "/");

    mockWorkspaceService.ListRecent.mockResolvedValue([]);
    mockWorkspaceService.GetStartupPaths.mockResolvedValue(["C:/repo/5lenses.md"]);
    mockWindowService.GetWindowBootstrap.mockResolvedValue(null);
    mockSessionService.OpenFile.mockResolvedValue(makeSessionDTO());
    mockSessionService.UpdateUIState.mockImplementation(
      async (_sid: string, patch: UIStatePatch) =>
        new DocumentUIState({
          canonicalPath: "C:/repo/5lenses.md",
          activeLens: patch.activeLens ?? LensKind.LensDocument,
          kanbanHeadingLv: patch.kanbanHeadingLv ?? 0,
          sectionLenses: patch.sectionLenses ?? {},
          gridViews: patch.gridViews ?? {},
          cardViews: patch.cardViews ?? {}
        })
    );
  });

  it("navigates cleanly across all 5 Lenses + Raw Markdown, preserves local activeLens on dual-window session:updated with Live Sync Flash, and resets cardViews via StatusBar", async () => {
    render(<AppShell />);

    // 1. Document WYSIWYG + PropertiesPanel (Lens 1)
    expect(await screen.findByTestId("document-sheet")).toBeInTheDocument();
    expect(screen.getByTestId("properties-panel-slot")).toBeInTheDocument();
    expect(screen.getByTestId("status-sync-windows")).toHaveTextContent("2 cửa sổ đồng bộ");

    // 2. Lens 2: Data Grid
    fireEvent.click(screen.getByRole("tab", { name: "Data Grid" }));
    expect(await screen.findByTestId("datagrid-lens")).toBeInTheDocument();

    // 3. Lens 3: Kanban
    fireEvent.click(screen.getByRole("tab", { name: "Kanban" }));
    expect(await screen.findByTestId("kanban-lens")).toBeInTheDocument();
    expect(screen.getByTestId("kanban-card-t-1")).toHaveTextContent("Tác vụ 1");

    // 4. Lens 4: Cards
    fireEvent.click(screen.getByRole("tab", { name: "Cards" }));
    expect(await screen.findByTestId("cards-lens")).toBeInTheDocument();
    expect(screen.getByTestId("dashboard-card-table#0:row#0")).toHaveTextContent("Auth");

    // 5. Lens 5: Slides
    fireEvent.click(screen.getByRole("tab", { name: "Slides" }));
    expect(await screen.findByTestId("slides-lens")).toBeInTheDocument();
    expect(screen.getByTestId("slide-counter")).toHaveTextContent("01 / 02");

    // 6. Raw Markdown
    fireEvent.click(screen.getByRole("tab", { name: "Raw" }));
    expect(await screen.findByTestId("raw-markdown-editor")).toBeInTheDocument();

    // Switch back to Kanban locally on win-1, then receive a dual-window session:updated
    // from win-2 (which has activeLens = LensSlides in its Sidecar payload).
    fireEvent.click(screen.getByRole("tab", { name: "Kanban" }));
    expect(await screen.findByTestId("kanban-lens")).toBeInTheDocument();

    act(() => {
      emitWailsEvent("session:updated", {
        eventName: "session:updated",
        sessionId: "sess-5l",
        revision: 2,
        payload: makeSessionDTO({
          revision: 2,
          dirty: true,
          document: makeFiveLensDoc(" [Win2]"),
          uiState: new DocumentUIState({
            canonicalPath: "C:/repo/5lenses.md",
            activeLens: LensKind.LensSlides,
            cardViews: {
              "table#0": new CardViewConfig({
                searchQuery: "Auth",
                attributeFilters: { "Trạng thái": ["Đang làm"] }
              })
            }
          })
        })
      });
    });

    // win-1 keeps Kanban active (no clobber), updates RAM content, and triggers Live Sync Flash!
    expect(screen.getByTestId("kanban-lens")).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Kanban" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByTestId("kanban-card-t-1")).toHaveTextContent("Tác vụ 1 [Win2]");
    expect(screen.getByTestId("kanban-board-surface")).toHaveClass("is-sync-flash");
    expect(screen.getByTestId("status-save-state")).toHaveTextContent("Chưa lưu *");

    // StatusBar shows cardViews rule count and resets cardViews cleanly on × click
    const badge = screen.getByTestId("sidecar-filter-badge");
    expect(badge).toHaveTextContent("Cards: 2");
    fireEvent.click(
      screen.getByRole("button", { name: "Đặt lại quy tắc hiển thị Sidecar" })
    );

    await waitFor(() => {
      const resetCall = mockSessionService.UpdateUIState.mock.calls.find(
        (c) => (c[1] as UIStatePatch).cardViews != null
      );
      expect(resetCall).toBeDefined();
      expect((resetCall![1] as UIStatePatch).cardViews).toEqual({
        "table#0": expect.objectContaining({ searchQuery: "", attributeFilters: {} })
      });
    });
  });
});
