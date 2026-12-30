import React from "react";

export type SectionLensMode = "wysiwyg" | "datagrid";

export interface SectionLensPillProps {
  tableKey: string;
  activeMode: SectionLensMode;
  onChange: (nextMode: SectionLensMode) => void;
}

export const SectionLensPill: React.FC<SectionLensPillProps> = ({
  tableKey,
  activeMode,
  onChange
}) => {
  return (
    <div
      className="mdui-section-lens-pill"
      role="group"
      aria-label={`Chế độ hiển thị cho ${tableKey}`}
      data-testid="section-lens-pill"
      data-table-key={tableKey}
    >
      <button
        type="button"
        className={`mdui-section-lens-btn${activeMode === "wysiwyg" ? " is-active" : ""}`}
        aria-pressed={activeMode === "wysiwyg"}
        onClick={(e) => {
          e.stopPropagation();
          onChange("wysiwyg");
        }}
      >
        Document ▾
      </button>
      <button
        type="button"
        className={`mdui-section-lens-btn${activeMode === "datagrid" ? " is-active" : ""}`}
        aria-pressed={activeMode === "datagrid"}
        onClick={(e) => {
          e.stopPropagation();
          onChange("datagrid");
        }}
      >
        Data Grid
      </button>
    </div>
  );
};
