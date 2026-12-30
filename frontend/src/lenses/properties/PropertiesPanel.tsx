import React, {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
  useState
} from "react";
import type {
  ActiveSurfaceHandle,
  PropertiesSlotProps
} from "../../shell/surfaceContracts.ts";
import { AddPropertyRow, type AddablePropertyKind } from "./AddPropertyRow.tsx";
import {
  PropertyFieldControl,
  type PropertyFieldControlHandle
} from "./PropertyFieldControl.tsx";
import "./properties.css";

function buildFrontmatterBlockWithDelimiters(
  rawBody: string,
  closingDelimiter: string
): string {
  const normalized = rawBody.replace(/\r\n/g, "\n");
  const closeDelim = closingDelimiter === "..." ? "..." : "---";

  // If the user explicitly entered full fenced frontmatter, preserve fences cleanly.
  if (
    /^---\n/.test(normalized) &&
    (/\n---\n?$/.test(normalized) || /\n\.\.\.\n?$/.test(normalized))
  ) {
    return normalized.endsWith("\n") ? normalized : `${normalized}\n`;
  }

  const bodyWithNL =
    normalized === ""
      ? ""
      : normalized.endsWith("\n")
        ? normalized
        : `${normalized}\n`;

  return `---\n${bodyWithNL}${closeDelim}\n`;
}

export const PropertiesPanel = forwardRef<
  ActiveSurfaceHandle,
  PropertiesSlotProps
>(function PropertiesPanel(props, ref) {
  const {
    sessionId,
    revision,
    frontmatter,
    readOnly,
    highlight,
    onPatchFrontmatter,
    onReplaceFrontmatterRaw
  } = props;

  const surfaceRef = (
    props as PropertiesSlotProps & {
      surfaceRef?: React.Ref<ActiveSurfaceHandle>;
    }
  ).surfaceRef;

  const [collapsed, setCollapsed] = useState<boolean>(false);
  const [addingFirst, setAddingFirst] = useState<boolean>(false);
  const [syncFlashing, setSyncFlashing] = useState<boolean>(false);
  const [repairDraft, setRepairDraft] = useState<string>(
    frontmatter?.RawYAML ?? ""
  );
  const [repairBusy, setRepairBusy] = useState<boolean>(false);
  const [repairError, setRepairError] = useState<string | null>(null);

  const panelRef = useRef<HTMLElement | null>(null);
  const fieldHandlesRef = useRef<Map<string, PropertyFieldControlHandle>>(
    new Map()
  );
  const inFlightRef = useRef<Set<Promise<unknown>>>(new Set());
  const latestRevisionRef = useRef<number>(revision);
  latestRevisionRef.current = revision;

  const sessionIdRef = useRef(sessionId);
  sessionIdRef.current = sessionId;
  const frontmatterRef = useRef(frontmatter);
  frontmatterRef.current = frontmatter;
  const readOnlyRef = useRef(readOnly);
  readOnlyRef.current = readOnly;
  const repairDraftRef = useRef(repairDraft);
  repairDraftRef.current = repairDraft;
  const repairSubmittedDraftRef = useRef<string | null>(null);

  const onPatchFrontmatterRef = useRef(onPatchFrontmatter);
  onPatchFrontmatterRef.current = onPatchFrontmatter;
  const onReplaceFrontmatterRawRef = useRef(onReplaceFrontmatterRaw);
  onReplaceFrontmatterRawRef.current = onReplaceFrontmatterRaw;

  const trackMutation = useCallback(
    async <T extends { revision?: number } | null | void>(
      fn: () => Promise<T>
    ): Promise<T> => {
      const p = fn();
      inFlightRef.current.add(p);
      try {
        const res = await p;
        if (
          res &&
          typeof res === "object" &&
          typeof res.revision === "number" &&
          res.revision > latestRevisionRef.current
        ) {
          latestRevisionRef.current = res.revision;
        }
        return res;
      } finally {
        inFlightRef.current.delete(p);
      }
    },
    []
  );

  // Sync raw YAML repair draft when frontmatter or revision changes externally.
  useEffect(() => {
    setRepairDraft(frontmatter?.RawYAML ?? "");
    setRepairError(null);
    repairSubmittedDraftRef.current = null;
  }, [frontmatter?.ID, frontmatter?.RawYAML, revision]);

  // Reset addingFirst once frontmatter exists.
  useEffect(() => {
    if (frontmatter !== null) {
      setAddingFirst(false);
    }
  }, [frontmatter]);

  // 450ms Live Sync Flash when another window or external sync updates frontmatter.
  useEffect(() => {
    if (!highlight) return;
    if (
      highlight.blockId &&
      frontmatter?.ID &&
      highlight.blockId !== frontmatter.ID
    ) {
      return;
    }
    setSyncFlashing(true);
    const timer = window.setTimeout(() => {
      setSyncFlashing(false);
    }, 450);
    return () => window.clearTimeout(timer);
  }, [highlight, frontmatter?.ID]);

  const handleCommitField = useCallback(
    async (
      key: string,
      kind: string,
      value: unknown,
      preserveStyle: boolean
    ) => {
      await trackMutation(() =>
        onPatchFrontmatterRef.current(
          sessionIdRef.current,
          latestRevisionRef.current,
          {
            upserts: [{ key, kind, value, preserveStyle }],
            deletions: []
          }
        )
      );
    },
    [trackMutation]
  );

  const handleDeleteField = useCallback(
    async (key: string) => {
      await trackMutation(() =>
        onPatchFrontmatterRef.current(
          sessionIdRef.current,
          latestRevisionRef.current,
          {
            upserts: [],
            deletions: [key]
          }
        )
      );
    },
    [trackMutation]
  );

  const handleAddProperty = useCallback(
    async (
      key: string,
      kind: AddablePropertyKind,
      initialValue: string | number | boolean | unknown[]
    ) => {
      await trackMutation(() =>
        onPatchFrontmatterRef.current(
          sessionIdRef.current,
          latestRevisionRef.current,
          {
            upserts: [{ key, kind, value: initialValue, preserveStyle: true }],
            deletions: []
          }
        )
      );
      setAddingFirst(false);
    },
    [trackMutation]
  );

  const submitRepair = useCallback(async () => {
    const fm = frontmatterRef.current;
    if (!fm || readOnlyRef.current) return;
    const draft = repairDraftRef.current;
    if (repairSubmittedDraftRef.current === draft) {
      return;
    }

    repairSubmittedDraftRef.current = draft;
    setRepairBusy(true);
    setRepairError(null);
    try {
      const nextRawFrontmatter = buildFrontmatterBlockWithDelimiters(
        draft,
        fm.ClosingDelimiter
      );
      await trackMutation(() =>
        onReplaceFrontmatterRawRef.current(
          sessionIdRef.current,
          latestRevisionRef.current,
          fm.ID,
          nextRawFrontmatter
        )
      );
    } catch (err) {
      repairSubmittedDraftRef.current = null;
      setRepairError(err instanceof Error ? err.message : String(err));
    } finally {
      setRepairBusy(false);
    }
  }, [trackMutation]);

  const handleRepairSubmit = async (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    if (repairBusy) return;
    await submitRepair();
  };

  const flushSurface = useCallback(async (): Promise<void> => {
    // 1. Await any mutations already in flight before flushing drafts.
    while (inFlightRef.current.size > 0) {
      await Promise.allSettled(Array.from(inFlightRef.current));
    }

    // 2. Commit any dirty/unblurred drafts if editable.
    if (!readOnlyRef.current) {
      const fm = frontmatterRef.current;
      if (fm && !fm.Valid) {
        const baselineRaw = fm.RawYAML ?? "";
        if (repairDraftRef.current !== baselineRaw) {
          await submitRepair();
        }
      } else if (fm && fm.Valid) {
        for (const handle of Array.from(fieldHandlesRef.current.values())) {
          await handle.flush();
        }
      }
    }

    // 3. Await any mutations started during step 2 until completely settled.
    while (inFlightRef.current.size > 0) {
      await Promise.allSettled(Array.from(inFlightRef.current));
    }
  }, [submitRepair]);

  const focusSurface = useCallback(() => {
    const firstFocusable = panelRef.current?.querySelector<HTMLElement>(
      "button, input, textarea, select"
    );
    firstFocusable?.focus();
  }, []);

  const createHandle = useCallback(
    (): ActiveSurfaceHandle => ({
      flush: flushSurface,
      focus: focusSurface
    }),
    [flushSurface, focusSurface]
  );

  useImperativeHandle(ref, createHandle, [createHandle]);
  useImperativeHandle(surfaceRef, createHandle, [createHandle]);

  // Case 1: No frontmatter in document
  if (frontmatter === null) {
    return (
      <section
        ref={panelRef}
        className={`mdui-props-panel mdui-props-empty-bar ${
          syncFlashing ? "is-sync-flash" : ""
        }`}
        aria-label="YAML Frontmatter Properties"
        data-testid="properties-panel"
      >
        <div className="mdui-props-empty-trigger-row">
          <button
            type="button"
            className="mdui-props-empty-btn"
            disabled={readOnly}
            onClick={() => setAddingFirst((prev) => !prev)}
          >
            Chưa có YAML Frontmatter — + Thêm Property
          </button>
        </div>
        {addingFirst && (
          <AddPropertyRow
            existingKeys={[]}
            readOnly={readOnly}
            onAddProperty={handleAddProperty}
            onCancel={() => setAddingFirst(false)}
          />
        )}
      </section>
    );
  }

  const fields = frontmatter.Fields ?? [];
  const existingKeys = fields.map((f) => f.Key);

  // Case 2: Invalid YAML Frontmatter
  if (!frontmatter.Valid) {
    const repairRows = Math.max(
      4,
      Math.min(14, repairDraft.split("\n").length + 1)
    );
    return (
      <section
        ref={panelRef}
        className={`mdui-props-panel is-invalid ${
          collapsed ? "is-collapsed" : ""
        } ${syncFlashing ? "is-sync-flash" : ""}`}
        aria-label="YAML Frontmatter Properties"
        data-testid="properties-panel"
        data-collapsed={collapsed ? "true" : "false"}
      >
        <div className="mdui-props-header">
          <button
            type="button"
            className="mdui-props-toggle"
            aria-expanded={!collapsed}
            onClick={() => setCollapsed((prev) => !prev)}
          >
            <span className="mdui-props-chevron" aria-hidden="true">
              ▾
            </span>
            <span>Properties (YAML lỗi)</span>
          </button>
          <span className="mdui-props-header-badge">
            {frontmatter.ClosingDelimiter || "---"}
          </span>
        </div>

        <div className="mdui-props-body-wrap" aria-hidden={collapsed}>
          <div className="mdui-props-body-inner">
            <div
              className="mdui-props-error-banner"
              role="alert"
              data-testid="frontmatter-error-banner"
            >
              <div className="mdui-props-error-title">
                YAML Frontmatter không hợp lệ — Các điều khiển cấu trúc đã tạm khóa
              </div>
              {frontmatter.ParseError && (
                <pre className="mdui-props-error-detail">
                  {frontmatter.ParseError}
                </pre>
              )}
              <form
                className="mdui-props-repair-wrap"
                onSubmit={(e) => void handleRepairSubmit(e)}
              >
                <label
                  htmlFor={`fm-repair-${frontmatter.ID}`}
                  className="mdui-props-repair-label"
                >
                  Sửa YAML gốc (giữ nguyên dấu phân cách{" "}
                  <code>{frontmatter.ClosingDelimiter || "---"}</code>):
                </label>
                <textarea
                  id={`fm-repair-${frontmatter.ID}`}
                  className="mdui-props-yaml-textarea"
                  aria-label="Sửa YAML Frontmatter thô"
                  rows={repairRows}
                  value={repairDraft}
                  disabled={readOnly || repairBusy}
                  onChange={(e) => {
                    repairDraftRef.current = e.target.value;
                    setRepairDraft(e.target.value);
                    if (repairError) setRepairError(null);
                  }}
                />
                {repairError && (
                  <div className="mdui-props-field-error">{repairError}</div>
                )}
                <div className="mdui-props-repair-actions">
                  <button
                    type="submit"
                    className="mdui-btn mdui-btn-danger mdui-btn-sm"
                    disabled={readOnly || repairBusy}
                  >
                    Áp dụng sửa YAML
                  </button>
                </div>
              </form>
            </div>
          </div>
        </div>
      </section>
    );
  }

  // Case 3: Valid YAML Frontmatter
  return (
    <section
      ref={panelRef}
      className={`mdui-props-panel ${collapsed ? "is-collapsed" : ""} ${
        syncFlashing ? "is-sync-flash" : ""
      }`}
      aria-label="YAML Frontmatter Properties"
      data-testid="properties-panel"
      data-collapsed={collapsed ? "true" : "false"}
    >
      <div className="mdui-props-header">
        <button
          type="button"
          className="mdui-props-toggle"
          aria-expanded={!collapsed}
          onClick={() => setCollapsed((prev) => !prev)}
        >
          <span className="mdui-props-chevron" aria-hidden="true">
            ▾
          </span>
          <span>Properties</span>
          <span className="mdui-props-count">{fields.length}</span>
        </button>
        <span className="mdui-props-header-badge">YAML Frontmatter</span>
      </div>

      <div className="mdui-props-body-wrap" aria-hidden={collapsed}>
        <div className="mdui-props-body-inner">
          <div className="mdui-props-list">
            {fields.map((field) => (
              <PropertyFieldControl
                key={field.Key}
                ref={(handle) => {
                  if (handle) {
                    fieldHandlesRef.current.set(field.Key, handle);
                  } else {
                    fieldHandlesRef.current.delete(field.Key);
                  }
                }}
                field={field}
                readOnly={readOnly}
                onCommitField={handleCommitField}
                onDeleteField={handleDeleteField}
              />
            ))}
          </div>
          <AddPropertyRow
            existingKeys={existingKeys}
            readOnly={readOnly}
            onAddProperty={handleAddProperty}
          />
        </div>
      </div>
    </section>
  );
});
