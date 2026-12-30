import { useCallback, useEffect, useRef, type ClipboardEvent, type RefObject } from "react";
import { WorkspaceService } from "../../bindings/github.com/antigravity/mdui/internal/wailsapi/index.js";
import { formatMarkdownImageLink } from "../shell/types.ts";

export interface UseClipboardImagePasteOptions {
  sessionId: string;
  readOnly?: boolean;
  containerRef?: RefObject<HTMLElement | null>;
  onPasteImage?: (sessionId: string, base64Data: string, mimeType: string) => Promise<string>;
  onInsertMarkdown: (markdownLink: string) => Promise<void> | void;
  onError?: (err: Error) => void;
}

function uint8ToBase64(bytes: Uint8Array): string {
  const chunkSize = 0x8000;
  const parts: string[] = [];
  for (let i = 0; i < bytes.length; i += chunkSize) {
    const slice = bytes.subarray(i, i + chunkSize);
    parts.push(String.fromCharCode(...slice));
  }
  return btoa(parts.join(""));
}

async function blobToBase64(blob: Blob): Promise<string> {
  if (typeof blob.arrayBuffer === "function") {
    const buf = await blob.arrayBuffer();
    return uint8ToBase64(new Uint8Array(buf));
  }
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const result = typeof reader.result === "string" ? reader.result : "";
      const comma = result.indexOf(",");
      resolve(comma >= 0 ? result.slice(comma + 1) : result);
    };
    reader.onerror = () => reject(reader.error ?? new Error("Failed to read clipboard image"));
    reader.readAsDataURL(blob);
  });
}

function findClipboardImageFile(clipboardData: DataTransfer | null): File | null {
  if (!clipboardData) return null;

  if (clipboardData.items && clipboardData.items.length > 0) {
    for (let i = 0; i < clipboardData.items.length; i++) {
      const item = clipboardData.items[i];
      if (item.kind === "file" || item.type.startsWith("image/")) {
        if (item.type.startsWith("image/")) {
          const file = item.getAsFile();
          if (file) return file;
        }
      }
    }
  }

  if (clipboardData.files && clipboardData.files.length > 0) {
    for (let i = 0; i < clipboardData.files.length; i++) {
      const file = clipboardData.files[i];
      if (file.type.startsWith("image/")) {
        return file;
      }
    }
  }

  return null;
}

/**
 * Reusable clipboard image paste hook for DocumentEditor and RawMarkdownEditor.
 * Intercepts `paste` events containing `image/*` items, uploads base64 bytes via
 * `WorkspaceService.PasteClipboardImage`, and emits a Markdown image link.
 */
export function useClipboardImagePaste({
  sessionId,
  readOnly = false,
  containerRef,
  onPasteImage,
  onInsertMarkdown,
  onError
}: UseClipboardImagePasteOptions) {
  const sessionIdRef = useRef(sessionId);
  const readOnlyRef = useRef(readOnly);
  const onPasteImageRef = useRef(onPasteImage);
  const onInsertMarkdownRef = useRef(onInsertMarkdown);
  const onErrorRef = useRef(onError);

  sessionIdRef.current = sessionId;
  readOnlyRef.current = readOnly;
  onPasteImageRef.current = onPasteImage;
  onInsertMarkdownRef.current = onInsertMarkdown;
  onErrorRef.current = onError;

  const processClipboardData = useCallback(
    async (clipboardData: DataTransfer | null): Promise<boolean> => {
      if (readOnlyRef.current || !sessionIdRef.current) {
        return false;
      }
      const imageFile = findClipboardImageFile(clipboardData);
      if (!imageFile) {
        return false;
      }
      try {
        const base64Data = await blobToBase64(imageFile);
        const mimeType = imageFile.type || "image/png";
        const uploader =
          onPasteImageRef.current ??
          ((sid: string, b64: string, mime: string) =>
            WorkspaceService.PasteClipboardImage(sid, b64, mime));
        const relPath = await uploader(sessionIdRef.current, base64Data, mimeType);
        if (relPath) {
          const markdownLink = formatMarkdownImageLink(relPath);
          await onInsertMarkdownRef.current(markdownLink);
        }
      } catch (err) {
        const error = err instanceof Error ? err : new Error(String(err));
        onErrorRef.current?.(error);
      }
      return true;
    },
    []
  );

  const handleReactPaste = useCallback(
    (e: ClipboardEvent<HTMLElement>) => {
      if (readOnlyRef.current || !sessionIdRef.current) return;
      const imageFile = findClipboardImageFile(e.clipboardData);
      if (!imageFile) return;
      e.preventDefault();
      e.stopPropagation();
      void processClipboardData(e.clipboardData);
    },
    [processClipboardData]
  );

  useEffect(() => {
    const el = containerRef?.current;
    if (!el) return;

    const onNativePaste = (e: globalThis.ClipboardEvent) => {
      if (readOnlyRef.current || !sessionIdRef.current) return;
      const imageFile = findClipboardImageFile(e.clipboardData);
      if (!imageFile) return;
      e.preventDefault();
      e.stopPropagation();
      void processClipboardData(e.clipboardData);
    };

    el.addEventListener("paste", onNativePaste);
    return () => {
      el.removeEventListener("paste", onNativePaste);
    };
  }, [containerRef, processClipboardData]);

  return {
    handlePaste: handleReactPaste
  };
}
