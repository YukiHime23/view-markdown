import React, { useEffect, useMemo, useRef, useState } from "react";
import type { Block, BlockID } from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import { sanitizeRawHtml } from "../../security/sanitize.ts";

export interface RawHtmlPassthroughWidgetProps {
  block: Block;
  sessionId: string;
  readOnly?: boolean;
  onReplaceBlock: (blockId: BlockID, nextMarkdown: string) => Promise<void> | void;
}

export const RawHtmlPassthroughWidget: React.FC<RawHtmlPassthroughWidgetProps> = ({
  block,
  sessionId,
  readOnly = false,
  onReplaceBlock
}) => {
  const [editing, setEditing] = useState(false);
  const [draftHtml, setDraftHtml] = useState(block.RawMarkdown);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  useEffect(() => {
    setDraftHtml(block.RawMarkdown);
    setEditing(false);
  }, [block.ID, block.RawMarkdown]);

  useEffect(() => {
    if (editing) {
      textareaRef.current?.focus();
    }
  }, [editing]);

  const sanitizedHtml = useMemo(
    () => sanitizeRawHtml(block.RawMarkdown, sessionId),
    [block.RawMarkdown, sessionId]
  );

  const handleApply = async () => {
    setEditing(false);
    if (draftHtml === block.RawMarkdown) {
      return;
    }
    await onReplaceBlock(block.ID, draftHtml);
  };

  const handleCancel = () => {
    setDraftHtml(block.RawMarkdown);
    setEditing(false);
  };

  return (
    <div
      className="mdui-raw-passthrough-card"
      data-testid="raw-html-passthrough-widget"
      data-block-kind={block.Kind}
      data-block-editor={editing ? "true" : undefined}
      onClick={(e) => e.stopPropagation()}
    >
      <div className="mdui-widget-header">
        <span className="mdui-widget-badge">HTML gốc — giữ nguyên byte</span>
        <div className="mdui-widget-actions">
          {!editing && !readOnly ? (
            <button
              type="button"
              className="mdui-doc-code-copy"
              onClick={() => {
                setDraftHtml(block.RawMarkdown);
                setEditing(true);
              }}
            >
              Sửa HTML thô
            </button>
          ) : null}
          {editing ? (
            <>
              <button
                type="button"
                className="mdui-btn mdui-btn-sm mdui-btn-primary"
                disabled={readOnly}
                onClick={() => void handleApply()}
              >
                Áp dụng
              </button>
              <button
                type="button"
                className="mdui-btn mdui-btn-sm"
                onClick={handleCancel}
              >
                Hủy
              </button>
            </>
          ) : null}
        </div>
      </div>

      {editing ? (
        <div className="mdui-raw-html-editor">
          <textarea
            ref={textareaRef}
            className="mdui-block-prose-textarea mdui-raw-html-textarea"
            aria-label="Chỉnh sửa HTML thô"
            value={draftHtml}
            readOnly={readOnly}
            onChange={(e) => setDraftHtml(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                e.preventDefault();
                e.stopPropagation();
                handleCancel();
              }
            }}
          />
        </div>
      ) : (
        <div
          className="mdui-raw-html-preview"
          data-testid="raw-html-sanitized-preview"
          dangerouslySetInnerHTML={{ __html: sanitizedHtml }}
        />
      )}
    </div>
  );
};
