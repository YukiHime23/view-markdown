package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/testutil"
)

func TestLoad_Defaults(t *testing.T) {
	tmp := t.TempDir()
	workDir := filepath.Join(tmp, "work")
	execDir := filepath.Join(tmp, "bin")
	cfgRoot := filepath.Join(tmp, "usercfg")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(execDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(nil, nil,
		config.WithWorkDir(workDir),
		config.WithExecDir(execDir),
		config.WithUserConfigDir(cfgRoot),
	)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	wantState := filepath.Join(cfgRoot, "mdui", "state")
	if cfg.StateDir != wantState {
		t.Errorf("StateDir = %q, want %q", cfg.StateDir, wantState)
	}
	if cfg.EnvFileUsed != "" {
		t.Errorf("EnvFileUsed = %q, want empty", cfg.EnvFileUsed)
	}
	if cfg.AssetRelDir != "assets" {
		t.Errorf("AssetRelDir = %q, want assets", cfg.AssetRelDir)
	}
	if cfg.AutosaveEnabled != false {
		t.Errorf("AutosaveEnabled = %v, want false", cfg.AutosaveEnabled)
	}
	if cfg.AutosaveDebounce != 1000*time.Millisecond {
		t.Errorf("AutosaveDebounce = %s, want 1s", cfg.AutosaveDebounce)
	}
	if cfg.WatcherDebounce != 150*time.Millisecond {
		t.Errorf("WatcherDebounce = %s, want 150ms", cfg.WatcherDebounce)
	}
	if cfg.AtomicRetryTimeout != 800*time.Millisecond {
		t.Errorf("AtomicRetryTimeout = %s, want 800ms", cfg.AtomicRetryTimeout)
	}
	if cfg.SQLiteBusyTimeout != 5000*time.Millisecond {
		t.Errorf("SQLiteBusyTimeout = %s, want 5s", cfg.SQLiteBusyTimeout)
	}
	if cfg.MaxRichFileBytes != 5242880 {
		t.Errorf("MaxRichFileBytes = %d, want 5242880", cfg.MaxRichFileBytes)
	}
	if cfg.SingleInstanceID != "com.antigravity.mdui.v1" {
		t.Errorf("SingleInstanceID = %q, want com.antigravity.mdui.v1", cfg.SingleInstanceID)
	}
	if cfg.WindowWidth != 1360 || cfg.WindowHeight != 860 {
		t.Errorf("Window = %dx%d, want 1360x860", cfg.WindowWidth, cfg.WindowHeight)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("LogLevel = %q, want info", cfg.LogLevel)
	}
	if cfg.Sources[config.EnvVarStateDir] != config.SourceDefault {
		t.Errorf("Sources[StateDir] = %q, want default", cfg.Sources[config.EnvVarStateDir])
	}
}

func TestParseDotEnv(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    map[string]string
		wantErr bool
	}{
		{
			name: "comments quotes export CRLF and BOM",
			input: "\xef\xbb\xbf# header comment\r\n" +
				"\r\n" +
				"export MDUI_LOG_LEVEL=debug # inline comment\r\n" +
				"MDUI_SINGLE_INSTANCE_ID=\"com.example.app\"\r\n" +
				"MDUI_STATE_DIR='./local state'\r\n" +
				"QUOTED_ESC=\"line1\\nline2\\t\\\"ok\\\"\"\r\n" +
				"HASH_IN_VALUE=http://example.com#section\r\n" +
				"EMPTY_QUOTED=\"\"\r\n",
			want: map[string]string{
				"MDUI_LOG_LEVEL":          "debug",
				"MDUI_SINGLE_INSTANCE_ID": "com.example.app",
				"MDUI_STATE_DIR":          "./local state",
				"QUOTED_ESC":              "line1\nline2\t\"ok\"",
				"HASH_IN_VALUE":           "http://example.com#section",
				"EMPTY_QUOTED":            "",
			},
		},
		{
			name:    "missing equals",
			input:   "INVALID_LINE\n",
			wantErr: true,
		},
		{
			name:    "unterminated quote",
			input:   "KEY=\"unterminated\n",
			wantErr: true,
		},
		{
			name:    "trailing junk after quote",
			input:   "KEY=\"ok\" junk\n",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := config.ParseDotEnv([]byte(tc.input))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseDotEnv() expected error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseDotEnv() unexpected error: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("len(got) = %d, want %d (%v)", len(got), len(tc.want), got)
			}
			for k, wantVal := range tc.want {
				if got[k] != wantVal {
					t.Errorf("got[%q] = %q, want %q", k, got[k], wantVal)
				}
			}
		})
	}
}

func TestLoad_DotEnvRelativeStateDirUsesEnvFileDir(t *testing.T) {
	tmp := t.TempDir()
	envDir := filepath.Join(tmp, "project")
	workDir := filepath.Join(tmp, "elsewhere")
	cfgRoot := filepath.Join(tmp, "usercfg")
	if err := os.MkdirAll(envDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}

	envPath := filepath.Join(envDir, ".env")
	if err := os.WriteFile(envPath, []byte("MDUI_STATE_DIR=./.dev-state\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(
		[]string{"-env-file", envPath},
		nil,
		config.WithWorkDir(workDir),
		config.WithExecDir(workDir),
		config.WithUserConfigDir(cfgRoot),
	)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	want := filepath.Join(envDir, ".dev-state")
	if cfg.StateDir != want {
		t.Errorf("StateDir = %q, want %q (must resolve relative to .env dir, not WorkDir %q)", cfg.StateDir, want, workDir)
	}
	if cfg.EnvFileUsed != envPath {
		t.Errorf("EnvFileUsed = %q, want %q", cfg.EnvFileUsed, envPath)
	}
	if cfg.Sources[config.EnvVarStateDir] != config.SourceDotEnv {
		t.Errorf("Sources[StateDir] = %q, want dotenv", cfg.Sources[config.EnvVarStateDir])
	}
}

func TestLoad_AutoDiscoverDotEnvFromNestedWorkDir(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	nested := filepath.Join(repo, "sub", "deep")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.com/test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(repo, ".env")
	if err := os.WriteFile(envPath, []byte("MDUI_STATE_DIR=./.local-state\nMDUI_LOG_LEVEL=warn\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(nil, nil,
		config.WithWorkDir(nested),
		config.WithExecDir(nested),
		config.WithUserConfigDir(filepath.Join(tmp, "usercfg")),
	)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.EnvFileUsed != envPath {
		t.Errorf("EnvFileUsed = %q, want %q", cfg.EnvFileUsed, envPath)
	}
	if cfg.StateDir != filepath.Join(repo, ".local-state") {
		t.Errorf("StateDir = %q, want %q", cfg.StateDir, filepath.Join(repo, ".local-state"))
	}
	if cfg.LogLevel != "warn" {
		t.Errorf("LogLevel = %q, want warn", cfg.LogLevel)
	}
}

func TestLoad_FourTierPrecedenceAndExplicitFalseFlag(t *testing.T) {
	tmp := t.TempDir()
	workDir := filepath.Join(tmp, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(workDir, ".env")
	dotenvContent := strings.Join([]string{
		"MDUI_LOG_LEVEL=warn",
		"MDUI_WINDOW_WIDTH=1100",
		"MDUI_WINDOW_HEIGHT=700",
		"MDUI_AUTOSAVE_ENABLED=true",
		"MDUI_AUTOSAVE_DEBOUNCE_MS=2500",
	}, "\n")
	if err := os.WriteFile(envPath, []byte(dotenvContent), 0o644); err != nil {
		t.Fatal(err)
	}

	environ := []string{
		"MDUI_LOG_LEVEL=debug",
		"MDUI_WINDOW_WIDTH=1200",
		"MDUI_AUTOSAVE_ENABLED=true",
	}
	args := []string{
		"-env-file", envPath,
		"-log-level", "error",
		"-autosave=false", // explicit false MUST override env=true and dotenv=true
		"notes.md",
	}

	cfg, err := config.Load(args, environ,
		config.WithWorkDir(workDir),
		config.WithExecDir(workDir),
		config.WithUserConfigDir(filepath.Join(tmp, "usercfg")),
	)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.LogLevel != "error" || cfg.Sources[config.EnvVarLogLevel] != config.SourceFlag {
		t.Errorf("LogLevel = %q (%q), want error (flag)", cfg.LogLevel, cfg.Sources[config.EnvVarLogLevel])
	}
	if cfg.AutosaveEnabled != false || cfg.Sources[config.EnvVarAutosaveEnabled] != config.SourceFlag {
		t.Errorf("AutosaveEnabled = %v (%q), want false (flag)", cfg.AutosaveEnabled, cfg.Sources[config.EnvVarAutosaveEnabled])
	}
	if cfg.WindowWidth != 1200 || cfg.Sources[config.EnvVarWindowWidth] != config.SourceEnv {
		t.Errorf("WindowWidth = %d (%q), want 1200 (env)", cfg.WindowWidth, cfg.Sources[config.EnvVarWindowWidth])
	}
	if cfg.WindowHeight != 700 || cfg.Sources[config.EnvVarWindowHeight] != config.SourceDotEnv {
		t.Errorf("WindowHeight = %d (%q), want 700 (dotenv)", cfg.WindowHeight, cfg.Sources[config.EnvVarWindowHeight])
	}
	if cfg.AutosaveDebounce != 2500*time.Millisecond || cfg.Sources[config.EnvVarAutosaveDebounceMs] != config.SourceDotEnv {
		t.Errorf("AutosaveDebounce = %s (%q), want 2.5s (dotenv)", cfg.AutosaveDebounce, cfg.Sources[config.EnvVarAutosaveDebounceMs])
	}
	if cfg.WatcherDebounce != 150*time.Millisecond || cfg.Sources[config.EnvVarWatcherDebounceMs] != config.SourceDefault {
		t.Errorf("WatcherDebounce = %s (%q), want 150ms (default)", cfg.WatcherDebounce, cfg.Sources[config.EnvVarWatcherDebounceMs])
	}
	if len(cfg.OpenPaths) != 1 || cfg.OpenPaths[0] != "notes.md" {
		t.Errorf("OpenPaths = %v, want [notes.md]", cfg.OpenPaths)
	}
}

func TestLoad_MissingExplicitEnvFileReturnsError(t *testing.T) {
	tmp := t.TempDir()
	missing := filepath.Join(tmp, "does-not-exist.env")

	if _, err := config.Load([]string{"-env-file", missing}, nil,
		config.WithWorkDir(tmp),
		config.WithExecDir(tmp),
		config.WithUserConfigDir(tmp),
	); err == nil {
		t.Fatal("expected error for missing explicit -env-file, got nil")
	}

	if _, err := config.Load(nil, []string{"MDUI_ENV_FILE=" + missing},
		config.WithWorkDir(tmp),
		config.WithExecDir(tmp),
		config.WithUserConfigDir(tmp),
	); err == nil {
		t.Fatal("expected error for missing explicit MDUI_ENV_FILE, got nil")
	}
}

func TestLoad_ValidationErrors(t *testing.T) {
	tmp := t.TempDir()
	tests := []struct {
		name string
		args []string
	}{
		{name: "asset rel dir traversal", args: []string{"-asset-rel-dir", "../outside"}},
		{name: "asset rel dir nested traversal", args: []string{"-asset-rel-dir", "assets/../../escape"}},
		{name: "asset rel dir leading slash", args: []string{"-asset-rel-dir", "/abs/assets"}},
		{name: "asset rel dir dot", args: []string{"-asset-rel-dir", "."}},
		{name: "asset rel dir empty", args: []string{"-asset-rel-dir", ""}},
		{name: "invalid log level", args: []string{"-log-level", "verbose"}},
		{name: "zero autosave debounce", args: []string{"-autosave-debounce-ms", "0"}},
		{name: "zero watcher debounce", args: []string{"-watcher-debounce-ms", "0"}},
		{name: "negative atomic retry", args: []string{"-atomic-retry-ms", "-5"}},
		{name: "zero sqlite busy", args: []string{"-sqlite-busy-ms", "0"}},
		{name: "width too small", args: []string{"-width", "319"}},
		{name: "height too small", args: []string{"-height", "239"}},
		{name: "max rich bytes too small", args: []string{"-max-rich-bytes", "512"}},
		{name: "empty instance id", args: []string{"-instance-id", "  "}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Load(tc.args, nil,
				config.WithWorkDir(tmp),
				config.WithExecDir(tmp),
				config.WithUserConfigDir(tmp),
			)
			if err == nil {
				t.Fatalf("Load(%v) expected error, got nil", tc.args)
			}
		})
	}
}

func TestLoad_DotEnvExampleIsParseableAndValid(t *testing.T) {
	root := testutil.RepoRoot(t)
	examplePath := filepath.Join(root, ".env.example")
	tmp := t.TempDir()

	cfg, err := config.Load(
		[]string{"-env-file", examplePath},
		nil,
		config.WithWorkDir(tmp),
		config.WithExecDir(tmp),
		config.WithUserConfigDir(filepath.Join(tmp, "usercfg")),
	)
	if err != nil {
		t.Fatalf("loading .env.example failed: %v", err)
	}
	if cfg.EnvFileUsed != examplePath {
		t.Errorf("EnvFileUsed = %q, want %q", cfg.EnvFileUsed, examplePath)
	}

	// Verify all 13 variable names are documented in .env.example.
	raw, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatalf("read .env.example: %v", err)
	}
	text := string(raw)
	requiredVars := []string{
		config.EnvVarEnvFile,
		config.EnvVarStateDir,
		config.EnvVarAssetRelDir,
		config.EnvVarAutosaveEnabled,
		config.EnvVarAutosaveDebounceMs,
		config.EnvVarWatcherDebounceMs,
		config.EnvVarAtomicRetryTimeoutMs,
		config.EnvVarSQLiteBusyTimeoutMs,
		config.EnvVarMaxRichFileBytes,
		config.EnvVarSingleInstanceID,
		config.EnvVarWindowWidth,
		config.EnvVarWindowHeight,
		config.EnvVarLogLevel,
	}
	for _, v := range requiredVars {
		if !strings.Contains(text, v+"=") {
			t.Errorf(".env.example missing documented variable %s", v)
		}
	}
}
