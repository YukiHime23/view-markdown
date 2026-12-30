import React from "react";
import { LensKind } from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";

export interface LensOption {
  kind: LensKind;
  label: string;
  implemented: boolean;
}

export const LENS_OPTIONS: LensOption[] = [
  { kind: LensKind.LensDocument, label: "Document", implemented: true },
  { kind: LensKind.LensKanban, label: "Kanban", implemented: false },
  { kind: LensKind.LensDataGrid, label: "Data Grid", implemented: true },
  { kind: LensKind.LensCards, label: "Cards", implemented: false },
  { kind: LensKind.LensSlides, label: "Slides", implemented: false },
  { kind: LensKind.LensRaw, label: "Raw", implemented: true }
];

export interface ViewSwitcherProps {
  activeLens: LensKind;
  onSelectLens: (lens: LensKind) => void;
  disabled?: boolean;
}

export const ViewSwitcher: React.FC<ViewSwitcherProps> = ({
  activeLens,
  onSelectLens,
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
        return (
          <button
            key={opt.kind}
            type="button"
            role="tab"
            aria-selected={selected}
            disabled={disabled}
            className={`mdui-view-tab${selected ? " is-active" : ""}${opt.implemented ? " is-implemented" : ""}`}
            title={
              opt.implemented
                ? `${opt.label} (Đang kích hoạt)`
                : `${opt.label} (Sắp ra mắt ở Giai đoạn 3)`
            }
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
