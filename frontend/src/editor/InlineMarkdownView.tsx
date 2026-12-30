import React, { Fragment, type ReactNode } from "react";
import { LocalImage } from "./LocalImage.tsx";
import { InlineMathSpan } from "./widgets/MathWidget.tsx";

export type InlineToken =
  | { type: "text"; value: string }
  | { type: "code"; value: string }
  | { type: "strong"; children: InlineToken[] }
  | { type: "em"; children: InlineToken[] }
  | { type: "del"; children: InlineToken[] }
  | { type: "link"; href: string; title?: string; children: InlineToken[] }
  | { type: "image"; src: string; alt: string; title?: string }
  | { type: "br" }
  | { type: "math_inline"; value: string };

const UNSAFE_SCHEME_RE = /^[a-zA-Z][a-zA-Z0-9+.-]*:/;

/**
 * Validates href schemes for inline Markdown links.
 * Blocks `javascript:`, `vbscript:`, `file:`, `data:text/html`, and `data:image/svg+xml`.
 */
export function isSafeHref(rawHref: string): boolean {
  const cleaned = rawHref.replace(/[\u0000-\u0020]+/g, "").toLowerCase();
  if (!cleaned) return false;
  if (cleaned.startsWith("//") || cleaned.startsWith("\\\\")) {
    return false;
  }
  if (UNSAFE_SCHEME_RE.test(cleaned)) {
    return (
      cleaned.startsWith("http://") ||
      cleaned.startsWith("https://") ||
      cleaned.startsWith("mailto:") ||
      cleaned.startsWith("tel:")
    );
  }
  return true;
}

function isExternalHttpHref(href: string): boolean {
  const lower = href.trim().toLowerCase();
  return lower.startsWith("http://") || lower.startsWith("https://");
}

function parseLinkDestination(
  text: string,
  openParenIndex: number
): { dest: string; title?: string; closeParenIndex: number } | null {
  let i = openParenIndex + 1;
  const len = text.length;

  while (i < len && (text[i] === " " || text[i] === "\t" || text[i] === "\n")) {
    i++;
  }

  let dest = "";
  if (i < len && text[i] === "<") {
    const closeAngle = text.indexOf(">", i + 1);
    if (closeAngle < 0) return null;
    dest = text.slice(i + 1, closeAngle).trim();
    i = closeAngle + 1;
  } else {
    let depth = 0;
    const start = i;
    while (i < len) {
      const ch = text[i];
      if (ch === "\\" && i + 1 < len) {
        i += 2;
        continue;
      }
      if (ch === "(") {
        depth++;
        i++;
        continue;
      }
      if (ch === ")") {
        if (depth === 0) break;
        depth--;
        i++;
        continue;
      }
      if (ch === " " || ch === "\t" || ch === "\n" || ch === "\r") {
        break;
      }
      i++;
    }
    dest = text.slice(start, i);
  }

  while (i < len && (text[i] === " " || text[i] === "\t" || text[i] === "\n")) {
    i++;
  }

  let title: string | undefined;
  if (i < len && (text[i] === '"' || text[i] === "'" || text[i] === "(")) {
    const quote = text[i] === "(" ? ")" : text[i];
    const titleStart = i + 1;
    let j = titleStart;
    while (j < len) {
      if (text[j] === "\\" && j + 1 < len) {
        j += 2;
        continue;
      }
      if (text[j] === quote) break;
      j++;
    }
    if (j < len && text[j] === quote) {
      title = text.slice(titleStart, j);
      i = j + 1;
      while (i < len && (text[i] === " " || text[i] === "\t" || text[i] === "\n")) {
        i++;
      }
    }
  }

  if (i < len && text[i] === ")") {
    return { dest, title, closeParenIndex: i };
  }
  return null;
}

function findClosingBracket(text: string, openBracketIndex: number): number {
  let depth = 1;
  let i = openBracketIndex + 1;
  while (i < text.length) {
    const ch = text[i];
    if (ch === "\\" && i + 1 < text.length) {
      i += 2;
      continue;
    }
    if (ch === "`") {
      let tickLen = 1;
      while (i + tickLen < text.length && text[i + tickLen] === "`") {
        tickLen++;
      }
      const closeTicks = text.indexOf("`".repeat(tickLen), i + tickLen);
      if (closeTicks >= 0) {
        i = closeTicks + tickLen;
        continue;
      }
    }
    if (ch === "[") {
      depth++;
    } else if (ch === "]") {
      depth--;
      if (depth === 0) return i;
    }
    i++;
  }
  return -1;
}

function findClosingDelimiter(
  text: string,
  startIndex: number,
  delim: string
): number {
  let i = startIndex;
  while (i < text.length) {
    if (text[i] === "\\" && i + 1 < text.length) {
      i += 2;
      continue;
    }
    if (text[i] === "`") {
      let tickLen = 1;
      while (i + tickLen < text.length && text[i + tickLen] === "`") {
        tickLen++;
      }
      const closeTicks = text.indexOf("`".repeat(tickLen), i + tickLen);
      if (closeTicks >= 0) {
        i = closeTicks + tickLen;
        continue;
      }
    }
    if (text.startsWith(delim, i)) {
      return i;
    }
    i++;
  }
  return -1;
}

function findInlineMathEnd(text: string, openIndex: number): number {
  const afterOpen = text[openIndex + 1];
  if (!afterOpen || afterOpen === "$" || /\s/.test(afterOpen)) {
    return -1;
  }
  let i = openIndex + 1;
  while (i < text.length) {
    const ch = text[i];
    if (ch === "\\" && i + 1 < text.length) {
      i += 2;
      continue;
    }
    if (ch === "\n") {
      return -1;
    }
    if (ch === "$") {
      const beforeClose = text[i - 1];
      const afterClose = text[i + 1];
      if (beforeClose && !/\s/.test(beforeClose) && (!afterClose || !/\d/.test(afterClose))) {
        return i;
      }
      return -1;
    }
    i++;
  }
  return -1;
}

function isWordBoundaryChar(ch: string | undefined): boolean {
  return ch !== undefined && /[a-zA-Z0-9\p{L}\p{N}]/u.test(ch);
}

/**
 * Pure TypeScript inline GFM tokenizer. Never produces HTML strings for `dangerouslySetInnerHTML`.
 * Includes `math_inline` tokenization hook for KaTeX wiring in M2.3.
 */
export function tokenizeInlineMarkdown(text: string): InlineToken[] {
  const tokens: InlineToken[] = [];
  let buf = "";
  let i = 0;

  const flushBuf = () => {
    if (buf.length > 0) {
      tokens.push({ type: "text", value: buf });
      buf = "";
    }
  };

  while (i < text.length) {
    const ch = text[i];

    // Escaped characters and backslash hard breaks
    if (ch === "\\" && i + 1 < text.length) {
      const next = text[i + 1];
      if (next === "\n") {
        flushBuf();
        tokens.push({ type: "br" });
        i += 2;
        continue;
      }
      if (/[!"#$%&'()*+,\-./:;<=>?@[\\\]^_`{|}~]/.test(next)) {
        buf += next;
        i += 2;
        continue;
      }
    }

    // Two-space hard line break before newline
    if (ch === " " && text.startsWith("  \n", i)) {
      flushBuf();
      tokens.push({ type: "br" });
      i += 3;
      continue;
    }

    // <br> / <br/> / <br /> tags
    if (ch === "<") {
      const brMatch = text.slice(i).match(/^<br\s*\/?>/i);
      if (brMatch) {
        flushBuf();
        tokens.push({ type: "br" });
        i += brMatch[0].length;
        continue;
      }
      const autoLinkMatch = text.slice(i).match(/^<(https?:\/\/[^\s<>]+)>/i);
      if (autoLinkMatch) {
        flushBuf();
        const url = autoLinkMatch[1];
        tokens.push({
          type: "link",
          href: url,
          children: [{ type: "text", value: url }]
        });
        i += autoLinkMatch[0].length;
        continue;
      }
    }

    // Inline code span (supports multi-backtick fences)
    if (ch === "`") {
      let tickLen = 1;
      while (i + tickLen < text.length && text[i + tickLen] === "`") {
        tickLen++;
      }
      const fence = "`".repeat(tickLen);
      const closeIdx = text.indexOf(fence, i + tickLen);
      if (closeIdx >= 0) {
        // Ensure closing fence is exact length
        let rawCode = text.slice(i + tickLen, closeIdx);
        if (
          rawCode.length >= 2 &&
          rawCode.startsWith(" ") &&
          rawCode.endsWith(" ") &&
          rawCode.trim().length > 0
        ) {
          rawCode = rawCode.slice(1, -1);
        }
        flushBuf();
        tokens.push({ type: "code", value: rawCode });
        i = closeIdx + tickLen;
        continue;
      }
    }

    // Inline math $...$ (leaving $$...$$ untouched)
    if (ch === "$" && text[i + 1] !== "$" && (i === 0 || text[i - 1] !== "$")) {
      const endMath = findInlineMathEnd(text, i);
      if (endMath > i + 1) {
        flushBuf();
        tokens.push({ type: "math_inline", value: text.slice(i + 1, endMath) });
        i = endMath + 1;
        continue;
      }
    }

    // Inline image ![alt](src)
    if (ch === "!" && text[i + 1] === "[") {
      const closeBracket = findClosingBracket(text, i + 1);
      if (closeBracket >= 0 && text[closeBracket + 1] === "(") {
        const destInfo = parseLinkDestination(text, closeBracket + 1);
        if (destInfo) {
          flushBuf();
          tokens.push({
            type: "image",
            alt: text.slice(i + 2, closeBracket),
            src: destInfo.dest,
            title: destInfo.title
          });
          i = destInfo.closeParenIndex + 1;
          continue;
        }
      }
    }

    // Inline link [text](url)
    if (ch === "[") {
      const closeBracket = findClosingBracket(text, i);
      if (closeBracket >= 0 && text[closeBracket + 1] === "(") {
        const destInfo = parseLinkDestination(text, closeBracket + 1);
        if (destInfo) {
          flushBuf();
          const inner = text.slice(i + 1, closeBracket);
          tokens.push({
            type: "link",
            href: destInfo.dest,
            title: destInfo.title,
            children: tokenizeInlineMarkdown(inner)
          });
          i = destInfo.closeParenIndex + 1;
          continue;
        }
      }
    }

    // Strikethrough ~~...~~
    if (ch === "~" && text[i + 1] === "~") {
      const closeDel = findClosingDelimiter(text, i + 2, "~~");
      if (closeDel > i + 2) {
        flushBuf();
        tokens.push({
          type: "del",
          children: tokenizeInlineMarkdown(text.slice(i + 2, closeDel))
        });
        i = closeDel + 2;
        continue;
      }
    }

    // Strong + Em ***...*** or ___...___
    if ((ch === "*" || ch === "_") && text.startsWith(ch.repeat(3), i)) {
      const delim3 = ch.repeat(3);
      const close3 = findClosingDelimiter(text, i + 3, delim3);
      if (close3 > i + 3) {
        flushBuf();
        tokens.push({
          type: "strong",
          children: [
            {
              type: "em",
              children: tokenizeInlineMarkdown(text.slice(i + 3, close3))
            }
          ]
        });
        i = close3 + 3;
        continue;
      }
    }

    // Strong **...** or __...__
    if ((ch === "*" || ch === "_") && text[i + 1] === ch) {
      const delim2 = ch + ch;
      if (ch === "_" && isWordBoundaryChar(text[i - 1])) {
        buf += ch;
        i++;
        continue;
      }
      const close2 = findClosingDelimiter(text, i + 2, delim2);
      if (close2 > i + 2) {
        if (ch === "_" && isWordBoundaryChar(text[close2 + 2])) {
          buf += ch;
          i++;
          continue;
        }
        flushBuf();
        tokens.push({
          type: "strong",
          children: tokenizeInlineMarkdown(text.slice(i + 2, close2))
        });
        i = close2 + 2;
        continue;
      }
    }

    // Emphasis *...* or _..._
    if (ch === "*" || ch === "_") {
      if (ch === "_" && isWordBoundaryChar(text[i - 1])) {
        buf += ch;
        i++;
        continue;
      }
      const nextChar = text[i + 1];
      if (nextChar && !/\s/.test(nextChar)) {
        const close1 = findClosingDelimiter(text, i + 1, ch);
        if (close1 > i + 1 && !/\s/.test(text[close1 - 1])) {
          if (ch === "_" && isWordBoundaryChar(text[close1 + 1])) {
            buf += ch;
            i++;
            continue;
          }
          flushBuf();
          tokens.push({
            type: "em",
            children: tokenizeInlineMarkdown(text.slice(i + 1, close1))
          });
          i = close1 + 1;
          continue;
        }
      }
    }

    buf += ch;
    i++;
  }

  flushBuf();
  return tokens;
}

export interface InlineMarkdownViewProps {
  text: string;
  sessionId: string;
  className?: string;
  /** Optional inline KaTeX hook wired in M2.3 */
  renderInlineMath?: (latex: string, key: string) => ReactNode;
}

function renderTokens(
  tokens: InlineToken[],
  sessionId: string,
  keyPrefix: string,
  renderInlineMath?: (latex: string, key: string) => ReactNode
): ReactNode[] {
  return tokens.map((token, idx) => {
    const key = `${keyPrefix}-${idx}`;
    switch (token.type) {
      case "text":
        return <Fragment key={key}>{token.value}</Fragment>;
      case "code":
        return (
          <code key={key} className="mdui-inline-code">
            {token.value}
          </code>
        );
      case "strong":
        return (
          <strong key={key}>
            {renderTokens(token.children, sessionId, key, renderInlineMath)}
          </strong>
        );
      case "em":
        return (
          <em key={key}>
            {renderTokens(token.children, sessionId, key, renderInlineMath)}
          </em>
        );
      case "del":
        return (
          <del key={key}>
            {renderTokens(token.children, sessionId, key, renderInlineMath)}
          </del>
        );
      case "br":
        return <br key={key} />;
      case "image":
        return (
          <LocalImage
            key={key}
            sessionId={sessionId}
            src={token.src}
            alt={token.alt}
            title={token.title}
          />
        );
      case "math_inline":
        if (renderInlineMath) {
          return <Fragment key={key}>{renderInlineMath(token.value, key)}</Fragment>;
        }
        return <InlineMathSpan key={key} latex={token.value} />;
      case "link": {
        if (!isSafeHref(token.href)) {
          return (
            <span
              key={key}
              className="mdui-blocked-link"
              data-blocked-href={token.href}
              title="Liên kết bị chặn vì giao thức không an toàn"
            >
              {renderTokens(token.children, sessionId, key, renderInlineMath)}
            </span>
          );
        }
        const external = isExternalHttpHref(token.href);
        return (
          <a
            key={key}
            className="mdui-inline-link"
            href={token.href}
            title={token.title}
            target={external ? "_blank" : undefined}
            rel={external ? "noopener noreferrer" : undefined}
          >
            {renderTokens(token.children, sessionId, key, renderInlineMath)}
          </a>
        );
      }
    }
  });
}

export const InlineMarkdownView: React.FC<InlineMarkdownViewProps> = ({
  text,
  sessionId,
  className,
  renderInlineMath
}) => {
  const tokens = tokenizeInlineMarkdown(text);
  const content = renderTokens(tokens, sessionId, "inl", renderInlineMath);
  if (className) {
    return <span className={className}>{content}</span>;
  }
  return <>{content}</>;
};
