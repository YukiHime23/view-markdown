import React from "react";
import {
  ConflictAction,
  type DiffPayload
} from "../../bindings/github.com/antigravity/mdui/internal/session/models.js";

export interface DiffModalProps {
  fileName: string;
  diff: DiffPayload;
  busy?: boolean;
  onClose: () => void;
  onResolve: (action: ConflictAction) => void;
}

export const DiffModal: React.FC<DiffModalProps> = ({
  fileName,
  diff,
  busy = false,
  onClose,
  onResolve
}) => {
  return (
    <div
      className="mdui-modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-labelledby="mdui-diff-modal-title"
      data-testid="diff-modal"
    >
      <div className="mdui-modal">
        <div className="mdui-modal-header">
          <h2 id="mdui-diff-modal-title" className="mdui-modal-title">
            So sánh xung đột (Read-only): {fileName}
          </h2>
          <button
            type="button"
            className="mdui-btn mdui-btn-sm mdui-btn-ghost"
            onClick={onClose}
          >
            Đóng
          </button>
        </div>

        <div className="mdui-modal-body">
          <div className="mdui-diff-grid">
            <section className="mdui-diff-pane" aria-label="Nội dung trên đĩa (Disk)">
              <div className="mdui-diff-pane-header">
                <span>Trên đĩa (Disk)</span>
                <span className="mdui-diff-hash" title={diff.diskSha256}>
                  SHA-256: {diff.diskSha256 ? diff.diskSha256.slice(0, 12) : "—"}
                </span>
              </div>
              <pre className="mdui-diff-pre">{diff.diskContent}</pre>
            </section>

            <section className="mdui-diff-pane" aria-label="Bản nháp trong RAM (Memory)">
              <div className="mdui-diff-pane-header">
                <span>Trong RAM (Memory)</span>
                <span className="mdui-diff-hash" title={diff.memorySha256}>
                  SHA-256: {diff.memorySha256 ? diff.memorySha256.slice(0, 12) : "—"}
                </span>
              </div>
              <pre className="mdui-diff-pre">{diff.memoryContent}</pre>
            </section>
          </div>
        </div>

        <div className="mdui-modal-footer">
          <button
            type="button"
            className="mdui-btn"
            disabled={busy}
            onClick={() => onResolve(ConflictAction.ConflictReloadFromDisk)}
          >
            Nạp lại từ đĩa
          </button>
          <button
            type="button"
            className="mdui-btn mdui-btn-danger"
            disabled={busy}
            onClick={() => onResolve(ConflictAction.ConflictOverwriteDisk)}
          >
            Ghi đè lên đĩa
          </button>
          <button type="button" className="mdui-btn" onClick={onClose}>
            Đóng
          </button>
        </div>
      </div>
    </div>
  );
};
