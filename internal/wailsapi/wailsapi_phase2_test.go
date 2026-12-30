package wailsapi_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/antigravity/mdui/internal/assetserver"
	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/fsatomic"
	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/session"
	"github.com/antigravity/mdui/internal/sidecar"
	"github.com/antigravity/mdui/internal/wailsapi"
	"github.com/antigravity/mdui/internal/workspace"
)

type captureEmitter struct {
	mu     sync.Mutex
	events []string
}

func (c *captureEmitter) Emit(eventName string, _ any) {
	c.mu.Lock()
	c.events = append(c.events, eventName)
	c.mu.Unlock()
}

func newTestHarness(t *testing.T) (*fsatomic.MemoryAtomicStore, *session.DocumentSessionManager, *wailsapi.SessionService, *wailsapi.WorkspaceService) {
	t.Helper()
	files := fsatomic.NewMemoryAtomicStore()
	store := sidecar.NewMemoryStateStore()
	emitter := &captureEmitter{}
	broadcaster := wailsapi.NewBroadcasterWithEmitter(emitter)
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
	wsSvc := wailsapi.NewWorkspaceService(cfg, store, mgr, nil)
	return files, mgr, sessSvc, wsSvc
}

func findBlockByKind(doc *mdscan.ParsedDocument, kind mdscan.BlockKind) (mdscan.Block, bool) {
	for _, b := range doc.Blocks {
		if b.Kind == kind {
			return b, true
		}
	}
	return mdscan.Block{}, false
}

func TestSessionServicePhase2RPCsAndConcurrencyErrors(t *testing.T) {
	ctx := context.Background()
	files, _, sessSvc, _ := newTestHarness(t)

	docPath := filepath.Join(t.TempDir(), "phase2.md")
	initial := strings.Join([]string{
		"---",
		"title: \"Phase 2\" # keep inline comment",
		"count: 1",
		"tags:",
		"  - alpha",
		"meta:",
		"  owner: team # nested comment",
		"  tier: 1",
		"---",
		"",
		"# Overview",
		"",
		"Paragraph text.",
		"",
		"> [!NOTE]",
		"> Alert body.",
		"",
		"- [ ] First task",
		"",
		"| Name | Val |",
		"| :--- | ---: |",
		"| B | 2 |",
		"| A | 1 |",
		"",
	}, "\n")
	files.SeedFile(docPath, []byte(initial))

	dto, err := sessSvc.OpenFile(ctx, docPath, "win-main")
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}

	// 1. ReplaceBlockMarkdown
	para, ok := findBlockByKind(dto.Document, mdscan.BlockKindParagraph)
	if !ok {
		t.Fatal("missing paragraph block")
	}
	dto, err = sessSvc.ReplaceBlockMarkdown(ctx, dto.SessionID, dto.Revision, para.ID, "Updated paragraph content.")
	if err != nil {
		t.Fatalf("ReplaceBlockMarkdown: %v", err)
	}
	if !strings.Contains(dto.RawMarkdown, "Updated paragraph content.") {
		t.Fatal("ReplaceBlockMarkdown did not update document")
	}

	// 2. PatchFrontmatter: number (int vs float), bool, date, list PreserveStyle, null, raw_yaml with comment preservation
	dto, err = sessSvc.PatchFrontmatter(ctx, dto.SessionID, dto.Revision, wailsapi.FrontmatterPatchRequest{
		Upserts: []wailsapi.FrontmatterEntryDTO{
			{Key: "count", Kind: "number", Value: float64(42)},
			{Key: "ratio", Kind: "number", Value: float64(3.5)},
			{Key: "published", Kind: "bool", Value: true},
			{Key: "date", Kind: "date", Value: "2026-12-29"},
			{Key: "tags", Kind: "list", Value: []any{"alpha", "beta"}, PreserveStyle: true},
			{Key: "emptyKey", Kind: "null", Value: nil},
			{Key: "meta", Kind: "raw_yaml", Value: "owner: team-v2 # updated comment\ntier: 2"},
		},
	})
	if err != nil {
		t.Fatalf("PatchFrontmatter valid: %v", err)
	}
	if !strings.Contains(dto.RawMarkdown, "count: 42") {
		t.Fatalf("expected integer 42 without .0 in:\n%s", dto.RawMarkdown)
	}
	if !strings.Contains(dto.RawMarkdown, "ratio: 3.5") {
		t.Fatalf("expected float 3.5 in:\n%s", dto.RawMarkdown)
	}
	if !strings.Contains(dto.RawMarkdown, "# keep inline comment") {
		t.Fatalf("expected existing # comment preserved in:\n%s", dto.RawMarkdown)
	}
	if !strings.Contains(dto.RawMarkdown, "# updated comment") {
		t.Fatalf("expected raw_yaml # comment preserved in:\n%s", dto.RawMarkdown)
	}

	// Verify FrontmatterField.RawYAML populated for map/list on rescan
	var foundMeta bool
	for _, f := range dto.Document.Frontmatter.Fields {
		if f.Key == "meta" {
			foundMeta = true
			if f.Kind != "map" || !strings.Contains(f.RawYAML, "owner: team-v2") {
				t.Fatalf("expected FrontmatterField.RawYAML for meta, got %+v", f)
			}
		}
	}
	if !foundMeta {
		t.Fatal("missing meta frontmatter field")
	}

	// Empty / comment-only raw_yaml must return error without panic
	for _, badRaw := range []string{"", "   \n", "# comment only\n"} {
		_, err := sessSvc.PatchFrontmatter(ctx, dto.SessionID, dto.Revision, wailsapi.FrontmatterPatchRequest{
			Upserts: []wailsapi.FrontmatterEntryDTO{
				{Key: "meta", Kind: "raw_yaml", Value: badRaw},
			},
		})
		if !errors.Is(err, mdpatch.ErrInvalidYAML) {
			t.Fatalf("bad raw_yaml %q: got err %v, want ErrInvalidYAML", badRaw, err)
		}
	}

	// 3. PatchTable: cell edit then CommitRowOrder
	tbl, ok := findBlockByKind(dto.Document, mdscan.BlockKindTable)
	if !ok {
		t.Fatal("missing table block")
	}
	dto, err = sessSvc.PatchTable(ctx, dto.SessionID, dto.Revision, wailsapi.TablePatchRequest{
		BlockID:   tbl.ID,
		CellEdits: []mdpatch.TableCellEdit{{Row: 0, Col: 1, Value: "20"}},
	})
	if err != nil {
		t.Fatalf("PatchTable cell edit: %v", err)
	}
	tbl, _ = findBlockByKind(dto.Document, mdscan.BlockKindTable)
	dto, err = sessSvc.PatchTable(ctx, dto.SessionID, dto.Revision, wailsapi.TablePatchRequest{
		BlockID:        tbl.ID,
		CommitRowOrder: []int{1, 0},
	})
	if err != nil {
		t.Fatalf("PatchTable CommitRowOrder: %v", err)
	}
	tbl, _ = findBlockByKind(dto.Document, mdscan.BlockKindTable)
	if tbl.Table.Rows[0][0] != "A" || tbl.Table.Rows[1][0] != "B" || tbl.Table.Rows[1][1] != "20" {
		t.Fatalf("unexpected table rows after CommitRowOrder: %+v", tbl.Table.Rows)
	}

	// 4. ToggleTask
	listBlk, ok := findBlockByKind(dto.Document, mdscan.BlockKindList)
	if !ok || len(listBlk.List.TaskItems) == 0 {
		t.Fatal("missing task list item")
	}
	dto, err = sessSvc.ToggleTask(ctx, dto.SessionID, dto.Revision, listBlk.List.TaskItems[0].ID, true)
	if err != nil {
		t.Fatalf("ToggleTask: %v", err)
	}
	if !strings.Contains(dto.RawMarkdown, "- [x] First task") {
		t.Fatal("ToggleTask did not check task")
	}

	// 5. ChangeAlertType
	alertBlk, ok := findBlockByKind(dto.Document, mdscan.BlockKindAlert)
	if !ok {
		t.Fatal("missing alert block")
	}
	dto, err = sessSvc.ChangeAlertType(ctx, dto.SessionID, dto.Revision, alertBlk.ID, "WARNING")
	if err != nil {
		t.Fatalf("ChangeAlertType: %v", err)
	}
	if !strings.Contains(dto.RawMarkdown, "> [!WARNING]\n> Alert body.") {
		t.Fatal("ChangeAlertType did not update alert token cleanly")
	}

	// 6. AppendTemplate
	dto, err = sessSvc.AppendTemplate(ctx, dto.SessionID, dto.Revision, "## Appended\n\nTail.")
	if err != nil {
		t.Fatalf("AppendTemplate: %v", err)
	}
	if !strings.HasSuffix(dto.RawMarkdown, "## Appended\n\nTail.\n") {
		t.Fatalf("unexpected end after AppendTemplate:\n%q", dto.RawMarkdown)
	}

	// 7. ErrRevisionMismatch on stale baseRev
	_, err = sessSvc.AppendTemplate(ctx, dto.SessionID, dto.Revision-1, "stale")
	if !errors.Is(err, session.ErrRevisionMismatch) {
		t.Fatalf("stale baseRev: got %v, want ErrRevisionMismatch", err)
	}

	// 8. ErrConflictActive when external write collides with dirty RAM state
	files.SimulateExternalWrite(docPath, []byte("# External modification\n"))
	_, err = sessSvc.AppendTemplate(ctx, dto.SessionID, dto.Revision, "blocked")
	if !errors.Is(err, session.ErrConflictActive) {
		t.Fatalf("active conflict: got %v, want ErrConflictActive", err)
	}
}

func TestRegisterWorkspaceRootAndAssetServer(t *testing.T) {
	ctx := context.Background()
	wsRoot := t.TempDir()
	subDir := filepath.Join(wsRoot, "sub")
	sharedDir := filepath.Join(wsRoot, "shared")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("MkdirAll sub: %v", err)
	}
	if err := os.MkdirAll(sharedDir, 0o755); err != nil {
		t.Fatalf("MkdirAll shared: %v", err)
	}

	docPath := filepath.Join(subDir, "doc.md")
	if err := os.WriteFile(docPath, []byte("# Doc\n\n![pic](../shared/pic.png)\n"), 0o644); err != nil {
		t.Fatalf("write doc.md: %v", err)
	}
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	picPath := filepath.Join(sharedDir, "pic.png")
	if err := os.WriteFile(picPath, pngBytes, 0o644); err != nil {
		t.Fatalf("write pic.png: %v", err)
	}

	files := fsatomic.NewOSAtomicStore(0, 0)
	store := sidecar.NewMemoryStateStore()
	mgr := session.NewManager(&config.Config{AssetRelDir: "assets"}, files, store, nil)
	t.Cleanup(func() {
		_ = mgr.CloseAll(ctx)
		_ = store.Close()
	})
	sessSvc := wailsapi.NewSessionService(mgr)
	handler := assetserver.NewHandler(mgr)

	dto, err := sessSvc.OpenFile(ctx, docPath, "win-main")
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}

	reqAsset := func(rel string) *httptest.ResponseRecorder {
		u := assetserver.RoutePrefix + "?session=" + url.QueryEscape(dto.SessionID) + "&rel=" + url.QueryEscape(rel)
		req := httptest.NewRequest(http.MethodGet, u, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Before RegisterWorkspaceRoot, ../shared/pic.png escapes subDir -> 403 Forbidden.
	beforeRec := reqAsset("../shared/pic.png")
	if beforeRec.Code != http.StatusForbidden {
		t.Fatalf("before RegisterWorkspaceRoot: got %d, want 403", beforeRec.Code)
	}

	// Register workspace root via SessionService RPC.
	if err := sessSvc.RegisterWorkspaceRoot(ctx, dto.SessionID, wsRoot); err != nil {
		t.Fatalf("RegisterWorkspaceRoot: %v", err)
	}

	// After RegisterWorkspaceRoot, ../shared/pic.png -> 200 OK with PNG bytes.
	okRec := reqAsset("../shared/pic.png")
	if okRec.Code != http.StatusOK {
		t.Fatalf("after RegisterWorkspaceRoot: got %d (%s), want 200", okRec.Code, okRec.Body.String())
	}
	if !bytes.Equal(okRec.Body.Bytes(), pngBytes) {
		t.Fatal("served PNG bytes mismatch")
	}

	// Traversal outside workspace root -> 403 Forbidden.
	travRec := reqAsset("../../../../etc/passwd")
	if travRec.Code != http.StatusForbidden {
		t.Fatalf("traversal: got %d, want 403", travRec.Code)
	}
	travPNG := reqAsset("../../../../outside/secret.png")
	if travPNG.Code != http.StatusForbidden {
		t.Fatalf("traversal png: got %d, want 403", travPNG.Code)
	}
}

func TestWorkspaceServicePasteClipboardImage(t *testing.T) {
	ctx := context.Background()
	wsDir := t.TempDir()
	docPath := filepath.Join(wsDir, "note.md")
	if err := os.WriteFile(docPath, []byte("# Note\n"), 0o644); err != nil {
		t.Fatalf("write note.md: %v", err)
	}

	files := fsatomic.NewOSAtomicStore(0, 0)
	store := sidecar.NewMemoryStateStore()
	cfg := &config.Config{AssetRelDir: "assets"}
	mgr := session.NewManager(cfg, files, store, nil)
	t.Cleanup(func() {
		_ = mgr.CloseAll(ctx)
		_ = store.Close()
	})
	sessSvc := wailsapi.NewSessionService(mgr)
	wsSvc := wailsapi.NewWorkspaceService(cfg, store, mgr, nil)

	dto, err := sessSvc.OpenFile(ctx, docPath, "win-main")
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}

	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	b64 := base64.StdEncoding.EncodeToString(pngBytes)

	// 1. Raw base64
	rel1, err := wsSvc.PasteClipboardImage(ctx, dto.SessionID, b64, "image/png")
	if err != nil {
		t.Fatalf("PasteClipboardImage raw base64: %v", err)
	}
	if !strings.HasPrefix(rel1, "./assets/paste-") || !strings.HasSuffix(rel1, ".png") {
		t.Fatalf("unexpected relative path %q", rel1)
	}
	saved1, err := os.ReadFile(filepath.Join(wsDir, filepath.FromSlash(strings.TrimPrefix(rel1, "./"))))
	if err != nil || !bytes.Equal(saved1, pngBytes) {
		t.Fatalf("saved file 1 invalid: err=%v", err)
	}

	// 2. data:image/png;base64,... prefix
	rel2, err := wsSvc.PasteClipboardImage(ctx, dto.SessionID, "data:image/png;base64,"+b64, "image/png")
	if err != nil {
		t.Fatalf("PasteClipboardImage data URL: %v", err)
	}
	if !strings.HasPrefix(rel2, "./assets/paste-") || !strings.HasSuffix(rel2, ".png") {
		t.Fatalf("unexpected relative path %q", rel2)
	}

	// 3. Invalid MIME
	if _, err := wsSvc.PasteClipboardImage(ctx, dto.SessionID, b64, "image/svg+xml"); !errors.Is(err, workspace.ErrUnsupportedMedia) {
		t.Fatalf("invalid mime: got %v, want ErrUnsupportedMedia", err)
	}

	// 4. Invalid base64
	if _, err := wsSvc.PasteClipboardImage(ctx, dto.SessionID, "!!!not-base64!!!", "image/png"); !errors.Is(err, workspace.ErrUnsupportedMedia) {
		t.Fatalf("invalid base64: got %v, want ErrUnsupportedMedia", err)
	}

	// 5. Missing session
	if _, err := wsSvc.PasteClipboardImage(ctx, "missing-session-id", b64, "image/png"); !errors.Is(err, session.ErrSessionNotFound) {
		t.Fatalf("missing session: got %v, want ErrSessionNotFound", err)
	}
}
