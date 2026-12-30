import React, {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
  useState
} from "react";
import {
  BlockKind,
  type BlockID
} from "../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import {
  UIStatePatch,
  type GridViewConfig
} from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import type {
  ActiveSurfaceHandle,
  DocumentEditorProps,
  PropertiesSlotProps
} from "../shell/surfaceContracts.ts";
import type { BlockProseEditorHandle } from "./BlockProseEditor.tsx";
import { BlockRenderer } from "./BlockRenderer.tsx";
import type { SectionLensMode } from "./SectionLensPill.tsx";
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
      onUpdateUIState,
      onPasteClipboardImage,
      renderPropertiesPanel,
      renderInlineDataGrid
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
    const revisionRef = useRef(revision);
    const focusedBlockIdRef = useRef(focusedBlockId);
    const editingBlockIdRef = useRef(editingBlockId);
    const blocksRef = useRef(blocks);

    sessionIdRef.current = sessionId;
    revisionRef.current = revision;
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

    const handleReplaceBlock = useCallback(
      async (blockId: BlockID, nextMarkdown: string) => {
        await onReplaceBlockMarkdown(
          sessionIdRef.current,
          revisionRef.current,
          blockId,
          nextMarkdown
        );
      },
      [onReplaceBlockMarkdown]
    );

    const handleToggleTask = useCallback(
      async (taskBlockId: BlockID, checked: boolean) => {
        await onToggleTask(sessionIdRef.current, revisionRef.current, taskBlockId, checked);
      },
      [onToggleTask]
    );

    const handleChangeAlertType = useCallback(
      async (blockId: BlockID, alertType: string) => {
        await onChangeAlertType(
          sessionIdRef.current,
          revisionRef.current,
          blockId,
          alertType
        );
      },
      [onChangeAlertType]
    );

    const handleUpdateSectionLens = useCallback(
      (tableKey: string, mode: SectionLensMode) => {
        const value = mode === "datagrid" ? "datagrid" : "";
        void onUpdateUIState(
          sessionIdRef.current,
          new UIStatePatch({
            sectionLenses: {
              [tableKey]: value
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
            await onReplaceBlockMarkdown(
              sessionIdRef.current,
              revisionRef.current,
              targetBlock.ID,
              nextRaw
            );
            return;
          }
        }
        await onAppendTemplate(sessionIdRef.current, revisionRef.current, markdownText);
      },
      [onAppendTemplate, onReplaceBlockMarkdown, readOnly]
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
      const tasks: Array<Promise<void>> = [];
      if (propertiesRef.current) {
        tasks.push(propertiesRef.current.flush());
      }
      if (activeBlockEditorRef.current) {
        tasks.push(activeBlockEditorRef.current.flush());
      }
      for (const handle of inlineGridHandlesRef.current.values()) {
        tasks.push(handle.flush());
      }
      for (const handle of widgetHandlesRef.current.values()) {
        tasks.push(handle.flush());
      }
      await Promise.all(tasks);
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
        if (blocks.length === 0) return;
        e.preventDefault();
        const currentIdx = focusedBlockId
          ? blocks.findIndex((b) => b.ID === focusedBlockId)
          : -1;
        let nextIdx: number;
        if (e.key === "ArrowDown") {
          nextIdx = currentIdx < 0 ? 0 : Math.min(blocks.length - 1, currentIdx + 1);
        } else {
          nextIdx = currentIdx < 0 ? blocks.length - 1 : Math.max(0, currentIdx - 1);
        }
        focusBlockElement(blocks[nextIdx].ID);
        return;
      }

      if (e.key === "Enter" && focusedBlockId && !readOnly) {
        const block = blocks.find((b) => b.ID === focusedBlockId);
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
                onPatchFrontmatter,
                onReplaceFrontmatterRaw: onReplaceBlockMarkdown,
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
                  onClick={() => void onAppendTemplate(sessionId, revision, "Đoạn văn mới")}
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
                    tableIndex={currentTableIdx}
                    sectionLenses={uiState?.sectionLenses ?? {}}
                    gridViews={uiState?.gridViews ?? {}}
                    isFocused={focusedBlockId === block.ID}
                    isEditing={editingBlockId === block.ID}
                    readOnly={readOnly}
                    isSyncHighlighted={isSyncHighlighted}
                    highlight={highlight}
                    activeEditorRef={activeBlockEditorRef}
                    inlineGridRef={isTable ? getInlineGridRef(`table#${currentTableIdx}`) : undefined}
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
                    onPatchTable={onPatchTable}
                    onUpdateGridView={handleUpdateGridView}
                    renderInlineDataGrid={renderInlineDataGrid}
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
