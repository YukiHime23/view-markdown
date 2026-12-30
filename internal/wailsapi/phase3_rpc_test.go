package wailsapi_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/session"
	"github.com/antigravity/mdui/internal/sidecar"
	"github.com/antigravity/mdui/internal/wailsapi"
)

func findHeadingID(doc *mdscan.ParsedDocument, level int, title string) mdscan.BlockID {
	for _, b := range doc.Blocks {
		if b.Kind == mdscan.BlockKindHeading && b.Heading != nil && b.Heading.Level == level && b.Heading.Text == title {
			return b.ID
		}
	}
	return ""
}

func findTaskID(doc *mdscan.ParsedDocument, substr string) mdscan.BlockID {
	for _, b := range doc.Blocks {
		if b.List == nil {
			continue
		}
		for _, item := range b.List.TaskItems {
			if strings.Contains(item.Text, substr) {
				return item.ID
			}
		}
	}
	return ""
}

func TestSessionServicePhase3RPCs(t *testing.T) {
	ctx := context.Background()
	files, _, sessSvc, _ := newTestHarness(t)

	docPath := filepath.Join(t.TempDir(), "phase3-rpc.md")
	initial := strings.Join([]string{
		"---",
		"# Keep YAML comment",
		"title: \"Phase 3 RPCs\"",
		"---",
		"",
		"# Slide 1: Kanban",
		"",
		"## Todo",
		"",
		"Header note Todo.",
		"",
		"- [ ] Task Alpha",
		"  - [ ] Subtask A1",
		"",
		"Footer note Todo.",
		"",
		"## Doing",
		"",
		"Header note Doing.",
		"",
		"* [ ] Task Beta",
		"",
		"Footer note Doing.",
		"",
		"---",
		"",
		"# Slide 2: Services",
		"",
		"### Auth Service",
		"",
		"- **Owner**: Team Core",
		"- **Tier**: P0",
		"",
		"Auth body text.",
		"",
		"### Billing Service",
		"",
		"- **Owner**: Team Fin",
		"",
		"Billing body text.",
		"",
		"---",
		"",
		"# Slide 3: Summary",
		"",
		"Final notes.",
	}, "\n") + "\n"

	files.SeedFile(docPath, []byte(initial))

	dto, err := sessSvc.OpenFile(ctx, docPath, "win-main")
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}

	// 0. UpdateUIState with CardViews & KanbanHeadingLv does NOT set Dirty=true (I1).
	ui, err := sessSvc.UpdateUIState(ctx, dto.SessionID, sidecar.UIStatePatch{
		KanbanHeadingLv: ptrInt(2),
		CardViews: map[string]sidecar.CardViewConfig{
			"sections#0": {
				SearchQuery: "auth",
				AttributeFilters: map[string][]string{
					"Owner": {"Team Core"},
					"Empty": {},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("UpdateUIState: %v", err)
	}
	if ui.KanbanHeadingLv != 2 || ui.CardViews["sections#0"].SearchQuery != "auth" {
		t.Fatalf("unexpected UIState after UpdateUIState: %+v", ui)
	}
	if _, hasEmpty := ui.CardViews["sections#0"].AttributeFilters["Empty"]; hasEmpty {
		t.Fatal("expected empty AttributeFilters slice to be pruned by UpdateUIState")
	}

	// 1. AddKanbanTask
	todoID := findHeadingID(dto.Document, 2, "Todo")
	doingID := findHeadingID(dto.Document, 2, "Doing")
	dto, err = sessSvc.AddKanbanTask(ctx, dto.SessionID, dto.Revision, wailsapi.KanbanAddTaskRequest{
		TargetHeadingBlockID: todoID,
		Title:                "Task Gamma",
		TargetIndex:          -1,
		HeadingLevel:         2,
	})
	if err != nil {
		t.Fatalf("AddKanbanTask: %v", err)
	}
	if !strings.Contains(dto.RawMarkdown, "- [ ] Task Alpha\n  - [ ] Subtask A1\n- [ ] Task Gamma\n\nFooter note Todo.") {
		t.Fatalf("AddKanbanTask did not insert cleanly between tasks and footer note:\n%s", dto.RawMarkdown)
	}

	// 2. MoveKanbanTask (with explicit HeadingLevel: 2)
	gammaID := findTaskID(dto.Document, "Task Gamma")
	doingID = findHeadingID(dto.Document, 2, "Doing")
	dto, err = sessSvc.MoveKanbanTask(ctx, dto.SessionID, dto.Revision, wailsapi.KanbanMoveRequest{
		TaskBlockID:          gammaID,
		TargetHeadingBlockID: doingID,
		TargetIndex:          0,
		HeadingLevel:         2,
	})
	if err != nil {
		t.Fatalf("MoveKanbanTask: %v", err)
	}
	if !strings.Contains(dto.RawMarkdown, "Header note Doing.\n\n* [ ] Task Gamma\n* [ ] Task Beta\n\nFooter note Doing.") {
		t.Fatalf("MoveKanbanTask did not preserve notes or target list mark:\n%s", dto.RawMarkdown)
	}

	// 3. AddKanbanColumn
	doingID = findHeadingID(dto.Document, 2, "Doing")
	dto, err = sessSvc.AddKanbanColumn(ctx, dto.SessionID, dto.Revision, wailsapi.KanbanAddColumnRequest{
		AfterHeadingBlockID: doingID,
		Level:               2,
		Title:               "Done",
	})
	if err != nil {
		t.Fatalf("AddKanbanColumn: %v", err)
	}
	if !strings.Contains(dto.RawMarkdown, "Footer note Doing.\n\n## Done\n\n---") {
		t.Fatalf("AddKanbanColumn did not insert before thematic break:\n%s", dto.RawMarkdown)
	}

	// 4. PatchStructuredSection
	authID := findHeadingID(dto.Document, 3, "Auth Service")
	newAuthTitle := "Auth Service v2"
	newBody := "Updated Auth body."
	newKVs := []mdpatch.SectionKeyValueEntry{
		{Key: "Owner", Value: "Team Platform"},
		{Key: "Tier", Value: "P0"},
	}
	dto, err = sessSvc.PatchStructuredSection(ctx, dto.SessionID, dto.Revision, wailsapi.StructuredSectionPatchRequest{
		HeadingBlockID: authID,
		Title:          &newAuthTitle,
		KeyValues:      &newKVs,
		BodyMarkdown:   &newBody,
	})
	if err != nil {
		t.Fatalf("PatchStructuredSection: %v", err)
	}
	if !strings.Contains(dto.RawMarkdown, "### Auth Service v2\n\n- **Owner**: Team Platform\n- **Tier**: P0\n\nUpdated Auth body.") {
		t.Fatalf("PatchStructuredSection did not patch expected lines:\n%s", dto.RawMarkdown)
	}
	if !strings.Contains(dto.RawMarkdown, "### Billing Service\n\n- **Owner**: Team Fin\n\nBilling body text.") {
		t.Fatalf("PatchStructuredSection altered untouched sibling Billing Service:\n%s", dto.RawMarkdown)
	}

	// 5. ReorderSlides
	if len(dto.Document.Slides) != 3 {
		t.Fatalf("expected 3 slides, got %d", len(dto.Document.Slides))
	}
	dto, err = sessSvc.ReorderSlides(ctx, dto.SessionID, dto.Revision, []int{2, 0, 1})
	if err != nil {
		t.Fatalf("ReorderSlides: %v", err)
	}
	if dto.Document.Slides[0].Title != "Slide 3: Summary" ||
		dto.Document.Slides[1].Title != "Slide 1: Kanban" ||
		dto.Document.Slides[2].Title != "Slide 2: Services" {
		t.Fatalf("unexpected slide order after ReorderSlides: %+v", dto.Document.Slides)
	}
	if !strings.Contains(dto.RawMarkdown, "# Keep YAML comment") {
		t.Fatal("ReorderSlides lost YAML frontmatter comment")
	}

	// 6. InsertSlide
	dto, err = sessSvc.InsertSlide(ctx, dto.SessionID, dto.Revision, wailsapi.SlideInsertRequest{
		AfterSlideIndex: 0,
		ContentMarkdown: "# Inserted Slide\n\nMiddle content.",
	})
	if err != nil {
		t.Fatalf("InsertSlide: %v", err)
	}
	if len(dto.Document.Slides) != 4 || dto.Document.Slides[1].Title != "Inserted Slide" {
		t.Fatalf("unexpected slides after InsertSlide: %+v", dto.Document.Slides)
	}

	// 7. DeleteSlide + ErrCannotDeleteLastSlide + stale baseRev ErrRevisionMismatch
	if _, err := sessSvc.DeleteSlide(ctx, dto.SessionID, dto.Revision-1, 0); !errors.Is(err, session.ErrRevisionMismatch) {
		t.Fatalf("stale baseRev on DeleteSlide: got %v, want ErrRevisionMismatch", err)
	}

	for len(dto.Document.Slides) > 1 {
		dto, err = sessSvc.DeleteSlide(ctx, dto.SessionID, dto.Revision, 0)
		if err != nil {
			t.Fatalf("DeleteSlide(0) failed: %v", err)
		}
	}
	if _, err := sessSvc.DeleteSlide(ctx, dto.SessionID, dto.Revision, 0); !errors.Is(err, mdpatch.ErrCannotDeleteLastSlide) {
		t.Fatalf("DeleteSlide on last remaining slide: got %v, want ErrCannotDeleteLastSlide", err)
	}
}

func ptrInt(v int) *int {
	return &v
}
