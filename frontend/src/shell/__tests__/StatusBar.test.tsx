import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { FileStyle } from "../../../bindings/github.com/antigravity/mdui/internal/mdscan/models.js";
import { SessionViewDTO } from "../../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import {
  DocumentUIState,
  LensKind
} from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import { StatusBar } from "../StatusBar.tsx";

function makeSession(overrides: Partial<SessionViewDTO> = {}): SessionViewDTO {
  return new SessionViewDTO({
    sessionId: "sess-1",
    canonicalPath: "C:/docs/test.md",
    fileName: "test.md",
    revision: 3,
    dirty: false,
    orphaned: false,
    isLargeFile: false,
    hasUtf8Bom: false,
    autoSaveEnabled: false,
    subscriberCount: 1,
    style: new FileStyle({
      LineEnding: "\n",
      LFCount: 10,
      CRLFCount: 0,
      MixedLineEndings: false
    }),
    uiState: new DocumentUIState({
      activeLens: LensKind.LensRaw
    }),
    ...overrides
  });
}

describe("StatusBar", () => {
  it("displays LF, UTF-8, clean save state, and Sidecar-only pill", () => {
    render(
      <StatusBar session={makeSession()} activeLens={LensKind.LensRaw} />
    );

    expect(screen.getByTestId("status-save-state")).toHaveTextContent("Đã lưu");
    expect(screen.getByTestId("status-encoding")).toHaveTextContent("UTF-8");
    expect(screen.getByTestId("status-line-ending")).toHaveTextContent("LF");
    expect(screen.getByTestId("status-sidecar-pill")).toHaveTextContent("Sidecar-only");
    expect(screen.queryByTestId("status-orphaned-badge")).not.toBeInTheDocument();
    expect(screen.queryByTestId("status-large-file-badge")).not.toBeInTheDocument();
  });

  it("displays CRLF, UTF-8 BOM, dirty state, Large File badge, Orphaned badge, and toggles Auto-save", () => {
    const onToggleAutoSave = vi.fn();
    const session = makeSession({
      dirty: true,
      orphaned: true,
      isLargeFile: true,
      hasUtf8Bom: true,
      autoSaveEnabled: true,
      subscriberCount: 2,
      style: new FileStyle({
        LineEnding: "\r\n",
        LFCount: 0,
        CRLFCount: 25,
        MixedLineEndings: false
      })
    });

    render(
      <StatusBar
        session={session}
        activeLens={LensKind.LensRaw}
        onToggleAutoSave={onToggleAutoSave}
      />
    );

    expect(screen.getByTestId("status-save-state")).toHaveTextContent("Chưa lưu *");
    expect(screen.getByTestId("status-encoding")).toHaveTextContent("UTF-8 BOM");
    expect(screen.getByTestId("status-line-ending")).toHaveTextContent("CRLF");
    expect(screen.getByTestId("status-orphaned-badge")).toHaveTextContent("Orphaned");
    expect(screen.getByTestId("status-large-file-badge")).toHaveTextContent("Large File (> 5 MiB)");
    expect(screen.getByTestId("status-bar")).toHaveTextContent("2 cửa sổ đồng bộ");

    const autoBtn = screen.getByTestId("status-autosave-toggle");
    expect(autoBtn).toHaveTextContent("Auto-save ON");
    fireEvent.click(autoBtn);
    expect(onToggleAutoSave).toHaveBeenCalledWith(false);
  });

  it("displays Mixed (LF/CRLF) with LF/CRLF counts in tooltip without normalizing", () => {
    const session = makeSession({
      style: new FileStyle({
        LineEnding: "\n",
        LFCount: 12,
        CRLFCount: 4,
        MixedLineEndings: true
      })
    });

    render(<StatusBar session={session} activeLens={LensKind.LensRaw} />);

    const le = screen.getByTestId("status-line-ending");
    expect(le).toHaveTextContent("Mixed (LF/CRLF)");
    expect(le).toHaveAttribute("title", expect.stringContaining("LF=12, CRLF=4"));
  });
});
