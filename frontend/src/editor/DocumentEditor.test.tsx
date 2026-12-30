import React, { createRef } from "react";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  AlertBlock,
  Block,
  BlockKind,
  FileStyle,
  FrontmatterBlock,
  FrontmatterField,
  HeadingBlock,
  KanbanSection,
  ListBlock,
  ParsedDocument,
  TableAlign,
  TableBlock,
  TaskItem
} from "../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import { DocumentUIState, LensKind } from "../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import { WorkspaceService } from "../../bindings/github.com/antigravity/mdui/internal/wailsapi/index.js";
import { CardDashboardSurface } from "../lenses/cards/CardDashboardSurface.tsx";
import { DataGridSurface } from "../lenses/datagrid/DataGridSurface.tsx";
import { KanbanBoardSurface } from "../lenses/kanban/KanbanBoardSurface.tsx";
import { PropertiesPanel } from "../lenses/properties/PropertiesPanel.tsx";
import type { ActiveSurfaceHandle } from "../shell/surfaceContracts.ts";
import { DocumentEditor } from "./DocumentEditor.tsx";
import { LocalImage } from "./LocalImage.tsx";
import { useClipboardImagePaste } from "./useClipboardImagePaste.ts";

function buildMultiBlockDocument(): ParsedDocument {
  return new ParsedDocument({
    Style: new FileStyle({ LineEnding: "\n", TrailingNewline: true }),
    Frontmatter: new FrontmatterBlock({
      ID: "fm-1",
      RawYAML: "title: Spec Doc",
      ClosingDelimiter: "---",
      Valid: true,
      Fields: [
        new FrontmatterField({ Key: "title", Kind: "string", Value: "Spec Doc" })
      ]
    }),
    Blocks: [
      new Block({
        ID: "blk-p1",
        Kind: BlockKind.BlockKindParagraph,
        RawMarkdown: "Đoạn văn đầu tiên"
      }),
      new Block({
        ID: "blk-tbl-0",
        Kind: BlockKind.BlockKindTable,
        RawMarkdown: "| Tên | Điểm |\n| --- | ---: |\n| An | 10 |",
        Table: new TableBlock({
          Headers: ["Tên", "Điểm"],
          Alignments: [TableAlign.TableAlignLeft, TableAlign.TableAlignRight],
          Rows: [["An", "10"]]
        })
      }),
      new Block({
        ID: "blk-html-1",
        Kind: BlockKind.BlockKindRawHTML,
        RawMarkdown: "<details><summary>Chi tiết</summary><p>Nội dung</p></details>",
        IsPassthrough: true
      }),
      new Block({
        ID: "blk-list-1",
        Kind: BlockKind.BlockKindList,
        RawMarkdown: "- [ ] Việc cần làm",
        List: new ListBlock({
          Ordered: false,
          HasTasks: true,
          TaskItems: [
            new TaskItem({
              ID: "task-item-1",
              Checked: false,
              Text: "Việc cần làm"
            })
          ]
        })
      }),
      new Block({
        ID: "blk-p2",
        Kind: BlockKind.BlockKindParagraph,
        RawMarkdown: "Đoạn văn cuối cùng"
      })
    ]
  });
}

function createCallbacks() {
  return {
    onReplaceBlockMarkdown: vi.fn().mockResolvedValue(null),
    onToggleTask: vi.fn().mockResolvedValue(null),
    onChangeAlertType: vi.fn().mockResolvedValue(null),
    onAppendTemplate: vi.fn().mockResolvedValue(null),
    onPatchFrontmatter: vi.fn().mockResolvedValue(null),
    onPatchTable: vi.fn().mockResolvedValue(null),
    onUpdateUIState: vi.fn().mockResolvedValue(null),
    onPasteClipboardImage: vi.fn().mockResolvedValue("./assets/paste-20261229-120000.png")
  };
}

function createImageClipboardData(file: File): DataTransfer {
  return {
    files: [file],
    items: [
      {
        kind: "file",
        type: file.type,
        getAsFile: () => file
      }
    ]
  } as unknown as DataTransfer;
}

describe("DocumentEditor — M2.2 Black-Box Acceptance", () => {
  beforeEach(() => {
    window.localStorage.clear();
    vi.restoreAllMocks();
  });

  it("editing 1 paragraph in a multi-block document commits ONLY that block and ref.flush() flushes pending edits", async () => {
    const doc = buildMultiBlockDocument();
    const callbacks = createCallbacks();
    const editorRef = createRef<ActiveSurfaceHandle>();

    render(
      <DocumentEditor
        ref={editorRef}
        sessionId="sess-1"
        revision={7}
        document={doc}
        uiState={new DocumentUIState({ activeLens: LensKind.LensDocument })}
        {...callbacks}
      />
    );

    fireEvent.click(screen.getByText("Đoạn văn đầu tiên"));

    const textarea = screen.getByLabelText("Chỉnh sửa Markdown khối");
    fireEvent.change(textarea, { target: { value: "Đoạn văn đã chỉnh sửa" } });

    expect(callbacks.onReplaceBlockMarkdown).not.toHaveBeenCalled();

    await act(async () => {
      await editorRef.current?.flush();
    });

    expect(callbacks.onReplaceBlockMarkdown).toHaveBeenCalledTimes(1);
    expect(callbacks.onReplaceBlockMarkdown).toHaveBeenCalledWith(
      "sess-1",
      7,
      "blk-p1",
      "Đoạn văn đã chỉnh sửa"
    );

    // Blur/Esc afterwards does not double-commit the already flushed value or touch other blocks.
    fireEvent.keyDown(textarea, { key: "Escape" });
    await waitFor(() => {
      expect(screen.queryByLabelText("Chỉnh sửa Markdown khối")).toBeNull();
    });
    expect(callbacks.onReplaceBlockMarkdown).toHaveBeenCalledTimes(1);
  });

  it("clicking task checkbox calls onToggleTask with sessionId, revision, taskBlockId, and checked state", async () => {
    const doc = buildMultiBlockDocument();
    const callbacks = createCallbacks();

    render(
      <DocumentEditor
        sessionId="sess-task"
        revision={12}
        document={doc}
        uiState={new DocumentUIState({ activeLens: LensKind.LensDocument })}
        {...callbacks}
      />
    );

    const checkbox = screen.getByRole("checkbox");
    expect(checkbox).not.toBeChecked();

    fireEvent.click(checkbox);

    await waitFor(() => {
      expect(callbacks.onToggleTask).toHaveBeenCalledTimes(1);
    });
    expect(callbacks.onToggleTask).toHaveBeenCalledWith(
      "sess-task",
      12,
      "task-item-1",
      true
    );
  });

  describe("LocalImage", () => {
    it("resolves Unicode relative path and angle-bracket spaced path to /__local_asset__, skips https://, and renders EC-09 404 on error", () => {
      const sessionId = "s/1";
      const encSess = encodeURIComponent(sessionId);

      const { rerender } = render(
        <div>
          <LocalImage sessionId={sessionId} src="./assets/ảnh chụp 1.png" alt="unicode" />
          <LocalImage sessionId={sessionId} src="<./my pic.png>" alt="spaced" />
          <LocalImage sessionId={sessionId} src="https://cdn.example.com/pic.png" alt="remote" />
        </div>
      );

      const imgs = screen.getAllByTestId("local-image") as HTMLImageElement[];
      expect(imgs).toHaveLength(3);
      expect(imgs[0].getAttribute("src")).toBe(
        `/__local_asset__?session=${encSess}&rel=${encodeURIComponent("./assets/ảnh chụp 1.png")}`
      );
      expect(imgs[1].getAttribute("src")).toBe(
        `/__local_asset__?session=${encSess}&rel=${encodeURIComponent("./my pic.png")}`
      );
      expect(imgs[2].getAttribute("src")).toBe("https://cdn.example.com/pic.png");

      // Trigger EC-09 404 placeholder on first local image
      fireEvent.error(imgs[0]);
      const placeholder = screen.getByTestId("local-image-404");
      expect(placeholder).toHaveTextContent("404");
      expect(placeholder).toHaveTextContent("./assets/ảnh chụp 1.png");

      // Re-rendering with a new valid path clears error state
      rerender(<LocalImage sessionId={sessionId} src="./assets/recovered.png" alt="unicode" />);
      expect(screen.queryByTestId("local-image-404")).toBeNull();
    });
  });

  describe("Clipboard image paste", () => {
    it("inserts ![paste-...](./assets/...) into the active block editor when editing a block", async () => {
      const doc = buildMultiBlockDocument();
      const callbacks = createCallbacks();
      const editorRef = createRef<ActiveSurfaceHandle>();

      render(
        <DocumentEditor
          ref={editorRef}
          sessionId="sess-paste"
          revision={3}
          document={doc}
          uiState={new DocumentUIState({ activeLens: LensKind.LensDocument })}
          {...callbacks}
        />
      );

      fireEvent.click(screen.getByText("Đoạn văn đầu tiên"));
      const textarea = screen.getByLabelText("Chỉnh sửa Markdown khối") as HTMLTextAreaElement;
      textarea.setSelectionRange(textarea.value.length, textarea.value.length);

      const pngFile = new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], "shot.png", {
        type: "image/png"
      });
      const pasteEvent = new Event("paste", { bubbles: true, cancelable: true });
      Object.defineProperty(pasteEvent, "clipboardData", {
        value: createImageClipboardData(pngFile)
      });

      await act(async () => {
        screen.getByTestId("document-editor").dispatchEvent(pasteEvent);
      });

      await waitFor(() => {
        expect(callbacks.onPasteClipboardImage).toHaveBeenCalledTimes(1);
      });
      expect(callbacks.onPasteClipboardImage.mock.calls[0][0]).toBe("sess-paste");
      expect(callbacks.onPasteClipboardImage.mock.calls[0][2]).toBe("image/png");

      await waitFor(() => {
        expect((screen.getByLabelText("Chỉnh sửa Markdown khối") as HTMLTextAreaElement).value).toContain(
          "![paste-20261229-120000](./assets/paste-20261229-120000.png)"
        );
      });

      await act(async () => {
        await editorRef.current?.flush();
      });
      expect(callbacks.onReplaceBlockMarkdown).toHaveBeenCalledWith(
        "sess-paste",
        3,
        "blk-p1",
        "Đoạn văn đầu tiên![paste-20261229-120000](./assets/paste-20261229-120000.png)"
      );
      expect(callbacks.onAppendTemplate).not.toHaveBeenCalled();
    });

    it("calls onAppendTemplate when pasting an image with no focused block", async () => {
      const doc = buildMultiBlockDocument();
      const callbacks = createCallbacks();

      render(
        <DocumentEditor
          sessionId="sess-append"
          revision={9}
          document={doc}
          uiState={new DocumentUIState({ activeLens: LensKind.LensDocument })}
          {...callbacks}
        />
      );

      const pngFile = new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], "clip.png", {
        type: "image/png"
      });
      const pasteEvent = new Event("paste", { bubbles: true, cancelable: true });
      Object.defineProperty(pasteEvent, "clipboardData", {
        value: createImageClipboardData(pngFile)
      });

      await act(async () => {
        screen.getByTestId("document-editor").dispatchEvent(pasteEvent);
      });

      await waitFor(() => {
        expect(callbacks.onAppendTemplate).toHaveBeenCalledWith(
          "sess-append",
          9,
          "![paste-20261229-120000](./assets/paste-20261229-120000.png)"
        );
      });
      expect(callbacks.onReplaceBlockMarkdown).not.toHaveBeenCalled();
    });

    it("falls back to WorkspaceService.PasteClipboardImage when no custom onPasteImage handler is supplied", async () => {
      const pasteSpy = vi
        .spyOn(WorkspaceService, "PasteClipboardImage")
        .mockResolvedValue("./assets/paste-20261229-120001.png");
      const onInsertMarkdown = vi.fn();

      const Harness: React.FC = () => {
        const { handlePaste } = useClipboardImagePaste({
          sessionId: "sess-wails",
          onInsertMarkdown
        });
        return <div data-testid="paste-harness" onPaste={handlePaste} />;
      };

      render(<Harness />);

      const pngFile = new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], "clip.png", {
        type: "image/png"
      });
      fireEvent.paste(screen.getByTestId("paste-harness"), {
        clipboardData: createImageClipboardData(pngFile)
      });

      await waitFor(() => {
        expect(pasteSpy).toHaveBeenCalledWith("sess-wails", expect.any(String), "image/png");
        expect(onInsertMarkdown).toHaveBeenCalledWith(
          "![paste-20261229-120001](./assets/paste-20261229-120001.png)"
        );
      });
    });
  });

  it("SectionLensPill on GFM table updates sectionLenses['table#0'] to 'datagrid' (never BlockID) and renders renderInlineDataGrid slot", async () => {
    const doc = buildMultiBlockDocument();
    const callbacks = createCallbacks();
    const renderInlineDataGrid = vi.fn((slotProps) => (
      <div data-testid="mock-inline-grid">Grid for table#{slotProps.tableIndex}</div>
    ));

    const { rerender } = render(
      <DocumentEditor
        sessionId="sess-tbl"
        revision={4}
        document={doc}
        uiState={new DocumentUIState({ activeLens: LensKind.LensDocument, sectionLenses: {} })}
        renderInlineDataGrid={renderInlineDataGrid}
        {...callbacks}
      />
    );

    const pill = screen.getByTestId("section-lens-pill");
    expect(pill.getAttribute("data-table-key")).toBe("table#0");

    fireEvent.click(screen.getByRole("button", { name: "Data Grid" }));

    expect(callbacks.onUpdateUIState).toHaveBeenCalledTimes(1);
    const [sid, patch] = callbacks.onUpdateUIState.mock.calls[0];
    expect(sid).toBe("sess-tbl");
    expect(patch.sectionLenses).toEqual({ "table#0": "datagrid" });
    expect(patch.sectionLenses).not.toHaveProperty("blk-tbl-0");

    rerender(
      <DocumentEditor
        sessionId="sess-tbl"
        revision={4}
        document={doc}
        uiState={
          new DocumentUIState({
            activeLens: LensKind.LensDocument,
            sectionLenses: { "table#0": "datagrid" }
          })
        }
        renderInlineDataGrid={renderInlineDataGrid}
        {...callbacks}
      />
    );

    expect(screen.getByTestId("mock-inline-grid")).toHaveTextContent("Grid for table#0");
    expect(renderInlineDataGrid).toHaveBeenCalledWith(
      expect.objectContaining({
        sessionId: "sess-tbl",
        revision: 4,
        tableIndex: 0
      })
    );
  });

  it("switches body font cleanly between Inter 15px and Newsreader 17px", () => {
    const doc = buildMultiBlockDocument();
    const callbacks = createCallbacks();

    render(
      <DocumentEditor
        sessionId="sess-font"
        revision={1}
        document={doc}
        uiState={new DocumentUIState({ activeLens: LensKind.LensDocument })}
        {...callbacks}
      />
    );

    const sheet = screen.getByTestId("document-sheet");
    const interBtn = screen.getByRole("button", { name: "Inter 15px" });
    const newsreaderBtn = screen.getByRole("button", { name: "Newsreader 17px" });

    expect(sheet.getAttribute("data-body-font")).toBe("inter");
    expect(sheet.className).not.toContain("is-serif-body");
    expect(interBtn).toHaveAttribute("aria-pressed", "true");
    expect(newsreaderBtn).toHaveAttribute("aria-pressed", "false");

    fireEvent.click(newsreaderBtn);

    expect(sheet.getAttribute("data-body-font")).toBe("newsreader");
    expect(sheet.className).toContain("is-serif-body");
    expect(interBtn).toHaveAttribute("aria-pressed", "false");
    expect(newsreaderBtn).toHaveAttribute("aria-pressed", "true");

    fireEvent.click(interBtn);

    expect(sheet.getAttribute("data-body-font")).toBe("inter");
    expect(sheet.className).not.toContain("is-serif-body");
    expect(interBtn).toHaveAttribute("aria-pressed", "true");
  });

  describe("onBlur vs flush() in-flight RPC race & DocumentEditor.flush() delegation", () => {
    function createDeferred<T = unknown>() {
      let resolve!: (val: T) => void;
      let reject!: (err: unknown) => void;
      const promise = new Promise<T>((res, rej) => {
        resolve = res;
        reject = rej;
      });
      return { promise, resolve, reject };
    }

    it("BlockProseEditor: await flush() waits for in-flight onBlur commit RPC without duplicating it", async () => {
      const doc = buildMultiBlockDocument();
      const deferred = createDeferred<null>();
      const callbacks = createCallbacks();
      callbacks.onReplaceBlockMarkdown = vi.fn().mockImplementation(() => deferred.promise);
      const editorRef = createRef<ActiveSurfaceHandle>();

      render(
        <DocumentEditor
          ref={editorRef}
          sessionId="sess-race-prose"
          revision={1}
          document={doc}
          uiState={new DocumentUIState({ activeLens: LensKind.LensDocument })}
          {...callbacks}
        />
      );

      fireEvent.click(screen.getByText("Đoạn văn đầu tiên"));
      const textarea = screen.getByLabelText("Chỉnh sửa Markdown khối");
      fireEvent.change(textarea, { target: { value: "Sửa xong vừa blur" } });

      // Trigger blur -> starts async onReplaceBlockMarkdown (pending after microtask)
      fireEvent.blur(textarea);
      await Promise.resolve();
      expect(callbacks.onReplaceBlockMarkdown).toHaveBeenCalledTimes(1);

      let flushSettled = false;
      const flushPromise = editorRef.current!.flush().then(() => {
        flushSettled = true;
      });

      // Yield microtasks: flush() MUST NOT resolve while the in-flight RPC is still pending!
      await Promise.resolve();
      await Promise.resolve();
      expect(flushSettled).toBe(false);
      expect(callbacks.onReplaceBlockMarkdown).toHaveBeenCalledTimes(1);

      // Now resolve the RPC and confirm flush() settles cleanly
      await act(async () => {
        deferred.resolve(null);
        await flushPromise;
      });
      expect(flushSettled).toBe(true);
      expect(callbacks.onReplaceBlockMarkdown).toHaveBeenCalledTimes(1);
    });

    it("PropertiesPanel: DocumentEditor.flush() waits for in-flight onBlur frontmatter RPC", async () => {
      const doc = buildMultiBlockDocument();
      const deferred = createDeferred<null>();
      const callbacks = createCallbacks();
      callbacks.onPatchFrontmatter = vi.fn().mockImplementation(() => deferred.promise);
      const editorRef = createRef<ActiveSurfaceHandle>();

      render(
        <DocumentEditor
          ref={editorRef}
          sessionId="sess-race-props"
          revision={2}
          document={doc}
          uiState={new DocumentUIState({ activeLens: LensKind.LensDocument })}
          renderPropertiesPanel={(slotProps) => <PropertiesPanel {...slotProps} />}
          {...callbacks}
        />
      );

      const titleInput = screen.getByLabelText("title") as HTMLInputElement;
      fireEvent.change(titleInput, { target: { value: "New Spec Title" } });
      fireEvent.blur(titleInput);

      expect(callbacks.onPatchFrontmatter).toHaveBeenCalledTimes(1);

      let flushSettled = false;
      const flushPromise = editorRef.current!.flush().then(() => {
        flushSettled = true;
      });

      await Promise.resolve();
      await Promise.resolve();
      expect(flushSettled).toBe(false);
      expect(callbacks.onPatchFrontmatter).toHaveBeenCalledTimes(1);

      await act(async () => {
        deferred.resolve(null);
        await flushPromise;
      });
      expect(flushSettled).toBe(true);
      expect(callbacks.onPatchFrontmatter).toHaveBeenCalledTimes(1);
    });

    it("Inline DataGridSurface: DocumentEditor.flush() waits for in-flight onBlur PatchTable RPC", async () => {
      const doc = buildMultiBlockDocument();
      const deferred = createDeferred<null>();
      const callbacks = createCallbacks();
      callbacks.onPatchTable = vi.fn().mockImplementation(() => deferred.promise);
      const editorRef = createRef<ActiveSurfaceHandle>();

      render(
        <DocumentEditor
          ref={editorRef}
          sessionId="sess-race-grid"
          revision={3}
          document={doc}
          uiState={
            new DocumentUIState({
              activeLens: LensKind.LensDocument,
              sectionLenses: { "table#0": "datagrid" }
            })
          }
          renderInlineDataGrid={(slotProps) => <DataGridSurface mode="inline" {...slotProps} />}
          {...callbacks}
        />
      );

      const cell = screen.getByTestId("datagrid-cell-0-0");
      fireEvent.doubleClick(cell);
      const cellInput = screen.getByLabelText("Sửa ô hàng 1 cột Tên") as HTMLInputElement;
      fireEvent.change(cellInput, { target: { value: "Bình" } });
      fireEvent.blur(cellInput);
      await Promise.resolve();

      expect(callbacks.onPatchTable).toHaveBeenCalledTimes(1);

      let flushSettled = false;
      const flushPromise = editorRef.current!.flush().then(() => {
        flushSettled = true;
      });

      await Promise.resolve();
      await Promise.resolve();
      expect(flushSettled).toBe(false);
      expect(callbacks.onPatchTable).toHaveBeenCalledTimes(1);

      await act(async () => {
        deferred.resolve(null);
        await flushPromise;
      });
      expect(flushSettled).toBe(true);
      expect(callbacks.onPatchTable).toHaveBeenCalledTimes(1);
    });

    it("AlertWidget: DocumentEditor.flush() waits for in-flight onBlur alert body RPC", async () => {
      const doc = new ParsedDocument({
        Style: new FileStyle({ LineEnding: "\n", TrailingNewline: true }),
        Blocks: [
          new Block({
            ID: "blk-alert-1",
            Kind: BlockKind.BlockKindAlert,
            RawMarkdown: "> [!NOTE]\n> Nội dung ban đầu",
            Alert: new AlertBlock({
              AlertType: "NOTE",
              Body: "Nội dung ban đầu"
            })
          })
        ]
      });
      const deferred = createDeferred<null>();
      const callbacks = createCallbacks();
      callbacks.onReplaceBlockMarkdown = vi.fn().mockImplementation(() => deferred.promise);
      const editorRef = createRef<ActiveSurfaceHandle>();

      render(
        <DocumentEditor
          ref={editorRef}
          sessionId="sess-race-alert"
          revision={5}
          document={doc}
          uiState={new DocumentUIState({ activeLens: LensKind.LensDocument })}
          {...callbacks}
        />
      );

      fireEvent.click(screen.getByText("Nội dung ban đầu"));
      const alertTextarea = screen.getByLabelText("Nội dung GitHub Alert");
      fireEvent.change(alertTextarea, { target: { value: "Nội dung alert đã sửa" } });
      fireEvent.blur(alertTextarea);
      await Promise.resolve();

      expect(callbacks.onReplaceBlockMarkdown).toHaveBeenCalledTimes(1);

      let flushSettled = false;
      const flushPromise = editorRef.current!.flush().then(() => {
        flushSettled = true;
      });

      await Promise.resolve();
      await Promise.resolve();
      expect(flushSettled).toBe(false);
      expect(callbacks.onReplaceBlockMarkdown).toHaveBeenCalledTimes(1);

      await act(async () => {
        deferred.resolve(null);
        await flushPromise;
      });
      expect(flushSettled).toBe(true);
      expect(callbacks.onReplaceBlockMarkdown).toHaveBeenCalledTimes(1);
    });
  });

  describe("Phase 3 M3.4 — Inline Kanban & Inline Cards Section Lenses", () => {
    function buildInlineDoc(): ParsedDocument {
      const pBefore = new Block({
        ID: "p-before",
        Kind: BlockKind.BlockKindParagraph,
        RawMarkdown: "Đoạn mở đầu ngoài cụm"
      });
      const hTodo = new Block({
        ID: "h-todo",
        Kind: BlockKind.BlockKindHeading,
        RawMarkdown: "## Todo",
        Heading: new HeadingBlock({ Level: 2, Text: "Todo" })
      });
      const listTodo = new Block({
        ID: "l-todo",
        Kind: BlockKind.BlockKindList,
        RawMarkdown: "- [ ] Task 1",
        List: new ListBlock({
          HasTasks: true,
          ListMark: 45,
          TaskItems: [new TaskItem({ ID: "t-1", Text: "Task 1", Checked: false })]
        })
      });
      const hDoing = new Block({
        ID: "h-doing",
        Kind: BlockKind.BlockKindHeading,
        RawMarkdown: "## Doing",
        Heading: new HeadingBlock({ Level: 2, Text: "Doing" })
      });
      const listDoing = new Block({
        ID: "l-doing",
        Kind: BlockKind.BlockKindList,
        RawMarkdown: "- [ ] Task 2",
        List: new ListBlock({
          HasTasks: true,
          ListMark: 45,
          TaskItems: [new TaskItem({ ID: "t-2", Text: "Task 2", Checked: false })]
        })
      });
      const hr = new Block({
        ID: "hr-1",
        Kind: BlockKind.BlockKindThematicBreak,
        RawMarkdown: "---"
      });
      const pAfter = new Block({
        ID: "p-after",
        Kind: BlockKind.BlockKindParagraph,
        RawMarkdown: "Văn xuôi sau dấu ngắt trang"
      });
      const tbl = new Block({
        ID: "tbl-0",
        Kind: BlockKind.BlockKindTable,
        Table: new TableBlock({
          Headers: ["Tên", "Trạng thái"],
          Alignments: [TableAlign.TableAlignNone, TableAlign.TableAlignNone],
          Rows: [["Mục 1", "Đang làm"]]
        })
      });

      return new ParsedDocument({
        Style: new FileStyle({ LineEnding: "\n", TrailingNewline: true }),
        Blocks: [pBefore, hTodo, listTodo, hDoing, listDoing, hr, pAfter, tbl],
        KanbanSections: [
          new KanbanSection({
            HeadingBlockID: "h-todo",
            Level: 2,
            Title: "Todo",
            TaskIDs: ["t-1"]
          }),
          new KanbanSection({
            HeadingBlockID: "h-doing",
            Level: 2,
            Title: "Doing",
            TaskIDs: ["t-2"]
          })
        ]
      });
    }

    it("toggles Inline Kanban and Inline Cards via SectionLensPill (Sidecar-only), isolates cluster blocks while keeping --- & outside prose intact, and moves tasks inside Inline Kanban", async () => {
      const doc = buildInlineDoc();
      const callbacks = {
        ...createCallbacks(),
        onMoveKanbanTask: vi.fn().mockResolvedValue(null),
        onAddKanbanTask: vi.fn().mockResolvedValue(null),
        onAddKanbanColumn: vi.fn().mockResolvedValue(null),
        onPatchStructuredSection: vi.fn().mockResolvedValue(null)
      };

      const { container, rerender } = render(
        <DocumentEditor
          sessionId="sess-inline"
          revision={2}
          document={doc}
          uiState={new DocumentUIState({ activeLens: LensKind.LensDocument, sectionLenses: {} })}
          renderInlineCards={(slotProps) => (
            <CardDashboardSurface
              ref={slotProps.surfaceRef}
              mode="inline"
              scopeSourceKey={slotProps.sourceKey}
              {...slotProps}
            />
          )}
          renderInlineKanban={(slotProps) => (
            <KanbanBoardSurface
              ref={slotProps.surfaceRef}
              mode="inline"
              {...slotProps}
            />
          )}
          {...callbacks}
        />
      );

      // Click Inline Kanban pill on cluster anchor kanban#0
      const kanbanPill = container.querySelector(
        '[data-testid="section-lens-pill"][data-section-key="kanban#0"]'
      ) as HTMLElement;
      expect(kanbanPill).toBeTruthy();
      fireEvent.click(kanbanPill.querySelector("button:nth-child(2)")!);

      expect(callbacks.onUpdateUIState).toHaveBeenCalledTimes(1);
      expect(callbacks.onUpdateUIState.mock.calls[0][1].sectionLenses).toEqual({
        "kanban#0": "kanban"
      });

      // Click Cards pill on table#0
      const tablePill = container.querySelector(
        '[data-testid="section-lens-pill"][data-section-key="table#0"]'
      ) as HTMLElement;
      expect(tablePill).toBeTruthy();
      fireEvent.click(tablePill.querySelector("button:nth-child(3)")!);
      expect(callbacks.onUpdateUIState).toHaveBeenCalledTimes(2);
      expect(callbacks.onUpdateUIState.mock.calls[1][1].sectionLenses).toEqual({
        "table#0": "cards"
      });
      expect(callbacks.onReplaceBlockMarkdown).not.toHaveBeenCalled();
      expect(callbacks.onPatchTable).not.toHaveBeenCalled();

      // Rerender with updated Sidecar sectionLenses
      rerender(
        <DocumentEditor
          sessionId="sess-inline"
          revision={2}
          document={doc}
          uiState={
            new DocumentUIState({
              activeLens: LensKind.LensDocument,
              sectionLenses: { "kanban#0": "kanban", "table#0": "cards" }
            })
          }
          renderInlineCards={(slotProps) => (
            <CardDashboardSurface
              ref={slotProps.surfaceRef}
              mode="inline"
              scopeSourceKey={slotProps.sourceKey}
              {...slotProps}
            />
          )}
          renderInlineKanban={(slotProps) => (
            <KanbanBoardSurface
              ref={slotProps.surfaceRef}
              mode="inline"
              {...slotProps}
            />
          )}
          {...callbacks}
        />
      );

      // Cluster blocks replaced by inline Kanban; outside prose and thematic break remain visible
      expect(screen.getByTestId("inline-kanban-cluster-kanban#0")).toBeInTheDocument();
      expect(screen.getByTestId("inline-kanban-surface-h-todo")).toBeInTheDocument();
      expect(screen.getByTestId("cards-surface-table#0")).toBeInTheDocument();
      expect(screen.getByText("Đoạn mở đầu ngoài cụm")).toBeInTheDocument();
      expect(screen.getByText("Văn xuôi sau dấu ngắt trang")).toBeInTheDocument();
      expect(container.querySelector('[data-block-id="hr-1"]')).toBeInTheDocument();
      expect(container.querySelector('[data-block-id="h-doing"]')).not.toBeInTheDocument();
      expect(container.querySelector('[data-block-id="l-todo"]')).not.toBeInTheDocument();

      // Move task inside Inline Kanban via keyboard (Space + ArrowRight + Enter)
      const inlineCard = screen.getByTestId("kanban-card-t-1");
      inlineCard.focus();
      fireEvent.keyDown(inlineCard, { key: " " });
      fireEvent.keyDown(inlineCard, { key: "ArrowRight" });
      fireEvent.keyDown(inlineCard, { key: "Enter" });

      await waitFor(() => {
        expect(callbacks.onMoveKanbanTask).toHaveBeenCalledTimes(1);
      });
      expect(callbacks.onMoveKanbanTask.mock.calls[0][2]).toEqual(
        expect.objectContaining({
          taskBlockId: "t-1",
          targetHeadingBlockId: "h-doing"
        })
      );
    });

    it("DocumentEditor.flush() flushes pending edits inside both Inline Kanban and Inline Cards DetailDrawer", async () => {
      const doc = buildInlineDoc();
      const callbacks = {
        ...createCallbacks(),
        onMoveKanbanTask: vi.fn().mockResolvedValue(null),
        onAddKanbanTask: vi.fn().mockResolvedValue(null),
        onAddKanbanColumn: vi.fn().mockResolvedValue(null),
        onPatchStructuredSection: vi.fn().mockResolvedValue(null)
      };
      const editorRef = createRef<ActiveSurfaceHandle>();

      render(
        <DocumentEditor
          ref={editorRef}
          sessionId="sess-inline-flush"
          revision={5}
          document={doc}
          uiState={
            new DocumentUIState({
              activeLens: LensKind.LensDocument,
              sectionLenses: { "kanban#0": "kanban", "table#0": "cards" }
            })
          }
          renderInlineCards={(slotProps) => (
            <CardDashboardSurface
              ref={slotProps.surfaceRef}
              mode="inline"
              scopeSourceKey={slotProps.sourceKey}
              {...slotProps}
            />
          )}
          renderInlineKanban={(slotProps) => (
            <KanbanBoardSurface
              ref={slotProps.surfaceRef}
              mode="inline"
              {...slotProps}
            />
          )}
          {...callbacks}
        />
      );

      // Start an uncommitted card edit in Inline Kanban
      fireEvent.click(screen.getByTestId("kanban-card-edit-t-1"));
      const kanbanTextarea = screen
        .getByTestId("block-prose-editor-t-1")
        .querySelector("textarea") as HTMLTextAreaElement;
      fireEvent.change(kanbanTextarea, { target: { value: "- [ ] Task 1 inline edited" } });

      // Open CardDetailDrawer in Inline Cards and edit field without blurring
      const cardBtn = screen
        .getByTestId("dashboard-card-table#0:row#0")
        .querySelector("button")!;
      fireEvent.click(cardBtn);
      await waitFor(() => {
        expect(screen.getByTestId("card-detail-drawer")).toBeInTheDocument();
      });
      fireEvent.change(screen.getByTestId("card-drawer-attr-val-0"), {
        target: { value: "Hoàn thành" }
      });

      expect(callbacks.onReplaceBlockMarkdown).not.toHaveBeenCalled();
      expect(callbacks.onPatchTable).not.toHaveBeenCalled();

      await act(async () => {
        await editorRef.current?.flush();
      });

      expect(callbacks.onReplaceBlockMarkdown).toHaveBeenCalledWith(
        "sess-inline-flush",
        5,
        "t-1",
        "- [ ] Task 1 inline edited"
      );
      expect(callbacks.onPatchTable).toHaveBeenCalledWith(
        "sess-inline-flush",
        5,
        expect.objectContaining({
          blockId: "tbl-0",
          cellEdits: [expect.objectContaining({ Row: 0, Col: 1, Value: "Hoàn thành" })]
        })
      );
    });

    it("DocumentEditor.flush() with simultaneous pending edits in Inline Kanban and Inline Cards must advance/serialize baseRev without optimistic concurrency collision", async () => {
      const doc = buildInlineDoc();
      const editorRef = createRef<ActiveSurfaceHandle>();

      let serverRev = 5;
      const rejectOnStale = () =>
        vi.fn(async (_sid: string, baseRev: number) => {
          if (baseRev !== serverRev) {
            throw new Error(`revision mismatch: got ${baseRev}, want ${serverRev}`);
          }
          serverRev += 1;
          return { revision: serverRev } as any;
        });

      const callbacks = {
        ...createCallbacks(),
        onMoveKanbanTask: vi.fn().mockResolvedValue(null),
        onAddKanbanTask: rejectOnStale(),
        onAddKanbanColumn: vi.fn().mockResolvedValue(null),
        onPatchStructuredSection: vi.fn().mockResolvedValue(null),
        onPatchTable: rejectOnStale()
      };

      render(
        <DocumentEditor
          ref={editorRef}
          sessionId="sess-inline-rev-collision"
          revision={5}
          document={doc}
          uiState={
            new DocumentUIState({
              activeLens: LensKind.LensDocument,
              sectionLenses: { "kanban#0": "kanban", "table#0": "cards" }
            })
          }
          renderInlineCards={(slotProps) => (
            <CardDashboardSurface
              ref={slotProps.surfaceRef}
              mode="inline"
              scopeSourceKey={slotProps.sourceKey}
              {...slotProps}
            />
          )}
          renderInlineKanban={(slotProps) => (
            <KanbanBoardSurface
              ref={slotProps.surfaceRef}
              mode="inline"
              {...slotProps}
            />
          )}
          {...callbacks}
        />
      );

      // 1. Open CardDetailDrawer in Inline Cards and make a pending edit without blurring
      const cardBtn = screen
        .getByTestId("dashboard-card-table#0:row#0")
        .querySelector("button")!;
      fireEvent.click(cardBtn);
      await waitFor(() => {
        expect(screen.getByTestId("card-detail-drawer")).toBeInTheDocument();
      });
      fireEvent.change(screen.getByTestId("card-drawer-attr-val-0"), {
        target: { value: "Hoàn thành" }
      });

      // 2. Open + Thêm thẻ composer in Inline Kanban and type a draft task
      fireEvent.click(screen.getByTestId("kanban-add-task-btn-0"));
      fireEvent.change(screen.getByTestId("kanban-add-task-input-0"), {
        target: { value: "Task mới đang gõ" }
      });

      // 3. Flush both active inline surfaces concurrently
      await act(async () => {
        await editorRef.current?.flush();
      });

      expect(serverRev).toBe(7);
    });
  });
});
