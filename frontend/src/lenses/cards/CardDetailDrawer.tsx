import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
  useState
} from "react";
import {
  SectionKeyValueEntry,
  TableCellEdit
} from "../../../bindings/github.com/antigravity/mdui/internal/mdpatch/models.js";
import type { SessionViewDTO } from "../../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import {
  StructuredSectionPatchRequest,
  TablePatchRequest
} from "../../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";
import type { ActiveSurfaceHandle } from "../../shell/surfaceContracts.ts";
import type { DashboardCardItem, DashboardCardSource } from "./cardViewEngine.ts";

export interface CardDetailDrawerProps {
  card: DashboardCardItem | null;
  source: DashboardCardSource | null;
  sessionId: string;
  revision: number;
  readOnly?: boolean;
  onClose: () => void;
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
}

interface DraftAttributeRow {
  rowUid: string;
  key: string;
  value: string;
  colIndex?: number;
  boldKey: boolean;
}

function makeDraftAttrs(card: DashboardCardItem): DraftAttributeRow[] {
  return card.attributes.map((attr, idx) => ({
    rowUid: `${card.cardId}-attr-${idx}`,
    key: attr.key,
    value: card.sourceKind === "table" ? attr.rawValue : attr.value,
    colIndex: attr.colIndex,
    boldKey: attr.boldKey
  }));
}

function sanitizeHeadingTitle(raw: string): string {
  return raw.replace(/[\r\n]+/g, " ");
}

export const CardDetailDrawer = forwardRef<ActiveSurfaceHandle, CardDetailDrawerProps>(
  function CardDetailDrawer(
    {
      card,
      source,
      sessionId,
      revision,
      readOnly = false,
      onClose,
      onPatchTable,
      onPatchStructuredSection
    },
    ref
  ) {
    const [draftTitle, setDraftTitle] = useState<string>("");
    const [draftAttrs, setDraftAttrs] = useState<DraftAttributeRow[]>([]);
    const [draftBody, setDraftBody] = useState<string>("");
    const [validationError, setValidationError] = useState<string | null>(null);
    const [saving, setSaving] = useState<boolean>(false);

    const drawerRef = useRef<HTMLElement | null>(null);
    const attrSeqRef = useRef<number>(0);

    // Refs for deterministic synchronous flush()
    const cardRef = useRef<DashboardCardItem | null>(card);
    const sourceRef = useRef<DashboardCardSource | null>(source);
    const sessionIdRef = useRef<string>(sessionId);
    const revisionRef = useRef<number>(revision);
    const readOnlyRef = useRef<boolean>(readOnly);
    const draftTitleRef = useRef<string>(draftTitle);
    const draftAttrsRef = useRef<DraftAttributeRow[]>(draftAttrs);
    const draftBodyRef = useRef<string>(draftBody);
    const baselineRef = useRef<{
      cardId: string;
      title: string;
      attrs: DraftAttributeRow[];
      body: string;
    } | null>(null);
    const inFlightRef = useRef<Promise<void> | null>(null);

    cardRef.current = card;
    sourceRef.current = source;
    sessionIdRef.current = sessionId;
    revisionRef.current = revision;
    readOnlyRef.current = readOnly;
    draftTitleRef.current = draftTitle;
    draftAttrsRef.current = draftAttrs;
    draftBodyRef.current = draftBody;

    // Sync local draft state whenever card identity or card baseline values change
    useEffect(() => {
      if (!card) {
        baselineRef.current = null;
        setDraftTitle("");
        setDraftAttrs([]);
        setDraftBody("");
        setValidationError(null);
        return;
      }

      const initialTitle = card.sourceKind === "table" ? card.rawTitle : card.title;
      const initialAttrs = makeDraftAttrs(card);
      const initialBody = card.bodyMarkdown ?? "";

      setDraftTitle(initialTitle);
      setDraftAttrs(initialAttrs);
      setDraftBody(initialBody);
      draftTitleRef.current = initialTitle;
      draftAttrsRef.current = initialAttrs;
      draftBodyRef.current = initialBody;
      baselineRef.current = {
        cardId: card.cardId,
        title: initialTitle,
        attrs: initialAttrs,
        body: initialBody
      };
      setValidationError(null);
    }, [card]);

    const commitPendingEdits = useCallback(async (): Promise<void> => {
      if (inFlightRef.current) {
        await inFlightRef.current;
      }

      const activeCard = cardRef.current;
      const activeSource = sourceRef.current;
      const baseline = baselineRef.current;
      if (!activeCard || !activeSource || !baseline || readOnlyRef.current) {
        return;
      }
      if (baseline.cardId !== activeCard.cardId) {
        return;
      }

      const currTitle = draftTitleRef.current;
      const currAttrs = draftAttrsRef.current;
      const currBody = draftBodyRef.current;

      if (activeCard.sourceKind === "table") {
        if (!activeSource.blockId || activeCard.originalRowIndex === undefined) {
          return;
        }
        const edits: TableCellEdit[] = [];
        if (currTitle !== baseline.title) {
          edits.push(
            new TableCellEdit({
              Row: activeCard.originalRowIndex,
              Col: 0,
              Value: currTitle
            })
          );
        }
        for (let i = 0; i < currAttrs.length; i++) {
          const attr = currAttrs[i];
          const baseAttr = baseline.attrs[i];
          if (attr.colIndex !== undefined && attr.value !== (baseAttr?.value ?? "")) {
            edits.push(
              new TableCellEdit({
                Row: activeCard.originalRowIndex,
                Col: attr.colIndex,
                Value: attr.value
              })
            );
          }
        }

        if (edits.length === 0) {
          return;
        }

        const work = (async () => {
          setSaving(true);
          setValidationError(null);
          try {
            const res = await onPatchTable(
              sessionIdRef.current,
              revisionRef.current,
              new TablePatchRequest({
                blockId: activeSource.blockId!,
                cellEdits: edits
              })
            );
            if (res && typeof res.revision === "number") {
              revisionRef.current = res.revision;
            }
            baselineRef.current = {
              cardId: activeCard.cardId,
              title: currTitle,
              attrs: currAttrs.map((a) => ({ ...a })),
              body: currBody
            };
          } catch (err) {
            setValidationError(
              err instanceof Error ? err.message : "Không thể cập nhật bảng"
            );
            throw err;
          } finally {
            setSaving(false);
          }
        })();

        inFlightRef.current = work;
        try {
          await work;
        } finally {
          if (inFlightRef.current === work) {
            inFlightRef.current = null;
          }
        }
        return;
      }

      // Heading-backed StructuredSection atomic commit
      if (!activeCard.headingBlockId) {
        return;
      }

      const cleanTitle = sanitizeHeadingTitle(currTitle);
      const titleChanged = cleanTitle !== baseline.title;
      const bodyChanged = currBody !== baseline.body;

      // Filter out completely blank newly-added rows (both key and value empty)
      const effectiveAttrs = currAttrs.filter(
        (row) => row.key.trim() !== "" || row.value.trim() !== ""
      );

      for (const row of effectiveAttrs) {
        const trimmedKey = row.key.trim();
        if (!trimmedKey) {
          setValidationError("Tên thuộc tính không được để trống khi đã nhập giá trị.");
          return;
        }
        if (/[\r\n]/.test(trimmedKey)) {
          setValidationError(
            `Tên thuộc tính "${trimmedKey}" không được chứa ký tự xuống dòng.`
          );
          return;
        }
        if (row.boldKey && trimmedKey.includes("**")) {
          setValidationError(
            `Tên thuộc tính in đậm "${trimmedKey}" không được chứa "**".`
          );
          return;
        }
        if (!row.boldKey && trimmedKey.includes(":")) {
          setValidationError(
            `Tên thuộc tính "${trimmedKey}" không được chứa dấu hai chấm (:) khi chưa bật chế độ in đậm Key (B).`
          );
          return;
        }
      }

      const attrsChanged =
        effectiveAttrs.length !== baseline.attrs.length ||
        effectiveAttrs.some((row, idx) => {
          const base = baseline.attrs[idx];
          if (!base) return true;
          return (
            row.key.trim() !== base.key.trim() ||
            row.value !== base.value ||
            row.boldKey !== base.boldKey
          );
        });

      if (!titleChanged && !attrsChanged && !bodyChanged) {
        return;
      }

      const patchReq = new StructuredSectionPatchRequest({
        headingBlockId: activeCard.headingBlockId
      });
      if (titleChanged) {
        patchReq.title = cleanTitle;
      }
      if (attrsChanged) {
        patchReq.keyValues = effectiveAttrs.map(
          (row) =>
            new SectionKeyValueEntry({
              key: row.key.trim(),
              value: row.value,
              boldKey: row.boldKey
            })
        );
      }
      if (bodyChanged) {
        patchReq.bodyMarkdown = currBody;
      }

      const work = (async () => {
        setSaving(true);
        setValidationError(null);
        try {
          const res = await onPatchStructuredSection(
            sessionIdRef.current,
            revisionRef.current,
            patchReq
          );
          if (res && typeof res.revision === "number") {
            revisionRef.current = res.revision;
          }
          baselineRef.current = {
            cardId: activeCard.cardId,
            title: cleanTitle,
            attrs: effectiveAttrs.map((a) => ({ ...a })),
            body: currBody
          };
        } catch (err) {
          setValidationError(
            err instanceof Error ? err.message : "Không thể cập nhật tiểu mục"
          );
          throw err;
        } finally {
          setSaving(false);
        }
      })();

      inFlightRef.current = work;
      try {
        await work;
      } finally {
        if (inFlightRef.current === work) {
          inFlightRef.current = null;
        }
      }
    }, [onPatchStructuredSection, onPatchTable]);

    const handleCloseWithFlush = useCallback(async () => {
      try {
        await commitPendingEdits();
      } catch {
        // Still allow closing or keep error visible if commit failed?
        // Close cleanly unless validation blocked? Wait: Esc/× flushes first then closes.
      }
      onClose();
    }, [commitPendingEdits, onClose]);

    useImperativeHandle(
      ref,
      () => ({
        flush: commitPendingEdits,
        focus: () => {
          const firstInput = drawerRef.current?.querySelector<HTMLElement>(
            "input, textarea, button"
          );
          firstInput?.focus();
        }
      }),
      [commitPendingEdits]
    );

    // Handle Esc key inside drawer (flush then close)
    useEffect(() => {
      if (!card) return;
      const onKeyDown = (e: KeyboardEvent) => {
        if (e.key === "Escape") {
          e.preventDefault();
          e.stopPropagation();
          void handleCloseWithFlush();
        }
      };
      window.addEventListener("keydown", onKeyDown, true);
      return () => window.removeEventListener("keydown", onKeyDown, true);
    }, [card, handleCloseWithFlush]);

    if (!card || !source) {
      return null;
    }

    const isDirty = (() => {
      const base = baselineRef.current;
      if (!base || base.cardId !== card.cardId) return false;
      if (draftTitle !== base.title || draftBody !== base.body) return true;
      if (draftAttrs.length !== base.attrs.length) return true;
      return draftAttrs.some((row, idx) => {
        const b = base.attrs[idx];
        return (
          !b ||
          row.key !== b.key ||
          row.value !== b.value ||
          row.boldKey !== b.boldKey
        );
      });
    })();

    const handleAddAttrRow = () => {
      if (readOnly || card.sourceKind !== "sections") return;
      attrSeqRef.current += 1;
      const nextRow: DraftAttributeRow = {
        rowUid: `new-attr-${Date.now()}-${attrSeqRef.current}`,
        key: "",
        value: "",
        boldKey: source.defaultBoldKey ?? true
      };
      const nextList = [...draftAttrsRef.current, nextRow];
      draftAttrsRef.current = nextList;
      setDraftAttrs(nextList);
    };

    const handleRemoveAttrRow = (rowUid: string) => {
      if (readOnly || card.sourceKind !== "sections") return;
      const nextList = draftAttrsRef.current.filter((r) => r.rowUid !== rowUid);
      draftAttrsRef.current = nextList;
      setDraftAttrs(nextList);
    };

    const handleUpdateAttrRow = (
      rowUid: string,
      patch: Partial<Pick<DraftAttributeRow, "key" | "value" | "boldKey">>
    ) => {
      setValidationError(null);
      const nextList = draftAttrsRef.current.map((r) =>
        r.rowUid === rowUid ? { ...r, ...patch } : r
      );
      draftAttrsRef.current = nextList;
      setDraftAttrs(nextList);
    };

    return (
      <aside
        ref={drawerRef}
        className="cards-detail-drawer"
        role="dialog"
        aria-label={`Chi tiết thẻ: ${card.title || "Chưa đặt tiêu đề"}`}
        data-testid="card-detail-drawer"
      >
        <div className="cards-drawer-header">
          <div className="cards-drawer-title-wrap">
            <span className="cards-drawer-kind-badge">
              {card.sourceKind === "table" ? "Hàng bảng GFM" : `Tiểu mục H${card.sectionLevel ?? 3}`}
            </span>
            <h2 className="cards-drawer-heading">
              {draftTitle.trim() || "(Chưa đặt tiêu đề)"}
            </h2>
          </div>

          <button
            type="button"
            className="mdui-icon-btn cards-drawer-close"
            aria-label="Đóng ngăn chi tiết (Esc)"
            title="Lưu và đóng (Esc)"
            onClick={() => void handleCloseWithFlush()}
            data-testid="card-drawer-close"
          >
            ×
          </button>
        </div>

        <div className="cards-drawer-body">
          {validationError ? (
            <div className="cards-drawer-error" role="alert" data-testid="card-drawer-error">
              {validationError}
            </div>
          ) : null}

          <div className="cards-drawer-field">
            <label
              htmlFor={`card-title-${card.cardId}`}
              className="cards-drawer-label"
            >
              {source.titleColumnLabel || "Tiêu đề"}
            </label>
            <input
              id={`card-title-${card.cardId}`}
              type="text"
              className="mdui-input cards-drawer-input"
              value={draftTitle}
              disabled={readOnly}
              placeholder="Nhập tiêu đề..."
              data-testid="card-drawer-title-input"
              onChange={(e) => {
                const next =
                  card.sourceKind === "sections"
                    ? sanitizeHeadingTitle(e.target.value)
                    : e.target.value;
                draftTitleRef.current = next;
                setDraftTitle(next);
              }}
              onBlur={() => void commitPendingEdits()}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  void commitPendingEdits();
                }
              }}
            />
          </div>

          <div className="cards-drawer-section">
            <div className="cards-drawer-section-header">
              <span className="cards-drawer-label">Thuộc tính (Key / Value)</span>
              {card.sourceKind === "sections" && !readOnly ? (
                <button
                  type="button"
                  className="mdui-btn mdui-btn-sm"
                  onClick={handleAddAttrRow}
                  data-testid="card-drawer-add-attr"
                >
                  + Thêm thuộc tính
                </button>
              ) : null}
            </div>

            {draftAttrs.length === 0 ? (
              <div className="cards-drawer-empty-attrs">
                {card.sourceKind === "sections"
                  ? "Chưa có thuộc tính nào. Nhấn \"+ Thêm thuộc tính\" để tạo."
                  : "Bảng chỉ có 1 cột tiêu đề."}
              </div>
            ) : (
              <div className="cards-drawer-attr-list">
                {draftAttrs.map((row, idx) =>
                  card.sourceKind === "table" ? (
                    <div key={row.rowUid} className="cards-drawer-field">
                      <label
                        htmlFor={`card-attr-${row.rowUid}`}
                        className="cards-drawer-label"
                      >
                        {row.key}
                      </label>
                      <input
                        id={`card-attr-${row.rowUid}`}
                        type="text"
                        className="mdui-input cards-drawer-input"
                        value={row.value}
                        disabled={readOnly}
                        data-testid={`card-drawer-attr-val-${idx}`}
                        onChange={(e) => {
                          handleUpdateAttrRow(row.rowUid, { value: e.target.value });
                        }}
                        onBlur={() => void commitPendingEdits()}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") {
                            e.preventDefault();
                            void commitPendingEdits();
                          }
                        }}
                      />
                    </div>
                  ) : (
                    <div
                      key={row.rowUid}
                      className="cards-drawer-kv-row"
                      data-testid={`card-drawer-kv-row-${idx}`}
                    >
                      <input
                        type="text"
                        className="mdui-input cards-drawer-kv-key"
                        aria-label={`Tên thuộc tính ${idx + 1}`}
                        placeholder="Key"
                        value={row.key}
                        disabled={readOnly}
                        data-testid={`card-drawer-attr-key-${idx}`}
                        onChange={(e) =>
                          handleUpdateAttrRow(row.rowUid, { key: e.target.value })
                        }
                        onBlur={() => void commitPendingEdits()}
                      />
                      <input
                        type="text"
                        className="mdui-input cards-drawer-kv-val"
                        aria-label={`Giá trị thuộc tính ${idx + 1}`}
                        placeholder="Value"
                        value={row.value}
                        disabled={readOnly}
                        data-testid={`card-drawer-attr-val-${idx}`}
                        onChange={(e) =>
                          handleUpdateAttrRow(row.rowUid, { value: e.target.value })
                        }
                        onBlur={() => void commitPendingEdits()}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") {
                            e.preventDefault();
                            void commitPendingEdits();
                          }
                        }}
                      />
                      <button
                        type="button"
                        className={`mdui-icon-btn cards-drawer-bold-toggle ${
                          row.boldKey ? "is-active" : ""
                        }`}
                        disabled={readOnly}
                        aria-pressed={row.boldKey}
                        title={
                          row.boldKey
                            ? "Định dạng **Key**: Value (đang bật in đậm Key)"
                            : "Định dạng Key: Value (Key thường)"
                        }
                        onClick={() => {
                          handleUpdateAttrRow(row.rowUid, { boldKey: !row.boldKey });
                        }}
                      >
                        B
                      </button>
                      <button
                        type="button"
                        className="mdui-icon-btn cards-drawer-attr-remove"
                        disabled={readOnly}
                        aria-label={`Xóa thuộc tính ${row.key || idx + 1}`}
                        title="Xóa thuộc tính"
                        onClick={() => handleRemoveAttrRow(row.rowUid)}
                        data-testid={`card-drawer-attr-remove-${idx}`}
                      >
                        ×
                      </button>
                    </div>
                  )
                )}
              </div>
            )}
          </div>

          {card.sourceKind === "sections" ? (
            <div className="cards-drawer-field">
              <label
                htmlFor={`card-body-${card.cardId}`}
                className="cards-drawer-label"
              >
                Nội dung chi tiết (Markdown)
              </label>
              <textarea
                id={`card-body-${card.cardId}`}
                className="mdui-input cards-drawer-textarea"
                rows={7}
                value={draftBody}
                disabled={readOnly}
                placeholder="Nhập nội dung Markdown chi tiết cho mục này..."
                data-testid="card-drawer-body-input"
                onChange={(e) => {
                  draftBodyRef.current = e.target.value;
                  setDraftBody(e.target.value);
                }}
                onBlur={() => void commitPendingEdits()}
                onKeyDown={(e) => {
                  if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
                    e.preventDefault();
                    void commitPendingEdits();
                  }
                }}
              />
            </div>
          ) : null}
        </div>

        <div className="cards-drawer-footer">
          <span className="cards-drawer-hint">
            {saving
              ? "Đang ghi phẫu thuật..."
              : isDirty
                ? "Có thay đổi chưa áp dụng"
                : "Đã đồng bộ với tài liệu"}
          </span>
          <div className="cards-drawer-footer-actions">
            <button
              type="button"
              className="mdui-btn mdui-btn-sm mdui-btn-primary"
              disabled={readOnly || saving || !isDirty}
              onClick={() => void commitPendingEdits()}
              data-testid="card-drawer-apply"
            >
              Áp dụng
            </button>
          </div>
        </div>
      </aside>
    );
  }
);
