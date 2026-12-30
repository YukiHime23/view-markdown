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
  type Block,
  type BlockID,
  type ParsedDocument
} from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { SessionViewDTO } from "../../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import type { DocumentUIState } from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import {
  KanbanAddColumnRequest,
  KanbanAddTaskRequest,
  KanbanMoveRequest
} from "../../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import {
  BlockProseEditor,
  type BlockProseEditorHandle
} from "../../editor/BlockProseEditor.tsx";
import { InlineMarkdownView } from "../../editor/InlineMarkdownView.tsx";
import type {
  ActiveSurfaceHandle,
  SurfaceHighlightState
} from "../../shell/surfaceContracts.ts";
import {
  buildKanbanBoardModel,
  filterKanbanCards,
  formatHeadingReplacement,
  type KanbanCardView,
  type KanbanColumnView
} from "./kanbanModel.ts";
import "./kanban.css";

export const KANBAN_VIRTUALIZE_THRESHOLD = 150;
export const KANBAN_CARD_SLOT_HEIGHT = 88;
export const KANBAN_OVERSCAN_CARDS = 8;
export const KANBAN_FALLBACK_VIEWPORT_HEIGHT = 600;

export interface KanbanBoardSurfaceProps {
  mode?: "full" | "inline";
  sessionId: string;
  revision: number;
  document: ParsedDocument | null;
  kanbanHeadingLv: number;
  scopeAnchorHeadingId?: BlockID;
  readOnly?: boolean;
  highlight?: SurfaceHighlightState;
  onMoveKanbanTask: (
    sessionId: string,
    baseRev: number,
    req: KanbanMoveRequest
  ) => Promise<SessionViewDTO | null | void>;
  onAddKanbanTask: (
    sessionId: string,
    baseRev: number,
    req: KanbanAddTaskRequest
  ) => Promise<SessionViewDTO | null | void>;
  onAddKanbanColumn: (
    sessionId: string,
    baseRev: number,
    req: KanbanAddColumnRequest
  ) => Promise<SessionViewDTO | null | void>;
  onToggleTask: (
    sessionId: string,
    baseRev: number,
    taskBlockId: BlockID,
    checked: boolean
  ) => Promise<SessionViewDTO | null | void>;
  onReplaceBlockMarkdown: (
    sessionId: string,
    baseRev: number,
    blockId: BlockID,
    rawMarkdown: string
  ) => Promise<SessionViewDTO | null | void>;
  onUpdateKanbanHeadingLv: (
    sessionId: string,
    level: number
  ) => Promise<DocumentUIState | null | void>;
}

interface MouseDragState {
  taskId: BlockID;
  sourceColId: BlockID;
  sourceRealIdx: number;
}

interface DropTargetState {
  colId: BlockID;
  visibleIdx: number;
}

interface KeyboardDragState {
  taskId: BlockID;
  title: string;
  sourceColIdx: number;
  sourceRealIdx: number;
  sourceVisibleIdx: number;
  targetColIdx: number;
  targetVisibleIdx: number;
}

function renderColumnNoteBlock(block: Block, sessionId: string): React.ReactNode {
  switch (block.Kind) {
    case BlockKind.BlockKindHeading: {
      const text = block.Heading?.Text || block.RawMarkdown.replace(/^#{1,6}\s+/, "").trim();
      return (
        <div key={block.ID} className="kanban-note-heading">
          <InlineMarkdownView text={text} sessionId={sessionId} />
        </div>
      );
    }
    case BlockKind.BlockKindParagraph:
      return (
        <p key={block.ID} className="kanban-note-paragraph">
          <InlineMarkdownView text={block.RawMarkdown} sessionId={sessionId} />
        </p>
      );
    case BlockKind.BlockKindBlockquote:
      return (
        <blockquote key={block.ID} className="kanban-note-blockquote">
          <InlineMarkdownView
            text={block.RawMarkdown
              .split(/\r?\n/)
              .map((line) => line.replace(/^\s{0,3}>\s?/, ""))
              .join("\n")}
            sessionId={sessionId}
          />
        </blockquote>
      );
    case BlockKind.BlockKindAlert:
      return (
        <div
          key={block.ID}
          className={`kanban-note-alert is-${(block.Alert?.AlertType || "NOTE").toLowerCase()}`}
        >
          <span className="kanban-note-alert-type">
            {block.Alert?.AlertType || "NOTE"}
          </span>
          <span className="kanban-note-alert-body">
            <InlineMarkdownView
              text={block.Alert?.Body || block.RawMarkdown}
              sessionId={sessionId}
            />
          </span>
        </div>
      );
    case BlockKind.BlockKindCodeBlock:
    case BlockKind.BlockKindMathBlock:
    case BlockKind.BlockKindRawHTML:
      return (
        <pre key={block.ID} className="kanban-note-code">
          <code>{block.RawMarkdown.trim()}</code>
        </pre>
      );
    case BlockKind.BlockKindTable:
      return (
        <div key={block.ID} className="kanban-note-table-summary">
          Bảng ({block.Table?.Headers?.length ?? 0} cột ·{" "}
          {block.Table?.Rows?.length ?? 0} hàng)
        </div>
      );
    default:
      return (
        <div key={block.ID} className="kanban-note-paragraph">
          <InlineMarkdownView text={block.RawMarkdown.trim()} sessionId={sessionId} />
        </div>
      );
  }
}

export const KanbanBoardSurface = forwardRef<
  ActiveSurfaceHandle,
  KanbanBoardSurfaceProps
>(function KanbanBoardSurface(
  {
    mode = "full",
    sessionId,
    revision,
    document,
    kanbanHeadingLv,
    scopeAnchorHeadingId,
    readOnly = false,
    highlight,
    onMoveKanbanTask,
    onAddKanbanTask,
    onAddKanbanColumn,
    onToggleTask,
    onReplaceBlockMarkdown,
    onUpdateKanbanHeadingLv
  },
  ref
) {
  const model = useMemo(
    () => buildKanbanBoardModel(document, kanbanHeadingLv, scopeAnchorHeadingId),
    [document, kanbanHeadingLv, scopeAnchorHeadingId]
  );

  const [quickFilter, setQuickFilter] = useState<string>("");
  const [expandedCards, setExpandedCards] = useState<Record<string, boolean>>({});
  const [editingCardId, setEditingCardId] = useState<BlockID | null>(null);

  const [editingColId, setEditingColId] = useState<BlockID | null>(null);
  const [colTitleDraft, setColTitleDraft] = useState<string>("");

  const [addingTaskColId, setAddingTaskColId] = useState<BlockID | null>(null);
  const [newTaskTitle, setNewTaskTitle] = useState<string>("");

  const [addingColumn, setAddingColumn] = useState<boolean>(false);
  const [newColumnTitle, setNewColumnTitle] = useState<string>("");

  const [mouseDrag, setMouseDrag] = useState<MouseDragState | null>(null);
  const [dropTarget, setDropTarget] = useState<DropTargetState | null>(null);
  const [keyboardDrag, setKeyboardDrag] = useState<KeyboardDragState | null>(null);
  const [liveAnnouncement, setLiveAnnouncement] = useState<string>("");

  const [colScrollTops, setColScrollTops] = useState<Record<string, number>>({});
  const [colViewportHeights, setColViewportHeights] = useState<Record<string, number>>({});

  const boardRootRef = useRef<HTMLDivElement | null>(null);
  const activeCardEditorRef = useRef<BlockProseEditorHandle | null>(null);
  const colInputRef = useRef<HTMLInputElement | null>(null);
  const newTaskInputRef = useRef<HTMLInputElement | null>(null);
  const newColumnInputRef = useRef<HTMLInputElement | null>(null);
  const colListRefs = useRef<Map<BlockID, HTMLDivElement>>(new Map());
  const cardElementRefs = useRef<Map<BlockID, HTMLDivElement>>(new Map());
  const commitQueueRef = useRef<Promise<void>>(Promise.resolve());

  // Refs for deterministic flush()
  const revisionRef = useRef(revision);
  revisionRef.current = revision;
  const sessionIdRef = useRef(sessionId);
  sessionIdRef.current = sessionId;
  const editingColRef = useRef<{ id: BlockID; draft: string; col: KanbanColumnView | null } | null>(
    null
  );
  const addingTaskRef = useRef<{ colId: BlockID; title: string } | null>(null);
  const addingColumnRef = useRef<{ active: boolean; title: string }>({
    active: false,
    title: ""
  });
  const colTitleCancelledRef = useRef<boolean>(false);

  const visibleCardsByCol = useMemo(() => {
    const map = new Map<BlockID, KanbanCardView[]>();
    for (const col of model.columns) {
      map.set(col.headingBlockId, filterKanbanCards(col.cards, quickFilter));
    }
    return map;
  }, [model.columns, quickFilter]);

  editingColRef.current = editingColId
    ? {
        id: editingColId,
        draft: colTitleDraft,
        col: model.columns.find((c) => c.headingBlockId === editingColId) ?? null
      }
    : null;
  addingTaskRef.current = addingTaskColId
    ? { colId: addingTaskColId, title: newTaskTitle }
    : null;
  addingColumnRef.current = { active: addingColumn, title: newColumnTitle };

  const enqueueMutation = useCallback((task: () => Promise<unknown>): Promise<void> => {
    const next = commitQueueRef.current.then(
      async () => {
        await task();
      },
      async () => {
        await task();
      }
    );
    commitQueueRef.current = next.catch(() => {});
    return next;
  }, []);

  // Reset transient editing states when session switches
  useEffect(() => {
    setEditingCardId(null);
    setEditingColId(null);
    setAddingTaskColId(null);
    setAddingColumn(false);
    setMouseDrag(null);
    setDropTarget(null);
    setKeyboardDrag(null);
  }, [sessionId]);

  useEffect(() => {
    if (editingColId && colInputRef.current) {
      colInputRef.current.focus();
      colInputRef.current.select();
    }
  }, [editingColId]);

  useEffect(() => {
    if (addingTaskColId && newTaskInputRef.current) {
      newTaskInputRef.current.focus();
    }
  }, [addingTaskColId]);

  useEffect(() => {
    if (addingColumn && newColumnInputRef.current) {
      newColumnInputRef.current.focus();
    }
  }, [addingColumn]);

  // Measure column scroll viewports for EC-10 virtualization
  useEffect(() => {
    if (typeof ResizeObserver === "undefined") return;
    const observers: ResizeObserver[] = [];

    for (const col of model.columns) {
      const el = colListRefs.current.get(col.headingBlockId);
      if (!el) continue;
      const update = () => {
        const h = el.clientHeight > 0 ? el.clientHeight : KANBAN_FALLBACK_VIEWPORT_HEIGHT;
        setColViewportHeights((prev) =>
          prev[col.headingBlockId] === h
            ? prev
            : { ...prev, [col.headingBlockId]: h }
        );
      };
      update();
      const ro = new ResizeObserver(update);
      ro.observe(el);
      observers.push(ro);
    }

    return () => {
      for (const ro of observers) ro.disconnect();
    };
  }, [model.columns]);

  const resolvedEffectiveLevel = useMemo(() => {
    if (kanbanHeadingLv > 0) return kanbanHeadingLv;
    if (model.autoDetectedLevel > 0) return model.autoDetectedLevel;
    return 2;
  }, [kanbanHeadingLv, model.autoDetectedLevel]);

  const commitColumnTitle = useCallback(
    async (col: KanbanColumnView | null, nextTitle: string) => {
      setEditingColId(null);
      if (!col || readOnly) return;
      const trimmed = nextTitle.replace(/[\r\n]+/g, " ").trim();
      if (!trimmed || trimmed === col.title) return;
      const replacement = formatHeadingReplacement(
        col.headingBlock,
        col.level,
        trimmed
      );
      await enqueueMutation(() =>
        onReplaceBlockMarkdown(
          sessionIdRef.current,
          revisionRef.current,
          col.headingBlockId,
          replacement
        )
      );
    },
    [enqueueMutation, onReplaceBlockMarkdown, readOnly]
  );

  const commitNewTask = useCallback(
    async (colId: BlockID, rawTitle: string) => {
      const title = rawTitle.replace(/[\r\n]+/g, " ").trim();
      setAddingTaskColId(null);
      setNewTaskTitle("");
      if (!title || readOnly) return;
      const col = model.columns.find((c) => c.headingBlockId === colId);
      const targetIndex = col ? col.cards.length : -1;
      await enqueueMutation(() =>
        onAddKanbanTask(
          sessionIdRef.current,
          revisionRef.current,
          new KanbanAddTaskRequest({
            targetHeadingBlockId: colId,
            title,
            targetIndex,
            headingLevel: kanbanHeadingLv
          })
        )
      );
    },
    [enqueueMutation, kanbanHeadingLv, model.columns, onAddKanbanTask, readOnly]
  );

  const commitNewColumn = useCallback(
    async (rawTitle: string) => {
      const title = rawTitle.replace(/[\r\n]+/g, " ").trim();
      setAddingColumn(false);
      setNewColumnTitle("");
      if (!title || readOnly) return;
      const lastCol = model.columns[model.columns.length - 1];
      const afterHeadingBlockId = lastCol?.headingBlockId ?? "";
      await enqueueMutation(() =>
        onAddKanbanColumn(
          sessionIdRef.current,
          revisionRef.current,
          new KanbanAddColumnRequest({
            afterHeadingBlockId,
            level: resolvedEffectiveLevel,
            title
          })
        )
      );
    },
    [
      enqueueMutation,
      model.columns,
      onAddKanbanColumn,
      readOnly,
      resolvedEffectiveLevel
    ]
  );

  const flushPendingEdits = useCallback(async () => {
    if (activeCardEditorRef.current) {
      await activeCardEditorRef.current.flush();
      setEditingCardId(null);
    }

    const colEdit = editingColRef.current;
    if (colEdit && !colTitleCancelledRef.current) {
      await commitColumnTitle(colEdit.col, colEdit.draft);
    }

    const taskDraft = addingTaskRef.current;
    if (taskDraft && taskDraft.title.trim()) {
      await commitNewTask(taskDraft.colId, taskDraft.title);
    } else if (taskDraft) {
      setAddingTaskColId(null);
      setNewTaskTitle("");
    }

    const colDraft = addingColumnRef.current;
    if (colDraft.active && colDraft.title.trim()) {
      await commitNewColumn(colDraft.title);
    } else if (colDraft.active) {
      setAddingColumn(false);
      setNewColumnTitle("");
    }

    await commitQueueRef.current;
  }, [commitColumnTitle, commitNewColumn, commitNewTask]);

  useImperativeHandle(
    ref,
    () => ({
      flush: flushPendingEdits,
      focus: () => {
        boardRootRef.current?.focus();
      }
    }),
    [flushPendingEdits]
  );

  const mapVisibleIndexToRealIndex = useCallback(
    (col: KanbanColumnView, visibleCards: KanbanCardView[], visibleIdx: number): number => {
      if (visibleIdx <= 0) {
        if (visibleCards.length === 0) return col.cards.length;
        const firstReal = col.cards.findIndex(
          (c) => c.task.ID === visibleCards[0].task.ID
        );
        return firstReal >= 0 ? firstReal : 0;
      }
      if (visibleIdx >= visibleCards.length) {
        return col.cards.length;
      }
      const anchor = visibleCards[visibleIdx];
      const realIdx = col.cards.findIndex((c) => c.task.ID === anchor.task.ID);
      return realIdx >= 0 ? realIdx : col.cards.length;
    },
    []
  );

  const executeMoveTask = useCallback(
    (
      taskId: BlockID,
      sourceColId: BlockID,
      sourceRealIdx: number,
      targetCol: KanbanColumnView,
      visibleDropIdx: number
    ) => {
      if (readOnly) return;
      const targetVisibleCards = visibleCardsByCol.get(targetCol.headingBlockId) ?? targetCol.cards;
      const targetRealIndex = mapVisibleIndexToRealIndex(
        targetCol,
        targetVisibleCards,
        visibleDropIdx
      );

      if (
        sourceColId === targetCol.headingBlockId &&
        (targetRealIndex === sourceRealIdx || targetRealIndex === sourceRealIdx + 1)
      ) {
        return;
      }

      void enqueueMutation(() =>
        onMoveKanbanTask(
          sessionIdRef.current,
          revisionRef.current,
          new KanbanMoveRequest({
            taskBlockId: taskId,
            targetHeadingBlockId: targetCol.headingBlockId,
            targetIndex: targetRealIndex,
            headingLevel: kanbanHeadingLv
          })
        )
      );
    },
    [
      enqueueMutation,
      kanbanHeadingLv,
      mapVisibleIndexToRealIndex,
      onMoveKanbanTask,
      readOnly,
      visibleCardsByCol
    ]
  );

  const handleMouseDragStart = useCallback(
    (
      e: React.DragEvent<HTMLDivElement>,
      card: KanbanCardView,
      col: KanbanColumnView
    ) => {
      if (readOnly || editingCardId === card.task.ID) {
        e.preventDefault();
        return;
      }
      const sourceRealIdx = col.cards.findIndex((c) => c.task.ID === card.task.ID);
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", card.task.ID);
      setKeyboardDrag(null);
      setMouseDrag({
        taskId: card.task.ID,
        sourceColId: col.headingBlockId,
        sourceRealIdx
      });
    },
    [editingCardId, readOnly]
  );

  const handleCardDragOver = useCallback(
    (
      e: React.DragEvent<HTMLDivElement>,
      colId: BlockID,
      visibleIdx: number
    ) => {
      if (!mouseDrag || readOnly) return;
      e.preventDefault();
      e.stopPropagation();
      e.dataTransfer.dropEffect = "move";
      const rect = e.currentTarget.getBoundingClientRect();
      const afterMidpoint = e.clientY > rect.top + rect.height / 2;
      const nextVisibleIdx = afterMidpoint ? visibleIdx + 1 : visibleIdx;
      setDropTarget((prev) =>
        prev && prev.colId === colId && prev.visibleIdx === nextVisibleIdx
          ? prev
          : { colId, visibleIdx: nextVisibleIdx }
      );
    },
    [mouseDrag, readOnly]
  );

  const handleColumnDragOver = useCallback(
    (
      e: React.DragEvent<HTMLElement>,
      colId: BlockID,
      visibleCount: number
    ) => {
      if (!mouseDrag || readOnly) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      setDropTarget((prev) =>
        prev && prev.colId === colId && prev.visibleIdx === visibleCount
          ? prev
          : { colId, visibleIdx: visibleCount }
      );
    },
    [mouseDrag, readOnly]
  );

  const handleColumnDrop = useCallback(
    (e: React.DragEvent<HTMLElement>, targetCol: KanbanColumnView) => {
      if (!mouseDrag || readOnly) return;
      e.preventDefault();
      e.stopPropagation();
      const targetVisibleCards =
        visibleCardsByCol.get(targetCol.headingBlockId) ?? targetCol.cards;
      const dropVisibleIdx =
        dropTarget && dropTarget.colId === targetCol.headingBlockId
          ? dropTarget.visibleIdx
          : targetVisibleCards.length;

      executeMoveTask(
        mouseDrag.taskId,
        mouseDrag.sourceColId,
        mouseDrag.sourceRealIdx,
        targetCol,
        dropVisibleIdx
      );
      setMouseDrag(null);
      setDropTarget(null);
    },
    [dropTarget, executeMoveTask, mouseDrag, readOnly, visibleCardsByCol]
  );

  const handleMouseDragEnd = useCallback(() => {
    setMouseDrag(null);
    setDropTarget(null);
  }, []);

  const handleCardKeyDown = useCallback(
    (
      e: React.KeyboardEvent<HTMLDivElement>,
      card: KanbanCardView,
      col: KanbanColumnView,
      colIdx: number,
      visibleIdx: number
    ) => {
      // Only handle keyboard D&D when the card container itself has focus.
      if (e.target !== e.currentTarget || readOnly) return;

      const isGrabbed = keyboardDrag?.taskId === card.task.ID;

      if (e.key === " ") {
        e.preventDefault();
        e.stopPropagation();

        if (!keyboardDrag) {
          const sourceRealIdx = col.cards.findIndex((c) => c.task.ID === card.task.ID);
          setMouseDrag(null);
          setDropTarget(null);
          setKeyboardDrag({
            taskId: card.task.ID,
            title: card.task.Text,
            sourceColIdx: colIdx,
            sourceRealIdx,
            sourceVisibleIdx: visibleIdx,
            targetColIdx: colIdx,
            targetVisibleIdx: visibleIdx
          });
          setLiveAnnouncement(
            `Đã nhấc thẻ "${card.task.Text}" ở cột "${col.title}". Dùng phím mũi tên để chọn vị trí, Enter hoặc Space để thả, Escape để hủy.`
          );
          return;
        }

        if (isGrabbed) {
          const targetCol = model.columns[keyboardDrag.targetColIdx];
          if (targetCol) {
            const sourceCol = model.columns[keyboardDrag.sourceColIdx];
            executeMoveTask(
              keyboardDrag.taskId,
              sourceCol?.headingBlockId ?? col.headingBlockId,
              keyboardDrag.sourceRealIdx,
              targetCol,
              keyboardDrag.targetVisibleIdx
            );
            setLiveAnnouncement(
              `Đã thả thẻ "${keyboardDrag.title}" vào cột "${targetCol.title}" tại vị trí ${keyboardDrag.targetVisibleIdx + 1}.`
            );
          }
          setKeyboardDrag(null);
        }
        return;
      }

      if (!isGrabbed || !keyboardDrag) return;

      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        setKeyboardDrag(null);
        setLiveAnnouncement(`Đã hủy di chuyển thẻ "${card.task.Text}".`);
        return;
      }

      if (e.key === "Enter") {
        e.preventDefault();
        e.stopPropagation();
        const targetCol = model.columns[keyboardDrag.targetColIdx];
        if (targetCol) {
          const sourceCol = model.columns[keyboardDrag.sourceColIdx];
          executeMoveTask(
            keyboardDrag.taskId,
            sourceCol?.headingBlockId ?? col.headingBlockId,
            keyboardDrag.sourceRealIdx,
            targetCol,
            keyboardDrag.targetVisibleIdx
          );
          setLiveAnnouncement(
            `Đã thả thẻ "${keyboardDrag.title}" vào cột "${targetCol.title}" tại vị trí ${keyboardDrag.targetVisibleIdx + 1}.`
          );
        }
        setKeyboardDrag(null);
        return;
      }

      if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
        e.preventDefault();
        e.stopPropagation();
        const delta = e.key === "ArrowLeft" ? -1 : 1;
        const nextColIdx = Math.max(
          0,
          Math.min(model.columns.length - 1, keyboardDrag.targetColIdx + delta)
        );
        if (nextColIdx === keyboardDrag.targetColIdx) return;
        const targetCol = model.columns[nextColIdx];
        const targetVisibleCards =
          visibleCardsByCol.get(targetCol.headingBlockId) ?? targetCol.cards;
        const nextVisibleIdx = Math.min(
          keyboardDrag.targetVisibleIdx,
          targetVisibleCards.length
        );
        setKeyboardDrag({
          ...keyboardDrag,
          targetColIdx: nextColIdx,
          targetVisibleIdx: nextVisibleIdx
        });
        setLiveAnnouncement(
          `Đang nhắm cột "${targetCol.title}", vị trí ${nextVisibleIdx + 1} trên ${targetVisibleCards.length + 1}.`
        );
        return;
      }

      if (e.key === "ArrowUp" || e.key === "ArrowDown") {
        e.preventDefault();
        e.stopPropagation();
        const targetCol = model.columns[keyboardDrag.targetColIdx];
        if (!targetCol) return;
        const targetVisibleCards =
          visibleCardsByCol.get(targetCol.headingBlockId) ?? targetCol.cards;
        const maxSlot = targetVisibleCards.length;
        const sameCol = keyboardDrag.targetColIdx === keyboardDrag.sourceColIdx;
        const noOpSlot = keyboardDrag.sourceVisibleIdx + 1;

        let nextSlot = keyboardDrag.targetVisibleIdx;
        if (e.key === "ArrowUp") {
          nextSlot = Math.max(0, nextSlot - 1);
          if (sameCol && nextSlot === noOpSlot) {
            nextSlot = Math.max(0, nextSlot - 1);
          }
        } else {
          nextSlot = Math.min(maxSlot, nextSlot + 1);
          if (sameCol && nextSlot === noOpSlot) {
            nextSlot = Math.min(maxSlot, nextSlot + 1);
          }
        }
        if (nextSlot === keyboardDrag.targetVisibleIdx) return;
        setKeyboardDrag({
          ...keyboardDrag,
          targetVisibleIdx: nextSlot
        });
        setLiveAnnouncement(
          `Cột "${targetCol.title}", vị trí chèn ${nextSlot + 1}.`
        );
      }
    },
    [executeMoveTask, keyboardDrag, model.columns, readOnly, visibleCardsByCol]
  );

  const isBoardSyncFlashing =
    highlight != null &&
    highlight.revision === revision &&
    !highlight.blockId;

  const activeDropColId =
    dropTarget?.colId ??
    (keyboardDrag
      ? model.columns[keyboardDrag.targetColIdx]?.headingBlockId ?? null
      : null);
  const activeDropVisibleIdx =
    dropTarget?.visibleIdx ?? (keyboardDrag ? keyboardDrag.targetVisibleIdx : -1);

  const autoOptionLabel =
    model.autoDetectedLevel > 0
      ? `Tự động (H${model.autoDetectedLevel})`
      : "Tự động";

  return (
    <div
      ref={boardRootRef}
      tabIndex={-1}
      className={`kanban-board-surface ${
        mode === "inline" ? "is-inline" : "is-full"
      } ${isBoardSyncFlashing ? "is-sync-flash" : ""}`}
      data-testid={
        mode === "inline"
          ? `inline-kanban-surface-${scopeAnchorHeadingId ?? "cluster"}`
          : "kanban-board-surface"
      }
    >
      {/* Screen reader live announcement for keyboard drag-and-drop */}
      <div
        className="kanban-sr-only"
        aria-live="polite"
        aria-atomic="true"
        data-testid="kanban-live-region"
      >
        {liveAnnouncement}
      </div>

      {/* Board Toolbar */}
      <div className="kanban-toolbar" role="toolbar" aria-label="Thanh công cụ Kanban">
        <div className="kanban-toolbar-group">
          <label className="kanban-level-label">
            <span>Cấp Heading:</span>
            <select
              className="kanban-level-select"
              aria-label="Chọn cấp Heading cho cột Kanban"
              value={kanbanHeadingLv}
              onChange={(e) => {
                const nextLv = Number.parseInt(e.target.value, 10);
                if (!Number.isNaN(nextLv)) {
                  void flushPendingEdits().then(() =>
                    onUpdateKanbanHeadingLv(sessionId, nextLv)
                  );
                }
              }}
              data-testid="kanban-heading-level-select"
            >
              <option value={0}>{autoOptionLabel}</option>
              <option value={1}>H1</option>
              <option value={2}>H2</option>
              <option value={3}>H3</option>
              <option value={4}>H4</option>
            </select>
          </label>

          {kanbanHeadingLv > 0 && (
            <span
              className="mdui-pill mdui-pill-sidecar"
              title="Độ sâu Heading Kanban chỉ lưu trong Sidecar SQLite"
              data-testid="kanban-sidecar-level-badge"
            >
              Cấp H{kanbanHeadingLv} (Sidecar)
            </span>
          )}

          <div className="kanban-search-wrap">
            <input
              type="text"
              className="kanban-search-input"
              value={quickFilter}
              onChange={(e) => setQuickFilter(e.target.value)}
              placeholder="Lọc thẻ Kanban..."
              aria-label="Lọc thẻ Kanban"
              data-testid="kanban-quick-filter"
            />
            {quickFilter && (
              <button
                type="button"
                className="kanban-search-clear"
                aria-label="Xóa bộ lọc thẻ"
                onClick={() => setQuickFilter("")}
              >
                ×
              </button>
            )}
          </div>
        </div>

        <div className="kanban-toolbar-group">
          <span className="kanban-summary-count tabular-nums">
            {model.columns.length} cột · {model.totalCardCount} thẻ
          </span>

          {addingColumn ? (
            <form
              className="kanban-inline-add-col"
              onSubmit={(e) => {
                e.preventDefault();
                void commitNewColumn(newColumnTitle);
              }}
            >
              <input
                ref={newColumnInputRef}
                type="text"
                className="kanban-inline-input"
                value={newColumnTitle}
                onChange={(e) => setNewColumnTitle(e.target.value)}
                placeholder={`Tên cột (H${resolvedEffectiveLevel})...`}
                aria-label="Tên cột Kanban mới"
                onKeyDown={(e) => {
                  if (e.key === "Escape") {
                    e.preventDefault();
                    setAddingColumn(false);
                    setNewColumnTitle("");
                  }
                }}
                data-testid="kanban-new-column-input"
              />
              <button
                type="submit"
                className="mdui-btn mdui-btn-sm mdui-btn-primary"
                disabled={readOnly || !newColumnTitle.trim()}
                data-testid="kanban-new-column-submit"
              >
                Thêm
              </button>
              <button
                type="button"
                className="mdui-btn mdui-btn-sm"
                onClick={() => {
                  setAddingColumn(false);
                  setNewColumnTitle("");
                }}
              >
                Hủy
              </button>
            </form>
          ) : (
            <button
              type="button"
              className="mdui-btn mdui-btn-sm"
              disabled={readOnly}
              onClick={() => setAddingColumn(true)}
              data-testid="kanban-add-column-btn"
            >
              + Thêm cột
            </button>
          )}
        </div>
      </div>

      {/* Explicit Heading Level Empty Guard */}
      {model.columns.length === 0 && kanbanHeadingLv > 0 ? (
        <div className="kanban-explicit-empty" data-testid="kanban-explicit-level-empty">
          <p className="kanban-explicit-empty-title">
            Không tìm thấy cột Kanban ở cấp H{kanbanHeadingLv}
          </p>
          <p className="kanban-explicit-empty-desc">
            Chọn cấp Heading khác trên thanh công cụ, thêm cột H{kanbanHeadingLv} mới,
            hoặc quay về chế độ Tự động.
          </p>
          <div className="kanban-explicit-empty-actions">
            <button
              type="button"
              className="mdui-btn mdui-btn-primary mdui-btn-sm"
              onClick={() => void onUpdateKanbanHeadingLv(sessionId, 0)}
              data-testid="kanban-back-to-auto-btn"
            >
              Quay về Tự động
            </button>
            {!readOnly && !addingColumn && (
              <button
                type="button"
                className="mdui-btn mdui-btn-sm"
                onClick={() => setAddingColumn(true)}
              >
                + Thêm cột H{kanbanHeadingLv}
              </button>
            )}
          </div>
        </div>
      ) : (
        /* Columns Horizontal Board */
        <div
          className="kanban-board-scroll"
          role="region"
          aria-label="Các cột bảng Kanban"
        >
          {model.columns.map((col, colIdx) => {
            const visibleCards =
              visibleCardsByCol.get(col.headingBlockId) ?? col.cards;
            const totalVisible = visibleCards.length;
            const isColEditing = editingColId === col.headingBlockId;
            const isColDropTarget = activeDropColId === col.headingBlockId;

            const isColSyncFlash =
              highlight != null &&
              highlight.revision === revision &&
              highlight.blockId === col.headingBlockId;

            // Virtualization (EC-10) when visible cards > 150
            const shouldVirtualize = totalVisible > KANBAN_VIRTUALIZE_THRESHOLD;
            const scrollTop = colScrollTops[col.headingBlockId] ?? 0;
            const vpHeight =
              colViewportHeights[col.headingBlockId] ?? KANBAN_FALLBACK_VIEWPORT_HEIGHT;

            let startIdx = 0;
            let endIdx = totalVisible;
            let topSpacerHeight = 0;
            let bottomSpacerHeight = 0;

            if (shouldVirtualize) {
              const maxScroll = Math.max(
                0,
                totalVisible * KANBAN_CARD_SLOT_HEIGHT - vpHeight
              );
              const clampedScroll = Math.min(scrollTop, maxScroll);
              const firstVisible = Math.floor(clampedScroll / KANBAN_CARD_SLOT_HEIGHT);
              const visibleCount = Math.ceil(vpHeight / KANBAN_CARD_SLOT_HEIGHT);
              startIdx = Math.max(0, firstVisible - KANBAN_OVERSCAN_CARDS);
              endIdx = Math.min(
                totalVisible,
                firstVisible + visibleCount + KANBAN_OVERSCAN_CARDS
              );
              topSpacerHeight = startIdx * KANBAN_CARD_SLOT_HEIGHT;
              bottomSpacerHeight = Math.max(
                0,
                (totalVisible - endIdx) * KANBAN_CARD_SLOT_HEIGHT
              );
            }

            const renderedCards = visibleCards.slice(startIdx, endIdx);

            return (
              <section
                key={col.headingBlockId}
                className={`kanban-column ${
                  isColDropTarget ? "is-drop-target" : ""
                } ${isColSyncFlash ? "is-sync-flash" : ""}`}
                aria-label={`Cột ${col.title}`}
                data-column-id={col.headingBlockId}
                data-testid={`kanban-column-${colIdx}`}
                onDragOver={(e) => handleColumnDragOver(e, col.headingBlockId, totalVisible)}
                onDrop={(e) => handleColumnDrop(e, col)}
              >
                {/* Column Header */}
                <header className="kanban-column-header">
                  {isColEditing ? (
                    <input
                      ref={colInputRef}
                      type="text"
                      className="kanban-column-title-input"
                      value={colTitleDraft}
                      aria-label={`Đổi tên cột ${col.title}`}
                      onChange={(e) => setColTitleDraft(e.target.value)}
                      onBlur={() => {
                        if (colTitleCancelledRef.current) {
                          colTitleCancelledRef.current = false;
                          setEditingColId(null);
                          return;
                        }
                        void commitColumnTitle(col, colTitleDraft);
                      }}
                      onKeyDown={(e) => {
                        if (e.key === "Enter") {
                          e.preventDefault();
                          void commitColumnTitle(col, colTitleDraft);
                        } else if (e.key === "Escape") {
                          e.preventDefault();
                          colTitleCancelledRef.current = true;
                          setEditingColId(null);
                        }
                      }}
                      data-testid={`kanban-col-title-input-${colIdx}`}
                    />
                  ) : (
                    <div className="kanban-column-title-row">
                      <h3
                        className="kanban-column-title"
                        title={
                          readOnly
                            ? col.title
                            : `${col.title} (Nhấp đúp để đổi tên cột)`
                        }
                        onDoubleClick={() => {
                          if (readOnly) return;
                          colTitleCancelledRef.current = false;
                          setEditingColId(col.headingBlockId);
                          setColTitleDraft(col.title);
                        }}
                      >
                        <InlineMarkdownView text={col.title} sessionId={sessionId} />
                      </h3>
                      {!readOnly && (
                        <button
                          type="button"
                          className="kanban-col-edit-btn"
                          aria-label={`Sửa tên cột ${col.title}`}
                          title="Sửa tên cột"
                          onClick={() => {
                            colTitleCancelledRef.current = false;
                            setEditingColId(col.headingBlockId);
                            setColTitleDraft(col.title);
                          }}
                        >
                          ✎
                        </button>
                      )}
                    </div>
                  )}

                  <span
                    className="kanban-column-count tabular-nums"
                    title={
                      quickFilter
                        ? `${totalVisible} thẻ khớp / ${col.cards.length} thẻ`
                        : `${col.cards.length} thẻ`
                    }
                    data-testid={`kanban-col-count-${colIdx}`}
                  >
                    {quickFilter ? `${totalVisible}/${col.cards.length}` : col.cards.length}
                  </span>
                </header>

                {/* Header Note Box (EC-01) */}
                {col.headerNoteBlocks.length > 0 && (
                  <aside
                    className="kanban-note-box kanban-header-note"
                    aria-label="Ghi chú cột"
                    data-testid={`kanban-header-note-${colIdx}`}
                  >
                    <div className="kanban-note-label">Ghi chú cột</div>
                    <div className="kanban-note-content">
                      {col.headerNoteBlocks.map((blk) =>
                        renderColumnNoteBlock(blk, sessionId)
                      )}
                    </div>
                  </aside>
                )}

                {/* Cards Scroll List */}
                <div
                  ref={(el) => {
                    if (el) {
                      colListRefs.current.set(col.headingBlockId, el);
                    } else {
                      colListRefs.current.delete(col.headingBlockId);
                    }
                  }}
                  className="kanban-cards-list"
                  role="list"
                  aria-label={`Thẻ trong cột ${col.title}`}
                  onScroll={(e) => {
                    if (!shouldVirtualize) return;
                    const nextTop = e.currentTarget.scrollTop;
                    setColScrollTops((prev) =>
                      prev[col.headingBlockId] === nextTop
                        ? prev
                        : { ...prev, [col.headingBlockId]: nextTop }
                    );
                  }}
                >
                  {topSpacerHeight > 0 && (
                    <div
                      className="kanban-virtual-spacer"
                      style={{ height: `${topSpacerHeight}px` }}
                      aria-hidden="true"
                    />
                  )}

                  {renderedCards.map((card, localIdx) => {
                    const visibleIdx = startIdx + localIdx;
                    const isExpanded = Boolean(expandedCards[card.task.ID]);
                    const isEditingCard = editingCardId === card.task.ID;
                    const isMouseDragging = mouseDrag?.taskId === card.task.ID;
                    const isKbGrabbed = keyboardDrag?.taskId === card.task.ID;
                    const isDragging = isMouseDragging || isKbGrabbed;
                    const isCardSyncFlash =
                      highlight != null &&
                      highlight.revision === revision &&
                      highlight.blockId === card.task.ID;

                    const showDropBefore =
                      isColDropTarget && activeDropVisibleIdx === visibleIdx;

                    return (
                      <React.Fragment key={card.task.ID}>
                        {showDropBefore && (
                          <div
                            className="kanban-drop-marker"
                            data-testid="kanban-drop-marker"
                            aria-hidden="true"
                          />
                        )}

                        <div
                          ref={(el) => {
                            if (el) {
                              cardElementRefs.current.set(card.task.ID, el);
                            } else {
                              cardElementRefs.current.delete(card.task.ID);
                            }
                          }}
                          role="listitem"
                          tabIndex={0}
                          draggable={!readOnly && !isEditingCard}
                          aria-grabbed={readOnly ? undefined : isKbGrabbed}
                          aria-label={`Thẻ ${card.task.Text}, cột ${col.title}${
                            card.subtaskTotalCount > 0
                              ? `, ${card.subtaskDoneCount} trên ${card.subtaskTotalCount} mục con hoàn thành`
                              : ""
                          }`}
                          className={`kanban-card ${
                            isDragging ? "is-dragging" : ""
                          } ${card.task.Checked ? "is-done" : ""} ${
                            isCardSyncFlash ? "is-sync-flash" : ""
                          }`}
                          data-task-id={card.task.ID}
                          data-testid={`kanban-card-${card.task.ID}`}
                          onDragStart={(e) => handleMouseDragStart(e, card, col)}
                          onDragOver={(e) =>
                            handleCardDragOver(e, col.headingBlockId, visibleIdx)
                          }
                          onDrop={(e) => handleColumnDrop(e, col)}
                          onDragEnd={handleMouseDragEnd}
                          onKeyDown={(e) =>
                            handleCardKeyDown(e, card, col, colIdx, visibleIdx)
                          }
                        >
                          <div className="kanban-card-main">
                            <input
                              type="checkbox"
                              className="kanban-card-checkbox"
                              checked={card.task.Checked}
                              disabled={readOnly}
                              aria-label={`Đánh dấu hoàn thành ${card.task.Text}`}
                              onChange={(e) => {
                                e.stopPropagation();
                                const nextChecked = e.target.checked;
                                void enqueueMutation(() =>
                                  onToggleTask(
                                    sessionId,
                                    revision,
                                    card.task.ID,
                                    nextChecked
                                  )
                                );
                              }}
                              onClick={(e) => e.stopPropagation()}
                            />

                            <div
                              className={`kanban-card-title ${
                                card.task.Checked ? "is-done" : ""
                              }`}
                            >
                              <InlineMarkdownView
                                text={card.task.Text}
                                sessionId={sessionId}
                              />
                            </div>

                            {!readOnly && (
                              <span
                                className="kanban-card-drag-handle"
                                title="Kéo thả hoặc nhấn Space để di chuyển bằng bàn phím"
                                aria-hidden="true"
                              >
                                ⋮⋮
                              </span>
                            )}
                          </div>

                          <div className="kanban-card-meta">
                            {card.subtaskTotalCount > 0 && (
                              <span
                                className="kanban-subtask-badge tabular-nums"
                                title="Số mục con đã hoàn thành"
                                data-testid={`kanban-subtask-badge-${card.task.ID}`}
                              >
                                {card.subtaskDoneCount}/{card.subtaskTotalCount}
                              </span>
                            )}

                            <div className="kanban-card-actions">
                              {(card.subtaskTotalCount > 0 || !readOnly) && (
                                <button
                                  type="button"
                                  className="kanban-card-action-btn"
                                  aria-expanded={isExpanded}
                                  onClick={(e) => {
                                    e.stopPropagation();
                                    setExpandedCards((prev) => ({
                                      ...prev,
                                      [card.task.ID]: !prev[card.task.ID]
                                    }));
                                  }}
                                  data-testid={`kanban-card-expand-${card.task.ID}`}
                                >
                                  {isExpanded ? "Thu gọn" : "Chi tiết"}
                                </button>
                              )}

                              {!readOnly && (
                                <button
                                  type="button"
                                  className="kanban-card-action-btn"
                                  onClick={(e) => {
                                    e.stopPropagation();
                                    setExpandedCards((prev) => ({
                                      ...prev,
                                      [card.task.ID]: true
                                    }));
                                    setEditingCardId(card.task.ID);
                                  }}
                                  data-testid={`kanban-card-edit-${card.task.ID}`}
                                >
                                  Sửa
                                </button>
                              )}
                            </div>
                          </div>

                          {/* Expandable Detail: child subtasks & card markdown editor */}
                          {(isExpanded || isEditingCard) && (
                            <div
                              className="kanban-card-detail"
                              onClick={(e) => e.stopPropagation()}
                              data-testid={`kanban-card-detail-${card.task.ID}`}
                            >
                              {card.subtasks.length > 0 && !isEditingCard && (
                                <ul className="kanban-subtask-list">
                                  {card.subtasks.map((sub) => (
                                    <li
                                      key={sub.item.ID}
                                      className="kanban-subtask-item"
                                      style={{
                                        paddingLeft: `${Math.max(0, sub.depth - 1) * 12}px`
                                      }}
                                    >
                                      <label className="kanban-subtask-label">
                                        <input
                                          type="checkbox"
                                          checked={sub.item.Checked}
                                          disabled={readOnly}
                                          onChange={(e) => {
                                            const nextChecked = e.target.checked;
                                            void enqueueMutation(() =>
                                              onToggleTask(
                                                sessionId,
                                                revision,
                                                sub.item.ID,
                                                nextChecked
                                              )
                                            );
                                          }}
                                        />
                                        <span
                                          className={
                                            sub.item.Checked
                                              ? "kanban-subtask-text is-done"
                                              : "kanban-subtask-text"
                                          }
                                        >
                                          <InlineMarkdownView
                                            text={sub.item.Text}
                                            sessionId={sessionId}
                                          />
                                        </span>
                                      </label>
                                    </li>
                                  ))}
                                </ul>
                              )}

                              {isEditingCard && (
                                <div className="kanban-card-editor-wrap">
                                  <BlockProseEditor
                                    ref={activeCardEditorRef}
                                    blockId={card.task.ID}
                                    initialMarkdown={card.rawMarkdown}
                                    readOnly={readOnly}
                                    onReplaceBlock={async (id, nextMd) => {
                                      await onReplaceBlockMarkdown(
                                        sessionIdRef.current,
                                        revisionRef.current,
                                        id,
                                        nextMd
                                      );
                                    }}
                                    onClose={() => setEditingCardId(null)}
                                  />
                                </div>
                              )}
                            </div>
                          )}
                        </div>
                      </React.Fragment>
                    );
                  })}

                  {isColDropTarget && activeDropVisibleIdx >= totalVisible && (
                    <div
                      className="kanban-drop-marker"
                      data-testid="kanban-drop-marker"
                      aria-hidden="true"
                    />
                  )}

                  {bottomSpacerHeight > 0 && (
                    <div
                      className="kanban-virtual-spacer"
                      style={{ height: `${bottomSpacerHeight}px` }}
                      aria-hidden="true"
                    />
                  )}

                  {totalVisible === 0 && (
                    <div className="kanban-col-empty-hint">
                      {quickFilter ? "Không khớp thẻ nào" : "Chưa có thẻ nào"}
                    </div>
                  )}
                </div>

                {/* + Thêm thẻ Inline Composer */}
                {!readOnly && (
                  <div className="kanban-add-task-wrap">
                    {addingTaskColId === col.headingBlockId ? (
                      <form
                        className="kanban-add-task-form"
                        onSubmit={(e) => {
                          e.preventDefault();
                          void commitNewTask(col.headingBlockId, newTaskTitle);
                        }}
                      >
                        <input
                          ref={newTaskInputRef}
                          type="text"
                          className="kanban-inline-input"
                          value={newTaskTitle}
                          onChange={(e) => setNewTaskTitle(e.target.value)}
                          placeholder="Nhập tiêu đề thẻ..."
                          aria-label={`Thêm thẻ vào cột ${col.title}`}
                          onKeyDown={(e) => {
                            if (e.key === "Escape") {
                              e.preventDefault();
                              setAddingTaskColId(null);
                              setNewTaskTitle("");
                            }
                          }}
                          data-testid={`kanban-add-task-input-${colIdx}`}
                        />
                        <div className="kanban-add-task-actions">
                          <button
                            type="submit"
                            className="mdui-btn mdui-btn-sm mdui-btn-primary"
                            disabled={!newTaskTitle.trim()}
                            data-testid={`kanban-add-task-submit-${colIdx}`}
                          >
                            Thêm thẻ
                          </button>
                          <button
                            type="button"
                            className="mdui-btn mdui-btn-sm"
                            onClick={() => {
                              setAddingTaskColId(null);
                              setNewTaskTitle("");
                            }}
                          >
                            Hủy
                          </button>
                        </div>
                      </form>
                    ) : (
                      <button
                        type="button"
                        className="kanban-add-task-btn"
                        onClick={() => {
                          setAddingTaskColId(col.headingBlockId);
                          setNewTaskTitle("");
                        }}
                        data-testid={`kanban-add-task-btn-${colIdx}`}
                      >
                        + Thêm thẻ
                      </button>
                    )}
                  </div>
                )}

                {/* Footer Note Box (EC-01) */}
                {col.footerNoteBlocks.length > 0 && (
                  <aside
                    className="kanban-note-box kanban-footer-note"
                    aria-label="Ghi chú cuối cột"
                    data-testid={`kanban-footer-note-${colIdx}`}
                  >
                    <div className="kanban-note-label">Ghi chú cuối cột</div>
                    <div className="kanban-note-content">
                      {col.footerNoteBlocks.map((blk) =>
                        renderColumnNoteBlock(blk, sessionId)
                      )}
                    </div>
                  </aside>
                )}
              </section>
            );
          })}
        </div>
      )}
    </div>
  );
});
