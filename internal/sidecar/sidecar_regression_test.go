package sidecar

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRegression_SQLiteConcurrentStress(t *testing.T) {
	ctx := context.Background()
	store, err := OpenSQLite(ctx, t.TempDir(), 5000)
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer store.Close()

	const workers = 6
	const iters = 20
	var wg sync.WaitGroup
	var errCount atomic.Int64

	for w := 0; w < workers; w++ {
		w := w
		wg.Add(1)
		go func() {
			defer wg.Done()
			docPath := fmt.Sprintf(`C:\docs\file-%d.md`, w)
			for i := 0; i < iters; i++ {
				if err := store.Save(ctx, DocumentUIState{
					CanonicalPath:   docPath,
					LastContentHash: fmt.Sprintf("hash-%d-%d", w, i),
					ActiveLens:      LensKanban,
					KanbanHeadingLv: 2,
					SectionLenses:   map[string]string{"sec": "datagrid"},
					GridViews: map[string]GridViewConfig{
						"table#0": {
							Sort: []GridSortRule{{Column: "ColA", Direction: "asc"}},
						},
					},
					ScratchNotes: []ScratchNote{
						{
							NoteID:      fmt.Sprintf("note-%d-%d", w, i%3),
							BlockAnchor: "h:1",
							NoteText:    "hello",
						},
					},
					UpdatedAt: time.Now().UTC(),
				}); err != nil {
					errCount.Add(1)
				}

				if _, err := store.Get(ctx, docPath); err != nil {
					errCount.Add(1)
				}

				if err := store.TouchRecent(ctx, RecentWorkspace{
					CanonicalPath: docPath,
					EntryKind:     "file",
					LastOpenedAt:  time.Now().UTC(),
				}); err != nil {
					errCount.Add(1)
				}

				if _, err := store.ListRecent(ctx, 10); err != nil {
					errCount.Add(1)
				}
			}
		}()
	}

	wg.Wait()
	if c := errCount.Load(); c != 0 {
		t.Fatalf("concurrent SQLiteStore stress encountered %d errors", c)
	}
}
