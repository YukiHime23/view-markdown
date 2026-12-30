import { createRef } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import { EditorView } from "@codemirror/view";
import { undo } from "@codemirror/commands";
import {
  RawMarkdownEditor,
  type RawMarkdownEditorHandle
} from "../RawMarkdownEditor.tsx";

describe("RawMarkdownEditor (I2 / EC-03 docChanged-only sync)", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("does NOT call onCommitRawMarkdown on initial mount, tab switch, or external reload", async () => {
    const onCommit = vi.fn().mockResolvedValue(2);

    const { rerender } = render(
      <RawMarkdownEditor
        sessionId="sess-1"
        revision={1}
        rawMarkdown={"# Initial\nHello Tiếng Việt Ệ Ổ Ắ 👨‍👩‍👧‍👦"}
        onCommitRawMarkdown={onCommit}
      />
    );

    await act(async () => {
      vi.advanceTimersByTime(1000);
    });
    expect(onCommit).not.toHaveBeenCalled();

    // Tab switch to sess-2
    rerender(
      <RawMarkdownEditor
        sessionId="sess-2"
        revision={5}
        rawMarkdown={"# Second Tab\nContent"}
        onCommitRawMarkdown={onCommit}
      />
    );

    await act(async () => {
      vi.advanceTimersByTime(1000);
    });
    expect(onCommit).not.toHaveBeenCalled();

    // External reload on sess-2 (e.g., session:reloaded or ConflictReloadFromDisk)
    rerender(
      <RawMarkdownEditor
        sessionId="sess-2"
        revision={6}
        rawMarkdown={"# Reloaded from disk"}
        onCommitRawMarkdown={onCommit}
      />
    );

    await act(async () => {
      vi.advanceTimersByTime(1000);
    });
    expect(onCommit).not.toHaveBeenCalled();

    const cmContent = screen.getByTestId("raw-markdown-editor").querySelector(".cm-content");
    expect(cmContent?.textContent).toContain("# Reloaded from disk");
  });

  it("syncs user docChanged edits after debounce and flushes immediately on flush()", async () => {
    const onCommit = vi.fn().mockResolvedValue(2);
    const ref = createRef<RawMarkdownEditorHandle>();

    render(
      <RawMarkdownEditor
        ref={ref}
        sessionId="sess-1"
        revision={1}
        rawMarkdown={"# Start"}
        debounceMs={300}
        onCommitRawMarkdown={onCommit}
      />
    );

    const cmDom = screen
      .getByTestId("raw-markdown-editor")
      .querySelector(".cm-editor") as HTMLElement;
    const view = EditorView.findFromDOM(cmDom);
    expect(view).not.toBeNull();

    // Simulate user typing into CodeMirror
    act(() => {
      view!.dispatch({
        changes: { from: view!.state.doc.length, insert: "\nUser line" }
      });
    });

    // Not committed before 300ms
    expect(onCommit).not.toHaveBeenCalled();

    await act(async () => {
      vi.advanceTimersByTime(310);
    });

    expect(onCommit).toHaveBeenCalledTimes(1);
    expect(onCommit).toHaveBeenCalledWith("sess-1", 1, "# Start\nUser line");

    // Simulate second edit and immediate flush() (e.g., Ctrl+S)
    act(() => {
      view!.dispatch({
        changes: { from: view!.state.doc.length, insert: "\nSecond" }
      });
    });
    expect(onCommit).toHaveBeenCalledTimes(1);

    await act(async () => {
      await ref.current?.flush();
    });

    expect(onCommit).toHaveBeenCalledTimes(2);
    expect(onCommit).toHaveBeenLastCalledWith(
      "sess-1",
      2,
      "# Start\nUser line\nSecond"
    );
  });

  it("resets stale local CodeMirror history when external reload replaces content", async () => {
    const onCommit = vi.fn().mockResolvedValue(2);

    const { rerender } = render(
      <RawMarkdownEditor
        sessionId="sess-1"
        revision={1}
        rawMarkdown={"Original"}
        debounceMs={300}
        onCommitRawMarkdown={onCommit}
      />
    );

    const cmDom = screen
      .getByTestId("raw-markdown-editor")
      .querySelector(".cm-editor") as HTMLElement;
    const view = EditorView.findFromDOM(cmDom)!;

    // User makes a local edit
    act(() => {
      view.dispatch({
        changes: { from: 0, to: view.state.doc.length, insert: "Stale local draft" }
      });
    });

    // External reload arrives (e.g. ConflictReloadFromDisk)
    rerender(
      <RawMarkdownEditor
        sessionId="sess-1"
        revision={2}
        rawMarkdown={"Fresh disk content"}
        debounceMs={300}
        onCommitRawMarkdown={onCommit}
      />
    );

    // Attempting local CM6 undo must NOT revert to "Stale local draft"
    let undone = false;
    act(() => {
      undone = undo(view);
    });
    expect(undone).toBe(false);
    expect(view.state.doc.toString()).toBe("Fresh disk content");
  });

  it("does NOT mark text committed when onCommit fails and retries on subsequent flush()", async () => {
    const onCommit = vi
      .fn()
      .mockRejectedValueOnce(new Error("revision mismatch"))
      .mockResolvedValueOnce(undefined)
      .mockResolvedValueOnce(3);
    const ref = createRef<RawMarkdownEditorHandle>();

    render(
      <RawMarkdownEditor
        ref={ref}
        sessionId="sess-1"
        revision={1}
        rawMarkdown={"Initial"}
        debounceMs={300}
        onCommitRawMarkdown={onCommit}
      />
    );

    const cmDom = screen
      .getByTestId("raw-markdown-editor")
      .querySelector(".cm-editor") as HTMLElement;
    const view = EditorView.findFromDOM(cmDom)!;

    act(() => {
      view.dispatch({
        changes: { from: view.state.doc.length, insert: "\nUnsaved edit" }
      });
    });

    // Debounced commit fails (rejected error)
    await act(async () => {
      vi.advanceTimersByTime(310);
    });
    expect(onCommit).toHaveBeenCalledTimes(1);

    // Subsequent flush() must retry and reject when onCommit returns undefined
    let caught: unknown;
    await act(async () => {
      try {
        await ref.current!.flush();
      } catch (err) {
        caught = err;
      }
    });
    expect(caught).toBeInstanceOf(Error);
    expect(onCommit).toHaveBeenCalledTimes(2);

    // Next flush() retries again and succeeds with revision 3
    await act(async () => {
      await ref.current!.flush();
    });
    expect(onCommit).toHaveBeenCalledTimes(3);
    expect(onCommit).toHaveBeenLastCalledWith("sess-1", 1, "Initial\nUnsaved edit");
  });
});
