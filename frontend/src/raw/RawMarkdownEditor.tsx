import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef
} from "react";
import { Annotation, Compartment, EditorState, type Extension } from "@codemirror/state";
import {
  EditorView,
  drawSelection,
  highlightActiveLine,
  highlightActiveLineGutter,
  keymap,
  lineNumbers
} from "@codemirror/view";
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands";
import { markdown } from "@codemirror/lang-markdown";
import { defaultHighlightStyle, syntaxHighlighting } from "@codemirror/language";
import { useClipboardImagePaste } from "../editor/useClipboardImagePaste.ts";

const externalSyncAnnotation = Annotation.define<boolean>();

export interface RawMarkdownEditorHandle {
  flush: () => Promise<void>;
  insertTextAtCursor: (text: string) => void;
  focus: () => void;
}

export interface RawMarkdownEditorProps {
  sessionId: string;
  revision: number;
  rawMarkdown: string;
  readOnly?: boolean;
  debounceMs?: number;
  onCommitRawMarkdown: (
    sessionId: string,
    baseRev: number,
    rawMarkdown: string
  ) => Promise<number | void>;
  onPasteClipboardImage?: (
    sessionId: string,
    base64Data: string,
    mimeType: string
  ) => Promise<string>;
  onPasteError?: (err: Error) => void;
}

function clipboardHasImage(clipboardData: DataTransfer | null): boolean {
  if (!clipboardData) return false;
  if (clipboardData.items && clipboardData.items.length > 0) {
    for (let i = 0; i < clipboardData.items.length; i++) {
      if (clipboardData.items[i].type.startsWith("image/")) {
        return true;
      }
    }
  }
  if (clipboardData.files && clipboardData.files.length > 0) {
    for (let i = 0; i < clipboardData.files.length; i++) {
      if (clipboardData.files[i].type.startsWith("image/")) {
        return true;
      }
    }
  }
  return false;
}

export const RawMarkdownEditor = forwardRef<
  RawMarkdownEditorHandle,
  RawMarkdownEditorProps
>(function RawMarkdownEditor(
  {
    sessionId,
    revision,
    rawMarkdown,
    readOnly = false,
    debounceMs = 300,
    onCommitRawMarkdown,
    onPasteClipboardImage,
    onPasteError
  },
  ref
) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const viewRef = useRef<EditorView | null>(null);
  const readOnlyCompartmentRef = useRef<Compartment>(new Compartment());

  const sessionIdRef = useRef(sessionId);
  const revisionMapRef = useRef<Map<string, number>>(new Map([[sessionId, revision]]));
  const committedMapRef = useRef<Map<string, string>>(new Map([[sessionId, rawMarkdown]]));
  const dirtyPendingRef = useRef(false);
  const timerRef = useRef<number | null>(null);
  const commitQueueRef = useRef<Promise<void>>(Promise.resolve());
  const onCommitRef = useRef(onCommitRawMarkdown);
  const debounceMsRef = useRef(debounceMs);

  onCommitRef.current = onCommitRawMarkdown;
  debounceMsRef.current = debounceMs;

  const insertTextAtSelection = useCallback((text: string) => {
    const view = viewRef.current;
    if (!view || view.state.readOnly) {
      return;
    }
    const { from, to } = view.state.selection.main;
    view.dispatch({
      changes: { from, to, insert: text },
      selection: { anchor: from + text.length }
    });
    view.focus();
  }, []);

  useClipboardImagePaste({
    sessionId,
    readOnly,
    containerRef: hostRef,
    onPasteImage: onPasteClipboardImage,
    onInsertMarkdown: insertTextAtSelection,
    onError: onPasteError
  });

  const clearTimer = () => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
  };

  const enqueueCommit = (
    targetSessionId: string,
    textToCommit: string
  ): Promise<void> => {
    const run = commitQueueRef.current.then(async () => {
      const prevCommitted = committedMapRef.current.get(targetSessionId);
      if (textToCommit === prevCommitted) {
        if (sessionIdRef.current === targetSessionId) {
          dirtyPendingRef.current = false;
        }
        return;
      }
      const baseRev = revisionMapRef.current.get(targetSessionId) ?? 1;
      const nextRev = await onCommitRef.current(
        targetSessionId,
        baseRev,
        textToCommit
      );
      if (typeof nextRev !== "number") {
        if (sessionIdRef.current === targetSessionId) {
          dirtyPendingRef.current = true;
        }
        throw new Error("Failed to commit raw markdown changes");
      }
      committedMapRef.current.set(targetSessionId, textToCommit);
      if (nextRev > baseRev) {
        revisionMapRef.current.set(targetSessionId, nextRev);
      }
      if (sessionIdRef.current === targetSessionId) {
        const currentDoc = viewRef.current?.state.doc.toString();
        dirtyPendingRef.current = currentDoc !== undefined && currentDoc !== textToCommit;
      }
    });
    commitQueueRef.current = run.catch(() => {
      // Keep queue unbroken for subsequent edits while allowing flush() callers to catch failure.
    });
    return run;
  };

  const flushCurrent = async (): Promise<void> => {
    clearTimer();
    const view = viewRef.current;
    const activeId = sessionIdRef.current;
    if (!view) {
      await commitQueueRef.current;
      return;
    }
    const text = view.state.doc.toString();
    if (!dirtyPendingRef.current && text === committedMapRef.current.get(activeId)) {
      await commitQueueRef.current;
      return;
    }
    if (text === committedMapRef.current.get(activeId)) {
      dirtyPendingRef.current = false;
      await commitQueueRef.current;
      return;
    }
    await enqueueCommit(activeId, text);
  };

  const buildExtensions = (isReadOnly: boolean): Extension[] => [
    lineNumbers(),
    highlightActiveLineGutter(),
    highlightActiveLine(),
    drawSelection(),
    history(),
    markdown(),
    syntaxHighlighting(defaultHighlightStyle, { fallback: true }),
    EditorView.lineWrapping,
    keymap.of([indentWithTab, ...defaultKeymap, ...historyKeymap]),
    readOnlyCompartmentRef.current.of([
      EditorState.readOnly.of(isReadOnly),
      EditorView.editable.of(!isReadOnly)
    ]),
    EditorView.updateListener.of((update) => {
      if (!update.docChanged) {
        return;
      }
      const isExternal = update.transactions.some((tr) =>
        tr.annotation(externalSyncAnnotation)
      );
      if (isExternal) {
        return;
      }

      const activeId = sessionIdRef.current;
      const currentText = update.state.doc.toString();
      if (currentText === committedMapRef.current.get(activeId)) {
        dirtyPendingRef.current = false;
        clearTimer();
        return;
      }

      dirtyPendingRef.current = true;
      clearTimer();
      timerRef.current = window.setTimeout(() => {
        timerRef.current = null;
        const latestView = viewRef.current;
        if (!latestView || sessionIdRef.current !== activeId) {
          return;
        }
        const latestText = latestView.state.doc.toString();
        void enqueueCommit(activeId, latestText);
      }, debounceMsRef.current);
    }),
    EditorView.domEventHandlers({
      blur: () => {
        void flushCurrent();
      },
      paste: (event) => {
        if (clipboardHasImage(event.clipboardData)) {
          event.preventDefault();
          return true;
        }
        return false;
      }
    })
  ];

  const createFreshState = (docText: string, isReadOnly: boolean): EditorState => {
    return EditorState.create({
      doc: docText,
      extensions: buildExtensions(isReadOnly)
    });
  };

  useImperativeHandle(
    ref,
    () => ({
      flush: flushCurrent,
      insertTextAtCursor: insertTextAtSelection,
      focus: () => {
        viewRef.current?.focus();
      }
    }),
    []
  );

  // Mount CodeMirror 6 once; clean up on unmount.
  useEffect(() => {
    const host = hostRef.current;
    if (!host) {
      return;
    }

    const view = new EditorView({
      state: createFreshState(rawMarkdown, readOnly),
      parent: host
    });
    viewRef.current = view;
    sessionIdRef.current = sessionId;
    revisionMapRef.current.set(sessionId, revision);
    committedMapRef.current.set(sessionId, rawMarkdown);
    dirtyPendingRef.current = false;

    return () => {
      clearTimer();
      if (dirtyPendingRef.current && viewRef.current) {
        const activeId = sessionIdRef.current;
        const text = viewRef.current.state.doc.toString();
        if (text !== committedMapRef.current.get(activeId)) {
          void enqueueCommit(activeId, text);
        }
      }
      view.destroy();
      viewRef.current = null;
    };
    // Intentionally mount once; subsequent sessionId/rawMarkdown/readOnly changes
    // are handled by dedicated effects below without tearing down the view.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Keep readOnly compartment synchronized.
  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;
    view.dispatch({
      annotations: externalSyncAnnotation.of(true),
      effects: readOnlyCompartmentRef.current.reconfigure([
        EditorState.readOnly.of(readOnly),
        EditorView.editable.of(!readOnly)
      ])
    });
  }, [readOnly]);

  // Synchronize external session/document changes without emitting ReplaceRawMarkdown.
  useEffect(() => {
    const view = viewRef.current;
    if (!view) return;

    const sessionChanged = sessionId !== sessionIdRef.current;
    if (sessionChanged) {
      const prevSessionId = sessionIdRef.current;
      const prevDirty = dirtyPendingRef.current;
      const prevText = view.state.doc.toString();
      clearTimer();
      if (prevDirty && prevText !== committedMapRef.current.get(prevSessionId)) {
        void enqueueCommit(prevSessionId, prevText);
      }

      sessionIdRef.current = sessionId;
      revisionMapRef.current.set(sessionId, revision);
      committedMapRef.current.set(sessionId, rawMarkdown);
      dirtyPendingRef.current = false;
      view.setState(createFreshState(rawMarkdown, readOnly));
      return;
    }

    revisionMapRef.current.set(sessionId, revision);
    const editorText = view.state.doc.toString();

    if (rawMarkdown === editorText) {
      committedMapRef.current.set(sessionId, rawMarkdown);
      return;
    }

    // External update (session:reloaded, ConflictReloadFromDisk, Go Undo/Redo, or another window):
    // Replace EditorState cleanly so stale local history cannot clobber disk reload.
    clearTimer();
    committedMapRef.current.set(sessionId, rawMarkdown);
    dirtyPendingRef.current = false;
    view.setState(createFreshState(rawMarkdown, readOnly));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sessionId, revision, rawMarkdown]);

  return (
    <div
      className="mdui-raw-container"
      data-testid="raw-markdown-editor"
      data-session-id={sessionId}
      ref={hostRef}
    />
  );
});
