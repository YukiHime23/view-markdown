import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { EditorView } from "@codemirror/view";
import { SessionViewDTO } from "../../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import {
  DocumentUIState,
  LensKind
} from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import {
  Block,
  BlockKind,
  FileStyle,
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
import { FileTreeNode } from "../../../bindings/github.com/antigravity/mdui/internal/workspace/models.js";
import { AppShell } from "../AppShell.tsx";

const mocks = vi.hoisted(() => ({
  eventsOn: vi.fn(() => () => {}),
  openFile: vi.fn(),
  replaceRawMarkdown: vi.fn(),
  replaceBlockMarkdown: vi.fn(),
  toggleTask: vi.fn(),
  changeAlertType: vi.fn(),
  appendTemplate: vi.fn(),
  patchFrontmatter: vi.fn(),
  patchTable: vi.fn(),
  moveKanbanTask: vi.fn(),
  addKanbanTask: vi.fn(),
  addKanbanColumn: vi.fn(),
  patchStructuredSection: vi.fn(),
  reorderSlides: vi.fn(),
  insertSlide: vi.fn(),
  deleteSlide: vi.fn(),
  registerWorkspaceRoot: vi.fn().mockResolvedValue(undefined),
  updateUIState: vi.fn(),
  save: vi.fn(),
  setAutoSave: vi.fn(),
  resolveExternalConflict: vi.fn(),
  undo: vi.fn(),
  redo: vi.fn(),
  closeTab: vi.fn(),
  getStartupPaths: vi.fn(),
  listRecent: vi.fn(),
  openWorkspace: vi.fn(),
  getTree: vi.fn(),
  createFile: vi.fn(),
  renameFile: vi.fn(),
  deleteFile: vi.fn(),
  importDroppedMedia: vi.fn(),
  pasteClipboardImage: vi.fn(),
  pickMarkdownFile: vi.fn(),
  pickWorkspaceFolder: vi.fn()
}));

vi.mock("@wailsio/runtime", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@wailsio/runtime")>();
  return {
    ...actual,
    Events: {
      ...actual.Events,
      On: mocks.eventsOn
    }
  };
});

vi.mock("../../../bindings/github.com/antigravity/mdui/internal/wailsapi/index.js", () => ({
  SessionService: {
    OpenFile: mocks.openFile,
    ReplaceRawMarkdown: mocks.replaceRawMarkdown,
    ReplaceBlockMarkdown: mocks.replaceBlockMarkdown,
    ToggleTask: mocks.toggleTask,
    ChangeAlertType: mocks.changeAlertType,
    AppendTemplate: mocks.appendTemplate,
    PatchFrontmatter: mocks.patchFrontmatter,
    PatchTable: mocks.patchTable,
    MoveKanbanTask: mocks.moveKanbanTask,
    AddKanbanTask: mocks.addKanbanTask,
    AddKanbanColumn: mocks.addKanbanColumn,
    PatchStructuredSection: mocks.patchStructuredSection,
    ReorderSlides: mocks.reorderSlides,
    InsertSlide: mocks.insertSlide,
    DeleteSlide: mocks.deleteSlide,
    RegisterWorkspaceRoot: mocks.registerWorkspaceRoot,
    UpdateUIState: mocks.updateUIState,
    Save: mocks.save,
    SetAutoSave: mocks.setAutoSave,
    ResolveExternalConflict: mocks.resolveExternalConflict,
    Undo: mocks.undo,
    Redo: mocks.redo,
    CloseTab: mocks.closeTab
  },
  WorkspaceService: {
    GetStartupPaths: mocks.getStartupPaths,
    ListRecent: mocks.listRecent,
    OpenWorkspace: mocks.openWorkspace,
    GetTree: mocks.getTree,
    CreateFile: mocks.createFile,
    RenameFile: mocks.renameFile,
    DeleteFile: mocks.deleteFile,
    ImportDroppedMedia: mocks.importDroppedMedia,
    PasteClipboardImage: mocks.pasteClipboardImage,
    PickMarkdownFile: mocks.pickMarkdownFile,
    PickWorkspaceFolder: mocks.pickWorkspaceFolder
  },
  WindowService: {
    GetWindowBootstrap: vi.fn().mockResolvedValue(null),
    OpenSplitWindow: vi.fn().mockResolvedValue("win-2")
  }
}));

function buildRich5LensDocument(): ParsedDocument {
  const hTodo = new Block({
    ID: "h-todo",
    Kind: BlockKind.BlockKindHeading,
    RawMarkdown: "## Todo",
    Heading: new HeadingBlock({ Level: 2, Text: "Todo" })
  });
  const listTodo = new Block({
    ID: "l-todo",
    Kind: BlockKind.BlockKindList,
    RawMarkdown: "- [ ] Công việc A",
    List: new ListBlock({
      HasTasks: true,
      ListMark: 45,
      TaskItems: [new TaskItem({ ID: "task-a", Text: "Công việc A", Checked: false })]
    })
  });
  const tbl = new Block({
    ID: "tbl-0",
    Kind: BlockKind.BlockKindTable,
    Table: new TableBlock({
      Headers: ["Tên", "Trạng thái"],
      Alignments: [TableAlign.TableAlignNone, TableAlign.TableAlignNone],
      Rows: [["Mục 1", "Đang làm"]]
    })
  });
  const pNote = new Block({
    ID: "p-note",
    Kind: BlockKind.BlockKindParagraph,
    RawMarkdown: "Đoạn văn gốc"
  });

  return new ParsedDocument({
    Style: new FileStyle({ LineEnding: "\n", LFCount: 10 }),
    Blocks: [hTodo, listTodo, tbl, pNote],
    KanbanSections: [
      new KanbanSection({
        HeadingBlockID: "h-todo",
        Level: 2,
        Title: "Todo",
        TaskIDs: ["task-a"]
      })
    ],
    StructuredSectionGroups: [
      new StructuredSectionGroup({
        Anchor: "sections#0",
        ParentTitle: "Dịch vụ",
        Level: 3,
        Sections: [
          new StructuredSection({
            HeadingBlockID: "h3-svc",
            Level: 3,
            Title: "Auth",
            AttrListBlockID: "list-svc",
            KeyValues: [
              new SectionKeyValue({ Key: "Trạng thái", Value: "Mở", BoldKey: true, ListMark: 45 })
            ],
            BodyMarkdown: "Chi tiết"
          })
        ]
      })
    ],
    Slides: [
      new SlideSegment({
        Index: 0,
        Title: "Todo",
        BlockIDs: ["h-todo", "l-todo", "tbl-0", "p-note"]
      })
    ]
  });
}

describe("AppShell integration", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    window.localStorage.clear();
    mocks.listRecent.mockResolvedValue([]);
    mocks.getStartupPaths.mockResolvedValue(["C:/repo/readme.md"]);
    mocks.openFile.mockResolvedValue(
      new SessionViewDTO({
        sessionId: "sess-startup",
        canonicalPath: "C:/repo/readme.md",
        fileName: "readme.md",
        revision: 1,
        dirty: false,
        rawMarkdown: "# Readme\nHello",
        style: new FileStyle({ LineEnding: "\n", LFCount: 2 }),
        uiState: new DocumentUIState({ activeLens: LensKind.LensDocument })
      })
    );
    mocks.updateUIState.mockImplementation(async (_id: string, patch: { activeLens?: LensKind }) =>
      new DocumentUIState({ activeLens: patch.activeLens ?? LensKind.LensRaw })
    );
  });

  it("loads startup paths in Document mode and switches across Data Grid and Kanban empty states (EC-06) without mutating file", async () => {
    render(<AppShell />);

    await waitFor(() => {
      expect(mocks.openFile).toHaveBeenCalledWith("C:/repo/readme.md", expect.stringMatching(/^win-/));
    });

    expect(await screen.findByTestId("document-sheet")).toBeInTheDocument();
    expect(mocks.replaceRawMarkdown).not.toHaveBeenCalled();

    // Switch to Data Grid (empty state when document has no tables)
    fireEvent.click(screen.getByRole("tab", { name: "Data Grid" }));
    expect(await screen.findByTestId("datagrid-empty-state")).toBeInTheDocument();
    expect(mocks.replaceRawMarkdown).not.toHaveBeenCalled();

    // Switch to Kanban (Phase 3 lens) -> Kanban EmptyLensState (EC-06)
    fireEvent.click(screen.getByRole("tab", { name: "Kanban" }));
    expect(await screen.findByTestId("kanban-empty-state")).toBeInTheDocument();
    expect(mocks.replaceRawMarkdown).not.toHaveBeenCalled();

    // Switch to Cards -> Cards EmptyLensState (EC-06)
    fireEvent.click(screen.getByRole("tab", { name: "Cards" }));
    expect(await screen.findByTestId("cards-empty-state")).toBeInTheDocument();
    expect(mocks.replaceRawMarkdown).not.toHaveBeenCalled();

    // Switch to Slides -> Slides EmptyLensState (EC-06)
    fireEvent.click(screen.getByRole("tab", { name: "Slides" }));
    expect(await screen.findByTestId("slides-empty-state")).toBeInTheDocument();
    expect(mocks.replaceRawMarkdown).not.toHaveBeenCalled();

    // Switch to Raw
    fireEvent.click(screen.getByRole("tab", { name: "Raw" }));
    expect(await screen.findByTestId("raw-markdown-editor")).toBeInTheDocument();
  });

  it("switches across all 6 modes (Document -> Kanban -> Data Grid -> Cards -> Slides -> Raw) flushing pending draft without losing dirty state", async () => {
    const richDoc = buildRich5LensDocument();
    const callOrder: string[] = [];

    mocks.openFile.mockResolvedValueOnce(
      new SessionViewDTO({
        sessionId: "sess-6l",
        canonicalPath: "C:/repo/rich.md",
        fileName: "rich.md",
        revision: 1,
        dirty: false,
        rawMarkdown: "# Rich",
        document: richDoc,
        style: new FileStyle({ LineEnding: "\n", LFCount: 10 }),
        uiState: new DocumentUIState({ activeLens: LensKind.LensDocument })
      })
    );
    mocks.replaceBlockMarkdown.mockImplementationOnce(
      async (_sid: string, _rev: number, _bid: string, nextMd: string) => {
        callOrder.push("ReplaceBlockMarkdown");
        return new SessionViewDTO({
          sessionId: "sess-6l",
          canonicalPath: "C:/repo/rich.md",
          fileName: "rich.md",
          revision: 2,
          dirty: true,
          rawMarkdown: `# Rich\n${nextMd}`,
          document: richDoc,
          style: new FileStyle({ LineEnding: "\n", LFCount: 10 }),
          uiState: new DocumentUIState({ activeLens: LensKind.LensDocument })
        });
      }
    );
    mocks.updateUIState.mockImplementation(async (_id: string, patch: { activeLens?: LensKind }) => {
      callOrder.push(`UpdateUIState:${patch.activeLens}`);
      return new DocumentUIState({ activeLens: patch.activeLens ?? LensKind.LensDocument });
    });

    render(<AppShell />);
    expect(await screen.findByTestId("document-sheet")).toBeInTheDocument();

    // Create a pending block edit in DocumentEditor without blurring
    fireEvent.click(screen.getByText("Đoạn văn gốc"));
    const textarea = screen.getByLabelText("Chỉnh sửa Markdown khối");
    fireEvent.change(textarea, { target: { value: "Đoạn văn đã sửa (dirty)" } });
    expect(mocks.replaceBlockMarkdown).not.toHaveBeenCalled();

    // Switching Document -> Kanban flushes pending edit before changing lens, preserving dirty = true
    fireEvent.click(screen.getByRole("tab", { name: "Kanban" }));
    expect(await screen.findByTestId("kanban-lens")).toBeInTheDocument();
    expect(callOrder[0]).toBe("ReplaceBlockMarkdown");
    expect(screen.getByTestId("status-save-state")).toHaveTextContent("Chưa lưu *");

    // Continue through Data Grid -> Cards -> Slides -> Raw
    fireEvent.click(screen.getByRole("tab", { name: "Data Grid" }));
    expect(await screen.findByTestId("datagrid-lens")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("tab", { name: "Cards" }));
    expect(await screen.findByTestId("cards-lens")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("tab", { name: "Slides" }));
    expect(await screen.findByTestId("slides-lens")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("tab", { name: "Raw" }));
    expect(await screen.findByTestId("raw-markdown-editor")).toBeInTheDocument();
    expect(screen.getByTestId("status-save-state")).toHaveTextContent("Chưa lưu *");
  });

  it("persists theme preference in localStorage and updates data-theme attribute", async () => {
    mocks.getStartupPaths.mockResolvedValue([]);
    render(<AppShell />);

    await waitFor(() => {
      expect(mocks.getStartupPaths).toHaveBeenCalled();
    });

    const select = screen.getByLabelText("Chế độ giao diện (Theme)");
    fireEvent.change(select, { target: { value: "dark" } });

    expect(document.documentElement.getAttribute("data-theme")).toBe("dark");
    expect(window.localStorage.getItem("mdui.theme")).toBe("dark");
  });

  it("requires explicit OS Recycle Bin / Trash confirmation before calling DeleteFile (B4)", async () => {
    mocks.getStartupPaths.mockResolvedValue([]);
    mocks.pickWorkspaceFolder.mockResolvedValue("C:/repo");
    mocks.openWorkspace.mockResolvedValue(
      new FileTreeNode({
        name: "repo",
        relPath: "",
        absPath: "C:/repo",
        isDir: true,
        children: [
          new FileTreeNode({
            name: "todo.md",
            relPath: "todo.md",
            absPath: "C:/repo/todo.md",
            isDir: false
          })
        ]
      })
    );
    mocks.getTree.mockResolvedValue(
      new FileTreeNode({
        name: "repo",
        relPath: "",
        absPath: "C:/repo",
        isDir: true,
        children: []
      })
    );
    mocks.deleteFile.mockResolvedValue(undefined);

    render(<AppShell />);

    fireEvent.click(screen.getByRole("button", { name: "Mở thư mục" }));
    expect(await screen.findByText("todo.md")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Xóa todo.md" }));
    const dialog = await screen.findByTestId("confirm-dialog");
    expect(dialog).toHaveTextContent("Thùng rác");
    expect(mocks.deleteFile).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "Chuyển vào Thùng rác" }));
    await waitFor(() => {
      expect(mocks.deleteFile).toHaveBeenCalledWith("C:/repo", "todo.md");
    });
  });

  it("flushes uncommitted CodeMirror edits before toolbar Undo/Redo and aborts Save/Undo if flush fails", async () => {
    mocks.openFile.mockResolvedValueOnce(
      new SessionViewDTO({
        sessionId: "sess-startup",
        canonicalPath: "C:/repo/readme.md",
        fileName: "readme.md",
        revision: 1,
        dirty: false,
        rawMarkdown: "# Readme\nHello",
        style: new FileStyle({ LineEnding: "\n", LFCount: 2 }),
        uiState: new DocumentUIState({ activeLens: LensKind.LensRaw })
      })
    );
    const callOrder: string[] = [];
    mocks.replaceRawMarkdown.mockImplementationOnce(async () => {
      callOrder.push("ReplaceRawMarkdown");
      return new SessionViewDTO({
        sessionId: "sess-startup",
        canonicalPath: "C:/repo/readme.md",
        fileName: "readme.md",
        revision: 2,
        dirty: true,
        rawMarkdown: "# Readme\nHello\nPending",
        style: new FileStyle({ LineEnding: "\n", LFCount: 3 }),
        uiState: new DocumentUIState({ activeLens: LensKind.LensRaw })
      });
    });
    mocks.undo.mockImplementationOnce(async () => {
      callOrder.push("Undo");
      return new SessionViewDTO({
        sessionId: "sess-startup",
        canonicalPath: "C:/repo/readme.md",
        fileName: "readme.md",
        revision: 3,
        dirty: false,
        rawMarkdown: "# Readme\nHello",
        style: new FileStyle({ LineEnding: "\n", LFCount: 2 }),
        uiState: new DocumentUIState({ activeLens: LensKind.LensRaw })
      });
    });

    render(<AppShell />);
    const editorHost = await screen.findByTestId("raw-markdown-editor");
    const view = EditorView.findFromDOM(
      editorHost.querySelector(".cm-editor") as HTMLElement
    )!;

    act(() => {
      view.dispatch({
        changes: { from: view.state.doc.length, insert: "\nPending" }
      });
    });

    fireEvent.click(screen.getByRole("button", { name: "Undo" }));

    await waitFor(() => {
      expect(callOrder).toEqual(["ReplaceRawMarkdown", "Undo"]);
    });

    // Now test failure: if ReplaceRawMarkdown fails during flush, Save must NOT run.
    mocks.replaceRawMarkdown.mockRejectedValueOnce(new Error("revision mismatch"));
    act(() => {
      view.dispatch({
        changes: { from: view.state.doc.length, insert: "\nStale" }
      });
    });

    fireEvent.click(screen.getByRole("button", { name: "Lưu (Ctrl+S)" }));
    await waitFor(() => {
      expect(mocks.replaceRawMarkdown).toHaveBeenCalledTimes(2);
    });
    expect(mocks.save).not.toHaveBeenCalled();
  });
});
