import React, {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useMemo,
  useRef,
  useState
} from "react";
import {
  BlockKind,
  type BlockID,
  type KanbanSection
} from "../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { SessionViewDTO } from "../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import {
  UIStatePatch,
  type CardViewConfig,
  type GridViewConfig
} from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import type {
  FrontmatterPatchRequest,
  KanbanAddColumnRequest,
  KanbanAddTaskRequest,
  KanbanMoveRequest,
  StructuredSectionPatchRequest,
  TablePatchRequest
} from "../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import {
  deriveKanbanSectionsForLevel,
  partitionKanbanClusters
} from "../lenses/kanban/kanbanModel.ts";
import type {
  ActiveSurfaceHandle,
  DocumentEditorProps,
  PropertiesSlotProps
} from "../shell/surfaceContracts.ts";
import type { BlockProseEditorHandle } from "./BlockProseEditor.tsx";
import { BlockRenderer } from "./BlockRenderer.tsx";
import { SectionLensPill, type SectionLensMode } from "./SectionLensPill.tsx";
import { useClipboardImagePaste } from "./useClipboardImagePaste.ts";
import "./editor.css";

type BodyFontMode = "inter" | "newsreader";

const BODY_FONT_STORAGE_KEY = "mdui.doc.bodyFont";

function loadBodyFontMode(): BodyFontMode {
  try {
    const raw = window.localStorage.getItem(BODY_FONT_STORAGE_KEY);
    return raw === "newsreader" ? "newsreader" : "inter";
  } catch {
    return "inter";
  }
}

export interface DocumentEditorExtendedProps extends DocumentEditorProps {
  isLargeFile?: boolean;
  onSwitchToRaw?: () => void;
}

const EDITABLE_BLOCK_KINDS = new Set<BlockKind>([
  BlockKind.BlockKindHeading,
  BlockKind.BlockKindParagraph,
  BlockKind.BlockKindBlockquote,
  BlockKind.BlockKindList,
  BlockKind.BlockKindAlert,
  BlockKind.BlockKindCodeBlock
]);

export const DocumentEditor = forwardRef<ActiveSurfaceHandle, DocumentEditorExtendedProps>(
  function DocumentEditor(
    {
      sessionId,
      revision,
      document,
      uiState,
      readOnly = false,
      highlight = null,
      isLargeFile = false,
      onSwitchToRaw,
      onReplaceBlockMarkdown,
      onToggleTask,
      onChangeAlertType,
      onAppendTemplate,
      onPatchFrontmatter,
      onPatchTable,
      onMoveKanbanTask,
      onAddKanbanTask,
      onAddKanbanColumn,
      onPatchStructuredSection,
      onUpdateKanbanHeadingLv,
      onUpdateCardView,
      onUpdateUIState,
      onPasteClipboardImage,
      renderPropertiesPanel,
      renderInlineDataGrid,
      renderInlineCards,
      renderInlineKanban
    },
    ref
  ) {
    const containerRef = useRef<HTMLDivElement | null>(null);
    const activeBlockEditorRef = useRef<BlockProseEditorHandle | null>(null);
    const propertiesRef = useRef<ActiveSurfaceHandle | null>(null);
    const inlineGridHandlesRef = useRef<Map<string, ActiveSurfaceHandle>>(new Map());
    const inlineGridCallbacksRef = useRef<Map<string, (inst: ActiveSurfaceHandle | null) => void>>(
      new Map()
    );
    const inlineCardsHandlesRef = useRef<Map<string, ActiveSurfaceHandle>>(new Map());
    const inlineCardsCallbacksRef = useRef<Map<string, (inst: ActiveSurfaceHandle | null) => void>>(
      new Map()
    );
    const inlineKanbanHandlesRef = useRef<Map<string, ActiveSurfaceHandle>>(new Map());
    const inlineKanbanCallbacksRef = useRef<
      Map<string, (inst: ActiveSurfaceHandle | null) => void>
    >(new Map());
    const widgetHandlesRef = useRef<Map<BlockID, ActiveSurfaceHandle>>(new Map());
    const widgetCallbacksRef = useRef<Map<BlockID, (inst: ActiveSurfaceHandle | null) => void>>(
      new Map()
    );

    const [focusedBlockId, setFocusedBlockId] = useState<BlockID | null>(null);
    const [editingBlockId, setEditingBlockId] = useState<BlockID | null>(null);
    const [bodyFont, setBodyFont] = useState<BodyFontMode>(() => loadBodyFontMode());
    const [flashActive, setFlashActive] = useState<boolean>(false);

    const blocks = document?.Blocks ?? [];

    const sessionIdRef = useRef(sessionId);
    const prevSessionIdRef = useRef(sessionId);
    const revisionRef = useRef(revision);
    const liveRevisionRef = useRef(revision);
    const focusedBlockIdRef = useRef(focusedBlockId);
    const editingBlockIdRef = useRef(editingBlockId);
    const blocksRef = useRef(blocks);

    if (prevSessionIdRef.current !== sessionId) {
      prevSessionIdRef.current = sessionId;
      liveRevisionRef.current = revision;
    } else if (revision > liveRevisionRef.current) {
      liveRevisionRef.current = revision;
    }

    sessionIdRef.current = sessionId;
    revisionRef.current = liveRevisionRef.current;
    focusedBlockIdRef.current = focusedBlockId;
    editingBlockIdRef.current = editingBlockId;
    blocksRef.current = blocks;

    // Reset focus/edit state when switching tabs/sessions.
    useEffect(() => {
      setFocusedBlockId(null);
      setEditingBlockId(null);
    }, [sessionId]);

    // Clear stale block selection if block disappeared after external reload.
    useEffect(() => {
      if (editingBlockId && !blocks.some((b) => b.ID === editingBlockId)) {
        setEditingBlockId(null);
      }
      if (focusedBlockId && !blocks.some((b) => b.ID === focusedBlockId)) {
        setFocusedBlockId(null);
      }
    }, [blocks, editingBlockId, focusedBlockId]);

    // Manage 450ms Live Sync Flash state.
    useEffect(() => {
      if (!highlight) {
        setFlashActive(false);
        return;
      }
      setFlashActive(true);
      const timer = window.setTimeout(() => {
        setFlashActive(false);
      }, 450);
      return () => window.clearTimeout(timer);
    }, [highlight]);

    const toggleBodyFont = useCallback((mode: BodyFontMode) => {
      setBodyFont(mode);
      try {
        window.localStorage.setItem(BODY_FONT_STORAGE_KEY, mode);
      } catch {
        // Ignore storage errors in restricted contexts.
      }
    }, []);

    const applyRevisionResult = useCallback(
      <T extends SessionViewDTO | null | void>(res: T): T => {
        if (
          res &&
          typeof res === "object" &&
          "revision" in res &&
          typeof (res as { revision?: unknown }).revision === "number"
        ) {
          liveRevisionRef.current = Math.max(
            liveRevisionRef.current,
            (res as { revision: number }).revision
          );
        }
        return res;
      },
      []
    );

    const wrappedReplaceBlockMarkdown = useCallback(
      async (
        sid: string,
        baseRev: number,
        blockId: BlockID,
        rawMarkdown: string
      ) => {
        const effectiveRev = Math.max(baseRev, liveRevisionRef.current);
        const res = await onReplaceBlockMarkdown(
          sid,
          effectiveRev,
          blockId,
          rawMarkdown
        );
        return applyRevisionResult(res);
      },
      [applyRevisionResult, onReplaceBlockMarkdown]
    );

    const wrappedToggleTask = useCallback(
      async (
        sid: string,
        baseRev: number,
        taskBlockId: BlockID,
        checked: boolean
      ) => {
        const effectiveRev = Math.max(baseRev, liveRevisionRef.current);
        const res = await onToggleTask(sid, effectiveRev, taskBlockId, checked);
        return applyRevisionResult(res);
      },
      [applyRevisionResult, onToggleTask]
    );

    const wrappedChangeAlertType = useCallback(
      async (
        sid: string,
        baseRev: number,
        blockId: BlockID,
        alertType: string
      ) => {
        const effectiveRev = Math.max(baseRev, liveRevisionRef.current);
        const res = await onChangeAlertType(
          sid,
          effectiveRev,
          blockId,
          alertType
        );
        return applyRevisionResult(res);
      },
      [applyRevisionResult, onChangeAlertType]
    );

    const wrappedAppendTemplate = useCallback(
      async (sid: string, baseRev: number, snippetMarkdown: string) => {
        const effectiveRev = Math.max(baseRev, liveRevisionRef.current);
        const res = await onAppendTemplate(sid, effectiveRev, snippetMarkdown);
        return applyRevisionResult(res);
      },
      [applyRevisionResult, onAppendTemplate]
    );

    const wrappedPatchFrontmatter = useCallback(
      async (sid: string, baseRev: number, req: FrontmatterPatchRequest) => {
        const effectiveRev = Math.max(baseRev, liveRevisionRef.current);
        const res = await onPatchFrontmatter(sid, effectiveRev, req);
        return applyRevisionResult(res);
      },
      [applyRevisionResult, onPatchFrontmatter]
    );

    const wrappedPatchTable = useCallback(
      async (sid: string, baseRev: number, req: TablePatchRequest) => {
        const effectiveRev = Math.max(baseRev, liveRevisionRef.current);
        const res = await onPatchTable(sid, effectiveRev, req);
        return applyRevisionResult(res);
      },
      [applyRevisionResult, onPatchTable]
    );

    const wrappedMoveKanbanTask = useCallback(
      async (sid: string, baseRev: number, req: KanbanMoveRequest) => {
        if (!onMoveKanbanTask) return null;
        const effectiveRev = Math.max(baseRev, liveRevisionRef.current);
        const res = await onMoveKanbanTask(sid, effectiveRev, req);
        return applyRevisionResult(res);
      },
      [applyRevisionResult, onMoveKanbanTask]
    );

    const wrappedAddKanbanTask = useCallback(
      async (sid: string, baseRev: number, req: KanbanAddTaskRequest) => {
        if (!onAddKanbanTask) return null;
        const effectiveRev = Math.max(baseRev, liveRevisionRef.current);
        const res = await onAddKanbanTask(sid, effectiveRev, req);
        return applyRevisionResult(res);
      },
      [applyRevisionResult, onAddKanbanTask]
    );

    const wrappedAddKanbanColumn = useCallback(
      async (sid: string, baseRev: number, req: KanbanAddColumnRequest) => {
        if (!onAddKanbanColumn) return null;
        const effectiveRev = Math.max(baseRev, liveRevisionRef.current);
        const res = await onAddKanbanColumn(sid, effectiveRev, req);
        return applyRevisionResult(res);
      },
      [applyRevisionResult, onAddKanbanColumn]
    );

    const wrappedPatchStructuredSection = useCallback(
      async (
        sid: string,
        baseRev: number,
        req: StructuredSectionPatchRequest
      ) => {
        if (!onPatchStructuredSection) return null;
        const effectiveRev = Math.max(baseRev, liveRevisionRef.current);
        const res = await onPatchStructuredSection(sid, effectiveRev, req);
        return applyRevisionResult(res);
      },
      [applyRevisionResult, onPatchStructuredSection]
    );

    const handleReplaceBlock = useCallback(
      async (blockId: BlockID, nextMarkdown: string) => {
        await wrappedReplaceBlockMarkdown(
          sessionIdRef.current,
          liveRevisionRef.current,
          blockId,
          nextMarkdown
        );
      },
      [wrappedReplaceBlockMarkdown]
    );

    const handleToggleTask = useCallback(
      async (taskBlockId: BlockID, checked: boolean) => {
        await wrappedToggleTask(
          sessionIdRef.current,
          liveRevisionRef.current,
          taskBlockId,
          checked
        );
      },
      [wrappedToggleTask]
    );

    const handleChangeAlertType = useCallback(
      async (blockId: BlockID, alertType: string) => {
        await wrappedChangeAlertType(
          sessionIdRef.current,
          liveRevisionRef.current,
          blockId,
          alertType
        );
      },
      [wrappedChangeAlertType]
    );

    const handleUpdateSectionLens = useCallback(
      (sectionKey: string, mode: SectionLensMode) => {
        const value = mode === "wysiwyg" ? "" : mode;
        void onUpdateUIState(
          sessionIdRef.current,
          new UIStatePatch({
            sectionLenses: {
              [sectionKey]: value
            }
          })
        );
      },
      [onUpdateUIState]
    );

    const handleUpdateGridView = useCallback(
      (sid: string, tableKey: string, config: GridViewConfig) => {
        return onUpdateUIState(
          sid,
          new UIStatePatch({
            gridViews: {
              [tableKey]: config
            }
          })
        );
      },
      [onUpdateUIState]
    );

    const handleUpdateCardView = useCallback(
      (sid: string, sourceKey: string, config: CardViewConfig) => {
        if (onUpdateCardView) {
          return onUpdateCardView(sid, sourceKey, config);
        }
        return onUpdateUIState(
          sid,
          new UIStatePatch({
            cardViews: {
              [sourceKey]: config
            }
          })
        );
      },
      [onUpdateCardView, onUpdateUIState]
    );

    const handleUpdateKanbanHeadingLv = useCallback(
      (sid: string, level: number) => {
        if (onUpdateKanbanHeadingLv) {
          return onUpdateKanbanHeadingLv(sid, level);
        }
        return onUpdateUIState(
          sid,
          new UIStatePatch({
            kanbanHeadingLv: level
          })
        );
      },
      [onUpdateKanbanHeadingLv, onUpdateUIState]
    );

    const insertMarkdownSnippet = useCallback(
      async (markdownText: string) => {
        if (readOnly) return;
        if (editingBlockIdRef.current && activeBlockEditorRef.current) {
          activeBlockEditorRef.current.insertTextAtCursor(markdownText);
          return;
        }
        const currentFocusId = focusedBlockIdRef.current;
        if (currentFocusId) {
          const targetBlock = blocksRef.current.find((b) => b.ID === currentFocusId);
          if (targetBlock) {
            const nextRaw = targetBlock.RawMarkdown
              ? `${targetBlock.RawMarkdown}\n\n${markdownText}`
              : markdownText;
            await wrappedReplaceBlockMarkdown(
              sessionIdRef.current,
              liveRevisionRef.current,
              targetBlock.ID,
              nextRaw
            );
            return;
          }
        }
        await wrappedAppendTemplate(
          sessionIdRef.current,
          liveRevisionRef.current,
          markdownText
        );
      },
      [readOnly, wrappedAppendTemplate, wrappedReplaceBlockMarkdown]
    );

    useClipboardImagePaste({
      sessionId,
      readOnly,
      containerRef,
      onPasteImage: onPasteClipboardImage,
      onInsertMarkdown: insertMarkdownSnippet
    });

    const getInlineGridRef = useCallback((tableKey: string) => {
      let cb = inlineGridCallbacksRef.current.get(tableKey);
      if (!cb) {
        cb = (inst: ActiveSurfaceHandle | null) => {
          if (inst) {
            inlineGridHandlesRef.current.set(tableKey, inst);
          } else {
            inlineGridHandlesRef.current.delete(tableKey);
          }
        };
        inlineGridCallbacksRef.current.set(tableKey, cb);
      }
      return cb;
    }, []);

    const getInlineCardsRef = useCallback((tableKey: string) => {
      let cb = inlineCardsCallbacksRef.current.get(tableKey);
      if (!cb) {
        cb = (inst: ActiveSurfaceHandle | null) => {
          if (inst) {
            inlineCardsHandlesRef.current.set(tableKey, inst);
          } else {
            inlineCardsHandlesRef.current.delete(tableKey);
          }
        };
        inlineCardsCallbacksRef.current.set(tableKey, cb);
      }
      return cb;
    }, []);

    const getInlineKanbanRef = useCallback((clusterKey: string) => {
      let cb = inlineKanbanCallbacksRef.current.get(clusterKey);
      if (!cb) {
        cb = (inst: ActiveSurfaceHandle | null) => {
          if (inst) {
            inlineKanbanHandlesRef.current.set(clusterKey, inst);
          } else {
            inlineKanbanHandlesRef.current.delete(clusterKey);
          }
        };
        inlineKanbanCallbacksRef.current.set(clusterKey, cb);
      }
      return cb;
    }, []);

    const getWidgetRef = useCallback((blockId: BlockID) => {
      let cb = widgetCallbacksRef.current.get(blockId);
      if (!cb) {
        cb = (inst: ActiveSurfaceHandle | null) => {
          if (inst) {
            widgetHandlesRef.current.set(blockId, inst);
          } else {
            widgetHandlesRef.current.delete(blockId);
          }
        };
        widgetCallbacksRef.current.set(blockId, cb);
      }
      return cb;
    }, []);

    const flush = useCallback(async () => {
      const taskFns: Array<() => Promise<void>> = [];
      if (propertiesRef.current) {
        const handle = propertiesRef.current;
        taskFns.push(() => handle.flush());
      }
      if (activeBlockEditorRef.current) {
        const handle = activeBlockEditorRef.current;
        taskFns.push(() => handle.flush());
      }
      for (const handle of inlineGridHandlesRef.current.values()) {
        taskFns.push(() => handle.flush());
      }
      for (const handle of inlineCardsHandlesRef.current.values()) {
        taskFns.push(() => handle.flush());
      }
      for (const handle of inlineKanbanHandlesRef.current.values()) {
        taskFns.push(() => handle.flush());
      }
      for (const handle of widgetHandlesRef.current.values()) {
        taskFns.push(() => handle.flush());
      }
      for (const runTask of taskFns) {
        await runTask();
      }
    }, []);

    useImperativeHandle(
      ref,
      () => ({
        flush,
        insertTextAtCursor: (text: string) => {
          void insertMarkdownSnippet(text);
        },
        focus: () => {
          if (activeBlockEditorRef.current) {
            activeBlockEditorRef.current.focus();
            return;
          }
          containerRef.current?.focus();
        }
      }),
      [flush, insertMarkdownSnippet]
    );

    const focusBlockElement = useCallback((blockId: BlockID) => {
      setFocusedBlockId(blockId);
      const container = containerRef.current;
      if (!container) return;
      const nodes = container.querySelectorAll<HTMLElement>("[data-block-id]");
      for (const node of nodes) {
        if (node.dataset.blockId === blockId) {
          node.focus();
          break;
        }
      }
    }, []);

    const kanbanHeadingLv = uiState?.kanbanHeadingLv ?? 0;
    const kanbanClusterData = useMemo(() => {
      const anchorKeyByHeadingId = new Map<BlockID, string>();
      const activeClusterByAnchorId = new Map<
        BlockID,
        { clusterKey: string; anchorHeadingId: BlockID }
      >();
      const hiddenBlockIds = new Set<BlockID>();

      if (blocks.length === 0) {
        return { anchorKeyByHeadingId, activeClusterByAnchorId, hiddenBlockIds };
      }

      let resolvedSections: KanbanSection[];
      if (kanbanHeadingLv === 0) {
        resolvedSections =
          document?.KanbanSections && document.KanbanSections.length > 0
            ? document.KanbanSections
            : deriveKanbanSectionsForLevel(blocks, 0);
      } else {
        const byLevelMap = document?.KanbanByLevel as
          | Record<string, KanbanSection[] | undefined>
          | undefined;
        const fromBackend = byLevelMap?.[String(kanbanHeadingLv)];
        resolvedSections =
          fromBackend && fromBackend.length > 0
            ? fromBackend
            : deriveKanbanSectionsForLevel(blocks, kanbanHeadingLv);
      }

      const clusters = partitionKanbanClusters(blocks, resolvedSections);
      if (clusters.length === 0) {
        return { anchorKeyByHeadingId, activeClusterByAnchorId, hiddenBlockIds };
      }

      const blockKindById = new Map<BlockID, BlockKind>();
      const listBlockIdByTaskId = new Map<BlockID, BlockID>();
      for (const blk of blocks) {
        blockKindById.set(blk.ID, blk.Kind);
        if (blk.Kind === BlockKind.BlockKindList && blk.List?.TaskItems?.length) {
          for (const task of blk.List.TaskItems) {
            listBlockIdByTaskId.set(task.ID, blk.ID);
          }
        }
      }

      const sectionLenses = uiState?.sectionLenses ?? {};
      for (let clusterIdx = 0; clusterIdx < clusters.length; clusterIdx++) {
        const cluster = clusters[clusterIdx];
        if (cluster.length === 0) continue;
        const clusterKey = `kanban#${clusterIdx}`;
        const anchorHeadingId = cluster[0].HeadingBlockID;
        anchorKeyByHeadingId.set(anchorHeadingId, clusterKey);

        if (sectionLenses[clusterKey] === "kanban" && renderInlineKanban) {
          activeClusterByAnchorId.set(anchorHeadingId, {
            clusterKey,
            anchorHeadingId
          });

          const addIfClusterBlock = (id: BlockID) => {
            if (!id || id === anchorHeadingId) return;
            if (blockKindById.get(id) === BlockKind.BlockKindThematicBreak) return;
            hiddenBlockIds.add(id);
          };

          for (const sec of cluster) {
            addIfClusterBlock(sec.HeadingBlockID);
            for (const id of sec.HeaderNoteIDs ?? []) {
              addIfClusterBlock(id);
            }
            for (const taskId of sec.TaskIDs ?? []) {
              const listBlkId = listBlockIdByTaskId.get(taskId);
              if (listBlkId) {
                addIfClusterBlock(listBlkId);
              }
            }
            for (const id of sec.FooterNoteIDs ?? []) {
              addIfClusterBlock(id);
            }
          }
        }
      }

      return { anchorKeyByHeadingId, activeClusterByAnchorId, hiddenBlockIds };
    }, [
      blocks,
      document?.KanbanByLevel,
      document?.KanbanSections,
      kanbanHeadingLv,
      renderInlineKanban,
      uiState?.sectionLenses
    ]);

    const visibleBlocks = useMemo(() => {
      if (kanbanClusterData.hiddenBlockIds.size === 0) return blocks;
      return blocks.filter((b) => !kanbanClusterData.hiddenBlockIds.has(b.ID));
    }, [blocks, kanbanClusterData.hiddenBlockIds]);

    const handleContainerKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
      if (editingBlockId) return;
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.tagName === "SELECT" ||
          target.closest("[data-block-editor]"))
      ) {
        return;
      }

      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        if (visibleBlocks.length === 0) return;
        e.preventDefault();
        const currentIdx = focusedBlockId
          ? visibleBlocks.findIndex((b) => b.ID === focusedBlockId)
          : -1;
        let nextIdx: number;
        if (e.key === "ArrowDown") {
          nextIdx =
            currentIdx < 0 ? 0 : Math.min(visibleBlocks.length - 1, currentIdx + 1);
        } else {
          nextIdx =
            currentIdx < 0 ? visibleBlocks.length - 1 : Math.max(0, currentIdx - 1);
        }
        focusBlockElement(visibleBlocks[nextIdx].ID);
        return;
      }

      if (e.key === "Enter" && focusedBlockId && !readOnly) {
        const block = visibleBlocks.find((b) => b.ID === focusedBlockId);
        if (block && EDITABLE_BLOCK_KINDS.has(block.Kind)) {
          e.preventDefault();
          setEditingBlockId(block.ID);
        }
      }
    };

    const showLargeBanner =
      isLargeFile ||
      Boolean(
        document?.Warnings?.some(
          (w) => w.Code.toLowerCase() === "large_file"
        )
      );

    let tableCounter = 0;

    return (
      <div
        ref={containerRef}
        className="mdui-doc-canvas"
        data-testid="document-editor"
        data-session-id={sessionId}
        tabIndex={-1}
        onKeyDown={handleContainerKeyDown}
        onClick={(e) => {
          if (e.target === e.currentTarget) {
            setFocusedBlockId(null);
          }
        }}
      >
        {/* Subtle reading toolbar above the archival paper sheet */}
        <div className="mdui-doc-topbar">
          <div className="mdui-doc-topbar-meta">
            <span>{blocks.length} khối</span>
            {readOnly ? <span className="mdui-pill mdui-pill-warning">Chỉ đọc</span> : null}
          </div>

          <div
            className="mdui-doc-font-toggle"
            role="group"
            aria-label="Phông chữ đoạn văn"
            data-testid="body-font-toggle"
          >
            <button
              type="button"
              className={`mdui-doc-font-btn${bodyFont === "inter" ? " is-active" : ""}`}
              aria-pressed={bodyFont === "inter"}
              onClick={() => toggleBodyFont("inter")}
            >
              Inter 15px
            </button>
            <button
              type="button"
              className={`mdui-doc-font-btn${bodyFont === "newsreader" ? " is-active" : ""}`}
              aria-pressed={bodyFont === "newsreader"}
              onClick={() => toggleBodyFont("newsreader")}
            >
              Newsreader 17px
            </button>
          </div>
        </div>

        {/* Large-file safety banner suggesting Raw Markdown */}
        {showLargeBanner ? (
          <div className="mdui-doc-large-banner" data-testid="large-file-banner" role="note">
            <span>
              Tệp có dung lượng lớn — khuyến nghị chuyển sang chế độ <strong>Raw Markdown</strong> để
              đạt hiệu năng tối ưu.
            </span>
            {onSwitchToRaw ? (
              <button
                type="button"
                className="mdui-btn mdui-btn-sm"
                onClick={onSwitchToRaw}
              >
                Mở Raw Markdown
              </button>
            ) : null}
          </div>
        ) : null}

        {/* Centered Archival Paper Sheet */}
        <article
          className={`mdui-doc-sheet${bodyFont === "newsreader" ? " is-serif-body" : ""}`}
          data-testid="document-sheet"
          data-body-font={bodyFont}
        >
          {renderPropertiesPanel ? (
            <div className="mdui-doc-properties-slot" data-testid="properties-panel-slot">
              {renderPropertiesPanel({
                sessionId,
                revision,
                frontmatter: document?.Frontmatter ?? null,
                readOnly,
                highlight,
                onPatchFrontmatter: wrappedPatchFrontmatter,
                onReplaceFrontmatterRaw: wrappedReplaceBlockMarkdown,
                surfaceRef: propertiesRef
              } as PropertiesSlotProps & { surfaceRef?: React.Ref<ActiveSurfaceHandle> })}
            </div>
          ) : null}

          {blocks.length === 0 ? (
            <div className="mdui-doc-empty-sheet" data-testid="document-empty">
              <p className="mdui-doc-empty-text">
                Tài liệu hiện chưa có khối nội dung nào. Bạn có thể dán ảnh (`Ctrl+V`) hoặc bắt đầu
                viết đoạn mới.
              </p>
              {!readOnly ? (
                <button
                  type="button"
                  className="mdui-btn mdui-btn-sm"
                  onClick={() =>
                    void wrappedAppendTemplate(
                      sessionId,
                      liveRevisionRef.current,
                      "Đoạn văn mới"
                    )
                  }
                >
                  + Thêm đoạn văn
                </button>
              ) : null}
            </div>
          ) : (
            <div className="mdui-doc-blocks">
              {blocks.map((block) => {
                const isTable = block.Kind === BlockKind.BlockKindTable;
                const currentTableIdx = isTable ? tableCounter++ : 0;

                if (kanbanClusterData.hiddenBlockIds.has(block.ID)) {
                  return null;
                }

                const activeKanbanCluster =
                  kanbanClusterData.activeClusterByAnchorId.get(block.ID);
                if (activeKanbanCluster && renderInlineKanban) {
                  return (
                    <div
                      key={block.ID}
                      className="mdui-doc-inline-kanban-wrap"
                      data-kanban-cluster-key={activeKanbanCluster.clusterKey}
                      data-inline-kanban="true"
                      data-testid={`inline-kanban-cluster-${activeKanbanCluster.clusterKey}`}
                    >
                      <div
                        className="mdui-doc-kanban-pill-anchor is-inline-active"
                        data-section-lens-pill="true"
                      >
                        <SectionLensPill
                          sectionKey={activeKanbanCluster.clusterKey}
                          kind="kanban"
                          activeMode="kanban"
                          onChange={(mode) =>
                            handleUpdateSectionLens(activeKanbanCluster.clusterKey, mode)
                          }
                        />
                      </div>

                      {renderInlineKanban({
                        sessionId,
                        revision,
                        document,
                        kanbanHeadingLv,
                        scopeAnchorHeadingId: activeKanbanCluster.anchorHeadingId,
                        readOnly,
                        highlight,
                        surfaceRef: getInlineKanbanRef(activeKanbanCluster.clusterKey),
                        onMoveKanbanTask: wrappedMoveKanbanTask,
                        onAddKanbanTask: wrappedAddKanbanTask,
                        onAddKanbanColumn: wrappedAddKanbanColumn,
                        onToggleTask: wrappedToggleTask,
                        onReplaceBlockMarkdown: wrappedReplaceBlockMarkdown,
                        onUpdateKanbanHeadingLv: handleUpdateKanbanHeadingLv
                      })}
                    </div>
                  );
                }

                const isSyncHighlighted =
                  flashActive &&
                  Boolean(highlight) &&
                  (highlight?.blockId === block.ID ||
                    (!highlight?.blockId && highlight?.revision === revision));

                return (
                  <BlockRenderer
                    key={block.ID}
                    block={block}
                    sessionId={sessionId}
                    revision={revision}
                    document={document}
                    tableIndex={currentTableIdx}
                    kanbanClusterKey={kanbanClusterData.anchorKeyByHeadingId.get(
                      block.ID
                    )}
                    sectionLenses={uiState?.sectionLenses ?? {}}
                    gridViews={uiState?.gridViews ?? {}}
                    cardViews={uiState?.cardViews}
                    isFocused={focusedBlockId === block.ID}
                    isEditing={editingBlockId === block.ID}
                    readOnly={readOnly}
                    isSyncHighlighted={isSyncHighlighted}
                    highlight={highlight}
                    activeEditorRef={activeBlockEditorRef}
                    inlineGridRef={
                      isTable ? getInlineGridRef(`table#${currentTableIdx}`) : undefined
                    }
                    inlineCardsRef={
                      isTable ? getInlineCardsRef(`table#${currentTableIdx}`) : undefined
                    }
                    widgetRef={getWidgetRef(block.ID)}
                    onFocusBlock={setFocusedBlockId}
                    onStartEdit={(id) => {
                      setFocusedBlockId(id);
                      setEditingBlockId(id);
                    }}
                    onStopEdit={() => setEditingBlockId(null)}
                    onReplaceBlock={handleReplaceBlock}
                    onToggleTask={handleToggleTask}
                    onChangeAlertType={handleChangeAlertType}
                    onUpdateSectionLens={handleUpdateSectionLens}
                    onPatchTable={wrappedPatchTable}
                    onUpdateGridView={handleUpdateGridView}
                    onPatchStructuredSection={wrappedPatchStructuredSection}
                    onUpdateCardView={handleUpdateCardView}
                    onAppendTemplate={wrappedAppendTemplate}
                    renderInlineDataGrid={renderInlineDataGrid}
                    renderInlineCards={renderInlineCards}
                  />
                );
              })}
            </div>
          )}
        </article>
      </div>
    );
  }
);
