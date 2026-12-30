import React, { useState } from "react";

export type AddablePropertyKind = "string" | "number" | "date" | "bool" | "list";

export interface AddPropertyRowProps {
  existingKeys: string[];
  readOnly: boolean;
  onAddProperty: (
    key: string,
    kind: AddablePropertyKind,
    initialValue: string | number | boolean | unknown[]
  ) => Promise<void> | void;
  onCancel?: () => void;
}

function getTodayDateString(): string {
  const now = new Date();
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, "0");
  const d = String(now.getDate()).padStart(2, "0");
  return `${y}-${m}-${d}`;
}

function getDefaultValueForKind(
  kind: AddablePropertyKind
): string | number | boolean | unknown[] {
  switch (kind) {
    case "number":
      return 0;
    case "date":
      return getTodayDateString();
    case "bool":
      return false;
    case "list":
      return [];
    case "string":
    default:
      return "";
  }
}

export const AddPropertyRow: React.FC<AddPropertyRowProps> = ({
  existingKeys,
  readOnly,
  onAddProperty,
  onCancel
}) => {
  const [keyDraft, setKeyDraft] = useState("");
  const [kind, setKind] = useState<AddablePropertyKind>("string");
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const trimmedKey = keyDraft.trim();
  const isDuplicate = trimmedKey !== "" && existingKeys.includes(trimmedKey);

  const handleSubmit = async (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    if (readOnly || submitting) return;
    if (!trimmedKey) {
      setErrorMsg("Vui lòng nhập tên thuộc tính.");
      return;
    }
    if (isDuplicate) {
      setErrorMsg(`Thuộc tính "${trimmedKey}" đã tồn tại.`);
      return;
    }

    setErrorMsg(null);
    setSubmitting(true);
    try {
      await onAddProperty(trimmedKey, kind, getDefaultValueForKind(kind));
      setKeyDraft("");
      setKind("string");
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form
      className="mdui-props-add-row"
      data-testid="add-property-row"
      onSubmit={handleSubmit}
    >
      <input
        type="text"
        className="mdui-props-input mdui-props-add-key"
        aria-label="Tên thuộc tính mới"
        placeholder="Tên thuộc tính mới..."
        value={keyDraft}
        disabled={readOnly || submitting}
        onChange={(e) => {
          setKeyDraft(e.target.value);
          if (errorMsg) setErrorMsg(null);
        }}
      />
      <select
        className="mdui-props-add-kind"
        aria-label="Kiểu thuộc tính"
        value={kind}
        disabled={readOnly || submitting}
        onChange={(e) => setKind(e.target.value as AddablePropertyKind)}
      >
        <option value="string">Text</option>
        <option value="number">Number</option>
        <option value="date">Date</option>
        <option value="bool">Boolean</option>
        <option value="list">Tags</option>
      </select>
      <button
        type="submit"
        className="mdui-btn mdui-btn-primary mdui-btn-sm"
        disabled={readOnly || submitting || !trimmedKey || isDuplicate}
      >
        + Thêm
      </button>
      {onCancel && (
        <button
          type="button"
          className="mdui-btn mdui-btn-ghost mdui-btn-sm"
          disabled={submitting}
          onClick={onCancel}
        >
          Hủy
        </button>
      )}
      {(errorMsg || isDuplicate) && (
        <div
          className="mdui-props-field-error"
          role="alert"
          style={{ flexBasis: "100%" }}
        >
          {errorMsg ?? `Thuộc tính "${trimmedKey}" đã tồn tại.`}
        </div>
      )}
    </form>
  );
};
