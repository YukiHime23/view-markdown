import React, { useEffect, useRef, useState, type ReactNode } from "react";
import {
  BlockKind,
  TableAlign,
  type Block,
  type BlockID,
  type ParsedDocument,
  type TaskItem
} from "../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { CardViewConfig } from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import type {
  ActiveSurfaceHandle,
  InlineCardsSlotProps,
  InlineGridSlotProps,
  SurfaceHighlightState
} from "../shell/surfaceContracts.ts";
import { BlockProseEditor, type BlockProseEditorHandle } from "./BlockProseEditor.tsx";
import { InlineMarkdownView } from "./InlineMarkdownView.tsx";
import { SectionLensPill, type SectionLensMode } from "./SectionLensPill.tsx";
import { AlertWidget } from "./widgets/AlertWidget.tsx";
import { MathWidget } from "./widgets/MathWidget.tsx";
import { MermaidWidget } from "./widgets/MermaidWidget.tsx";
import { RawHtmlPassthroughWidget } from "./widgets/RawHtmlPassthroughWidget.tsx";

export interface BlockRendererProps {
  block: Block;
  sessionId: string;
  revision: number;
  document?: ParsedDocument | null;
  tableIndex?: number;
  kanbanClusterKey?: string;
  sectionLenses: Record<string, string | undefined>;
  gridViews: Record<string, InlineGridSlotProps["gridConfig"]>;
  cardViews?: { [_ in string]?: CardViewConfig };
  isFocused: boolean;
  isEditing: boolean;
  readOnly?: boolean;
  isSyncHighlighted?: boolean;
  highlight?: SurfaceHighlightState;
  activeEditorRef?: React.RefObject<BlockProseEditorHandle>;
  inlineGridRef?: React.Ref<ActiveSurfaceHandle>;
  inlineCardsRef?: React.Ref<ActiveSurfaceHandle>;
  widgetRef?: React.Ref<ActiveSurfaceHandle>;
  onFocusBlock: (blockId: BlockID) => void;
  onStartEdit: (blockId: BlockID) => void;
  onStopEdit: () => void;
  onReplaceBlock: (blockId: BlockID, nextMarkdown: string) => Promise<void> | void;
  onToggleTask: (taskBlockId: BlockID, checked: boolean) => Promise<void> | void;
  onChangeAlertType?: (blockId: BlockID, alertType: string) => Promise<void> | void;
  onUpdateSectionLens: (sectionKey: string, mode: SectionLensMode) => void;
  onPatchTable: InlineGridSlotProps["onPatchTable"];
  onUpdateGridView: InlineGridSlotProps["onUpdateGridView"];
  onPatchStructuredSection?: InlineCardsSlotProps["onPatchStructuredSection"];
  onUpdateCardView?: InlineCardsSlotProps["onUpdateCardView"];
  onAppendTemplate?: InlineCardsSlotProps["onAppendTemplate"];
  renderInlineDataGrid?: (props: InlineGridSlotProps) => ReactNode;
  renderInlineCards?: (props: InlineCardsSlotProps) => ReactNode;
  renderInlineMath?: (latex: string, key: string) => ReactNode;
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

    const matchedTask = isTask && taskCursor < flatTasks.length ? flatTasks[taskCursor++] : undefined;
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
    target.closest(
      "a, button, input, select, textarea, label, [data-section-lens-pill], [data-inline-datagrid], [data-inline-cards], [data-inline-kanban], [data-block-editor]"
    )
  );
}

export const BlockRenderer: React.FC<BlockRendererProps> = ({
  block,
  sessionId,
  revision,
  document = null,
  tableIndex = 0,
  kanbanClusterKey,
  sectionLenses,
  gridViews,
  cardViews,
  isFocused,
  isEditing,
  readOnly = false,
  isSyncHighlighted = false,
  highlight,
  activeEditorRef,
  inlineGridRef,
  inlineCardsRef,
  widgetRef,
  onFocusBlock,
  onStartEdit,
  onStopEdit,
  onReplaceBlock,
  onToggleTask,
  onChangeAlertType,
  onUpdateSectionLens,
  onPatchTable,
  onUpdateGridView,
  onPatchStructuredSection,
  onUpdateCardView,
  onAppendTemplate,
  renderInlineDataGrid,
  renderInlineCards,
  renderInlineMath
}) => {
  const [copied, setCopied] = useState(false);
  const copyTimerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
    };
  }, []);

  const handleCopyCode = async (e: React.MouseEvent, codeText: string) => {
    e.stopPropagation();
    try {
      if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(codeText);
      }
      setCopied(true);
      if (copyTimerRef.current !== null) {
        window.clearTimeout(copyTimerRef.current);
      }
      copyTimerRef.current = window.setTimeout(() => {
        setCopied(false);
        copyTimerRef.current = null;
      }, 1500);
    } catch {
      // Ignore clipboard permission errors in non-secure environments.
    }
  };

  const isWidgetBlock =
    block.Kind === BlockKind.BlockKindAlert ||
    block.Kind === BlockKind.BlockKindMathBlock ||
    block.Kind === BlockKind.BlockKindRawHTML ||
    (block.Kind === BlockKind.BlockKindCodeBlock && Boolean(block.Code?.IsMermaid)) ||
    (block.Kind === BlockKind.BlockKindUnknown && block.IsPassthrough);

  const handleBlockClick = (e: React.MouseEvent<HTMLDivElement>) => {
    onFocusBlock(block.ID);
    if (readOnly || isEditing || isWidgetBlock) return;
    if (isInteractiveTarget(e.target)) return;
    if (
      block.Kind === BlockKind.BlockKindHeading ||
      block.Kind === BlockKind.BlockKindParagraph ||
      block.Kind === BlockKind.BlockKindBlockquote ||
      block.Kind === BlockKind.BlockKindList ||
      block.Kind === BlockKind.BlockKindCodeBlock
    ) {
      onStartEdit(block.ID);
    }
  };

  const renderTaskTreeFromModel = (items: TaskItem[], ordered: boolean): ReactNode => {
    const ListTag = ordered ? "ol" : "ul";
    return (
      <ListTag className="mdui-doc-list has-tasks">
        {items.map((item) => (
          <li key={item.ID} className="mdui-doc-task-item">
            <label className="mdui-doc-task-label">
              <input
                type="checkbox"
                className="mdui-doc-task-checkbox"
                checked={item.Checked}
                disabled={readOnly}
                onChange={(e) => {
                  e.stopPropagation();
                  void onToggleTask(item.ID, e.target.checked);
                }}
              />
              <span className={item.Checked ? "mdui-doc-task-text is-checked" : "mdui-doc-task-text"}>
                <InlineMarkdownView
                  text={item.Text}
                  sessionId={sessionId}
                  renderInlineMath={renderInlineMath}
                />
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

  const renderListNodes = (nodes: ListTreeNode[], ordered: boolean, keyPrefix: string): ReactNode => {
    const ListTag = ordered ? "ol" : "ul";
    const hasTasks = nodes.some((n) => n.line.isTask);
    return (
      <ListTag className={`mdui-doc-list${hasTasks ? " has-tasks" : ""}`}>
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
                    disabled={readOnly}
                    onChange={(e) => {
                      e.stopPropagation();
                      void onToggleTask(taskId, e.target.checked);
                    }}
                  />
                  <span className={isChecked ? "mdui-doc-task-text is-checked" : "mdui-doc-task-text"}>
                    <InlineMarkdownView
                      text={itemText}
                      sessionId={sessionId}
                      renderInlineMath={renderInlineMath}
                    />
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
              <InlineMarkdownView
                text={itemText}
                sessionId={sessionId}
                renderInlineMath={renderInlineMath}
              />
              {node.children.length > 0
                ? renderListNodes(node.children, childOrdered, itemKey)
                : null}
            </li>
          );
        })}
      </ListTag>
    );
  };

  const renderContent = (): ReactNode => {
    if (isEditing && !isWidgetBlock) {
      return (
        <BlockProseEditor
          ref={activeEditorRef}
          blockId={block.ID}
          initialMarkdown={block.RawMarkdown}
          readOnly={readOnly}
          onReplaceBlock={onReplaceBlock}
          onClose={onStopEdit}
        />
      );
    }

    switch (block.Kind) {
      case BlockKind.BlockKindHeading: {
        const level = Math.min(6, Math.max(1, block.Heading?.Level ?? 1));
        const text = block.Heading?.Text || stripHeadingSyntax(block.RawMarkdown);
        const Tag = `h${level}` as "h1" | "h2" | "h3" | "h4" | "h5" | "h6";
        const headingEl = (
          <Tag className={`mdui-doc-heading mdui-doc-h${level}`}>
            <InlineMarkdownView
              text={text}
              sessionId={sessionId}
              renderInlineMath={renderInlineMath}
            />
          </Tag>
        );
        if (!kanbanClusterKey) {
          return headingEl;
        }
        return (
          <div
            className="mdui-doc-kanban-anchor"
            data-kanban-cluster-key={kanbanClusterKey}
          >
            <div
              className="mdui-doc-kanban-pill-anchor"
              data-section-lens-pill="true"
            >
              <SectionLensPill
                sectionKey={kanbanClusterKey}
                kind="kanban"
                activeMode="wysiwyg"
                onChange={(mode) => onUpdateSectionLens(kanbanClusterKey, mode)}
              />
            </div>
            {headingEl}
          </div>
        );
      }

      case BlockKind.BlockKindParagraph:
        return (
          <p className="mdui-doc-paragraph">
            <InlineMarkdownView
              text={block.RawMarkdown}
              sessionId={sessionId}
              renderInlineMath={renderInlineMath}
            />
          </p>
        );

      case BlockKind.BlockKindBlockquote: {
        const quoteText = stripBlockquotePrefix(block.RawMarkdown);
        return (
          <blockquote className="mdui-doc-blockquote">
            <InlineMarkdownView
              text={quoteText}
              sessionId={sessionId}
              renderInlineMath={renderInlineMath}
            />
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
          <ul className="mdui-doc-list">
            <li className="mdui-doc-list-item">
              <InlineMarkdownView
                text={block.RawMarkdown}
                sessionId={sessionId}
                renderInlineMath={renderInlineMath}
              />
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
                disabled={readOnly}
                onChange={(e) => {
                  e.stopPropagation();
                  void onToggleTask(block.ID, e.target.checked);
                }}
              />
              <span className="mdui-doc-task-text">
                <InlineMarkdownView
                  text={block.RawMarkdown.replace(/^\s*[-*+]\s+\[[ xX]\]\s*/, "")}
                  sessionId={sessionId}
                  renderInlineMath={renderInlineMath}
                />
              </span>
            </label>
          </div>
        );

      case BlockKind.BlockKindCodeBlock: {
        if (block.Code?.IsMermaid) {
          return (
            <MermaidWidget
              ref={widgetRef}
              block={block}
              readOnly={readOnly}
              onReplaceBlock={onReplaceBlock}
            />
          );
        }
        const lang = block.Code?.Language || "text";
        const codeText = extractCodeContent(block);
        return (
          <div
            className="mdui-doc-code-frame"
            data-is-mermaid={block.Code?.IsMermaid ? "true" : undefined}
          >
            <div className="mdui-doc-code-header">
              <span className="mdui-doc-code-lang">{lang}</span>
              <button
                type="button"
                className="mdui-doc-code-copy"
                aria-label="Sao chép mã"
                onClick={(e) => void handleCopyCode(e, codeText)}
              >
                {copied ? "Đã chép" : "Sao chép"}
              </button>
            </div>
            <pre className="mdui-doc-code-pre">
              <code>{codeText}</code>
            </pre>
          </div>
        );
      }

      case BlockKind.BlockKindThematicBreak:
        return <hr className="mdui-doc-hr" />;

      case BlockKind.BlockKindTable: {
        const tableKey = `table#${tableIndex}`;
        const rawMode = sectionLenses[tableKey];
        const activeMode: SectionLensMode =
          rawMode === "datagrid"
            ? "datagrid"
            : rawMode === "cards"
              ? "cards"
              : "wysiwyg";
        const table = block.Table;
        const extraSet = new Set(table?.ExtraCells ?? []);

        return (
          <div
            className="mdui-doc-table-wrap"
            data-table-key={tableKey}
            data-testid={`doc-table-${tableIndex}`}
          >
            <div
              className={`mdui-doc-table-pill-anchor${activeMode !== "wysiwyg" ? " is-inline-active" : ""}`}
              data-section-lens-pill="true"
            >
              <SectionLensPill
                sectionKey={tableKey}
                tableKey={tableKey}
                kind="table"
                activeMode={activeMode}
                onChange={(mode) => onUpdateSectionLens(tableKey, mode)}
              />
            </div>

            {activeMode === "datagrid" && renderInlineDataGrid ? (
              <div data-inline-datagrid="true">
                {renderInlineDataGrid({
                  sessionId,
                  revision,
                  block,
                  tableIndex,
                  gridConfig: gridViews[tableKey],
                  readOnly,
                  highlight,
                  onPatchTable,
                  onUpdateGridView,
                  surfaceRef: inlineGridRef
                } as InlineGridSlotProps & { surfaceRef?: React.Ref<ActiveSurfaceHandle> })}
              </div>
            ) : activeMode === "cards" && renderInlineCards ? (
              <div data-inline-cards="true" className="mdui-doc-inline-cards">
                {renderInlineCards({
                  sessionId,
                  revision,
                  document,
                  sourceKey: tableKey,
                  cardViews,
                  readOnly,
                  highlight,
                  surfaceRef: inlineCardsRef,
                  onPatchTable,
                  onPatchStructuredSection:
                    onPatchStructuredSection ?? (async () => null),
                  onUpdateCardView: onUpdateCardView ?? (async () => null),
                  onAppendTemplate: onAppendTemplate ?? (async () => null)
                })}
              </div>
            ) : (
              <div className="mdui-doc-table-scroll">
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
                            renderInlineMath={renderInlineMath}
                          />
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {(table?.Rows ?? []).map((row, rowIdx) => {
                      const hasExtra = extraSet.has(rowIdx);
                      return (
                        <tr
                          key={rowIdx}
                          className={hasExtra ? "has-extra-cells" : undefined}
                        >
                          {(table?.Headers ?? []).map((_, colIdx) => (
                            <td
                              key={colIdx}
                              style={{ textAlign: mapTableAlign(table?.Alignments?.[colIdx]) }}
                            >
                              <InlineMarkdownView
                                text={formatCellDisplayText(row[colIdx] ?? "")}
                                sessionId={sessionId}
                                renderInlineMath={renderInlineMath}
                              />
                            </td>
                          ))}
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        );
      }

      case BlockKind.BlockKindAlert:
        return (
          <AlertWidget
            ref={widgetRef}
            block={block}
            sessionId={sessionId}
            readOnly={readOnly}
            onChangeAlertType={onChangeAlertType}
            onReplaceBlock={onReplaceBlock}
            renderInlineMath={renderInlineMath}
          />
        );

      case BlockKind.BlockKindMathBlock:
        return (
          <MathWidget
            ref={widgetRef}
            block={block}
            readOnly={readOnly}
            onReplaceBlock={onReplaceBlock}
          />
        );

      case BlockKind.BlockKindRawHTML:
        return (
          <RawHtmlPassthroughWidget
            block={block}
            sessionId={sessionId}
            readOnly={readOnly}
            onReplaceBlock={onReplaceBlock}
          />
        );

      case BlockKind.BlockKindUnknown:
        if (block.IsPassthrough) {
          return (
            <RawHtmlPassthroughWidget
              block={block}
              sessionId={sessionId}
              readOnly={readOnly}
              onReplaceBlock={onReplaceBlock}
            />
          );
        }
        return (
          <pre className="mdui-doc-unknown-block" data-block-kind={block.Kind}>
            <code>{block.RawMarkdown}</code>
          </pre>
        );

      default:
        return (
          <pre className="mdui-doc-unknown-block" data-block-kind={block.Kind}>
            <code>{block.RawMarkdown}</code>
          </pre>
        );
    }
  };

  const classNames = [
    "mdui-doc-block",
    `is-kind-${block.Kind}`,
    isFocused ? "is-focused" : "",
    isEditing ? "is-editing" : "",
    isSyncHighlighted ? "is-sync-flash" : ""
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <div
      className={classNames}
      data-block-id={block.ID}
      data-block-kind={block.Kind}
      data-sync-revision={isSyncHighlighted && highlight ? highlight.revision : undefined}
      tabIndex={0}
      onFocus={() => onFocusBlock(block.ID)}
      onClick={handleBlockClick}
    >
      {renderContent()}
    </div>
  );
};
