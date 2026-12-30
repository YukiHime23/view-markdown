import { act, fireEvent, render, renderHook, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { FileStyle } from "../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import { SessionViewDTO } from "../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import {
  DocumentUIState,
  GridFilterRule,
  GridSortRule,
  GridViewConfig,
  LensKind,
  UIStatePatch
} from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import { WindowBootstrapDTO } from "../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import { FileTreeNode } from "../../bindings/github.com/antigravity/mdui/internal/workspace/models.js";
import { AppShell } from "./AppShell.tsx";
import { StatusBar } from "./StatusBar.tsx";
import { TabBar } from "./TabBar.tsx";
import type { OpenTab } from "./types.ts";
import { useSessionSync } from "./useSessionSync.ts";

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
    UpdateUIState: vi.fn(),
    Save: vi.fn(),
    SetAutoSave: vi.fn(),
    ResolveExternalConflict: vi.fn(),
    Undo: vi.fn(),
    Redo: vi.fn(),
    CloseTab: vi.fn(),
    RegisterWorkspaceRoot: vi.fn()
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

vi.mock("../../bindings/github.com/antigravity/mdui/internal/wailsapi/index.js", () => ({
  SessionService: mockSessionService,
  WindowService: mockWindowService,
  WorkspaceService: mockWorkspaceService
}));

function makeSessionDTO(overrides: Partial<SessionViewDTO> = {}): SessionViewDTO {
  const canonicalPath = overrides.canonicalPath ?? "/workspace/docs/notes.md";
  const uiState =
    overrides.uiState ??
    new DocumentUIState({
      canonicalPath,
      activeLens: LensKind.LensDocument,
      sectionLenses: {},
      gridViews: {},
      scratchNotes: []
    });

  return new SessionViewDTO({
    sessionId: "sess-1",
    canonicalPath,
    fileName: "notes.md",
    revision: 1,
    dirty: false,
    orphaned: false,
    isLargeFile: false,
    rawMarkdown: "# Notes\n\nInitial content\n",
    hasUtf8Bom: false,
    style: new FileStyle({ LineEnding: "\n", LFCount: 2 }),
    document: null,
    uiState,
    subscriberCount: 1,
    autoSaveEnabled: false,
    warnings: [],
    ...overrides
  });
}

describe("Phase 2 M2.1 Shell Multi-Window & Live Sync", () => {
  beforeEach(() => {
    eventHandlers.clear();
    vi.clearAllMocks();
    window.localStorage.clear();
    window.history.replaceState({}, "", "/");

    mockWorkspaceService.ListRecent.mockResolvedValue([]);
    mockWorkspaceService.GetStartupPaths.mockResolvedValue([]);
    mockWindowService.GetWindowBootstrap.mockResolvedValue(null);
    mockSessionService.RegisterWorkspaceRoot.mockResolvedValue(undefined);
    mockSessionService.UpdateUIState.mockImplementation(
      async (_sessionId: string, patch: UIStatePatch) =>
        DocumentUIState.createFrom(
          JSON.parse(
            JSON.stringify({
              activeLens: patch.activeLens ?? LensKind.LensDocument,
              sectionLenses: patch.sectionLenses ?? {},
              gridViews: patch.gridViews ?? {},
              kanbanHeadingLv: patch.kanbanHeadingLv ?? 0
            })
          )
        )
    );
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("bootstraps secondary window from ?windowId=win-2, skips GetStartupPaths, and applies initialLens locally", async () => {
    window.history.replaceState({}, "", "/?windowId=win-2");

    const bootstrap = new WindowBootstrapDTO({
      windowId: "win-2",
      canonicalPath: "/workspace/docs/table.md",
      initialLens: LensKind.LensDataGrid,
      workspaceRoot: "/workspace"
    });
    mockWindowService.GetWindowBootstrap.mockResolvedValue(bootstrap);
    mockWorkspaceService.OpenWorkspace.mockResolvedValue(
      new FileTreeNode({ name: "workspace", relPath: "", absPath: "/workspace", isDir: true, children: [] })
    );
    mockSessionService.OpenFile.mockResolvedValue(
      makeSessionDTO({
        sessionId: "sess-table",
        canonicalPath: "/workspace/docs/table.md",
        fileName: "table.md",
        subscriberCount: 2,
        uiState: new DocumentUIState({
          canonicalPath: "/workspace/docs/table.md",
          activeLens: LensKind.LensDocument
        })
      })
    );

    const { result } = renderHook(() => useSessionSync());

    await waitFor(() => {
      expect(result.current.tabs).toHaveLength(1);
    });

    expect(result.current.windowId).toBe("win-2");
    expect(mockWindowService.GetWindowBootstrap).toHaveBeenCalledWith("win-2");
    expect(mockWorkspaceService.GetStartupPaths).not.toHaveBeenCalled();
    expect(mockWorkspaceService.OpenWorkspace).toHaveBeenCalledWith("/workspace");
    expect(mockSessionService.OpenFile).toHaveBeenCalledWith("/workspace/docs/table.md", "win-2");
    expect(result.current.tabs[0].activeLens).toBe(LensKind.LensDataGrid);
  });

  it("preserves local activeLens on live sync and triggers syncHighlight only when revision advances", async () => {
    window.history.replaceState({}, "", "/?windowId=win-1");

    const initialDTO = makeSessionDTO({
      sessionId: "sess-sync",
      canonicalPath: "/workspace/shared.md",
      fileName: "shared.md",
      revision: 1,
      subscriberCount: 1,
      rawMarkdown: "# Shared\n\nRev 1\n",
      uiState: new DocumentUIState({
        canonicalPath: "/workspace/shared.md",
        activeLens: LensKind.LensDocument
      })
    });
    mockSessionService.OpenFile.mockResolvedValue(initialDTO);

    const { result } = renderHook(() => useSessionSync());

    await act(async () => {
      await result.current.openFilePath("/workspace/shared.md");
    });

    expect(result.current.tabs[0].activeLens).toBe(LensKind.LensDocument);
    expect(result.current.syncHighlight).toBeNull();

    // Subscriber count change via session:subscribers must NOT trigger syncHighlight.
    act(() => {
      emitWailsEvent("session:subscribers", {
        eventName: "session:subscribers",
        sessionId: "sess-sync",
        revision: 1,
        payload: makeSessionDTO({
          sessionId: "sess-sync",
          canonicalPath: "/workspace/shared.md",
          fileName: "shared.md",
          revision: 1,
          subscriberCount: 2,
          rawMarkdown: "# Shared\n\nRev 1\n",
          uiState: new DocumentUIState({
            canonicalPath: "/workspace/shared.md",
            activeLens: LensKind.LensDataGrid
          })
        })
      });
    });

    expect(result.current.tabs[0].dto.subscriberCount).toBe(2);
    expect(result.current.tabs[0].activeLens).toBe(LensKind.LensDocument);
    expect(result.current.syncHighlight).toBeNull();

    // Same-revision session:updated must also NOT trigger syncHighlight.
    act(() => {
      emitWailsEvent("session:updated", {
        eventName: "session:updated",
        sessionId: "sess-sync",
        revision: 1,
        payload: makeSessionDTO({
          sessionId: "sess-sync",
          canonicalPath: "/workspace/shared.md",
          fileName: "shared.md",
          revision: 1,
          subscriberCount: 2,
          rawMarkdown: "# Shared\n\nRev 1\n",
          uiState: new DocumentUIState({
            canonicalPath: "/workspace/shared.md",
            activeLens: LensKind.LensDataGrid
          })
        })
      });
    });

    expect(result.current.syncHighlight).toBeNull();

    // Content update from win-2 (datagrid) with bumped revision updates RAM content & triggers syncHighlight
    // without clobbering win-1's local activeLens ("wysiwyg").
    act(() => {
      emitWailsEvent("session:updated", {
        eventName: "session:updated",
        sessionId: "sess-sync",
        revision: 2,
        payload: makeSessionDTO({
          sessionId: "sess-sync",
          canonicalPath: "/workspace/shared.md",
          fileName: "shared.md",
          revision: 2,
          dirty: true,
          subscriberCount: 2,
          rawMarkdown: "# Shared\n\nEdited from Data Grid\n",
          uiState: new DocumentUIState({
            canonicalPath: "/workspace/shared.md",
            activeLens: LensKind.LensDataGrid
          })
        })
      });
    });

    expect(result.current.tabs[0].activeLens).toBe(LensKind.LensDocument);
    expect(result.current.tabs[0].dto.revision).toBe(2);
    expect(result.current.tabs[0].dto.rawMarkdown).toBe("# Shared\n\nEdited from Data Grid\n");
    expect(result.current.tabs[0].dto.subscriberCount).toBe(2);
    expect(result.current.syncHighlight).toMatchObject({
      sessionId: "sess-sync",
      highlight: { revision: 2 }
    });
  });

  it("ignores scoped app:open-paths and window:files-dropped targeted at a different windowId", async () => {
    window.history.replaceState({}, "", "/?windowId=win-1");

    const openDTO = makeSessionDTO({
      sessionId: "sess-current",
      canonicalPath: "/workspace/current.md",
      fileName: "current.md"
    });
    mockSessionService.OpenFile.mockResolvedValue(openDTO);
    mockWorkspaceService.ImportDroppedMedia.mockResolvedValue(["./assets/pic.png"]);

    const { result } = renderHook(() => useSessionSync());

    await act(async () => {
      await result.current.openFilePath("/workspace/current.md");
    });
    mockSessionService.OpenFile.mockClear();

    // Events targeted at another window must be ignored.
    act(() => {
      emitWailsEvent("app:open-paths", {
        paths: ["/workspace/other.md"],
        targetWindowId: "win-2"
      });
      emitWailsEvent("window:files-dropped", {
        paths: ["/tmp/pic.png", "/workspace/other2.md"],
        targetWindowId: "win-2"
      });
    });

    expect(mockSessionService.OpenFile).not.toHaveBeenCalled();
    expect(mockWorkspaceService.ImportDroppedMedia).not.toHaveBeenCalled();

    // Events targeted at current window must be handled.
    act(() => {
      emitWailsEvent("window:files-dropped", {
        paths: ["/tmp/pic.png"],
        targetWindowId: "win-1"
      });
    });

    await waitFor(() => {
      expect(mockWorkspaceService.ImportDroppedMedia).toHaveBeenCalledWith("sess-current", [
        "/tmp/pic.png"
      ]);
    });
  });

  it("G1: calls SessionService.RegisterWorkspaceRoot on file open inside workspace and on workspace open with existing tabs", async () => {
    window.history.replaceState({}, "", "/?windowId=win-main");

    mockWorkspaceService.OpenWorkspace.mockResolvedValue(
      new FileTreeNode({
        name: "repo",
        relPath: "",
        absPath: "/repo",
        isDir: true,
        children: []
      })
    );

    const existingDTO = makeSessionDTO({
      sessionId: "sess-pre",
      canonicalPath: "/repo/docs/pre.md",
      fileName: "pre.md"
    });
    const newDTO = makeSessionDTO({
      sessionId: "sess-post",
      canonicalPath: "/repo/docs/post.md",
      fileName: "post.md"
    });
    mockSessionService.OpenFile
      .mockResolvedValueOnce(existingDTO)
      .mockResolvedValueOnce(newDTO);

    const { result } = renderHook(() => useSessionSync());

    // 1. Open file before workspace is opened -> no workspaceRoot yet.
    await act(async () => {
      await result.current.openFilePath("/repo/docs/pre.md");
    });
    expect(mockSessionService.RegisterWorkspaceRoot).not.toHaveBeenCalled();

    // 2. Opening workspace registers workspaceRoot for existing open tabs inside root.
    await act(async () => {
      await result.current.openWorkspacePath("/repo");
    });
    expect(mockSessionService.RegisterWorkspaceRoot).toHaveBeenCalledWith("sess-pre", "/repo");

    // 3. Opening a new file while workspaceRoot is active registers workspaceRoot immediately.
    await act(async () => {
      await result.current.openFilePath("/repo/docs/post.md");
    });
    expect(mockSessionService.RegisterWorkspaceRoot).toHaveBeenCalledWith("sess-post", "/repo");
  });

  it("G3: restores uiState.activeLens, defaults to wysiwyg, falls back to raw on large files, and removes tab on session:closed", async () => {
    window.history.replaceState({}, "", "/?windowId=win-main");

    const gridDTO = makeSessionDTO({
      sessionId: "sess-grid",
      canonicalPath: "/workspace/grid.md",
      fileName: "grid.md",
      uiState: new DocumentUIState({
        canonicalPath: "/workspace/grid.md",
        activeLens: LensKind.LensDataGrid
      })
    });
    const defaultLensDTO = makeSessionDTO({
      sessionId: "sess-default",
      canonicalPath: "/workspace/default.md",
      fileName: "default.md",
      uiState: new DocumentUIState({
        canonicalPath: "/workspace/default.md",
        activeLens: LensKind.$zero
      })
    });
    const largeDTO = makeSessionDTO({
      sessionId: "sess-large",
      canonicalPath: "/workspace/large.md",
      fileName: "large.md",
      isLargeFile: true,
      uiState: new DocumentUIState({
        canonicalPath: "/workspace/large.md",
        activeLens: LensKind.LensDocument
      })
    });

    mockSessionService.OpenFile
      .mockResolvedValueOnce(gridDTO)
      .mockResolvedValueOnce(defaultLensDTO)
      .mockResolvedValueOnce(largeDTO);

    const { result } = renderHook(() => useSessionSync());

    await act(async () => {
      await result.current.openFilePath("/workspace/grid.md");
      await result.current.openFilePath("/workspace/default.md");
      await result.current.openFilePath("/workspace/large.md");
    });

    expect(result.current.tabs.find((t) => t.sessionId === "sess-grid")?.activeLens).toBe(
      LensKind.LensDataGrid
    );
    expect(result.current.tabs.find((t) => t.sessionId === "sess-default")?.activeLens).toBe(
      LensKind.LensDocument
    );
    expect(result.current.tabs.find((t) => t.sessionId === "sess-large")?.activeLens).toBe(
      LensKind.LensRaw
    );

    // session:closed removes matching tab cleanly.
    act(() => {
      emitWailsEvent("session:closed", {
        eventName: "session:closed",
        sessionId: "sess-grid",
        revision: 1,
        payload: gridDTO
      });
    });

    expect(result.current.tabs.some((t) => t.sessionId === "sess-grid")).toBe(false);
    expect(result.current.tabs).toHaveLength(2);
  });

  it("StatusBar shows subscriber count, sidecar pill, filter badge, and resets all sidecar view rules on × click", async () => {
    const uiState = new DocumentUIState({
      canonicalPath: "/workspace/table.md",
      activeLens: LensKind.LensDataGrid,
      kanbanHeadingLv: 2,
      sectionLenses: { "table#0": "datagrid", "table#1": "wysiwyg" },
      gridViews: {
        "table#0": new GridViewConfig({
          sort: [new GridSortRule({ column: "Name", direction: "asc" })],
          filters: [new GridFilterRule({ column: "Status", op: "equals", value: "Open" })],
          hiddenColumns: ["Notes"]
        }),
        "table#1": new GridViewConfig({
          hiddenColumns: ["Internal"]
        })
      }
    });

    const dto = makeSessionDTO({
      sessionId: "sess-status",
      canonicalPath: "/workspace/table.md",
      fileName: "table.md",
      subscriberCount: 2,
      uiState
    });

    const onReset = vi.fn();
    render(
      <StatusBar
        session={dto}
        activeLens={LensKind.LensDataGrid}
        onResetSidecarViewRules={onReset}
      />
    );

    expect(screen.getByTestId("status-sync-windows")).toHaveTextContent("2 cửa sổ đồng bộ");
    expect(screen.getByTestId("status-sidecar-pill")).toBeInTheDocument();
    expect(screen.getByTestId("sidecar-filter-badge")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Đặt lại quy tắc hiển thị Sidecar" }));
    expect(onReset).toHaveBeenCalledTimes(1);

    // Verify useSessionSync.resetSidecarViewRules constructs exact cleared GridViews & SectionLenses payload.
    mockSessionService.OpenFile.mockResolvedValue(dto);
    const { result } = renderHook(() => useSessionSync());

    await act(async () => {
      await result.current.openFilePath("/workspace/table.md");
    });

    await act(async () => {
      await result.current.resetSidecarViewRules("sess-status");
    });

    expect(mockSessionService.UpdateUIState).toHaveBeenCalledTimes(1);
    const [calledSessionId, patchArg] = mockSessionService.UpdateUIState.mock.calls[0];
    expect(calledSessionId).toBe("sess-status");
    expect(patchArg.kanbanHeadingLv).toBe(0);
    expect(patchArg.sectionLenses).toEqual({ "table#0": "", "table#1": "" });
    expect(Object.keys(patchArg.gridViews)).toEqual(["table#0", "table#1"]);
    expect(patchArg.gridViews["table#0"]).toEqual({});
    expect(patchArg.gridViews["table#1"]).toEqual({});
  });

  it("TabBar right-click context menu offers Split to New Window and Đóng tab", () => {
    const tabs: OpenTab[] = [
      {
        sessionId: "sess-tab-1",
        dto: makeSessionDTO({ sessionId: "sess-tab-1", fileName: "alpha.md" }),
        activeLens: LensKind.LensDocument
      }
    ];
    const onSelectTab = vi.fn();
    const onCloseTab = vi.fn();
    const onSplitTab = vi.fn();

    render(
      <TabBar
        tabs={tabs}
        activeSessionId="sess-tab-1"
        onSelectTab={onSelectTab}
        onCloseTab={onCloseTab}
        onSplitTab={onSplitTab}
      />
    );

    const tab = screen.getByRole("tab", { name: /alpha\.md/i });
    fireEvent.contextMenu(tab, { clientX: 120, clientY: 40 });

    const menu = screen.getByTestId("tab-context-menu");
    expect(menu).toBeInTheDocument();

    const splitItem = screen.getByRole("menuitem", { name: "Split to New Window" });
    const closeItem = screen.getByRole("menuitem", { name: "Đóng tab" });
    expect(splitItem).toBeInTheDocument();
    expect(closeItem).toBeInTheDocument();

    fireEvent.click(splitItem);
    expect(onSplitTab).toHaveBeenCalledWith("sess-tab-1");
    expect(screen.queryByTestId("tab-context-menu")).not.toBeInTheDocument();

    fireEvent.contextMenu(tab, { clientX: 120, clientY: 40 });
    fireEvent.click(screen.getByRole("menuitem", { name: "Đóng tab" }));
    expect(onCloseTab).toHaveBeenCalledWith("sess-tab-1");
  });

  it("AppShell capture-phase Ctrl+B does NOT toggle sidebar when focus is inside [data-block-editor]", async () => {
    window.innerWidth = 1280;

    render(<AppShell />);

    await waitFor(() => {
      expect(mockWorkspaceService.GetStartupPaths).toHaveBeenCalled();
    });

    const sidebarToggle = screen.getByRole("button", { name: "Ẩn/hiện Sidebar (Ctrl+B)" });
    expect(sidebarToggle).toHaveAttribute("aria-expanded", "true");

    // Mount a mock [data-block-editor] element inside the document and dispatch Ctrl+B from inside it.
    const blockEditor = document.createElement("div");
    blockEditor.setAttribute("data-block-editor", "true");
    const editableChild = document.createElement("div");
    editableChild.setAttribute("contenteditable", "true");
    editableChild.tabIndex = 0;
    blockEditor.appendChild(editableChild);
    document.body.appendChild(blockEditor);

    try {
      editableChild.focus();
      fireEvent.keyDown(editableChild, { key: "b", ctrlKey: true, bubbles: true });
      expect(sidebarToggle).toHaveAttribute("aria-expanded", "true");

      // Outside editable surfaces, Ctrl+B toggles sidebar normally.
      fireEvent.keyDown(document.body, { key: "b", ctrlKey: true, bubbles: true });
      expect(sidebarToggle).toHaveAttribute("aria-expanded", "false");
    } finally {
      document.body.removeChild(blockEditor);
    }
  });
});
