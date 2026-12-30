package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/fsatomic"
	"github.com/antigravity/mdui/internal/session"
	"github.com/antigravity/mdui/internal/sidecar"
	"github.com/antigravity/mdui/internal/testutil"
)

func TestRunSmokeCheck_FiveLensesE2EFixtureAndOutput(t *testing.T) {
	tmpRoot := t.TempDir()
	stateDir := filepath.Join(tmpRoot, "state")
	fixturePath := filepath.Join(testutil.RepoRoot(t), "testdata", "fixtures", "sample-5lenses-e2e.md")

	cfg, err := config.Load(
		[]string{"-state-dir", stateDir, "-smoke-check", fixturePath},
		nil,
		config.WithWorkDir(tmpRoot),
	)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}

	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w
	defer func() {
		os.Stdout = origStdout
	}()

	var outBuf bytes.Buffer
	copyDone := make(chan error, 1)
	go func() {
		_, cpErr := io.Copy(&outBuf, r)
		copyDone <- cpErr
	}()

	runErr := runSmokeCheck(context.Background(), cfg, nil)
	_ = w.Close()
	os.Stdout = origStdout
	if cpErr := <-copyDone; cpErr != nil {
		_ = r.Close()
		t.Fatalf("read captured stdout: %v", cpErr)
	}
	_ = r.Close()

	if runErr != nil {
		t.Fatalf("runSmokeCheck failed: %v", runErr)
	}

	stdout := outBuf.String()
	for _, want := range []string{
		"STATUS: OK (full pipeline smoke check)",
		"DualSubscriberLiveSync: PASS",
		"FiveLensPipelineCheck: PASS",
		"AssetLoopbackCheck: 200 OK",
		"WorkspaceRootAssetCheck: 200 OK",
		"noopSHA256Match=true",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("smoke-check stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestVerifyFiveLensPipelineDirect(t *testing.T) {
	ctx := context.Background()
	stateDir := t.TempDir()

	store, err := sidecar.OpenSQLite(ctx, stateDir, 5000)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer func() { _ = store.Close() }()

	cfg, err := config.Load([]string{"-state-dir", stateDir}, nil, config.WithWorkDir(stateDir))
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	files := fsatomic.NewOSAtomicStore(cfg.AtomicRetryTimeout, cfg.WatcherDebounce)
	broadcaster := &smokeBroadcaster{}
	mgr := session.NewManager(cfg, files, store, broadcaster)
	defer func() { _ = mgr.CloseAll(context.Background()) }()

	if err := verifyFiveLensPipeline(ctx, cfg, mgr, broadcaster); err != nil {
		t.Fatalf("verifyFiveLensPipeline failed: %v", err)
	}
}
