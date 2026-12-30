import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
  useState
} from "react";
import { EditorState } from "@codemirror/state";
import { EditorView, keymap, lineNumbers } from "@codemirror/view";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import type { Block, BlockID } from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { ActiveSurfaceHandle } from "../../shell/surfaceContracts.ts";
import { sanitizeMermaidSvg } from "../../security/sanitize.ts";

let mermaidSeq = 0;

function isDarkDocumentTheme(): boolean {
  if (typeof document === "undefined") return false;
  return document.documentElement.getAttribute("data-theme") === "dark";
}

function buildMermaidFenceMarkdown(block: Block, code: string): string {
  const fenceChar = block.Code?.FenceChar === 126 ? "~" : "`";
  const fence = fenceChar.repeat(3);
  const lang = block.Code?.Language || "mermaid";
  const lineEnding = block.RawMarkdown.includes("\r\n") ? "\r\n" : "\n";
  const cleanCode = code.replace(/\r?\n$/, "");
  return `${fence}${lang}${lineEnding}${cleanCode}${lineEnding}${fence}`;
}

export interface MermaidWidgetProps {
  block: Block;
  readOnly?: boolean;
  onReplaceBlock: (blockId: BlockID, nextMarkdown: string) => Promise<void> | void;
}

export const MermaidWidget = forwardRef<ActiveSurfaceHandle, MermaidWidgetProps>(
  function MermaidWidget({ block, readOnly = false, onReplaceBlock }, ref) {
    const sourceCode = block.Code?.Content ?? "";
    const [editing, setEditing] = useState(false);
    const [draftCode, setDraftCode] = useState(sourceCode);
    const [renderedSvg, setRenderedSvg] = useState<string>("");
    const [errorText, setErrorText] = useState<string | null>(null);
    const [isDark, setIsDark] = useState<boolean>(() => isDarkDocumentTheme());

    const lastValidSvgRef = useRef<string>("");
    const cmHostRef = useRef<HTMLDivElement | null>(null);
    const cmViewRef = useRef<EditorView | null>(null);
    const draftCodeRef = useRef<string>(sourceCode);
    const committedCodeRef = useRef<string>(sourceCode);
    const editingRef = useRef<boolean>(false);
    const pendingCommitRef = useRef<Promise<void> | null>(null);
    const blockRef = useRef<Block>(block);
    const onReplaceBlockRef = useRef(onReplaceBlock);

    draftCodeRef.current = draftCode;
    editingRef.current = editing;
    blockRef.current = block;
    onReplaceBlockRef.current = onReplaceBlock;

    useEffect(() => {
      setDraftCode(sourceCode);
      draftCodeRef.current = sourceCode;
      committedCodeRef.current = sourceCode;
    }, [block.ID, sourceCode]);

    // Observe document data-theme changes so Mermaid re-renders for light/dark mode.
    useEffect(() => {
      if (typeof document === "undefined" || typeof MutationObserver === "undefined") {
        return;
      }
      const observer = new MutationObserver(() => {
        setIsDark(isDarkDocumentTheme());
      });
      observer.observe(document.documentElement, {
        attributes: true,
        attributeFilter: ["data-theme"]
      });
      return () => observer.disconnect();
    }, []);

    const codeToRender = editing ? draftCode : sourceCode;

    useEffect(() => {
      let cancelled = false;
      const timer = window.setTimeout(() => {
        void (async () => {
          const trimmed = codeToRender.trim();
          if (!trimmed) {
            if (!cancelled) {
              setErrorText("Sơ đồ Mermaid đang trống.");
            }
            return;
          }
          const renderId = `mdui-mermaid-${++mermaidSeq}`;
          const scratch = document.createElement("div");
          try {
            const mermaidMod = await import("mermaid");
            const mermaid = mermaidMod.default;
            mermaid.initialize({
              startOnLoad: false,
              securityLevel: "strict",
              theme: isDark ? "dark" : "default",
              suppressErrorRendering: true
            });

            if (typeof mermaid.parse === "function") {
              await mermaid.parse(trimmed);
            }

            const result = await mermaid.render(renderId, trimmed, scratch);
            const safeSvg = sanitizeMermaidSvg(result.svg);
            if (!cancelled) {
              lastValidSvgRef.current = safeSvg;
              setRenderedSvg(safeSvg);
              setErrorText(null);
            }
          } catch (err) {
            if (!cancelled) {
              const msg = err instanceof Error ? err.message : String(err);
              setErrorText(msg || "Lỗi cú pháp Mermaid");
              if (lastValidSvgRef.current) {
                setRenderedSvg(lastValidSvgRef.current);
              }
            }
          } finally {
            scratch.remove();
            document.getElementById(renderId)?.remove();
            document.getElementById(`d${renderId}`)?.remove();
          }
        })();
      }, editing ? 180 : 0);

      return () => {
        cancelled = true;
        window.clearTimeout(timer);
      };
    }, [codeToRender, editing, isDark]);

    const enqueueCommit = useCallback((): Promise<void> => {
      const work = async () => {
        if (!editingRef.current) {
          return;
        }
        const nextCode = draftCodeRef.current;
        if (nextCode === committedCodeRef.current) {
          return;
        }
        const currentBlock = blockRef.current;
        const nextMarkdown = buildMermaidFenceMarkdown(currentBlock, nextCode);
        await onReplaceBlockRef.current(currentBlock.ID, nextMarkdown);
        committedCodeRef.current = nextCode;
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

    const applyAndClose = useCallback(async () => {
      try {
        await enqueueCommit();
        setEditing(false);
      } catch {
        // Keep editor open if commit fails.
      }
    }, [enqueueCommit]);

    const cancelEdit = useCallback(() => {
      setDraftCode(committedCodeRef.current);
      draftCodeRef.current = committedCodeRef.current;
      setEditing(false);
    }, []);

    useImperativeHandle(
      ref,
      () => ({
        flush: enqueueCommit,
        focus: () => {
          cmViewRef.current?.focus();
        }
      }),
      [enqueueCommit]
    );

    // Mount CodeMirror 6 split editor when editing is active.
    useEffect(() => {
      if (!editing || !cmHostRef.current) {
        return;
      }

      const view = new EditorView({
        state: EditorState.create({
          doc: draftCodeRef.current,
          extensions: [
            lineNumbers(),
            history(),
            EditorView.lineWrapping,
            EditorState.readOnly.of(readOnly),
            keymap.of([
              {
                key: "Escape",
                run: () => {
                  void applyAndClose();
                  return true;
                }
              },
              ...defaultKeymap,
              ...historyKeymap
            ]),
            EditorView.updateListener.of((update) => {
              if (update.docChanged) {
                const nextVal = update.state.doc.toString();
                draftCodeRef.current = nextVal;
                setDraftCode(nextVal);
              }
            })
          ]
        }),
        parent: cmHostRef.current
      });
      cmViewRef.current = view;
      view.focus();

      return () => {
        view.destroy();
        cmViewRef.current = null;
      };
    }, [applyAndClose, editing, readOnly]);

    return (
      <div
        className="mdui-widget-code-frame"
        data-testid="mermaid-widget"
        data-block-editor={editing ? "true" : undefined}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="mdui-widget-header">
          <span className="mdui-widget-badge">Mermaid Diagram</span>
          <div className="mdui-widget-actions">
            {!editing && !readOnly ? (
              <button
                type="button"
                className="mdui-doc-code-copy"
                onClick={() => {
                  setDraftCode(sourceCode);
                  draftCodeRef.current = sourceCode;
                  setEditing(true);
                }}
              >
                Sửa mã
              </button>
            ) : null}
            {editing ? (
              <>
                <button
                  type="button"
                  className="mdui-btn mdui-btn-sm mdui-btn-primary"
                  disabled={readOnly}
                  onClick={() => void applyAndClose()}
                >
                  Áp dụng
                </button>
                <button
                  type="button"
                  className="mdui-btn mdui-btn-sm"
                  onClick={cancelEdit}
                >
                  Hủy
                </button>
              </>
            ) : null}
          </div>
        </div>

        {editing ? (
          <div className="mdui-mermaid-split" data-testid="mermaid-split-editor">
            <div className="mdui-mermaid-editor-pane" ref={cmHostRef} />
            <div className="mdui-mermaid-preview-pane">
              {renderedSvg ? (
                <div
                  className="mdui-mermaid-svg"
                  data-testid="mermaid-svg-preview"
                  dangerouslySetInnerHTML={{ __html: renderedSvg }}
                />
              ) : (
                <div className="mdui-widget-loading">Đang kết xuất sơ đồ…</div>
              )}
            </div>
          </div>
        ) : (
          <div
            className="mdui-mermaid-preview-only"
            onClick={() => {
              if (!readOnly) {
                setDraftCode(sourceCode);
                draftCodeRef.current = sourceCode;
                setEditing(true);
              }
            }}
          >
            {renderedSvg ? (
              <div
                className="mdui-mermaid-svg"
                data-testid="mermaid-svg-preview"
                dangerouslySetInnerHTML={{ __html: renderedSvg }}
              />
            ) : (
              <pre className="mdui-doc-code-pre">
                <code>{sourceCode}</code>
              </pre>
            )}
          </div>
        )}

        {errorText ? (
          <div className="mdui-widget-error-bar" data-testid="mermaid-error" role="alert">
            <strong>Lỗi Mermaid:</strong> <span>{errorText}</span>
          </div>
        ) : null}
      </div>
    );
  }
);
