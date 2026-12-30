import {
  forwardRef,
  useEffect,
  useImperativeHandle,
  useRef,
  useState
} from "react";
import type { FrontmatterField } from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";

export interface PropertyFieldControlHandle {
  flush: () => Promise<void>;
}

export interface PropertyFieldControlProps {
  field: FrontmatterField;
  readOnly: boolean;
  onCommitField: (
    key: string,
    kind: string,
    value: unknown,
    preserveStyle: boolean
  ) => Promise<void> | void;
  onDeleteField: (key: string) => Promise<void> | void;
}

const DATE_OR_RFC3339_RE =
  /^\d{4}-\d{2}-\d{2}([Tt]\d{2}:\d{2}:\d{2}(\.\d+)?([Zz]|[+-]\d{2}:\d{2}))?$/;

function extractDatePart(val: string): string {
  const m = val.match(/^(\d{4}-\d{2}-\d{2})/);
  return m ? m[1] : "";
}

function isScalarList(val: unknown): boolean {
  if (!Array.isArray(val)) return true;
  return val.every(
    (item) =>
      item === null ||
      typeof item === "string" ||
      typeof item === "number" ||
      typeof item === "boolean"
  );
}

export const PropertyFieldControl = forwardRef<
  PropertyFieldControlHandle,
  PropertyFieldControlProps
>(function PropertyFieldControl(
  { field, readOnly, onCommitField, onDeleteField },
  ref
) {
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  // String / Nullable draft
  const initialStringValue =
    field.Kind === "null"
      ? ""
      : typeof field.Value === "string"
        ? field.Value
        : field.Value === null || field.Value === undefined
          ? ""
          : String(field.Value);
  const [stringDraft, setStringDraft] = useState<string>(initialStringValue);

  // Number draft
  const initialNumberValue =
    field.Value !== null && field.Value !== undefined ? String(field.Value) : "";
  const [numberDraft, setNumberDraft] = useState<string>(initialNumberValue);

  // Date draft
  const initialDateValue =
    typeof field.Value === "string" ? field.Value : String(field.Value ?? "");
  const [dateDraft, setDateDraft] = useState<string>(initialDateValue);

  // List chip input draft
  const [tagDraft, setTagDraft] = useState<string>("");

  // Map / Raw YAML draft & collapse toggle
  const initialYamlValue = field.RawYAML ?? "";
  const [yamlDraft, setYamlDraft] = useState<string>(initialYamlValue);
  const [mapCollapsed, setMapCollapsed] = useState<boolean>(false);

  // Refs for synchronous access during imperative flush() and deduplication
  const deletingRef = useRef(false);
  const activeCommitRef = useRef<Promise<void> | null>(null);
  const lastSubmittedSignatureRef = useRef<string | null>(null);

  const fieldRef = useRef(field);
  fieldRef.current = field;
  const readOnlyRef = useRef(readOnly);
  readOnlyRef.current = readOnly;
  const onCommitFieldRef = useRef(onCommitField);
  onCommitFieldRef.current = onCommitField;

  const stringDraftRef = useRef(stringDraft);
  stringDraftRef.current = stringDraft;
  const initialStringRef = useRef(initialStringValue);
  initialStringRef.current = initialStringValue;

  const numberDraftRef = useRef(numberDraft);
  numberDraftRef.current = numberDraft;
  const initialNumberRef = useRef(initialNumberValue);
  initialNumberRef.current = initialNumberValue;

  const dateDraftRef = useRef(dateDraft);
  dateDraftRef.current = dateDraft;
  const initialDateRef = useRef(initialDateValue);
  initialDateRef.current = initialDateValue;

  const tagDraftRef = useRef(tagDraft);
  tagDraftRef.current = tagDraft;

  const yamlDraftRef = useRef(yamlDraft);
  yamlDraftRef.current = yamlDraft;
  const initialYamlRef = useRef(initialYamlValue);
  initialYamlRef.current = initialYamlValue;

  useEffect(() => {
    setStringDraft(initialStringValue);
    setNumberDraft(initialNumberValue);
    setDateDraft(initialDateValue);
    setYamlDraft(initialYamlValue);
    setErrorMsg(null);
    lastSubmittedSignatureRef.current = null;
  }, [
    field.Key,
    field.Kind,
    initialStringValue,
    initialNumberValue,
    initialDateValue,
    initialYamlValue
  ]);

  const runCommit = async (
    kind: string,
    value: unknown,
    preserveStyle = true
  ): Promise<void> => {
    if (readOnlyRef.current) return;
    const signature = `${kind}:${JSON.stringify(value)}`;
    if (lastSubmittedSignatureRef.current === signature) {
      if (activeCommitRef.current) {
        await activeCommitRef.current;
      }
      return;
    }

    lastSubmittedSignatureRef.current = signature;
    setErrorMsg(null);
    setBusy(true);

    let commitPromise: Promise<void> | null = null;
    commitPromise = (async () => {
      try {
        await onCommitFieldRef.current(
          fieldRef.current.Key,
          kind,
          value,
          preserveStyle
        );
      } catch (err) {
        lastSubmittedSignatureRef.current = null;
        setErrorMsg(err instanceof Error ? err.message : String(err));
      } finally {
        if (activeCommitRef.current === commitPromise) {
          activeCommitRef.current = null;
        }
        setBusy(false);
      }
    })();

    activeCommitRef.current = commitPromise;
    await commitPromise;
  };

  const handleDelete = async () => {
    if (readOnly || busy) return;
    deletingRef.current = true;
    setErrorMsg(null);
    setBusy(true);
    try {
      await onDeleteField(field.Key);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
    } finally {
      deletingRef.current = false;
      setBusy(false);
    }
  };

  const commitString = async (): Promise<void> => {
    if (deletingRef.current || readOnlyRef.current) return;
    const draft = stringDraftRef.current;
    if (fieldRef.current.Kind === "null") {
      if (draft === "") return;
      await runCommit("string", draft, true);
      return;
    }
    if (draft === initialStringRef.current) return;
    await runCommit("string", draft, true);
  };

  const commitNumber = async (): Promise<void> => {
    if (deletingRef.current || readOnlyRef.current) return;
    const trimmed = numberDraftRef.current.trim();
    if (trimmed === "") {
      setNumberDraft(initialNumberRef.current);
      setErrorMsg(null);
      return;
    }
    const parsed = Number(trimmed);
    if (!Number.isFinite(parsed)) {
      setErrorMsg("Giá trị số không hợp lệ.");
      return;
    }
    if (
      parsed === Number(initialNumberRef.current) &&
      trimmed === initialNumberRef.current
    ) {
      return;
    }
    await runCommit("number", parsed, true);
  };

  const commitDateString = async (nextDateStr: string): Promise<void> => {
    if (deletingRef.current || readOnlyRef.current) return;
    const trimmed = nextDateStr.trim();
    if (trimmed === initialDateRef.current) {
      setErrorMsg(null);
      return;
    }
    if (!DATE_OR_RFC3339_RE.test(trimmed)) {
      setErrorMsg("Định dạng ngày phải là YYYY-MM-DD hoặc RFC3339.");
      return;
    }
    await runCommit("date", trimmed, true);
  };

  const listItems: unknown[] = Array.isArray(field.Value) ? field.Value : [];

  const addTagsFromText = async (rawText: string): Promise<void> => {
    if (readOnlyRef.current) return;
    const parts = rawText
      .split(",")
      .map((s) => s.trim())
      .filter((s) => s.length > 0);
    if (parts.length === 0) {
      tagDraftRef.current = "";
      setTagDraft("");
      return;
    }
    const currentItems = Array.isArray(fieldRef.current.Value)
      ? fieldRef.current.Value
      : [];
    const nextList = [...currentItems, ...parts];
    tagDraftRef.current = "";
    setTagDraft("");
    await runCommit("list", nextList, true);
  };

  const removeTagAt = async (index: number): Promise<void> => {
    if (readOnlyRef.current) return;
    const currentItems = Array.isArray(fieldRef.current.Value)
      ? fieldRef.current.Value
      : [];
    const nextList = currentItems.filter((_, idx) => idx !== index);
    await runCommit("list", nextList, true);
  };

  const commitYamlMap = async (): Promise<void> => {
    if (deletingRef.current || readOnlyRef.current) return;
    const draft = yamlDraftRef.current;
    if (draft === initialYamlRef.current) return;
    if (draft.trim() === "") {
      setErrorMsg("Nội dung YAML không được để trống.");
      return;
    }
    await runCommit("raw_yaml", draft, true);
  };

  useImperativeHandle(
    ref,
    () => ({
      flush: async () => {
        if (activeCommitRef.current) {
          await activeCommitRef.current;
        }
        if (readOnlyRef.current || deletingRef.current) {
          return;
        }
        const cur = fieldRef.current;
        switch (cur.Kind) {
          case "bool":
            break;
          case "number":
            await commitNumber();
            break;
          case "date":
            await commitDateString(dateDraftRef.current);
            break;
          case "list":
            if (!isScalarList(cur.Value) && cur.RawYAML) {
              await commitYamlMap();
            } else if (tagDraftRef.current.trim() !== "") {
              await addTagsFromText(tagDraftRef.current);
            }
            break;
          case "map":
            await commitYamlMap();
            break;
          case "null":
          case "string":
          default:
            await commitString();
            break;
        }
        if (activeCommitRef.current) {
          await activeCommitRef.current;
        }
      }
    }),
    []
  );

  const renderControl = () => {
    switch (field.Kind) {
      case "bool": {
        const checked = Boolean(field.Value);
        return (
          <div className="mdui-props-switch-row">
            <button
              type="button"
              role="switch"
              aria-checked={checked}
              aria-label={field.Key}
              className="mdui-props-switch"
              disabled={readOnly || busy}
              onClick={() => void runCommit("bool", !checked, true)}
            >
              <span className="mdui-props-switch-thumb" aria-hidden="true" />
            </button>
            <span className="mdui-props-switch-text">
              {checked ? "true" : "false"}
            </span>
          </div>
        );
      }

      case "number": {
        return (
          <input
            type="number"
            step="any"
            className="mdui-props-input mdui-props-input-mono"
            aria-label={field.Key}
            value={numberDraft}
            disabled={readOnly || busy}
            onChange={(e) => {
              lastSubmittedSignatureRef.current = null;
              numberDraftRef.current = e.target.value;
              setNumberDraft(e.target.value);
              if (errorMsg) setErrorMsg(null);
            }}
            onBlur={() => void commitNumber()}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                void commitNumber();
              } else if (e.key === "Escape") {
                numberDraftRef.current = initialNumberValue;
                setNumberDraft(initialNumberValue);
                setErrorMsg(null);
              }
            }}
          />
        );
      }

      case "date": {
        const datePart = extractDatePart(dateDraft);
        return (
          <div className="mdui-props-date-group">
            <input
              type="date"
              className="mdui-props-input mdui-props-date-picker"
              aria-label={`${field.Key} date`}
              value={datePart}
              disabled={readOnly || busy}
              onChange={(e) => {
                const picked = e.target.value;
                if (!picked) return;
                // Preserve any existing RFC3339 time + timezone suffix
                const suffixMatch = dateDraft.match(
                  /^\d{4}-\d{2}-\d{2}([Tt].+)$/
                );
                const nextFull = suffixMatch ? `${picked}${suffixMatch[1]}` : picked;
                setDateDraft(nextFull);
                dateDraftRef.current = nextFull;
                void commitDateString(nextFull);
              }}
            />
            <input
              type="text"
              className="mdui-props-input mdui-props-input-mono mdui-props-date-raw"
              aria-label={field.Key}
              placeholder="YYYY-MM-DD hoặc RFC3339"
              value={dateDraft}
              disabled={readOnly || busy}
              onChange={(e) => {
                lastSubmittedSignatureRef.current = null;
                dateDraftRef.current = e.target.value;
                setDateDraft(e.target.value);
                if (errorMsg) setErrorMsg(null);
              }}
              onBlur={() => void commitDateString(dateDraftRef.current)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  void commitDateString(dateDraftRef.current);
                } else if (e.key === "Escape") {
                  dateDraftRef.current = initialDateValue;
                  setDateDraft(initialDateValue);
                  setErrorMsg(null);
                }
              }}
            />
          </div>
        );
      }

      case "list": {
        if (!isScalarList(field.Value) && field.RawYAML) {
          return renderMapEditor("YAML List");
        }
        return (
          <div
            className="mdui-props-chips-box"
            data-testid={`chips-editor-${field.Key}`}
          >
            {listItems.map((item, idx) => {
              const label = String(item);
              return (
                <span key={`${field.Key}-${idx}-${label}`} className="mdui-props-chip">
                  <span className="mdui-props-chip-text">{label}</span>
                  <button
                    type="button"
                    className="mdui-props-chip-remove"
                    aria-label={`Xóa thẻ ${label}`}
                    disabled={readOnly || busy}
                    onMouseDown={(e) => e.preventDefault()}
                    onClick={() => void removeTagAt(idx)}
                  >
                    ×
                  </button>
                </span>
              );
            })}
            <input
              type="text"
              className="mdui-props-chip-input"
              aria-label={`Thêm thẻ cho ${field.Key}`}
              placeholder="Nhập tag, Enter hoặc dấu phẩy..."
              value={tagDraft}
              disabled={readOnly || busy}
              onChange={(e) => {
                const val = e.target.value;
                if (val.includes(",")) {
                  void addTagsFromText(val);
                } else {
                  tagDraftRef.current = val;
                  setTagDraft(val);
                }
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === ",") {
                  e.preventDefault();
                  void addTagsFromText(tagDraftRef.current);
                } else if (
                  e.key === "Backspace" &&
                  tagDraft === "" &&
                  listItems.length > 0
                ) {
                  e.preventDefault();
                  void removeTagAt(listItems.length - 1);
                }
              }}
              onBlur={() => {
                if (deletingRef.current) return;
                if (tagDraftRef.current.trim() !== "") {
                  void addTagsFromText(tagDraftRef.current);
                }
              }}
            />
          </div>
        );
      }

      case "map": {
        return renderMapEditor("YAML Map");
      }

      case "null": {
        return (
          <input
            type="text"
            className={`mdui-props-input ${
              stringDraft === "" ? "mdui-props-input-nullable" : ""
            }`}
            aria-label={field.Key}
            placeholder="null (nhập giá trị hoặc × để xóa)"
            value={stringDraft}
            disabled={readOnly || busy}
            onChange={(e) => {
              lastSubmittedSignatureRef.current = null;
              stringDraftRef.current = e.target.value;
              setStringDraft(e.target.value);
              if (errorMsg) setErrorMsg(null);
            }}
            onBlur={() => void commitString()}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                void commitString();
              } else if (e.key === "Escape") {
                stringDraftRef.current = "";
                setStringDraft("");
                setErrorMsg(null);
              }
            }}
          />
        );
      }

      case "string":
      default: {
        return (
          <input
            type="text"
            className="mdui-props-input"
            aria-label={field.Key}
            value={stringDraft}
            disabled={readOnly || busy}
            onChange={(e) => {
              lastSubmittedSignatureRef.current = null;
              stringDraftRef.current = e.target.value;
              setStringDraft(e.target.value);
              if (errorMsg) setErrorMsg(null);
            }}
            onBlur={() => void commitString()}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                void commitString();
              } else if (e.key === "Escape") {
                stringDraftRef.current = initialStringValue;
                setStringDraft(initialStringValue);
                setErrorMsg(null);
              }
            }}
          />
        );
      }
    }
  };

  function renderMapEditor(badgeLabel: string) {
    const lineCount = Math.max(
      3,
      Math.min(12, yamlDraft.split("\n").length + 1)
    );
    const hasUnsavedYaml = yamlDraft !== initialYamlValue;

    return (
      <div
        className={`mdui-props-map-card ${mapCollapsed ? "is-collapsed" : ""}`}
        data-testid={`map-yaml-card-${field.Key}`}
      >
        <div className="mdui-props-map-header">
          <button
            type="button"
            className="mdui-props-map-toggle"
            aria-expanded={!mapCollapsed}
            onClick={() => setMapCollapsed((prev) => !prev)}
          >
            <span aria-hidden="true">{mapCollapsed ? "▸" : "▾"}</span>
            <span>{badgeLabel}</span>
          </button>
          <span className="mdui-props-kind-tag">raw_yaml</span>
        </div>
        {!mapCollapsed && (
          <div className="mdui-props-map-editor-wrap">
            <textarea
              className="mdui-props-yaml-textarea"
              aria-label={`${field.Key} YAML`}
              rows={lineCount}
              value={yamlDraft}
              disabled={readOnly || busy}
              onChange={(e) => {
                lastSubmittedSignatureRef.current = null;
                yamlDraftRef.current = e.target.value;
                setYamlDraft(e.target.value);
                if (errorMsg) setErrorMsg(null);
              }}
              onBlur={() => void commitYamlMap()}
              onKeyDown={(e) => {
                if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
                  e.preventDefault();
                  void commitYamlMap();
                } else if (e.key === "Escape") {
                  yamlDraftRef.current = initialYamlValue;
                  setYamlDraft(initialYamlValue);
                  setErrorMsg(null);
                }
              }}
            />
            {hasUnsavedYaml && !readOnly && (
              <div className="mdui-props-map-actions">
                <button
                  type="button"
                  className="mdui-btn mdui-btn-ghost mdui-btn-sm"
                  disabled={busy}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => {
                    yamlDraftRef.current = initialYamlValue;
                    setYamlDraft(initialYamlValue);
                    setErrorMsg(null);
                  }}
                >
                  Hoàn tác
                </button>
                <button
                  type="button"
                  className="mdui-btn mdui-btn-primary mdui-btn-sm"
                  disabled={busy}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => void commitYamlMap()}
                >
                  Áp dụng YAML
                </button>
              </div>
            )}
          </div>
        )}
      </div>
    );
  }

  return (
    <div
      className="mdui-props-row"
      data-testid={`property-row-${field.Key}`}
      data-property-kind={field.Kind}
    >
      <div className="mdui-props-key-cell">
        <span className="mdui-props-key-label" title={field.Key}>
          {field.Key}
        </span>
      </div>
      <div className="mdui-props-value-cell">
        <div className="mdui-props-control-wrap">
          {renderControl()}
          {errorMsg && (
            <div className="mdui-props-field-error" role="alert">
              {errorMsg}
            </div>
          )}
        </div>
        <button
          type="button"
          className="mdui-props-delete-btn"
          aria-label={`Xóa thuộc tính ${field.Key}`}
          title={`Xóa ${field.Key}`}
          disabled={readOnly || busy}
          onMouseDown={() => {
            deletingRef.current = true;
          }}
          onClick={() => void handleDelete()}
        >
          ×
        </button>
      </div>
    </div>
  );
});
