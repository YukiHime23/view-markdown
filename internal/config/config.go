package config

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Source records which configuration precedence tier supplied a setting.
type Source string

const (
	SourceDefault Source = "default"
	SourceDotEnv  Source = "dotenv"
	SourceEnv     Source = "env"
	SourceFlag    Source = "flag"
)

// Environment variable names matching ARCHITECTURE.md §2.2 and .env.example.
const (
	EnvVarEnvFile              = "MDUI_ENV_FILE"
	EnvVarStateDir             = "MDUI_STATE_DIR"
	EnvVarAssetRelDir          = "MDUI_ASSET_REL_DIR"
	EnvVarAutosaveEnabled      = "MDUI_AUTOSAVE_ENABLED"
	EnvVarAutosaveDebounceMs   = "MDUI_AUTOSAVE_DEBOUNCE_MS"
	EnvVarWatcherDebounceMs    = "MDUI_WATCHER_DEBOUNCE_MS"
	EnvVarAtomicRetryTimeoutMs = "MDUI_ATOMIC_RETRY_TIMEOUT_MS"
	EnvVarSQLiteBusyTimeoutMs  = "MDUI_SQLITE_BUSY_TIMEOUT_MS"
	EnvVarMaxRichFileBytes     = "MDUI_MAX_RICH_FILE_BYTES"
	EnvVarSingleInstanceID     = "MDUI_SINGLE_INSTANCE_ID"
	EnvVarWindowWidth          = "MDUI_WINDOW_WIDTH"
	EnvVarWindowHeight         = "MDUI_WINDOW_HEIGHT"
	EnvVarLogLevel             = "MDUI_LOG_LEVEL"
)

// Default operational parameter values.
const (
	DefaultAssetRelDir          = "assets"
	DefaultAutosaveEnabled      = false
	DefaultAutosaveDebounceMs   = 1000
	DefaultWatcherDebounceMs    = 150
	DefaultAtomicRetryTimeoutMs = 800
	DefaultSQLiteBusyTimeoutMs  = 5000
	DefaultMaxRichFileBytes     = int64(5 * 1024 * 1024)
	DefaultSingleInstanceID     = "com.antigravity.mdui.v1"
	DefaultWindowWidth          = 1360
	DefaultWindowHeight         = 860
	DefaultLogLevel             = "info"
)

// Config holds the resolved runtime configuration for mdui.
type Config struct {
	EnvFileUsed        string
	StateDir           string
	AssetRelDir        string
	AutosaveEnabled    bool
	AutosaveDebounce   time.Duration
	WatcherDebounce    time.Duration
	AtomicRetryTimeout time.Duration
	SQLiteBusyTimeout  time.Duration
	MaxRichFileBytes   int64
	SingleInstanceID   string
	WindowWidth        int
	WindowHeight       int
	LogLevel           string
	SmokeCheck         bool
	OpenPaths          []string
	Sources            map[string]Source
}

type loadOptions struct {
	workDir       string
	execDir       string
	userConfigDir string
	hasWorkDir    bool
	hasExecDir    bool
	hasUserCfgDir bool
}

// LoadOption customizes environment probes for deterministic testing.
type LoadOption func(*loadOptions)

// WithWorkDir overrides the current working directory used for flag/env
// relative path resolution and .env auto-discovery.
func WithWorkDir(dir string) LoadOption {
	return func(o *loadOptions) {
		o.workDir = dir
		o.hasWorkDir = true
	}
}

// WithExecDir overrides the executable directory used as a fallback root for
// .env auto-discovery.
func WithExecDir(dir string) LoadOption {
	return func(o *loadOptions) {
		o.execDir = dir
		o.hasExecDir = true
	}
}

// WithUserConfigDir overrides os.UserConfigDir() for default StateDir resolution.
func WithUserConfigDir(dir string) LoadOption {
	return func(o *loadOptions) {
		o.userConfigDir = dir
		o.hasUserCfgDir = true
	}
}

type parsedFlags struct {
	envFile            string
	stateDir           string
	assetRelDir        string
	autosave           bool
	autosaveDebounceMs int
	watcherDebounceMs  int
	atomicRetryMs      int
	sqliteBusyMs       int
	maxRichBytes       int64
	instanceID         string
	width              int
	height             int
	logLevel           string
	smokeCheck         bool
	set                map[string]bool
	args               []string
}

func parseFlags(args []string) (*parsedFlags, error) {
	pf := &parsedFlags{set: make(map[string]bool)}
	fs := flag.NewFlagSet("mdui", flag.ContinueOnError)
	var errBuf bytes.Buffer
	fs.SetOutput(&errBuf)

	fs.StringVar(&pf.envFile, "env-file", "", "Explicit path to .env configuration file")
	fs.StringVar(&pf.stateDir, "state-dir", "", "Directory for SQLite sidecar DB and session state")
	fs.StringVar(&pf.assetRelDir, "asset-rel-dir", DefaultAssetRelDir, "Relative subdirectory for imported media assets")
	fs.BoolVar(&pf.autosave, "autosave", DefaultAutosaveEnabled, "Enable auto-save on startup")
	fs.IntVar(&pf.autosaveDebounceMs, "autosave-debounce-ms", DefaultAutosaveDebounceMs, "Auto-save debounce delay in ms")
	fs.IntVar(&pf.watcherDebounceMs, "watcher-debounce-ms", DefaultWatcherDebounceMs, "File watcher debounce delay in ms")
	fs.IntVar(&pf.atomicRetryMs, "atomic-retry-ms", DefaultAtomicRetryTimeoutMs, "Atomic replace retry timeout in ms")
	fs.IntVar(&pf.sqliteBusyMs, "sqlite-busy-ms", DefaultSQLiteBusyTimeoutMs, "SQLite busy_timeout in ms")
	fs.Int64Var(&pf.maxRichBytes, "max-rich-bytes", DefaultMaxRichFileBytes, "File size threshold for Raw Editor suggestion")
	fs.StringVar(&pf.instanceID, "instance-id", DefaultSingleInstanceID, "Wails single-instance lock identifier")
	fs.IntVar(&pf.width, "width", DefaultWindowWidth, "Initial window width in pixels")
	fs.IntVar(&pf.height, "height", DefaultWindowHeight, "Initial window height in pixels")
	fs.StringVar(&pf.logLevel, "log-level", DefaultLogLevel, "Log level (debug|info|warn|error)")
	fs.BoolVar(&pf.smokeCheck, "smoke-check", false, "Run headless bootstrap smoke check and exit")

	if err := fs.Parse(args); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg != "" {
			return nil, fmt.Errorf("parse flags: %s: %w", msg, err)
		}
		return nil, fmt.Errorf("parse flags: %w", err)
	}

	// CRITICAL: Track ONLY flags explicitly supplied by the caller so default
	// flag values never shadow OS env or .env entries.
	fs.Visit(func(f *flag.Flag) {
		pf.set[f.Name] = true
	})
	pf.args = fs.Args()

	// Ensure unused output silencing isn't needed elsewhere.
	fs.SetOutput(io.Discard)
	return pf, nil
}

// Load resolves runtime configuration with strict 4-tier precedence:
// CLI flag > OS environment variable > .env file > OS/workspace default.
func Load(args []string, environ []string, opts ...LoadOption) (*Config, error) {
	o := resolveOptions(opts...)
	if err := ensureDefaultDirs(&o); err != nil {
		return nil, err
	}

	pf, err := parseFlags(args)
	if err != nil {
		return nil, err
	}

	envMap := parseEnviron(environ)
	dotenvMap, envFileUsed, envFileSource, err := resolveAndLoadDotEnv(pf, envMap, o.workDir, o.execDir)
	if err != nil {
		return nil, err
	}

	sources := make(map[string]Source, 13)
	sources[EnvVarEnvFile] = envFileSource

	r := &resolver{
		pf:      pf,
		env:     envMap,
		dotenv:  dotenvMap,
		sources: sources,
	}

	cfg := &Config{
		EnvFileUsed: envFileUsed,
		SmokeCheck:  pf.smokeCheck,
		OpenPaths:   append([]string(nil), pf.args...),
		Sources:     sources,
	}

	// StateDir: resolve relative paths against .env dir when sourced from dotenv,
	// or against WorkDir when sourced from CLI flag / OS env.
	rawStateDir, stateSrc, err := r.resolveString(EnvVarStateDir, "state-dir", pf.stateDir, "")
	if err != nil {
		return nil, err
	}
	if stateSrc == SourceDefault {
		if o.userConfigDir == "" {
			return nil, errors.New("cannot determine default state dir: UserConfigDir is empty (set -state-dir or MDUI_STATE_DIR)")
		}
		cfg.StateDir = filepath.Clean(filepath.Join(o.userConfigDir, "mdui", "state"))
	} else {
		resolved, err := resolveStateDir(rawStateDir, stateSrc, envFileUsed, o.workDir)
		if err != nil {
			return nil, err
		}
		cfg.StateDir = resolved
	}

	rawAssetDir, _, err := r.resolveString(EnvVarAssetRelDir, "asset-rel-dir", pf.assetRelDir, DefaultAssetRelDir)
	if err != nil {
		return nil, err
	}
	cleanAssetDir, err := validateAssetRelDir(rawAssetDir)
	if err != nil {
		return nil, err
	}
	cfg.AssetRelDir = cleanAssetDir

	autosave, err := r.resolveBool(EnvVarAutosaveEnabled, "autosave", pf.autosave, DefaultAutosaveEnabled)
	if err != nil {
		return nil, err
	}
	cfg.AutosaveEnabled = autosave

	autosaveMs, err := r.resolveInt(EnvVarAutosaveDebounceMs, "autosave-debounce-ms", pf.autosaveDebounceMs, DefaultAutosaveDebounceMs)
	if err != nil {
		return nil, err
	}
	watcherMs, err := r.resolveInt(EnvVarWatcherDebounceMs, "watcher-debounce-ms", pf.watcherDebounceMs, DefaultWatcherDebounceMs)
	if err != nil {
		return nil, err
	}
	atomicRetryMs, err := r.resolveInt(EnvVarAtomicRetryTimeoutMs, "atomic-retry-ms", pf.atomicRetryMs, DefaultAtomicRetryTimeoutMs)
	if err != nil {
		return nil, err
	}
	sqliteBusyMs, err := r.resolveInt(EnvVarSQLiteBusyTimeoutMs, "sqlite-busy-ms", pf.sqliteBusyMs, DefaultSQLiteBusyTimeoutMs)
	if err != nil {
		return nil, err
	}

	maxRichBytes, err := r.resolveInt64(EnvVarMaxRichFileBytes, "max-rich-bytes", pf.maxRichBytes, DefaultMaxRichFileBytes)
	if err != nil {
		return nil, err
	}
	instanceID, _, err := r.resolveString(EnvVarSingleInstanceID, "instance-id", pf.instanceID, DefaultSingleInstanceID)
	if err != nil {
		return nil, err
	}
	width, err := r.resolveInt(EnvVarWindowWidth, "width", pf.width, DefaultWindowWidth)
	if err != nil {
		return nil, err
	}
	height, err := r.resolveInt(EnvVarWindowHeight, "height", pf.height, DefaultWindowHeight)
	if err != nil {
		return nil, err
	}
	logLevel, _, err := r.resolveString(EnvVarLogLevel, "log-level", pf.logLevel, DefaultLogLevel)
	if err != nil {
		return nil, err
	}

	cfg.AutosaveDebounce = time.Duration(autosaveMs) * time.Millisecond
	cfg.WatcherDebounce = time.Duration(watcherMs) * time.Millisecond
	cfg.AtomicRetryTimeout = time.Duration(atomicRetryMs) * time.Millisecond
	cfg.SQLiteBusyTimeout = time.Duration(sqliteBusyMs) * time.Millisecond
	cfg.MaxRichFileBytes = maxRichBytes
	cfg.SingleInstanceID = strings.TrimSpace(instanceID)
	cfg.WindowWidth = width
	cfg.WindowHeight = height
	cfg.LogLevel = strings.ToLower(strings.TrimSpace(logLevel))

	if err := validateConfig(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

func resolveOptions(opts ...LoadOption) loadOptions {
	var o loadOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return o
}

func ensureDefaultDirs(o *loadOptions) error {
	if !o.hasWorkDir {
		wd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("get working directory: %w", err)
		}
		o.workDir = wd
	}
	if !o.hasExecDir {
		if exe, err := os.Executable(); err == nil {
			o.execDir = filepath.Dir(exe)
		}
	}
	if !o.hasUserCfgDir {
		if cfgDir, err := os.UserConfigDir(); err == nil {
			o.userConfigDir = cfgDir
		}
	}
	return nil
}

func parseEnviron(environ []string) map[string]string {
	m := make(map[string]string, len(environ))
	for _, entry := range environ {
		if eqIdx := strings.IndexByte(entry, '='); eqIdx > 0 {
			m[entry[:eqIdx]] = entry[eqIdx+1:]
		}
	}
	return m
}

func resolveAndLoadDotEnv(pf *parsedFlags, envMap map[string]string, workDir, execDir string) (map[string]string, string, Source, error) {
	// Explicit CLI -env-file takes highest precedence and MUST exist.
	if pf.set["env-file"] {
		raw := strings.TrimSpace(pf.envFile)
		if raw == "" {
			return nil, "", SourceFlag, errors.New("explicit -env-file path cannot be empty")
		}
		target := resolvePathFromBase(raw, workDir)
		info, err := os.Stat(target)
		if err != nil {
			return nil, "", SourceFlag, fmt.Errorf("explicit -env-file %q not accessible: %w", target, err)
		}
		if info.IsDir() {
			return nil, "", SourceFlag, fmt.Errorf("explicit -env-file %q is a directory", target)
		}
		values, err := loadDotEnvFile(target)
		if err != nil {
			return nil, "", SourceFlag, err
		}
		return values, target, SourceFlag, nil
	}

	// Explicit OS env MDUI_ENV_FILE MUST exist when non-empty.
	if rawEnv, ok := envMap[EnvVarEnvFile]; ok && strings.TrimSpace(rawEnv) != "" {
		target := resolvePathFromBase(strings.TrimSpace(rawEnv), workDir)
		info, err := os.Stat(target)
		if err != nil {
			return nil, "", SourceEnv, fmt.Errorf("explicit %s=%q not accessible: %w", EnvVarEnvFile, target, err)
		}
		if info.IsDir() {
			return nil, "", SourceEnv, fmt.Errorf("explicit %s=%q is a directory", EnvVarEnvFile, target)
		}
		values, err := loadDotEnvFile(target)
		if err != nil {
			return nil, "", SourceEnv, err
		}
		return values, target, SourceEnv, nil
	}

	// Auto-discovery: walk upward from WorkDir to repo root, then from ExecDir.
	if found := discoverDotEnv(workDir); found != "" {
		values, err := loadDotEnvFile(found)
		if err != nil {
			return nil, "", SourceDotEnv, err
		}
		return values, found, SourceDotEnv, nil
	}
	if execDir != "" && filepath.Clean(execDir) != filepath.Clean(workDir) {
		if found := discoverDotEnv(execDir); found != "" {
			values, err := loadDotEnvFile(found)
			if err != nil {
				return nil, "", SourceDotEnv, err
			}
			return values, found, SourceDotEnv, nil
		}
	}

	return map[string]string{}, "", SourceDefault, nil
}

func discoverDotEnv(startDir string) string {
	if startDir == "" {
		return ""
	}
	dir := filepath.Clean(startDir)
	for {
		candidate := filepath.Join(dir, ".env")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
		if isRepoBoundary(dir) {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func isRepoBoundary(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
		return true
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return true
	}
	return false
}

func resolvePathFromBase(raw, baseDir string) string {
	p := filepath.FromSlash(raw)
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(baseDir, p))
}

func resolveStateDir(raw string, src Source, envFileUsed, workDir string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%s cannot be empty", EnvVarStateDir)
	}
	p := filepath.FromSlash(trimmed)
	if filepath.IsAbs(p) {
		return filepath.Clean(p), nil
	}
	if src == SourceDotEnv {
		if envFileUsed == "" {
			return "", fmt.Errorf("internal error: %s sourced from dotenv without env file path", EnvVarStateDir)
		}
		return filepath.Clean(filepath.Join(filepath.Dir(envFileUsed), p)), nil
	}
	return filepath.Clean(filepath.Join(workDir, p)), nil
}

func validateAssetRelDir(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%s cannot be empty", EnvVarAssetRelDir)
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) {
		return "", fmt.Errorf("%s must be a relative path, got %q", EnvVarAssetRelDir, raw)
	}
	if filepath.VolumeName(trimmed) != "" {
		return "", fmt.Errorf("%s must be a relative path without volume, got %q", EnvVarAssetRelDir, raw)
	}
	normalized := filepath.FromSlash(trimmed)
	if filepath.IsAbs(normalized) {
		return "", fmt.Errorf("%s must be a relative path, got %q", EnvVarAssetRelDir, raw)
	}
	for _, seg := range strings.FieldsFunc(trimmed, func(r rune) bool { return r == '/' || r == '\\' }) {
		if seg == ".." {
			return "", fmt.Errorf("%s must not escape via '..', got %q", EnvVarAssetRelDir, raw)
		}
	}
	cleaned := filepath.Clean(normalized)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s must point to a subdirectory, got %q", EnvVarAssetRelDir, raw)
	}
	return cleaned, nil
}

func validateConfig(cfg *Config) error {
	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("invalid %s %q: must be debug, info, warn, or error", EnvVarLogLevel, cfg.LogLevel)
	}
	if cfg.AutosaveDebounce <= 0 {
		return fmt.Errorf("%s must be > 0 ms, got %s", EnvVarAutosaveDebounceMs, cfg.AutosaveDebounce)
	}
	if cfg.WatcherDebounce <= 0 {
		return fmt.Errorf("%s must be > 0 ms, got %s", EnvVarWatcherDebounceMs, cfg.WatcherDebounce)
	}
	if cfg.AtomicRetryTimeout <= 0 {
		return fmt.Errorf("%s must be > 0 ms, got %s", EnvVarAtomicRetryTimeoutMs, cfg.AtomicRetryTimeout)
	}
	if cfg.SQLiteBusyTimeout <= 0 {
		return fmt.Errorf("%s must be > 0 ms, got %s", EnvVarSQLiteBusyTimeoutMs, cfg.SQLiteBusyTimeout)
	}
	if cfg.MaxRichFileBytes < 1024 {
		return fmt.Errorf("%s must be >= 1024 bytes, got %d", EnvVarMaxRichFileBytes, cfg.MaxRichFileBytes)
	}
	if cfg.SingleInstanceID == "" {
		return fmt.Errorf("%s cannot be empty", EnvVarSingleInstanceID)
	}
	if cfg.WindowWidth < 320 {
		return fmt.Errorf("%s must be >= 320, got %d", EnvVarWindowWidth, cfg.WindowWidth)
	}
	if cfg.WindowHeight < 240 {
		return fmt.Errorf("%s must be >= 240, got %d", EnvVarWindowHeight, cfg.WindowHeight)
	}
	return nil
}

type resolver struct {
	pf      *parsedFlags
	env     map[string]string
	dotenv  map[string]string
	sources map[string]Source
}

func (r *resolver) resolveString(envKey, flagName, flagVal, defaultVal string) (string, Source, error) {
	if r.pf.set[flagName] {
		r.sources[envKey] = SourceFlag
		return flagVal, SourceFlag, nil
	}
	if val, ok := r.env[envKey]; ok && val != "" {
		r.sources[envKey] = SourceEnv
		return val, SourceEnv, nil
	}
	if val, ok := r.dotenv[envKey]; ok && val != "" {
		r.sources[envKey] = SourceDotEnv
		return val, SourceDotEnv, nil
	}
	r.sources[envKey] = SourceDefault
	return defaultVal, SourceDefault, nil
}

func (r *resolver) resolveBool(envKey, flagName string, flagVal, defaultVal bool) (bool, error) {
	if r.pf.set[flagName] {
		r.sources[envKey] = SourceFlag
		return flagVal, nil
	}
	if val, ok := r.env[envKey]; ok && strings.TrimSpace(val) != "" {
		parsed, err := strconv.ParseBool(strings.TrimSpace(val))
		if err != nil {
			return false, fmt.Errorf("invalid bool for %s=%q: %w", envKey, val, err)
		}
		r.sources[envKey] = SourceEnv
		return parsed, nil
	}
	if val, ok := r.dotenv[envKey]; ok && strings.TrimSpace(val) != "" {
		parsed, err := strconv.ParseBool(strings.TrimSpace(val))
		if err != nil {
			return false, fmt.Errorf("invalid bool for %s=%q in dotenv: %w", envKey, val, err)
		}
		r.sources[envKey] = SourceDotEnv
		return parsed, nil
	}
	r.sources[envKey] = SourceDefault
	return defaultVal, nil
}

func (r *resolver) resolveInt(envKey, flagName string, flagVal, defaultVal int) (int, error) {
	if r.pf.set[flagName] {
		r.sources[envKey] = SourceFlag
		return flagVal, nil
	}
	if val, ok := r.env[envKey]; ok && strings.TrimSpace(val) != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(val))
		if err != nil {
			return 0, fmt.Errorf("invalid int for %s=%q: %w", envKey, val, err)
		}
		r.sources[envKey] = SourceEnv
		return parsed, nil
	}
	if val, ok := r.dotenv[envKey]; ok && strings.TrimSpace(val) != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(val))
		if err != nil {
			return 0, fmt.Errorf("invalid int for %s=%q in dotenv: %w", envKey, val, err)
		}
		r.sources[envKey] = SourceDotEnv
		return parsed, nil
	}
	r.sources[envKey] = SourceDefault
	return defaultVal, nil
}

func (r *resolver) resolveInt64(envKey, flagName string, flagVal, defaultVal int64) (int64, error) {
	if r.pf.set[flagName] {
		r.sources[envKey] = SourceFlag
		return flagVal, nil
	}
	if val, ok := r.env[envKey]; ok && strings.TrimSpace(val) != "" {
		parsed, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid int64 for %s=%q: %w", envKey, val, err)
		}
		r.sources[envKey] = SourceEnv
		return parsed, nil
	}
	if val, ok := r.dotenv[envKey]; ok && strings.TrimSpace(val) != "" {
		parsed, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid int64 for %s=%q in dotenv: %w", envKey, val, err)
		}
		r.sources[envKey] = SourceDotEnv
		return parsed, nil
	}
	r.sources[envKey] = SourceDefault
	return defaultVal, nil
}
