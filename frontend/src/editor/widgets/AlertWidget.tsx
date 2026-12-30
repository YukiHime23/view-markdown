import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
  type ReactNode
} from "react";
import type { Block, BlockID } from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { ActiveSurfaceHandle } from "../../shell/surfaceContracts.ts";
import { InlineMarkdownView } from "../InlineMarkdownView.tsx";

export const GITHUB_ALERT_TYPES = [
  "NOTE",
  "TIP",
  "IMPORTANT",
  "WARNING",
  "CAUTION"
] as const;

export type GitHubAlertType = (typeof GITHUB_ALERT_TYPES)[number];

const ALERT_ICONS: Record<GitHubAlertType, string> = {
  NOTE: "ℹ",
  TIP: "✦",
  IMPORTANT: "⚑",
  WARNING: "▲",
  CAUTION: "⛔"
};

function normalizeAlertType(raw: string | undefined): GitHubAlertType {
  const upper = (raw ?? "NOTE").trim().toUpperCase();
  return (GITHUB_ALERT_TYPES as readonly string[]).includes(upper)
    ? (upper as GitHubAlertType)
    : "NOTE";
}

function extractAlertBodyFromRaw(rawMarkdown: string): string {
  const lines = rawMarkdown.split(/\r?\n/);
  if (lines.length === 0) return "";
  const bodyLines = lines[0].match(/^\s*>\s*\[![A-Za-z]+\]/) ? lines.slice(1) : lines;
  return bodyLines
    .map((line) => line.replace(/^\s{0,3}>\s?/, ""))
    .join("\n");
}

function buildAlertMarkdown(
  rawMarkdown: string,
  alertType: GitHubAlertType,
  nextBody: string
): string {
  const lineEnding = rawMarkdown.includes("\r\n") ? "\r\n" : "\n";
  const bodyLines = nextBody.split(/\r?\n/);
  const quotedLines = bodyLines.map((line) => (line.length > 0 ? `> ${line}` : ">"));
  return [`> [!${alertType}]`, ...quotedLines].join(lineEnding);
}

export interface AlertWidgetProps {
  block: Block;
  sessionId: string;
  readOnly?: boolean;
  onChangeAlertType?: (blockId: BlockID, alertType: string) => Promise<void> | void;
  onReplaceBlock: (blockId: BlockID, nextMarkdown: string) => Promise<void> | void;
  renderInlineMath?: (latex: string, key: string) => ReactNode;
}

export const AlertWidget = forwardRef<ActiveSurfaceHandle, AlertWidgetProps>(
  function AlertWidget(
    {
      block,
      sessionId,
      readOnly = false,
      onChangeAlertType,
      onReplaceBlock,
      renderInlineMath
    },
    ref
  ) {
    const alertType = normalizeAlertType(block.Alert?.AlertType);
    const initialBody =
      block.Alert?.Body !== undefined && block.Alert.Body !== ""
        ? block.Alert.Body
        : extractAlertBodyFromRaw(block.RawMarkdown);

    const [editingBody, setEditingBody] = useState(false);
    const [draftBody, setDraftBody] = useState(initialBody);
    const textareaRef = useRef<HTMLTextAreaElement | null>(null);
    const draftBodyRef = useRef(initialBody);
    const committedBodyRef = useRef(initialBody);
    const editingBodyRef = useRef(false);
    const closingRef = useRef(false);
    const pendingCommitRef = useRef<Promise<void> | null>(null);

    const blockRef = useRef(block);
    const alertTypeRef = useRef(alertType);
    const onReplaceBlockRef = useRef(onReplaceBlock);
    const onChangeAlertTypeRef = useRef(onChangeAlertType);

    draftBodyRef.current = draftBody;
    editingBodyRef.current = editingBody;
    blockRef.current = block;
    alertTypeRef.current = alertType;
    onReplaceBlockRef.current = onReplaceBlock;
    onChangeAlertTypeRef.current = onChangeAlertType;

    useEffect(() => {
      setDraftBody(initialBody);
      draftBodyRef.current = initialBody;
      committedBodyRef.current = initialBody;
      closingRef.current = false;
    }, [block.ID, initialBody]);

    useEffect(() => {
      if (editingBody) {
        textareaRef.current?.focus();
      }
    }, [editingBody]);

    const runSerialized = useCallback((work: () => Promise<void>): Promise<void> => {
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

    const enqueueBodyCommit = useCallback((): Promise<void> => {
      return runSerialized(async () => {
        const targetBody = draftBodyRef.current;
        if (targetBody === committedBodyRef.current) {
          return;
        }
        const currentBlock = blockRef.current;
        const nextMarkdown = buildAlertMarkdown(
          currentBlock.RawMarkdown,
          alertTypeRef.current,
          targetBody
        );
        await onReplaceBlockRef.current(currentBlock.ID, nextMarkdown);
        committedBodyRef.current = targetBody;
      });
    }, [runSerialized]);

    const commitAndCloseBody = useCallback(async (): Promise<void> => {
      if (closingRef.current) {
        if (pendingCommitRef.current) {
          await pendingCommitRef.current.catch(() => {});
        }
        return;
      }
      closingRef.current = true;
      try {
        await enqueueBodyCommit();
        setEditingBody(false);
      } catch {
        closingRef.current = false;
      }
    }, [enqueueBodyCommit]);

    const handleTypeChange = useCallback(
      (nextType: string) => {
        const fn = onChangeAlertTypeRef.current;
        if (!fn) return;
        void runSerialized(async () => {
          await fn(blockRef.current.ID, nextType);
        }).catch(() => {});
      },
      [runSerialized]
    );

    useImperativeHandle(
      ref,
      () => ({
        flush: enqueueBodyCommit,
        focus: () => {
          textareaRef.current?.focus();
        }
      }),
      [enqueueBodyCommit]
    );

    return (
      <div
        className={`mdui-doc-alert is-${alertType.toLowerCase()}`}
        data-testid="alert-widget"
        data-alert-type={alertType}
      >
        <div className="mdui-doc-alert-header">
          <span className="mdui-doc-alert-icon" aria-hidden="true">
            {ALERT_ICONS[alertType]}
          </span>

          <label className="mdui-doc-alert-select-wrap">
            <select
              className="mdui-doc-alert-select"
              aria-label="Loại GitHub Alert"
              value={alertType}
              disabled={readOnly}
              onClick={(e) => e.stopPropagation()}
              onChange={(e) => {
                e.stopPropagation();
                handleTypeChange(e.target.value);
              }}
            >
              {GITHUB_ALERT_TYPES.map((t) => (
                <option key={t} value={t}>
                  {t}
                </option>
              ))}
            </select>
          </label>
        </div>

        {editingBody ? (
          <div
            className="mdui-doc-alert-editor"
            data-block-editor="true"
            onClick={(e) => e.stopPropagation()}
          >
            <textarea
              ref={textareaRef}
              className="mdui-block-prose-textarea"
              aria-label="Nội dung GitHub Alert"
              value={draftBody}
              readOnly={readOnly}
              onChange={(e) => {
                draftBodyRef.current = e.target.value;
                setDraftBody(e.target.value);
              }}
              onBlur={() => {
                void commitAndCloseBody();
              }}
              onKeyDown={(e) => {
                if (e.key === "Escape") {
                  e.preventDefault();
                  e.stopPropagation();
                  void commitAndCloseBody();
                } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "enter") {
                  e.preventDefault();
                  void commitAndCloseBody();
                }
              }}
            />
          </div>
        ) : (
          <div
            className="mdui-doc-alert-body"
            onClick={(e) => {
              if (readOnly) return;
              if ((e.target as HTMLElement | null)?.closest("a, button, input, select")) {
                return;
              }
              e.stopPropagation();
              closingRef.current = false;
              setEditingBody(true);
            }}
          >
            {initialBody ? (
              <InlineMarkdownView
                text={initialBody}
                sessionId={sessionId}
                renderInlineMath={renderInlineMath}
              />
            ) : (
              <span className="mdui-doc-alert-empty">Bấm để nhập nội dung Alert…</span>
            )}
          </div>
        )}
      </div>
    );
  }
);
