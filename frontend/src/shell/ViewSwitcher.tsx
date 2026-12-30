import React from "react";
import { LensKind } from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";

export interface LensOption {
  kind: LensKind;
  label: string;
  implemented: boolean;
}

export const LENS_OPTIONS: LensOption[] = [
  { kind: LensKind.LensDocument, label: "Document", implemented: true },
  { kind: LensKind.LensKanban, label: "Kanban", implemented: true },
  { kind: LensKind.LensDataGrid, label: "Data Grid", implemented: true },
  { kind: LensKind.LensCards, label: "Cards", implemented: true },
  { kind: LensKind.LensSlides, label: "Slides", implemented: true },
  { kind: LensKind.LensRaw, label: "Raw", implemented: true }
];

export interface LensAvailability {
  hasTables: boolean;
  hasKanbanTasks: boolean;
  hasCardSources: boolean;
  slideCount: number;
  hasFrontmatter: boolean;
}

export interface ViewSwitcherProps {
  activeLens: LensKind;
  onSelectLens: (lens: LensKind) => void;
  availability?: LensAvailability;
  disabled?: boolean;
}

function resolveStructureStatus(
  kind: LensKind,
  availability?: LensAvailability
): "has-structure" | "no-structure" | null {
  if (!availability) return null;
  switch (kind) {
    case LensKind.LensKanban:
      return availability.hasKanbanTasks ? "has-structure" : "no-structure";
    case LensKind.LensDataGrid:
      return availability.hasTables ? "has-structure" : "no-structure";
    case LensKind.LensCards:
      return availability.hasCardSources ? "has-structure" : "no-structure";
    case LensKind.LensSlides:
      return availability.slideCount > 0 ? "has-structure" : "no-structure";
    case LensKind.LensDocument:
    case LensKind.LensRaw:
    default:
      return "has-structure";
  }
}

export const ViewSwitcher: React.FC<ViewSwitcherProps> = ({
  activeLens,
  onSelectLens,
  availability,
  disabled = false
}) => {
  return (
    <div
      className="mdui-view-switcher"
      role="tablist"
      aria-label="Chuyển đổi góc nhìn tài liệu (Document View Switcher)"
    >
      {LENS_OPTIONS.map((opt) => {
        const selected = activeLens === opt.kind;
        const structureClass = resolveStructureStatus(opt.kind, availability);
        const classNames = [
          "mdui-view-tab",
          selected ? "is-active" : "",
          opt.implemented ? "is-implemented" : "",
          structureClass ?? ""
        ]
          .filter(Boolean)
          .join(" ");

        const title =
          structureClass === "no-structure"
            ? `${opt.label} (Chưa phát hiện cấu trúc khớp — bấm để xem hướng dẫn)`
            : `${opt.label} (Đang kích hoạt)`;

        return (
          <button
            key={opt.kind}
            type="button"
            role="tab"
            aria-selected={selected}
            disabled={disabled}
            className={classNames}
            title={title}
            onClick={() => onSelectLens(opt.kind)}
          >
            <span className="mdui-view-tab-dot" aria-hidden="true" />
            <span>{opt.label}</span>
          </button>
        );
      })}
    </div>
  );
};
