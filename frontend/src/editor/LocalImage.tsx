import React, { useEffect, useState } from "react";

export interface ResolvedAssetResult {
  resolvedSrc: string | null;
  relPath: string | null;
  isExternal: boolean;
  blocked: boolean;
}

const SCHEME_RE = /^[a-zA-Z][a-zA-Z0-9+.-]*:/;

/**
 * Resolves Markdown image sources against the Go `/__local_asset__` server.
 * - `http(s)://` and safe `data:` URIs pass through unchanged.
 * - `javascript:`, `vbscript:`, `file:`, `data:text/html`, and `data:image/svg+xml` are blocked.
 * - Relative paths (`./...`, `../...`, bare `path/img.png`, `<./path with spaces.png>`)
 *   are rewritten to `/__local_asset__?session=<sessionId>&rel=<rel>`.
 */
export function resolveLocalAssetSrc(src: string, sessionId: string): ResolvedAssetResult {
  let cleaned = src.trim();
  if (cleaned.startsWith("<") && cleaned.endsWith(">") && cleaned.length >= 2) {
    cleaned = cleaned.slice(1, -1).trim();
  }

  if (!cleaned) {
    return { resolvedSrc: null, relPath: null, isExternal: false, blocked: true };
  }

  if (cleaned.startsWith("/__local_asset__")) {
    return { resolvedSrc: cleaned, relPath: null, isExternal: false, blocked: false };
  }

  const normalizedForScheme = cleaned.replace(/[\u0000-\u0020]+/g, "").toLowerCase();
  if (normalizedForScheme.startsWith("//") || normalizedForScheme.startsWith("\\\\")) {
    return { resolvedSrc: null, relPath: null, isExternal: false, blocked: true };
  }
  if (SCHEME_RE.test(normalizedForScheme)) {
    if (
      normalizedForScheme.startsWith("http://") ||
      normalizedForScheme.startsWith("https://")
    ) {
      return { resolvedSrc: cleaned, relPath: null, isExternal: true, blocked: false };
    }
    if (normalizedForScheme.startsWith("data:")) {
      if (
        normalizedForScheme.startsWith("data:image/svg+xml") ||
        normalizedForScheme.startsWith("data:text/html")
      ) {
        return { resolvedSrc: null, relPath: null, isExternal: false, blocked: true };
      }
      return { resolvedSrc: cleaned, relPath: null, isExternal: true, blocked: false };
    }
    return { resolvedSrc: null, relPath: null, isExternal: false, blocked: true };
  }

  const resolvedSrc = `/__local_asset__?session=${encodeURIComponent(sessionId)}&rel=${encodeURIComponent(cleaned)}`;
  return {
    resolvedSrc,
    relPath: cleaned,
    isExternal: false,
    blocked: false
  };
}

export interface LocalImageProps {
  sessionId: string;
  src: string;
  alt?: string;
  title?: string;
  className?: string;
}

export const LocalImage: React.FC<LocalImageProps> = ({
  sessionId,
  src,
  alt = "",
  title,
  className
}) => {
  const { resolvedSrc, relPath, blocked } = resolveLocalAssetSrc(src, sessionId);
  const [hasError, setHasError] = useState(false);

  useEffect(() => {
    setHasError(false);
  }, [resolvedSrc]);

  if (blocked || !resolvedSrc) {
    return (
      <span
        className="mdui-local-img-error"
        data-testid="local-image-blocked"
        role="img"
        aria-label={alt || "Blocked image URL"}
      >
        <span className="mdui-local-img-code">BLOCKED</span>
        <span className="mdui-local-img-path">{src}</span>
      </span>
    );
  }

  if (hasError) {
    const missingLabel = relPath ?? src;
    return (
      <span
        className="mdui-local-img-error"
        data-testid="local-image-404"
        data-rel-path={missingLabel}
        role="img"
        aria-label={alt ? `${alt} (404: ${missingLabel})` : `404: ${missingLabel}`}
      >
        <span className="mdui-local-img-code">404</span>
        <span className="mdui-local-img-path">{missingLabel}</span>
      </span>
    );
  }

  return (
    <img
      className={className ? `mdui-local-img ${className}` : "mdui-local-img"}
      src={resolvedSrc}
      alt={alt}
      title={title}
      data-testid="local-image"
      data-rel-path={relPath ?? undefined}
      loading="lazy"
      onError={() => setHasError(true)}
    />
  );
};
