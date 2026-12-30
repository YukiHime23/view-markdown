package sidecar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

type storeFactory func(t *testing.T) StateStore

func runContractParitySuite(t *testing.T, name string, newStore storeFactory) {
	t.Helper()

	t.Run(name+"/GetAbsentAndValidation", func(t *testing.T) {
		store := newStore(t)
		defer func() { _ = store.Close() }()
		ctx := context.Background()

		got, err := store.Get(ctx, "/nonexistent/doc.md")
		if err != nil {
			t.Fatalf("Get absent returned unexpected error: %v", err)
		}
		if got != nil {
			t.Fatalf("Get absent = %+v, want nil", got)
		}

		if _, err := store.Get(ctx, ""); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("Get empty path err = %v, want ErrInvalidArgument", err)
		}
	})

	t.Run(name+"/SaveAndGetRoundTripAndIsolation", func(t *testing.T) {
		store := newStore(t)
		defer func() { _ = store.Close() }()
		ctx := context.Background()

		t1 := time.Date(2026, 12, 29, 10, 0, 0, 123000000, time.UTC)
		t2 := time.Date(2026, 12, 29, 10, 5, 0, 456000000, time.UTC)
		docPath := filepath.Join("workspace", "tài liệu", "roadmap.md")

		want := DocumentUIState{
			CanonicalPath:   docPath,
			LastContentHash: "sha256:abc123",
			ActiveLens:      LensKanban,
			SectionLenses: map[string]string{
				"heading:sprint-1#0": string(LensDataGrid),
			},
			KanbanHeadingLv: 2,
			GridViews: map[string]GridViewConfig{
				"table#0": {
					Sort: []GridSortRule{
						{Column: "Priority", Direction: "desc"},
					},
					Filters: []GridFilterRule{
						{Column: "Status", Op: "eq", Value: "Doing"},
					},
					HiddenColumns: []string{"Notes"},
				},
			},
			ScratchNotes: []ScratchNote{
				{
					NoteID:      "note-1",
					BlockAnchor: "heading:todo#0",
					NoteText:    "Kiểm tra lại deadline tuần sau",
					CreatedAt:   t1,
					UpdatedAt:   t2,
				},
				{
					NoteID:      "note-2",
					BlockAnchor: "table#0",
					NoteText:    "Cột Priority cần sort giảm dần",
					CreatedAt:   t2,
					UpdatedAt:   t2,
				},
			},
			UpdatedAt: t2,
		}

		if err := store.Save(ctx, want); err != nil {
			t.Fatalf("Save failed: %v", err)
		}

		// Mutate caller's maps/slices to verify defensive copy on Save.
		want.SectionLenses["mutated"] = "raw"
		want.GridViews["table#0"].HiddenColumns[0] = "MUTATED"
		want.ScratchNotes[0].NoteText = "MUTATED"

		got, err := store.Get(ctx, docPath)
		if err != nil {
			t.Fatalf("Get failed: %v", err)
		}
		if got == nil {
			t.Fatal("Get returned nil, want saved state")
		}
		if got.CanonicalPath != docPath || got.LastContentHash != "sha256:abc123" {
			t.Fatalf("unexpected identity fields: %+v", got)
		}
		if got.ActiveLens != LensKanban || got.KanbanHeadingLv != 2 {
			t.Fatalf("unexpected lens fields: %+v", got)
		}
		if _, leaked := got.SectionLenses["mutated"]; leaked {
			t.Fatal("caller mutation leaked into stored SectionLenses")
		}
		if got.GridViews["table#0"].HiddenColumns[0] != "Notes" {
			t.Fatalf("caller mutation leaked into stored GridViews: %+v", got.GridViews["table#0"])
		}
		if len(got.ScratchNotes) != 2 || got.ScratchNotes[0].NoteText != "Kiểm tra lại deadline tuần sau" {
			t.Fatalf("unexpected ScratchNotes: %+v", got.ScratchNotes)
		}
		if !got.UpdatedAt.Equal(t2) || !got.ScratchNotes[0].CreatedAt.Equal(t1) {
			t.Fatalf("timestamps mismatch: updatedAt=%v noteCreatedAt=%v", got.UpdatedAt, got.ScratchNotes[0].CreatedAt)
		}

		// Update state and replace scratch notes (remove note-1, add note-3).
		updated := *got
		updated.ActiveLens = LensDataGrid
		updated.ScratchNotes = []ScratchNote{
			{
				NoteID:      "note-3",
				BlockAnchor: "table#0",
				NoteText:    "Replaced note",
				CreatedAt:   t2,
				UpdatedAt:   t2,
			},
		}
		if err := store.Save(ctx, updated); err != nil {
			t.Fatalf("Save update failed: %v", err)
		}

		got2, err := store.Get(ctx, docPath)
		if err != nil {
			t.Fatalf("Get after update failed: %v", err)
		}
		if got2.ActiveLens != LensDataGrid {
			t.Fatalf("ActiveLens = %q, want %q", got2.ActiveLens, LensDataGrid)
		}
		if len(got2.ScratchNotes) != 1 || got2.ScratchNotes[0].NoteID != "note-3" {
			t.Fatalf("ScratchNotes after replace = %+v, want only note-3", got2.ScratchNotes)
		}
	})

	t.Run(name+"/DefaultsAndValidationErrors", func(t *testing.T) {
		store := newStore(t)
		defer func() { _ = store.Close() }()
		ctx := context.Background()

		if err := store.Save(ctx, DocumentUIState{}); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("Save empty path err = %v, want ErrInvalidArgument", err)
		}
		if err := store.Save(ctx, DocumentUIState{
			CanonicalPath: "/a.md",
			ScratchNotes:  []ScratchNote{{NoteID: ""}},
		}); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("Save empty noteId err = %v, want ErrInvalidArgument", err)
		}
		if err := store.Save(ctx, DocumentUIState{
			CanonicalPath: "/a.md",
			ScratchNotes:  []ScratchNote{{NoteID: "dup"}, {NoteID: "dup"}},
		}); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("Save duplicate noteId in same doc err = %v, want ErrInvalidArgument", err)
		}

		// Save minimal state with nil maps/slices and empty ActiveLens.
		if err := store.Save(ctx, DocumentUIState{
			CanonicalPath:   "/minimal.md",
			LastContentHash: "h1",
		}); err != nil {
			t.Fatalf("Save minimal failed: %v", err)
		}
		got, err := store.Get(ctx, "/minimal.md")
		if err != nil {
			t.Fatalf("Get minimal failed: %v", err)
		}
		if got.ActiveLens != LensDocument {
			t.Fatalf("default ActiveLens = %q, want %q", got.ActiveLens, LensDocument)
		}
		if got.SectionLenses == nil || got.GridViews == nil || got.ScratchNotes == nil {
			t.Fatalf("expected non-nil normalized collections: %+v", got)
		}
		if got.UpdatedAt.IsZero() {
			t.Fatal("expected non-zero default UpdatedAt")
		}

		// Cross-document duplicate NoteID conflict.
		if err := store.Save(ctx, DocumentUIState{
			CanonicalPath: "/doc1.md",
			ScratchNotes:  []ScratchNote{{NoteID: "shared-id", NoteText: "one"}},
		}); err != nil {
			t.Fatalf("Save doc1 failed: %v", err)
		}
		err = store.Save(ctx, DocumentUIState{
			CanonicalPath: "/doc2.md",
			ScratchNotes:  []ScratchNote{{NoteID: "shared-id", NoteText: "two"}},
		})
		if !errors.Is(err, ErrConflict) {
			t.Fatalf("cross-doc duplicate NoteID err = %v, want ErrConflict", err)
		}
	})

	t.Run(name+"/RelocateWithNotesAndCollision", func(t *testing.T) {
		store := newStore(t)
		defer func() { _ = store.Close() }()
		ctx := context.Background()

		// Relocate missing source is a no-op.
		if err := store.Relocate(ctx, "/missing.md", "/dest.md"); err != nil {
			t.Fatalf("Relocate missing source failed: %v", err)
		}
		if got, err := store.Get(ctx, "/dest.md"); err != nil || got != nil {
			t.Fatalf("expected dest absent after missing relocate, got=%+v err=%v", got, err)
		}

		// Relocate empty paths -> ErrInvalidArgument.
		if err := store.Relocate(ctx, "", "/b.md"); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("Relocate empty old err = %v, want ErrInvalidArgument", err)
		}
		if err := store.Relocate(ctx, "/a.md", ""); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("Relocate empty new err = %v, want ErrInvalidArgument", err)
		}

		// Relocate same path is a no-op.
		if err := store.Relocate(ctx, "/same.md", "/same.md"); err != nil {
			t.Fatalf("Relocate same path failed: %v", err)
		}

		now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
		src := DocumentUIState{
			CanonicalPath:   "/old/notes.md",
			LastContentHash: "hash-src",
			ActiveLens:      LensSlides,
			KanbanHeadingLv: 3,
			ScratchNotes: []ScratchNote{
				{NoteID: "src-note-1", BlockAnchor: "slide#0", NoteText: "keep me", CreatedAt: now, UpdatedAt: now},
				{NoteID: "src-note-2", BlockAnchor: "slide#1", NoteText: "keep me too", CreatedAt: now.Add(time.Second), UpdatedAt: now.Add(time.Second)},
			},
			UpdatedAt: now,
		}
		dst := DocumentUIState{
			CanonicalPath:   "/new/notes.md",
			LastContentHash: "hash-dst",
			ActiveLens:      LensRaw,
			ScratchNotes: []ScratchNote{
				{NoteID: "dst-note-1", BlockAnchor: "p#0", NoteText: "should be deleted on overwrite", CreatedAt: now, UpdatedAt: now},
			},
			UpdatedAt: now,
		}
		if err := store.Save(ctx, src); err != nil {
			t.Fatalf("Save src failed: %v", err)
		}
		if err := store.Save(ctx, dst); err != nil {
			t.Fatalf("Save dst failed: %v", err)
		}

		// Relocate src onto colliding dst.
		if err := store.Relocate(ctx, "/old/notes.md", "/new/notes.md"); err != nil {
			t.Fatalf("Relocate src->dst failed: %v", err)
		}

		if oldGot, err := store.Get(ctx, "/old/notes.md"); err != nil || oldGot != nil {
			t.Fatalf("old path should be gone after Relocate, got=%+v err=%v", oldGot, err)
		}
		newGot, err := store.Get(ctx, "/new/notes.md")
		if err != nil {
			t.Fatalf("Get relocated dest failed: %v", err)
		}
		if newGot == nil {
			t.Fatal("relocated dest returned nil")
		}
		if newGot.CanonicalPath != "/new/notes.md" || newGot.LastContentHash != "hash-src" || newGot.ActiveLens != LensSlides {
			t.Fatalf("relocated state mismatch: %+v", newGot)
		}
		if len(newGot.ScratchNotes) != 2 || newGot.ScratchNotes[0].NoteID != "src-note-1" || newGot.ScratchNotes[1].NoteID != "src-note-2" {
			t.Fatalf("relocated scratch notes mismatch: %+v", newGot.ScratchNotes)
		}

		// Colliding destination's note ID ("dst-note-1") should have been cascade-deleted,
		// so reusing it on a new document must succeed.
		if err := store.Save(ctx, DocumentUIState{
			CanonicalPath: "/brand-new.md",
			ScratchNotes:  []ScratchNote{{NoteID: "dst-note-1", NoteText: "reused"}},
		}); err != nil {
			t.Fatalf("expected dst-note-1 to be free after collision cascade delete: %v", err)
		}
	})

	t.Run(name+"/RecentWorkspaces", func(t *testing.T) {
		store := newStore(t)
		defer func() { _ = store.Close() }()
		ctx := context.Background()

		empty, err := store.ListRecent(ctx, 10)
		if err != nil {
			t.Fatalf("ListRecent empty failed: %v", err)
		}
		if len(empty) != 0 {
			t.Fatalf("ListRecent empty len = %d, want 0", len(empty))
		}

		if err := store.TouchRecent(ctx, RecentWorkspace{CanonicalPath: "", EntryKind: "file"}); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("TouchRecent empty path err = %v, want ErrInvalidArgument", err)
		}
		if err := store.TouchRecent(ctx, RecentWorkspace{CanonicalPath: "/x", EntryKind: "symlink"}); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("TouchRecent invalid kind err = %v, want ErrInvalidArgument", err)
		}

		base := time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)
		entries := []RecentWorkspace{
			{CanonicalPath: "/a.md", EntryKind: "file", LastOpenedAt: base},
			{CanonicalPath: "/proj", EntryKind: "folder", LastOpenedAt: base.Add(10 * time.Second)},
			{CanonicalPath: "/b.md", EntryKind: "file", LastOpenedAt: base.Add(20 * time.Second)},
		}
		for _, e := range entries {
			if err := store.TouchRecent(ctx, e); err != nil {
				t.Fatalf("TouchRecent %q failed: %v", e.CanonicalPath, err)
			}
		}

		// Re-touch /a.md with newer timestamp so it moves to the top.
		if err := store.TouchRecent(ctx, RecentWorkspace{
			CanonicalPath: "/a.md",
			EntryKind:     "file",
			LastOpenedAt:  base.Add(30 * time.Second),
		}); err != nil {
			t.Fatalf("re-TouchRecent /a.md failed: %v", err)
		}

		top2, err := store.ListRecent(ctx, 2)
		if err != nil {
			t.Fatalf("ListRecent(2) failed: %v", err)
		}
		if len(top2) != 2 {
			t.Fatalf("ListRecent(2) len = %d, want 2", len(top2))
		}
		if top2[0].CanonicalPath != "/a.md" || top2[1].CanonicalPath != "/b.md" {
			t.Fatalf("unexpected ordering: %+v", top2)
		}

		zeroList, err := store.ListRecent(ctx, 0)
		if err != nil || len(zeroList) != 0 {
			t.Fatalf("ListRecent(0) = %+v, err=%v; want empty nil error", zeroList, err)
		}
	})

	t.Run(name+"/CloseSemantics", func(t *testing.T) {
		store := newStore(t)
		ctx := context.Background()
		if err := store.Close(); err != nil {
			t.Fatalf("first Close failed: %v", err)
		}
		if err := store.Close(); err != nil {
			t.Fatalf("second Close failed: %v", err)
		}
		if _, err := store.Get(ctx, "/a.md"); !errors.Is(err, ErrStoreClosed) {
			t.Fatalf("Get after Close err = %v, want ErrStoreClosed", err)
		}
		if err := store.Save(ctx, DocumentUIState{CanonicalPath: "/a.md"}); !errors.Is(err, ErrStoreClosed) {
			t.Fatalf("Save after Close err = %v, want ErrStoreClosed", err)
		}
		if err := store.Relocate(ctx, "/a.md", "/b.md"); !errors.Is(err, ErrStoreClosed) {
			t.Fatalf("Relocate after Close err = %v, want ErrStoreClosed", err)
		}
		if _, err := store.ListRecent(ctx, 5); !errors.Is(err, ErrStoreClosed) {
			t.Fatalf("ListRecent after Close err = %v, want ErrStoreClosed", err)
		}
		if err := store.TouchRecent(ctx, RecentWorkspace{CanonicalPath: "/a.md", EntryKind: "file"}); !errors.Is(err, ErrStoreClosed) {
			t.Fatalf("TouchRecent after Close err = %v, want ErrStoreClosed", err)
		}
	})
}

func TestStoreContractParity(t *testing.T) {
	runContractParitySuite(t, "MemoryStateStore", func(t *testing.T) StateStore {
		return NewMemoryStateStore()
	})
	runContractParitySuite(t, "SQLiteStore", func(t *testing.T) StateStore {
		store, err := OpenSQLite(context.Background(), t.TempDir(), 5000)
		if err != nil {
			t.Fatalf("OpenSQLite failed: %v", err)
		}
		return store
	})
}

func TestSQLiteMigrationsPragmasAndCascadeDelete(t *testing.T) {
	ctx := context.Background()
	stateDir := filepath.Join(t.TempDir(), "nested", "state")

	store, err := OpenSQLite(ctx, stateDir, 4321)
	if err != nil {
		t.Fatalf("OpenSQLite failed: %v", err)
	}

	var journalMode string
	if err := store.db.QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}

	var fkEnabled int
	if err := store.db.QueryRowContext(ctx, "PRAGMA foreign_keys;").Scan(&fkEnabled); err != nil {
		t.Fatalf("query foreign_keys: %v", err)
	}
	if fkEnabled != 1 {
		t.Fatalf("foreign_keys = %d, want 1", fkEnabled)
	}

	var busyTimeout int
	if err := store.db.QueryRowContext(ctx, "PRAGMA busy_timeout;").Scan(&busyTimeout); err != nil {
		t.Fatalf("query busy_timeout: %v", err)
	}
	if busyTimeout != 4321 {
		t.Fatalf("busy_timeout = %d, want 4321", busyTimeout)
	}

	var migrationCount int
	if err := store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version = 1;").Scan(&migrationCount); err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	if migrationCount != 1 {
		t.Fatalf("migrationCount = %d, want 1", migrationCount)
	}

	// Verify ON DELETE CASCADE at the SQLite level.
	if err := store.Save(ctx, DocumentUIState{
		CanonicalPath:   "/cascade.md",
		LastContentHash: "h1",
		ActiveLens:      LensCards,
		ScratchNotes: []ScratchNote{
			{NoteID: "n1", BlockAnchor: "p#0", NoteText: "will cascade"},
			{NoteID: "n2", BlockAnchor: "p#1", NoteText: "will cascade too"},
		},
	}); err != nil {
		t.Fatalf("Save cascade doc failed: %v", err)
	}

	if _, err := store.db.ExecContext(ctx, "DELETE FROM document_ui_states WHERE canonical_path = ?;", "/cascade.md"); err != nil {
		t.Fatalf("direct delete failed: %v", err)
	}
	var remainingNotes int
	if err := store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM document_scratch_notes WHERE canonical_path = ?;", "/cascade.md").Scan(&remainingNotes); err != nil {
		t.Fatalf("count remaining notes: %v", err)
	}
	if remainingNotes != 0 {
		t.Fatalf("remainingNotes = %d, want 0 (ON DELETE CASCADE failed)", remainingNotes)
	}

	// Save persistent state, close, and reopen to verify migration idempotency.
	if err := store.Save(ctx, DocumentUIState{
		CanonicalPath:   "/persist.md",
		LastContentHash: "h-persist",
		ActiveLens:      LensKanban,
		KanbanHeadingLv: 3,
	}); err != nil {
		t.Fatalf("Save persist failed: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	reopened, err := OpenSQLite(ctx, stateDir, 5000)
	if err != nil {
		t.Fatalf("reopen OpenSQLite failed: %v", err)
	}
	defer func() { _ = reopened.Close() }()

	got, err := reopened.Get(ctx, "/persist.md")
	if err != nil {
		t.Fatalf("Get after reopen failed: %v", err)
	}
	if got == nil || got.ActiveLens != LensKanban || got.KanbanHeadingLv != 3 {
		t.Fatalf("persisted state lost across reopen: %+v", got)
	}
}

func TestOpenSQLiteValidation(t *testing.T) {
	ctx := context.Background()
	if _, err := OpenSQLite(ctx, "", 5000); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("empty stateDir err = %v, want ErrInvalidArgument", err)
	}
	if _, err := OpenSQLite(ctx, t.TempDir(), -1); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("negative busyTimeout err = %v, want ErrInvalidArgument", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := OpenSQLite(canceled, t.TempDir(), 5000); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled ctx err = %v, want context.Canceled", err)
	}
}

func TestConcurrentAccessRace(t *testing.T) {
	for _, tc := range []struct {
		name  string
		build func(t *testing.T) StateStore
	}{
		{
			name: "MemoryStateStore",
			build: func(t *testing.T) StateStore {
				return NewMemoryStateStore()
			},
		},
		{
			name: "SQLiteStore",
			build: func(t *testing.T) StateStore {
				s, err := OpenSQLite(context.Background(), t.TempDir(), 5000)
				if err != nil {
					t.Fatalf("OpenSQLite failed: %v", err)
				}
				return s
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := tc.build(t)
			defer func() { _ = store.Close() }()

			ctx := context.Background()
			const workers = 8
			const iters = 20

			var wg sync.WaitGroup
			errCh := make(chan error, workers*iters)

			for w := range workers {
				wg.Add(1)
				go func(workerID int) {
					defer wg.Done()
					docPath := fmt.Sprintf("/concurrent/doc-%d.md", workerID%4)
					for i := range iters {
						noteID := fmt.Sprintf("note-w%d-%d", workerID%4, i%2)
						if err := store.Save(ctx, DocumentUIState{
							CanonicalPath:   docPath,
							LastContentHash: fmt.Sprintf("h-%d-%d", workerID, i),
							ActiveLens:      LensDataGrid,
							GridViews: map[string]GridViewConfig{
								"table#0": {
									Sort: []GridSortRule{{Column: "ColA", Direction: "asc"}},
								},
							},
							ScratchNotes: []ScratchNote{
								{NoteID: noteID, BlockAnchor: "p#0", NoteText: fmt.Sprintf("text %d", i)},
							},
						}); err != nil && !errors.Is(err, ErrConflict) {
							errCh <- fmt.Errorf("worker %d save %d: %w", workerID, i, err)
							return
						}

						if _, err := store.Get(ctx, docPath); err != nil {
							errCh <- fmt.Errorf("worker %d get %d: %w", workerID, i, err)
							return
						}

						if err := store.TouchRecent(ctx, RecentWorkspace{
							CanonicalPath: docPath,
							EntryKind:     "file",
						}); err != nil {
							errCh <- fmt.Errorf("worker %d touch %d: %w", workerID, i, err)
							return
						}

						if _, err := store.ListRecent(ctx, 5); err != nil {
							errCh <- fmt.Errorf("worker %d list %d: %w", workerID, i, err)
							return
						}
					}
				}(w)
			}

			wg.Wait()
			close(errCh)
			for err := range errCh {
				t.Error(err)
			}
		})
	}
}

func TestReconcileWithDocumentEC08(t *testing.T) {
	t.Run("NilState", func(t *testing.T) {
		cleaned, drifted := ReconcileWithDocument(nil, DocumentSchema{}, "abc")
		if cleaned != nil || drifted {
			t.Fatalf("ReconcileWithDocument(nil) = (%+v, %v), want (nil, false)", cleaned, drifted)
		}
	})

	t.Run("MatchingHashNoDrift", func(t *testing.T) {
		orig := &DocumentUIState{
			CanonicalPath:   "/doc.md",
			LastContentHash: "same-hash",
			ActiveLens:      LensDataGrid,
			KanbanHeadingLv: 2,
			GridViews: map[string]GridViewConfig{
				"table#0": {
					Sort: []GridSortRule{{Column: "MissingCol", Direction: "asc"}},
				},
			},
			ScratchNotes: []ScratchNote{{NoteID: "n1", NoteText: "keep"}},
		}

		cleaned, drifted := ReconcileWithDocument(orig, DocumentSchema{
			Tables: map[string][]string{"table#0": {"OtherCol"}},
		}, "same-hash")

		if drifted {
			t.Fatal("expected drifted = false when hash matches")
		}
		if !reflect.DeepEqual(cleaned.GridViews, orig.GridViews) {
			t.Fatalf("expected GridViews untouched when not drifted: got %+v, want %+v", cleaned.GridViews, orig.GridViews)
		}
		// Ensure returned clone does not share backing map.
		cleaned.GridViews["table#0"] = GridViewConfig{}
		if len(orig.GridViews["table#0"].Sort) != 1 {
			t.Fatal("mutating cleaned mutated original state")
		}
	})

	t.Run("DriftedPrunesMissingTablesAndColumnsWhilePreservingNotesAndLens", func(t *testing.T) {
		now := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
		orig := &DocumentUIState{
			CanonicalPath:   "/board.md",
			LastContentHash: "old-hash",
			ActiveLens:      LensKanban,
			SectionLenses: map[string]string{
				"heading:backlog#0": string(LensCards),
			},
			KanbanHeadingLv: 3,
			GridViews: map[string]GridViewConfig{
				"table#0": {
					Sort: []GridSortRule{
						{Column: "Status", Direction: "asc"},
						{Column: "RemovedSortCol", Direction: "desc"},
					},
					Filters: []GridFilterRule{
						{Column: "RemovedFilterCol", Op: "eq", Value: "x"},
						{Column: "Priority", Op: "eq", Value: "P0"},
					},
					HiddenColumns: []string{"RemovedHiddenCol", "Owner"},
				},
				"table#1": {
					Sort: []GridSortRule{{Column: "Col1", Direction: "asc"}},
				},
			},
			ScratchNotes: []ScratchNote{
				{NoteID: "n1", BlockAnchor: "heading:backlog#0", NoteText: "Important note", CreatedAt: now, UpdatedAt: now},
			},
			UpdatedAt: now,
		}

		schema := DocumentSchema{
			Tables: map[string][]string{
				"table#0": {"Task", "Status", "Priority", "Owner"},
				// table#1 was deleted from the document externally
			},
			HeadingLevels: []int{1, 2, 3},
		}

		cleaned, drifted := ReconcileWithDocument(orig, schema, "new-hash")
		if !drifted {
			t.Fatal("expected drifted = true")
		}
		if cleaned.LastContentHash != "new-hash" {
			t.Fatalf("LastContentHash = %q, want new-hash", cleaned.LastContentHash)
		}
		if cleaned.ActiveLens != LensKanban || cleaned.KanbanHeadingLv != 3 {
			t.Fatalf("lost preserved lens state: %+v", cleaned)
		}
		if cleaned.SectionLenses["heading:backlog#0"] != string(LensCards) {
			t.Fatalf("lost SectionLenses: %+v", cleaned.SectionLenses)
		}
		if len(cleaned.ScratchNotes) != 1 || cleaned.ScratchNotes[0].NoteText != "Important note" {
			t.Fatalf("lost ScratchNotes: %+v", cleaned.ScratchNotes)
		}
		if _, exists := cleaned.GridViews["table#1"]; exists {
			t.Fatal("expected deleted table#1 to be pruned from GridViews")
		}

		t0 := cleaned.GridViews["table#0"]
		wantT0 := GridViewConfig{
			Sort:          []GridSortRule{{Column: "Status", Direction: "asc"}},
			Filters:       []GridFilterRule{{Column: "Priority", Op: "eq", Value: "P0"}},
			HiddenColumns: []string{"Owner"},
		}
		if !reflect.DeepEqual(t0, wantT0) {
			t.Fatalf("reconciled table#0 = %+v, want %+v", t0, wantT0)
		}

		// Original input must remain unmodified.
		if orig.LastContentHash != "old-hash" || len(orig.GridViews) != 2 {
			t.Fatalf("original state was mutated: %+v", orig)
		}
	})
}

func TestJSONTags(t *testing.T) {
	now := time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC)
	state := DocumentUIState{
		CanonicalPath:   "/a.md",
		LastContentHash: "h",
		ActiveLens:      LensDocument,
		SectionLenses:   map[string]string{"s": "cards"},
		KanbanHeadingLv: 2,
		GridViews: map[string]GridViewConfig{
			"table#0": {
				Sort:          []GridSortRule{{Column: "A", Direction: "asc"}},
				Filters:       []GridFilterRule{{Column: "A", Op: "eq", Value: "1"}},
				HiddenColumns: []string{"B"},
			},
		},
		ScratchNotes: []ScratchNote{
			{NoteID: "1", BlockAnchor: "p#0", NoteText: "hi", CreatedAt: now, UpdatedAt: now},
		},
		UpdatedAt: now,
	}

	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("Marshal DocumentUIState: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("Unmarshal map: %v", err)
	}
	for _, key := range []string{
		"canonicalPath", "lastContentHash", "activeLens", "sectionLenses",
		"kanbanHeadingLv", "gridViews", "scratchNotes", "updatedAt",
	} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("missing expected JSON key %q in %s", key, string(raw))
		}
	}
}
