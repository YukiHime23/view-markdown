import React, { useCallback, useEffect, useRef, useState } from "react";
import type { BlockID } from "../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import {
  GridViewConfig,
  LensKind,
  UIStatePatch
} from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import {
  SessionService,
  WorkspaceService
} from "../../bindings/github.com/antigravity/mdui/internal/wailsapi/index.js";
import {
  FrontmatterPatchRequest,
  TablePatchRequest
} from "../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import { DocumentEditor } from "../editor/DocumentEditor.tsx";
import { DataGridLens } from "../lenses/datagrid/DataGridLens.tsx";
import { DataGridSurface } from "../lenses/datagrid/DataGridSurface.tsx";
import { PropertiesPanel } from "../lenses/properties/PropertiesPanel.tsx";
import { RawMarkdownEditor } from "../raw/RawMarkdownEditor.tsx";
import { ConflictBanner, OrphanedBanner } from "./ConflictBanner.tsx";
import { DiffModal } from "./DiffModal.tsx";
import { EmptyLensPlaceholder } from "./EmptyLensPlaceholder.tsx";
import { Sidebar } from "./Sidebar.tsx";
import { StatusBar } from "./StatusBar.tsx";
import type {
  ActiveSurfaceHandle,
  SurfaceHighlightState
} from "./surfaceContracts.ts";
import { TabBar } from "./TabBar.tsx";
import {
  applyThemeToDocument,
  loadThemePreference,
  saveThemePreference
} from "./theme.ts";
import type { ThemePreference, ToastMessage } from "./types.ts";
import { useSessionSync } from "./useSessionSync.ts";
import { ViewSwitcher } from "./ViewSwitcher.tsx";

interface ConfirmDialogState {
  title: string;
  message: string;
  confirmLabel: string;
  danger?: boolean;
  onConfirm: () => Promise<void> | void;
}

export const AppShell: React.FC = () => {
  const activeSurfaceRef = useRef<ActiveSurfaceHandle | null>(null);
  const [sidebarVisible, setSidebarVisible] = useState<boolean>(() =>
    typeof window !== "undefined" ? window.innerWidth >= 900 : true
  );
  const [isNarrow, setIsNarrow] = useState<boolean>(() =>
    typeof window !== "undefined" ? window.innerWidth < 900 : false
  );
  const [themePref, setThemePref] = useState<ThemePreference>(() =>
    loadThemePreference()
  );
  const [confirmDialog, setConfirmDialog] = useState<ConfirmDialogState | null>(null);
  const [localToast, setLocalToast] = useState<ToastMessage | null>(null);
  const localToastTimerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (localToastTimerRef.current !== null) {
        window.clearTimeout(localToastTimerRef.current);
      }
    };
  }, []);

  const showLocalToast = useCallback((text: string, kind: "info" | "error" = "error") => {
    if (localToastTimerRef.current !== null) {
      window.clearTimeout(localToastTimerRef.current);
    }
    setLocalToast({ id: Date.now(), text, kind });
    localToastTimerRef.current = window.setTimeout(() => {
      setLocalToast(null);
      localToastTimerRef.current = null;
    }, 3600);
  }, []);

  const handleInsertMediaLinks = useCallback((markdownText: string) => {
    activeSurfaceRef.current?.insertTextAtCursor?.(markdownText);
  }, []);

  const sync = useSessionSync({
    onInsertMediaLinks: handleInsertMediaLinks
  });

  const handleReplaceBlockMarkdown = useCallback(
    async (
      sessionId: string,
      baseRev: number,
      blockId: BlockID,
      rawMarkdown: string
    ) => {
      try {
        const updated = await SessionService.ReplaceBlockMarkdown(
          sessionId,
          baseRev,
          blockId,
          rawMarkdown
        );
        if (updated) {
          sync.applyExternalDTO(updated);
        }
        return updated;
      } catch (err) {
        showLocalToast(
          `Lỗi cập nhật khối: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
        throw err;
      }
    },
    [showLocalToast, sync]
  );

  const handleToggleTask = useCallback(
    async (
      sessionId: string,
      baseRev: number,
      taskBlockId: BlockID,
      checked: boolean
    ) => {
      try {
        const updated = await SessionService.ToggleTask(
          sessionId,
          baseRev,
          taskBlockId,
          checked
        );
        if (updated) {
          sync.applyExternalDTO(updated);
        }
        return updated;
      } catch (err) {
        showLocalToast(
          `Lỗi cập nhật công việc: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
        return null;
      }
    },
    [showLocalToast, sync]
  );

  const handleChangeAlertType = useCallback(
    async (
      sessionId: string,
      baseRev: number,
      blockId: BlockID,
      alertType: string
    ) => {
      try {
        const updated = await SessionService.ChangeAlertType(
          sessionId,
          baseRev,
          blockId,
          alertType
        );
        if (updated) {
          sync.applyExternalDTO(updated);
        }
        return updated;
      } catch (err) {
        showLocalToast(
          `Lỗi đổi loại Alert: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
        return null;
      }
    },
    [showLocalToast, sync]
  );

  const handleAppendTemplate = useCallback(
    async (sessionId: string, baseRev: number, snippetMarkdown: string) => {
      try {
        const updated = await SessionService.AppendTemplate(
          sessionId,
          baseRev,
          snippetMarkdown
        );
        if (updated) {
          sync.applyExternalDTO(updated);
        }
        return updated;
      } catch (err) {
        showLocalToast(
          `Lỗi chèn nội dung: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
        return null;
      }
    },
    [showLocalToast, sync]
  );

  const handlePatchFrontmatter = useCallback(
    async (
      sessionId: string,
      baseRev: number,
      req: FrontmatterPatchRequest
    ) => {
      try {
        const updated = await SessionService.PatchFrontmatter(
          sessionId,
          baseRev,
          FrontmatterPatchRequest.createFrom(req)
        );
        if (updated) {
          sync.applyExternalDTO(updated);
        }
        return updated;
      } catch (err) {
        showLocalToast(
          `Lỗi cập nhật Frontmatter: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
        throw err;
      }
    },
    [showLocalToast, sync]
  );

  const handlePatchTable = useCallback(
    async (sessionId: string, baseRev: number, req: TablePatchRequest) => {
      try {
        const updated = await SessionService.PatchTable(
          sessionId,
          baseRev,
          TablePatchRequest.createFrom(req)
        );
        if (updated) {
          sync.applyExternalDTO(updated);
        }
        return updated;
      } catch (err) {
        showLocalToast(
          `Lỗi cập nhật bảng: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
        return null;
      }
    },
    [showLocalToast, sync]
  );

  const handleUpdateUIState = useCallback(
    async (sessionId: string, patch: UIStatePatch) => {
      try {
        const updatedUI = await SessionService.UpdateUIState(
          sessionId,
          UIStatePatch.createFrom(patch)
        );
        if (updatedUI) {
          sync.applyExternalUIState(sessionId, updatedUI);
        }
        return updatedUI;
      } catch (err) {
        showLocalToast(
          `Lỗi cập nhật Sidecar UI: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
        return null;
      }
    },
    [showLocalToast, sync]
  );

  const handleUpdateGridView = useCallback(
    async (sessionId: string, tableKey: string, config: GridViewConfig) => {
      return handleUpdateUIState(
        sessionId,
        new UIStatePatch({
          gridViews: {
            [tableKey]: GridViewConfig.createFrom(config)
          }
        })
      );
    },
    [handleUpdateUIState]
  );

  const handlePasteClipboardImage = useCallback(
    async (sessionId: string, base64Data: string, mimeType: string) => {
      try {
        return await WorkspaceService.PasteClipboardImage(
          sessionId,
          base64Data,
          mimeType
        );
      } catch (err) {
        showLocalToast(
          `Lỗi dán ảnh từ Clipboard: ${err instanceof Error ? err.message : String(err)}`,
          "error"
        );
        throw err;
      }
    },
    [showLocalToast]
  );

  // Apply & persist theme preference, and react to OS theme changes when "system".
  useEffect(() => {
    applyThemeToDocument(themePref);
    saveThemePreference(themePref);

    if (
      themePref !== "system" ||
      typeof window === "undefined" ||
      typeof window.matchMedia !== "function"
    ) {
      return;
    }
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const listener = () => {
      applyThemeToDocument("system");
    };
    mq.addEventListener("change", listener);
    return () => mq.removeEventListener("change", listener);
  }, [themePref]);

  // Responsive narrow-window watcher (< 900px).
  useEffect(() => {
    const onResize = () => {
      setIsNarrow(window.innerWidth < 900);
    };
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);

  const flushActiveSurface = useCallback(async () => {
    if (activeSurfaceRef.current) {
      await activeSurfaceRef.current.flush();
    }
  }, []);

  const handleSaveActive = useCallback(async () => {
    const tab = sync.activeTab;
    if (!tab) return;
    try {
      await flushActiveSurface();
    } catch {
      return;
    }
    await sync.saveSession(tab.sessionId);
  }, [flushActiveSurface, sync]);

  const handleUndoActive = useCallback(async () => {
    const tab = sync.activeTab;
    if (!tab) return;
    try {
      await flushActiveSurface();
    } catch {
      return;
    }
    await sync.undoSession(tab.sessionId);
  }, [flushActiveSurface, sync]);

  const handleRedoActive = useCallback(async () => {
    const tab = sync.activeTab;
    if (!tab) return;
    try {
      await flushActiveSurface();
    } catch {
      return;
    }
    await sync.redoSession(tab.sessionId);
  }, [flushActiveSurface, sync]);

  const handleSelectTab = useCallback(
    async (nextSessionId: string) => {
      if (nextSessionId === sync.activeSessionId) return;
      try {
        await flushActiveSurface();
      } catch {
        // Error toast already surfaced; allow tab switch without trapping user.
      }
      sync.setActiveSessionId(nextSessionId);
    },
    [flushActiveSurface, sync]
  );

  const handleSelectLens = useCallback(
    async (lens: LensKind) => {
      const tab = sync.activeTab;
      if (!tab) return;
      try {
        await flushActiveSurface();
      } catch {
        // Error toast already surfaced; allow view switch without trapping user.
      }
      await sync.selectLens(tab.sessionId, lens);
    },
    [flushActiveSurface, sync]
  );

  const handleSplitWindow = useCallback(
    async (sessionId: string) => {
      if (sessionId === sync.activeSessionId) {
        try {
          await flushActiveSurface();
        } catch {
          // Allow split window even if pending edit flush encountered an error.
        }
      }
      await sync.splitTabToNewWindow(sessionId);
    },
    [flushActiveSurface, sync]
  );

  const handleRequestCloseTab = useCallback(
    async (sessionId: string) => {
      const target = sync.tabs.find((t) => t.sessionId === sessionId);
      if (!target) return;
      if (sessionId === sync.activeSessionId) {
        try {
          await flushActiveSurface();
        } catch {
          // Proceed with dirty confirmation if flush failed.
        }
      }
      if (target.dto.dirty) {
        setConfirmDialog({
          title: "Đóng tab chưa lưu?",
          message: `File "${target.dto.fileName}" đang có thay đổi chưa lưu. Bạn có chắc muốn đóng tab này?`,
          confirmLabel: "Đóng tab",
          danger: true,
          onConfirm: async () => {
            setConfirmDialog(null);
            await sync.closeTab(sessionId);
          }
        });
        return;
      }
      await sync.closeTab(sessionId);
    },
    [flushActiveSurface, sync]
  );

  const handleRequestDeleteFile = useCallback(
    (relPath: string, name: string) => {
      setConfirmDialog({
        title: "Xác nhận xóa vĩnh viễn",
        message: `File "${name}" (${relPath}) sẽ bị xóa vĩnh viễn khỏi đĩa (không thể hoàn tác nếu chưa commit Git). Bạn có chắc chắn muốn xóa?`,
        confirmLabel: "Xóa vĩnh viễn",
        danger: true,
        onConfirm: async () => {
          setConfirmDialog(null);
          await sync.deleteFileInWorkspace(relPath);
        }
      });
    },
    [sync]
  );

  // Global keyboard shortcuts (capture phase, guarded against editable surfaces).
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const mod = e.ctrlKey || e.metaKey;
      if (!mod) return;

      const key = e.key.toLowerCase();
      if (key === "s") {
        e.preventDefault();
        void handleSaveActive();
        return;
      }
      if (key === "o") {
        e.preventDefault();
        void sync.pickAndOpenFile();
        return;
      }
      if (key === "w") {
        if (sync.activeSessionId) {
          e.preventDefault();
          void handleRequestCloseTab(sync.activeSessionId);
        }
        return;
      }

      const targetEl = e.target as HTMLElement | null;
      const inEditableSurface = Boolean(
        targetEl?.closest(
          ".cm-editor, [data-block-editor], input, textarea, [contenteditable='true']"
        )
      );

      if (key === "b") {
        if (!inEditableSurface) {
          e.preventDefault();
          setSidebarVisible((v) => !v);
        }
        return;
      }

      // Delegate Undo/Redo to Go session when focus is outside local editors/inputs.
      if (!inEditableSurface && sync.activeSessionId) {
        if (key === "z" && !e.shiftKey) {
          e.preventDefault();
          void handleUndoActive();
        } else if (key === "y" || (key === "z" && e.shiftKey)) {
          e.preventDefault();
          void handleRedoActive();
        }
      }
    };

    window.addEventListener("keydown", onKeyDown, true);
    return () => window.removeEventListener("keydown", onKeyDown, true);
  }, [handleRedoActive, handleRequestCloseTab, handleSaveActive, handleUndoActive, sync]);

  const activeTab = sync.activeTab;
  const activeHighlight: SurfaceHighlightState =
    activeTab &&
    sync.syncHighlight &&
    sync.syncHighlight.sessionId === activeTab.sessionId
      ? sync.syncHighlight.highlight
      : null;
  const isSyncFlashing = Boolean(activeHighlight);
  const activeToast = localToast ?? sync.toast;

  return (
    <div className="mdui-shell" data-testid="app-shell">
      {/* Window Titlebar & Tab Strip */}
      <header className="mdui-topbar">
        <div className="mdui-brand" title="mdui — Archival Workbench">
          <span className="mdui-brand-mark" aria-hidden="true">
            m
          </span>
          <span>mdui</span>
        </div>

        <TabBar
          tabs={sync.tabs}
          activeSessionId={sync.activeSessionId}
          onSelectTab={(id) => void handleSelectTab(id)}
          onCloseTab={(id) => void handleRequestCloseTab(id)}
          onSplitTab={(id) => void handleSplitWindow(id)}
        />

        <div className="mdui-topbar-actions">
          <button
            type="button"
            className="mdui-btn mdui-btn-sm"
            onClick={() => void sync.pickAndOpenFile()}
            title="Mở file Markdown (Ctrl+O)"
          >
            Mở file
          </button>
          <button
            type="button"
            className="mdui-btn mdui-btn-sm"
            onClick={() => void sync.pickAndOpenWorkspace()}
            title="Mở thư mục Workspace"
          >
            Mở thư mục
          </button>
          <button
            type="button"
            className="mdui-btn mdui-btn-sm mdui-btn-ghost"
            disabled={!activeTab}
            aria-label="Split to New Window"
            title="Mở tài liệu ở cửa sổ mới (Split Window)"
            onClick={() => activeTab && void handleSplitWindow(activeTab.sessionId)}
          >
            Split Window
          </button>
          <select
            aria-label="Chế độ giao diện (Theme)"
            className="mdui-btn mdui-btn-sm"
            value={themePref}
            onChange={(e) => setThemePref(e.target.value as ThemePreference)}
            title="Chọn giao diện Sáng / Tối / Theo hệ điều hành"
          >
            <option value="light">Light</option>
            <option value="dark">Dark</option>
            <option value="system">System</option>
          </select>
        </div>
      </header>

      {/* Lens Toolbar */}
      <div className="mdui-toolbar">
        <div className="mdui-toolbar-left">
          <button
            type="button"
            className="mdui-btn mdui-btn-sm mdui-btn-ghost"
            aria-label="Ẩn/hiện Sidebar (Ctrl+B)"
            aria-expanded={sidebarVisible}
            title="Ẩn/hiện cây thư mục (Ctrl+B)"
            onClick={() => setSidebarVisible((v) => !v)}
          >
            ≡ Sidebar
          </button>

          <ViewSwitcher
            activeLens={activeTab?.activeLens ?? LensKind.LensDocument}
            disabled={!activeTab}
            onSelectLens={(lens) => void handleSelectLens(lens)}
          />
        </div>

        <div className="mdui-toolbar-right">
          {activeTab ? (
            <>
              <button
                type="button"
                className="mdui-btn mdui-btn-sm"
                onClick={() => void handleUndoActive()}
                disabled={Boolean(activeTab.dto.conflict?.active)}
                title="Hoàn tác phiên Go (Ctrl+Z)"
              >
                Undo
              </button>
              <button
                type="button"
                className="mdui-btn mdui-btn-sm"
                onClick={() => void handleRedoActive()}
                disabled={Boolean(activeTab.dto.conflict?.active)}
                title="Làm lại phiên Go (Ctrl+Y)"
              >
                Redo
              </button>
              <button
                type="button"
                className="mdui-btn mdui-btn-sm mdui-btn-primary"
                onClick={() => void handleSaveActive()}
                disabled={Boolean(activeTab.dto.conflict?.active)}
                title="Lưu file nguyên tử (Ctrl+S)"
              >
                Lưu (Ctrl+S)
              </button>
            </>
          ) : null}
        </div>
      </div>

      {/* External Conflict & Orphaned Banners */}
      {activeTab?.dto.conflict?.active ? (
        <ConflictBanner
          fileName={activeTab.dto.fileName}
          externalSha256={activeTab.dto.conflict.externalSha256}
          busy={sync.conflictBusy}
          onResolve={(action) => void sync.resolveConflict(activeTab.sessionId, action)}
        />
      ) : null}

      {activeTab?.dto.orphaned ? (
        <OrphanedBanner
          fileName={activeTab.dto.fileName}
          onSaveRestore={() => void handleSaveActive()}
        />
      ) : null}

      {/* Main Split Workspace */}
      <div className="mdui-main">
        <Sidebar
          visible={sidebarVisible}
          isMobileDrawer={isNarrow}
          workspaceRoot={sync.workspaceRoot}
          tree={sync.tree}
          filter={sync.treeFilter}
          activeCanonicalPath={activeTab?.dto.canonicalPath ?? null}
          recentItems={sync.recentItems}
          onFilterChange={sync.handleFilterChange}
          onOpenWorkspacePicker={() => void sync.pickAndOpenWorkspace()}
          onOpenWorkspacePath={(dirPath) => void sync.openWorkspacePath(dirPath)}
          onOpenFilePath={(filePath) => void sync.openFilePath(filePath)}
          onCreateFile={sync.createFileInWorkspace}
          onRenameFile={sync.renameFileInWorkspace}
          onRequestDeleteFile={handleRequestDeleteFile}
          onRefreshTree={() => void sync.refreshTree()}
        />

        <main
          className={`mdui-canvas${isSyncFlashing ? " is-sync-flashing" : ""}`}
        >
          {!activeTab ? (
            <div className="mdui-center-card-wrap">
              <section className="mdui-empty-card" aria-label="Bắt đầu làm việc">
                <h1 className="mdui-empty-title">mdui — Archival Workbench</h1>
                <p className="mdui-empty-desc">
                  Trình soạn thảo Markdown thuần khiết (100% Pure Markdown, Surgical Diff). Mở
                  một file <code>.md</code> hoặc một thư mục dự án, hoặc kéo-thả file trực tiếp
                  vào cửa sổ.
                </p>
                <div className="mdui-empty-actions">
                  <button
                    type="button"
                    className="mdui-btn mdui-btn-primary"
                    onClick={() => void sync.pickAndOpenFile()}
                  >
                    Mở file Markdown (Ctrl+O)
                  </button>
                  <button
                    type="button"
                    className="mdui-btn"
                    onClick={() => void sync.pickAndOpenWorkspace()}
                  >
                    Mở thư mục Workspace
                  </button>
                </div>
              </section>
            </div>
          ) : activeTab.activeLens === LensKind.LensRaw ? (
            <RawMarkdownEditor
              ref={(handle) => {
                activeSurfaceRef.current = handle;
              }}
              sessionId={activeTab.sessionId}
              revision={activeTab.dto.revision}
              rawMarkdown={activeTab.dto.rawMarkdown}
              readOnly={Boolean(activeTab.dto.conflict?.active)}
              onCommitRawMarkdown={sync.commitRawMarkdown}
              onPasteClipboardImage={handlePasteClipboardImage}
              onPasteError={(err) =>
                showLocalToast(`Lỗi dán ảnh: ${err.message}`, "error")
              }
            />
          ) : activeTab.activeLens === LensKind.LensDocument ? (
            <DocumentEditor
              ref={(handle) => {
                activeSurfaceRef.current = handle;
              }}
              sessionId={activeTab.sessionId}
              revision={activeTab.dto.revision}
              document={activeTab.dto.document}
              uiState={activeTab.dto.uiState}
              readOnly={Boolean(activeTab.dto.conflict?.active)}
              highlight={activeHighlight}
              isLargeFile={activeTab.dto.isLargeFile}
              onSwitchToRaw={() => void handleSelectLens(LensKind.LensRaw)}
              onReplaceBlockMarkdown={handleReplaceBlockMarkdown}
              onToggleTask={handleToggleTask}
              onChangeAlertType={handleChangeAlertType}
              onAppendTemplate={handleAppendTemplate}
              onPatchFrontmatter={handlePatchFrontmatter}
              onPatchTable={handlePatchTable}
              onUpdateUIState={handleUpdateUIState}
              onPasteClipboardImage={handlePasteClipboardImage}
              renderPropertiesPanel={(slotProps) => (
                <PropertiesPanel ref={slotProps.surfaceRef} {...slotProps} />
              )}
              renderInlineDataGrid={(slotProps) => (
                <DataGridSurface
                  ref={slotProps.surfaceRef}
                  {...slotProps}
                  mode="inline"
                />
              )}
            />
          ) : activeTab.activeLens === LensKind.LensDataGrid ? (
            <DataGridLens
              ref={(handle) => {
                activeSurfaceRef.current = handle;
              }}
              sessionId={activeTab.sessionId}
              revision={activeTab.dto.revision}
              document={activeTab.dto.document}
              uiState={activeTab.dto.uiState}
              readOnly={Boolean(activeTab.dto.conflict?.active)}
              highlight={activeHighlight}
              onPatchTable={handlePatchTable}
              onUpdateGridView={handleUpdateGridView}
              onAppendTemplate={handleAppendTemplate}
              onReturnToDocument={() =>
                void handleSelectLens(LensKind.LensDocument)
              }
            />
          ) : (
            <EmptyLensPlaceholder
              lens={activeTab.activeLens}
              fileName={activeTab.dto.fileName}
              onReturnToDocument={() => void handleSelectLens(LensKind.LensDocument)}
              onReturnToRaw={() => void handleSelectLens(LensKind.LensRaw)}
            />
          )}
        </main>
      </div>

      {/* Bottom Surgical Status Seam */}
      <StatusBar
        session={activeTab?.dto ?? null}
        activeLens={activeTab?.activeLens ?? null}
        onToggleAutoSave={
          activeTab
            ? (enabled) => void sync.toggleAutoSave(activeTab.sessionId, enabled)
            : undefined
        }
        onResetSidecarViewRules={
          activeTab
            ? () => void sync.resetSidecarViewRules(activeTab.sessionId)
            : undefined
        }
      />

      {/* Read-only Conflict Diff Modal */}
      {sync.diffModal ? (
        <DiffModal
          fileName={sync.diffModal.fileName}
          diff={sync.diffModal.diff}
          busy={sync.conflictBusy}
          onClose={() => sync.setDiffModal(null)}
          onResolve={(action) =>
            void sync.resolveConflict(sync.diffModal!.sessionId, action)
          }
        />
      ) : null}

      {/* Accessible Confirmation Modal (Dirty Close / Permanent Delete Q-04) */}
      {confirmDialog ? (
        <div
          className="mdui-modal-backdrop"
          role="dialog"
          aria-modal="true"
          aria-labelledby="mdui-confirm-title"
          data-testid="confirm-dialog"
        >
          <div className="mdui-modal mdui-modal-sm">
            <div className="mdui-modal-header">
              <h2 id="mdui-confirm-title" className="mdui-modal-title">
                {confirmDialog.title}
              </h2>
            </div>
            <div className="mdui-modal-body">
              <p style={{ margin: 0, lineHeight: 1.55 }}>{confirmDialog.message}</p>
            </div>
            <div className="mdui-modal-footer">
              <button
                type="button"
                className="mdui-btn"
                onClick={() => setConfirmDialog(null)}
              >
                Hủy
              </button>
              <button
                type="button"
                className={`mdui-btn ${confirmDialog.danger ? "mdui-btn-danger" : "mdui-btn-primary"}`}
                onClick={() => void confirmDialog.onConfirm()}
              >
                {confirmDialog.confirmLabel}
              </button>
            </div>
          </div>
        </div>
      ) : null}

      {/* Toast Notification */}
      {activeToast ? (
        <div
          className={`mdui-toast${activeToast.kind === "error" ? " is-error" : ""}`}
          role="status"
          aria-live="polite"
        >
          <span>{activeToast.text}</span>
          <button
            type="button"
            className="mdui-icon-btn"
            aria-label="Đóng thông báo"
            onClick={() => {
              if (localToast) {
                setLocalToast(null);
              } else {
                sync.dismissToast();
              }
            }}
          >
            ×
          </button>
        </div>
      ) : null}
    </div>
  );
};
