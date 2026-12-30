import React, {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState
} from "react";
import type { BlockID } from "../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";

export interface BlockProseEditorHandle {
  flush: () => Promise<void>;
  insertTextAtCursor: (text: string) => void;
  focus: () => void;
}

export interface BlockProseEditorProps {
  blockId: BlockID;
  initialMarkdown: string;
  readOnly?: boolean;
  onReplaceBlock: (blockId: BlockID, nextMarkdown: string) => Promise<void> | void;
  onClose: () => void;
}

export const BlockProseEditor = forwardRef<BlockProseEditorHandle, BlockProseEditorProps>(
  function BlockProseEditor(
    { blockId, initialMarkdown, readOnly = false, onReplaceBlock, onClose },
    ref
  ) {
    const [draft, setDraft] = useState<string>(initialMarkdown);
    const textareaRef = useRef<HTMLTextAreaElement | null>(null);
    const draftRef = useRef<string>(initialMarkdown);
    const committedValueRef = useRef<string>(initialMarkdown);
    const closingRef = useRef<boolean>(false);
    const pendingCommitRef = useRef<Promise<void> | null>(null);
    const blockIdRef = useRef<BlockID>(blockId);
    const onReplaceBlockRef = useRef(onReplaceBlock);
    const onCloseRef = useRef(onClose);

    draftRef.current = draft;
    blockIdRef.current = blockId;
    onReplaceBlockRef.current = onReplaceBlock;
    onCloseRef.current = onClose;

    useEffect(() => {
      setDraft(initialMarkdown);
      draftRef.current = initialMarkdown;
      committedValueRef.current = initialMarkdown;
      closingRef.current = false;
    }, [blockId, initialMarkdown]);

    // Auto-focus and auto-size textarea.
    useEffect(() => {
      const el = textareaRef.current;
      if (!el) return;
      el.focus();
      const len = el.value.length;
      el.setSelectionRange(len, len);
    }, [blockId]);

    useLayoutEffect(() => {
      const el = textareaRef.current;
      if (!el) return;
      el.style.height = "auto";
      el.style.height = `${Math.max(el.scrollHeight, 40)}px`;
    }, [draft]);

    const commitIfChanged = useCallback((): Promise<void> => {
      const work = async () => {
        const current = draftRef.current;
        if (current === committedValueRef.current) {
          return;
        }
        await onReplaceBlockRef.current(blockIdRef.current, current);
        committedValueRef.current = current;
      };
      const prev = pendingCommitRef.current;
      const run = prev ? prev.then(work, work) : work();
      pendingCommitRef.current = run;
      run.then(
        () => {
          if (pendingCommitRef.current === run) {
            pendingCommitRef.current = null;
          }
        },
        () => {
          if (pendingCommitRef.current === run) {
            pendingCommitRef.current = null;
          }
        }
      );
      return run;
    }, []);

    const commitAndClose = useCallback(async (): Promise<void> => {
      if (closingRef.current) {
        if (pendingCommitRef.current) {
          await pendingCommitRef.current.catch(() => {});
        }
        return;
      }
      closingRef.current = true;
      try {
        await commitIfChanged();
        onCloseRef.current();
      } catch {
        // Keep editor open if commit fails so user does not lose edits.
        closingRef.current = false;
      }
    }, [commitIfChanged]);

    const insertAtSelection = useCallback((text: string) => {
      const el = textareaRef.current;
      if (!el || readOnly) {
        return;
      }
      const start = el.selectionStart ?? draftRef.current.length;
      const end = el.selectionEnd ?? start;
      const current = draftRef.current;
      const next = current.slice(0, start) + text + current.slice(end);
      draftRef.current = next;
      setDraft(next);
      requestAnimationFrame(() => {
        if (!textareaRef.current) return;
        const caret = start + text.length;
        textareaRef.current.focus();
        textareaRef.current.setSelectionRange(caret, caret);
      });
    }, [readOnly]);

    useImperativeHandle(
      ref,
      () => ({
        flush: commitIfChanged,
        insertTextAtCursor: insertAtSelection,
        focus: () => {
          textareaRef.current?.focus();
        }
      }),
      [commitIfChanged, insertAtSelection]
    );

    const wrapSelection = useCallback(
      (prefix: string, suffix: string, placeholder: string) => {
        const el = textareaRef.current;
        if (!el || readOnly) return;
        const start = el.selectionStart ?? 0;
        const end = el.selectionEnd ?? start;
        const current = draftRef.current;
        const selected = current.slice(start, end);
        const inner = selected || placeholder;
        const wrapped = `${prefix}${inner}${suffix}`;
        const next = current.slice(0, start) + wrapped + current.slice(end);
        draftRef.current = next;
        setDraft(next);

        requestAnimationFrame(() => {
          if (!textareaRef.current) return;
          textareaRef.current.focus();
          const selStart = start + prefix.length;
          const selEnd = selStart + inner.length;
          textareaRef.current.setSelectionRange(selStart, selEnd);
        });
      },
      [readOnly]
    );

    const insertLinkFormat = useCallback(() => {
      const el = textareaRef.current;
      if (!el || readOnly) return;
      const start = el.selectionStart ?? 0;
      const end = el.selectionEnd ?? start;
      const current = draftRef.current;
      const selected = current.slice(start, end) || "text";
      const snippet = `[${selected}](url)`;
      const next = current.slice(0, start) + snippet + current.slice(end);
      draftRef.current = next;
      setDraft(next);

      requestAnimationFrame(() => {
        if (!textareaRef.current) return;
        textareaRef.current.focus();
        const urlStart = start + 1 + selected.length + 2;
        textareaRef.current.setSelectionRange(urlStart, urlStart + 3);
      });
    }, [readOnly]);

    const handleKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        void commitAndClose();
        return;
      }

      const mod = e.ctrlKey || e.metaKey;
      if (!mod) return;

      const key = e.key.toLowerCase();
      if (key === "enter") {
        e.preventDefault();
        void commitAndClose();
        return;
      }
      if (key === "b") {
        e.preventDefault();
        e.stopPropagation();
        wrapSelection("**", "**", "bold");
        return;
      }
      if (key === "i") {
        e.preventDefault();
        e.stopPropagation();
        wrapSelection("*", "*", "italic");
        return;
      }
      if (key === "k") {
        e.preventDefault();
        e.stopPropagation();
        insertLinkFormat();
      }
    };

    const handleContainerBlur = (e: React.FocusEvent<HTMLDivElement>) => {
      const nextFocused = e.relatedTarget as Node | null;
      if (nextFocused && e.currentTarget.contains(nextFocused)) {
        return;
      }
      void commitAndClose();
    };

    return (
      <div
        className="mdui-block-prose-editor"
        data-block-editor="true"
        data-testid={`block-prose-editor-${blockId}`}
        onBlur={handleContainerBlur}
        onClick={(e) => e.stopPropagation()}
      >
        <div
          className="mdui-block-prose-toolbar"
          role="toolbar"
          aria-label="Định dạng Markdown nội khối"
        >
          <button
            type="button"
            className="mdui-block-fmt-btn"
            title="Bold (Ctrl+B)"
            aria-label="Bold"
            disabled={readOnly}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => wrapSelection("**", "**", "bold")}
          >
            <strong>B</strong>
          </button>
          <button
            type="button"
            className="mdui-block-fmt-btn"
            title="Italic (Ctrl+I)"
            aria-label="Italic"
            disabled={readOnly}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => wrapSelection("*", "*", "italic")}
          >
            <em>I</em>
          </button>
          <button
            type="button"
            className="mdui-block-fmt-btn"
            title="Strikethrough"
            aria-label="Strikethrough"
            disabled={readOnly}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => wrapSelection("~~", "~~", "strike")}
          >
            <s>S</s>
          </button>
          <button
            type="button"
            className="mdui-block-fmt-btn"
            title="Inline Code"
            aria-label="Code"
            disabled={readOnly}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => wrapSelection("`", "`", "code")}
          >
            {"</>"}
          </button>
          <button
            type="button"
            className="mdui-block-fmt-btn"
            title="Link (Ctrl+K)"
            aria-label="Link"
            disabled={readOnly}
            onMouseDown={(e) => e.preventDefault()}
            onClick={insertLinkFormat}
          >
            Link
          </button>

          <span className="mdui-block-prose-hint">Esc để lưu &amp; đóng</span>
        </div>

        <textarea
          ref={textareaRef}
          className="mdui-block-prose-textarea"
          value={draft}
          readOnly={readOnly}
          aria-label="Chỉnh sửa Markdown khối"
          onChange={(e) => {
            draftRef.current = e.target.value;
            setDraft(e.target.value);
          }}
          onKeyDown={handleKeyDown}
        />
      </div>
    );
  }
);
