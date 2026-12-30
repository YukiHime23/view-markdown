import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  AlertBlock,
  Block,
  BlockKind,
  CodeBlock,
  MathBlock
} from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import { AlertWidget, GITHUB_ALERT_TYPES } from "./AlertWidget.tsx";
import { InlineMathSpan, MathWidget } from "./MathWidget.tsx";
import { MermaidWidget } from "./MermaidWidget.tsx";
import { RawHtmlPassthroughWidget } from "./RawHtmlPassthroughWidget.tsx";

const mermaidMock = vi.hoisted(() => ({
  initialize: vi.fn(),
  parse: vi.fn(),
  render: vi.fn()
}));

vi.mock("mermaid", () => ({
  default: mermaidMock
}));

describe("AlertWidget", () => {
  it.each(GITHUB_ALERT_TYPES)("renders GitHub Alert variant %s", (variant) => {
    const block = new Block({
      ID: `alert-${variant}`,
      Kind: BlockKind.BlockKindAlert,
      RawMarkdown: `> [!${variant}]\n> Nội dung ${variant}`,
      Alert: new AlertBlock({
        AlertType: variant,
        Body: `Nội dung ${variant}`
      })
    });

    render(
      <AlertWidget
        block={block}
        sessionId="sess-alert"
        onReplaceBlock={vi.fn()}
        onChangeAlertType={vi.fn()}
      />
    );

    const widget = screen.getByTestId("alert-widget");
    expect(widget.getAttribute("data-alert-type")).toBe(variant);
    expect(widget.className).toContain(`is-${variant.toLowerCase()}`);
    expect(screen.getByLabelText("Loại GitHub Alert")).toHaveValue(variant);
    expect(widget).toHaveTextContent(`Nội dung ${variant}`);
  });

  it("changing dropdown calls onChangeAlertType and editing body calls onReplaceBlock with > [!TYPE] + > prefix", async () => {
    const onChangeAlertType = vi.fn();
    const onReplaceBlock = vi.fn();
    const block = new Block({
      ID: "alert-1",
      Kind: BlockKind.BlockKindAlert,
      RawMarkdown: "> [!NOTE]\n> Dòng 1",
      Alert: new AlertBlock({
        AlertType: "NOTE",
        Body: "Dòng 1"
      })
    });

    render(
      <AlertWidget
        block={block}
        sessionId="sess-alert"
        onChangeAlertType={onChangeAlertType}
        onReplaceBlock={onReplaceBlock}
      />
    );

    fireEvent.change(screen.getByLabelText("Loại GitHub Alert"), {
      target: { value: "WARNING" }
    });
    expect(onChangeAlertType).toHaveBeenCalledWith("alert-1", "WARNING");

    fireEvent.click(screen.getByText("Dòng 1"));
    const textarea = screen.getByLabelText("Nội dung GitHub Alert");
    fireEvent.change(textarea, { target: { value: "Dòng A\n\nDòng B" } });
    fireEvent.keyDown(textarea, { key: "Escape" });

    await waitFor(() => {
      expect(onReplaceBlock).toHaveBeenCalledWith(
        "alert-1",
        "> [!NOTE]\n> Dòng A\n>\n> Dòng B"
      );
    });
  });
});

describe("MermaidWidget", () => {
  beforeEach(() => {
    mermaidMock.initialize.mockReset();
    mermaidMock.parse.mockReset();
    mermaidMock.render.mockReset();
  });

  it("renders sanitized SVG via mermaid, retains last valid preview on syntax error, and preserves Code.FenceChar", async () => {
    mermaidMock.parse.mockResolvedValue(true);
    mermaidMock.render.mockResolvedValue({
      svg: `<svg viewBox="0 0 10 10"><script>alert(1)</script><g onclick="alert(2)"><path d="M0 0 L5 5" /><text>Diagram</text></g></svg>`
    });

    const validBlock = new Block({
      ID: "mmd-1",
      Kind: BlockKind.BlockKindCodeBlock,
      RawMarkdown: "~~~mermaid\ngraph TD\nA-->B\n~~~",
      Code: new CodeBlock({
        Language: "mermaid",
        FenceChar: 126, // '~'
        IsMermaid: true,
        Content: "graph TD\nA-->B"
      })
    });
    const onReplaceBlock = vi.fn();

    const { rerender } = render(
      <MermaidWidget block={validBlock} onReplaceBlock={onReplaceBlock} />
    );

    await waitFor(() => {
      expect(screen.getByTestId("mermaid-svg-preview")).toBeInTheDocument();
    });

    expect(mermaidMock.initialize).toHaveBeenCalledWith(
      expect.objectContaining({
        startOnLoad: false,
        securityLevel: "strict"
      })
    );
    const previewHtml = screen.getByTestId("mermaid-svg-preview").innerHTML.toLowerCase();
    expect(previewHtml).not.toContain("<script");
    expect(previewHtml).not.toContain("onclick");
    expect(previewHtml).toContain("<path");

    // Invalid syntax update should show error banner without crashing and keep last valid SVG
    mermaidMock.parse.mockRejectedValueOnce(new Error("Parse error on line 1"));
    const invalidBlock = new Block({
      ID: "mmd-1",
      Kind: BlockKind.BlockKindCodeBlock,
      RawMarkdown: "~~~mermaid\ngraph ???\n~~~",
      Code: new CodeBlock({
        Language: "mermaid",
        FenceChar: 126,
        IsMermaid: true,
        Content: "graph ???"
      })
    });

    rerender(<MermaidWidget block={invalidBlock} onReplaceBlock={onReplaceBlock} />);

    await waitFor(() => {
      expect(screen.getByTestId("mermaid-error")).toHaveTextContent("Parse error on line 1");
    });
    expect(screen.getByTestId("mermaid-svg-preview").innerHTML).toContain("Diagram");

    // Enter edit mode, modify CodeMirror document, and apply — FenceChar ('~') is preserved
    fireEvent.click(screen.getByRole("button", { name: "Sửa mã" }));
    const split = screen.getByTestId("mermaid-split-editor");
    const cmContent = split.querySelector(".cm-content");
    expect(cmContent).not.toBeNull();

    // Update via CodeMirror DOM text / input or edit flow: dispatch text input into CodeMirror
    if (cmContent) {
      cmContent.textContent = "graph LR\nX-->Y";
      fireEvent.input(cmContent);
    }

    await waitFor(() => {
      expect(mermaidMock.parse).toHaveBeenCalled();
    });

    fireEvent.click(screen.getByRole("button", { name: "Áp dụng" }));

    await waitFor(() => {
      expect(onReplaceBlock).toHaveBeenCalledTimes(1);
    });
    const committed = onReplaceBlock.mock.calls[0][1] as string;
    expect(committed.startsWith("~~~mermaid\n")).toBe(true);
    expect(committed.endsWith("\n~~~")).toBe(true);
    expect(committed).toContain("graph LR");
  });
});

describe("MathWidget & InlineMathSpan", () => {
  it("renders valid KaTeX for $$...$$ and $...$, shows error banner on invalid LaTeX, and preserves Math.RawDelimiter", async () => {
    const onReplaceBlock = vi.fn();
    const mathBlock = new Block({
      ID: "math-1",
      Kind: BlockKind.BlockKindMathBlock,
      RawMarkdown: "$$\nE = mc^2\n$$",
      Math: new MathBlock({
        Content: "E = mc^2",
        RawDelimiter: "$$"
      })
    });

    const { rerender } = render(
      <div>
        <MathWidget block={mathBlock} onReplaceBlock={onReplaceBlock} />
        <InlineMathSpan latex="a^2 + b^2 = c^2" />
      </div>
    );

    await waitFor(() => {
      expect(screen.getByTestId("math-rendered").querySelector(".katex")).not.toBeNull();
      expect(screen.getByTestId("inline-math").querySelector(".katex")).not.toBeNull();
    });
    expect(screen.queryByTestId("math-error")).toBeNull();

    // Invalid LaTeX shows error banner without crashing
    const invalidMath = new Block({
      ID: "math-1",
      Kind: BlockKind.BlockKindMathBlock,
      RawMarkdown: "$$\n\\frac{1\n$$",
      Math: new MathBlock({
        Content: "\\frac{1",
        RawDelimiter: "$$"
      })
    });

    rerender(
      <div>
        <MathWidget block={invalidMath} onReplaceBlock={onReplaceBlock} />
        <InlineMathSpan latex="\\frac{1" />
      </div>
    );

    await waitFor(() => {
      expect(screen.getByTestId("math-error")).toBeInTheDocument();
      expect(screen.getByTestId("inline-math").className).toContain("has-error");
    });

    // Editing preserves custom RawDelimiter (e.g., $$$)
    const customDelimBlock = new Block({
      ID: "math-2",
      Kind: BlockKind.BlockKindMathBlock,
      RawMarkdown: "$$$\nx + y\n$$$",
      Math: new MathBlock({
        Content: "x + y",
        RawDelimiter: "$$$"
      })
    });

    rerender(<MathWidget block={customDelimBlock} onReplaceBlock={onReplaceBlock} />);
    fireEvent.click(screen.getByRole("button", { name: "Sửa công thức" }));
    const textarea = screen.getByLabelText("Chỉnh sửa LaTeX");
    fireEvent.change(textarea, { target: { value: "x + z" } });
    fireEvent.click(screen.getByRole("button", { name: "Áp dụng" }));

    await waitFor(() => {
      expect(onReplaceBlock).toHaveBeenCalledWith("math-2", "$$$\nx + z\n$$$");
    });
  });
});

describe("RawHtmlPassthroughWidget", () => {
  it("renders sanitized preview and only calls onReplaceBlock when user enters Sửa HTML thô and clicks Áp dụng (EC-05)", async () => {
    const onReplaceBlock = vi.fn();
    const rawHtml =
      `<details open ontoggle="alert(1)"><summary>Mở</summary><script>alert(2)</script><img src="./assets/pic.png" onerror="alert(3)"></details>`;
    const block = new Block({
      ID: "html-1",
      Kind: BlockKind.BlockKindRawHTML,
      RawMarkdown: rawHtml,
      IsPassthrough: true
    });

    render(
      <RawHtmlPassthroughWidget
        block={block}
        sessionId="sess-html"
        onReplaceBlock={onReplaceBlock}
      />
    );

    const preview = screen.getByTestId("raw-html-sanitized-preview");
    expect(preview.innerHTML.toLowerCase()).not.toContain("<script");
    expect(preview.innerHTML.toLowerCase()).not.toContain("onerror");
    expect(preview.innerHTML.toLowerCase()).not.toContain("ontoggle");
    expect(preview.querySelector("img")?.getAttribute("src")).toBe(
      `/__local_asset__?session=sess-html&rel=${encodeURIComponent("./assets/pic.png")}`
    );
    expect(onReplaceBlock).not.toHaveBeenCalled();

    // Enter opt-in edit mode and cancel -> still no commit
    fireEvent.click(screen.getByRole("button", { name: "Sửa HTML thô" }));
    const textarea = screen.getByLabelText("Chỉnh sửa HTML thô");
    fireEvent.change(textarea, { target: { value: "<p>Đã sửa nhưng hủy</p>" } });
    fireEvent.click(screen.getByRole("button", { name: "Hủy" }));
    expect(onReplaceBlock).not.toHaveBeenCalled();

    // Enter edit mode, modify, and click Áp dụng -> commits EC-05
    fireEvent.click(screen.getByRole("button", { name: "Sửa HTML thô" }));
    fireEvent.change(screen.getByLabelText("Chỉnh sửa HTML thô"), {
      target: { value: "<p>Nội dung HTML mới</p>" }
    });
    fireEvent.click(screen.getByRole("button", { name: "Áp dụng" }));

    await waitFor(() => {
      expect(onReplaceBlock).toHaveBeenCalledTimes(1);
    });
    expect(onReplaceBlock).toHaveBeenCalledWith("html-1", "<p>Nội dung HTML mới</p>");
  });
});
