package session

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/antigravity/mdui/internal/fsatomic"
)

// ErrDirtySessionActive indicates an open file cannot be deleted while it has unsaved changes.
var ErrDirtySessionActive = errors.New("session: cannot delete file with unsaved changes")

// CloseWindowSubscribers detaches windowID from every open session it is subscribed to.
// Sessions with remaining subscribers emit "session:subscribers" with the updated SubscriberCount;
// sessions whose last subscriber disconnected are closed and evicted cleanly.
func (m *DocumentSessionManager) CloseWindowSubscribers(ctx context.Context, windowID string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if windowID == "" {
		return nil
	}

	type cleanupTarget struct {
		autoSaver *autoSaver
		stopWatch func()
		cancel    context.CancelFunc
	}

	var (
		updatedEvents []SessionEvent
		targets       []cleanupTarget
	)

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}

	for _, s := range m.byID {
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			continue
		}
		if _, subscribed := s.subscribers[windowID]; !subscribed {
			s.mu.Unlock()
			continue
		}

		delete(s.subscribers, windowID)
		remaining := len(s.subscribers)
		if remaining > 0 {
			dto := s.toViewDTO()
			updatedEvents = append(updatedEvents, SessionEvent{
				EventName: "session:subscribers",
				SessionID: s.id,
				Revision:  dto.Revision,
				Payload:   dto,
			})
			s.mu.Unlock()
			continue
		}

		s.closed = true
		s.autoSaver.Cancel()
		targets = append(targets, cleanupTarget{
			autoSaver: s.autoSaver,
			stopWatch: s.stopWatch,
			cancel:    s.sessionCancel,
		})
		s.stopWatch = nil
		delete(m.byID, s.id)
		delete(m.byPath, s.pathKey)
		s.mu.Unlock()
	}
	m.mu.Unlock()

	for _, t := range targets {
		if t.cancel != nil {
			t.cancel()
		}
		if t.autoSaver != nil {
			t.autoSaver.Stop()
		}
		if t.stopWatch != nil {
			t.stopWatch()
		}
	}

	for _, ev := range updatedEvents {
		m.emit("session:subscribers", ev)
	}

	return nil
}

// RelocateOpenSession coordinates renaming an open file without triggering fsnotify
// session:orphaned races, preserving in-RAM edits and dirty state, updating canonical
// path indexing, and emitting "session:updated" to all subscribed windows.
func (m *DocumentSessionManager) RelocateOpenSession(
	ctx context.Context,
	oldPath string,
	renameFn func() (string, error),
) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if renameFn == nil {
		return "", errors.New("session: renameFn must not be nil")
	}

	oldCanon, err := m.canonicalizeForLookup(oldPath)
	if err != nil {
		return renameFn()
	}
	oldKey := normalizeSessionPathKey(oldCanon)

	s, ok, err := m.lookupSessionByPathWaitingOpen(ctx, oldKey)
	if err != nil {
		return "", err
	}
	if !ok || s == nil {
		return renameFn()
	}

	var (
		prevCanon string
		prevKey   string
	)
	for {
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return renameFn()
		}
		oldStopWatch := s.stopWatch
		s.stopWatch = nil
		s.mu.Unlock()

		// Stop watcher outside s.emitMu and s.mu to avoid AB-BA deadlock with handleWatchEvent.
		if oldStopWatch != nil {
			oldStopWatch()
		}

		s.emitMu.Lock()
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			s.emitMu.Unlock()
			return renameFn()
		}
		if s.stopWatch != nil {
			// Another goroutine attached a watcher before we acquired emitMu; loop without holding emitMu.
			s.mu.Unlock()
			s.emitMu.Unlock()
			continue
		}
		prevCanon = s.canonicalPath
		prevKey = s.pathKey
		s.mu.Unlock()
		break
	}

	newPath, renameErr := renameFn()
	if renameErr != nil {
		var staleWatch func()
		if m.files != nil {
			if reWatch, wErr := m.files.Watch(s.sessionCtx, prevCanon, func(ev fsatomic.WatchEvent) {
				m.handleWatchEvent(s, ev)
			}); wErr == nil {
				s.mu.Lock()
				if !s.closed {
					s.stopWatch = reWatch
				} else {
					staleWatch = reWatch
				}
				s.mu.Unlock()
			}
		}
		s.emitMu.Unlock()
		if staleWatch != nil {
			staleWatch()
		}
		return "", renameErr
	}

	newCanon := newPath
	if m.files != nil {
		if c, cErr := m.files.Canonicalize(newPath); cErr == nil && c != "" {
			newCanon = c
		}
	}
	newKey := normalizeSessionPathKey(newCanon)

	var newStopWatch func()
	if m.files != nil {
		if w, wErr := m.files.Watch(s.sessionCtx, newCanon, func(ev fsatomic.WatchEvent) {
			m.handleWatchEvent(s, ev)
		}); wErr == nil {
			newStopWatch = w
		}
	}

	m.mu.Lock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		m.mu.Unlock()
		s.emitMu.Unlock()
		if newStopWatch != nil {
			newStopWatch()
		}
		return newCanon, nil
	}

	if existing, exists := m.byPath[prevKey]; exists && existing == s {
		delete(m.byPath, prevKey)
	}
	s.canonicalPath = newCanon
	s.pathKey = newKey
	s.uiState.CanonicalPath = newCanon
	s.stopWatch = newStopWatch
	m.byPath[newKey] = s

	if m.files != nil && !s.dirty {
		m.files.RecordSavedHash(newCanon, s.lastSavedSHA256)
	}

	dto := s.toViewDTO()
	ev := SessionEvent{
		EventName: "session:updated",
		SessionID: s.id,
		Revision:  dto.Revision,
		Payload:   dto,
	}
	s.mu.Unlock()
	m.mu.Unlock()
	s.emitMu.Unlock()

	if m.store != nil && prevCanon != newCanon {
		_ = m.store.Relocate(ctx, prevCanon, newCanon)
	}

	m.emit("session:updated", ev)
	return newCanon, nil
}

// CloseOpenSessionForDelete coordinates deleting a file that may be open in RAM.
// Dirty open sessions block deletion with ErrDirtySessionActive; clean open sessions
// stop watching and evict before calling deleteFn(), then emit "session:closed".
func (m *DocumentSessionManager) CloseOpenSessionForDelete(
	ctx context.Context,
	path string,
	deleteFn func() error,
) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if deleteFn == nil {
		return errors.New("session: deleteFn must not be nil")
	}

	targetCanon, err := m.canonicalizeForLookup(path)
	if err != nil {
		return deleteFn()
	}
	targetKey := normalizeSessionPathKey(targetCanon)

	s, ok, err := m.lookupSessionByPathWaitingOpen(ctx, targetKey)
	if err != nil {
		return err
	}
	if !ok || s == nil {
		return deleteFn()
	}

	s.emitMu.Lock()

	m.mu.Lock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		m.mu.Unlock()
		s.emitMu.Unlock()
		return deleteFn()
	}
	if s.dirty {
		s.mu.Unlock()
		m.mu.Unlock()
		s.emitMu.Unlock()
		return ErrDirtySessionActive
	}

	s.closed = true
	s.autoSaver.Cancel()
	autoSaver := s.autoSaver
	stopWatch := s.stopWatch
	s.stopWatch = nil
	sessCancel := s.sessionCancel
	dto := s.toViewDTO()

	delete(m.byID, s.id)
	delete(m.byPath, s.pathKey)

	s.mu.Unlock()
	m.mu.Unlock()
	s.emitMu.Unlock()

	if sessCancel != nil {
		sessCancel()
	}
	if autoSaver != nil {
		autoSaver.Stop()
	}
	if stopWatch != nil {
		stopWatch()
	}

	if err := deleteFn(); err != nil {
		return err
	}

	m.emit("session:closed", SessionEvent{
		EventName: "session:closed",
		SessionID: dto.SessionID,
		Revision:  dto.Revision,
		Payload:   dto,
	})
	return nil
}

func (m *DocumentSessionManager) canonicalizeForLookup(path string) (string, error) {
	if m.files != nil {
		if canon, err := m.files.Canonicalize(path); err == nil && canon != "" {
			return canon, nil
		}
	}
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs), nil
	}
	return filepath.Clean(path), nil
}

func (m *DocumentSessionManager) lookupSessionByPathWaitingOpen(ctx context.Context, pathKey string) (*docSession, bool, error) {
	for {
		m.mu.Lock()
		if m.closed {
			m.mu.Unlock()
			return nil, false, ErrManagerClosed
		}
		if waitCh, busy := m.opening[pathKey]; busy {
			m.mu.Unlock()
			select {
			case <-waitCh:
				continue
			case <-ctx.Done():
				return nil, false, ctx.Err()
			}
		}
		s, ok := m.byPath[pathKey]
		m.mu.Unlock()
		return s, ok, nil
	}
}
