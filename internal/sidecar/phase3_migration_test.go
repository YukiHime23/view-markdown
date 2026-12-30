package sidecar_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/antigravity/mdui/internal/sidecar"
	"github.com/antigravity/mdui/internal/testutil"
	_ "modernc.org/sqlite"
)

func TestMigration001To002PreservesExistingData(t *testing.T) {
	ctx := context.Background()
	stateDir := t.TempDir()
	dbPath := filepath.Join(stateDir, "sidecar.sqlite3")

	// Seed an authentic v001 database using internal/sidecar/migrations/001_init.sql.
	initSQLPath := filepath.Join(testutil.RepoRoot(t), "internal", "sidecar", "migrations", "001_init.sql")
	initSQL, err := os.ReadFile(initSQLPath)
	if err != nil {
		t.Fatalf("read 001_init.sql: %v", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at_unix_ms INTEGER NOT NULL
		);
	`); err != nil {
		_ = db.Close()
		t.Fatalf("create schema_migrations: %v", err)
	}
	if _, err := db.ExecContext(ctx, string(initSQL)); err != nil {
		_ = db.Close()
		t.Fatalf("exec 001_init.sql: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at_unix_ms) VALUES (1, 1700000000000);`); err != nil {
		_ = db.Close()
		t.Fatalf("insert schema_migrations v1: %v", err)
	}

	gridJSON := `{"table#0":{"sort":[{"column":"Priority","direction":"desc"}],"filters":[{"column":"Status","op":"eq","value":"Doing"}],"hiddenColumns":["Notes"]}}`
	sectionJSON := `{"table#0":"datagrid","kanban#0":"kanban"}`
	docPath := filepath.Join("vault", "roadmap.md")

	if _, err := db.ExecContext(ctx, `
		INSERT INTO document_ui_states (
			canonical_path, last_content_hash, active_lens, kanban_heading_lv,
			section_lenses_json, grid_views_json, updated_at_unix_ms
		) VALUES (?, ?, ?, ?, ?, ?, ?);
	`, docPath, "hash-v1", "kanban", 3, sectionJSON, gridJSON, int64(1700000001000)); err != nil {
		_ = db.Close()
		t.Fatalf("insert v001 ui state: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO document_scratch_notes (
			note_id, canonical_path, block_anchor, note_text, created_at_unix_ms, updated_at_unix_ms
		) VALUES (?, ?, ?, ?, ?, ?);
	`, "note-legacy-1", docPath, "heading:todo#0", "Ghi chú từ Phase 2", int64(1700000000500), int64(1700000001000)); err != nil {
		_ = db.Close()
		t.Fatalf("insert v001 scratch note: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close v001 db: %v", err)
	}

	// Reopen via OpenSQLite -> automatically applies 002_card_views.sql without losing data.
	store, err := sidecar.OpenSQLite(ctx, stateDir, 5000)
	if err != nil {
		t.Fatalf("OpenSQLite migration 001->002 failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	got, err := store.Get(ctx, docPath)
	if err != nil {
		t.Fatalf("Get after migration failed: %v", err)
	}
	if got == nil {
		t.Fatal("expected migrated DocumentUIState, got nil")
	}
	if got.ActiveLens != sidecar.LensKanban || got.KanbanHeadingLv != 3 || got.LastContentHash != "hash-v1" {
		t.Fatalf("unexpected migrated header fields: %+v", got)
	}
	if got.SectionLenses["kanban#0"] != "kanban" || got.SectionLenses["table#0"] != "datagrid" {
		t.Fatalf("SectionLenses lost after migration: %+v", got.SectionLenses)
	}
	gv, ok := got.GridViews["table#0"]
	if !ok || len(gv.Sort) != 1 || gv.Sort[0].Column != "Priority" || len(gv.Filters) != 1 || len(gv.HiddenColumns) != 1 {
		t.Fatalf("GridViews lost or altered during migration: %+v", got.GridViews)
	}
	if len(got.ScratchNotes) != 1 || got.ScratchNotes[0].NoteID != "note-legacy-1" || got.ScratchNotes[0].NoteText != "Ghi chú từ Phase 2" {
		t.Fatalf("ScratchNotes lost or altered during migration: %+v", got.ScratchNotes)
	}
	if got.CardViews == nil || len(got.CardViews) != 0 {
		t.Fatalf("expected non-nil empty CardViews after migration, got %+v", got.CardViews)
	}

	// Re-opening a second time must be strictly idempotent.
	_ = store.Close()
	store2, err := sidecar.OpenSQLite(ctx, stateDir, 5000)
	if err != nil {
		t.Fatalf("second OpenSQLite failed: %v", err)
	}
	defer func() { _ = store2.Close() }()
}

func TestCardViews_SaveGetRelocate_Parity(t *testing.T) {
	factories := []struct {
		name string
		new  func(t *testing.T) sidecar.StateStore
	}{
		{
			name: "SQLiteStore",
			new: func(t *testing.T) sidecar.StateStore {
				s, err := sidecar.OpenSQLite(context.Background(), t.TempDir(), 5000)
				if err != nil {
					t.Fatalf("OpenSQLite: %v", err)
				}
				return s
			},
		},
		{
			name: "MemoryStateStore",
			new: func(t *testing.T) sidecar.StateStore {
				return sidecar.NewMemoryStateStore()
			},
		},
	}

	for _, f := range factories {
		t.Run(f.name, func(t *testing.T) {
			ctx := context.Background()
			store := f.new(t)
			defer func() { _ = store.Close() }()

			oldPath := filepath.Join("docs", "services.md")
			newPath := filepath.Join("docs", "services-renamed.md")
			now := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)

			state := sidecar.DocumentUIState{
				CanonicalPath:   oldPath,
				LastContentHash: "hash-cards-1",
				ActiveLens:      sidecar.LensCards,
				CardViews: map[string]sidecar.CardViewConfig{
					"table#0": {
						SearchQuery: "auth",
						AttributeFilters: map[string][]string{
							"Status": {"Doing", "Blocked"},
						},
					},
					"sections#0": {
						SearchQuery: "tiếng việt",
						AttributeFilters: map[string][]string{
							"Owner": {"Team Core"},
						},
					},
				},
				UpdatedAt: now,
			}

			if err := store.Save(ctx, state); err != nil {
				t.Fatalf("Save failed: %v", err)
			}

			// Mutate caller slice/map to verify isolation.
			state.CardViews["table#0"].AttributeFilters["Status"][0] = "MUTATED"

			got, err := store.Get(ctx, oldPath)
			if err != nil {
				t.Fatalf("Get failed: %v", err)
			}
			if got == nil || !reflect.DeepEqual(got.CardViews["table#0"].AttributeFilters["Status"], []string{"Doing", "Blocked"}) {
				t.Fatalf("CardViews roundtrip/isolation failed: %+v", got)
			}
			if got.CardViews["sections#0"].SearchQuery != "tiếng việt" {
				t.Fatalf("unexpected sections#0 CardView: %+v", got.CardViews["sections#0"])
			}

			if err := store.Relocate(ctx, oldPath, newPath); err != nil {
				t.Fatalf("Relocate failed: %v", err)
			}
			if oldGot, err := store.Get(ctx, oldPath); err != nil || oldGot != nil {
				t.Fatalf("expected old path removed after Relocate, got %+v err=%v", oldGot, err)
			}
			moved, err := store.Get(ctx, newPath)
			if err != nil || moved == nil {
				t.Fatalf("expected relocated state, got %+v err=%v", moved, err)
			}
			if !reflect.DeepEqual(moved.CardViews, got.CardViews) {
				t.Fatalf("CardViews changed across Relocate:\ngot:  %+v\nwant: %+v", moved.CardViews, got.CardViews)
			}
		})
	}
}

func TestReconcileWithDocument_CardViewsEC08(t *testing.T) {
	baseState := &sidecar.DocumentUIState{
		CanonicalPath:   "/workspace/board.md",
		LastContentHash: "hash-old",
		ActiveLens:      sidecar.LensCards,
		KanbanHeadingLv: 3,
		SectionLenses: map[string]string{
			"table#0":  "cards",
			"kanban#0": "kanban",
		},
		CardViews: map[string]sidecar.CardViewConfig{
			// table#0 keeps cols[1:] ("Status", "Owner"), drops col[0] ("Title") and deleted "RemovedCol",
			// drops empty value slice, keeps SearchQuery.
			"table#0": {
				SearchQuery: "roadmap",
				AttributeFilters: map[string][]string{
					"Title":      {"Item A"},         // col[0] is card title, NOT filterable attribute
					"Status":     {"Active", "Open"}, // valid in cols[1:]
					"Owner":      {},                 // empty slice -> pruned
					"RemovedCol": {"X"},              // missing in schema -> pruned
				},
			},
			// table#1 has only col[0] or only searchQuery left after attribute pruning -> SearchQuery preserved.
			"table#1": {
				SearchQuery: "keep-search",
				AttributeFilters: map[string][]string{
					"GoneAttr": {"v"},
				},
			},
			// table#2 was deleted from document -> entire CardView dropped.
			"table#2": {
				SearchQuery: "dropped-table",
			},
			// sections#0 exists with SectionAttrs {"Tier", "Region"} -> "Tier" preserved, "LegacyAttr" pruned.
			"sections#0": {
				SearchQuery: "",
				AttributeFilters: map[string][]string{
					"Tier":       {"P0"},
					"LegacyAttr": {"yes"},
				},
			},
			// sections#1 exists, its only filter attr was removed & SearchQuery is blank -> entire entry omitted.
			"sections#1": {
				SearchQuery: "   ",
				AttributeFilters: map[string][]string{
					"DeletedAttr": {"val"},
				},
			},
			// sections#2 no longer exists in schema -> dropped.
			"sections#2": {
				SearchQuery: "gone-group",
			},
		},
		ScratchNotes: []sidecar.ScratchNote{
			{NoteID: "n1", BlockAnchor: "table#0", NoteText: "Preserve me"},
		},
	}

	schema := sidecar.DocumentSchema{
		Tables: map[string][]string{
			"table#0": {"Title", "Status", "Owner"},
			"table#1": {"OnlyTitle"},
		},
		SectionAttrs: map[string][]string{
			"sections#0": {"Tier", "Region"},
			"sections#1": {"Owner"},
		},
	}

	// Same hash -> no drift, CardViews left untouched.
	sameCleaned, sameDrifted := sidecar.ReconcileWithDocument(baseState, schema, "hash-old")
	if sameDrifted {
		t.Fatal("expected drifted=false when hash matches")
	}
	if !reflect.DeepEqual(sameCleaned.CardViews, baseState.CardViews) {
		t.Fatalf("CardViews mutated when hash matched")
	}

	// Changed hash -> EC-08 reconciliation runs.
	cleaned, drifted := sidecar.ReconcileWithDocument(baseState, schema, "hash-new")
	if !drifted {
		t.Fatal("expected drifted=true when hash changed")
	}
	if cleaned.LastContentHash != "hash-new" {
		t.Fatalf("LastContentHash = %q, want hash-new", cleaned.LastContentHash)
	}
	if cleaned.ActiveLens != sidecar.LensCards || cleaned.KanbanHeadingLv != 3 {
		t.Fatalf("ActiveLens/KanbanHeadingLv not preserved: %+v", cleaned)
	}
	if len(cleaned.ScratchNotes) != 1 || cleaned.ScratchNotes[0].NoteText != "Preserve me" {
		t.Fatalf("ScratchNotes not preserved: %+v", cleaned.ScratchNotes)
	}

	// Verify table#0: SearchQuery preserved, only "Status" attribute filter remains.
	t0, ok := cleaned.CardViews["table#0"]
	if !ok {
		t.Fatal("expected table#0 in reconciled CardViews")
	}
	if t0.SearchQuery != "roadmap" {
		t.Fatalf("table#0 SearchQuery = %q, want roadmap", t0.SearchQuery)
	}
	wantT0Filters := map[string][]string{"Status": {"Active", "Open"}}
	if !reflect.DeepEqual(t0.AttributeFilters, wantT0Filters) {
		t.Fatalf("table#0 AttributeFilters = %+v, want %+v", t0.AttributeFilters, wantT0Filters)
	}

	// Verify table#1: SearchQuery preserved even with nil/empty AttributeFilters.
	t1, ok := cleaned.CardViews["table#1"]
	if !ok || t1.SearchQuery != "keep-search" || len(t1.AttributeFilters) != 0 {
		t.Fatalf("unexpected table#1 after reconcile: ok=%v cfg=%+v", ok, t1)
	}

	// Verify table#2 dropped.
	if _, exists := cleaned.CardViews["table#2"]; exists {
		t.Fatal("expected deleted table#2 to be dropped")
	}

	// Verify sections#0 keeps "Tier", drops "LegacyAttr".
	s0, ok := cleaned.CardViews["sections#0"]
	if !ok || !reflect.DeepEqual(s0.AttributeFilters, map[string][]string{"Tier": {"P0"}}) {
		t.Fatalf("unexpected sections#0 after reconcile: ok=%v cfg=%+v", ok, s0)
	}

	// Verify sections#1 (blank search + all filters pruned) and sections#2 (missing) are omitted.
	if _, exists := cleaned.CardViews["sections#1"]; exists {
		t.Fatal("expected empty sections#1 entry to be omitted")
	}
	if _, exists := cleaned.CardViews["sections#2"]; exists {
		t.Fatal("expected missing sections#2 entry to be dropped")
	}
}
