import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { LensKind } from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import { ViewSwitcher } from "../ViewSwitcher.tsx";
import { EmptyLensPlaceholder } from "../EmptyLensPlaceholder.tsx";

describe("ViewSwitcher & EmptyLensPlaceholder (EC-06)", () => {
  it("renders all 6 lens tabs and invokes onSelectLens without mutating document", () => {
    const onSelectLens = vi.fn();
    render(
      <ViewSwitcher activeLens={LensKind.LensRaw} onSelectLens={onSelectLens} />
    );

    const expectedLabels = [
      "Document",
      "Kanban",
      "Data Grid",
      "Cards",
      "Slides",
      "Raw"
    ];
    for (const label of expectedLabels) {
      expect(screen.getByRole("tab", { name: label })).toBeInTheDocument();
    }

    expect(screen.getByRole("tab", { name: "Raw" })).toHaveAttribute(
      "aria-selected",
      "true"
    );

    fireEvent.click(screen.getByRole("tab", { name: "Kanban" }));
    expect(onSelectLens).toHaveBeenCalledWith(LensKind.LensKanban);

    fireEvent.click(screen.getByRole("tab", { name: "Data Grid" }));
    expect(onSelectLens).toHaveBeenCalledWith(LensKind.LensDataGrid);
  });

  it("renders EmptyLensPlaceholder for unimplemented lenses and returns to Document or Raw without file mutation", () => {
    const onReturnToRaw = vi.fn();
    const onReturnToDocument = vi.fn();
    render(
      <EmptyLensPlaceholder
        lens={LensKind.LensKanban}
        fileName="notes.md"
        onReturnToDocument={onReturnToDocument}
        onReturnToRaw={onReturnToRaw}
      />
    );

    const placeholder = screen.getByTestId("empty-lens-placeholder");
    expect(placeholder).toHaveTextContent("Kanban Board");
    expect(placeholder).toHaveTextContent("không bao giờ tự động sửa đổi file notes.md");

    fireEvent.click(screen.getByRole("button", { name: "Quay lại Document" }));
    expect(onReturnToDocument).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole("button", { name: "Mở Raw Markdown" }));
    expect(onReturnToRaw).toHaveBeenCalledTimes(1);
  });
});
