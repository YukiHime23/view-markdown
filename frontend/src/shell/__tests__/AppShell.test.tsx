import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { EditorView } from "@codemirror/view";
import { SessionViewDTO } from "../../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import {
  DocumentUIState,
  LensKind
} from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import { FileStyle } from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import { FileTreeNode } from "../../../bindings/github.com/antigravity/mdui/internal/workspace/models.js";
import { AppShell } from "../AppShell.tsx";

const mocks = vi.hoisted(() => ({
  eventsOn: vi.fn(() => () => {}),
  openFile: vi.fn(),
  replaceRawMarkdown: vi.fn(),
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
    PickMarkdownFile: mocks.pickMarkdownFile,
    PickWorkspaceFolder: mocks.pickWorkspaceFolder
  }
}));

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

  it("loads startup paths in Document mode and switches across Data Grid and EmptyLensPlaceholder without mutating file", async () => {
    render(<AppShell />);

    await waitFor(() => {
      expect(mocks.openFile).toHaveBeenCalledWith("C:/repo/readme.md", expect.stringMatching(/^win-/));
    });

    expect(await screen.findByTestId("document-sheet")).toBeInTheDocument();
    expect(mocks.replaceRawMarkdown).not.toHaveBeenCalled();

    // Switch to Data Grid (implemented in Phase 2; empty state when document has no tables)
    fireEvent.click(screen.getByRole("tab", { name: "Data Grid" }));
    expect(await screen.findByTestId("datagrid-empty-state")).toBeInTheDocument();
    expect(mocks.replaceRawMarkdown).not.toHaveBeenCalled();

    // Switch to Kanban (Phase 3 lens) -> EmptyLensPlaceholder
    fireEvent.click(screen.getByRole("tab", { name: "Kanban" }));
    expect(await screen.findByTestId("empty-lens-placeholder")).toBeInTheDocument();
    expect(mocks.replaceRawMarkdown).not.toHaveBeenCalled();

    // Return to Raw via "Mở Raw Markdown"
    fireEvent.click(screen.getByRole("button", { name: "Mở Raw Markdown" }));
    expect(await screen.findByTestId("raw-markdown-editor")).toBeInTheDocument();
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

  it("requires explicit permanent-delete confirmation before calling DeleteFile (Q-04)", async () => {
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
    expect(dialog).toHaveTextContent("xóa vĩnh viễn");
    expect(mocks.deleteFile).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "Xóa vĩnh viễn" }));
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
