import { forwardRef, useImperativeHandle, useMemo, useRef } from "react";
import type {
  BlockID,
  ParsedDocument
} from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { SessionViewDTO } from "../../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import type { DocumentUIState } from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import type {
  KanbanAddColumnRequest,
  KanbanAddTaskRequest,
  KanbanMoveRequest
} from "../../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import type {
  ActiveSurfaceHandle,
  SurfaceHighlightState
} from "../../shell/surfaceContracts.ts";
import { KanbanBoardSurface } from "./KanbanBoardSurface.tsx";
import { buildKanbanBoardModel } from "./kanbanModel.ts";
import "./kanban.css";

const STANDARD_KANBAN_TEMPLATE = [
  "## Cần làm",
  "",
  "- [ ] Thiết kế cấu trúc tài liệu",
  "- [ ] Viết nội dung chi tiết",
  "",
  "## Đang làm",
  "",
  "- [ ] Rà soát và hoàn thiện",
  "",
  "## Hoàn thành",
  "",
  "- [x] Khởi tạo bảng Kanban"
].join("\n");

export interface KanbanLensProps {
  sessionId: string;
  revision: number;
  document: ParsedDocument | null;
  uiState: DocumentUIState;
  readOnly?: boolean;
  highlight?: SurfaceHighlightState;
  onMoveKanbanTask: (
    sessionId: string,
    baseRev: number,
    req: KanbanMoveRequest
  ) => Promise<SessionViewDTO | null | void>;
  onAddKanbanTask: (
    sessionId: string,
    baseRev: number,
    req: KanbanAddTaskRequest
  ) => Promise<SessionViewDTO | null | void>;
  onAddKanbanColumn: (
    sessionId: string,
    baseRev: number,
    req: KanbanAddColumnRequest
  ) => Promise<SessionViewDTO | null | void>;
  onToggleTask: (
    sessionId: string,
    baseRev: number,
    taskBlockId: BlockID,
    checked: boolean
  ) => Promise<SessionViewDTO | null | void>;
  onReplaceBlockMarkdown: (
    sessionId: string,
    baseRev: number,
    blockId: BlockID,
    rawMarkdown: string
  ) => Promise<SessionViewDTO | null | void>;
  onUpdateKanbanHeadingLv: (
    sessionId: string,
    level: number
  ) => Promise<DocumentUIState | null | void>;
  onAppendTemplate: (
    sessionId: string,
    baseRev: number,
    snippetMarkdown: string
  ) => Promise<SessionViewDTO | null | void>;
  onReturnToDocument: () => void;
}

export const KanbanLens = forwardRef<ActiveSurfaceHandle, KanbanLensProps>(
  function KanbanLens(
    {
      sessionId,
      revision,
      document,
      uiState,
      readOnly = false,
      highlight,
      onMoveKanbanTask,
      onAddKanbanTask,
      onAddKanbanColumn,
      onToggleTask,
      onReplaceBlockMarkdown,
      onUpdateKanbanHeadingLv,
      onAppendTemplate,
      onReturnToDocument
    },
    ref
  ) {
    const surfaceRef = useRef<ActiveSurfaceHandle | null>(null);
    const kanbanHeadingLv = uiState.kanbanHeadingLv ?? 0;

    const model = useMemo(
      () => buildKanbanBoardModel(document, kanbanHeadingLv),
      [document, kanbanHeadingLv]
    );

    useImperativeHandle(
      ref,
      () => ({
        flush: async () => {
          await surfaceRef.current?.flush();
        },
        focus: () => {
          surfaceRef.current?.focus?.();
        }
      }),
      []
    );

    // EC-06: EmptyLensState ONLY when kanbanHeadingLv === 0 and no Kanban columns exist.
    // When kanbanHeadingLv > 0 yields 0 columns, keep KanbanBoardSurface mounted so its
    // heading level selector and "Quay về Tự động" remain accessible.
    if (kanbanHeadingLv === 0 && model.columns.length === 0) {
      return (
        <div
          className="mdui-center-card-wrap kanban-empty-wrap"
          data-testid="kanban-empty-state"
        >
          <section
            className="mdui-empty-card"
            aria-label="Chưa tìm thấy bảng Kanban để hiển thị"
          >
            <div className="kanban-empty-icon" aria-hidden="true">
              <svg
                width="28"
                height="28"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.6"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <rect x="3" y="4" width="5" height="14" rx="1.5" />
                <rect x="10" y="4" width="5" height="9" rx="1.5" />
                <rect x="17" y="4" width="4" height="16" rx="1.5" />
              </svg>
            </div>
            <h2 className="mdui-empty-title">
              Chưa tìm thấy bảng Kanban để hiển thị
            </h2>
            <p className="mdui-empty-desc">
              Bảng Kanban ánh xạ các Heading cùng cấp (ví dụ <code>## Cần làm</code>)
              chứa danh sách tác vụ (<code>- [ ]</code> / <code>- [x]</code>). Chuyển
              sang góc nhìn này chỉ lưu trạng thái Sidecar và không tự ý thay đổi file
              gốc.
            </p>
            <pre className="kanban-empty-sample" aria-label="Mẫu Kanban Markdown chuẩn">
              {STANDARD_KANBAN_TEMPLATE}
            </pre>
            <div className="mdui-empty-actions">
              <button
                type="button"
                className="mdui-btn mdui-btn-primary"
                onClick={onReturnToDocument}
                data-testid="kanban-return-document"
              >
                Quay lại Document
              </button>
              <button
                type="button"
                className="mdui-btn"
                disabled={readOnly}
                onClick={() =>
                  void onAppendTemplate(sessionId, revision, STANDARD_KANBAN_TEMPLATE)
                }
                data-testid="kanban-append-template"
              >
                Chèn mẫu Kanban chuẩn vào cuối file
              </button>
            </div>
          </section>
        </div>
      );
    }

    return (
      <div className="kanban-lens" data-testid="kanban-lens">
        <KanbanBoardSurface
          ref={surfaceRef}
          mode="full"
          sessionId={sessionId}
          revision={revision}
          document={document}
          kanbanHeadingLv={kanbanHeadingLv}
          readOnly={readOnly}
          highlight={highlight}
          onMoveKanbanTask={onMoveKanbanTask}
          onAddKanbanTask={onAddKanbanTask}
          onAddKanbanColumn={onAddKanbanColumn}
          onToggleTask={onToggleTask}
          onReplaceBlockMarkdown={onReplaceBlockMarkdown}
          onUpdateKanbanHeadingLv={onUpdateKanbanHeadingLv}
        />
      </div>
    );
  }
);
