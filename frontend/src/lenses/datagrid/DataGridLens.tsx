import {
  forwardRef,
  useEffect,
  useImperativeHandle,
  useMemo,
  useRef,
  useState
} from "react";
import { BlockKind } from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type {
  ActiveSurfaceHandle,
  DataGridLensProps
} from "../../shell/surfaceContracts.ts";
import { DataGridSurface } from "./DataGridSurface.tsx";
import "./datagrid.css";

const STANDARD_TABLE_TEMPLATE = [
  "| Cột 1 | Cột 2 | Cột 3 |",
  "| --- | --- | --- |",
  "| Giá trị 1 | Giá trị 2 | Giá trị 3 |"
].join("\n");

export const DataGridLens = forwardRef<ActiveSurfaceHandle, DataGridLensProps>(
  function DataGridLens(
    {
      sessionId,
      revision,
      document,
      uiState,
      readOnly = false,
      highlight,
      onPatchTable,
      onUpdateGridView,
      onAppendTemplate,
      onReturnToDocument
    },
    ref
  ) {
    const surfaceRef = useRef<ActiveSurfaceHandle | null>(null);
    const [selectedTableIndex, setSelectedTableIndex] = useState<number>(0);

    const tableBlocks = useMemo(() => {
      const blocks = document?.Blocks ?? [];
      return blocks.filter(
        (b) => b.Kind === BlockKind.BlockKindTable && b.Table != null
      );
    }, [document?.Blocks]);

    // Clamp selected index when document table count changes
    useEffect(() => {
      if (tableBlocks.length === 0) {
        setSelectedTableIndex(0);
      } else if (selectedTableIndex >= tableBlocks.length) {
        setSelectedTableIndex(tableBlocks.length - 1);
      }
    }, [selectedTableIndex, tableBlocks.length]);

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

    if (tableBlocks.length === 0) {
      return (
        <div
          className="mdui-center-card-wrap datagrid-empty-wrap"
          data-testid="datagrid-empty-state"
        >
          <section
            className="mdui-empty-card"
            aria-label="Chưa tìm thấy bảng GFM để hiển thị Data Grid"
          >
            <h2 className="mdui-empty-title">
              Chưa tìm thấy bảng GFM để hiển thị Data Grid
            </h2>
            <p className="mdui-empty-desc">
              Tài liệu hiện tại chưa có bảng Markdown chuẩn (GFM table). Chuyển sang góc
              nhìn này chỉ cập nhật trạng thái Sidecar và không tự ý thay đổi nội dung
              file gốc.
            </p>
            <pre className="datagrid-empty-sample" aria-label="Mẫu bảng GFM chuẩn">
              {STANDARD_TABLE_TEMPLATE}
            </pre>
            <div className="mdui-empty-actions">
              <button
                type="button"
                className="mdui-btn mdui-btn-primary"
                onClick={onReturnToDocument}
                data-testid="datagrid-return-document"
              >
                Quay lại Document
              </button>
              <button
                type="button"
                className="mdui-btn"
                disabled={readOnly}
                onClick={() =>
                  void onAppendTemplate(sessionId, revision, STANDARD_TABLE_TEMPLATE)
                }
                data-testid="datagrid-append-template"
              >
                Chèn mẫu bảng chuẩn vào cuối file
              </button>
            </div>
          </section>
        </div>
      );
    }

    const safeIndex = Math.min(selectedTableIndex, tableBlocks.length - 1);
    const activeBlock = tableBlocks[safeIndex];
    const tableKey = `table#${safeIndex}`;
    const gridConfig = uiState.gridViews?.[tableKey];

    const tableSelector =
      tableBlocks.length > 1 ? (
        <label className="datagrid-table-selector-wrap">
          <span className="datagrid-table-selector-label">Bảng:</span>
          <select
            className="datagrid-table-selector"
            aria-label="Chọn bảng dữ liệu"
            value={safeIndex}
            onChange={(e) => {
              const nextIdx = Number.parseInt(e.target.value, 10);
              if (Number.isInteger(nextIdx) && nextIdx >= 0) {
                void surfaceRef.current?.flush().then(() => {
                  setSelectedTableIndex(nextIdx);
                });
              }
            }}
            data-testid="datagrid-table-selector"
          >
            {tableBlocks.map((blk, idx) => {
              const firstHeaders = (blk.Table?.Headers ?? [])
                .slice(0, 3)
                .filter(Boolean)
                .join(", ");
              const label = firstHeaders
                ? `Bảng #${idx + 1} (${firstHeaders})`
                : `Bảng #${idx + 1}`;
              return (
                <option key={blk.ID || idx} value={idx}>
                  {label}
                </option>
              );
            })}
          </select>
        </label>
      ) : null;

    return (
      <div className="datagrid-lens" data-testid="datagrid-lens">
        <DataGridSurface
          ref={surfaceRef}
          mode="full"
          sessionId={sessionId}
          revision={revision}
          block={activeBlock}
          tableIndex={safeIndex}
          gridConfig={gridConfig}
          readOnly={readOnly}
          highlight={highlight}
          onPatchTable={onPatchTable}
          onUpdateGridView={onUpdateGridView}
          headerExtra={tableSelector}
        />
      </div>
    );
  }
);
