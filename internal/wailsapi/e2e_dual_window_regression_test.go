package wailsapi_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/antigravity/mdui/internal/assetserver"
	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/fsatomic"
	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/session"
	"github.com/antigravity/mdui/internal/sidecar"
	"github.com/antigravity/mdui/internal/wailsapi"
)

type e2eRecordedEvent struct {
	name string
	ev   session.SessionEvent
}

type e2eEventRecorder struct {
	mu     sync.Mutex
	events []e2eRecordedEvent
}

func (r *e2eEventRecorder) Emit(eventName string, payload any) {
	se, _ := payload.(session.SessionEvent)
	r.mu.Lock()
	r.events = append(r.events, e2eRecordedEvent{name: eventName, ev: se})
	r.mu.Unlock()
}

func (r *e2eEventRecorder) snapshot() []e2eRecordedEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]e2eRecordedEvent, len(r.events))
	copy(out, r.events)
	return out
}

func sha256File(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %q: %v", p, err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestE2E_DualWindowComplexFixture_SurgicalByteDiff(t *testing.T) {
	for _, tc := range []struct {
		name string
		le   string
	}{
		{name: "LF", le: "\n"},
		{name: "CRLF", le: "\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runDualWindowComplexFixtureChallenge(t, tc.le)
		})
	}
}

func runDualWindowComplexFixtureChallenge(t *testing.T, le string) {
	t.Helper()
	ctx := context.Background()

	wsRoot := t.TempDir()
	stateDir := t.TempDir()
	docsDir := filepath.Join(wsRoot, "docs")
	sharedDir := filepath.Join(wsRoot, "shared")
	if err := os.MkdirAll(docsDir, 0o755); err != nil {
		t.Fatalf("MkdirAll docs: %v", err)
	}
	if err := os.MkdirAll(sharedDir, 0o755); err != nil {
		t.Fatalf("MkdirAll shared: %v", err)
	}

	// Minimal valid WebP header (RIFF....WEBP)
	webpBytes := []byte{
		'R', 'I', 'F', 'F', 0x1A, 0x00, 0x00, 0x00,
		'W', 'E', 'B', 'P', 'V', 'P', '8', ' ',
		0x0E, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	}
	if err := os.WriteFile(filepath.Join(sharedDir, "pic.webp"), webpBytes, 0o644); err != nil {
		t.Fatalf("write pic.webp: %v", err)
	}

	// Construct exact surgical sections so we can assert 100% byte-identity on untouched sections.
	fmSection := strings.Join([]string{
		"---",
		"# Root YAML header comment",
		`title: "Dual Window Spec" # inline title comment`,
		"status: draft",
		"tags: [alpha, beta]",
		"meta: # nested map comment",
		"  owner: team-a # owner inline comment",
		"  priority: 2",
		"---",
	}, le)

	headingAndIntro := strings.Join([]string{
		"# Tài liệu Thử nghiệm Giai đoạn 2",
		"",
		"Đoạn văn mở đầu tiếng Việt có dấu (Ệ, Ổ, Ắ).",
	}, le)

	alert1Orig := strings.Join([]string{
		"> [!NOTE]",
		"> Ghi chú quan trọng giữ nguyên thân.",
		"> Dòng thứ hai của alert.",
	}, le)

	alert2Untouched := strings.Join([]string{
		"> [!WARNING]",
		"> Cảnh báo này không được đụng tới 1 byte nào.",
	}, le)

	mermaidUntouched := strings.Join([]string{
		"~~~mermaid",
		"flowchart LR",
		"  A[Window 1] --> B[Window 2]",
		"~~~",
	}, le)

	katexUntouched := strings.Join([]string{
		"$$",
		`\int_0^\infty e^{-x^2}\,dx = \frac{\sqrt{\pi}}{2}`,
		"$$",
	}, le)

	rawHTMLUntouched := strings.Join([]string{
		"<details open>",
		"<summary>Chi tiết kỹ thuật</summary>",
		"<p>Nội dung HTML thô <strong>bảo toàn byte</strong>.</p>",
		"</details>",
	}, le)

	tblHeader := "| Sản phẩm   | Số lượng | Ghi chú   |"
	tblDelim := "| :--------- | -------: | --------- |"
	tblRow0 := "| Bút bi     |       10 | Còn hàng  |"
	tblRow1 := "| Sổ tay     |       20 | Hết hàng  |"
	tblRow2 := "| Thước kẻ   |        5 | Mới nhập  |"
	tableSection := strings.Join([]string{tblHeader, tblDelim, tblRow0, tblRow1, tblRow2}, le)

	imageLine := "![Sơ đồ](../shared/pic.webp)"
	tailParagraph := "Đoạn cuối tài liệu để dán ảnh."

	originalContent := strings.Join([]string{
		fmSection,
		"",
		headingAndIntro,
		"",
		alert1Orig,
		"",
		alert2Untouched,
		"",
		mermaidUntouched,
		"",
		katexUntouched,
		"",
		rawHTMLUntouched,
		"",
		tableSection,
		"",
		imageLine,
		"",
		tailParagraph,
	}, le) + le

	docPath := filepath.Join(docsDir, "complex.md")
	if err := os.WriteFile(docPath, []byte(originalContent), 0o644); err != nil {
		t.Fatalf("write complex.md: %v", err)
	}
	origDiskSHA := sha256File(t, docPath)

	// Wire real SQLiteStore + OSAtomicStore + DocumentSessionManager + Services + AssetServer.
	sqliteStore, err := sidecar.OpenSQLite(ctx, stateDir, 5000)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer func() { _ = sqliteStore.Close() }()

	files := fsatomic.NewOSAtomicStore(0, 0)
	recorder := &e2eEventRecorder{}
	broadcaster := wailsapi.NewBroadcasterWithEmitter(recorder)
	cfg := &config.Config{
		AssetRelDir:      config.DefaultAssetRelDir,
		MaxRichFileBytes: config.DefaultMaxRichFileBytes,
		AutosaveEnabled:  false,
		AutosaveDebounce: 500 * time.Millisecond,
		WindowWidth:      1280,
		WindowHeight:     820,
	}

	mgr := session.NewManager(cfg, files, sqliteStore, broadcaster)
	defer func() { _ = mgr.CloseAll(ctx) }()

	sessSvc := wailsapi.NewSessionService(mgr)
	wsSvc := wailsapi.NewWorkspaceService(cfg, sqliteStore, mgr, nil)
	winSvc := wailsapi.NewWindowService(cfg, nil, mgr, broadcaster)
	assetHandler := assetserver.NewHandler(mgr)

	// 1. Window 1 (Document WYSIWYG) opens file + registers workspace root.
	dto1, err := sessSvc.OpenFile(ctx, docPath, "win-main")
	if err != nil {
		t.Fatalf("Window 1 OpenFile: %v", err)
	}
	if dto1.SubscriberCount != 1 {
		t.Fatalf("expected SubscriberCount=1, got %d", dto1.SubscriberCount)
	}
	if err := sessSvc.RegisterWorkspaceRoot(ctx, dto1.SessionID, wsRoot); err != nil {
		t.Fatalf("RegisterWorkspaceRoot: %v", err)
	}

	// Verify /__local_asset__ serves ../shared/pic.webp and blocks traversal.
	reqAsset := func(rel string) *httptest.ResponseRecorder {
		u := assetserver.RoutePrefix + "?session=" + url.QueryEscape(dto1.SessionID) + "&rel=" + url.QueryEscape(rel)
		req := httptest.NewRequest(http.MethodGet, u, nil)
		rec := httptest.NewRecorder()
		assetHandler.ServeHTTP(rec, req)
		return rec
	}
	if rec := reqAsset("../shared/pic.webp"); rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), webpBytes) {
		t.Fatalf("asset ../shared/pic.webp failed: code=%d len=%d", rec.Code, rec.Body.Len())
	}
	if rec := reqAsset("../../../../etc/passwd"); rec.Code != http.StatusForbidden {
		t.Fatalf("asset traversal expected 403, got %d", rec.Code)
	}

	// 2. Window 2 (Data Grid) opens via WindowService.OpenSplitWindow + OpenFile.
	win2ID, err := winSvc.OpenSplitWindow(ctx, wailsapi.SplitWindowRequest{
		CanonicalPath: dto1.CanonicalPath,
		InitialLens:   sidecar.LensDataGrid,
		WorkspaceRoot: wsRoot,
	})
	if err != nil {
		t.Fatalf("OpenSplitWindow: %v", err)
	}
	boot1, err := winSvc.GetWindowBootstrap(ctx, win2ID)
	if err != nil || boot1 == nil || boot1.InitialLens != sidecar.LensDataGrid {
		t.Fatalf("unexpected bootstrap 1: %+v err=%v", boot1, err)
	}
	// Idempotent read (StrictMode double mount).
	boot2, err := winSvc.GetWindowBootstrap(ctx, win2ID)
	if err != nil || boot2 == nil || boot2.WindowID != win2ID {
		t.Fatalf("unexpected bootstrap 2: %+v err=%v", boot2, err)
	}

	dto2, err := sessSvc.OpenFile(ctx, docPath, win2ID)
	if err != nil {
		t.Fatalf("Window 2 OpenFile: %v", err)
	}
	if dto2.SessionID != dto1.SessionID {
		t.Fatalf("expected shared SessionID, got %q vs %q", dto1.SessionID, dto2.SessionID)
	}
	if dto2.SubscriberCount != 2 {
		t.Fatalf("expected SubscriberCount=2, got %d", dto2.SubscriberCount)
	}

	// 3. Window 2 updates GridViews (sort + filter) via UpdateUIState -> Sidecar only!
	gridCfg := sidecar.GridViewConfig{
		Sort: []sidecar.GridSortRule{{Column: "Số lượng", Direction: "desc"}},
		Filters: []sidecar.GridFilterRule{
			{Column: "Ghi chú", Op: "not_contains", Value: "Hết"},
		},
		HiddenColumns: []string{"Ghi chú"},
	}
	uiOut, err := sessSvc.UpdateUIState(ctx, dto2.SessionID, sidecar.UIStatePatch{
		GridViews: map[string]sidecar.GridViewConfig{
			"table#0": gridCfg,
		},
	})
	if err != nil {
		t.Fatalf("UpdateUIState: %v", err)
	}
	if len(uiOut.GridViews["table#0"].Sort) != 1 || len(uiOut.GridViews["table#0"].Filters) != 1 {
		t.Fatalf("GridViews not persisted in returned UIState: %+v", uiOut.GridViews)
	}
	// Verify SQLiteStore holds GridViews and disk file + Revision + dirty are untouched.
	storedUI, err := sqliteStore.Get(ctx, dto1.CanonicalPath)
	if err != nil || storedUI == nil || len(storedUI.GridViews["table#0"].Sort) != 1 {
		t.Fatalf("SQLiteStore did not hold GridViews: %+v err=%v", storedUI, err)
	}
	if gotSHA := sha256File(t, docPath); gotSHA != origDiskSHA {
		t.Fatalf("UpdateUIState touched disk file! sha %s != %s", gotSHA, origDiskSHA)
	}

	// 4. Window 2 edits a table cell via PatchTable -> Window 1 receives "session:updated" in RAM!
	tblBlk, ok := findBlockByKind(dto2.Document, mdscan.BlockKindTable)
	if !ok {
		t.Fatal("missing table block")
	}
	evCountBeforeCell := len(recorder.snapshot())
	dtoAfterCell, err := sessSvc.PatchTable(ctx, dto2.SessionID, dto2.Revision, wailsapi.TablePatchRequest{
		BlockID:   tblBlk.ID,
		CellEdits: []mdpatch.TableCellEdit{{Row: 1, Col: 1, Value: "99"}},
	})
	if err != nil {
		t.Fatalf("PatchTable: %v", err)
	}
	if !dtoAfterCell.Dirty || dtoAfterCell.SubscriberCount != 2 || dtoAfterCell.Revision != 2 {
		t.Fatalf("unexpected dtoAfterCell: dirty=%v subs=%d rev=%d", dtoAfterCell.Dirty, dtoAfterCell.SubscriberCount, dtoAfterCell.Revision)
	}
	if gotSHA := sha256File(t, docPath); gotSHA != origDiskSHA {
		t.Fatalf("in-RAM PatchTable modified disk before Save!")
	}

	var sawUpdatedEvent bool
	for _, item := range recorder.snapshot()[evCountBeforeCell:] {
		if item.name == "session:updated" {
			payloadDTO, ok := item.ev.Payload.(*session.SessionViewDTO)
			if !ok {
				t.Fatalf("unexpected payload type %T", item.ev.Payload)
			}
			if payloadDTO.SubscriberCount != 2 || !payloadDTO.Dirty || payloadDTO.Revision != 2 {
				t.Fatalf("unexpected live sync DTO: subs=%d dirty=%v rev=%d", payloadDTO.SubscriberCount, payloadDTO.Dirty, payloadDTO.Revision)
			}
			tblUpdated, _ := findBlockByKind(payloadDTO.Document, mdscan.BlockKindTable)
			if tblUpdated.Table.Rows[1][1] != "99" {
				t.Fatalf("expected updated cell '99' in live sync event, got %q", tblUpdated.Table.Rows[1][1])
			}
			sawUpdatedEvent = true
		}
	}
	if !sawUpdatedEvent {
		t.Fatal("Window 1 did not receive session:updated event after Window 2 PatchTable")
	}

	// 5. Window 1 updates Properties (preserving # comments), changes Alert 1 type, pastes clipboard image, and saves.
	dtoCur, err := sessSvc.PatchFrontmatter(ctx, dto1.SessionID, dtoAfterCell.Revision, wailsapi.FrontmatterPatchRequest{
		Upserts: []wailsapi.FrontmatterEntryDTO{
			{Key: "status", Kind: "string", Value: "published", PreserveStyle: true},
			{Key: "tags", Kind: "list", Value: []any{"alpha", "beta", "gamma"}, PreserveStyle: true},
		},
	})
	if err != nil {
		t.Fatalf("PatchFrontmatter: %v", err)
	}

	// Find first Alert block ([!NOTE]) and change it to TIP.
	var firstAlert mdscan.Block
	for _, b := range dtoCur.Document.Blocks {
		if b.Kind == mdscan.BlockKindAlert {
			firstAlert = b
			break
		}
	}
	if firstAlert.ID == "" {
		t.Fatal("missing first alert block")
	}
	dtoCur, err = sessSvc.ChangeAlertType(ctx, dto1.SessionID, dtoCur.Revision, firstAlert.ID, "TIP")
	if err != nil {
		t.Fatalf("ChangeAlertType: %v", err)
	}

	// Paste clipboard PNG image.
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	pastedRel, err := wsSvc.PasteClipboardImage(ctx, dto1.SessionID, base64.StdEncoding.EncodeToString(pngBytes), "image/png")
	if err != nil {
		t.Fatalf("PasteClipboardImage: %v", err)
	}
	// Replace last paragraph with paragraph + pasted image markdown.
	lastPara := dtoCur.Document.Blocks[len(dtoCur.Document.Blocks)-1]
	dtoCur, err = sessSvc.ReplaceBlockMarkdown(ctx, dto1.SessionID, dtoCur.Revision, lastPara.ID, fmt.Sprintf("%s%s![paste](%s)%s", tailParagraph, le, pastedRel, le))
	if err != nil {
		t.Fatalf("ReplaceBlockMarkdown tail: %v", err)
	}

	// Save to disk.
	receipt, err := sessSvc.Save(ctx, dto1.SessionID)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if receipt.SHA256 == origDiskSHA {
		t.Fatal("expected saved SHA256 to differ from original SHA256")
	}

	// 6. Surgical Byte-Diff Audit between originalContent and saved disk bytes.
	savedBytes, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("ReadFile saved: %v", err)
	}
	savedStr := string(savedBytes)

	// Line-ending invariant: if LF fixture, zero \r; if CRLF fixture, all lines CRLF.
	if le == "\n" && strings.Contains(savedStr, "\r") {
		t.Fatal("LF fixture acquired CR bytes after edits")
	}
	if le == "\r\n" {
		withoutCRLF := strings.ReplaceAll(savedStr, "\r\n", "")
		if strings.Contains(withoutCRLF, "\n") || strings.Contains(withoutCRLF, "\r") {
			t.Fatal("CRLF fixture has mixed/bare line endings after edits")
		}
	}

	// YAML # comments and flow style preserved 100%.
	for _, mustKeep := range []string{
		"# Root YAML header comment",
		`title: "Dual Window Spec" # inline title comment`,
		"status: published",
		"tags: [alpha, beta, gamma]",
		"meta: # nested map comment",
		"  owner: team-a # owner inline comment",
		"  priority: 2",
	} {
		if !strings.Contains(savedStr, mustKeep) {
			t.Fatalf("expected frontmatter fragment %q in saved output:\n%s", mustKeep, savedStr)
		}
	}

	// Untouched blocks must be 100% byte-identical!
	for _, untouched := range []struct {
		label string
		text  string
	}{
		{"headingAndIntro", headingAndIntro},
		{"alert1 body", "> Ghi chú quan trọng giữ nguyên thân." + le + "> Dòng thứ hai của alert."},
		{"alert2Untouched", alert2Untouched},
		{"mermaidUntouched", mermaidUntouched},
		{"katexUntouched", katexUntouched},
		{"rawHTMLUntouched", rawHTMLUntouched},
		{"table header", tblHeader},
		{"table delim", tblDelim},
		{"table row 0", tblRow0},
		{"table row 2", tblRow2},
		{"relative image", imageLine},
	} {
		if !strings.Contains(savedStr, untouched.text) {
			t.Fatalf("untouched section %s was altered!\nwant substring:\n%q\ngot full:\n%q", untouched.label, untouched.text, savedStr)
		}
	}

	if !strings.Contains(savedStr, "> [!TIP]"+le+"> Ghi chú quan trọng giữ nguyên thân.") {
		t.Fatalf("alert1 type change did not preserve body cleanly:\n%s", savedStr)
	}
	if !strings.Contains(savedStr, "| Sổ tay     | 99 | Hết hàng  |") {
		t.Fatalf("expected surgical table row 1 update preserving untouched cells:\n%s", savedStr)
	}

	// Verify line-by-line surgical diff: only expected lines changed.
	origLines := strings.Split(originalContent, le)
	savedLines := strings.Split(savedStr, le)
	var changedOrigLines []string
	for i, line := range origLines {
		if i < len(savedLines) && line == savedLines[i] {
			continue
		}
		changedOrigLines = append(changedOrigLines, line)
	}
	// Only 5 regions should differ from original lines:
	// 1) status: draft, 2) tags: [alpha, beta], 3) > [!NOTE], 4) | Sổ tay ... 20 ..., 5) tailParagraph (pasted image appended after)
	// Note: line count grows by 1 due to pasted image line after tailParagraph, so check by exact unchanged blocks above + line count delta == 1.
	if len(savedLines) != len(origLines)+1 {
		t.Fatalf("expected exactly +1 line from pasted image, orig=%d saved=%d", len(origLines), len(savedLines))
	}
	if len(changedOrigLines) > 5 {
		t.Fatalf("too many original lines changed (%d): %v", len(changedOrigLines), changedOrigLines)
	}

	// 7. Close Window 2 cleanly -> SubscriberCount drops back to 1.
	if err := wailsapi.CleanupWindow(winSvc, ctx, win2ID); err != nil {
		t.Fatalf("CleanupWindow win2: %v", err)
	}
	// Verify bootstrap entry cleared and win-main remains subscribed.
	if bootAfter, _ := winSvc.GetWindowBootstrap(ctx, win2ID); bootAfter != nil {
		t.Fatalf("expected bootstrap cleared on window close, got %+v", bootAfter)
	}
	dtoAfterClose, err := sessSvc.OpenFile(ctx, docPath, "win-main")
	if err != nil {
		t.Fatalf("re-check win-main OpenFile: %v", err)
	}
	if dtoAfterClose.SubscriberCount != 1 {
		t.Fatalf("expected SubscriberCount=1 after win2 closed, got %d", dtoAfterClose.SubscriberCount)
	}
}

func TestConcurrency_OpenCloseRelocatePatchUndoRedo(t *testing.T) {
	ctx := context.Background()
	wsRoot := t.TempDir()
	docPath := filepath.Join(wsRoot, "concurrent.md")
	initial := strings.Join([]string{
		"# Concurrent Table",
		"",
		"| Key | Val |",
		"| --- | --- |",
		"| k0  | 0   |",
		"| k1  | 0   |",
		"",
	}, "\n")
	if err := os.WriteFile(docPath, []byte(initial), 0o644); err != nil {
		t.Fatalf("write concurrent.md: %v", err)
	}

	files := fsatomic.NewOSAtomicStore(0, 0)
	store := sidecar.NewMemoryStateStore()
	cfg := &config.Config{
		AssetRelDir:      config.DefaultAssetRelDir,
		MaxRichFileBytes: config.DefaultMaxRichFileBytes,
		AutosaveEnabled:  false,
	}
	mgr := session.NewManager(cfg, files, store, nil)
	defer func() {
		_ = mgr.CloseAll(ctx)
		_ = store.Close()
	}()

	sessSvc := wailsapi.NewSessionService(mgr)
	wsSvc := wailsapi.NewWorkspaceService(cfg, store, mgr, nil)

	// Phase A: Concurrent Open + CloseWindowSubscribers across 12 goroutines.
	var wg sync.WaitGroup
	for g := 0; g < 12; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			winID := fmt.Sprintf("win-stress-%d", idx)
			dto, err := sessSvc.OpenFile(ctx, docPath, winID)
			if err != nil {
				t.Errorf("concurrent OpenFile %s: %v", winID, err)
				return
			}
			_ = sessSvc.RegisterWorkspaceRoot(ctx, dto.SessionID, wsRoot)
			if err := mgr.CloseWindowSubscribers(ctx, winID); err != nil {
				t.Errorf("concurrent CloseWindowSubscribers %s: %v", winID, err)
			}
		}(g)
	}
	wg.Wait()

	// Re-open with primary subscriber and stress concurrent PatchTable + Undo + Redo.
	mainDTO, err := sessSvc.OpenFile(ctx, docPath, "win-main")
	if err != nil {
		t.Fatalf("re-open win-main: %v", err)
	}
	tblBlk, ok := findBlockByKind(mainDTO.Document, mdscan.BlockKindTable)
	if !ok {
		t.Fatal("missing table block")
	}

	var curRev atomic.Uint64
	curRev.Store(mainDTO.Revision)
	var successPatches atomic.Int32
	var mismatchErrors atomic.Int32

	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for step := 0; step < 5; step++ {
				rev := curRev.Load()
				dto, err := sessSvc.PatchTable(ctx, mainDTO.SessionID, rev, wailsapi.TablePatchRequest{
					BlockID: tblBlk.ID,
					CellEdits: []mdpatch.TableCellEdit{
						{Row: worker % 2, Col: 1, Value: fmt.Sprintf("%d-%d", worker, step)},
					},
				})
				if err == nil {
					successPatches.Add(1)
					for {
						old := curRev.Load()
						if dto.Revision <= old || curRev.CompareAndSwap(old, dto.Revision) {
							break
						}
					}
				} else if errors.Is(err, session.ErrRevisionMismatch) {
					mismatchErrors.Add(1)
				} else {
					t.Errorf("unexpected PatchTable error: %v", err)
				}
			}
		}(g)
	}
	wg.Wait()

	if successPatches.Load() == 0 {
		t.Fatal("expected at least 1 successful concurrent PatchTable")
	}

	// Concurrent Undo/Redo + RelocateOpenSession.
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if idx%2 == 0 {
				_, _ = sessSvc.Undo(ctx, mainDTO.SessionID)
			} else {
				_, _ = sessSvc.Redo(ctx, mainDTO.SessionID)
			}
		}(g)
	}
	wg.Wait()

	// RelocateOpenSession while dirty & under concurrent OpenFile reads.
	renamedPath, err := wsSvc.RenameFile(ctx, wsRoot, "concurrent.md", "concurrent-renamed.md")
	if err != nil {
		t.Fatalf("RenameFile while dirty/active: %v", err)
	}

	var postRenameWG sync.WaitGroup
	for g := 0; g < 6; g++ {
		postRenameWG.Add(1)
		go func(idx int) {
			defer postRenameWG.Done()
			winID := fmt.Sprintf("win-post-%d", idx)
			dto, err := sessSvc.OpenFile(ctx, renamedPath, winID)
			if err != nil {
				t.Errorf("post-rename OpenFile %s: %v", winID, err)
				return
			}
			if dto.SessionID != mainDTO.SessionID {
				t.Errorf("expected relocated SessionID %q, got %q", mainDTO.SessionID, dto.SessionID)
			}
			_ = mgr.CloseWindowSubscribers(ctx, winID)
		}(g)
	}
	postRenameWG.Wait()

	// Save and verify clean teardown via CloseWindowSubscribers("win-main").
	if _, err := sessSvc.Save(ctx, mainDTO.SessionID); err != nil {
		t.Fatalf("Save relocated session: %v", err)
	}
	if err := mgr.CloseWindowSubscribers(ctx, "win-main"); err != nil {
		t.Fatalf("CloseWindowSubscribers win-main: %v", err)
	}
	if _, ok := mgr.SessionDir(mainDTO.SessionID); ok {
		t.Fatal("expected session evicted after last subscriber closed")
	}
}

func TestEmptyTable_ZeroBodyRows_PatchAndCommitRowOrder(t *testing.T) {
	ctx := context.Background()
	files := fsatomic.NewMemoryAtomicStore()
	store := sidecar.NewMemoryStateStore()
	mgr := session.NewManager(&config.Config{AssetRelDir: "assets"}, files, store, nil)
	defer func() {
		_ = mgr.CloseAll(ctx)
		_ = store.Close()
	}()
	sessSvc := wailsapi.NewSessionService(mgr)

	docPath := filepath.Join(t.TempDir(), "empty_table.md")
	initial := "| Col A | Col B |\n| --- | --- |\n"
	files.SeedFile(docPath, []byte(initial))

	dto, err := sessSvc.OpenFile(ctx, docPath, "win-main")
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	tblBlk, ok := findBlockByKind(dto.Document, mdscan.BlockKindTable)
	if !ok {
		t.Fatal("missing empty table block")
	}
	if len(tblBlk.Table.Rows) != 0 {
		t.Fatalf("expected 0 body rows, got %d", len(tblBlk.Table.Rows))
	}

	// Empty CommitRowOrder on 0-row table -> noop, no panic, Revision unchanged.
	dtoNoop, err := sessSvc.PatchTable(ctx, dto.SessionID, dto.Revision, wailsapi.TablePatchRequest{
		BlockID:        tblBlk.ID,
		CommitRowOrder: []int{},
	})
	if err != nil {
		t.Fatalf("empty CommitRowOrder: %v", err)
	}
	if dtoNoop.Revision != dto.Revision || dtoNoop.Dirty {
		t.Fatalf("expected noop on empty CommitRowOrder, got rev=%d dirty=%v", dtoNoop.Revision, dtoNoop.Dirty)
	}

	// Non-empty CommitRowOrder on 0-row table -> ErrInvalidTargetIndex.
	_, err = sessSvc.PatchTable(ctx, dto.SessionID, dto.Revision, wailsapi.TablePatchRequest{
		BlockID:        tblBlk.ID,
		CommitRowOrder: []int{0},
	})
	if !errors.Is(err, mdpatch.ErrInvalidTargetIndex) {
		t.Fatalf("expected ErrInvalidTargetIndex for out-of-range CommitRowOrder on 0-row table, got %v", err)
	}

	// Insert first row into 0-row table -> succeeds cleanly.
	dtoIns, err := sessSvc.PatchTable(ctx, dto.SessionID, dto.Revision, wailsapi.TablePatchRequest{
		BlockID: tblBlk.ID,
		RowOps: []mdpatch.TableRowOp{
			{Kind: "insert", Index: 0, Cells: []string{"first", "row"}},
		},
	})
	if err != nil {
		t.Fatalf("insert into 0-row table: %v", err)
	}
	if !strings.Contains(dtoIns.RawMarkdown, "| first | row |") {
		t.Fatalf("unexpected markdown after insert into 0-row table:\n%s", dtoIns.RawMarkdown)
	}
}
