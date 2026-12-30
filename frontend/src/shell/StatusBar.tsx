import React from "react";
import type { SessionViewDTO } from "../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import type { DocumentUIState, LensKind } from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";

export interface StatusBarProps {
  session: SessionViewDTO | null;
  activeLens: LensKind | null;
  onToggleAutoSave?: (enabled: boolean) => void;
  onResetSidecarViewRules?: () => void;
}

export function formatLineEndingLabel(session: SessionViewDTO): {
  label: string;
  detail: string;
} {
  const style = session.style;
  const lf = style?.LFCount ?? 0;
  const crlf = style?.CRLFCount ?? 0;

  if (style?.MixedLineEndings) {
    return {
      label: "Mixed (LF/CRLF)",
      detail: `Hỗn hợp xuống dòng (không tự động chuẩn hóa): LF=${lf}, CRLF=${crlf}`
    };
  }
  if (style?.LineEnding === "\r\n") {
    return {
      label: "CRLF",
      detail: `Windows CRLF (\\r\\n): LF=${lf}, CRLF=${crlf}`
    };
  }
  return {
    label: "LF",
    detail: `POSIX LF (\\n): LF=${lf}, CRLF=${crlf}`
  };
}

function summarizeSidecarViewRules(uiState?: DocumentUIState | null): {
  totalCount: number;
  parts: string[];
} {
  if (!uiState) {
    return { totalCount: 0, parts: [] };
  }

  let sectionCount = 0;
  for (const val of Object.values(uiState.sectionLenses ?? {})) {
    if (val) {
      sectionCount += 1;
    }
  }

  let sortCount = 0;
  let filterCount = 0;
  let hiddenCount = 0;
  for (const cfg of Object.values(uiState.gridViews ?? {})) {
    if (!cfg) continue;
    sortCount += cfg.sort?.length ?? 0;
    filterCount += cfg.filters?.length ?? 0;
    hiddenCount += cfg.hiddenColumns?.length ?? 0;
  }

  let cardCount = 0;
  for (const cfg of Object.values(uiState.cardViews ?? {})) {
    if (!cfg) continue;
    if ((cfg.searchQuery ?? "").trim() !== "") {
      cardCount += 1;
    }
    for (const vals of Object.values(cfg.attributeFilters ?? {})) {
      if (vals && vals.length > 0) {
        cardCount += 1;
      }
    }
  }

  const kanbanCount = uiState.kanbanHeadingLv ? 1 : 0;
  const totalCount =
    sectionCount + sortCount + filterCount + hiddenCount + cardCount + kanbanCount;

  const parts: string[] = [];
  if (sortCount > 0) parts.push(`Sort: ${sortCount}`);
  if (filterCount > 0) parts.push(`Filter: ${filterCount}`);
  if (hiddenCount > 0) parts.push(`Ẩn cột: ${hiddenCount}`);
  if (cardCount > 0) parts.push(`Cards: ${cardCount}`);
  if (sectionCount > 0) parts.push(`Section: ${sectionCount}`);
  if (kanbanCount > 0) parts.push(`Kanban H${uiState.kanbanHeadingLv}`);

  return { totalCount, parts };
}

export const StatusBar: React.FC<StatusBarProps> = ({
  session,
  activeLens,
  onToggleAutoSave,
  onResetSidecarViewRules
}) => {
  if (!session) {
    return (
      <footer className="mdui-statusbar" data-testid="status-bar">
        <div className="mdui-status-group">
          <span className="mdui-status-item">Chưa mở tài liệu</span>
        </div>
        <div className="mdui-status-group">
          <span className="mdui-pill mdui-pill-sidecar">Sidecar-only</span>
        </div>
      </footer>
    );
  }

  const lineEnding = formatLineEndingLabel(session);
  const encodingLabel = session.hasUtf8Bom ? "UTF-8 BOM" : "UTF-8";
  const uiState = session.uiState;
  const ruleSummary = summarizeSidecarViewRules(uiState);
  const effectiveLensLabel = activeLens ?? uiState?.activeLens ?? "wysiwyg";

  return (
    <footer className="mdui-statusbar" data-testid="status-bar">
      <div className="mdui-status-group">
        <span
          className="mdui-status-item"
          data-testid="status-save-state"
          style={{
            color: session.dirty ? "var(--signal-amber)" : "var(--text-muted)",
            fontWeight: session.dirty ? 600 : 500
          }}
        >
          {session.dirty ? "Chưa lưu *" : "Đã lưu"}
        </span>

        {onToggleAutoSave ? (
          <button
            type="button"
            className="mdui-status-btn"
            data-testid="status-autosave-toggle"
            aria-pressed={session.autoSaveEnabled}
            onClick={() => onToggleAutoSave(!session.autoSaveEnabled)}
            title="Bật/tắt tự động lưu sau khi ngừng gõ"
          >
            {session.autoSaveEnabled ? "Auto-save ON" : "Auto-save OFF"}
          </button>
        ) : (
          <span className="mdui-status-item">
            {session.autoSaveEnabled ? "Auto-save ON" : "Auto-save OFF"}
          </span>
        )}

        <span className="mdui-status-item tabular-nums" data-testid="status-encoding">
          {encodingLabel}
        </span>

        <span
          className="mdui-status-item tabular-nums"
          data-testid="status-line-ending"
          title={lineEnding.detail}
        >
          {lineEnding.label}
        </span>

        <span className="mdui-status-item tabular-nums" title="Revision hiện tại trong RAM">
          rev {session.revision}
        </span>
      </div>

      <div className="mdui-status-group">
        {session.orphaned ? (
          <span className="mdui-pill mdui-pill-danger" data-testid="status-orphaned-badge">
            Orphaned
          </span>
        ) : null}

        {session.isLargeFile ? (
          <span
            className="mdui-pill mdui-pill-warning"
            data-testid="status-large-file-badge"
            title="File vượt ngưỡng 5 MiB — khuyến nghị dùng Raw Markdown để bảo vệ bộ nhớ (EC-10)"
          >
            Large File (&gt; 5 MiB)
          </span>
        ) : null}

        {session.subscriberCount > 1 ? (
          <span className="mdui-status-item tabular-nums" data-testid="status-sync-windows">
            {session.subscriberCount} cửa sổ đồng bộ
          </span>
        ) : null}

        {ruleSummary.totalCount > 0 ? (
          <span
            className="mdui-pill mdui-sidecar-filter-badge"
            data-testid="sidecar-filter-badge"
            title="Bộ lọc / sắp xếp / ẩn cột chỉ lưu ở SQLite Sidecar (không ghi vào file .md)"
          >
            <span>Sidecar View: {ruleSummary.parts.join(" · ")}</span>
            {onResetSidecarViewRules ? (
              <button
                type="button"
                className="mdui-sidecar-filter-clear"
                aria-label="Đặt lại quy tắc hiển thị Sidecar"
                title="Xóa toàn bộ bộ lọc, sắp xếp và ẩn cột Sidecar"
                onClick={onResetSidecarViewRules}
              >
                ×
              </button>
            ) : null}
          </span>
        ) : null}

        <span
          className="mdui-pill mdui-pill-sidecar"
          data-testid="status-sidecar-pill"
          title="Mọi cấu hình hiển thị được lưu ngoài file .md trong SQLite Sidecar (I1)"
        >
          Sidecar-only · {effectiveLensLabel}
          {ruleSummary.totalCount > 0 ? ` (${ruleSummary.totalCount} view rules)` : ""}
        </span>
      </div>
    </footer>
  );
};
