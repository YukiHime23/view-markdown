package sidecar

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

type migration struct {
	version int
	name    string
	sql     string
}

// SQLiteStore implements StateStore backed by a WAL-mode modernc.org/sqlite database.
type SQLiteStore struct {
	db     *sql.DB
	dbPath string

	mu     sync.RWMutex
	closed bool
}

// OpenSQLite opens (or creates) <stateDir>/sidecar.sqlite3, configures WAL mode,
// busy timeout, and foreign keys, and applies embedded SQL migrations idempotently.
func OpenSQLite(ctx context.Context, stateDir string, busyTimeoutMs int) (*SQLiteStore, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(stateDir) == "" {
		return nil, fmt.Errorf("%w: stateDir must not be empty", ErrInvalidArgument)
	}
	if busyTimeoutMs < 0 {
		return nil, fmt.Errorf("%w: busyTimeoutMs must be >= 0", ErrInvalidArgument)
	}

	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return nil, fmt.Errorf("sidecar: create state dir %q: %w", stateDir, err)
	}

	dbPath := filepath.Join(stateDir, "sidecar.sqlite3")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("sidecar: open sqlite %q: %w", dbPath, err)
	}

	// Keep exactly one persistent connection so connection-scoped PRAGMAs
	// (busy_timeout, foreign_keys) apply to every query without pool churn.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)

	store := &SQLiteStore{
		db:     db,
		dbPath: dbPath,
	}

	if err := store.configureAndMigrate(ctx, busyTimeoutMs); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *SQLiteStore) configureAndMigrate(ctx context.Context, busyTimeoutMs int) error {
	pragmas := []string{
		fmt.Sprintf("PRAGMA busy_timeout=%d;", busyTimeoutMs),
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
	}
	for _, p := range pragmas {
		if _, err := s.db.ExecContext(ctx, p); err != nil {
			return fmt.Errorf("sidecar: apply %q: %w", p, err)
		}
	}

	migrations, err := loadMigrations()
	if err != nil {
		return err
	}

	conn, rollback, commit, err := s.beginImmediate(ctx)
	if err != nil {
		return fmt.Errorf("sidecar: begin migration tx: %w", err)
	}
	defer rollback()

	if _, err := conn.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at_unix_ms INTEGER NOT NULL
		);
	`); err != nil {
		return fmt.Errorf("sidecar: create schema_migrations: %w", err)
	}

	for _, m := range migrations {
		var exists int
		err := conn.QueryRowContext(ctx, `SELECT 1 FROM schema_migrations WHERE version = ?;`, m.version).Scan(&exists)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("sidecar: check migration %d (%s): %w", m.version, m.name, err)
		}

		if _, err := conn.ExecContext(ctx, m.sql); err != nil {
			return fmt.Errorf("sidecar: execute migration %d (%s): %w", m.version, m.name, err)
		}
		if _, err := conn.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at_unix_ms) VALUES (?, ?);`,
			m.version, time.Now().UTC().UnixMilli()); err != nil {
			return fmt.Errorf("sidecar: record migration %d (%s): %w", m.version, m.name, err)
		}
	}

	if err := commit(); err != nil {
		return fmt.Errorf("sidecar: commit migrations: %w", err)
	}
	return nil
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return nil, fmt.Errorf("sidecar: read embedded migrations: %w", err)
	}

	migrations := make([]migration, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		prefix, _, ok := strings.Cut(entry.Name(), "_")
		if !ok {
			return nil, fmt.Errorf("sidecar: migration filename %q missing version prefix", entry.Name())
		}
		version, err := strconv.Atoi(prefix)
		if err != nil || version <= 0 {
			return nil, fmt.Errorf("sidecar: invalid migration version in %q", entry.Name())
		}
		raw, err := migrationsFS.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return nil, fmt.Errorf("sidecar: read migration %q: %w", entry.Name(), err)
		}
		migrations = append(migrations, migration{
			version: version,
			name:    entry.Name(),
			sql:     string(raw),
		})
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].version < migrations[j].version
	})
	return migrations, nil
}

func (s *SQLiteStore) beginImmediate(ctx context.Context) (conn *sql.Conn, rollback func(), commit func() error, err error) {
	conn, err = s.db.Conn(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE;"); err != nil {
		_ = conn.Close()
		return nil, nil, nil, err
	}

	done := false
	rollback = func() {
		if done {
			return
		}
		done = true
		_, _ = conn.ExecContext(context.Background(), "ROLLBACK;")
		_ = conn.Close()
	}
	commit = func() error {
		if done {
			return nil
		}
		_, err := conn.ExecContext(ctx, "COMMIT;")
		if err != nil {
			// Leave done=false so caller's deferred rollback cleans up.
			return err
		}
		done = true
		return conn.Close()
	}
	return conn, rollback, commit, nil
}

// DBPath returns the filesystem path of the underlying SQLite database file.
func (s *SQLiteStore) DBPath() string {
	return s.dbPath
}

// Get retrieves persisted UI state for canonicalPath, or (nil, nil) if none exists.
func (s *SQLiteStore) Get(ctx context.Context, canonicalPath string) (*DocumentUIState, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if canonicalPath == "" {
		return nil, fmt.Errorf("%w: canonicalPath must not be empty", ErrInvalidArgument)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, ErrStoreClosed
	}

	var (
		state           DocumentUIState
		activeLens      string
		sectionJSON     string
		gridViewsJSON   string
		cardViewsJSON   string
		updatedAtUnixMs int64
	)

	err := s.db.QueryRowContext(ctx, `
		SELECT canonical_path, last_content_hash, active_lens, kanban_heading_lv,
		       section_lenses_json, grid_views_json, card_views_json, updated_at_unix_ms
		FROM document_ui_states
		WHERE canonical_path = ?;
	`, canonicalPath).Scan(
		&state.CanonicalPath,
		&state.LastContentHash,
		&activeLens,
		&state.KanbanHeadingLv,
		&sectionJSON,
		&gridViewsJSON,
		&cardViewsJSON,
		&updatedAtUnixMs,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sidecar: get ui state %q: %w", canonicalPath, err)
	}

	state.ActiveLens = LensKind(activeLens)
	state.UpdatedAt = time.UnixMilli(updatedAtUnixMs).UTC()
	state.SectionLenses = make(map[string]string)
	state.GridViews = make(map[string]GridViewConfig)
	state.CardViews = make(map[string]CardViewConfig)
	state.ScratchNotes = []ScratchNote{}

	if sectionJSON != "" {
		if err := json.Unmarshal([]byte(sectionJSON), &state.SectionLenses); err != nil {
			return nil, fmt.Errorf("sidecar: decode section_lenses_json for %q: %w", canonicalPath, err)
		}
		if state.SectionLenses == nil {
			state.SectionLenses = make(map[string]string)
		}
	}
	if gridViewsJSON != "" {
		if err := json.Unmarshal([]byte(gridViewsJSON), &state.GridViews); err != nil {
			return nil, fmt.Errorf("sidecar: decode grid_views_json for %q: %w", canonicalPath, err)
		}
		if state.GridViews == nil {
			state.GridViews = make(map[string]GridViewConfig)
		}
	}
	if cardViewsJSON != "" {
		if err := json.Unmarshal([]byte(cardViewsJSON), &state.CardViews); err != nil {
			return nil, fmt.Errorf("sidecar: decode card_views_json for %q: %w", canonicalPath, err)
		}
		if state.CardViews == nil {
			state.CardViews = make(map[string]CardViewConfig)
		}
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT note_id, block_anchor, note_text, created_at_unix_ms, updated_at_unix_ms
		FROM document_scratch_notes
		WHERE canonical_path = ?
		ORDER BY created_at_unix_ms ASC, note_id ASC;
	`, canonicalPath)
	if err != nil {
		return nil, fmt.Errorf("sidecar: query scratch notes for %q: %w", canonicalPath, err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			note            ScratchNote
			createdAtUnixMs int64
			noteUpdatedMs   int64
		)
		if err := rows.Scan(&note.NoteID, &note.BlockAnchor, &note.NoteText, &createdAtUnixMs, &noteUpdatedMs); err != nil {
			return nil, fmt.Errorf("sidecar: scan scratch note for %q: %w", canonicalPath, err)
		}
		note.CreatedAt = time.UnixMilli(createdAtUnixMs).UTC()
		note.UpdatedAt = time.UnixMilli(noteUpdatedMs).UTC()
		state.ScratchNotes = append(state.ScratchNotes, note)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sidecar: iterate scratch notes for %q: %w", canonicalPath, err)
	}

	return &state, nil
}

// Save upserts a DocumentUIState and replaces its associated scratch notes atomically.
func (s *SQLiteStore) Save(ctx context.Context, state DocumentUIState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	norm, err := normalizeAndValidateState(state, time.Now().UTC())
	if err != nil {
		return err
	}

	sectionBytes, err := json.Marshal(norm.SectionLenses)
	if err != nil {
		return fmt.Errorf("sidecar: marshal sectionLenses: %w", err)
	}
	gridBytes, err := json.Marshal(norm.GridViews)
	if err != nil {
		return fmt.Errorf("sidecar: marshal gridViews: %w", err)
	}
	cardBytes, err := json.Marshal(norm.CardViews)
	if err != nil {
		return fmt.Errorf("sidecar: marshal cardViews: %w", err)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return ErrStoreClosed
	}

	conn, rollback, commit, err := s.beginImmediate(ctx)
	if err != nil {
		return fmt.Errorf("sidecar: begin save tx: %w", err)
	}
	defer rollback()

	if _, err := conn.ExecContext(ctx, `
		INSERT INTO document_ui_states (
			canonical_path, last_content_hash, active_lens, kanban_heading_lv,
			section_lenses_json, grid_views_json, card_views_json, updated_at_unix_ms
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(canonical_path) DO UPDATE SET
			last_content_hash   = excluded.last_content_hash,
			active_lens         = excluded.active_lens,
			kanban_heading_lv   = excluded.kanban_heading_lv,
			section_lenses_json = excluded.section_lenses_json,
			grid_views_json     = excluded.grid_views_json,
			card_views_json     = excluded.card_views_json,
			updated_at_unix_ms  = excluded.updated_at_unix_ms;
	`,
		norm.CanonicalPath,
		norm.LastContentHash,
		string(norm.ActiveLens),
		norm.KanbanHeadingLv,
		string(sectionBytes),
		string(gridBytes),
		string(cardBytes),
		norm.UpdatedAt.UnixMilli(),
	); err != nil {
		return fmt.Errorf("sidecar: upsert ui state %q: %w", norm.CanonicalPath, err)
	}

	if _, err := conn.ExecContext(ctx, `DELETE FROM document_scratch_notes WHERE canonical_path = ?;`, norm.CanonicalPath); err != nil {
		return fmt.Errorf("sidecar: clear scratch notes %q: %w", norm.CanonicalPath, err)
	}

	if len(norm.ScratchNotes) > 0 {
		stmt, err := conn.PrepareContext(ctx, `
			INSERT INTO document_scratch_notes (
				note_id, canonical_path, block_anchor, note_text, created_at_unix_ms, updated_at_unix_ms
			) VALUES (?, ?, ?, ?, ?, ?);
		`)
		if err != nil {
			return fmt.Errorf("sidecar: prepare scratch note insert: %w", err)
		}
		defer stmt.Close()

		for _, note := range norm.ScratchNotes {
			if _, err := stmt.ExecContext(ctx,
				note.NoteID,
				norm.CanonicalPath,
				note.BlockAnchor,
				note.NoteText,
				note.CreatedAt.UnixMilli(),
				note.UpdatedAt.UnixMilli(),
			); err != nil {
				if strings.Contains(err.Error(), "UNIQUE constraint failed") {
					return fmt.Errorf("%w: scratch note %q already exists: %v", ErrConflict, note.NoteID, err)
				}
				return fmt.Errorf("sidecar: insert scratch note %q: %w", note.NoteID, err)
			}
		}
	}

	if err := commit(); err != nil {
		return fmt.Errorf("sidecar: commit save tx: %w", err)
	}
	return nil
}

// Relocate moves UI state and cascaded scratch notes from oldCanonicalPath to newCanonicalPath.
// If oldCanonicalPath does not exist, Relocate is a no-op.
// If newCanonicalPath already exists, the destination row and its scratch notes are replaced.
func (s *SQLiteStore) Relocate(ctx context.Context, oldCanonicalPath, newCanonicalPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if oldCanonicalPath == "" || newCanonicalPath == "" {
		return fmt.Errorf("%w: oldCanonicalPath and newCanonicalPath must not be empty", ErrInvalidArgument)
	}
	if oldCanonicalPath == newCanonicalPath {
		return nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return ErrStoreClosed
	}

	conn, rollback, commit, err := s.beginImmediate(ctx)
	if err != nil {
		return fmt.Errorf("sidecar: begin relocate tx: %w", err)
	}
	defer rollback()

	var exists int
	err = conn.QueryRowContext(ctx, `SELECT 1 FROM document_ui_states WHERE canonical_path = ?;`, oldCanonicalPath).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("sidecar: check source state %q: %w", oldCanonicalPath, err)
	}

	// Remove any colliding destination row first so ON DELETE CASCADE cleans its notes.
	if _, err := conn.ExecContext(ctx, `DELETE FROM document_ui_states WHERE canonical_path = ?;`, newCanonicalPath); err != nil {
		return fmt.Errorf("sidecar: delete colliding destination state %q: %w", newCanonicalPath, err)
	}

	// Update primary key; ON UPDATE CASCADE propagates to document_scratch_notes.
	if _, err := conn.ExecContext(ctx, `UPDATE document_ui_states SET canonical_path = ? WHERE canonical_path = ?;`,
		newCanonicalPath, oldCanonicalPath); err != nil {
		return fmt.Errorf("sidecar: update canonical_path %q -> %q: %w", oldCanonicalPath, newCanonicalPath, err)
	}

	if err := commit(); err != nil {
		return fmt.Errorf("sidecar: commit relocate tx: %w", err)
	}
	return nil
}

// ListRecent returns up to limit recent workspaces ordered most-recent first.
func (s *SQLiteStore) ListRecent(ctx context.Context, limit int) ([]RecentWorkspace, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, ErrStoreClosed
	}

	if limit <= 0 {
		return []RecentWorkspace{}, nil
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT canonical_path, entry_kind, last_opened_unix_ms
		FROM recent_workspaces
		ORDER BY last_opened_unix_ms DESC, canonical_path ASC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("sidecar: list recent workspaces: %w", err)
	}
	defer rows.Close()

	out := make([]RecentWorkspace, 0)
	for rows.Next() {
		var (
			item    RecentWorkspace
			openedM int64
		)
		if err := rows.Scan(&item.CanonicalPath, &item.EntryKind, &openedM); err != nil {
			return nil, fmt.Errorf("sidecar: scan recent workspace: %w", err)
		}
		item.LastOpenedAt = time.UnixMilli(openedM).UTC()
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sidecar: iterate recent workspaces: %w", err)
	}
	return out, nil
}

// TouchRecent records or updates a recently opened file or folder workspace.
func (s *SQLiteStore) TouchRecent(ctx context.Context, entry RecentWorkspace) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	norm, err := normalizeAndValidateRecent(entry, time.Now().UTC())
	if err != nil {
		return err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return ErrStoreClosed
	}

	conn, rollback, commit, err := s.beginImmediate(ctx)
	if err != nil {
		return fmt.Errorf("sidecar: begin touch recent tx: %w", err)
	}
	defer rollback()

	if _, err := conn.ExecContext(ctx, `
		INSERT INTO recent_workspaces (canonical_path, entry_kind, last_opened_unix_ms)
		VALUES (?, ?, ?)
		ON CONFLICT(canonical_path) DO UPDATE SET
			entry_kind          = excluded.entry_kind,
			last_opened_unix_ms = excluded.last_opened_unix_ms;
	`, norm.CanonicalPath, norm.EntryKind, norm.LastOpenedAt.UnixMilli()); err != nil {
		return fmt.Errorf("sidecar: upsert recent workspace %q: %w", norm.CanonicalPath, err)
	}

	if err := commit(); err != nil {
		return fmt.Errorf("sidecar: commit touch recent tx: %w", err)
	}
	return nil
}

// Close closes the underlying SQLite database connection. Safe to call multiple times.
func (s *SQLiteStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.db.Close()
}
