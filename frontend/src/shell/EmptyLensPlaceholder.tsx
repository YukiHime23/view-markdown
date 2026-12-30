import React from "react";
import { LensKind } from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";

export interface EmptyLensPlaceholderProps {
  lens: LensKind;
  fileName: string;
  onReturnToRaw: () => void;
  onReturnToDocument?: () => void;
}

const LENS_DETAILS: Record<string, { title: string; phase: string; structureHint: string }> = {
  [LensKind.LensDocument]: {
    title: "Document (WYSIWYG)",
    phase: "Giai đoạn 2",
    structureHint:
      "Trình soạn thảo WYSIWYG nhúng GitHub Alerts, Mermaid, KaTeX và đồng bộ BlockID."
  },
  [LensKind.LensKanban]: {
    title: "Kanban Board — Giai đoạn 3",
    phase: "Giai đoạn 3",
    structureHint:
      "Bảng Kanban ánh xạ các Heading cùng cấp chứa danh sách Task (- [ ] / - [x]) và bảo toàn ghi chú đầu/cuối cột (EC-01)."
  },
  [LensKind.LensDataGrid]: {
    title: "Data Grid",
    phase: "Giai đoạn 2",
    structureHint:
      "Bảng dữ liệu tương tác ánh xạ trực tiếp từ bảng GFM chuẩn với sắp xếp/lọc Sidecar-only và nút Commit Sort."
  },
  [LensKind.LensCards]: {
    title: "Card Dashboard — Giai đoạn 3",
    phase: "Giai đoạn 3",
    structureHint:
      "Giao diện thẻ chi tiết chiếu từ bảng GFM hoặc các tiểu mục ### kèm thuộc tính - Key: Value."
  },
  [LensKind.LensSlides]: {
    title: "Slide Deck 16:9 — Giai đoạn 3",
    phase: "Giai đoạn 3",
    structureHint:
      "Trình chiếu 16:9 tách trang theo dấu ngắt --- cấp root (EC-02) kèm dải thumbnail điều hướng."
  }
};

export const EmptyLensPlaceholder: React.FC<EmptyLensPlaceholderProps> = ({
  lens,
  fileName,
  onReturnToRaw,
  onReturnToDocument
}) => {
  const info = LENS_DETAILS[lens] ?? {
    title: "Lens chưa kích hoạt",
    phase: "Giai đoạn sau",
    structureHint: "Góc nhìn này sẽ được mở khóa ở các giai đoạn tiếp theo."
  };

  return (
    <div className="mdui-center-card-wrap" data-testid="empty-lens-placeholder">
      <section className="mdui-empty-card" aria-label={info.title}>
        <h2 className="mdui-empty-title">{info.title}</h2>
        <p className="mdui-empty-desc">{info.structureHint}</p>
        <div className="mdui-empty-note">
          Các góc nhìn <strong>Document (WYSIWYG)</strong>, <strong>Data Grid</strong> và{" "}
          <strong>Raw Markdown</strong> đang sẵn sàng. Chuyển sang góc nhìn này chỉ cập nhật trạng
          thái hiển thị Sidecar và{" "}
          <strong>không bao giờ tự động sửa đổi file {fileName}</strong> (EC-06 / I1).
        </div>
        <div className="mdui-empty-actions">
          {onReturnToDocument ? (
            <button
              type="button"
              className="mdui-btn mdui-btn-primary"
              onClick={onReturnToDocument}
            >
              Quay lại Document
            </button>
          ) : null}
          <button
            type="button"
            className={onReturnToDocument ? "mdui-btn" : "mdui-btn mdui-btn-primary"}
            onClick={onReturnToRaw}
          >
            Mở Raw Markdown
          </button>
        </div>
      </section>
    </div>
  );
};
