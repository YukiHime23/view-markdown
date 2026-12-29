package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"

	"github.com/antigravity/mdui/internal/config"
)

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

	if cfg.SmokeCheck {
		if err := runSmokeCheck(cfg); err != nil {
			logger.Error("smoke check failed", "err", err)
			fmt.Fprintf(os.Stderr, "mdui: smoke check failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	envFileDisplay := cfg.EnvFileUsed
	if envFileDisplay == "" {
		envFileDisplay = "<none>"
	}
	fmt.Printf("mdui bootstrap mode (Wails v3 desktop shell wired in M1.6 of PLAN.md)\n")
	fmt.Printf("StateDir: %s\n", cfg.StateDir)
	fmt.Printf("EnvFileUsed: %s\n", envFileDisplay)
	fmt.Printf("LogLevel: %s\n", cfg.LogLevel)
}

func runSmokeCheck(cfg *config.Config) error {
	if err := os.MkdirAll(cfg.StateDir, 0o755); err != nil {
		return fmt.Errorf("create state dir %q: %w", cfg.StateDir, err)
	}

	probe, err := os.CreateTemp(cfg.StateDir, ".mdui-smoke-probe-*")
	if err != nil {
		return fmt.Errorf("create write probe in %q: %w", cfg.StateDir, err)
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

	envFileDisplay := cfg.EnvFileUsed
	if envFileDisplay == "" {
		envFileDisplay = "<none>"
	}

	fmt.Println("STATUS: OK (bootstrap smoke check)")
	fmt.Printf("StateDir: %s\n", cfg.StateDir)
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

	keys := make([]string, 0, len(cfg.Sources))
	for k := range cfg.Sources {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Println("Sources:")
	for _, k := range keys {
		fmt.Printf("  %s=%s\n", k, cfg.Sources[k])
	}

	fmt.Printf("CheckedFiles: %d\n", len(cfg.OpenPaths))
	for _, p := range cfg.OpenPaths {
		absPath, err := filepath.Abs(p)
		if err != nil {
			return fmt.Errorf("resolve path %q: %w", p, err)
		}
		data, err := os.ReadFile(absPath)
		if err != nil {
			return fmt.Errorf("read file %q: %w", absPath, err)
		}
		sum := sha256.Sum256(data)
		fmt.Printf("  file=%s bytes=%d sha256=%s\n", absPath, len(data), hex.EncodeToString(sum[:]))
	}

	return nil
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
