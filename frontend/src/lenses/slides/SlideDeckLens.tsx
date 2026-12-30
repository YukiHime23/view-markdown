import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useMemo,
  useRef,
  useState
} from "react";
import type {
  BlockID,
  ParsedDocument
} from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { SessionViewDTO } from "../../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import type { DocumentUIState } from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import { SlideInsertRequest } from "../../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import type {
  ActiveSurfaceHandle,
  SurfaceHighlightState
} from "../../shell/surfaceContracts.ts";
import { buildSlideDeckModel, formatSlideNumber } from "./slideModel.ts";
import { SlideStage } from "./SlideStage.tsx";
import { SlideThumbnailRail } from "./SlideThumbnailRail.tsx";
import "./slides.css";

export interface SlideDeckLensProps {
  sessionId: string;
  revision: number;
  document: ParsedDocument | null;
  uiState?: DocumentUIState;
  readOnly?: boolean;
  highlight?: SurfaceHighlightState;
  onReorderSlides: (
    sessionId: string,
    baseRev: number,
    slideOrder: number[]
  ) => Promise<SessionViewDTO | null | void>;
  onInsertSlide: (
    sessionId: string,
    baseRev: number,
    req: SlideInsertRequest
  ) => Promise<SessionViewDTO | null | void>;
  onDeleteSlide: (
    sessionId: string,
    baseRev: number,
    slideIndex: number
  ) => Promise<SessionViewDTO | null | void>;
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
  onAppendTemplate: (
    sessionId: string,
    baseRev: number,
    snippetMarkdown: string
  ) => Promise<SessionViewDTO | null | void>;
  onReturnToDocument: () => void;
}

const STANDARD_SLIDE_TEMPLATE = [
  "# Slide 1 — Giới thiệu",
  "",
  "Nội dung mở đầu bài trình bày.",
  "",
  "---",
  "",
  "## Slide 2 — Điểm chính",
  "",
  "- Ý chính thứ nhất",
  "- Ý chính thứ hai"
].join("\n");

const DEFAULT_NEW_SLIDE_CONTENT = "# Slide mới\n\nNội dung slide";

function isEditableEventTarget(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return false;
  return Boolean(
    target.closest(
      ".cm-editor, [data-block-editor], input, textarea, select, [contenteditable='true']"
    )
  );
}

export const SlideDeckLens = forwardRef<ActiveSurfaceHandle, SlideDeckLensProps>(
  function SlideDeckLens(
    {
      sessionId,
      revision,
      document: parsedDocument,
      readOnly = false,
      highlight = null,
      onReorderSlides,
      onInsertSlide,
      onDeleteSlide,
      onReplaceBlockMarkdown,
      onToggleTask,
      onChangeAlertType,
      onAppendTemplate,
      onReturnToDocument
    },
    ref
  ) {
    const rootRef = useRef<HTMLDivElement | null>(null);
    const stageRef = useRef<ActiveSurfaceHandle | null>(null);
    const enteredNativeFullscreenRef = useRef<boolean>(false);

    const [activeSlideIndex, setActiveSlideIndex] = useState<number>(0);
    const [isPresenting, setIsPresenting] = useState<boolean>(false);

    const slides = useMemo(() => buildSlideDeckModel(parsedDocument), [parsedDocument]);
    const totalBlocks = parsedDocument?.Blocks?.length ?? 0;

    // Reset slide index and presentation state when switching documents/sessions.
    useEffect(() => {
      setActiveSlideIndex(0);
      setIsPresenting(false);
    }, [sessionId]);

    // Clamp activeSlideIndex when slides length shrinks.
    useEffect(() => {
      if (slides.length === 0) {
        setActiveSlideIndex(0);
        setIsPresenting(false);
      } else if (activeSlideIndex >= slides.length) {
        setActiveSlideIndex(slides.length - 1);
      }
    }, [activeSlideIndex, slides.length]);

    const safeIndex =
      slides.length === 0 ? 0 : Math.min(Math.max(0, activeSlideIndex), slides.length - 1);

    const flushStage = useCallback(async () => {
      await stageRef.current?.flush();
    }, []);

    useImperativeHandle(
      ref,
      () => ({
        flush: flushStage,
        insertTextAtCursor: (text: string) => {
          stageRef.current?.insertTextAtCursor?.(text);
        },
        focus: () => {
          stageRef.current?.focus?.();
        }
      }),
      [flushStage]
    );

    const goToSlide = useCallback(
      async (nextIndex: number) => {
        if (slides.length === 0) return;
        const clamped = Math.min(Math.max(0, nextIndex), slides.length - 1);
        if (clamped === safeIndex) return;
        try {
          await flushStage();
        } catch {
          // Proceed with slide navigation even if flush failed.
        }
        setActiveSlideIndex(clamped);
      },
      [flushStage, safeIndex, slides.length]
    );

    const enterPresentation = useCallback(async () => {
      if (slides.length === 0) return;
      try {
        await flushStage();
      } catch {
        // Still allow entering presentation mode cleanly.
      }
      setIsPresenting(true);
      const el = rootRef.current;
      if (el && typeof el.requestFullscreen === "function") {
        try {
          await el.requestFullscreen();
        } catch {
          // Fullscreen API may be unsupported or blocked; .is-presenting overlay still engages.
        }
      }
    }, [flushStage, slides.length]);

    const exitPresentation = useCallback(async () => {
      setIsPresenting(false);
      enteredNativeFullscreenRef.current = false;
      if (
        typeof window !== "undefined" &&
        window.document.fullscreenElement &&
        typeof window.document.exitFullscreen === "function"
      ) {
        try {
          await window.document.exitFullscreen();
        } catch {
          // Ignore exitFullscreen errors.
        }
      }
    }, []);

    // Sync state if user exits native browser fullscreen via OS/browser Escape handling.
    useEffect(() => {
      if (typeof window === "undefined") return;
      const doc = window.document;
      const onFullscreenChange = () => {
        if (doc.fullscreenElement === rootRef.current) {
          enteredNativeFullscreenRef.current = true;
        } else if (enteredNativeFullscreenRef.current && doc.fullscreenElement === null) {
          enteredNativeFullscreenRef.current = false;
          setIsPresenting(false);
        }
      };
      doc.addEventListener("fullscreenchange", onFullscreenChange);
      return () => doc.removeEventListener("fullscreenchange", onFullscreenChange);
    }, []);

    // Keyboard navigation (Normal mode + Fullscreen Presentation mode).
    useEffect(() => {
      if (slides.length === 0) return;

      const onKeyDown = (e: KeyboardEvent) => {
        if (isPresenting) {
          if (e.key === "Escape") {
            e.preventDefault();
            e.stopPropagation();
            void exitPresentation();
            return;
          }
          if (e.key === "ArrowRight" || e.key === "PageDown" || e.key === " ") {
            e.preventDefault();
            e.stopPropagation();
            void goToSlide(safeIndex + 1);
            return;
          }
          if (e.key === "ArrowLeft" || e.key === "PageUp") {
            e.preventDefault();
            e.stopPropagation();
            void goToSlide(safeIndex - 1);
            return;
          }
          if (e.key === "Home") {
            e.preventDefault();
            e.stopPropagation();
            void goToSlide(0);
            return;
          }
          if (e.key === "End") {
            e.preventDefault();
            e.stopPropagation();
            void goToSlide(slides.length - 1);
          }
          return;
        }

        if (e.key === "F5") {
          e.preventDefault();
          e.stopPropagation();
          void enterPresentation();
          return;
        }

        if (e.altKey || e.ctrlKey || e.metaKey) return;
        if (isEditableEventTarget(e.target)) return;

        if (e.key === "ArrowRight" || e.key === "PageDown") {
          e.preventDefault();
          void goToSlide(safeIndex + 1);
        } else if (e.key === "ArrowLeft" || e.key === "PageUp") {
          e.preventDefault();
          void goToSlide(safeIndex - 1);
        }
      };

      window.addEventListener("keydown", onKeyDown);
      return () => window.removeEventListener("keydown", onKeyDown);
    }, [
      enterPresentation,
      exitPresentation,
      goToSlide,
      isPresenting,
      safeIndex,
      slides.length
    ]);

    const handleInsertSlide = useCallback(
      async (afterSlideIndex: number) => {
        if (readOnly) return;
        try {
          await flushStage();
        } catch {
          // Proceed if flush failed.
        }
        const req = new SlideInsertRequest({
          afterSlideIndex,
          contentMarkdown: DEFAULT_NEW_SLIDE_CONTENT
        });
        await onInsertSlide(sessionId, revision, req);
        setActiveSlideIndex(Math.max(0, afterSlideIndex + 1));
      },
      [flushStage, onInsertSlide, readOnly, revision, sessionId]
    );

    const handleDeleteSlide = useCallback(
      async (slideIndex: number) => {
        if (readOnly || slides.length <= 1) return;
        try {
          await flushStage();
        } catch {
          // Proceed if flush failed.
        }
        await onDeleteSlide(sessionId, revision, slideIndex);
        if (slideIndex < safeIndex) {
          setActiveSlideIndex(Math.max(0, safeIndex - 1));
        } else if (slideIndex === safeIndex && safeIndex >= slides.length - 1) {
          setActiveSlideIndex(Math.max(0, slides.length - 2));
        }
      },
      [flushStage, onDeleteSlide, readOnly, revision, safeIndex, sessionId, slides.length]
    );

    const handleReorderSlides = useCallback(
      async (slideOrder: number[], _movedToIndex: number) => {
        if (readOnly || slides.length <= 1) return;
        try {
          await flushStage();
        } catch {
          // Proceed if flush failed.
        }
        await onReorderSlides(sessionId, revision, slideOrder);
        const nextActive = slideOrder.indexOf(safeIndex);
        if (nextActive >= 0) {
          setActiveSlideIndex(nextActive);
        }
      },
      [flushStage, onReorderSlides, readOnly, revision, safeIndex, sessionId, slides.length]
    );

    // Empty Document -> EmptyLensState (EC-06)
    if (totalBlocks === 0 && slides.length === 0) {
      return (
        <div
          className="mdui-center-card-wrap slides-empty-wrap"
          data-testid="slides-empty-state"
        >
          <section
            className="mdui-empty-card"
            aria-label="Chưa có nội dung để trình chiếu Slide 16:9"
          >
            <h2 className="mdui-empty-title">
              Chưa có nội dung để trình chiếu Slide 16:9
            </h2>
            <p className="mdui-empty-desc">
              Tài liệu hiện tại chưa có khối Markdown nào. Mỗi dấu phân cách{" "}
              <code>---</code> ở cấp gốc sẽ tách thành một slide 16:9 riêng biệt (chỉ
              hiển thị trên góc nhìn này, không tự ý sửa file gốc).
            </p>
            <pre className="slides-empty-sample" aria-label="Mẫu Slide Markdown chuẩn">
              {STANDARD_SLIDE_TEMPLATE}
            </pre>
            <div className="mdui-empty-actions">
              <button
                type="button"
                className="mdui-btn mdui-btn-primary"
                onClick={onReturnToDocument}
                data-testid="slides-return-document"
              >
                Quay lại Document
              </button>
              <button
                type="button"
                className="mdui-btn"
                disabled={readOnly}
                onClick={() =>
                  void onAppendTemplate(sessionId, revision, STANDARD_SLIDE_TEMPLATE)
                }
                data-testid="slides-append-template"
              >
                Chèn mẫu Slide chuẩn vào cuối file
              </button>
            </div>
          </section>
        </div>
      );
    }

    const activeSlide = slides[safeIndex];
    const counterLabel = `${formatSlideNumber(safeIndex)} / ${String(slides.length).padStart(2, "0")}`;

    return (
      <div
        ref={rootRef}
        className={`slides-lens${isPresenting ? " is-presenting" : ""}`}
        data-testid="slides-lens"
        data-presenting={isPresenting ? "true" : "false"}
      >
        {!isPresenting ? (
          <div className="slides-toolbar" data-testid="slides-toolbar">
            <div className="slides-toolbar-left">
              <span
                className="slides-counter tabular-nums"
                data-testid="slide-counter"
              >
                {counterLabel}
              </span>
              <span className="slides-toolbar-title" title={activeSlide.title}>
                {activeSlide.title}
              </span>
            </div>

            <div className="slides-toolbar-actions">
              <button
                type="button"
                className="mdui-btn mdui-btn-sm"
                disabled={safeIndex <= 0}
                onClick={() => void goToSlide(safeIndex - 1)}
                title="Slide trước (← / PageUp)"
                data-testid="slide-prev-btn"
              >
                ← Trước
              </button>
              <button
                type="button"
                className="mdui-btn mdui-btn-sm"
                disabled={safeIndex >= slides.length - 1}
                onClick={() => void goToSlide(safeIndex + 1)}
                title="Slide tiếp theo (→ / PageDown)"
                data-testid="slide-next-btn"
              >
                Sau →
              </button>
              <button
                type="button"
                className="mdui-btn mdui-btn-sm mdui-btn-primary"
                onClick={() => void enterPresentation()}
                title="Trình chiếu toàn màn hình (F5)"
                data-testid="slide-present-btn"
              >
                Trình chiếu (F5)
              </button>
            </div>
          </div>
        ) : (
          <div
            className="slides-present-hud"
            data-testid="slides-present-hud"
            role="toolbar"
            aria-label="Điều khiển trình chiếu"
          >
            <button
              type="button"
              className="mdui-btn mdui-btn-sm"
              disabled={safeIndex <= 0}
              onClick={() => void goToSlide(safeIndex - 1)}
              aria-label="Slide trước"
            >
              ←
            </button>
            <span
              className="slides-counter tabular-nums"
              data-testid="slide-counter"
            >
              {counterLabel}
            </span>
            <button
              type="button"
              className="mdui-btn mdui-btn-sm"
              disabled={safeIndex >= slides.length - 1}
              onClick={() => void goToSlide(safeIndex + 1)}
              aria-label="Slide tiếp theo"
            >
              →
            </button>
            <button
              type="button"
              className="mdui-btn mdui-btn-sm"
              onClick={() => void exitPresentation()}
              data-testid="slide-exit-present-btn"
            >
              Thoát (Esc)
            </button>
          </div>
        )}

        <div className="slides-workspace">
          {!isPresenting ? (
            <SlideThumbnailRail
              slides={slides}
              activeSlideIndex={safeIndex}
              readOnly={readOnly}
              onSelectSlide={(idx) => void goToSlide(idx)}
              onInsertSlide={(afterIdx) => void handleInsertSlide(afterIdx)}
              onDeleteSlide={(idx) => void handleDeleteSlide(idx)}
              onReorderSlides={(order, movedTo) =>
                void handleReorderSlides(order, movedTo)
              }
            />
          ) : null}

          <div className="slides-stage-area">
            <SlideStage
              ref={stageRef}
              sessionId={sessionId}
              revision={revision}
              slide={activeSlide}
              isPresenting={isPresenting}
              readOnly={readOnly}
              highlight={highlight}
              onReplaceBlockMarkdown={onReplaceBlockMarkdown}
              onToggleTask={onToggleTask}
              onChangeAlertType={onChangeAlertType}
            />
          </div>
        </div>
      </div>
    );
  }
);
