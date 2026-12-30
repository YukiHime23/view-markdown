import React, {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
  useState
} from "react";
import type { Block, BlockID } from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { ActiveSurfaceHandle } from "../../shell/surfaceContracts.ts";

type KatexModule = typeof import("katex");

let katexLoaderPromise: Promise<KatexModule> | null = null;

async function loadKatex(): Promise<KatexModule> {
  if (!katexLoaderPromise) {
    katexLoaderPromise = Promise.all([
      import("katex"),
      // @ts-expect-error Vite bundles dynamic CSS imports without a global vite/client ambient declaration
      import("katex/dist/katex.min.css")
    ]).then(([mod]) => mod);
  }
  return katexLoaderPromise;
}

function renderKatexSafe(
  katex: KatexModule,
  latex: string,
  displayMode: boolean
): { html: string; error: string | null } {
  const api = (katex as unknown as { default?: KatexModule }).default ?? katex;
  const html = api.renderToString(latex, {
    displayMode,
    throwOnError: false,
    strict: false,
    trust: false
  });
  let error: string | null = null;
  if (html.includes("katex-error")) {
    try {
      api.renderToString(latex, {
        displayMode,
        throwOnError: true,
        strict: false,
        trust: false
      });
    } catch (err) {
      error = err instanceof Error ? err.message : String(err);
    }
  }
  return { html, error };
}

export interface InlineMathSpanProps {
  latex: string;
}

export const InlineMathSpan: React.FC<InlineMathSpanProps> = ({ latex }) => {
  const [rendered, setRendered] = useState<{ html: string; error: string | null } | null>(null);

  useEffect(() => {
    let cancelled = false;
    void loadKatex()
      .then((katex) => {
        if (cancelled) return;
        setRendered(renderKatexSafe(katex, latex, false));
      })
      .catch(() => {
        if (!cancelled) setRendered(null);
      });
    return () => {
      cancelled = true;
    };
  }, [latex]);

  if (!rendered) {
    return (
      <span className="mdui-inline-math-raw" data-testid="inline-math">
        {`$${latex}$`}
      </span>
    );
  }

  return (
    <span
      className={`mdui-inline-math${rendered.error ? " has-error" : ""}`}
      data-testid="inline-math"
      title={rendered.error ?? undefined}
      dangerouslySetInnerHTML={{ __html: rendered.html }}
    />
  );
};

function buildMathBlockMarkdown(block: Block, latex: string): string {
  const delimiter = block.Math?.RawDelimiter || "$$";
  const lineEnding = block.RawMarkdown.includes("\r\n") ? "\r\n" : "\n";
  const clean = latex.replace(/\r?\n$/, "");
  return `${delimiter}${lineEnding}${clean}${lineEnding}${delimiter}`;
}

export interface MathWidgetProps {
  block: Block;
  readOnly?: boolean;
  onReplaceBlock: (blockId: BlockID, nextMarkdown: string) => Promise<void> | void;
}

export const MathWidget = forwardRef<ActiveSurfaceHandle, MathWidgetProps>(
  function MathWidget({ block, readOnly = false, onReplaceBlock }, ref) {
    const sourceLatex = block.Math?.Content ?? block.RawMarkdown;
    const [editing, setEditing] = useState(false);
    const [draftLatex, setDraftLatex] = useState(sourceLatex);
    const [rendered, setRendered] = useState<{ html: string; error: string | null } | null>(null);
    const textareaRef = useRef<HTMLTextAreaElement | null>(null);

    const draftLatexRef = useRef(sourceLatex);
    const committedLatexRef = useRef(sourceLatex);
    const editingRef = useRef(false);
    const pendingCommitRef = useRef<Promise<void> | null>(null);
    const blockRef = useRef(block);
    const onReplaceBlockRef = useRef(onReplaceBlock);

    draftLatexRef.current = draftLatex;
    editingRef.current = editing;
    blockRef.current = block;
    onReplaceBlockRef.current = onReplaceBlock;

    useEffect(() => {
      setDraftLatex(sourceLatex);
      draftLatexRef.current = sourceLatex;
      committedLatexRef.current = sourceLatex;
    }, [block.ID, sourceLatex]);

    useEffect(() => {
      if (editing) {
        textareaRef.current?.focus();
      }
    }, [editing]);

    const activeLatex = editing ? draftLatex : sourceLatex;

    useEffect(() => {
      let cancelled = false;
      void loadKatex()
        .then((katex) => {
          if (cancelled) return;
          setRendered(renderKatexSafe(katex, activeLatex, true));
        })
        .catch((err) => {
          if (!cancelled) {
            setRendered({
              html: "",
              error: err instanceof Error ? err.message : String(err)
            });
          }
        });
      return () => {
        cancelled = true;
      };
    }, [activeLatex]);

    const enqueueCommit = useCallback((): Promise<void> => {
      const work = async () => {
        if (!editingRef.current) {
          return;
        }
        const target = draftLatexRef.current;
        if (target === committedLatexRef.current) {
          return;
        }
        const currentBlock = blockRef.current;
        await onReplaceBlockRef.current(
          currentBlock.ID,
          buildMathBlockMarkdown(currentBlock, target)
        );
        committedLatexRef.current = target;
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

    const applyEdit = useCallback(async () => {
      try {
        await enqueueCommit();
        setEditing(false);
      } catch {
        // Keep edit mode open on commit error.
      }
    }, [enqueueCommit]);

    const cancelEdit = useCallback(() => {
      setDraftLatex(committedLatexRef.current);
      draftLatexRef.current = committedLatexRef.current;
      setEditing(false);
    }, []);

    useImperativeHandle(
      ref,
      () => ({
        flush: enqueueCommit,
        focus: () => {
          textareaRef.current?.focus();
        }
      }),
      [enqueueCommit]
    );

    return (
      <div
        className="mdui-widget-code-frame"
        data-testid="math-widget"
        data-block-kind="math_block"
        data-block-editor={editing ? "true" : undefined}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="mdui-widget-header">
          <span className="mdui-widget-badge">KaTeX Math</span>
          <div className="mdui-widget-actions">
            {!editing && !readOnly ? (
              <button
                type="button"
                className="mdui-doc-code-copy"
                onClick={() => {
                  setDraftLatex(sourceLatex);
                  draftLatexRef.current = sourceLatex;
                  setEditing(true);
                }}
              >
                Sửa công thức
              </button>
            ) : null}
            {editing ? (
              <>
                <button
                  type="button"
                  className="mdui-btn mdui-btn-sm mdui-btn-primary"
                  disabled={readOnly}
                  onClick={() => void applyEdit()}
                >
                  Áp dụng
                </button>
                <button type="button" className="mdui-btn mdui-btn-sm" onClick={cancelEdit}>
                  Hủy
                </button>
              </>
            ) : null}
          </div>
        </div>

        {editing ? (
          <div className="mdui-math-edit-body">
            <textarea
              ref={textareaRef}
              className="mdui-block-prose-textarea mdui-math-textarea"
              aria-label="Chỉnh sửa LaTeX"
              value={draftLatex}
              readOnly={readOnly}
              onChange={(e) => {
                draftLatexRef.current = e.target.value;
                setDraftLatex(e.target.value);
              }}
              onKeyDown={(e) => {
                if (e.key === "Escape") {
                  e.preventDefault();
                  e.stopPropagation();
                  void applyEdit();
                } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "enter") {
                  e.preventDefault();
                  void applyEdit();
                }
              }}
            />
            <div className="mdui-math-live-preview">
              {rendered?.html ? (
                <div
                  data-testid="math-rendered"
                  dangerouslySetInnerHTML={{ __html: rendered.html }}
                />
              ) : (
                <pre className="mdui-doc-code-pre">
                  <code>{draftLatex}</code>
                </pre>
              )}
            </div>
          </div>
        ) : (
          <div
            className="mdui-math-preview-only"
            onClick={() => {
              if (!readOnly) {
                setDraftLatex(sourceLatex);
                draftLatexRef.current = sourceLatex;
                setEditing(true);
              }
            }}
          >
            {rendered?.html ? (
              <div
                data-testid="math-rendered"
                dangerouslySetInnerHTML={{ __html: rendered.html }}
              />
            ) : (
              <pre className="mdui-doc-code-pre">
                <code>{sourceLatex}</code>
              </pre>
            )}
          </div>
        )}

        {rendered?.error ? (
          <div className="mdui-widget-error-bar" data-testid="math-error" role="alert">
            <strong>Lỗi LaTeX:</strong> <span>{rendered.error}</span>
          </div>
        ) : null}
      </div>
    );
  }
);
