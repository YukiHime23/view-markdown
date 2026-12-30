import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import {
  SessionService,
  WindowService,
  WorkspaceService
} from "../../bindings/github.com/antigravity/mdui/internal/wailsapi/index.js";
import { SplitWindowRequest } from "../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import {
  ConflictAction,
  SessionViewDTO,
  type DiffPayload
} from "../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import {
  CardViewConfig,
  GridViewConfig,
  LensKind,
  UIStatePatch,
  type DocumentUIState,
  type RecentWorkspace
} from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import type { FileTreeNode } from "../../bindings/github.com/antigravity/mdui/internal/workspace/models.js";
import type { SurfaceHighlightState } from "./surfaceContracts.ts";
import {
  formatMarkdownImageLink,
  isImagePath,
  isMarkdownPath,
  isPathWithinRoot,
  normalizePathKey,
  type ConflictDiffModalState,
  type OpenTab,
  type ToastMessage
} from "./types.ts";

interface RawSessionEvent {
  eventName?: string;
  sessionId?: string;
  revision?: number;
  payload?: unknown;
}

interface RawPathsEvent {
  paths?: string[];
  targetWindowId?: string;
}

export interface SyncHighlightState {
  sessionId: string;
  highlight: NonNullable<SurfaceHighlightState>;
}

function unwrapEventData<T>(raw: unknown): T | null {
  if (raw == null) return null;
  if (Array.isArray(raw)) {
    return (raw[0] ?? null) as T | null;
  }
  return raw as T;
}

function makeWindowId(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return `win-${crypto.randomUUID()}`;
  }
  return `win-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}

function resolveInitialWindowIdentity(): { windowId: string; fromUrl: boolean } {
  if (typeof window !== "undefined" && typeof window.location?.search === "string") {
    const params = new URLSearchParams(window.location.search);
    const urlWindowId = params.get("windowId")?.trim();
    if (urlWindowId) {
      return { windowId: urlWindowId, fromUrl: true };
    }
  }
  return { windowId: makeWindowId(), fromUrl: false };
}

export interface UseSessionSyncOptions {
  onInsertMediaLinks?: (markdownText: string) => void;
}

export function useSessionSync(options: UseSessionSyncOptions = {}) {
  const initialWindowRef = useRef(resolveInitialWindowIdentity());
  const windowIdRef = useRef<string>(initialWindowRef.current.windowId);
  const onInsertMediaLinksRef = useRef(options.onInsertMediaLinks);
  onInsertMediaLinksRef.current = options.onInsertMediaLinks;

  const [tabs, setTabs] = useState<OpenTab[]>([]);
  const [activeSessionId, setActiveSessionId] = useState<string | null>(null);
  const [workspaceRoot, setWorkspaceRoot] = useState<string | null>(null);
  const [tree, setTree] = useState<FileTreeNode | null>(null);
  const [treeFilter, setTreeFilter] = useState<string>("");
  const [recentItems, setRecentItems] = useState<RecentWorkspace[]>([]);
  const [diffModal, setDiffModal] = useState<ConflictDiffModalState | null>(null);
  const [conflictBusy, setConflictBusy] = useState<boolean>(false);
  const [toast, setToast] = useState<ToastMessage | null>(null);
  const [syncHighlight, setSyncHighlight] = useState<SyncHighlightState | null>(null);

  const tabsRef = useRef<OpenTab[]>([]);
  tabsRef.current = tabs;

  const activeSessionIdRef = useRef<string | null>(null);
  activeSessionIdRef.current = activeSessionId;

  const workspaceRootRef = useRef<string | null>(null);
  workspaceRootRef.current = workspaceRoot;

  const treeFilterRef = useRef<string>("");
  treeFilterRef.current = treeFilter;

  const lastSyncedRevisionRef = useRef<Map<string, number>>(new Map());
  const syncFlashTimerRef = useRef<number | null>(null);
  const toastTimerRef = useRef<number | null>(null);

  const showToast = useCallback((text: string, kind: "info" | "error" = "info") => {
    if (toastTimerRef.current !== null) {
      window.clearTimeout(toastTimerRef.current);
    }
    setToast({ id: Date.now(), text, kind });
    toastTimerRef.current = window.setTimeout(() => {
      setToast(null);
      toastTimerRef.current = null;
    }, 3600);
  }, []);

  const triggerSyncFlash = useCallback((sessionId: string, revision: number) => {
    if (syncFlashTimerRef.current !== null) {
      window.clearTimeout(syncFlashTimerRef.current);
    }
    setSyncHighlight({
      sessionId,
      highlight: {
        revision,
        blockId: null,
        atMs: Date.now()
      }
    });
    syncFlashTimerRef.current = window.setTimeout(() => {
      setSyncHighlight((curr) =>
        curr && curr.sessionId === sessionId && curr.highlight.revision === revision
          ? null
          : curr
      );
      syncFlashTimerRef.current = null;
    }, 450);
  }, []);

  const refreshRecent = useCallback(async () => {
    try {
      const items = await WorkspaceService.ListRecent(12);
      setRecentItems(items ?? []);
    } catch {
      // Ignore if store unavailable in isolated contexts.
    }
  }, []);

  const registerRootIfContained = useCallback(
    (sessionId: string, canonicalPath: string, rootDir: string | null) => {
      if (!rootDir || !canonicalPath) return;
      if (!isPathWithinRoot(canonicalPath, rootDir)) return;
      void SessionService.RegisterWorkspaceRoot(sessionId, rootDir).catch(() => {
        // Ignore if session closed concurrently or outside Wails runtime.
      });
    },
    []
  );

  const upsertSessionDTO = useCallback(
    (
      dto: SessionViewDTO,
      focusTab: boolean,
      upsertOpts?: { overrideLens?: LensKind; fromLiveSyncEvent?: boolean }
    ) => {
      const existing = tabsRef.current.find(
        (t) =>
          t.sessionId === dto.sessionId ||
          normalizePathKey(t.dto.canonicalPath) === normalizePathKey(dto.canonicalPath)
      );

      const prevTrackedRev =
        lastSyncedRevisionRef.current.get(dto.sessionId) ?? existing?.dto.revision;
      lastSyncedRevisionRef.current.set(dto.sessionId, dto.revision);

      if (
        upsertOpts?.fromLiveSyncEvent &&
        prevTrackedRev !== undefined &&
        dto.revision > prevTrackedRev
      ) {
        triggerSyncFlash(dto.sessionId, dto.revision);
      }

      let largeFallbackShown = false;
      const requestedLens = upsertOpts?.overrideLens ?? dto.uiState?.activeLens;
      let initialLens: LensKind = requestedLens || LensKind.LensDocument;

      if (!existing && dto.isLargeFile && initialLens !== LensKind.LensRaw) {
        initialLens = LensKind.LensRaw;
        largeFallbackShown = true;
      }

      setTabs((prev) => {
        const idx = prev.findIndex(
          (t) =>
            t.sessionId === dto.sessionId ||
            normalizePathKey(t.dto.canonicalPath) === normalizePathKey(dto.canonicalPath)
        );
        if (idx >= 0) {
          const next = [...prev];
          next[idx] = {
            ...next[idx],
            sessionId: dto.sessionId,
            dto,
            activeLens: upsertOpts?.overrideLens || next[idx].activeLens
          };
          return next;
        }
        return [
          ...prev,
          {
            sessionId: dto.sessionId,
            dto,
            activeLens: initialLens
          }
        ];
      });

      if (largeFallbackShown) {
        showToast(
          `${dto.fileName} vượt ngưỡng 5 MiB — đã tự động mở bằng Raw Markdown để bảo vệ bộ nhớ (EC-10).`,
          "info"
        );
      }

      if (focusTab) {
        setActiveSessionId(dto.sessionId);
      }
    },
    [showToast, triggerSyncFlash]
  );

  const openFilePath = useCallback(
    async (filePath: string, openOpts?: { overrideLens?: LensKind }) => {
      try {
        const dto = await SessionService.OpenFile(filePath, windowIdRef.current);
        if (!dto) {
          showToast(`Không thể mở file: ${filePath}`, "error");
          return null;
        }
        registerRootIfContained(dto.sessionId, dto.canonicalPath, workspaceRootRef.current);
        upsertSessionDTO(dto, true, { overrideLens: openOpts?.overrideLens });
        void refreshRecent();
        return dto;
      } catch (err) {
        showToast(
          `Lỗi mở file: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
        return null;
      }
    },
    [refreshRecent, registerRootIfContained, showToast, upsertSessionDTO]
  );

  const openWorkspacePath = useCallback(
    async (dirPath: string) => {
      try {
        const rootNode = await WorkspaceService.OpenWorkspace(dirPath);
        if (!rootNode) return;
        const resolvedRoot = rootNode.absPath || dirPath;
        workspaceRootRef.current = resolvedRoot;
        setWorkspaceRoot(resolvedRoot);
        setTree(rootNode);
        setTreeFilter("");
        for (const tab of tabsRef.current) {
          registerRootIfContained(tab.sessionId, tab.dto.canonicalPath, resolvedRoot);
        }
        void refreshRecent();
      } catch (err) {
        showToast(
          `Lỗi mở thư mục: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
      }
    },
    [refreshRecent, registerRootIfContained, showToast]
  );

  const refreshTree = useCallback(
    async (overrideFilter?: string) => {
      const root = workspaceRootRef.current;
      if (!root) return;
      const filterToUse = overrideFilter !== undefined ? overrideFilter : treeFilterRef.current;
      try {
        const nextTree = await WorkspaceService.GetTree(root, filterToUse);
        setTree(nextTree);
      } catch (err) {
        showToast(
          `Lỗi tải cây thư mục: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
      }
    },
    [showToast]
  );

  const handleFilterChange = useCallback(
    (nextFilter: string) => {
      setTreeFilter(nextFilter);
      void refreshTree(nextFilter);
    },
    [refreshTree]
  );

  const pickAndOpenFile = useCallback(async () => {
    try {
      const selected = await WorkspaceService.PickMarkdownFile();
      if (selected) {
        await openFilePath(selected);
      }
    } catch (err) {
      showToast(
        `Không thể mở hộp thoại chọn file: ${err instanceof Error ? err.message : String(err)}`,
        "error"
      );
    }
  }, [openFilePath, showToast]);

  const pickAndOpenWorkspace = useCallback(async () => {
    try {
      const selected = await WorkspaceService.PickWorkspaceFolder();
      if (selected) {
        await openWorkspacePath(selected);
      }
    } catch (err) {
      showToast(
        `Không thể mở hộp thoại chọn thư mục: ${err instanceof Error ? err.message : String(err)}`,
        "error"
      );
    }
  }, [openWorkspacePath, showToast]);

  const createFileInWorkspace = useCallback(
    async (relPath: string) => {
      const root = workspaceRootRef.current;
      if (!root) return;
      try {
        const createdAbs = await WorkspaceService.CreateFile(root, relPath);
        await refreshTree();
        if (createdAbs) {
          await openFilePath(createdAbs);
        }
      } catch (err) {
        showToast(
          `Lỗi tạo file: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
      }
    },
    [openFilePath, refreshTree, showToast]
  );

  const renameFileInWorkspace = useCallback(
    async (oldRelPath: string, newRelPath: string) => {
      const root = workspaceRootRef.current;
      if (!root) return;
      try {
        const newAbs = await WorkspaceService.RenameFile(root, oldRelPath, newRelPath);
        await refreshTree();
        if (newAbs) {
          showToast(`Đã đổi tên thành ${newRelPath}`);
        }
      } catch (err) {
        showToast(
          `Lỗi đổi tên file: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
      }
    },
    [refreshTree, showToast]
  );

  const deleteFileInWorkspace = useCallback(
    async (relPath: string) => {
      const root = workspaceRootRef.current;
      if (!root) return;
      try {
        await WorkspaceService.DeleteFile(root, relPath);
        await refreshTree();
        showToast(`Đã chuyển ${relPath} vào Thùng rác`);
      } catch (err) {
        showToast(
          `Lỗi xóa file: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
      }
    },
    [refreshTree, showToast]
  );

  const commitRawMarkdown = useCallback(
    async (sessionId: string, baseRev: number, rawMarkdown: string): Promise<number | undefined> => {
      try {
        const updated = await SessionService.ReplaceRawMarkdown(
          sessionId,
          baseRev,
          rawMarkdown
        );
        if (!updated) {
          showToast("Lỗi đồng bộ nội dung: phiên trả về rỗng", "error");
          throw new Error("empty session response");
        }
        upsertSessionDTO(updated, false);
        return updated.revision;
      } catch (err) {
        const msg = err instanceof Error ? err.message : String(err);
        if (msg.includes("revision mismatch")) {
          showToast("Phiên vừa thay đổi từ nguồn khác, đang đồng bộ lại…", "error");
        } else if (msg !== "empty session response") {
          showToast(`Lỗi đồng bộ nội dung: ${msg}`, "error");
        }
        throw err;
      }
    },
    [showToast, upsertSessionDTO]
  );

  const saveSession = useCallback(
    async (sessionId: string) => {
      try {
        const receipt = await SessionService.Save(sessionId);
        if (receipt) {
          setTabs((prev) =>
            prev.map((tab) =>
              tab.sessionId === sessionId
                ? {
                    ...tab,
                    dto: new SessionViewDTO({
                      ...tab.dto,
                      dirty: false,
                      orphaned: false,
                      revision: receipt.revision
                    })
                  }
                : tab
            )
          );
          showToast(`Đã lưu ${receipt.canonicalPath.split(/[\\/]/).pop() ?? "file"}`);
        }
      } catch (err) {
        showToast(
          `Lỗi lưu file: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
      }
    },
    [showToast]
  );

  const toggleAutoSave = useCallback(
    async (sessionId: string, enabled: boolean) => {
      try {
        await SessionService.SetAutoSave(sessionId, enabled);
        setTabs((prev) =>
          prev.map((tab) =>
            tab.sessionId === sessionId
              ? {
                  ...tab,
                  dto: new SessionViewDTO({
                    ...tab.dto,
                    autoSaveEnabled: enabled
                  })
                }
              : tab
          )
        );
      } catch (err) {
        showToast(
          `Lỗi chuyển Auto-save: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
      }
    },
    [showToast]
  );

  const selectLens = useCallback(
    async (sessionId: string, lens: LensKind) => {
      setTabs((prev) =>
        prev.map((tab) =>
          tab.sessionId === sessionId ? { ...tab, activeLens: lens } : tab
        )
      );
      try {
        const updatedUI = await SessionService.UpdateUIState(
          sessionId,
          new UIStatePatch({ activeLens: lens })
        );
        if (updatedUI) {
          setTabs((prev) =>
            prev.map((tab) =>
              tab.sessionId === sessionId
                ? {
                    ...tab,
                    dto: new SessionViewDTO({
                      ...tab.dto,
                      uiState: updatedUI
                    })
                  }
                : tab
            )
          );
        }
      } catch {
        // Sidecar update errors must not block switching views locally.
      }
    },
    []
  );

  const resetSidecarViewRules = useCallback(
    async (sessionId: string) => {
      const target = tabsRef.current.find((t) => t.sessionId === sessionId);
      if (!target) return;

      const gridViews: Record<string, GridViewConfig> = {};
      for (const tableAnchor of Object.keys(target.dto.uiState?.gridViews ?? {})) {
        gridViews[tableAnchor] = new GridViewConfig({});
      }

      const cardViews: Record<string, CardViewConfig> = {};
      for (const sourceKey of Object.keys(target.dto.uiState?.cardViews ?? {})) {
        cardViews[sourceKey] = new CardViewConfig({
          searchQuery: "",
          attributeFilters: {}
        });
      }

      const sectionLenses: Record<string, string> = {};
      for (const k of Object.keys(target.dto.uiState?.sectionLenses ?? {})) {
        sectionLenses[k] = "";
      }

      try {
        const updatedUI = await SessionService.UpdateUIState(
          sessionId,
          new UIStatePatch({
            gridViews,
            cardViews,
            sectionLenses,
            kanbanHeadingLv: 0
          })
        );
        if (updatedUI) {
          setTabs((prev) =>
            prev.map((tab) =>
              tab.sessionId === sessionId
                ? {
                    ...tab,
                    dto: new SessionViewDTO({
                      ...tab.dto,
                      uiState: updatedUI
                    })
                  }
                : tab
            )
          );
          showToast("Đã đặt lại quy tắc hiển thị Sidecar");
        }
      } catch (err) {
        showToast(
          `Lỗi đặt lại Sidecar view: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
      }
    },
    [showToast]
  );

  const splitTabToNewWindow = useCallback(
    async (sessionId: string): Promise<string | null> => {
      const target = tabsRef.current.find((t) => t.sessionId === sessionId);
      if (!target) return null;
      try {
        const newWinId = await WindowService.OpenSplitWindow(
          new SplitWindowRequest({
            canonicalPath: target.dto.canonicalPath,
            initialLens: target.activeLens,
            workspaceRoot: workspaceRootRef.current ?? ""
          })
        );
        return newWinId || null;
      } catch (err) {
        showToast(
          `Không thể mở cửa sổ tách (Split Window): ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
        return null;
      }
    },
    [showToast]
  );

  const resolveConflict = useCallback(
    async (sessionId: string, action: ConflictAction) => {
      setConflictBusy(true);
      try {
        const [updatedDto, diffPayload] = await SessionService.ResolveExternalConflict(
          sessionId,
          action
        );
        if (updatedDto) {
          upsertSessionDTO(updatedDto, false);
        }
        if (action === ConflictAction.ConflictInspectDiff && diffPayload) {
          const targetTab = tabsRef.current.find((t) => t.sessionId === sessionId);
          setDiffModal({
            sessionId,
            fileName: updatedDto?.fileName ?? targetTab?.dto.fileName ?? "file.md",
            diff: diffPayload
          });
        } else {
          setDiffModal((prev) => (prev?.sessionId === sessionId ? null : prev));
          if (action === ConflictAction.ConflictReloadFromDisk) {
            showToast("Đã nạp lại nội dung mới nhất từ đĩa");
          } else if (action === ConflictAction.ConflictOverwriteDisk) {
            showToast("Đã ghi đè bản nháp RAM lên đĩa");
          }
        }
      } catch (err) {
        showToast(
          `Lỗi xử lý xung đột: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
      } finally {
        setConflictBusy(false);
      }
    },
    [showToast, upsertSessionDTO]
  );

  const undoSession = useCallback(
    async (sessionId: string) => {
      try {
        const dto = await SessionService.Undo(sessionId);
        if (dto) upsertSessionDTO(dto, false);
      } catch {
        // Nothing to undo or conflict active.
      }
    },
    [upsertSessionDTO]
  );

  const redoSession = useCallback(
    async (sessionId: string) => {
      try {
        const dto = await SessionService.Redo(sessionId);
        if (dto) upsertSessionDTO(dto, false);
      } catch {
        // Nothing to redo or conflict active.
      }
    },
    [upsertSessionDTO]
  );

  const removeTabLocally = useCallback((sessionId: string) => {
    lastSyncedRevisionRef.current.delete(sessionId);
    setTabs((prev) => {
      const idx = prev.findIndex((t) => t.sessionId === sessionId);
      if (idx < 0) return prev;
      const next = prev.filter((t) => t.sessionId !== sessionId);
      setActiveSessionId((currActive) => {
        if (currActive !== sessionId) return currActive;
        if (next.length === 0) return null;
        const fallbackIdx = Math.min(idx, next.length - 1);
        return next[fallbackIdx].sessionId;
      });
      return next;
    });
    setDiffModal((prev) => (prev?.sessionId === sessionId ? null : prev));
  }, []);

  const closeTab = useCallback(
    async (sessionId: string) => {
      try {
        await SessionService.CloseTab(sessionId, windowIdRef.current);
      } catch {
        // Ignore if session already closed on backend.
      }
      removeTabLocally(sessionId);
    },
    [removeTabLocally]
  );

  const handleOpenIncomingPaths = useCallback(
    async (paths: string[], isDrop: boolean) => {
      if (!paths || paths.length === 0) return;

      const mdPaths: string[] = [];
      const imgPaths: string[] = [];
      const otherPaths: string[] = [];

      for (const p of paths) {
        if (isMarkdownPath(p)) {
          mdPaths.push(p);
        } else if (isImagePath(p)) {
          imgPaths.push(p);
        } else {
          otherPaths.push(p);
        }
      }

      for (const mdPath of mdPaths) {
        await openFilePath(mdPath);
      }

      for (const other of otherPaths) {
        await openWorkspacePath(other);
      }

      if (isDrop && imgPaths.length > 0) {
        const targetSessionId = activeSessionIdRef.current;
        if (!targetSessionId) {
          showToast(
            "Hãy mở và chọn một file .md trước khi kéo-thả ảnh vào tài liệu.",
            "error"
          );
          return;
        }
        try {
          const importedRelPaths = await WorkspaceService.ImportDroppedMedia(
            targetSessionId,
            imgPaths
          );
          if (importedRelPaths && importedRelPaths.length > 0) {
            const links = importedRelPaths
              .map((rel) => formatMarkdownImageLink(rel))
              .join("\n");
            onInsertMediaLinksRef.current?.(links);
            showToast(`Đã chèn ${importedRelPaths.length} ảnh vào ./assets/`);
          }
        } catch (err) {
          showToast(
            `Lỗi nhập ảnh kéo-thả: ${err instanceof Error ? err.message : String(err)}`,
            "error"
          );
        }
      }
    },
    [openFilePath, openWorkspacePath, showToast]
  );

  // Subscribe to Wails v3 runtime events & bootstrap primary/secondary window on mount.
  useEffect(() => {
    let disposed = false;

    const handleSessionEvent = (eventName: string) => (ev: { data?: unknown }) => {
      const parsed = unwrapEventData<RawSessionEvent>(ev?.data);
      if (!parsed || !parsed.payload) return;
      const dto = SessionViewDTO.createFrom(parsed.payload);
      if (!dto.sessionId) return;

      const existing = tabsRef.current.some(
        (t) => t.sessionId === dto.sessionId
      );
      if (!existing) return;

      const isSyncContentEvent =
        eventName === "session:updated" || eventName === "session:reloaded";
      upsertSessionDTO(dto, false, { fromLiveSyncEvent: isSyncContentEvent });

      if (eventName === "session:reloaded") {
        showToast(`${dto.fileName} đã được nạp lại từ đĩa`);
      } else if (eventName === "session:orphaned") {
        showToast(`${dto.fileName} đã bị xóa hoặc di chuyển ngoài đĩa`, "error");
      }
    };

    const handleSessionClosed = (ev: { data?: unknown }) => {
      const parsed = unwrapEventData<RawSessionEvent>(ev?.data);
      if (!parsed) return;
      const payloadDto = parsed.payload ? SessionViewDTO.createFrom(parsed.payload) : null;
      const closedId = parsed.sessionId || payloadDto?.sessionId;
      if (!closedId) return;

      const existingTab = tabsRef.current.find((t) => t.sessionId === closedId);
      if (!existingTab) return;

      removeTabLocally(closedId);
      showToast(`${payloadDto?.fileName || existingTab.dto.fileName} đã bị xóa khỏi workspace`);
    };

    const unsubs: Array<() => void> = [];
    try {
      unsubs.push(Events.On("session:updated", handleSessionEvent("session:updated")));
      unsubs.push(Events.On("session:subscribers", handleSessionEvent("session:subscribers")));
      unsubs.push(Events.On("session:saved", handleSessionEvent("session:saved")));
      unsubs.push(Events.On("session:reloaded", handleSessionEvent("session:reloaded")));
      unsubs.push(Events.On("session:conflict", handleSessionEvent("session:conflict")));
      unsubs.push(Events.On("session:orphaned", handleSessionEvent("session:orphaned")));
      unsubs.push(Events.On("session:closed", handleSessionClosed));

      unsubs.push(
        Events.On("app:open-paths", (ev: { data?: unknown }) => {
          const parsed = unwrapEventData<RawPathsEvent>(ev?.data);
          if (!parsed?.paths?.length) return;
          if (parsed.targetWindowId && parsed.targetWindowId !== windowIdRef.current) {
            return;
          }
          void handleOpenIncomingPaths(parsed.paths, false);
        })
      );

      unsubs.push(
        Events.On("window:files-dropped", (ev: { data?: unknown }) => {
          const parsed = unwrapEventData<RawPathsEvent>(ev?.data);
          if (!parsed?.paths?.length) return;
          if (parsed.targetWindowId && parsed.targetWindowId !== windowIdRef.current) {
            return;
          }
          void handleOpenIncomingPaths(parsed.paths, true);
        })
      );
    } catch {
      // Ignore if Wails runtime is absent in standalone browser/unit-test mode.
    }

    // Bootstrap primary vs secondary window
    void (async () => {
      await refreshRecent();
      if (disposed) return;

      const { windowId, fromUrl } = initialWindowRef.current;
      if (fromUrl && windowId !== "win-main") {
        try {
          const bootstrap = await WindowService.GetWindowBootstrap(windowId);
          if (disposed || !bootstrap) return;
          if (bootstrap.workspaceRoot) {
            await openWorkspacePath(bootstrap.workspaceRoot);
          }
          if (disposed) return;
          if (bootstrap.canonicalPath) {
            await openFilePath(bootstrap.canonicalPath, {
              overrideLens: bootstrap.initialLens || LensKind.LensDocument
            });
          }
        } catch {
          // Ignore outside Wails host.
        }
        return;
      }

      try {
        const startup = await WorkspaceService.GetStartupPaths();
        if (disposed) return;
        if (startup && startup.length > 0) {
          await handleOpenIncomingPaths(startup, false);
        }
      } catch {
        // Ignore outside Wails host.
      }
    })();

    return () => {
      disposed = true;
      for (const unsub of unsubs) {
        try {
          unsub();
        } catch {
          // Ignore unsubscribe errors.
        }
      }
    };
  }, [
    handleOpenIncomingPaths,
    openFilePath,
    openWorkspacePath,
    refreshRecent,
    removeTabLocally,
    showToast,
    upsertSessionDTO
  ]);

  const applyExternalDTO = useCallback(
    (dto: SessionViewDTO) => {
      upsertSessionDTO(dto, false);
    },
    [upsertSessionDTO]
  );

  const applyExternalUIState = useCallback(
    (sessionId: string, uiState: DocumentUIState) => {
      setTabs((prev) =>
        prev.map((tab) =>
          tab.sessionId === sessionId
            ? {
                ...tab,
                dto: new SessionViewDTO({
                  ...tab.dto,
                  uiState
                })
              }
            : tab
        )
      );
    },
    []
  );

  const activeTab = tabs.find((t) => t.sessionId === activeSessionId) ?? null;

  return {
    windowId: windowIdRef.current,
    tabs,
    activeTab,
    activeSessionId,
    setActiveSessionId,
    workspaceRoot,
    tree,
    treeFilter,
    recentItems,
    diffModal,
    setDiffModal,
    conflictBusy,
    toast,
    syncHighlight,
    dismissToast: () => setToast(null),
    applyExternalDTO,
    applyExternalUIState,
    openFilePath,
    openWorkspacePath,
    refreshTree,
    handleFilterChange,
    pickAndOpenFile,
    pickAndOpenWorkspace,
    createFileInWorkspace,
    renameFileInWorkspace,
    deleteFileInWorkspace,
    commitRawMarkdown,
    saveSession,
    toggleAutoSave,
    selectLens,
    resetSidecarViewRules,
    splitTabToNewWindow,
    resolveConflict,
    undoSession,
    redoSession,
    closeTab
  };
}

export type { DiffPayload };
