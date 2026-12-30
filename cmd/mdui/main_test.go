package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/antigravity/mdui/internal/config"
)

func TestParseSecondInstancePaths(t *testing.T) {
	workDir := t.TempDir()
	docA := filepath.Join(workDir, "docs", "readme.md")
	docB := filepath.Join(workDir, "notes.markdown")
	absOutside := filepath.Join(t.TempDir(), "other.md")

	args := []string{
		"mdui.exe",
		"-log-level", "debug",
		"-instance-id=custom.id",
		"-autosave=true",
		"-width", "1200",
		"docs/readme.md",
		"./notes.markdown",
		absOutside,
		"docs/readme.md", // duplicate should be collapsed
	}

	got := parseSecondInstancePaths(args, workDir)
	want := []string{
		filepath.Clean(docA),
		filepath.Clean(docB),
		filepath.Clean(absOutside),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseSecondInstancePaths mismatch:\n got: %v\nwant: %v", got, want)
	}

	if empty := parseSecondInstancePaths([]string{"mdui.exe"}, workDir); len(empty) != 0 {
		t.Fatalf("expected empty slice for exe-only args, got %v", empty)
	}
}

func TestRunSmokeCheckFullPipeline(t *testing.T) {
	tmpRoot := t.TempDir()
	stateDir := filepath.Join(tmpRoot, "state")
	mdPath := filepath.Join(tmpRoot, "sample.md")

	content := "---\ntitle: \"Tiếng Việt 👨‍👩‍👧‍👦\"\n---\n\n# Heading\n\n- [ ] Task one\n"
	if err := os.WriteFile(mdPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write sample.md: %v", err)
	}

	cfg, err := config.Load(
		[]string{"-state-dir", stateDir, "-smoke-check", mdPath},
		nil,
		config.WithWorkDir(tmpRoot),
	)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}

	if err := runSmokeCheck(context.Background(), cfg, nil); err != nil {
		t.Fatalf("runSmokeCheck failed: %v", err)
	}

	dbPath := filepath.Join(stateDir, "sidecar.sqlite3")
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected sidecar.sqlite3 at %q: %v", dbPath, err)
	}
}
