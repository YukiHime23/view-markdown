import type { ReactNode, Ref } from "react";
import type {
  Block,
  BlockID,
  FrontmatterBlock,
  ParsedDocument
} from "../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import type { SessionViewDTO } from "../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import type {
  DocumentUIState,
  GridViewConfig,
  UIStatePatch
} from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import type {
  FrontmatterPatchRequest,
  TablePatchRequest
} from "../../bindings/github.com/antigravity/mdui/internal/wailsapi/models.js";

/**
 * Imperative handle exposed by every active editing/viewing surface so AppShell
 * can deterministically flush pending edits before Save, Undo, Redo, Tab/Lens switch,
 * Tab close, or Split Window.
 */
export interface ActiveSurfaceHandle {
  flush: () => Promise<void>;
  insertTextAtCursor?: (text: string) => void;
  focus?: () => void;
}

/**
 * Tracks the most recent external/cross-window revision update for the 450ms
 * Live Sync Flash indicator.
 */
export type SurfaceHighlightState = {
  revision: number;
  blockId?: string | null;
  atMs: number;
} | null;

export interface PropertiesSlotProps {
  sessionId: string;
  revision: number;
  frontmatter: FrontmatterBlock | null;
  readOnly: boolean;
  highlight?: SurfaceHighlightState;
  surfaceRef?: Ref<ActiveSurfaceHandle>;
  onPatchFrontmatter: (
    sessionId: string,
    baseRev: number,
    req: FrontmatterPatchRequest
  ) => Promise<SessionViewDTO | null | void>;
  onReplaceFrontmatterRaw: (
    sessionId: string,
    baseRev: number,
    blockId: BlockID,
    rawMarkdown: string
  ) => Promise<SessionViewDTO | null | void>;
}

export interface InlineGridSlotProps {
  sessionId: string;
  revision: number;
  block: Block;
  tableIndex: number;
  gridConfig?: GridViewConfig;
  readOnly: boolean;
  highlight?: SurfaceHighlightState;
  surfaceRef?: Ref<ActiveSurfaceHandle>;
  onPatchTable: (
    sessionId: string,
    baseRev: number,
    req: TablePatchRequest
  ) => Promise<SessionViewDTO | null | void>;
  onUpdateGridView: (
    sessionId: string,
    tableKey: string,
    config: GridViewConfig
  ) => Promise<DocumentUIState | null | void>;
}

export interface DocumentEditorProps {
  sessionId: string;
  revision: number;
  document: ParsedDocument | null;
  uiState: DocumentUIState;
  readOnly?: boolean;
  highlight?: SurfaceHighlightState;
  onReplaceBlockMarkdown: (
    sessionId: string,
    baseRev: number,
    blockId: BlockID,
    rawMarkdown: string
  ) => Promise<SessionViewDTO | null | void>;
  onToggleTask: (
    sessionId: string,
    baseRev: number,
    taskBlockId: BlockID,
    checked: boolean
  ) => Promise<SessionViewDTO | null | void>;
  onChangeAlertType: (
    sessionId: string,
    baseRev: number,
    blockId: BlockID,
    alertType: string
  ) => Promise<SessionViewDTO | null | void>;
  onAppendTemplate: (
    sessionId: string,
    baseRev: number,
    snippetMarkdown: string
  ) => Promise<SessionViewDTO | null | void>;
  onPatchFrontmatter: (
    sessionId: string,
    baseRev: number,
    req: FrontmatterPatchRequest
  ) => Promise<SessionViewDTO | null | void>;
  onPatchTable: (
    sessionId: string,
    baseRev: number,
    req: TablePatchRequest
  ) => Promise<SessionViewDTO | null | void>;
  onUpdateUIState: (
    sessionId: string,
    patch: UIStatePatch
  ) => Promise<DocumentUIState | null | void>;
  onPasteClipboardImage: (
    sessionId: string,
    base64Data: string,
    mimeType: string
  ) => Promise<string>;
  renderPropertiesPanel?: (props: PropertiesSlotProps) => ReactNode;
  renderInlineDataGrid?: (props: InlineGridSlotProps) => ReactNode;
}

export interface DataGridLensProps {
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
  onUpdateGridView: (
    sessionId: string,
    tableKey: string,
    config: GridViewConfig
  ) => Promise<DocumentUIState | null | void>;
  onAppendTemplate: (
    sessionId: string,
    baseRev: number,
    snippetMarkdown: string
  ) => Promise<SessionViewDTO | null | void>;
  onReturnToDocument: () => void;
}
