import React from "react";
import { ConflictAction } from "../../bindings/github.com/antigravity/mdui/internal/session/models.js";

export interface ConflictBannerProps {
  fileName: string;
  externalSha256?: string;
  busy?: boolean;
  onResolve: (action: ConflictAction) => void;
}

export const ConflictBanner: React.FC<ConflictBannerProps> = ({
  fileName,
  externalSha256,
  busy = false,
  onResolve
}) => {
  return (
    <div
      className="mdui-banner"
      role="alert"
      aria-live="assertive"
      data-testid="conflict-banner"
    >
      <div className="mdui-banner-msg">
        <span>
          Xung đột file ngoài: <strong>{fileName}</strong> đã thay đổi trên đĩa trong lúc bản nháp
          trong RAM chưa lưu.
        </span>
        {externalSha256 ? (
          <span className="mdui-diff-hash" title={externalSha256}>
            ({externalSha256.slice(0, 8)})
          </span>
        ) : null}
      </div>
      <div className="mdui-banner-actions">
        <button
          type="button"
          className="mdui-btn mdui-btn-sm"
          disabled={busy}
          onClick={() => onResolve(ConflictAction.ConflictReloadFromDisk)}
        >
          Nạp lại từ đĩa
        </button>
        <button
          type="button"
          className="mdui-btn mdui-btn-sm mdui-btn-danger"
          disabled={busy}
          onClick={() => onResolve(ConflictAction.ConflictOverwriteDisk)}
        >
          Ghi đè lên đĩa
        </button>
        <button
          type="button"
          className="mdui-btn mdui-btn-sm"
          disabled={busy}
          onClick={() => onResolve(ConflictAction.ConflictInspectDiff)}
        >
          Xem Diff
        </button>
      </div>
    </div>
  );
};

export interface OrphanedBannerProps {
  fileName: string;
  onSaveRestore: () => void;
}

export const OrphanedBanner: React.FC<OrphanedBannerProps> = ({ fileName, onSaveRestore }) => {
  return (
    <div
      className="mdui-banner is-danger"
      role="alert"
      aria-live="polite"
      data-testid="orphaned-banner"
    >
      <div className="mdui-banner-msg">
        <span>
          <strong>{fileName}</strong>: File đã bị xóa/di chuyển ngoài đĩa — nhấn Ctrl+S để khôi
          phục.
        </span>
      </div>
      <div className="mdui-banner-actions">
        <button
          type="button"
          className="mdui-btn mdui-btn-sm mdui-btn-danger"
          onClick={onSaveRestore}
        >
          Khôi phục file (Ctrl+S)
        </button>
      </div>
    </div>
  );
};
