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
