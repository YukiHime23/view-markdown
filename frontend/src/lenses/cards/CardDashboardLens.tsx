import { forwardRef, useImperativeHandle, useMemo, useRef } from "react";
import type { ParsedDocument } from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { SessionViewDTO } from "../../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import type {
  CardViewConfig,
  DocumentUIState
} from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import type {
  StructuredSectionPatchRequest,
  TablePatchRequest
} from "../../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import type {
  ActiveSurfaceHandle,
  SurfaceHighlightState
} from "../../shell/surfaceContracts.ts";
import { CardDashboardSurface } from "./CardDashboardSurface.tsx";
import { buildCardSources } from "./cardViewEngine.ts";
import "./cards.css";

export const STANDARD_CARD_SECTION_TEMPLATE = [
  "### Mục mẫu",
  "",
  "- **Trạng thái**: Đang làm",
  "- **Phụ trách**: Team",
  "",
  "Mô tả chi tiết."
].join("\n");

export interface CardDashboardLensProps {
  sessionId: string;
  revision: number;
  document: ParsedDocument | null;
  uiState: DocumentUIState;
  readOnly?: boolean;
  highlight?: SurfaceHighlightState;
  onPatchTable: (
    sessionId: string,
    baseRev: number,
    req: TablePatchRequest
  ) => Promise<SessionViewDTO | null | void>;
  onPatchStructuredSection: (
    sessionId: string,
    baseRev: number,
    req: StructuredSectionPatchRequest
  ) => Promise<SessionViewDTO | null | void>;
  onUpdateCardView: (
    sessionId: string,
    sourceKey: string,
    config: CardViewConfig
  ) => Promise<DocumentUIState | null | void>;
  onAppendTemplate: (
    sessionId: string,
    baseRev: number,
    snippetMarkdown: string
  ) => Promise<SessionViewDTO | null | void>;
  onReturnToDocument: () => void;
}

export const CardDashboardLens = forwardRef<
  ActiveSurfaceHandle,
  CardDashboardLensProps
>(function CardDashboardLens(
  {
    sessionId,
    revision,
    document,
    uiState,
    readOnly = false,
    highlight,
    onPatchTable,
    onPatchStructuredSection,
    onUpdateCardView,
    onAppendTemplate,
    onReturnToDocument
  },
  ref
) {
  const surfaceRef = useRef<ActiveSurfaceHandle | null>(null);
  const sources = useMemo(() => buildCardSources(document), [document]);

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

  if (sources.length === 0) {
    return (
      <div
        className="mdui-center-card-wrap cards-empty-wrap"
        data-testid="cards-empty-state"
      >
        <section
          className="mdui-empty-card"
          aria-label="Chưa tìm thấy bảng GFM hoặc tiểu mục cấu trúc để hiển thị Cards"
        >
          <h2 className="mdui-empty-title">
            Chưa có Bảng GFM hoặc Tiểu mục cấu trúc để hiển thị Cards
          </h2>
          <p className="mdui-empty-desc">
            Card Dashboard chiếu tự động từ bảng Markdown (GFM table) hoặc các tiểu mục
            lặp lại kèm danh sách <code>- Key: Value</code>. Chuyển sang góc nhìn này
            chỉ lưu trạng thái Sidecar và không tự ý thay đổi file gốc.
          </p>
          <pre className="cards-empty-sample" aria-label="Mẫu tiểu mục chuẩn">
            {STANDARD_CARD_SECTION_TEMPLATE}
          </pre>
          <div className="mdui-empty-actions">
            <button
              type="button"
              className="mdui-btn mdui-btn-primary"
              onClick={onReturnToDocument}
              data-testid="cards-return-document"
            >
              Quay lại Document
            </button>
            <button
              type="button"
              className="mdui-btn"
              disabled={readOnly}
              onClick={() =>
                void onAppendTemplate(sessionId, revision, STANDARD_CARD_SECTION_TEMPLATE)
              }
              data-testid="cards-append-template"
            >
              Chèn mẫu tiểu mục chuẩn vào cuối file
            </button>
          </div>
        </section>
      </div>
    );
  }

  return (
    <div className="cards-lens" data-testid="cards-lens">
      <CardDashboardSurface
        ref={surfaceRef}
        mode="full"
        sessionId={sessionId}
        revision={revision}
        document={document}
        cardViews={uiState.cardViews}
        readOnly={readOnly}
        highlight={highlight}
        onPatchTable={onPatchTable}
        onPatchStructuredSection={onPatchStructuredSection}
        onUpdateCardView={onUpdateCardView}
        onAppendTemplate={onAppendTemplate}
      />
    </div>
  );
});
