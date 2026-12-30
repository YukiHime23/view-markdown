import type { SessionViewDTO, DiffPayload } from "../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import type { LensKind } from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";

export type ThemePreference = "light" | "dark" | "system";

export interface OpenTab {
  sessionId: string;
  dto: SessionViewDTO;
  /** Local view lens selection; initialized from dto.uiState.activeLens */
  activeLens: LensKind;
}

export interface ConflictDiffModalState {
  sessionId: string;
  fileName: string;
  diff: DiffPayload;
}

export interface ToastMessage {
  id: number;
  text: string;
  kind: "info" | "error";
}

export function normalizePathKey(p: string): string {
  return p.replace(/\\/g, "/").replace(/\/+$/, "").toLowerCase();
}

export function isPathWithinRoot(filePath: string, rootDir: string): boolean {
  const normFile = normalizePathKey(filePath);
  const normRoot = normalizePathKey(rootDir);
  if (!normFile || !normRoot) return false;
  return normFile === normRoot || normFile.startsWith(`${normRoot}/`);
}

export function baseName(p: string): string {
  const normalized = p.replace(/\\/g, "/").replace(/\/+$/, "");
  const idx = normalized.lastIndexOf("/");
  return idx >= 0 ? normalized.slice(idx + 1) : normalized;
}

export function isMarkdownPath(p: string): boolean {
  const lower = p.toLowerCase();
  return lower.endsWith(".md") || lower.endsWith(".markdown");
}

const IMAGE_EXTENSIONS = [".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".avif", ".bmp"];

export function isImagePath(p: string): boolean {
  const lower = p.toLowerCase();
  return IMAGE_EXTENSIONS.some((ext) => lower.endsWith(ext));
}

export function formatMarkdownImageLink(relPath: string): string {
  const file = baseName(relPath);
  const dot = file.lastIndexOf(".");
  const alt = dot > 0 ? file.slice(0, dot) : file;
  const safePath = relPath.includes(" ") ? `<${relPath}>` : relPath;
  return `![${alt}](${safePath})`;
}
