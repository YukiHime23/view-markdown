import { describe, expect, it } from "vitest";
import { isSafeHref } from "../editor/InlineMarkdownView.tsx";
import { resolveLocalAssetSrc } from "../editor/LocalImage.tsx";
import { sanitizeMermaidSvg, sanitizeRawHtml } from "./sanitize.ts";

function parseHtmlFragment(html: string): DocumentFragment {
  const tpl = document.createElement("template");
  tpl.innerHTML = html;
  return tpl.content;
}

describe("sanitizeRawHtml — XSS Regression Corpus", () => {
  const sessionId = "sess/test 1";
  const encodedSession = encodeURIComponent(sessionId);

  it.each([
    {
      name: "img onerror handler",
      payload: `<img src=x onerror=alert(1)>`,
      forbiddenSubstrings: ["onerror", "alert(1)"],
      checkDom: (root: DocumentFragment) => {
        const img = root.querySelector("img");
        expect(img).not.toBeNull();
        expect(img?.getAttribute("onerror")).toBeNull();
        expect(img?.getAttribute("src")).toBe(
          `/__local_asset__?session=${encodedSession}&rel=x`
        );
      }
    },
    {
      name: "svg onload + nested script",
      payload: `<svg onload=alert(1)><script>alert(1)</script></svg>`,
      forbiddenSubstrings: ["<svg", "<script", "onload", "alert(1)"],
      checkDom: (root: DocumentFragment) => {
        expect(root.querySelector("svg")).toBeNull();
        expect(root.querySelector("script")).toBeNull();
      }
    },
    {
      name: "anchor javascript: URI",
      payload: `<a href="javascript:alert(1)">click</a>`,
      forbiddenSubstrings: ["javascript:", "alert(1)"],
      checkDom: (root: DocumentFragment) => {
        const a = root.querySelector("a");
        expect(a).not.toBeNull();
        expect(a?.textContent).toBe("click");
        expect(a?.getAttribute("href")).toBeNull();
      }
    },
    {
      name: "anchor vbscript: URI",
      payload: `<a href="vbscript:msgbox(1)">vb</a>`,
      forbiddenSubstrings: ["vbscript:", "msgbox(1)"],
      checkDom: (root: DocumentFragment) => {
        const a = root.querySelector("a");
        expect(a).not.toBeNull();
        expect(a?.textContent).toBe("vb");
        expect(a?.getAttribute("href")).toBeNull();
      }
    },
    {
      name: "anchor file: URI",
      payload: `<a href="file:///C:/Windows/win.ini">file</a>`,
      forbiddenSubstrings: ["file:", "win.ini"],
      checkDom: (root: DocumentFragment) => {
        const a = root.querySelector("a");
        expect(a).not.toBeNull();
        expect(a?.textContent).toBe("file");
        expect(a?.getAttribute("href")).toBeNull();
      }
    },
    {
      name: "details ontoggle preserves safe structure and strips event handler",
      payload: `<details open ontoggle=alert(1)><summary>hi</summary><p>body</p></details>`,
      forbiddenSubstrings: ["ontoggle", "alert(1)"],
      checkDom: (root: DocumentFragment) => {
        const details = root.querySelector("details");
        expect(details).not.toBeNull();
        expect(details?.hasAttribute("open")).toBe(true);
        expect(details?.getAttribute("ontoggle")).toBeNull();
        expect(root.querySelector("summary")?.textContent).toBe("hi");
        expect(root.querySelector("p")?.textContent).toBe("body");
      }
    },
    {
      name: "forbidden tags iframe, object, embed, form, style, meta",
      payload: [
        `<iframe src="file:///C:/Windows/win.ini"></iframe>`,
        `<object data="evil.swf"></object>`,
        `<embed src="evil.swf">`,
        `<form action="https://evil.example"><input type="text"></form>`,
        `<style>body{background:url(javascript:alert(1))}</style>`,
        `<meta http-equiv="refresh" content="0;url=javascript:alert(1)">`
      ].join(""),
      forbiddenSubstrings: [
        "<iframe",
        "<object",
        "<embed",
        "<form",
        "<input",
        "<style",
        "<meta",
        "win.ini",
        "javascript:"
      ],
      checkDom: (root: DocumentFragment) => {
        expect(
          root.querySelector("iframe, object, embed, form, input, style, meta")
        ).toBeNull();
      }
    }
  ])("sanitizes $name", ({ payload, forbiddenSubstrings, checkDom }) => {
    const out = sanitizeRawHtml(payload, sessionId);
    const lower = out.toLowerCase();
    for (const bad of forbiddenSubstrings) {
      expect(lower).not.toContain(bad.toLowerCase());
    }
    checkDom(parseHtmlFragment(out));
  });

  it("rewrites relative img[src] paths to /__local_asset__ including traversal and Unicode", () => {
    const traversal = sanitizeRawHtml(`<img src="../../../../etc/passwd" alt="t">`, sessionId);
    const traversalImg = parseHtmlFragment(traversal).querySelector("img");
    expect(traversalImg?.getAttribute("src")).toBe(
      `/__local_asset__?session=${encodedSession}&rel=${encodeURIComponent("../../../../etc/passwd")}`
    );

    const unicode = sanitizeRawHtml(`<img src="./assets/ảnh 1.png" alt="u">`, sessionId);
    const unicodeImg = parseHtmlFragment(unicode).querySelector("img");
    expect(unicodeImg?.getAttribute("src")).toBe(
      `/__local_asset__?session=${encodedSession}&rel=${encodeURIComponent("./assets/ảnh 1.png")}`
    );
  });

  it.each([
    `<img src="javascript:alert(1)" alt="js">`,
    `<img src="JaVaScRiPt:alert(1)" alt="js-case">`,
    `<img src="data:text/html,<script>alert(1)</script>" alt="html-data">`,
    `<img src="data:image/svg+xml,<svg onload=alert(1)></svg>" alt="svg-data">`,
    `<img src="file:///C:/Windows/win.ini" alt="file-uri">`
  ])("strips dangerous img[src] scheme: %s", (payload) => {
    const out = sanitizeRawHtml(payload, sessionId);
    const img = parseHtmlFragment(out).querySelector("img");
    expect(img).not.toBeNull();
    expect(img?.getAttribute("src")).toBeNull();
    expect(out.toLowerCase()).not.toContain("javascript:");
    expect(out.toLowerCase()).not.toContain("data:text/html");
    expect(out.toLowerCase()).not.toContain("data:image/svg+xml");
    expect(out.toLowerCase()).not.toContain("file:");
  });

  it("enforces noopener noreferrer on external https links and keeps safe https img", () => {
    const out = sanitizeRawHtml(
      `<a href="https://example.com">ext</a><img src="https://example.com/a.png" alt="ok">`,
      sessionId
    );
    const root = parseHtmlFragment(out);
    const a = root.querySelector("a");
    expect(a?.getAttribute("href")).toBe("https://example.com");
    expect(a?.getAttribute("target")).toBe("_blank");
    expect(a?.getAttribute("rel")).toBe("noopener noreferrer");
    expect(root.querySelector("img")?.getAttribute("src")).toBe("https://example.com/a.png");
  });
});

describe("sanitizeMermaidSvg", () => {
  it("strips script, iframe, event handlers, and dangerous href/xlink:href while keeping valid SVG", () => {
    const dirtySvg = [
      `<svg viewBox="0 0 100 100" onload="alert(1)">`,
      `<script>alert(1)</script>`,
      `<iframe src="javascript:alert(1)"></iframe>`,
      `<g onclick="alert(2)" onmouseover="alert(3)">`,
      `<a href="javascript:alert(4)" xlink:href="vbscript:msgbox(1)">`,
      `<path d="M0 0 L10 10" onerror="alert(5)" />`,
      `<text x="10" y="20">Hello Mermaid</text>`,
      `</a>`,
      `</g>`,
      `</svg>`
    ].join("");

    const out = sanitizeMermaidSvg(dirtySvg);
    const lower = out.toLowerCase();
    expect(lower).not.toContain("<script");
    expect(lower).not.toContain("<iframe");
    expect(lower).not.toContain("onload");
    expect(lower).not.toContain("onerror");
    expect(lower).not.toContain("onclick");
    expect(lower).not.toContain("onmouseover");
    expect(lower).not.toContain("javascript:");
    expect(lower).not.toContain("vbscript:");

    const root = parseHtmlFragment(out);
    const svg = root.querySelector("svg");
    expect(svg).not.toBeNull();
    expect(svg?.getAttribute("onload")).toBeNull();
    expect(root.querySelector("g")).not.toBeNull();
    expect(root.querySelector("path")?.getAttribute("d")).toBe("M0 0 L10 10");
    expect(root.querySelector("text")?.textContent).toBe("Hello Mermaid");
  });

  it("blocks nested foreignObject script/onerror and obfuscated xlink:href/animate payloads", () => {
    const payloads = [
      `<svg><foreignObject><script>alert(1)</script></foreignObject></svg>`,
      `<svg><foreignObject><img src=x onerror=alert(1) /></foreignObject></svg>`,
      `<svg><a xlink:href="  j&#x61;vascript:alert(1)"><text>x</text></a></svg>`,
      `<svg><a href="java&#x09;script:alert(1)"><text>x</text></a></svg>`,
      `<svg><use xlink:href="data:image/svg+xml,<svg onload=alert(1)>"></use></svg>`,
      `<svg><animate attributeName="href" values="javascript:alert(1)"></animate></svg>`
    ];

    for (const p of payloads) {
      const out = sanitizeMermaidSvg(p);
      const lower = out.toLowerCase();
      expect(lower).not.toContain("<script");
      expect(lower).not.toContain("onerror");
      expect(lower).not.toContain("onload");
      expect(lower).not.toContain("javascript:");
      expect(lower).not.toContain("data:image/svg+xml");
      const root = parseHtmlFragment(out);
      expect(root.querySelector("script")).toBeNull();
    }
  });
});

describe("sanitizeRawHtml — Gate 2 Adversarial XSS Probes", () => {
  const sessionId = "sess/probe";

  it("neutralizes nested svg/foreignObject/script, mXSS noscript/math/style, and entity/whitespace obfuscated javascript:", () => {
    const vectors = [
      `<svg><foreignObject><script>alert(1)</script></foreignObject></svg>`,
      `<noscript><p title="</noscript><img src=x onerror=alert(1)>">hi</p></noscript>`,
      `<math><mtext><table><mglyph><style><!--</style><img title="--><img src=1 onerror=alert(1)>">`,
      `<a href="  j&#x61;vascript:alert(1)">obf1</a>`,
      `<a href="java&#x09;script:alert(1)">obf2</a>`,
      `<a href="&#x6a;&#x61;&#x76;&#x61;script:alert(1)">obf3</a>`
    ];

    for (const payload of vectors) {
      const out = sanitizeRawHtml(payload, sessionId);
      const lower = out.toLowerCase();
      expect(lower).not.toContain("<script");
      expect(lower).not.toContain("<style");
      expect(lower).not.toContain("<math");
      expect(lower).not.toContain("<svg");
      expect(lower).not.toContain("onerror");
      expect(lower).not.toContain("javascript:");
      const root = parseHtmlFragment(out);
      expect(root.querySelector("script, svg, math, style, noscript")).toBeNull();
    }
  });

  it("strips img[srcset] unconditionally (external, relative, and javascript:)", () => {
    const out = sanitizeRawHtml(
      `<img src="./ok.png" srcset="https://evil.com/track.png 2x, ../secret.png 1x, javascript:alert(1) 3x">`,
      sessionId
    );
    const img = parseHtmlFragment(out).querySelector("img");
    expect(img).not.toBeNull();
    expect(img?.getAttribute("srcset")).toBeNull();
    expect(img?.getAttribute("src")).toBe(
      `/__local_asset__?session=${encodeURIComponent(sessionId)}&rel=${encodeURIComponent("./ok.png")}`
    );
  });

  it("blocks protocol-relative //evil.com and backslash \\\\evil.com in sanitizeRawHtml, sanitizeMermaidSvg, isSafeHref, and resolveLocalAssetSrc", () => {
    // 1. sanitizeRawHtml img & a
    for (const badUri of ["//evil.com/x.png", "  //evil.com", "\\\\evil.com/x.png", "  \\\\evil.com"]) {
      const imgOut = sanitizeRawHtml(`<img src="${badUri}" alt="bad">`, sessionId);
      const img = parseHtmlFragment(imgOut).querySelector("img");
      expect(img?.getAttribute("src")).toBeNull();

      const aOut = sanitizeRawHtml(`<a href="${badUri}">bad</a>`, sessionId);
      const a = parseHtmlFragment(aOut).querySelector("a");
      expect(a?.getAttribute("href")).toBeNull();
    }

    // 2. sanitizeMermaidSvg href, xlink:href, srcset
    const svgOut = sanitizeMermaidSvg(
      `<svg><a href="//evil.com"><text>a</text></a><a xlink:href="\\\\evil.com"><text>b</text></a><image href="//evil.com/x.png" srcset="https://evil.com/1x.png" /></svg>`
    );
    expect(svgOut.toLowerCase()).not.toContain("//evil.com");
    expect(svgOut.toLowerCase()).not.toContain("\\\\evil.com");
    expect(svgOut.toLowerCase()).not.toContain("srcset");

    // 3. InlineMarkdownView isSafeHref & LocalImage resolveLocalAssetSrc
    expect(isSafeHref("//evil.com")).toBe(false);
    expect(isSafeHref("  //evil.com")).toBe(false);
    expect(isSafeHref("\\\\evil.com")).toBe(false);
    expect(isSafeHref("https://example.com")).toBe(true);
    expect(isSafeHref("./doc.md")).toBe(true);

    expect(resolveLocalAssetSrc("//evil.com/a.png", sessionId).blocked).toBe(true);
    expect(resolveLocalAssetSrc("\\\\evil.com\\a.png", sessionId).blocked).toBe(true);
    expect(resolveLocalAssetSrc("  //evil.com/a.png", sessionId).blocked).toBe(true);
  });
});
