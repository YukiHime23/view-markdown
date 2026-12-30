package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/antigravity/mdui/frontend"
	"github.com/antigravity/mdui/internal/assetserver"
	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/fsatomic"
	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/session"
	"github.com/antigravity/mdui/internal/sidecar"
	"github.com/antigravity/mdui/internal/wailsapi"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// minimal1x1PNG is a valid 1x1 transparent PNG used by -smoke-check asset loopback verification.
var minimal1x1PNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
	0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
	0x42, 0x60, 0x82,
}

type smokeBroadcaster struct {
	mu        sync.Mutex
	recording bool
	events    []session.SessionEvent
}

func (b *smokeBroadcaster) startRecording() {
	b.mu.Lock()
	b.recording = true
	b.events = nil
	b.mu.Unlock()
}

func (b *smokeBroadcaster) snapshot() []session.SessionEvent {
	b.mu.Lock()
	out := make([]session.SessionEvent, len(b.events))
	copy(out, b.events)
	b.mu.Unlock()
	return out
}

func (b *smokeBroadcaster) stopRecording() {
	b.mu.Lock()
	b.recording = false
	b.events = nil
	b.mu.Unlock()
}

func (b *smokeBroadcaster) Emit(eventName string, payload any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.recording {
		return
	}
	if ev, ok := payload.(session.SessionEvent); ok {
		ev.EventName = eventName
		b.events = append(b.events, ev)
	}
}

type swappableHandler struct {
	mu      sync.RWMutex
	handler http.Handler
}

func (s *swappableHandler) Set(h http.Handler) {
	s.mu.Lock()
	s.handler = h
	s.mu.Unlock()
}

func (s *swappableHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	h := s.handler
	s.mu.RUnlock()
	if h == nil {
		http.Error(w, "asset handler not initialized", http.StatusServiceUnavailable)
		return
	}
	h.ServeHTTP(w, r)
}

func main() {
	cfg, err := config.Load(os.Args[1:], os.Environ())
	if err != nil {
		fmt.Fprintf(os.Stderr, "mdui: configuration error: %v\n", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: parseSlogLevel(cfg.LogLevel),
	}))
	slog.SetDefault(logger)

	ctx := context.Background()

	if cfg.SmokeCheck {
		if err := runSmokeCheck(ctx, cfg, logger); err != nil {
			logger.Error("smoke check failed", "err", err)
			fmt.Fprintf(os.Stderr, "mdui: smoke check failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := runDesktopGUI(ctx, cfg, logger); err != nil {
		logger.Error("desktop application error", "err", err)
		fmt.Fprintf(os.Stderr, "mdui: application error: %v\n", err)
		os.Exit(1)
	}
}

func runSmokeCheck(ctx context.Context, cfg *config.Config, logger *slog.Logger) error {
	if err := ensureStateDirWritable(cfg.StateDir); err != nil {
		return err
	}

	store, err := sidecar.OpenSQLite(ctx, cfg.StateDir, int(cfg.SQLiteBusyTimeout.Milliseconds()))
	if err != nil {
		return fmt.Errorf("open sidecar sqlite: %w", err)
	}
	storeClosed := false
	defer func() {
		if !storeClosed {
			_ = store.Close()
		}
	}()

	files := fsatomic.NewOSAtomicStore(cfg.AtomicRetryTimeout, cfg.WatcherDebounce)
	broadcaster := &smokeBroadcaster{}
	mgr := session.NewManager(cfg, files, store, broadcaster)
	mgrClosed := false
	defer func() {
		if !mgrClosed {
			_ = mgr.CloseAll(context.Background())
		}
	}()

	type checkedFileInfo struct {
		path      string
		bytes     int
		sha256    string
		blocks    int
		revision  uint64
		noopMatch bool
	}
	checked := make([]checkedFileInfo, 0, len(cfg.OpenPaths))

	for _, p := range cfg.OpenPaths {
		absPath, err := filepath.Abs(p)
		if err != nil {
			return fmt.Errorf("resolve path %q: %w", p, err)
		}
		origBytes, err := os.ReadFile(absPath)
		if err != nil {
			return fmt.Errorf("read file %q: %w", absPath, err)
		}
		origSHA := sha256Hex(origBytes)

		dto, err := mgr.Open(ctx, absPath, "smoke-check")
		if err != nil {
			return fmt.Errorf("open session for %q: %w", absPath, err)
		}
		if dto.Document == nil {
			_ = mgr.CloseSubscriber(ctx, dto.SessionID, "smoke-check")
			return fmt.Errorf("nil parsed document for %q", absPath)
		}

		// Verify no-op ReplaceFullDocumentOp preserves exact SHA-256 identity.
		mutDTO, err := mgr.ApplyMutation(ctx, dto.SessionID, dto.Revision, mdpatch.ReplaceFullDocumentOp{
			RawMarkdown: dto.RawMarkdown,
		})
		if err != nil {
			_ = mgr.CloseSubscriber(ctx, dto.SessionID, "smoke-check")
			return fmt.Errorf("no-op session mutation failed for %q: %w", absPath, err)
		}
		if mutDTO.Dirty || mutDTO.Revision != dto.Revision {
			_ = mgr.CloseSubscriber(ctx, dto.SessionID, "smoke-check")
			return fmt.Errorf("no-op session mutation altered state for %q: dirty=%t rev=%d->%d", absPath, mutDTO.Dirty, dto.Revision, mutDTO.Revision)
		}

		scanned, err := mdscan.Scan(origBytes, nil)
		if err != nil {
			_ = mgr.CloseSubscriber(ctx, dto.SessionID, "smoke-check")
			return fmt.Errorf("mdscan.Scan %q: %w", absPath, err)
		}
		patchRes, err := mdpatch.Apply(origBytes, scanned, mdpatch.ReplaceFullDocumentOp{
			RawMarkdown: string(origBytes),
		})
		if err != nil {
			_ = mgr.CloseSubscriber(ctx, dto.SessionID, "smoke-check")
			return fmt.Errorf("mdpatch.Apply no-op %q: %w", absPath, err)
		}
		patchedSHA := sha256Hex(patchRes.NewBytes)
		if patchedSHA != origSHA || !bytes.Equal(patchRes.NewBytes, origBytes) {
			_ = mgr.CloseSubscriber(ctx, dto.SessionID, "smoke-check")
			return fmt.Errorf("no-op SHA-256 mismatch for %q: got %s want %s", absPath, patchedSHA, origSHA)
		}

		if err := mgr.CloseSubscriber(ctx, dto.SessionID, "smoke-check"); err != nil {
			return fmt.Errorf("close smoke subscriber %q: %w", absPath, err)
		}

		checked = append(checked, checkedFileInfo{
			path:      absPath,
			bytes:     len(origBytes),
			sha256:    origSHA,
			blocks:    len(dto.Document.Blocks),
			revision:  dto.Revision,
			noopMatch: true,
		})
	}

	if err := verifyDualSubscriberLiveSync(ctx, cfg, mgr, broadcaster); err != nil {
		return fmt.Errorf("dual-subscriber live sync verification: %w", err)
	}

	if err := verifyFiveLensPipeline(ctx, cfg, mgr, broadcaster); err != nil {
		return fmt.Errorf("five-lens pipeline verification: %w", err)
	}

	if err := verifyAssetHandlerLoopback(ctx, cfg, mgr); err != nil {
		return fmt.Errorf("assetserver loopback verification: %w", err)
	}

	if err := verifyWorkspaceRootAssetLoopback(ctx, mgr); err != nil {
		return fmt.Errorf("workspace root assetserver loopback verification: %w", err)
	}

	if err := mgr.CloseAll(ctx); err != nil {
		return fmt.Errorf("close session manager: %w", err)
	}
	mgrClosed = true

	if err := store.Close(); err != nil {
		return fmt.Errorf("close sidecar sqlite: %w", err)
	}
	storeClosed = true

	envFileDisplay := cfg.EnvFileUsed
	if envFileDisplay == "" {
		envFileDisplay = "<none>"
	}

	if logger != nil {
		logger.Info("smoke check completed",
			"stateDir", cfg.StateDir,
			"sidecarDB", store.DBPath(),
			"checkedFiles", len(checked),
			"assetLoopback", "200/403",
		)
	}

	fmt.Println("STATUS: OK (full pipeline smoke check)")
	fmt.Printf("StateDir: %s\n", cfg.StateDir)
	fmt.Printf("SidecarDB: %s\n", store.DBPath())
	fmt.Printf("AssetRelDir: %s\n", cfg.AssetRelDir)
	fmt.Printf("EnvFileUsed: %s\n", envFileDisplay)
	fmt.Printf("AutosaveEnabled: %t (debounce=%s)\n", cfg.AutosaveEnabled, cfg.AutosaveDebounce)
	fmt.Printf("WatcherDebounce: %s\n", cfg.WatcherDebounce)
	fmt.Printf("AtomicRetryTimeout: %s\n", cfg.AtomicRetryTimeout)
	fmt.Printf("SQLiteBusyTimeout: %s\n", cfg.SQLiteBusyTimeout)
	fmt.Printf("MaxRichFileBytes: %d\n", cfg.MaxRichFileBytes)
	fmt.Printf("SingleInstanceID: %s\n", cfg.SingleInstanceID)
	fmt.Printf("Window: %dx%d\n", cfg.WindowWidth, cfg.WindowHeight)
	fmt.Printf("LogLevel: %s\n", cfg.LogLevel)
	fmt.Println("AssetLoopbackCheck: 200 OK (valid png), 403 Forbidden (../../../../etc/passwd)")
	fmt.Println("WorkspaceRootAssetCheck: 200 OK (../shared/pic.png), 403 Forbidden (../../../../etc/passwd)")
	fmt.Println("DualSubscriberLiveSync: PASS (SubscriberCount=2, PatchTableOp -> session:updated, clean close)")
	fmt.Println("FiveLensPipelineCheck: PASS (5 surgical ops, dual-subscriber sync, EC-01, EC-02, SQLite 002 CardViews round-trip)")

	keys := make([]string, 0, len(cfg.Sources))
	for k := range cfg.Sources {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Println("Sources:")
	for _, k := range keys {
		fmt.Printf("  %s=%s\n", k, cfg.Sources[k])
	}

	fmt.Printf("CheckedFiles: %d\n", len(checked))
	for _, item := range checked {
		fmt.Printf("  file=%s bytes=%d blocks=%d rev=%d noopSHA256Match=%t sha256=%s\n",
			item.path, item.bytes, item.blocks, item.revision, item.noopMatch, item.sha256)
	}

	return nil
}

func verifyAssetHandlerLoopback(ctx context.Context, cfg *config.Config, mgr session.Manager) error {
	tmpDir, err := os.MkdirTemp("", "mdui-smoke-asset-*")
	if err != nil {
		return fmt.Errorf("create temp asset dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	docPath := filepath.Join(tmpDir, "smoke.md")
	if err := os.WriteFile(docPath, []byte("# Smoke\n"), 0o644); err != nil {
		return fmt.Errorf("write temp markdown: %w", err)
	}

	assetDir := filepath.Join(tmpDir, filepath.FromSlash(cfg.AssetRelDir))
	if err := os.MkdirAll(assetDir, 0o755); err != nil {
		return fmt.Errorf("create temp asset subdir: %w", err)
	}
	imgPath := filepath.Join(assetDir, "pixel.png")
	if err := os.WriteFile(imgPath, minimal1x1PNG, 0o644); err != nil {
		return fmt.Errorf("write temp png: %w", err)
	}

	dto, err := mgr.Open(ctx, docPath, "smoke-asset")
	if err != nil {
		return fmt.Errorf("open temp asset session: %w", err)
	}
	defer func() { _ = mgr.CloseSubscriber(context.Background(), dto.SessionID, "smoke-asset") }()

	srv := httptest.NewServer(assetserver.NewHandler(mgr))
	defer srv.Close()

	client := srv.Client()
	validRel := "./" + filepath.ToSlash(cfg.AssetRelDir) + "/pixel.png"
	validURL := fmt.Sprintf("%s%s?session=%s&rel=%s",
		srv.URL, assetserver.RoutePrefix, url.QueryEscape(dto.SessionID), url.QueryEscape(validRel))
	resp, err := client.Get(validURL)
	if err != nil {
		return fmt.Errorf("GET valid asset: %w", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("expected 200 OK for valid png, got %d", resp.StatusCode)
	}

	traversalURL := fmt.Sprintf("%s%s?session=%s&rel=%s",
		srv.URL, assetserver.RoutePrefix, url.QueryEscape(dto.SessionID), url.QueryEscape("../../../../etc/passwd"))
	resp2, err := client.Get(traversalURL)
	if err != nil {
		return fmt.Errorf("GET traversal asset: %w", err)
	}
	_, _ = io.Copy(io.Discard, resp2.Body)
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusForbidden {
		return fmt.Errorf("expected 403 Forbidden for path traversal, got %d", resp2.StatusCode)
	}

	return nil
}

func verifyDualSubscriberLiveSync(ctx context.Context, cfg *config.Config, mgr *session.DocumentSessionManager, broadcaster *smokeBroadcaster) error {
	var targetPath string
	var cleanupTmp func()

	if len(cfg.OpenPaths) > 0 {
		if abs, err := filepath.Abs(cfg.OpenPaths[0]); err == nil {
			targetPath = abs
		}
	}

	if targetPath != "" {
		raw, err := os.ReadFile(targetPath)
		if err != nil {
			targetPath = ""
		} else if doc, err := mdscan.Scan(raw, nil); err != nil || findFirstTableBlock(doc) == nil {
			targetPath = ""
		}
	}

	if targetPath == "" {
		tmpDir, err := os.MkdirTemp("", "mdui-smoke-sync-*")
		if err != nil {
			return fmt.Errorf("create temp sync dir: %w", err)
		}
		cleanupTmp = func() { _ = os.RemoveAll(tmpDir) }
		targetPath = filepath.Join(tmpDir, "sync-fixture.md")
		fixture := "# Dual Sync Smoke\n\n| ColA | ColB |\n| --- | --- |\n| one | two |\n"
		if err := os.WriteFile(targetPath, []byte(fixture), 0o644); err != nil {
			cleanupTmp()
			return fmt.Errorf("write temp sync fixture: %w", err)
		}
	}
	if cleanupTmp != nil {
		defer cleanupTmp()
	}

	broadcaster.startRecording()
	defer broadcaster.stopRecording()

	dto1, err := mgr.Open(ctx, targetPath, "smoke-win-1")
	if err != nil {
		return fmt.Errorf("open smoke-win-1: %w", err)
	}
	defer func() { _ = mgr.CloseSubscriber(context.Background(), dto1.SessionID, "smoke-win-1") }()

	dto2, err := mgr.Open(ctx, targetPath, "smoke-win-2")
	if err != nil {
		return fmt.Errorf("open smoke-win-2: %w", err)
	}
	defer func() { _ = mgr.CloseSubscriber(context.Background(), dto2.SessionID, "smoke-win-2") }()

	if dto2.SessionID != dto1.SessionID {
		return fmt.Errorf("expected shared session id, got %q vs %q", dto1.SessionID, dto2.SessionID)
	}
	if dto2.SubscriberCount != 2 {
		return fmt.Errorf("expected SubscriberCount == 2, got %d", dto2.SubscriberCount)
	}

	tblBlock := findFirstTableBlock(dto2.Document)
	if tblBlock == nil || tblBlock.Table == nil || len(tblBlock.Table.Rows) == 0 || len(tblBlock.Table.Headers) == 0 {
		return fmt.Errorf("fixture %q has no non-empty GFM table for PatchTableOp", targetPath)
	}

	broadcaster.startRecording()
	mutDTO, err := mgr.ApplyMutation(ctx, dto2.SessionID, dto2.Revision, mdpatch.PatchTableOp{
		BlockID: tblBlock.ID,
		CellEdits: []mdpatch.TableCellEdit{
			{Row: 0, Col: 0, Value: "smoke-synced"},
		},
	})
	if err != nil {
		return fmt.Errorf("PatchTableOp failed: %w", err)
	}
	if mutDTO.Revision != dto2.Revision+1 {
		return fmt.Errorf("expected revision %d, got %d", dto2.Revision+1, mutDTO.Revision)
	}

	eventsAfterMut := broadcaster.snapshot()
	foundUpdated := false
	for _, ev := range eventsAfterMut {
		if ev.EventName == "session:updated" && ev.SessionID == dto2.SessionID && ev.Revision == mutDTO.Revision {
			foundUpdated = true
			break
		}
	}
	if !foundUpdated {
		return fmt.Errorf("expected session:updated event for PatchTableOp rev=%d", mutDTO.Revision)
	}

	if err := mgr.CloseSubscriber(ctx, dto2.SessionID, "smoke-win-1"); err != nil {
		return fmt.Errorf("close smoke-win-1: %w", err)
	}
	if err := mgr.CloseSubscriber(ctx, dto2.SessionID, "smoke-win-2"); err != nil {
		return fmt.Errorf("close smoke-win-2: %w", err)
	}
	return nil
}

const fiveLensSmokeFixture = "---\n" +
	"# Metadata chung cho E2E 5 Lenses\n" +
	"title: \"Tài liệu E2E 5 Lenses (mdui)\"\n" +
	"author: Antigravity # keep-yaml-comment\n" +
	"tags:\n" +
	"  - markdown\n" +
	"  - kanban\n" +
	"  - vietnamese\n" +
	"version: 1\n" +
	"---\n\n" +
	"# Kiểm thử 5 Lenses E2E\n\n" +
	"Văn bản NFC: **Tiếng Việt có dấu** (Đà Nẵng, phở bò), NFD: Tie\u0302\u0301ng Vie\u0323\u0302t, và Emoji ZWJ 👨‍👩‍👧‍👦.\n\n" +
	"> [!NOTE]\n" +
	"> Ghi chú GitHub Alert để kiểm tra passthrough & preservation.\n\n" +
	"```mermaid\n" +
	"flowchart LR\n" +
	"  A[Markdown] --> B[5 Lenses]\n" +
	"```\n\n" +
	"$$\n" +
	"E = mc^2\n" +
	"$$\n\n" +
	"<details>\n" +
	"<summary>Chi tiết HTML thô</summary>\n" +
	"Nội dung HTML `<details>` được bảo toàn nguyên vẹn.\n" +
	"</details>\n\n" +
	"| Task | Owner | Status |\n" +
	"| :--- | :--- | :---: |\n" +
	"| Core Parser | Backend | Ready |\n" +
	"| Shell UI | Frontend | Pending |\n\n" +
	"## Todo\n\n" +
	"Ghi chú đầu cột Todo (EC-01).\n\n" +
	"- [ ] Chuẩn hóa dữ liệu NFC/NFD và 👨‍👩‍👧‍👦\n" +
	"  - [ ] Kiểm tra sub-task cấp 2\n" +
	"- [x] Khởi tạo schema SQLite 002\n\n" +
	"Ghi chú chân cột Todo (EC-01).\n\n" +
	"## Doing\n\n" +
	"Ghi chú đầu cột Doing (EC-01).\n\n" +
	"- [ ] Tích hợp 5 Lenses đồng bộ RAM\n\n" +
	"Ghi chú chân cột Doing (EC-01).\n\n" +
	"---\n\n" +
	"## Modules\n\n" +
	"### Backend Core\n\n" +
	"- **Owner**: Backend\n" +
	"- **Status**: Active\n\n" +
	"Xử lý `mdscan` và `mdpatch` thuần Go.\n\n" +
	"### Frontend Shell\n\n" +
	"- **Owner**: Frontend\n" +
	"- **Status**: Ready\n\n" +
	"Giao diện Wails v3 & React 19 không chứa ByteRange.\n\n" +
	"---\n\n" +
	"Slide Setext H2\n" +
	"---\n\n" +
	"Kiểm tra `EC-02` với fenced `---` bên dưới:\n\n" +
	"```markdown\n" +
	"---\n" +
	"fenced_dash: true\n" +
	"---\n" +
	"```\n"

func verifyFiveLensPipeline(ctx context.Context, _ *config.Config, mgr *session.DocumentSessionManager, broadcaster *smokeBroadcaster) error {
	tmpDir, err := os.MkdirTemp("", "mdui-smoke-5lens-*")
	if err != nil {
		return fmt.Errorf("create temp 5-lens dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	docPath := filepath.Join(tmpDir, "sample-5lenses-e2e.md")
	if err := os.WriteFile(docPath, []byte(fiveLensSmokeFixture), 0o644); err != nil {
		return fmt.Errorf("write temp 5-lens fixture: %w", err)
	}

	dto1, err := mgr.Open(ctx, docPath, "smoke-5l-win-1")
	if err != nil {
		return fmt.Errorf("open smoke-5l-win-1: %w", err)
	}
	closedWin1 := false
	defer func() {
		if !closedWin1 {
			_ = mgr.CloseSubscriber(context.Background(), dto1.SessionID, "smoke-5l-win-1")
		}
	}()

	dto2, err := mgr.Open(ctx, docPath, "smoke-5l-win-2")
	if err != nil {
		return fmt.Errorf("open smoke-5l-win-2: %w", err)
	}
	closedWin2 := false
	defer func() {
		if !closedWin2 {
			_ = mgr.CloseSubscriber(context.Background(), dto2.SessionID, "smoke-5l-win-2")
		}
	}()

	if dto2.SessionID != dto1.SessionID {
		return fmt.Errorf("expected shared session id, got %q vs %q", dto1.SessionID, dto2.SessionID)
	}
	if dto2.SubscriberCount != 2 {
		return fmt.Errorf("expected SubscriberCount == 2, got %d", dto2.SubscriberCount)
	}

	// Simulate independent per-window local activeLens plus persisted sidecar ActiveLens.
	win1LocalLens := sidecar.LensKanban
	win2LocalLens := sidecar.LensSlides
	persistedLens := sidecar.LensCards
	if _, err := mgr.UpdateUIState(ctx, dto1.SessionID, sidecar.UIStatePatch{
		ActiveLens: &persistedLens,
	}); err != nil {
		return fmt.Errorf("set initial ActiveLens: %w", err)
	}

	curDTO := dto2
	applyAndVerifySync := func(stepName string, op mdpatch.MutationOp) error {
		broadcaster.startRecording()
		defer broadcaster.stopRecording()

		nextDTO, err := mgr.ApplyMutation(ctx, curDTO.SessionID, curDTO.Revision, op)
		if err != nil {
			return fmt.Errorf("%s failed: %w", stepName, err)
		}
		if nextDTO.Revision != curDTO.Revision+1 {
			return fmt.Errorf("%s expected revision %d, got %d", stepName, curDTO.Revision+1, nextDTO.Revision)
		}

		eventsAfter := broadcaster.snapshot()
		var matched *session.SessionEvent
		for i := range eventsAfter {
			ev := &eventsAfter[i]
			if ev.EventName == "session:updated" && ev.SessionID == curDTO.SessionID && ev.Revision == nextDTO.Revision {
				matched = ev
				break
			}
		}
		if matched == nil {
			return fmt.Errorf("%s missing session:updated event rev=%d", stepName, nextDTO.Revision)
		}
		evDTO, ok := matched.Payload.(*session.SessionViewDTO)
		if !ok || evDTO == nil {
			return fmt.Errorf("%s unexpected session:updated payload type %T", stepName, matched.Payload)
		}
		if evDTO.UIState.ActiveLens != persistedLens {
			return fmt.Errorf("%s clobbered UIState.ActiveLens: got %q want %q", stepName, evDTO.UIState.ActiveLens, persistedLens)
		}
		if win1LocalLens != sidecar.LensKanban || win2LocalLens != sidecar.LensSlides {
			return fmt.Errorf("%s clobbered window local activeLens", stepName)
		}

		curDTO = nextDTO
		return nil
	}

	// 1. Lens 1 / Frontmatter: PatchFrontmatterOp preserving YAML # comments
	if err := applyAndVerifySync("PatchFrontmatterOp", mdpatch.PatchFrontmatterOp{
		Upserts: []mdpatch.FrontmatterEntry{
			{Key: "version", Value: 2},
			{Key: "smokeStatus", Value: "verified"},
		},
	}); err != nil {
		return err
	}
	if !strings.Contains(curDTO.RawMarkdown, "# Metadata chung cho E2E 5 Lenses") ||
		!strings.Contains(curDTO.RawMarkdown, "# keep-yaml-comment") ||
		!strings.Contains(curDTO.RawMarkdown, "smokeStatus: verified") {
		return errors.New("PatchFrontmatterOp failed to preserve YAML # comments or apply upsert")
	}

	// 2. Lens 2 / DataGrid: PatchTableOp cell edit
	tblBlk := findFirstTableBlock(curDTO.Document)
	if tblBlk == nil || tblBlk.Table == nil || len(tblBlk.Table.Rows) < 2 || len(tblBlk.Table.Headers) < 3 {
		return errors.New("5-lens fixture missing expected GFM table")
	}
	if err := applyAndVerifySync("PatchTableOp", mdpatch.PatchTableOp{
		BlockID: tblBlk.ID,
		CellEdits: []mdpatch.TableCellEdit{
			{Row: 1, Col: 2, Value: "Done"},
		},
	}); err != nil {
		return err
	}
	updatedTbl := findFirstTableBlock(curDTO.Document)
	if updatedTbl == nil || updatedTbl.Table == nil || updatedTbl.Table.Rows[1][2] != "Done" {
		return errors.New("PatchTableOp cell edit did not update table row")
	}

	// 3. Lens 3 / Kanban: MoveKanbanTaskOp preserving EC-01 header/footer notes
	kanbanH2 := curDTO.Document.KanbanByLevel[2]
	if len(kanbanH2) < 2 {
		return fmt.Errorf("expected at least 2 H2 Kanban columns, got %d", len(kanbanH2))
	}
	var todoSec, doingSec *mdscan.KanbanSection
	for i := range kanbanH2 {
		switch kanbanH2[i].Title {
		case "Todo":
			todoSec = &kanbanH2[i]
		case "Doing":
			doingSec = &kanbanH2[i]
		}
	}
	if todoSec == nil || doingSec == nil {
		return errors.New("missing Todo or Doing Kanban columns")
	}
	if len(todoSec.TaskIDs) < 2 || len(todoSec.HeaderNoteIDs) == 0 || len(todoSec.FooterNoteIDs) == 0 ||
		len(doingSec.HeaderNoteIDs) == 0 || len(doingSec.FooterNoteIDs) == 0 {
		return errors.New("Kanban columns missing expected tasks or EC-01 header/footer notes")
	}
	if err := applyAndVerifySync("MoveKanbanTaskOp", mdpatch.MoveKanbanTaskOp{
		TaskBlockID:          todoSec.TaskIDs[0],
		TargetHeadingBlockID: doingSec.HeadingBlockID,
		TargetIndex:          0,
		HeadingLevel:         2,
	}); err != nil {
		return err
	}
	afterKanban := curDTO.Document.KanbanByLevel[2]
	var todoAfter, doingAfter *mdscan.KanbanSection
	for i := range afterKanban {
		switch afterKanban[i].Title {
		case "Todo":
			todoAfter = &afterKanban[i]
		case "Doing":
			doingAfter = &afterKanban[i]
		}
	}
	if todoAfter == nil || doingAfter == nil || len(todoAfter.TaskIDs) != 1 || len(doingAfter.TaskIDs) != 2 {
		return errors.New("MoveKanbanTaskOp did not move task cleanly from Todo to Doing")
	}
	if len(todoAfter.HeaderNoteIDs) == 0 || len(todoAfter.FooterNoteIDs) == 0 ||
		len(doingAfter.HeaderNoteIDs) == 0 || len(doingAfter.FooterNoteIDs) == 0 {
		return errors.New("MoveKanbanTaskOp dropped EC-01 HeaderNoteIDs or FooterNoteIDs")
	}
	for _, note := range []string{
		"Ghi chú đầu cột Todo (EC-01).",
		"Ghi chú chân cột Todo (EC-01).",
		"Ghi chú đầu cột Doing (EC-01).",
		"Ghi chú chân cột Doing (EC-01).",
		"Kiểm tra sub-task cấp 2",
	} {
		if !strings.Contains(curDTO.RawMarkdown, note) {
			return fmt.Errorf("MoveKanbanTaskOp lost expected content %q", note)
		}
	}

	// 4. Lens 4 / Cards: PatchStructuredSectionOp preserving BoldKey & untouched siblings
	if len(curDTO.Document.StructuredSectionGroups) == 0 || len(curDTO.Document.StructuredSectionGroups[0].Sections) < 2 {
		return errors.New("5-lens fixture missing StructuredSectionGroups with >= 2 sibling sections")
	}
	targetSec := curDTO.Document.StructuredSectionGroups[0].Sections[0]
	patchedTitle := "Backend Core (Patched)"
	patchedKVs := []mdpatch.SectionKeyValueEntry{
		{Key: "Owner", Value: "Backend"},
		{Key: "Status", Value: "Verified"},
	}
	patchedBody := "Đã vá section Lens 4 với **BoldKey** bảo toàn."
	if err := applyAndVerifySync("PatchStructuredSectionOp", mdpatch.PatchStructuredSectionOp{
		HeadingBlockID: targetSec.HeadingBlockID,
		Title:          &patchedTitle,
		KeyValues:      &patchedKVs,
		BodyMarkdown:   &patchedBody,
	}); err != nil {
		return err
	}
	if curDTO.Document.StructuredSectionGroups[0].Sections[0].Title != patchedTitle {
		return errors.New("PatchStructuredSectionOp did not update section title")
	}
	if !strings.Contains(curDTO.RawMarkdown, "- **Owner**: Backend") ||
		!strings.Contains(curDTO.RawMarkdown, "- **Status**: Verified") ||
		!strings.Contains(curDTO.RawMarkdown, "### Frontend Shell") ||
		!strings.Contains(curDTO.RawMarkdown, "- **Owner**: Frontend") ||
		!strings.Contains(curDTO.RawMarkdown, "Giao diện Wails v3 & React 19 không chứa ByteRange.") {
		return errors.New("PatchStructuredSectionOp failed to preserve BoldKey or untouched sibling section")
	}

	// 5. Lens 5 / Slides: ReorderSlidesOp preserving EC-02 Setext H2, fenced ---, YAML Frontmatter
	if len(curDTO.Document.Slides) != 3 {
		return fmt.Errorf("expected 3 slides, got %d", len(curDTO.Document.Slides))
	}
	if err := applyAndVerifySync("ReorderSlidesOp", mdpatch.ReorderSlidesOp{
		SlideOrder: []int{2, 0, 1},
	}); err != nil {
		return err
	}
	if len(curDTO.Document.Slides) != 3 ||
		curDTO.Document.Slides[0].Title != "Slide Setext H2" ||
		curDTO.Document.Slides[1].Title != "Kiểm thử 5 Lenses E2E" ||
		curDTO.Document.Slides[2].Title != "Modules" {
		return fmt.Errorf("ReorderSlidesOp produced unexpected slide order: %+v", curDTO.Document.Slides)
	}

	// Verify EC-02 & rich content preservation across all 5 ops
	if curDTO.Document.Frontmatter == nil || !curDTO.Document.Frontmatter.Valid ||
		!strings.Contains(curDTO.RawMarkdown, "# keep-yaml-comment") {
		return errors.New("ReorderSlidesOp corrupted YAML Frontmatter")
	}
	foundSetext := false
	foundFencedDash := false
	foundAlert := false
	foundMermaid := false
	foundMath := false
	for i := range curDTO.Document.Blocks {
		b := &curDTO.Document.Blocks[i]
		if b.Kind == mdscan.BlockKindHeading && b.Heading != nil && b.Heading.Setext && b.Heading.Text == "Slide Setext H2" {
			foundSetext = true
		}
		if b.Kind == mdscan.BlockKindCodeBlock && b.Code != nil && b.Code.Language == "markdown" && strings.Contains(b.Code.Content, "---") {
			foundFencedDash = true
		}
		if b.Kind == mdscan.BlockKindAlert {
			foundAlert = true
		}
		if b.Kind == mdscan.BlockKindCodeBlock && b.Code != nil && b.Code.IsMermaid {
			foundMermaid = true
		}
		if b.Kind == mdscan.BlockKindMathBlock {
			foundMath = true
		}
	}
	if !foundSetext || !foundFencedDash || !foundAlert || !foundMermaid || !foundMath {
		return fmt.Errorf("missing preserved rich blocks after 5-lens pipeline: setext=%t fenced=%t alert=%t mermaid=%t math=%t",
			foundSetext, foundFencedDash, foundAlert, foundMermaid, foundMath)
	}
	for _, mustKeep := range []string{
		"**Tiếng Việt có dấu**",
		"Tie\u0302\u0301ng Vie\u0323\u0302t",
		"👨‍👩‍👧‍👦",
		"<details>",
	} {
		if !strings.Contains(curDTO.RawMarkdown, mustKeep) {
			return fmt.Errorf("5-lens pipeline lost %q", mustKeep)
		}
	}

	// Verify Save + SQLite 002 CardViews & KanbanHeadingLv round-trip
	saveReceipt, err := mgr.Save(ctx, curDTO.SessionID)
	if err != nil {
		return fmt.Errorf("save 5-lens session: %w", err)
	}
	if saveReceipt.Revision != curDTO.Revision {
		return fmt.Errorf("save revision mismatch: got %d want %d", saveReceipt.Revision, curDTO.Revision)
	}
	diskBytes, err := os.ReadFile(docPath)
	if err != nil {
		return fmt.Errorf("read saved 5-lens file: %w", err)
	}
	if string(diskBytes) != curDTO.RawMarkdown {
		return errors.New("saved disk bytes do not match RAM RawMarkdown")
	}

	lv2 := 2
	if _, err := mgr.UpdateUIState(ctx, curDTO.SessionID, sidecar.UIStatePatch{
		KanbanHeadingLv: &lv2,
		CardViews: map[string]sidecar.CardViewConfig{
			"sections#0": {
				SearchQuery: "Backend",
				AttributeFilters: map[string][]string{
					"Owner": {"Backend"},
				},
			},
		},
	}); err != nil {
		return fmt.Errorf("UpdateUIState CardViews & KanbanHeadingLv: %w", err)
	}

	if err := mgr.CloseSubscriber(ctx, curDTO.SessionID, "smoke-5l-win-1"); err != nil {
		return fmt.Errorf("close smoke-5l-win-1: %w", err)
	}
	closedWin1 = true
	if err := mgr.CloseSubscriber(ctx, curDTO.SessionID, "smoke-5l-win-2"); err != nil {
		return fmt.Errorf("close smoke-5l-win-2: %w", err)
	}
	closedWin2 = true

	reopenDTO, err := mgr.Open(ctx, docPath, "smoke-5l-reopen")
	if err != nil {
		return fmt.Errorf("reopen 5-lens session: %w", err)
	}
	defer func() {
		_ = mgr.CloseSubscriber(context.Background(), reopenDTO.SessionID, "smoke-5l-reopen")
	}()

	if reopenDTO.Dirty {
		return errors.New("reopened saved 5-lens session is unexpectedly dirty")
	}
	if reopenDTO.UIState.ActiveLens != persistedLens {
		return fmt.Errorf("reopen ActiveLens mismatch: got %q want %q", reopenDTO.UIState.ActiveLens, persistedLens)
	}
	if reopenDTO.UIState.KanbanHeadingLv != 2 {
		return fmt.Errorf("reopen KanbanHeadingLv mismatch: got %d want 2", reopenDTO.UIState.KanbanHeadingLv)
	}
	cv, ok := reopenDTO.UIState.CardViews["sections#0"]
	if !ok || cv.SearchQuery != "Backend" || len(cv.AttributeFilters["Owner"]) != 1 || cv.AttributeFilters["Owner"][0] != "Backend" {
		return fmt.Errorf("reopen SQLite 002 CardViews round-trip mismatch: %+v", reopenDTO.UIState.CardViews)
	}

	return nil
}

func findFirstTableBlock(doc *mdscan.ParsedDocument) *mdscan.Block {
	if doc == nil {
		return nil
	}
	for i := range doc.Blocks {
		if doc.Blocks[i].Kind == mdscan.BlockKindTable && doc.Blocks[i].Table != nil {
			return &doc.Blocks[i]
		}
	}
	return nil
}

func verifyWorkspaceRootAssetLoopback(ctx context.Context, mgr session.Manager) error {
	wsRoot, err := os.MkdirTemp("", "mdui-smoke-ws-asset-*")
	if err != nil {
		return fmt.Errorf("create temp workspace dir: %w", err)
	}
	defer os.RemoveAll(wsRoot)

	subDir := filepath.Join(wsRoot, "sub")
	sharedDir := filepath.Join(wsRoot, "shared")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		return fmt.Errorf("create sub dir: %w", err)
	}
	if err := os.MkdirAll(sharedDir, 0o755); err != nil {
		return fmt.Errorf("create shared dir: %w", err)
	}

	docPath := filepath.Join(subDir, "doc.md")
	if err := os.WriteFile(docPath, []byte("# Sub Doc\n\n![pic](../shared/pic.png)\n"), 0o644); err != nil {
		return fmt.Errorf("write sub/doc.md: %w", err)
	}
	picPath := filepath.Join(sharedDir, "pic.png")
	if err := os.WriteFile(picPath, minimal1x1PNG, 0o644); err != nil {
		return fmt.Errorf("write shared/pic.png: %w", err)
	}

	dto, err := mgr.Open(ctx, docPath, "smoke-ws-asset")
	if err != nil {
		return fmt.Errorf("open sub/doc.md: %w", err)
	}
	defer func() { _ = mgr.CloseSubscriber(context.Background(), dto.SessionID, "smoke-ws-asset") }()

	if err := mgr.RegisterWorkspaceRoot(dto.SessionID, wsRoot); err != nil {
		return fmt.Errorf("RegisterWorkspaceRoot: %w", err)
	}

	srv := httptest.NewServer(assetserver.NewHandler(mgr))
	defer srv.Close()

	client := srv.Client()
	validURL := fmt.Sprintf("%s%s?session=%s&rel=%s",
		srv.URL, assetserver.RoutePrefix, url.QueryEscape(dto.SessionID), url.QueryEscape("../shared/pic.png"))
	resp, err := client.Get(validURL)
	if err != nil {
		return fmt.Errorf("GET ../shared/pic.png: %w", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("expected 200 OK for ../shared/pic.png, got %d", resp.StatusCode)
	}

	traversalURL := fmt.Sprintf("%s%s?session=%s&rel=%s",
		srv.URL, assetserver.RoutePrefix, url.QueryEscape(dto.SessionID), url.QueryEscape("../../../../etc/passwd"))
	resp2, err := client.Get(traversalURL)
	if err != nil {
		return fmt.Errorf("GET traversal asset: %w", err)
	}
	_, _ = io.Copy(io.Discard, resp2.Body)
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusForbidden {
		return fmt.Errorf("expected 403 Forbidden for traversal, got %d", resp2.StatusCode)
	}

	return nil
}

func ensureStateDirWritable(stateDir string) error {
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return fmt.Errorf("create state dir %q: %w", stateDir, err)
	}
	probe, err := os.CreateTemp(stateDir, ".mdui-smoke-probe-*")
	if err != nil {
		return fmt.Errorf("create write probe in %q: %w", stateDir, err)
	}
	probePath := probe.Name()
	defer os.Remove(probePath)

	if _, err := probe.WriteString("mdui-smoke-ok"); err != nil {
		_ = probe.Close()
		return fmt.Errorf("write probe %q: %w", probePath, err)
	}
	if err := probe.Close(); err != nil {
		return fmt.Errorf("close probe %q: %w", probePath, err)
	}
	return nil
}

func runDesktopGUI(ctx context.Context, cfg *config.Config, logger *slog.Logger) error {
	wd, err := os.Getwd()
	if err != nil {
		wd = ""
	}
	startupPaths := resolveCLIPaths(cfg.OpenPaths, wd)

	broadcaster := wailsapi.NewWailsBroadcaster(nil)
	sessionSvc := wailsapi.NewSessionService(nil)
	workspaceSvc := wailsapi.NewWorkspaceService(cfg, nil, nil, nil)
	windowSvc := wailsapi.NewWindowService(cfg, nil, nil, broadcaster)
	assetSlot := &swappableHandler{}

	var (
		stateMu    sync.RWMutex
		mainWindow *application.WebviewWindow
		sessionMgr session.Manager
		store      *sidecar.SQLiteStore
	)

	// Create Wails application BEFORE opening SQLite so second-instance launches
	// forward arguments and exit immediately without touching sidecar.sqlite3.
	app := application.New(application.Options{
		Name:        "mdui",
		Description: "Markdown Visual & Structured UI Editor",
		Logger:      logger,
		Services: []application.Service{
			application.NewService(sessionSvc),
			application.NewService(workspaceSvc),
			application.NewService(windowSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(frontend.Assets()),
			Middleware: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if strings.HasPrefix(r.URL.Path, assetserver.RoutePrefix) {
						assetSlot.ServeHTTP(w, r)
						return
					}
					next.ServeHTTP(w, r)
				})
			},
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: cfg.SingleInstanceID,
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				paths := parseSecondInstancePaths(data.Args, data.WorkingDir)

				stateMu.RLock()
				win := mainWindow
				stateMu.RUnlock()

				if win != nil {
					if win.IsMinimised() {
						win.UnMinimise()
					}
					win.Show()
					win.Focus()
				}

				if len(paths) > 0 {
					logger.Info("received second-instance paths", "paths", paths)
					broadcaster.Emit("app:open-paths", wailsapi.PathsEvent{
						Paths:          paths,
						TargetWindowID: "win-main",
					})
				}
			},
		},
		OnShutdown: func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			stateMu.RLock()
			mgr := sessionMgr
			st := store
			stateMu.RUnlock()

			if mgr != nil {
				_ = mgr.CloseAll(shutdownCtx)
			}
			if st != nil {
				_ = st.Close()
			}
		},
	})

	openedStore, err := sidecar.OpenSQLite(ctx, cfg.StateDir, int(cfg.SQLiteBusyTimeout.Milliseconds()))
	if err != nil {
		return fmt.Errorf("open sidecar sqlite: %w", err)
	}
	defer func() {
		_ = openedStore.Close()
	}()

	files := fsatomic.NewOSAtomicStore(cfg.AtomicRetryTimeout, cfg.WatcherDebounce)
	mgr := session.NewManager(cfg, files, openedStore, broadcaster)
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mgr.CloseAll(shutdownCtx)
	}()

	broadcaster.SetApp(app)
	wailsapi.AttachSessionManager(sessionSvc, mgr)
	wailsapi.AttachWorkspaceDeps(workspaceSvc, openedStore, mgr, app, startupPaths)
	wailsapi.AttachWindowDeps(windowSvc, app, mgr, broadcaster)
	assetSlot.Set(assetserver.NewHandler(mgr))

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "mdui",
		Width:          cfg.WindowWidth,
		Height:         cfg.WindowHeight,
		MinWidth:       640,
		MinHeight:      420,
		EnableFileDrop: true,
		URL:            "/?windowId=win-main",
	})

	stateMu.Lock()
	mainWindow = win
	sessionMgr = mgr
	store = openedStore
	stateMu.Unlock()

	win.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		if event == nil || event.Context() == nil {
			return
		}
		rawDropped := event.Context().DroppedFiles()
		cleaned := resolveCLIPaths(rawDropped, "")
		if len(cleaned) == 0 {
			return
		}
		broadcaster.Emit("window:files-dropped", wailsapi.PathsEvent{
			Paths:          cleaned,
			TargetWindowID: "win-main",
		})
	})

	win.OnWindowEvent(events.Common.WindowClosing, func(_ *application.WindowEvent) {
		closeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = mgr.CloseWindowSubscribers(closeCtx, "win-main")
	})

	return app.Run()
}

// parseSecondInstancePaths strips CLI flags from data.Args[1:] and resolves
// positional file/folder paths against workDir.
func parseSecondInstancePaths(args []string, workDir string) []string {
	if len(args) <= 1 {
		return []string{}
	}
	positional := extractPositionalOpenArgs(args[1:])
	return resolveCLIPaths(positional, workDir)
}

func extractPositionalOpenArgs(args []string) []string {
	fs := flag.NewFlagSet("mdui", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var (
		dummyStr  string
		dummyBool bool
		dummyInt  int
		dummyI64  int64
	)
	fs.StringVar(&dummyStr, "env-file", "", "")
	fs.StringVar(&dummyStr, "state-dir", "", "")
	fs.StringVar(&dummyStr, "asset-rel-dir", "", "")
	fs.BoolVar(&dummyBool, "autosave", false, "")
	fs.IntVar(&dummyInt, "autosave-debounce-ms", 0, "")
	fs.IntVar(&dummyInt, "watcher-debounce-ms", 0, "")
	fs.IntVar(&dummyInt, "atomic-retry-ms", 0, "")
	fs.IntVar(&dummyInt, "sqlite-busy-ms", 0, "")
	fs.Int64Var(&dummyI64, "max-rich-bytes", 0, "")
	fs.StringVar(&dummyStr, "instance-id", "", "")
	fs.IntVar(&dummyInt, "width", 0, "")
	fs.IntVar(&dummyInt, "height", 0, "")
	fs.StringVar(&dummyStr, "log-level", "", "")
	fs.BoolVar(&dummyBool, "smoke-check", false, "")

	if err := fs.Parse(args); err == nil {
		return fs.Args()
	}

	// Fallback: tolerate unknown flags in second-instance args without dropping trailing paths.
	valueFlags := map[string]bool{
		"env-file":             true,
		"state-dir":            true,
		"asset-rel-dir":        true,
		"autosave-debounce-ms": true,
		"watcher-debounce-ms":  true,
		"atomic-retry-ms":      true,
		"sqlite-busy-ms":       true,
		"max-rich-bytes":       true,
		"instance-id":          true,
		"width":                true,
		"height":               true,
		"log-level":            true,
	}

	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			trimmed := strings.TrimLeft(arg, "-")
			name, _, hasEq := strings.Cut(trimmed, "=")
			if !hasEq && valueFlags[name] && i+1 < len(args) {
				i++
			}
			continue
		}
		positional = append(positional, arg)
	}
	return positional
}

func resolveCLIPaths(rawPaths []string, baseDir string) []string {
	out := make([]string, 0, len(rawPaths))
	seen := make(map[string]struct{}, len(rawPaths))
	for _, raw := range rawPaths {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		candidate := filepath.FromSlash(trimmed)
		if !filepath.IsAbs(candidate) && baseDir != "" {
			candidate = filepath.Join(baseDir, candidate)
		}
		if abs, err := filepath.Abs(candidate); err == nil {
			candidate = abs
		}
		candidate = filepath.Clean(candidate)
		if _, dup := seen[candidate]; dup {
			continue
		}
		seen[candidate] = struct{}{}
		out = append(out, candidate)
	}
	return out
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func parseSlogLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

var _ = errors.Is
