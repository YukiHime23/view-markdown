import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import {
  ConflictAction,
  DiffPayload
} from "../../../bindings/github.com/antigravity/mdui/internal/session/models.js";
import { ConflictBanner, OrphanedBanner } from "../ConflictBanner.tsx";
import { DiffModal } from "../DiffModal.tsx";

describe("ConflictBanner, DiffModal & OrphanedBanner", () => {
  it("renders 3 conflict resolution actions with exact ConflictAction enums", () => {
    const onResolve = vi.fn();
    render(
      <ConflictBanner
        fileName="roadmap.md"
        externalSha256="abcdef1234567890"
        onResolve={onResolve}
      />
    );

    expect(screen.getByTestId("conflict-banner")).toHaveTextContent("roadmap.md");

    fireEvent.click(screen.getByRole("button", { name: "Nạp lại từ đĩa" }));
    expect(onResolve).toHaveBeenLastCalledWith(ConflictAction.ConflictReloadFromDisk);

    fireEvent.click(screen.getByRole("button", { name: "Ghi đè lên đĩa" }));
    expect(onResolve).toHaveBeenLastCalledWith(ConflictAction.ConflictOverwriteDisk);

    fireEvent.click(screen.getByRole("button", { name: "Xem Diff" }));
    expect(onResolve).toHaveBeenLastCalledWith(ConflictAction.ConflictInspectDiff);

    expect(onResolve).toHaveBeenCalledTimes(3);
  });

  it("renders read-only side-by-side DiffModal with disk and memory content and hashes", () => {
    const onClose = vi.fn();
    const onResolve = vi.fn();
    const diff = new DiffPayload({
      sessionId: "sess-1",
      diskContent: "# Disk version\nLine 2",
      memoryContent: "# RAM draft\nLine 2 edited",
      diskSha256: "11112222333344445555",
      memorySha256: "aaaaaabbbbbbccccccdd"
    });

    render(
      <DiffModal
        fileName="roadmap.md"
        diff={diff}
        onClose={onClose}
        onResolve={onResolve}
      />
    );

    const modal = screen.getByTestId("diff-modal");
    expect(modal).toHaveTextContent("# Disk version");
    expect(modal).toHaveTextContent("# RAM draft");
    expect(modal).toHaveTextContent("111122223333");
    expect(modal).toHaveTextContent("aaaaaabbbbbb");

    fireEvent.click(screen.getAllByRole("button", { name: "Đóng" })[0]);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("renders OrphanedBanner with recovery guidance", () => {
    const onSaveRestore = vi.fn();
    render(<OrphanedBanner fileName="lost.md" onSaveRestore={onSaveRestore} />);

    const banner = screen.getByTestId("orphaned-banner");
    expect(banner).toHaveTextContent("File đã bị xóa/di chuyển ngoài đĩa");
    fireEvent.click(screen.getByRole("button", { name: /Khôi phục file/i }));
    expect(onSaveRestore).toHaveBeenCalledTimes(1);
  });
});
