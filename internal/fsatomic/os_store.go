package fsatomic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const defaultWatcherDebounce = 150 * time.Millisecond

type pathLockEntry struct {
	mu   sync.Mutex
	refs int
}

// OSAtomicStore implements FileStore on top of the local OS filesystem using
// same-directory temp files, fsync, platform atomic replace, and a debounced
// parent-directory fsnotify watcher.
type OSAtomicStore struct {
	retryTimeout    time.Duration
	watcherDebounce time.Duration

	mu              sync.Mutex
	lastSavedHashes map[string]string
	pathLocks       map[string]*pathLockEntry
}

var _ FileStore = (*OSAtomicStore)(nil)

// NewOSAtomicStore constructs an OSAtomicStore with the given atomic replace retry
// timeout and external watcher debounce duration.
func NewOSAtomicStore(retryTimeout time.Duration, watcherDebounce time.Duration) *OSAtomicStore {
	if retryTimeout < 0 {
		retryTimeout = 0
	}
	if watcherDebounce <= 0 {
		watcherDebounce = defaultWatcherDebounce
	}
	return &OSAtomicStore{
		retryTimeout:    retryTimeout,
		watcherDebounce: watcherDebounce,
		lastSavedHashes: make(map[string]string),
		pathLocks:       make(map[string]*pathLockEntry),
	}
}

func (s *OSAtomicStore) Canonicalize(path string) (string, error) {
	return canonicalizeOS(path)
}

func (s *OSAtomicStore) RecordSavedHash(canonicalPath, sha256Hex string) {
	if strings.TrimSpace(canonicalPath) == "" {
		return
	}
	canon, err := s.Canonicalize(canonicalPath)
	if err != nil {
		canon = filepath.Clean(canonicalPath)
	}
	key := normalizePathKey(canon)

	s.mu.Lock()
	if sha256Hex == "" {
		delete(s.lastSavedHashes, key)
	} else {
		s.lastSavedHashes[key] = sha256Hex
	}
	s.mu.Unlock()
}

func (s *OSAtomicStore) Read(ctx context.Context, canonicalPath string) ([]byte, WriteReceipt, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, WriteReceipt{}, err
		}
	}

	canon, err := s.Canonicalize(canonicalPath)
	if err != nil {
		return nil, WriteReceipt{}, err
	}

	f, err := os.Open(canon)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, WriteReceipt{}, fmt.Errorf("%w: %v", ErrNotFound, err)
		}
		return nil, WriteReceipt{}, fmt.Errorf("fsatomic: open %q: %w", canon, err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, WriteReceipt{}, fmt.Errorf("fsatomic: stat %q: %w", canon, err)
	}
	if info.IsDir() {
		return nil, WriteReceipt{}, fmt.Errorf("fsatomic: %q is a directory", canon)
	}

	data, err := io.ReadAll(f)
	if err != nil {
		return nil, WriteReceipt{}, fmt.Errorf("fsatomic: read %q: %w", canon, err)
	}

	return data, WriteReceipt{
		CanonicalPath: canon,
		SHA256:        sha256Hex(data),
		Size:          info.Size(),
		ModTime:       info.ModTime(),
	}, nil
}

func (s *OSAtomicStore) WriteAtomic(ctx context.Context, canonicalPath string, data []byte) (WriteReceipt, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return WriteReceipt{}, err
	}

	canon, err := s.Canonicalize(canonicalPath)
	if err != nil {
		return WriteReceipt{}, err
	}
	key := normalizePathKey(canon)

	unlockPath := s.acquirePathLock(key)
	defer unlockPath()

	if err := ctx.Err(); err != nil {
		return WriteReceipt{}, err
	}

	mode := os.FileMode(0644)
	if info, statErr := os.Stat(canon); statErr == nil {
		if info.IsDir() {
			return WriteReceipt{}, fmt.Errorf("fsatomic: target %q is a directory", canon)
		}
		if perm := info.Mode().Perm(); perm != 0 {
			mode = perm
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return WriteReceipt{}, fmt.Errorf("fsatomic: stat target %q: %w", canon, statErr)
	}

	parentDir := filepath.Dir(canon)
	tmp, err := os.CreateTemp(parentDir, ".mdui-tmp-*")
	if err != nil {
		return WriteReceipt{}, fmt.Errorf("fsatomic: create temp in %q: %w", parentDir, err)
	}
	tmpName := tmp.Name()
	closed := false
	committed := false
	defer func() {
		if !closed {
			_ = tmp.Close()
		}
		if !committed {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(mode); err != nil {
		return WriteReceipt{}, fmt.Errorf("fsatomic: chmod temp %q: %w", tmpName, err)
	}

	if err := writeAll(tmp, data); err != nil {
		return WriteReceipt{}, fmt.Errorf("fsatomic: write temp %q: %w", tmpName, err)
	}

	if err := tmp.Sync(); err != nil {
		return WriteReceipt{}, fmt.Errorf("fsatomic: sync temp %q: %w", tmpName, err)
	}

	if err := tmp.Close(); err != nil {
		closed = true
		return WriteReceipt{}, fmt.Errorf("fsatomic: close temp %q: %w", tmpName, err)
	}
	closed = true

	newSHA256 := sha256Hex(data)

	// Record newSHA256 BEFORE replaceFile so an immediate async fsnotify event
	// cannot race ahead as a false-positive external modification.
	s.mu.Lock()
	prevHash, hadPrev := s.lastSavedHashes[key]
	s.lastSavedHashes[key] = newSHA256
	s.mu.Unlock()

	if err := replaceFile(ctx, tmpName, canon, s.retryTimeout); err != nil {
		s.mu.Lock()
		if cur, ok := s.lastSavedHashes[key]; ok && cur == newSHA256 {
			if hadPrev {
				s.lastSavedHashes[key] = prevHash
			} else {
				delete(s.lastSavedHashes, key)
			}
		}
		s.mu.Unlock()
		return WriteReceipt{}, err
	}
	committed = true

	info, err := os.Stat(canon)
	if err != nil {
		return WriteReceipt{
			CanonicalPath: canon,
			SHA256:        newSHA256,
			Size:          int64(len(data)),
			ModTime:       time.Now(),
		}, nil
	}

	return WriteReceipt{
		CanonicalPath: canon,
		SHA256:        newSHA256,
		Size:          info.Size(),
		ModTime:       info.ModTime(),
	}, nil
}

func (s *OSAtomicStore) acquirePathLock(key string) func() {
	s.mu.Lock()
	entry, ok := s.pathLocks[key]
	if !ok {
		entry = &pathLockEntry{}
		s.pathLocks[key] = entry
	}
	entry.refs++
	s.mu.Unlock()

	entry.mu.Lock()

	return func() {
		entry.mu.Unlock()
		s.mu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(s.pathLocks, key)
		}
		s.mu.Unlock()
	}
}

func writeAll(w io.Writer, data []byte) error {
	for written := 0; written < len(data); {
		n, err := w.Write(data[written:])
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		written += n
	}
	return nil
}
