package wailsapi_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/fsatomic"
	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/session"
	"github.com/antigravity/mdui/internal/sidecar"
	"github.com/antigravity/mdui/internal/testutil"
	"github.com/antigravity/mdui/internal/wailsapi"
)

func TestE2E_FiveLenses_DualWindowLiveSyncAndLosslessSave(t *testing.T) {
	fixturePath := filepath.Join(testutil.RepoRoot(t), "testdata", "fixtures", "sample-5lenses-e2e.md")
	fixtureBytes, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read sample-5lenses-e2e.md: %v", err)
	}

	cases := []struct {
		name   string
		hasBOM bool
		le     string
	}{
		{name: "Fixture_LF", hasBOM: false, le: "\n"},
		{name: "Fixture_BOM_CRLF", hasBOM: true, le: "\r\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runFiveLensesDualWindowE2E(t, fixtureBytes, tc.hasBOM, tc.le)
		})
	}
}

func runFiveLensesDualWindowE2E(t *testing.T, baseFixture []byte, hasBOM bool, le string) {
	t.Helper()
	ctx := context.Background()

	wsRoot := t.TempDir()
	stateDir := t.TempDir()
	docPath := filepath.Join(wsRoot, "e2e-5lenses.md")

	seed := bytes.ReplaceAll(baseFixture, []byte("\r\n"), []byte("\n"))
	if le == "\r\n" {
		seed = bytes.ReplaceAll(seed, []byte("\n"), []byte("\r\n"))
	}
	if hasBOM {
		seed = append([]byte{0xEF, 0xBB, 0xBF}, seed...)
	}
	if err := os.WriteFile(docPath, seed, 0o644); err != nil {
		t.Fatalf("write temp fixture: %v", err)
	}

	store, err := sidecar.OpenSQLite(ctx, stateDir, 5000)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	files := fsatomic.NewOSAtomicStore(0, 0)
	recorder := &e2eEventRecorder{}
	broadcaster := wailsapi.NewBroadcasterWithEmitter(recorder)
	cfg := &config.Config{
		AssetRelDir:      config.DefaultAssetRelDir,
		MaxRichFileBytes: config.DefaultMaxRichFileBytes,
		AutosaveDebounce: 50,
	}
	mgr := session.NewManager(cfg, files, store, broadcaster)
	t.Cleanup(func() {
		_ = mgr.CloseAll(context.Background())
		_ = store.Close()
	})
	sessSvc := wailsapi.NewSessionService(mgr)

	// Open in win-1 and win-2, and register WorkspaceRoot.
	dto1, err := sessSvc.OpenFile(ctx, docPath, "win-1")
	if err != nil {
		t.Fatalf("OpenFile win-1: %v", err)
	}
	dto2, err := sessSvc.OpenFile(ctx, docPath, "win-2")
	if err != nil {
		t.Fatalf("OpenFile win-2: %v", err)
	}
	if dto1.SessionID != dto2.SessionID || dto2.SubscriberCount != 2 {
		t.Fatalf("expected shared session with 2 subscribers, got id1=%s id2=%s count=%d",
			dto1.SessionID, dto2.SessionID, dto2.SubscriberCount)
	}
	if err := sessSvc.RegisterWorkspaceRoot(ctx, dto1.SessionID, wsRoot); err != nil {
		t.Fatalf("RegisterWorkspaceRoot: %v", err)
	}
	if dto1.HasUTF8BOM != hasBOM {
		t.Fatalf("HasUTF8BOM = %v, want %v", dto1.HasUTF8BOM, hasBOM)
	}

	// Simulate win-1 (Document/Kanban) and win-2 (Slides) holding independent local ActiveLens,
	// while Sidecar persists ActiveLens = LensCards.
	win1LocalLens := sidecar.LensDocument
	win2LocalLens := sidecar.LensSlides
	persistedLens := sidecar.LensCards
	if _, err := sessSvc.UpdateUIState(ctx, dto1.SessionID, sidecar.UIStatePatch{
		ActiveLens: &persistedLens,
	}); err != nil {
		t.Fatalf("set initial ActiveLens: %v", err)
	}

	// Helper to assert session:updated sync to win-2 without clobbering local lenses.
	assertSyncedUpdate := func(step string, prevRev uint64, next *session.SessionViewDTO) {
		t.Helper()
		if next.Revision != prevRev+1 {
			t.Fatalf("%s: expected revision %d, got %d", step, prevRev+1, next.Revision)
		}
		events := recorder.snapshot()
		var matched *session.SessionEvent
		for i := len(events) - 1; i >= 0; i-- {
			if events[i].name == "session:updated" && events[i].ev.SessionID == next.SessionID && events[i].ev.Revision == next.Revision {
				matched = &events[i].ev
				break
			}
		}
		if matched == nil {
			t.Fatalf("%s: missing session:updated event for rev %d", step, next.Revision)
		}
		payloadDTO, ok := matched.Payload.(*session.SessionViewDTO)
		if !ok || payloadDTO == nil {
			t.Fatalf("%s: unexpected payload type %T", step, matched.Payload)
		}
		if payloadDTO.UIState.ActiveLens != persistedLens {
			t.Fatalf("%s: sidecar ActiveLens clobbered: got %q, want %q", step, payloadDTO.UIState.ActiveLens, persistedLens)
		}
		if win1LocalLens != sidecar.LensDocument || win2LocalLens != sidecar.LensSlides {
			t.Fatalf("%s: window local activeLens unexpectedly modified", step)
		}
	}

	cur := dto2

	// 1. Lens 1 (Frontmatter): PatchFrontmatter preserving YAML # comments
	prevRev := cur.Revision
	cur, err = sessSvc.PatchFrontmatter(ctx, cur.SessionID, cur.Revision, wailsapi.FrontmatterPatchRequest{
		Upserts: []wailsapi.FrontmatterEntryDTO{
			{Key: "version", Kind: "number", Value: 2},
			{Key: "release", Kind: "string", Value: "v1.0"},
		},
	})
	if err != nil {
		t.Fatalf("Lens 1 PatchFrontmatter: %v", err)
	}
	assertSyncedUpdate("Lens1_PatchFrontmatter", prevRev, cur)
	if !strings.Contains(cur.RawMarkdown, "# Metadata chung cho E2E 5 Lenses") ||
		!strings.Contains(cur.RawMarkdown, "# keep-yaml-comment") ||
		!strings.Contains(cur.RawMarkdown, "release: v1.0") {
		t.Fatalf("Lens 1 failed to preserve YAML comments or apply upsert:\n%s", cur.RawMarkdown)
	}

	// 2. Lens 2 (Data Grid): Sidecar GridViews sort/filter + PatchTable cell edit + CommitRowOrder
	wantGridView := sidecar.GridViewConfig{
		Sort:          []sidecar.GridSortRule{{Column: "Task", Direction: "desc"}},
		Filters:       []sidecar.GridFilterRule{{Column: "Owner", Op: "eq", Value: "Backend"}},
		HiddenColumns: []string{"Status"},
	}
	if _, err := sessSvc.UpdateUIState(ctx, cur.SessionID, sidecar.UIStatePatch{
		GridViews: map[string]sidecar.GridViewConfig{"table#0": wantGridView},
	}); err != nil {
		t.Fatalf("Lens 2 UpdateUIState GridViews: %v", err)
	}
	tblBlk, ok := findBlockByKind(cur.Document, mdscan.BlockKindTable)
	if !ok {
		t.Fatal("Lens 2 missing table block")
	}
	prevRev = cur.Revision
	cur, err = sessSvc.PatchTable(ctx, cur.SessionID, cur.Revision, wailsapi.TablePatchRequest{
		BlockID:   tblBlk.ID,
		CellEdits: []mdpatch.TableCellEdit{{Row: 1, Col: 2, Value: "In Review"}},
	})
	if err != nil {
		t.Fatalf("Lens 2 PatchTable cell edit: %v", err)
	}
	assertSyncedUpdate("Lens2_CellEdit", prevRev, cur)

	tblBlk, _ = findBlockByKind(cur.Document, mdscan.BlockKindTable)
	prevRev = cur.Revision
	cur, err = sessSvc.PatchTable(ctx, cur.SessionID, cur.Revision, wailsapi.TablePatchRequest{
		BlockID:        tblBlk.ID,
		CommitRowOrder: []int{1, 0},
	})
	if err != nil {
		t.Fatalf("Lens 2 CommitRowOrder: %v", err)
	}
	assertSyncedUpdate("Lens2_CommitRowOrder", prevRev, cur)
	tblBlk, _ = findBlockByKind(cur.Document, mdscan.BlockKindTable)
	if tblBlk.Table.Rows[0][0] != "Shell UI" || tblBlk.Table.Rows[0][2] != "In Review" || tblBlk.Table.Rows[1][0] != "Core Parser" {
		t.Fatalf("unexpected table rows after Lens 2: %+v", tblBlk.Table.Rows)
	}

	// 3. Lens 3 (Kanban): Update KanbanHeadingLv (Sidecar-only), MoveKanbanTask (+ sub-task) preserving EC-01 notes, ToggleTask
	dirtyBeforeKanbanLv := cur.Dirty
	lv2 := 2
	if _, err := sessSvc.UpdateUIState(ctx, cur.SessionID, sidecar.UIStatePatch{
		KanbanHeadingLv: &lv2,
	}); err != nil {
		t.Fatalf("Lens 3 UpdateUIState KanbanHeadingLv: %v", err)
	}
	if cur.Dirty != dirtyBeforeKanbanLv {
		t.Fatalf("UpdateUIState KanbanHeadingLv changed Dirty state")
	}

	todoID := findHeadingID(cur.Document, 2, "Todo")
	doingID := findHeadingID(cur.Document, 2, "Doing")
	nfcTaskID := findTaskID(cur.Document, "Chuẩn hóa dữ liệu NFC/NFD")
	if todoID == "" || doingID == "" || nfcTaskID == "" {
		t.Fatal("Lens 3 missing Kanban headings or NFC/NFD task")
	}

	prevRev = cur.Revision
	cur, err = sessSvc.MoveKanbanTask(ctx, cur.SessionID, cur.Revision, wailsapi.KanbanMoveRequest{
		TaskBlockID:          nfcTaskID,
		TargetHeadingBlockID: doingID,
		TargetIndex:          0,
		HeadingLevel:         2,
	})
	if err != nil {
		t.Fatalf("Lens 3 MoveKanbanTask: %v", err)
	}
	assertSyncedUpdate("Lens3_MoveKanbanTask", prevRev, cur)

	// Toggle the moved task to checked.
	movedTaskID := findTaskID(cur.Document, "Chuẩn hóa dữ liệu NFC/NFD")
	if movedTaskID == "" {
		t.Fatal("Lens 3 could not locate moved task after MoveKanbanTask")
	}
	prevRev = cur.Revision
	cur, err = sessSvc.ToggleTask(ctx, cur.SessionID, cur.Revision, movedTaskID, true)
	if err != nil {
		t.Fatalf("Lens 3 ToggleTask: %v", err)
	}
	assertSyncedUpdate("Lens3_ToggleTask", prevRev, cur)

	var todoAfter, doingAfter *mdscan.KanbanSection
	for i := range cur.Document.KanbanByLevel[2] {
		s := &cur.Document.KanbanByLevel[2][i]
		if s.Title == "Todo" {
			todoAfter = s
		} else if s.Title == "Doing" {
			doingAfter = s
		}
	}
	if todoAfter == nil || doingAfter == nil || len(todoAfter.TaskIDs) != 1 || len(doingAfter.TaskIDs) != 2 {
		t.Fatalf("unexpected Kanban task counts after move: todo=%+v doing=%+v", todoAfter, doingAfter)
	}
	if len(todoAfter.HeaderNoteIDs) == 0 || len(todoAfter.FooterNoteIDs) == 0 ||
		len(doingAfter.HeaderNoteIDs) == 0 || len(doingAfter.FooterNoteIDs) == 0 {
		t.Fatalf("EC-01 HeaderNoteIDs/FooterNoteIDs lost: todo=%+v doing=%+v", todoAfter, doingAfter)
	}
	if !strings.Contains(cur.RawMarkdown, "- [x] Chuẩn hóa dữ liệu NFC/NFD và 👨‍👩‍👧‍👦"+le+"  - [ ] Kiểm tra sub-task cấp 2") {
		t.Fatalf("moved task with sub-task and checked state not found:\n%s", cur.RawMarkdown)
	}

	// 4. Lens 4 (Card Dashboard): Sidecar CardViews & SectionLenses + PatchStructuredSection on Backend Core
	wantCardViews := map[string]sidecar.CardViewConfig{
		"sections#0": {
			SearchQuery:      "Backend",
			AttributeFilters: map[string][]string{"Owner": {"Backend"}},
		},
	}
	wantSectionLenses := map[string]string{
		"table#0":  "cards",
		"kanban#0": "kanban",
	}
	if _, err := sessSvc.UpdateUIState(ctx, cur.SessionID, sidecar.UIStatePatch{
		CardViews:     wantCardViews,
		SectionLenses: wantSectionLenses,
	}); err != nil {
		t.Fatalf("Lens 4 UpdateUIState CardViews/SectionLenses: %v", err)
	}

	backendID := findHeadingID(cur.Document, 3, "Backend Core")
	if backendID == "" {
		t.Fatal("Lens 4 missing ### Backend Core")
	}
	newTitle := "Backend Core v1.0"
	newKVs := []mdpatch.SectionKeyValueEntry{
		{Key: "Owner", Value: "Backend"},
		{Key: "Status", Value: "Verified"},
	}
	newBody := "Xử lý `mdscan` và `mdpatch` thuần Go — đã kiểm thử."
	prevRev = cur.Revision
	cur, err = sessSvc.PatchStructuredSection(ctx, cur.SessionID, cur.Revision, wailsapi.StructuredSectionPatchRequest{
		HeadingBlockID: backendID,
		Title:          &newTitle,
		KeyValues:      &newKVs,
		BodyMarkdown:   &newBody,
	})
	if err != nil {
		t.Fatalf("Lens 4 PatchStructuredSection: %v", err)
	}
	assertSyncedUpdate("Lens4_PatchStructuredSection", prevRev, cur)
	if !strings.Contains(cur.RawMarkdown, "### Backend Core v1.0"+le+le+"- **Owner**: Backend"+le+"- **Status**: Verified"+le+le+newBody) {
		t.Fatalf("Lens 4 failed to preserve bold keys or update Backend Core:\n%s", cur.RawMarkdown)
	}

	// 5. Lens 5 (Slides): ReorderSlides, InsertSlide, DeleteSlide (EC-02 Setext H2 & fenced ---)
	if len(cur.Document.Slides) != 3 {
		t.Fatalf("expected 3 initial slides, got %d", len(cur.Document.Slides))
	}
	prevRev = cur.Revision
	cur, err = sessSvc.ReorderSlides(ctx, cur.SessionID, cur.Revision, []int{2, 0, 1})
	if err != nil {
		t.Fatalf("Lens 5 ReorderSlides: %v", err)
	}
	assertSyncedUpdate("Lens5_ReorderSlides", prevRev, cur)
	if cur.Document.Slides[0].Title != "Slide Setext H2" ||
		cur.Document.Slides[1].Title != "Kiểm thử 5 Lenses E2E" ||
		cur.Document.Slides[2].Title != "Modules" {
		t.Fatalf("unexpected slide order after ReorderSlides: %+v", cur.Document.Slides)
	}

	prevRev = cur.Revision
	cur, err = sessSvc.InsertSlide(ctx, cur.SessionID, cur.Revision, wailsapi.SlideInsertRequest{
		AfterSlideIndex: 2,
		ContentMarkdown: "# Slide Phụ Lục\n\nNội dung tạm.",
	})
	if err != nil {
		t.Fatalf("Lens 5 InsertSlide: %v", err)
	}
	assertSyncedUpdate("Lens5_InsertSlide", prevRev, cur)

	prevRev = cur.Revision
	cur, err = sessSvc.DeleteSlide(ctx, cur.SessionID, cur.Revision, 3)
	if err != nil {
		t.Fatalf("Lens 5 DeleteSlide: %v", err)
	}
	assertSyncedUpdate("Lens5_DeleteSlide", prevRev, cur)
	if len(cur.Document.Slides) != 3 {
		t.Fatalf("expected 3 slides after Insert+Delete, got %d", len(cur.Document.Slides))
	}

	// Save to disk and verify I1 & I2.
	receipt, err := sessSvc.Save(ctx, cur.SessionID)
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if receipt.Revision != cur.Revision {
		t.Fatalf("save receipt revision = %d, want %d", receipt.Revision, cur.Revision)
	}

	savedBytes, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if hasBOM && !bytes.HasPrefix(savedBytes, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("UTF-8 BOM was stripped on save")
	}
	if !hasBOM && bytes.HasPrefix(savedBytes, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("unexpected UTF-8 BOM added on save")
	}
	if le == "\r\n" {
		if bytes.Contains(bytes.ReplaceAll(savedBytes, []byte("\r\n"), nil), []byte("\n")) {
			t.Fatal("bare LF found in saved CRLF file")
		}
	} else if bytes.Contains(savedBytes, []byte("\r\n")) {
		t.Fatal("CRLF found in saved LF file")
	}

	savedText := string(savedBytes)
	// I1: Zero UI sidecar metadata leaked into Markdown file.
	for _, forbidden := range []string{"cardViews", "gridViews", "sectionLenses", "kanbanHeadingLv", "activeLens", "sidecar"} {
		if strings.Contains(savedText, forbidden) {
			t.Fatalf("I1 violation: sidecar token %q leaked into saved .md file", forbidden)
		}
	}

	// I2: Untouched rich blocks, Unicode NFC/NFD/ZWJ, EC-01 notes, EC-02 Setext/fenced ---, and Frontend Shell byte-identical.
	untouchedExactSnippets := []string{
		"Văn bản NFC: **Tiếng Việt có dấu** (Đà Nẵng, phở bò), NFD: Tie\u0302\u0301ng Vie\u0323\u0302t, và Emoji ZWJ 👨‍👩‍👧‍👦.",
		"> [!NOTE]" + le + "> Ghi chú GitHub Alert để kiểm tra passthrough & preservation.",
		"```mermaid" + le + "flowchart LR" + le + "  A[Markdown] --> B[5 Lenses]" + le + "```",
		"$$" + le + "E = mc^2" + le + "$$",
		"<details>" + le + "<summary>Chi tiết HTML thô</summary>" + le + "Nội dung HTML `<details>` được bảo toàn nguyên vẹn." + le + "</details>",
		"Ghi chú đầu cột Todo (EC-01).",
		"Ghi chú chân cột Todo (EC-01).",
		"Ghi chú đầu cột Doing (EC-01).",
		"Ghi chú chân cột Doing (EC-01).",
		"### Frontend Shell" + le + le + "- **Owner**: Frontend" + le + "- **Status**: Ready" + le + le + "Giao diện Wails v3 & React 19 không chứa ByteRange.",
		"Slide Setext H2" + le + "---",
		"```markdown" + le + "---" + le + "fenced_dash: true" + le + "---" + le + "```",
	}
	for _, snippet := range untouchedExactSnippets {
		if !strings.Contains(savedText, snippet) {
			t.Fatalf("I2 violation: untouched snippet missing or altered:\nwant:\n%q\nin:\n%s", snippet, savedText)
		}
	}

	// Close both windows and reopen file to verify Sidecar state restoration.
	if err := sessSvc.CloseTab(ctx, cur.SessionID, "win-1"); err != nil {
		t.Fatalf("CloseTab win-1: %v", err)
	}
	if err := sessSvc.CloseTab(ctx, cur.SessionID, "win-2"); err != nil {
		t.Fatalf("CloseTab win-2: %v", err)
	}

	reopened, err := sessSvc.OpenFile(ctx, docPath, "win-reopen")
	if err != nil {
		t.Fatalf("reopen OpenFile: %v", err)
	}
	if reopened.Dirty {
		t.Fatal("reopened saved file unexpectedly dirty")
	}
	if reopened.UIState.ActiveLens != persistedLens {
		t.Fatalf("reopened ActiveLens = %q, want %q", reopened.UIState.ActiveLens, persistedLens)
	}
	if reopened.UIState.KanbanHeadingLv != 2 {
		t.Fatalf("reopened KanbanHeadingLv = %d, want 2", reopened.UIState.KanbanHeadingLv)
	}
	if !reflect.DeepEqual(reopened.UIState.GridViews["table#0"], wantGridView) {
		t.Fatalf("reopened GridViews = %+v, want %+v", reopened.UIState.GridViews["table#0"], wantGridView)
	}
	if !reflect.DeepEqual(reopened.UIState.CardViews, wantCardViews) {
		t.Fatalf("reopened CardViews = %+v, want %+v", reopened.UIState.CardViews, wantCardViews)
	}
	if !reflect.DeepEqual(reopened.UIState.SectionLenses, wantSectionLenses) {
		t.Fatalf("reopened SectionLenses = %+v, want %+v", reopened.UIState.SectionLenses, wantSectionLenses)
	}
}
