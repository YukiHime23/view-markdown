import DOMPurify from "dompurify";
import { isSafeHref } from "../editor/InlineMarkdownView.tsx";
import { resolveLocalAssetSrc } from "../editor/LocalImage.tsx";

const RAW_HTML_ALLOWED_TAGS = [
  "details",
  "summary",
  "kbd",
  "sub",
  "sup",
  "div",
  "span",
  "p",
  "br",
  "hr",
  "b",
  "i",
  "em",
  "strong",
  "code",
  "pre",
  "blockquote",
  "ul",
  "ol",
  "li",
  "table",
  "thead",
  "tbody",
  "tr",
  "th",
  "td",
  "a",
  "img",
  "h1",
  "h2",
  "h3",
  "h4",
  "h5",
  "h6",
  "mark",
  "del",
  "ins",
  "dl",
  "dt",
  "dd",
  "figure",
  "figcaption",
  "abbr",
  "cite",
  "q",
  "small"
];

const RAW_HTML_FORBID_TAGS = [
  "script",
  "iframe",
  "object",
  "embed",
  "form",
  "input",
  "textarea",
  "select",
  "button",
  "style",
  "link",
  "meta",
  "base",
  "svg",
  "math"
];

const FORBID_EVENT_AND_SRCDOC_ATTRS = [
  "srcdoc",
  "srcset",
  "onerror",
  "onload",
  "onclick",
  "onmouseover",
  "onmouseenter",
  "onmouseleave",
  "onfocus",
  "onblur",
  "ontoggle",
  "onchange",
  "onsubmit",
  "oninput",
  "onkeydown",
  "onkeyup",
  "onkeypress",
  "onanimationstart",
  "ontransitionend"
];

const MERMAID_FORBID_TAGS = ["script", "iframe", "object", "embed", "form"];

const MERMAID_FORBID_ATTR = [
  "onerror",
  "onload",
  "onclick",
  "onmouseover",
  "onfocus",
  "ontoggle"
];

function isUnsafeUriValue(rawValue: string): boolean {
  const normalized = rawValue.replace(/[\u0000-\u0020]+/g, "").toLowerCase();
  if (!normalized) return false;
  if (
    normalized.startsWith("//") ||
    normalized.startsWith("\\\\") ||
    normalized.startsWith("javascript:") ||
    normalized.startsWith("vbscript:") ||
    normalized.startsWith("file:") ||
    normalized.startsWith("data:text/html") ||
    normalized.startsWith("data:image/svg+xml")
  ) {
    return true;
  }
  return false;
}

/**
 * Sanitizes raw HTML passthrough blocks using DOMPurify with a strict HTML5 allowlist
 * and enforces the `/__local_asset__` URL policy for `<img src>` while stripping
 * dangerous URI schemes (`javascript:`, `vbscript:`, `file:`, SVG/HTML data URLs).
 */
export function sanitizeRawHtml(html: string, sessionId: string): string {
  DOMPurify.removeAllHooks();

  DOMPurify.addHook("uponSanitizeAttribute", (node, data) => {
    const attrName = data.attrName.toLowerCase();

    if (attrName.startsWith("on") || attrName === "srcdoc" || attrName === "srcset") {
      data.keepAttr = false;
      data.attrValue = "";
      return;
    }

    const tagName = node.tagName ? node.tagName.toUpperCase() : "";

    if (tagName === "IMG" && attrName === "src") {
      const resolved = resolveLocalAssetSrc(data.attrValue, sessionId);
      if (resolved.blocked || !resolved.resolvedSrc) {
        data.keepAttr = false;
        data.attrValue = "";
        return;
      }
      data.attrValue = resolved.resolvedSrc;
      return;
    }

    if (tagName === "A" && attrName === "href") {
      if (!isSafeHref(data.attrValue) || isUnsafeUriValue(data.attrValue)) {
        data.keepAttr = false;
        data.attrValue = "";
      }
      return;
    }

    if (
      (attrName === "href" || attrName === "xlink:href" || attrName === "src" || attrName === "action") &&
      isUnsafeUriValue(data.attrValue)
    ) {
      data.keepAttr = false;
      data.attrValue = "";
    }
  });

  DOMPurify.addHook("afterSanitizeAttributes", (node) => {
    if (node.tagName && node.tagName.toUpperCase() === "A") {
      const href = node.getAttribute("href");
      if (href && /^https?:\/\//i.test(href.trim())) {
        node.setAttribute("rel", "noopener noreferrer");
        node.setAttribute("target", "_blank");
      }
    }
  });

  try {
    return DOMPurify.sanitize(html, {
      ALLOWED_TAGS: RAW_HTML_ALLOWED_TAGS,
      FORBID_TAGS: RAW_HTML_FORBID_TAGS,
      FORBID_ATTR: FORBID_EVENT_AND_SRCDOC_ATTRS,
      ADD_DATA_URI_TAGS: ["img"],
      ALLOW_DATA_ATTR: false
    });
  } finally {
    DOMPurify.removeAllHooks();
  }
}

/**
 * Sanitizes Mermaid-generated SVG markup using DOMPurify with strict SVG profiles
 * plus a hook stripping any `on*` event attributes and dangerous `href`/`xlink:href` schemes.
 */
export function sanitizeMermaidSvg(svg: string): string {
  DOMPurify.removeAllHooks();

  DOMPurify.addHook("uponSanitizeAttribute", (_node, data) => {
    const attrName = data.attrName.toLowerCase();
    if (attrName.startsWith("on") || attrName === "srcdoc" || attrName === "srcset") {
      data.keepAttr = false;
      data.attrValue = "";
      return;
    }
    if (
      (attrName === "href" || attrName === "xlink:href" || attrName === "src") &&
      isUnsafeUriValue(data.attrValue)
    ) {
      data.keepAttr = false;
      data.attrValue = "";
    }
  });

  try {
    return DOMPurify.sanitize(svg, {
      USE_PROFILES: { svg: true, svgFilters: true, html: true },
      FORBID_TAGS: MERMAID_FORBID_TAGS,
      FORBID_ATTR: MERMAID_FORBID_ATTR
    });
  } finally {
    DOMPurify.removeAllHooks();
  }
}
