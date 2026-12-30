import React from "react";

export type SectionLensMode = "wysiwyg" | "datagrid" | "cards" | "kanban";

export interface SectionLensPillProps {
  sectionKey?: string;
  tableKey?: string;
  kind?: "table" | "kanban";
  activeMode: SectionLensMode;
  onChange: (nextMode: SectionLensMode) => void;
}

export const SectionLensPill: React.FC<SectionLensPillProps> = ({
  sectionKey,
  tableKey,
  kind = "table",
  activeMode,
  onChange
}) => {
  const resolvedKey = sectionKey ?? tableKey ?? "";
  const isKanban = kind === "kanban";

  return (
    <div
      className="mdui-section-lens-pill"
      role="group"
      aria-label={`Chế độ hiển thị cho ${resolvedKey}`}
      data-testid="section-lens-pill"
      data-section-key={resolvedKey}
      data-table-key={!isKanban ? resolvedKey : undefined}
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

      {isKanban ? (
        <button
          type="button"
          className={`mdui-section-lens-btn${activeMode === "kanban" ? " is-active" : ""}`}
          aria-pressed={activeMode === "kanban"}
          onClick={(e) => {
            e.stopPropagation();
            onChange("kanban");
          }}
        >
          Inline Kanban
        </button>
      ) : (
        <>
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
          <button
            type="button"
            className={`mdui-section-lens-btn${activeMode === "cards" ? " is-active" : ""}`}
            aria-pressed={activeMode === "cards"}
            onClick={(e) => {
              e.stopPropagation();
              onChange("cards");
            }}
          >
            Cards
          </button>
        </>
      )}
    </div>
  );
};
