package fsatomic

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Watch monitors the parent directory of canonicalPath via fsnotify, debounces
// matching Write/Create/Remove/Rename events, suppresses self-writes matching
// lastSavedSHA256, and invokes onEvent on external modifications or deletions.
//
// Calling stop cleanly terminates the watcher goroutine and waits for exit;
// onEvent must not call stop synchronously.
func (s *OSAtomicStore) Watch(ctx context.Context, canonicalPath string, onEvent func(WatchEvent)) (stop func(), err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if onEvent == nil {
		return nil, errors.New("fsatomic: watch callback must not be nil")
	}

	canon, err := s.Canonicalize(canonicalPath)
	if err != nil {
		return nil, err
	}

	parentDir := filepath.Dir(canon)
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("fsatomic: create watcher: %w", err)
	}
	if err := w.Add(parentDir); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("fsatomic: watch dir %q: %w", parentDir, err)
	}

	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	debounce := s.watcherDebounce
	if debounce <= 0 {
		debounce = defaultWatcherDebounce
	}

	go func() {
		const opMask = fsnotify.Write | fsnotify.Create | fsnotify.Remove | fsnotify.Rename

		var timer *time.Timer
		var timerC <-chan time.Time

		defer func() {
			if timer != nil {
				timer.Stop()
			}
			_ = w.Close()
			close(doneCh)
		}()

		resetTimer := func() {
			if timer == nil {
				timer = time.NewTimer(debounce)
				timerC = timer.C
				return
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(debounce)
			timerC = timer.C
		}

		for {
			select {
			case <-ctx.Done():
				return
			case <-stopCh:
				return
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if ev.Op&opMask == 0 {
					continue
				}
				if !pathsEqual(ev.Name, canon) {
					continue
				}
				resetTimer()
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
			case <-timerC:
				timerC = nil
				s.handleDebounceFire(ctx, stopCh, canon, onEvent)
			}
		}
	}()

	var stopOnce sync.Once
	stop = func() {
		stopOnce.Do(func() {
			close(stopCh)
		})
		<-doneCh
	}
	return stop, nil
}

func (s *OSAtomicStore) handleDebounceFire(ctx context.Context, stopCh <-chan struct{}, canon string, onEvent func(WatchEvent)) {
	if isCancelled(ctx, stopCh) {
		return
	}

	key := normalizePathKey(canon)

	_, statErr := os.Stat(canon)
	if errors.Is(statErr, os.ErrNotExist) {
		s.mu.Lock()
		delete(s.lastSavedHashes, key)
		s.mu.Unlock()

		if !isCancelled(ctx, stopCh) {
			onEvent(WatchEvent{
				CanonicalPath: canon,
				Kind:          WatchDeleted,
				Timestamp:     time.Now(),
			})
		}
		return
	}

	data, readErr := readFileWithBriefLockRetry(ctx, stopCh, canon)
	if readErr != nil {
		if errors.Is(readErr, os.ErrNotExist) {
			s.mu.Lock()
			delete(s.lastSavedHashes, key)
			s.mu.Unlock()

			if !isCancelled(ctx, stopCh) {
				onEvent(WatchEvent{
					CanonicalPath: canon,
					Kind:          WatchDeleted,
					Timestamp:     time.Now(),
				})
			}
		}
		return
	}

	diskSHA256 := sha256Hex(data)

	s.mu.Lock()
	lastHash, ok := s.lastSavedHashes[key]
	if ok && diskSHA256 == lastHash {
		s.mu.Unlock()
		return
	}
	s.lastSavedHashes[key] = diskSHA256
	s.mu.Unlock()

	if !isCancelled(ctx, stopCh) {
		onEvent(WatchEvent{
			CanonicalPath: canon,
			Kind:          WatchModified,
			DiskSHA256:    diskSHA256,
			Timestamp:     time.Now(),
		})
	}
}

func readFileWithBriefLockRetry(ctx context.Context, stopCh <-chan struct{}, canon string) ([]byte, error) {
	const maxAttempts = 4
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if isCancelled(ctx, stopCh) {
			return nil, context.Canceled
		}
		data, err := os.ReadFile(canon)
		if err == nil {
			return data, nil
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		lastErr = err
		if attempt == maxAttempts-1 {
			break
		}
		t := time.NewTimer(15 * time.Millisecond)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil, ctx.Err()
		case <-stopCh:
			t.Stop()
			return nil, context.Canceled
		case <-t.C:
		}
	}
	return nil, lastErr
}

func isCancelled(ctx context.Context, stopCh <-chan struct{}) bool {
	if ctx != nil && ctx.Err() != nil {
		return true
	}
	select {
	case <-stopCh:
		return true
	default:
		return false
	}
}
