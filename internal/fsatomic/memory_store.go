package fsatomic

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type memFile struct {
	canonicalPath string
	data          []byte
	sha256        string
	modTime       time.Time
}

type memWatcher struct {
	id      uint64
	canon   string
	onEvent func(WatchEvent)
}

// MemoryAtomicStore is an in-memory FileStore adapter for deterministic unit
// and concurrency tests, supporting simulated Windows lock retries and external
// write/delete/rename watcher events.
type MemoryAtomicStore struct {
	mu              sync.Mutex
	files           map[string]*memFile
	lastSavedHashes map[string]string
	lockFailures    map[string]int
	writeAttempts   map[string]int
	watchers        map[string]map[uint64]*memWatcher
	nextWatcherID   uint64

	retryTimeout  time.Duration
	retryInterval time.Duration
}

var _ FileStore = (*MemoryAtomicStore)(nil)

// NewMemoryAtomicStore creates a MemoryAtomicStore with default retry settings
// (800ms timeout, 5ms retry interval).
func NewMemoryAtomicStore() *MemoryAtomicStore {
	return &MemoryAtomicStore{
		files:           make(map[string]*memFile),
		lastSavedHashes: make(map[string]string),
		lockFailures:    make(map[string]int),
		writeAttempts:   make(map[string]int),
		watchers:        make(map[string]map[uint64]*memWatcher),
		retryTimeout:    800 * time.Millisecond,
		retryInterval:   5 * time.Millisecond,
	}
}

// SetRetryPolicy configures the retry timeout and per-attempt wait interval used
// when simulated lock failures occur during WriteAtomic.
func (m *MemoryAtomicStore) SetRetryPolicy(retryTimeout, retryInterval time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if retryTimeout < 0 {
		retryTimeout = 0
	}
	if retryInterval <= 0 {
		retryInterval = time.Millisecond
	}
	m.retryTimeout = retryTimeout
	m.retryInterval = retryInterval
}

// InjectLockFailures configures WriteAtomic on path to experience count simulated
// lock failures before succeeding. Passing a large count exceeding the retry
// budget causes WriteAtomic to fail with ErrFileLocked.
func (m *MemoryAtomicStore) InjectLockFailures(path string, count int) {
	canon := m.mustCanonical(path)
	key := normalizePathKey(canon)

	m.mu.Lock()
	defer m.mu.Unlock()
	if count <= 0 {
		delete(m.lockFailures, key)
	} else {
		m.lockFailures[key] = count
	}
	delete(m.writeAttempts, key)
}

// WriteAttempts returns the number of WriteAtomic attempts (including retries)
// recorded for path since the last InjectLockFailures or reset.
func (m *MemoryAtomicStore) WriteAttempts(path string) int {
	canon := m.mustCanonical(path)
	key := normalizePathKey(canon)

	m.mu.Lock()
	defer m.mu.Unlock()
	return m.writeAttempts[key]
}

// SeedFile populates a file in memory without emitting watcher events.
func (m *MemoryAtomicStore) SeedFile(path string, data []byte) WriteReceipt {
	canon := m.mustCanonical(path)
	key := normalizePathKey(canon)

	cp := append([]byte(nil), data...)
	hash := sha256Hex(cp)
	now := time.Now()

	m.mu.Lock()
	m.files[key] = &memFile{
		canonicalPath: canon,
		data:          cp,
		sha256:        hash,
		modTime:       now,
	}
	m.lastSavedHashes[key] = hash
	m.mu.Unlock()

	return WriteReceipt{
		CanonicalPath: canon,
		SHA256:        hash,
		Size:          int64(len(cp)),
		ModTime:       now,
	}
}

// SimulateExternalWrite overwrites path as an external tool would and notifies
// active watchers unless the resulting SHA-256 matches lastSavedHashes.
func (m *MemoryAtomicStore) SimulateExternalWrite(path string, data []byte) {
	canon := m.mustCanonical(path)
	key := normalizePathKey(canon)

	cp := append([]byte(nil), data...)
	hash := sha256Hex(cp)
	now := time.Now()

	m.mu.Lock()
	m.files[key] = &memFile{
		canonicalPath: canon,
		data:          cp,
		sha256:        hash,
		modTime:       now,
	}
	lastHash, hasLast := m.lastSavedHashes[key]
	if hasLast && lastHash == hash {
		m.mu.Unlock()
		return
	}
	m.lastSavedHashes[key] = hash
	cbs := m.snapshotWatchersLocked(key)
	m.mu.Unlock()

	ev := WatchEvent{
		CanonicalPath: canon,
		Kind:          WatchModified,
		DiskSHA256:    hash,
		Timestamp:     now,
	}
	for _, cb := range cbs {
		cb(ev)
	}
}

// SimulateExternalDelete deletes path as an external tool would and notifies
// active watchers with WatchDeleted.
func (m *MemoryAtomicStore) SimulateExternalDelete(path string) {
	canon := m.mustCanonical(path)
	key := normalizePathKey(canon)
	now := time.Now()

	m.mu.Lock()
	delete(m.files, key)
	delete(m.lastSavedHashes, key)
	cbs := m.snapshotWatchersLocked(key)
	m.mu.Unlock()

	ev := WatchEvent{
		CanonicalPath: canon,
		Kind:          WatchDeleted,
		Timestamp:     now,
	}
	for _, cb := range cbs {
		cb(ev)
	}
}

// SimulateExternalRename moves oldPath to newPath as an external tool would and
// notifies active watchers on oldPath with WatchRenamed and watchers on newPath
// with WatchModified (if content hash changed).
func (m *MemoryAtomicStore) SimulateExternalRename(oldPath, newPath string) {
	oldCanon := m.mustCanonical(oldPath)
	newCanon := m.mustCanonical(newPath)
	oldKey := normalizePathKey(oldCanon)
	newKey := normalizePathKey(newCanon)
	now := time.Now()

	m.mu.Lock()
	f, exists := m.files[oldKey]
	var movedData []byte
	var movedHash string
	if exists {
		movedData = append([]byte(nil), f.data...)
		movedHash = f.sha256
		delete(m.files, oldKey)
		m.files[newKey] = &memFile{
			canonicalPath: newCanon,
			data:          movedData,
			sha256:        movedHash,
			modTime:       now,
		}
	}
	delete(m.lastSavedHashes, oldKey)
	oldCbs := m.snapshotWatchersLocked(oldKey)

	var newCbs []func(WatchEvent)
	if exists {
		if lastNew, ok := m.lastSavedHashes[newKey]; !ok || lastNew != movedHash {
			m.lastSavedHashes[newKey] = movedHash
			newCbs = m.snapshotWatchersLocked(newKey)
		}
	}
	m.mu.Unlock()

	oldEv := WatchEvent{
		CanonicalPath: oldCanon,
		Kind:          WatchRenamed,
		Timestamp:     now,
	}
	for _, cb := range oldCbs {
		cb(oldEv)
	}

	if len(newCbs) > 0 {
		newEv := WatchEvent{
			CanonicalPath: newCanon,
			Kind:          WatchModified,
			DiskSHA256:    movedHash,
			Timestamp:     now,
		}
		for _, cb := range newCbs {
			cb(newEv)
		}
	}
}

func (m *MemoryAtomicStore) Canonicalize(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("fsatomic: empty path")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("fsatomic: abs path: %w", err)
	}
	return normalizeNonExistentPath(abs), nil
}

func (m *MemoryAtomicStore) RecordSavedHash(canonicalPath, sha256Hex string) {
	if strings.TrimSpace(canonicalPath) == "" {
		return
	}
	canon := m.mustCanonical(canonicalPath)
	key := normalizePathKey(canon)

	m.mu.Lock()
	if sha256Hex == "" {
		delete(m.lastSavedHashes, key)
	} else {
		m.lastSavedHashes[key] = sha256Hex
	}
	m.mu.Unlock()
}

func (m *MemoryAtomicStore) Read(ctx context.Context, canonicalPath string) ([]byte, WriteReceipt, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, WriteReceipt{}, err
		}
	}
	canon, err := m.Canonicalize(canonicalPath)
	if err != nil {
		return nil, WriteReceipt{}, err
	}
	key := normalizePathKey(canon)

	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.files[key]
	if !ok {
		return nil, WriteReceipt{}, fmt.Errorf("%w: %s", ErrNotFound, canon)
	}

	cp := append([]byte(nil), f.data...)
	return cp, WriteReceipt{
		CanonicalPath: f.canonicalPath,
		SHA256:        f.sha256,
		Size:          int64(len(cp)),
		ModTime:       f.modTime,
	}, nil
}

func (m *MemoryAtomicStore) WriteAtomic(ctx context.Context, canonicalPath string, data []byte) (WriteReceipt, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return WriteReceipt{}, err
	}

	canon, err := m.Canonicalize(canonicalPath)
	if err != nil {
		return WriteReceipt{}, err
	}
	key := normalizePathKey(canon)

	m.mu.Lock()
	retryTimeout := m.retryTimeout
	retryInterval := m.retryInterval
	m.mu.Unlock()

	var deadline time.Time
	if retryTimeout > 0 {
		deadline = time.Now().Add(retryTimeout)
	}

	for {
		if err := ctx.Err(); err != nil {
			return WriteReceipt{}, err
		}

		m.mu.Lock()
		m.writeAttempts[key]++
		remainingFailures := m.lockFailures[key]
		if remainingFailures > 0 {
			m.lockFailures[key] = remainingFailures - 1
			m.mu.Unlock()

			if retryTimeout <= 0 || time.Until(deadline) <= 0 {
				return WriteReceipt{}, fmt.Errorf("%w: simulated lock failure on %s", ErrFileLocked, canon)
			}

			wait := retryInterval
			if rem := time.Until(deadline); wait > rem {
				wait = rem
			}
			t := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				t.Stop()
				return WriteReceipt{}, ctx.Err()
			case <-t.C:
			}
			continue
		}

		cp := append([]byte(nil), data...)
		hash := sha256Hex(cp)
		now := time.Now()
		m.files[key] = &memFile{
			canonicalPath: canon,
			data:          cp,
			sha256:        hash,
			modTime:       now,
		}
		m.lastSavedHashes[key] = hash
		m.mu.Unlock()

		return WriteReceipt{
			CanonicalPath: canon,
			SHA256:        hash,
			Size:          int64(len(cp)),
			ModTime:       now,
		}, nil
	}
}

func (m *MemoryAtomicStore) Watch(ctx context.Context, canonicalPath string, onEvent func(WatchEvent)) (stop func(), err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if onEvent == nil {
		return nil, errors.New("fsatomic: watch callback must not be nil")
	}

	canon, err := m.Canonicalize(canonicalPath)
	if err != nil {
		return nil, err
	}
	key := normalizePathKey(canon)

	m.mu.Lock()
	m.nextWatcherID++
	id := m.nextWatcherID
	if m.watchers[key] == nil {
		m.watchers[key] = make(map[uint64]*memWatcher)
	}
	m.watchers[key][id] = &memWatcher{
		id:      id,
		canon:   canon,
		onEvent: onEvent,
	}
	m.mu.Unlock()

	removeWatcher := func() {
		m.mu.Lock()
		if subs, ok := m.watchers[key]; ok {
			delete(subs, id)
			if len(subs) == 0 {
				delete(m.watchers, key)
			}
		}
		m.mu.Unlock()
	}

	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	if ctx.Done() != nil {
		go func() {
			defer close(doneCh)
			select {
			case <-ctx.Done():
				removeWatcher()
			case <-stopCh:
			}
		}()
	} else {
		close(doneCh)
	}

	var stopOnce sync.Once
	stop = func() {
		stopOnce.Do(func() {
			close(stopCh)
			removeWatcher()
		})
		<-doneCh
	}

	return stop, nil
}

func (m *MemoryAtomicStore) snapshotWatchersLocked(key string) []func(WatchEvent) {
	subs := m.watchers[key]
	if len(subs) == 0 {
		return nil
	}
	out := make([]func(WatchEvent), 0, len(subs))
	for _, w := range subs {
		out = append(out, w.onEvent)
	}
	return out
}

func (m *MemoryAtomicStore) mustCanonical(path string) string {
	canon, err := m.Canonicalize(path)
	if err != nil {
		return normalizeNonExistentPath(path)
	}
	return canon
}
