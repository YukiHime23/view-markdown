import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { LensKind } from "../../../bindings/github.com/antigravity/mdui/internal/sidecar/models.js";
import { LENS_OPTIONS, ViewSwitcher } from "../ViewSwitcher.tsx";

describe("ViewSwitcher (Phase 3 — 6 Implemented Lenses & Availability Indicators)", () => {
  it("marks all 6 lens options as implemented, keeps all tabs clickable, and invokes onSelectLens", () => {
    const onSelectLens = vi.fn();
    render(
      <ViewSwitcher activeLens={LensKind.LensRaw} onSelectLens={onSelectLens} />
    );

    expect(LENS_OPTIONS).toHaveLength(6);
    expect(LENS_OPTIONS.every((opt) => opt.implemented)).toBe(true);

    const expectedLabels = [
      "Document",
      "Kanban",
      "Data Grid",
      "Cards",
      "Slides",
      "Raw"
    ];
    for (const label of expectedLabels) {
      const tab = screen.getByRole("tab", { name: label });
      expect(tab).toBeInTheDocument();
      expect(tab).toBeEnabled();
      expect(tab).toHaveClass("is-implemented");
    }

    expect(screen.getByRole("tab", { name: "Raw" })).toHaveAttribute(
      "aria-selected",
      "true"
    );

    fireEvent.click(screen.getByRole("tab", { name: "Kanban" }));
    expect(onSelectLens).toHaveBeenCalledWith(LensKind.LensKanban);

    fireEvent.click(screen.getByRole("tab", { name: "Data Grid" }));
    expect(onSelectLens).toHaveBeenCalledWith(LensKind.LensDataGrid);

    fireEvent.click(screen.getByRole("tab", { name: "Cards" }));
    expect(onSelectLens).toHaveBeenCalledWith(LensKind.LensCards);

    fireEvent.click(screen.getByRole("tab", { name: "Slides" }));
    expect(onSelectLens).toHaveBeenCalledWith(LensKind.LensSlides);
  });

  it("applies .has-structure and .no-structure availability classes while keeping all tabs clickable (EC-06)", () => {
    const onSelectLens = vi.fn();
    render(
      <ViewSwitcher
        activeLens={LensKind.LensDocument}
        availability={{
          hasTables: false,
          hasKanbanTasks: true,
          hasCardSources: false,
          slideCount: 3,
          hasFrontmatter: false
        }}
        onSelectLens={onSelectLens}
      />
    );

    expect(screen.getByRole("tab", { name: "Document" })).toHaveClass("has-structure");
    expect(screen.getByRole("tab", { name: "Raw" })).toHaveClass("has-structure");
    expect(screen.getByRole("tab", { name: "Kanban" })).toHaveClass("has-structure");
    expect(screen.getByRole("tab", { name: "Slides" })).toHaveClass("has-structure");

    const dataGridTab = screen.getByRole("tab", { name: "Data Grid" });
    const cardsTab = screen.getByRole("tab", { name: "Cards" });
    expect(dataGridTab).toHaveClass("no-structure");
    expect(cardsTab).toHaveClass("no-structure");
    expect(dataGridTab).toBeEnabled();
    expect(cardsTab).toBeEnabled();

    // Clicking a no-structure tab still navigates so EmptyLensState (EC-06) can render.
    fireEvent.click(cardsTab);
    expect(onSelectLens).toHaveBeenCalledWith(LensKind.LensCards);
  });
});
