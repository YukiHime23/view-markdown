import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
  type ReactNode
} from "react";
import {
  BlockKind,
  TableAlign,
  type Block,
  type BlockID,
  type TaskItem
} from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { SessionViewDTO } from "../../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import {
  BlockProseEditor,
  type BlockProseEditorHandle
} from "../../editor/BlockProseEditor.tsx";
import { InlineMarkdownView } from "../../editor/InlineMarkdownView.tsx";
import { AlertWidget } from "../../editor/widgets/AlertWidget.tsx";
import { MathWidget } from "../../editor/widgets/MathWidget.tsx";
import { MermaidWidget } from "../../editor/widgets/MermaidWidget.tsx";
import { RawHtmlPassthroughWidget } from "../../editor/widgets/RawHtmlPassthroughWidget.tsx";
import type {
  ActiveSurfaceHandle,
  SurfaceHighlightState
} from "../../shell/surfaceContracts.ts";
import type { SlideViewItem } from "./slideModel.ts";

export interface SlideStageProps {
  sessionId: string;
  revision: number;
  slide: SlideViewItem;
  isPresenting: boolean;
  readOnly?: boolean;
  highlight?: SurfaceHighlightState;
  onReplaceBlockMarkdown: (
    sessionId: string,
    baseRev: number,
    blockId: BlockID,
    rawMarkdown: string
  ) => Promise<SessionViewDTO | null | void>;
  onToggleTask: (
    sessionId: string,
    baseRev: number,
    taskBlockId: BlockID,
    checked: boolean
  ) => Promise<SessionViewDTO | null | void>;
  onChangeAlertType?: (
    sessionId: string,
    baseRev: number,
    blockId: BlockID,
    alertType: string
  ) => Promise<SessionViewDTO | null | void>;
}

interface ParsedListLine {
  indent: number;
  ordered: boolean;
  text: string;
  isTask: boolean;
  checked: boolean;
}

interface ListTreeNode {
  line: ParsedListLine;
  taskItem?: TaskItem;
  children: ListTreeNode[];
}

function flattenTaskItems(items: TaskItem[]): TaskItem[] {
  const result: TaskItem[] = [];
  for (const item of items) {
    result.push(item);
    if (item.Children && item.Children.length > 0) {
      result.push(...flattenTaskItems(item.Children));
    }
  }
  return result;
}

function parseListTree(rawMarkdown: string, taskItems: TaskItem[]): ListTreeNode[] {
  const flatTasks = flattenTaskItems(taskItems);
  let taskCursor = 0;

  const rawLines = rawMarkdown.split(/\r?\n/);
  const rootNodes: ListTreeNode[] = [];
  const stack: ListTreeNode[] = [];

  for (const rawLine of rawLines) {
    const match = rawLine.match(/^(\s*)([-*+]|\d+[.)])\s+(.*)$/);
    if (!match) {
      if (stack.length > 0 && rawLine.trim().length > 0) {
        const last = stack[stack.length - 1];
        last.line.text = `${last.line.text}\n${rawLine.trim()}`;
      }
      continue;
    }

    const indent = match[1].replace(/\t/g, "  ").length;
    const marker = match[2];
    const ordered = /^\d/.test(marker);
    let body = match[3];

    const taskMatch = body.match(/^\[([ xX])\]\s*(.*)$/);
    const isTask = Boolean(taskMatch);
    const checked = taskMatch ? taskMatch[1].toLowerCase() === "x" : false;
    if (taskMatch) {
      body = taskMatch[2];
    }

    const matchedTask =
      isTask && taskCursor < flatTasks.length ? flatTasks[taskCursor++] : undefined;
    const node: ListTreeNode = {
      line: {
        indent,
        ordered,
        text: matchedTask ? matchedTask.Text : body,
        isTask,
        checked: matchedTask ? matchedTask.Checked : checked
      },
      taskItem: matchedTask,
      children: []
    };

    while (stack.length > 0 && stack[stack.length - 1].line.indent >= indent) {
      stack.pop();
    }
    if (stack.length === 0) {
      rootNodes.push(node);
    } else {
      stack[stack.length - 1].children.push(node);
    }
    stack.push(node);
  }

  return rootNodes;
}

function stripHeadingSyntax(rawMarkdown: string): string {
  const trimmed = rawMarkdown.trim();
  const atx = trimmed.match(/^#{1,6}\s+(.*?)(?:\s+#+\s*)?$/);
  if (atx) return atx[1];
  const lines = trimmed.split(/\r?\n/);
  if (lines.length >= 2 && /^(=+|-+)\s*$/.test(lines[1])) {
    return lines[0].trim();
  }
  return trimmed;
}

function stripBlockquotePrefix(rawMarkdown: string): string {
  return rawMarkdown
    .split(/\r?\n/)
    .map((line) => line.replace(/^\s{0,3}>\s?/, ""))
    .join("\n");
}

function extractCodeContent(block: Block): string {
  if (block.Code?.Content !== undefined && block.Code.Content !== "") {
    return block.Code.Content;
  }
  const lines = block.RawMarkdown.split(/\r?\n/);
  if (lines.length >= 2 && /^(\s*)(`{3,}|~{3,})/.test(lines[0])) {
    const endFence = lines[lines.length - 1].trim();
    const hasClosingFence = /^(`{3,}|~{3,})\s*$/.test(endFence);
    return lines.slice(1, hasClosingFence ? -1 : undefined).join("\n");
  }
  return block.Code?.Content ?? block.RawMarkdown;
}

function formatCellDisplayText(rawCell: string): string {
  return rawCell.replace(/\\\|/g, "|");
}

function mapTableAlign(align: TableAlign | undefined): "left" | "center" | "right" | undefined {
  switch (align) {
    case TableAlign.TableAlignLeft:
      return "left";
    case TableAlign.TableAlignCenter:
      return "center";
    case TableAlign.TableAlignRight:
      return "right";
    default:
      return undefined;
  }
}

function isInteractiveTarget(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return false;
  return Boolean(
    target.closest("a, button, input, select, textarea, label, [data-block-editor]")
  );
}

function isWidgetBlock(block: Block): boolean {
  return (
    block.Kind === BlockKind.BlockKindAlert ||
    block.Kind === BlockKind.BlockKindMathBlock ||
    block.Kind === BlockKind.BlockKindRawHTML ||
    (block.Kind === BlockKind.BlockKindCodeBlock && Boolean(block.Code?.IsMermaid)) ||
    (block.Kind === BlockKind.BlockKindUnknown && block.IsPassthrough)
  );
}

function isInlineEditableBlock(block: Block): boolean {
  if (isWidgetBlock(block)) return false;
  return (
    block.Kind === BlockKind.BlockKindHeading ||
    block.Kind === BlockKind.BlockKindParagraph ||
    block.Kind === BlockKind.BlockKindBlockquote ||
    block.Kind === BlockKind.BlockKindList ||
    block.Kind === BlockKind.BlockKindTaskItem ||
    block.Kind === BlockKind.BlockKindCodeBlock ||
    block.Kind === BlockKind.BlockKindTable
  );
}

export const SlideStage = forwardRef<ActiveSurfaceHandle, SlideStageProps>(
  function SlideStage(
    {
      sessionId,
      revision,
      slide,
      isPresenting,
      readOnly = false,
      highlight = null,
      onReplaceBlockMarkdown,
      onToggleTask,
      onChangeAlertType
    },
    ref
  ) {
    const stageRef = useRef<HTMLElement | null>(null);
    const activeEditorRef = useRef<BlockProseEditorHandle | null>(null);
    const widgetHandlesRef = useRef<Map<BlockID, ActiveSurfaceHandle>>(new Map());
    const widgetCallbacksRef = useRef<Map<BlockID, (inst: ActiveSurfaceHandle | null) => void>>(
      new Map()
    );

    const [editingBlockId, setEditingBlockId] = useState<BlockID | null>(null);
    const [flashActive, setFlashActive] = useState<boolean>(false);

    const sessionIdRef = useRef(sessionId);
    const revisionRef = useRef(revision);
    sessionIdRef.current = sessionId;
    revisionRef.current = revision;

    // Reset open block editor when switching sessions, slides, or entering presentation mode.
    useEffect(() => {
      setEditingBlockId(null);
    }, [sessionId, slide.index, isPresenting]);

    // Clear editing if the block was deleted externally.
    useEffect(() => {
      if (editingBlockId && !slide.blocks.some((b) => b.ID === editingBlockId)) {
        setEditingBlockId(null);
      }
    }, [editingBlockId, slide.blocks]);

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
      if (activeEditorRef.current) {
        tasks.push(activeEditorRef.current.flush());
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
          activeEditorRef.current?.insertTextAtCursor(text);
        },
        focus: () => {
          if (activeEditorRef.current) {
            activeEditorRef.current.focus();
            return;
          }
          stageRef.current?.focus();
        }
      }),
      [flush]
    );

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
        if (!onChangeAlertType) return;
        await onChangeAlertType(sessionIdRef.current, revisionRef.current, blockId, alertType);
      },
      [onChangeAlertType]
    );

    const effectiveReadOnly = readOnly || isPresenting;

    const renderTaskTreeFromModel = (items: TaskItem[], ordered: boolean): ReactNode => {
      const ListTag = ordered ? "ol" : "ul";
      return (
        <ListTag className="mdui-doc-list has-tasks slide-list">
          {items.map((item) => (
            <li key={item.ID} className="mdui-doc-task-item">
              <label className="mdui-doc-task-label">
                <input
                  type="checkbox"
                  className="mdui-doc-task-checkbox"
                  checked={item.Checked}
                  disabled={effectiveReadOnly}
                  onChange={(e) => {
                    e.stopPropagation();
                    void handleToggleTask(item.ID, e.target.checked);
                  }}
                />
                <span
                  className={
                    item.Checked ? "mdui-doc-task-text is-checked" : "mdui-doc-task-text"
                  }
                >
                  <InlineMarkdownView text={item.Text} sessionId={sessionId} />
                </span>
              </label>
              {item.Children && item.Children.length > 0
                ? renderTaskTreeFromModel(item.Children, ordered)
                : null}
            </li>
          ))}
        </ListTag>
      );
    };

    const renderListNodes = (
      nodes: ListTreeNode[],
      ordered: boolean,
      keyPrefix: string
    ): ReactNode => {
      const ListTag = ordered ? "ol" : "ul";
      const hasTasks = nodes.some((n) => n.line.isTask);
      return (
        <ListTag className={`mdui-doc-list slide-list${hasTasks ? " has-tasks" : ""}`}>
          {nodes.map((node, idx) => {
            const itemKey = `${keyPrefix}-${idx}`;
            const taskId = node.taskItem?.ID;
            const isChecked = node.taskItem ? node.taskItem.Checked : node.line.checked;
            const itemText = node.taskItem ? node.taskItem.Text : node.line.text;
            const childOrdered =
              node.children.length > 0 ? node.children[0].line.ordered : ordered;

            if (node.line.isTask && taskId) {
              return (
                <li key={taskId} className="mdui-doc-task-item">
                  <label className="mdui-doc-task-label">
                    <input
                      type="checkbox"
                      className="mdui-doc-task-checkbox"
                      checked={isChecked}
                      disabled={effectiveReadOnly}
                      onChange={(e) => {
                        e.stopPropagation();
                        void handleToggleTask(taskId, e.target.checked);
                      }}
                    />
                    <span
                      className={
                        isChecked ? "mdui-doc-task-text is-checked" : "mdui-doc-task-text"
                      }
                    >
                      <InlineMarkdownView text={itemText} sessionId={sessionId} />
                    </span>
                  </label>
                  {node.children.length > 0
                    ? renderListNodes(node.children, childOrdered, itemKey)
                    : null}
                </li>
              );
            }

            return (
              <li key={itemKey} className="mdui-doc-list-item">
                <InlineMarkdownView text={itemText} sessionId={sessionId} />
                {node.children.length > 0
                  ? renderListNodes(node.children, childOrdered, itemKey)
                  : null}
              </li>
            );
          })}
        </ListTag>
      );
    };

    const renderBlockContent = (block: Block, isPrimaryHeadline: boolean): ReactNode => {
      if (editingBlockId === block.ID && !effectiveReadOnly && !isWidgetBlock(block)) {
        return (
          <BlockProseEditor
            ref={activeEditorRef}
            blockId={block.ID}
            initialMarkdown={block.RawMarkdown}
            readOnly={effectiveReadOnly}
            onReplaceBlock={handleReplaceBlock}
            onClose={() => setEditingBlockId(null)}
          />
        );
      }

      switch (block.Kind) {
        case BlockKind.BlockKindHeading: {
          const level = Math.min(6, Math.max(1, block.Heading?.Level ?? 1));
          const text = block.Heading?.Text || stripHeadingSyntax(block.RawMarkdown);
          const Tag = `h${level}` as "h1" | "h2" | "h3" | "h4" | "h5" | "h6";
          const headingClass = isPrimaryHeadline
            ? "slide-headline"
            : `slide-subheading slide-h${level}`;
          return (
            <Tag className={headingClass}>
              <InlineMarkdownView text={text} sessionId={sessionId} />
            </Tag>
          );
        }

        case BlockKind.BlockKindParagraph:
          return (
            <p className="slide-paragraph">
              <InlineMarkdownView text={block.RawMarkdown} sessionId={sessionId} />
            </p>
          );

        case BlockKind.BlockKindBlockquote: {
          const quoteText = stripBlockquotePrefix(block.RawMarkdown);
          return (
            <blockquote className="slide-blockquote">
              <InlineMarkdownView text={quoteText} sessionId={sessionId} />
            </blockquote>
          );
        }

        case BlockKind.BlockKindList: {
          const ordered = Boolean(block.List?.Ordered);
          const taskItems = block.List?.TaskItems ?? [];
          const parsedNodes = parseListTree(block.RawMarkdown, taskItems);
          if (parsedNodes.length > 0) {
            return renderListNodes(parsedNodes, ordered, block.ID);
          }
          if (taskItems.length > 0) {
            return renderTaskTreeFromModel(taskItems, ordered);
          }
          return (
            <ul className="mdui-doc-list slide-list">
              <li className="mdui-doc-list-item">
                <InlineMarkdownView text={block.RawMarkdown} sessionId={sessionId} />
              </li>
            </ul>
          );
        }

        case BlockKind.BlockKindTaskItem:
          return (
            <div className="mdui-doc-task-item">
              <label className="mdui-doc-task-label">
                <input
                  type="checkbox"
                  className="mdui-doc-task-checkbox"
                  checked={/^\s*[-*+]\s+\[[xX]\]/.test(block.RawMarkdown)}
                  disabled={effectiveReadOnly}
                  onChange={(e) => {
                    e.stopPropagation();
                    void handleToggleTask(block.ID, e.target.checked);
                  }}
                />
                <span className="mdui-doc-task-text">
                  <InlineMarkdownView
                    text={block.RawMarkdown.replace(/^\s*[-*+]\s+\[[ xX]\]\s*/, "")}
                    sessionId={sessionId}
                  />
                </span>
              </label>
            </div>
          );

        case BlockKind.BlockKindCodeBlock: {
          if (block.Code?.IsMermaid) {
            return (
              <MermaidWidget
                ref={getWidgetRef(block.ID)}
                block={block}
                readOnly={effectiveReadOnly}
                onReplaceBlock={handleReplaceBlock}
              />
            );
          }
          const lang = block.Code?.Language || "text";
          const codeText = extractCodeContent(block);
          return (
            <div className="mdui-doc-code-frame slide-code-frame">
              <div className="mdui-doc-code-header">
                <span className="mdui-doc-code-lang">{lang}</span>
              </div>
              <pre className="mdui-doc-code-pre">
                <code>{codeText}</code>
              </pre>
            </div>
          );
        }

        case BlockKind.BlockKindTable: {
          const table = block.Table;
          const extraSet = new Set(table?.ExtraCells ?? []);
          return (
            <div className="mdui-doc-table-scroll slide-table-wrap">
              <table className="mdui-doc-table">
                <thead>
                  <tr>
                    {(table?.Headers ?? []).map((header, colIdx) => (
                      <th
                        key={colIdx}
                        style={{ textAlign: mapTableAlign(table?.Alignments?.[colIdx]) }}
                      >
                        <InlineMarkdownView
                          text={formatCellDisplayText(header)}
                          sessionId={sessionId}
                        />
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {(table?.Rows ?? []).map((row, rowIdx) => (
                    <tr
                      key={rowIdx}
                      className={extraSet.has(rowIdx) ? "has-extra-cells" : undefined}
                    >
                      {(table?.Headers ?? []).map((_, colIdx) => (
                        <td
                          key={colIdx}
                          style={{ textAlign: mapTableAlign(table?.Alignments?.[colIdx]) }}
                        >
                          <InlineMarkdownView
                            text={formatCellDisplayText(row[colIdx] ?? "")}
                            sessionId={sessionId}
                          />
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          );
        }

        case BlockKind.BlockKindAlert:
          return (
            <AlertWidget
              ref={getWidgetRef(block.ID)}
              block={block}
              sessionId={sessionId}
              readOnly={effectiveReadOnly}
              onChangeAlertType={onChangeAlertType ? handleChangeAlertType : undefined}
              onReplaceBlock={handleReplaceBlock}
            />
          );

        case BlockKind.BlockKindMathBlock:
          return (
            <MathWidget
              ref={getWidgetRef(block.ID)}
              block={block}
              readOnly={effectiveReadOnly}
              onReplaceBlock={handleReplaceBlock}
            />
          );

        case BlockKind.BlockKindRawHTML:
          return (
            <RawHtmlPassthroughWidget
              block={block}
              sessionId={sessionId}
              readOnly={effectiveReadOnly}
              onReplaceBlock={handleReplaceBlock}
            />
          );

        case BlockKind.BlockKindThematicBreak:
          return <hr className="mdui-doc-hr" />;

        case BlockKind.BlockKindUnknown:
          if (block.IsPassthrough) {
            return (
              <RawHtmlPassthroughWidget
                block={block}
                sessionId={sessionId}
                readOnly={effectiveReadOnly}
                onReplaceBlock={handleReplaceBlock}
              />
            );
          }
          return (
            <pre className="mdui-doc-unknown-block">
              <code>{block.RawMarkdown}</code>
            </pre>
          );

        default:
          return (
            <pre className="mdui-doc-unknown-block">
              <code>{block.RawMarkdown}</code>
            </pre>
          );
      }
    };

    let headlineAssigned = false;

    return (
      <div className="slide-stage-viewport">
        <article
          ref={stageRef}
          className={`slide-stage${isPresenting ? " is-presenting" : ""}`}
          data-testid="slide-stage"
          data-slide-index={slide.index}
          tabIndex={-1}
          aria-label={`Slide ${slide.slideNumberLabel}: ${slide.title}`}
        >
          {slide.blocks.length === 0 ? (
            <div className="slide-stage-empty" data-testid="slide-empty-content">
              <p>Slide {slide.slideNumberLabel} hiện chưa có khối nội dung nào.</p>
            </div>
          ) : (
            <div className="slide-stage-blocks">
              {slide.blocks.map((block) => {
                let isPrimaryHeadline = false;
                if (!headlineAssigned && block.Kind === BlockKind.BlockKindHeading) {
                  headlineAssigned = true;
                  isPrimaryHeadline = true;
                }

                const editable = !effectiveReadOnly && isInlineEditableBlock(block);
                const isEditing = editingBlockId === block.ID && !effectiveReadOnly;
                const isSyncHighlighted =
                  flashActive &&
                  Boolean(highlight) &&
                  (highlight?.blockId === block.ID ||
                    (!highlight?.blockId && highlight?.revision === revision));

                const blockClass = [
                  "slide-block",
                  editable ? "is-editable" : "",
                  isEditing ? "is-editing" : "",
                  isSyncHighlighted ? "is-sync-flash" : ""
                ]
                  .filter(Boolean)
                  .join(" ");

                return (
                  <div
                    key={block.ID}
                    className={blockClass}
                    data-block-id={block.ID}
                    data-block-kind={block.Kind}
                    onClick={(e) => {
                      if (!editable || isEditing) return;
                      if (isInteractiveTarget(e.target)) return;
                      e.stopPropagation();
                      setEditingBlockId(block.ID);
                    }}
                  >
                    {renderBlockContent(block, isPrimaryHeadline)}
                  </div>
                );
              })}
            </div>
          )}

          <div className="slide-stage-footer tabular-nums" aria-hidden="true">
            {slide.slideNumberLabel}
          </div>
        </article>
      </div>
    );
  }
);
