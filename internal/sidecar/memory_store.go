package sidecar

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

// MemoryStateStore is a thread-safe in-memory implementation of StateStore
// with full contract parity with SQLiteStore for fast unit tests.
type MemoryStateStore struct {
	mu         sync.RWMutex
	closed     bool
	states     map[string]*DocumentUIState
	noteOwners map[string]string // noteID -> canonicalPath
	recent     map[string]RecentWorkspace
}

// NewMemoryStateStore creates an empty in-memory StateStore.
func NewMemoryStateStore() *MemoryStateStore {
	return &MemoryStateStore{
		states:     make(map[string]*DocumentUIState),
		noteOwners: make(map[string]string),
		recent:     make(map[string]RecentWorkspace),
	}
}

// Get retrieves persisted UI state for canonicalPath, or (nil, nil) if none exists.
func (m *MemoryStateStore) Get(ctx context.Context, canonicalPath string) (*DocumentUIState, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if canonicalPath == "" {
		return nil, fmt.Errorf("%w: canonicalPath must not be empty", ErrInvalidArgument)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed {
		return nil, ErrStoreClosed
	}

	st, ok := m.states[canonicalPath]
	if !ok {
		return nil, nil
	}
	return cloneDocumentUIState(st), nil
}

// Save upserts a DocumentUIState and replaces its associated scratch notes atomically.
func (m *MemoryStateStore) Save(ctx context.Context, state DocumentUIState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	norm, err := normalizeAndValidateState(state, time.Now().UTC())
	if err != nil {
		return err
	}

	sort.Slice(norm.ScratchNotes, func(i, j int) bool {
		if !norm.ScratchNotes[i].CreatedAt.Equal(norm.ScratchNotes[j].CreatedAt) {
			return norm.ScratchNotes[i].CreatedAt.Before(norm.ScratchNotes[j].CreatedAt)
		}
		return norm.ScratchNotes[i].NoteID < norm.ScratchNotes[j].NoteID
	})

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrStoreClosed
	}

	// Check NoteID uniqueness against other documents before mutating.
	for _, note := range norm.ScratchNotes {
		if owner, exists := m.noteOwners[note.NoteID]; exists && owner != norm.CanonicalPath {
			return fmt.Errorf("%w: scratch note %q already exists on %q", ErrConflict, note.NoteID, owner)
		}
	}

	if prev, ok := m.states[norm.CanonicalPath]; ok {
		for _, oldNote := range prev.ScratchNotes {
			delete(m.noteOwners, oldNote.NoteID)
		}
	}

	for _, note := range norm.ScratchNotes {
		m.noteOwners[note.NoteID] = norm.CanonicalPath
	}

	m.states[norm.CanonicalPath] = cloneDocumentUIState(&norm)
	return nil
}

// Relocate moves UI state and scratch notes from oldCanonicalPath to newCanonicalPath.
// If oldCanonicalPath does not exist, Relocate is a no-op.
// If newCanonicalPath already exists, the destination state and its scratch notes are replaced.
func (m *MemoryStateStore) Relocate(ctx context.Context, oldCanonicalPath, newCanonicalPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if oldCanonicalPath == "" || newCanonicalPath == "" {
		return fmt.Errorf("%w: oldCanonicalPath and newCanonicalPath must not be empty", ErrInvalidArgument)
	}
	if oldCanonicalPath == newCanonicalPath {
		return nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrStoreClosed
	}

	src, ok := m.states[oldCanonicalPath]
	if !ok {
		return nil
	}

	// Cascade delete colliding destination notes if destination exists.
	if dst, exists := m.states[newCanonicalPath]; exists {
		for _, n := range dst.ScratchNotes {
			delete(m.noteOwners, n.NoteID)
		}
		delete(m.states, newCanonicalPath)
	}

	delete(m.states, oldCanonicalPath)
	moved := cloneDocumentUIState(src)
	moved.CanonicalPath = newCanonicalPath
	for _, n := range moved.ScratchNotes {
		m.noteOwners[n.NoteID] = newCanonicalPath
	}
	m.states[newCanonicalPath] = moved
	return nil
}

// ListRecent returns up to limit recent workspaces ordered most-recent first.
func (m *MemoryStateStore) ListRecent(ctx context.Context, limit int) ([]RecentWorkspace, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed {
		return nil, ErrStoreClosed
	}

	if limit <= 0 {
		return []RecentWorkspace{}, nil
	}

	out := make([]RecentWorkspace, 0, len(m.recent))
	for _, item := range m.recent {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].LastOpenedAt.Equal(out[j].LastOpenedAt) {
			return out[i].LastOpenedAt.After(out[j].LastOpenedAt)
		}
		return out[i].CanonicalPath < out[j].CanonicalPath
	})

	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// TouchRecent records or updates a recently opened file or folder workspace.
func (m *MemoryStateStore) TouchRecent(ctx context.Context, entry RecentWorkspace) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	norm, err := normalizeAndValidateRecent(entry, time.Now().UTC())
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrStoreClosed
	}

	m.recent[norm.CanonicalPath] = norm
	return nil
}

// Close marks the in-memory store as closed. Safe to call multiple times.
func (m *MemoryStateStore) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	return nil
}
