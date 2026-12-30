import React, { useEffect, useRef, useState } from "react";
import type { SlideViewItem } from "./slideModel.ts";

export interface SlideThumbnailRailProps {
  slides: SlideViewItem[];
  activeSlideIndex: number;
  readOnly?: boolean;
  onSelectSlide: (slideIndex: number) => void;
  onInsertSlide: (afterSlideIndex: number) => void;
  onDeleteSlide: (slideIndex: number) => void;
  onReorderSlides: (slideOrder: number[], movedToIndex: number) => void;
}

export function buildReorderedSlideOrder(
  count: number,
  fromIndex: number,
  toIndex: number
): number[] {
  const order = Array.from({ length: count }, (_, i) => i);
  if (
    fromIndex < 0 ||
    fromIndex >= count ||
    toIndex < 0 ||
    toIndex >= count ||
    fromIndex === toIndex
  ) {
    return order;
  }
  const [moved] = order.splice(fromIndex, 1);
  order.splice(toIndex, 0, moved);
  return order;
}

export const SlideThumbnailRail: React.FC<SlideThumbnailRailProps> = ({
  slides,
  activeSlideIndex,
  readOnly = false,
  onSelectSlide,
  onInsertSlide,
  onDeleteSlide,
  onReorderSlides
}) => {
  const [dragIndex, setDragIndex] = useState<number | null>(null);
  const [dropTargetIndex, setDropTargetIndex] = useState<number | null>(null);
  const [pendingDeleteIndex, setPendingDeleteIndex] = useState<number | null>(null);
  const thumbButtonRefs = useRef<Map<number, HTMLButtonElement>>(new Map());
  const pendingFocusIndexRef = useRef<number | null>(null);

  useEffect(() => {
    if (pendingFocusIndexRef.current !== null) {
      const targetIdx = pendingFocusIndexRef.current;
      pendingFocusIndexRef.current = null;
      const btn = thumbButtonRefs.current.get(targetIdx);
      btn?.focus();
    }
  }, [slides]);

  useEffect(() => {
    if (pendingDeleteIndex === null) return;
    if (pendingDeleteIndex >= slides.length || slides.length <= 1) {
      setPendingDeleteIndex(null);
    }
  }, [pendingDeleteIndex, slides.length]);

  useEffect(() => {
    if (pendingDeleteIndex === null) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        setPendingDeleteIndex(null);
      }
    };
    window.addEventListener("keydown", onKeyDown, true);
    return () => window.removeEventListener("keydown", onKeyDown, true);
  }, [pendingDeleteIndex]);

  const canModify = !readOnly;
  const canDelete = canModify && slides.length > 1;
  const canReorder = canModify && slides.length > 1;

  const handleDragStart = (e: React.DragEvent<HTMLDivElement>, index: number) => {
    if (!canReorder) {
      e.preventDefault();
      return;
    }
    setDragIndex(index);
    setDropTargetIndex(index);
    e.dataTransfer.effectAllowed = "move";
    e.dataTransfer.setData("text/plain", String(index));
  };

  const handleDragOver = (e: React.DragEvent<HTMLDivElement>, index: number) => {
    if (!canReorder || dragIndex === null) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "move";
    if (dropTargetIndex !== index) {
      setDropTargetIndex(index);
    }
  };

  const handleDrop = (e: React.DragEvent<HTMLDivElement>, toIndex: number) => {
    if (!canReorder) return;
    e.preventDefault();
    const rawFrom = e.dataTransfer.getData("text/plain");
    const parsedFrom = rawFrom !== "" ? Number.parseInt(rawFrom, 10) : Number.NaN;
    const fromIndex =
      dragIndex !== null ? dragIndex : Number.isInteger(parsedFrom) ? parsedFrom : -1;

    setDragIndex(null);
    setDropTargetIndex(null);

    if (fromIndex < 0 || fromIndex >= slides.length || fromIndex === toIndex) {
      return;
    }
    const order = buildReorderedSlideOrder(slides.length, fromIndex, toIndex);
    onReorderSlides(order, toIndex);
  };

  const handleDragEnd = () => {
    setDragIndex(null);
    setDropTargetIndex(null);
  };

  const handleThumbKeyDown = (e: React.KeyboardEvent<HTMLButtonElement>, index: number) => {
    if (e.altKey && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
      if (!canReorder) return;
      e.preventDefault();
      e.stopPropagation();
      const targetIndex = e.key === "ArrowUp" ? index - 1 : index + 1;
      if (targetIndex < 0 || targetIndex >= slides.length) {
        return;
      }
      const order = buildReorderedSlideOrder(slides.length, index, targetIndex);
      pendingFocusIndexRef.current = targetIndex;
      onReorderSlides(order, targetIndex);
      return;
    }

    if (e.key === "ArrowUp" || e.key === "ArrowLeft") {
      if (index > 0) {
        e.preventDefault();
        e.stopPropagation();
        onSelectSlide(index - 1);
        thumbButtonRefs.current.get(index - 1)?.focus();
      }
    } else if (e.key === "ArrowDown" || e.key === "ArrowRight") {
      if (index < slides.length - 1) {
        e.preventDefault();
        e.stopPropagation();
        onSelectSlide(index + 1);
        thumbButtonRefs.current.get(index + 1)?.focus();
      }
    }
  };

  const pendingSlide =
    pendingDeleteIndex !== null ? slides[pendingDeleteIndex] ?? null : null;

  return (
    <aside
      className="slides-rail"
      aria-label="Danh sách Slide"
      data-testid="slide-thumbnail-rail"
    >
      <div className="slides-rail-header">
        <button
          type="button"
          className="mdui-btn mdui-btn-sm slides-add-btn"
          disabled={!canModify}
          onClick={() => onInsertSlide(activeSlideIndex)}
          title="Chèn Slide mới sau slide hiện tại"
          data-testid="slide-add-btn"
        >
          + Thêm Slide
        </button>
      </div>

      <div
        className="slides-rail-list"
        role="listbox"
        aria-label="Các slide trong tài liệu"
      >
        {slides.map((slide) => {
          const isActive = slide.index === activeSlideIndex;
          const isDragging = dragIndex === slide.index;
          const isDropBefore =
            dragIndex !== null &&
            dropTargetIndex === slide.index &&
            dragIndex > slide.index;
          const isDropAfter =
            dragIndex !== null &&
            dropTargetIndex === slide.index &&
            dragIndex < slide.index;

          const itemClass = [
            "slide-thumb-item",
            isActive ? "is-active" : "",
            isDragging ? "is-dragging" : "",
            isDropBefore ? "is-drop-before" : "",
            isDropAfter ? "is-drop-after" : ""
          ]
            .filter(Boolean)
            .join(" ");

          return (
            <div
              key={`${slide.index}-${slide.breakBeforeId}`}
              className={itemClass}
              draggable={canReorder}
              onDragStart={(e) => handleDragStart(e, slide.index)}
              onDragOver={(e) => handleDragOver(e, slide.index)}
              onDrop={(e) => handleDrop(e, slide.index)}
              onDragEnd={handleDragEnd}
              data-testid={`slide-thumb-${slide.index}`}
              data-slide-index={slide.index}
            >
              <button
                ref={(el) => {
                  if (el) {
                    thumbButtonRefs.current.set(slide.index, el);
                  } else {
                    thumbButtonRefs.current.delete(slide.index);
                  }
                }}
                type="button"
                role="option"
                aria-selected={isActive}
                aria-label={`Slide ${slide.slideNumberLabel}: ${slide.title}`}
                className="slide-thumb-btn"
                onClick={() => onSelectSlide(slide.index)}
                onKeyDown={(e) => handleThumbKeyDown(e, slide.index)}
              >
                <div className="slide-thumb-top">
                  <span className="slide-thumb-num tabular-nums">
                    {slide.slideNumberLabel}
                  </span>
                  <div className="slide-thumb-badges" aria-hidden="true">
                    {slide.hasTable ? (
                      <span className="slide-thumb-badge" title="Có bảng GFM">
                        Tbl
                      </span>
                    ) : null}
                    {slide.hasCode ? (
                      <span className="slide-thumb-badge" title="Có khối mã">
                        {"</>"}
                      </span>
                    ) : null}
                    {slide.hasImage ? (
                      <span className="slide-thumb-badge" title="Có hình ảnh">
                        Img
                      </span>
                    ) : null}
                    {slide.hasMermaid ? (
                      <span className="slide-thumb-badge" title="Có sơ đồ Mermaid">
                        Mmd
                      </span>
                    ) : null}
                  </div>
                </div>
                <div className="slide-thumb-title">{slide.title}</div>
              </button>

              <button
                type="button"
                className="slide-thumb-delete"
                disabled={!canDelete}
                aria-label={`Xóa Slide ${slide.slideNumberLabel}`}
                title={
                  slides.length <= 1
                    ? "Không thể xóa slide cuối cùng"
                    : `Xóa Slide ${slide.slideNumberLabel}`
                }
                onClick={(e) => {
                  e.stopPropagation();
                  setPendingDeleteIndex(slide.index);
                }}
                data-testid={`slide-delete-btn-${slide.index}`}
              >
                ×
              </button>
            </div>
          );
        })}
      </div>

      {pendingSlide ? (
        <div
          className="mdui-modal-backdrop"
          role="presentation"
          onClick={() => setPendingDeleteIndex(null)}
        >
          <div
            className="mdui-modal mdui-modal-sm"
            role="dialog"
            aria-modal="true"
            aria-labelledby="slide-delete-confirm-title"
            data-testid="slide-delete-confirm-dialog"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="mdui-modal-header">
              <h3 id="slide-delete-confirm-title" className="mdui-modal-title">
                Xóa Slide {pendingSlide.slideNumberLabel}?
              </h3>
              <button
                type="button"
                className="mdui-icon-btn"
                aria-label="Đóng"
                onClick={() => setPendingDeleteIndex(null)}
              >
                ×
              </button>
            </div>
            <div className="mdui-modal-body">
              <p className="slides-confirm-desc">
                Slide <strong>{pendingSlide.slideNumberLabel}</strong> ({pendingSlide.title}) và
                dấu phân tách <code>---</code> liền kề sẽ bị xóa khỏi tài liệu.
              </p>
            </div>
            <div className="mdui-modal-footer">
              <button
                type="button"
                className="mdui-btn"
                onClick={() => setPendingDeleteIndex(null)}
                data-testid="slide-delete-cancel"
              >
                Hủy
              </button>
              <button
                type="button"
                className="mdui-btn mdui-btn-danger"
                onClick={() => {
                  const targetIdx = pendingSlide.index;
                  setPendingDeleteIndex(null);
                  onDeleteSlide(targetIdx);
                }}
                data-testid="slide-delete-confirm"
              >
                Xóa Slide
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </aside>
  );
};
