package session

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/antigravity/mdui/internal/config"
	"github.com/antigravity/mdui/internal/fsatomic"
	"github.com/antigravity/mdui/internal/mdpatch"
	"github.com/antigravity/mdui/internal/mdscan"
	"github.com/antigravity/mdui/internal/sidecar"
)

const utf8BOMString = "\xEF\xBB\xBF"

var utf8BOMBytes = []byte{0xEF, 0xBB, 0xBF}

type docSession struct {
	emitMu sync.Mutex
	mu     sync.Mutex

	id              string
	canonicalPath   string
	pathKey         string
	revision        uint64
	currentBytes    []byte
	lastSavedSHA256 string
	dirty           bool
	orphaned        bool
	isLargeFile     bool
	doc             *mdscan.ParsedDocument
	uiState         sidecar.DocumentUIState
	uiPersisted     bool

	conflict      *ConflictState
	externalBytes []byte

	subscribers     map[string]struct{}
	workspaceRoots  []string
	autoSaveEnabled bool
	autoSaver       *autoSaver
	history         historyStack

	sessionCtx    context.Context
	sessionCancel context.CancelFunc
	stopWatch     func()
	closed        bool
}

// DocumentSessionManager is the thread-safe Go coordinator for open Markdown sessions.
type DocumentSessionManager struct {
	mu              sync.RWMutex
	byID            map[string]*docSession
	byPath          map[string]*docSession
	opening         map[string]chan struct{}
	closed          bool
	files           fsatomic.FileStore
	store           sidecar.StateStore
	broadcaster     EventBroadcaster
	defaultAutoSave bool
	autoSaveWait    time.Duration
	maxRichBytes    int64
}

var _ Manager = (*DocumentSessionManager)(nil)

// NewManager constructs a DocumentSessionManager wired to the given config, file store,
// sidecar state store, and event broadcaster.
func NewManager(cfg *config.Config, files fsatomic.FileStore, store sidecar.StateStore, broadcaster EventBroadcaster) *DocumentSessionManager {
	autoSaveEnabled := config.DefaultAutosaveEnabled
	autoSaveDebounce := time.Duration(config.DefaultAutosaveDebounceMs) * time.Millisecond
	maxRichBytes := config.DefaultMaxRichFileBytes

	if cfg != nil {
		autoSaveEnabled = cfg.AutosaveEnabled
		if cfg.AutosaveDebounce > 0 {
			autoSaveDebounce = cfg.AutosaveDebounce
		}
		if cfg.MaxRichFileBytes > 0 {
			maxRichBytes = cfg.MaxRichFileBytes
		}
	}

	return &DocumentSessionManager{
		byID:            make(map[string]*docSession),
		byPath:          make(map[string]*docSession),
		opening:         make(map[string]chan struct{}),
		files:           files,
		store:           store,
		broadcaster:     broadcaster,
		defaultAutoSave: autoSaveEnabled,
		autoSaveWait:    autoSaveDebounce,
		maxRichBytes:    maxRichBytes,
	}
}

// Open opens path for subscriberWindowID, reusing an existing in-RAM session if the
// canonical path is already open.
func (m *DocumentSessionManager) Open(ctx context.Context, path string, subscriberWindowID string) (*SessionViewDTO, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if m.files == nil {
		return nil, errors.New("session: file store is nil")
	}

	canon, err := m.files.Canonicalize(path)
	if err != nil {
		return nil, err
	}
	pathKey := normalizeSessionPathKey(canon)

	var inflightCh chan struct{}
	for {
		m.mu.Lock()
		if m.closed {
			m.mu.Unlock()
			return nil, ErrManagerClosed
		}
		if existing, ok := m.byPath[pathKey]; ok {
			existing.mu.Lock()
			if !existing.closed {
				_, alreadySubscribed := existing.subscribers[subscriberWindowID]
				existing.subscribers[subscriberWindowID] = struct{}{}
				dto := existing.toViewDTO()
				canonExisting := existing.canonicalPath
				ev := SessionEvent{
					EventName: "session:subscribers",
					SessionID: existing.id,
					Revision:  dto.Revision,
					Payload:   dto,
				}
				existing.mu.Unlock()
				m.mu.Unlock()

				if m.store != nil {
					_ = m.store.TouchRecent(ctx, sidecar.RecentWorkspace{
						CanonicalPath: canonExisting,
						EntryKind:     "file",
						LastOpenedAt:  time.Now().UTC(),
					})
				}
				if !alreadySubscribed {
					m.emit("session:subscribers", ev)
				}
				return dto, nil
			}
			existing.mu.Unlock()
		}

		if waitCh, busy := m.opening[pathKey]; busy {
			m.mu.Unlock()
			select {
			case <-waitCh:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		inflightCh = make(chan struct{})
		m.opening[pathKey] = inflightCh
		m.mu.Unlock()
		break
	}

	releaseInflight := func() {
		m.mu.Lock()
		delete(m.opening, pathKey)
		close(inflightCh)
		m.mu.Unlock()
	}

	rawBytes, receipt, err := m.files.Read(ctx, canon)
	if err != nil {
		releaseInflight()
		return nil, err
	}
	if receipt.CanonicalPath != "" {
		canon = receipt.CanonicalPath
	}

	doc, err := mdscan.Scan(rawBytes, nil)
	if err != nil {
		releaseInflight()
		return nil, fmt.Errorf("session: scan %q: %w", canon, err)
	}

	contentHash := receipt.SHA256
	if contentHash == "" {
		contentHash = sha256Hex(rawBytes)
	}
	m.files.RecordSavedHash(canon, contentHash)

	isLarge := int64(len(rawBytes)) > m.maxRichBytes
	uiState, uiPersisted, err := m.loadAndReconcileUIState(ctx, canon, doc, contentHash, isLarge)
	if err != nil {
		releaseInflight()
		return nil, err
	}

	if m.store != nil {
		if err := m.store.TouchRecent(ctx, sidecar.RecentWorkspace{
			CanonicalPath: canon,
			EntryKind:     "file",
			LastOpenedAt:  time.Now().UTC(),
		}); err != nil {
			releaseInflight()
			return nil, err
		}
	}

	sessCtx, sessCancel := context.WithCancel(context.Background())
	s := &docSession{
		id:              newSessionID(),
		canonicalPath:   canon,
		pathKey:         normalizeSessionPathKey(canon),
		revision:        1,
		currentBytes:    copyBytes(rawBytes),
		lastSavedSHA256: contentHash,
		dirty:           false,
		orphaned:        false,
		isLargeFile:     isLarge,
		doc:             doc,
		uiState:         uiState,
		uiPersisted:     uiPersisted,
		subscribers:     map[string]struct{}{subscriberWindowID: {}},
		autoSaveEnabled: m.defaultAutoSave,
		sessionCtx:      sessCtx,
		sessionCancel:   sessCancel,
	}
	s.autoSaver = newAutoSaver(m.autoSaveWait, func() {
		m.runAutoSave(s)
	})

	stopWatch, err := m.files.Watch(s.sessionCtx, canon, func(ev fsatomic.WatchEvent) {
		m.handleWatchEvent(s, ev)
	})
	if err != nil {
		sessCancel()
		s.autoSaver.Stop()
		releaseInflight()
		return nil, fmt.Errorf("session: watch %q: %w", canon, err)
	}

	m.mu.Lock()
	delete(m.opening, pathKey)
	close(inflightCh)

	if m.closed {
		m.mu.Unlock()
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		sessCancel()
		s.autoSaver.Stop()
		stopWatch()
		return nil, ErrManagerClosed
	}

	s.mu.Lock()
	s.stopWatch = stopWatch
	dto := s.toViewDTO()
	s.mu.Unlock()

	m.byID[s.id] = s
	m.byPath[s.pathKey] = s
	m.mu.Unlock()

	return dto, nil
}

// ApplyMutation applies a surgical mdpatch.MutationOp against the session if baseRev matches
// and no external conflict is active.
func (m *DocumentSessionManager) ApplyMutation(ctx context.Context, sessionID string, baseRev uint64, op mdpatch.MutationOp) (*SessionViewDTO, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s, ok := m.lookupSession(sessionID)
	if !ok {
		return nil, ErrSessionNotFound
	}

	s.emitMu.Lock()
	defer s.emitMu.Unlock()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, ErrSessionNotFound
	}
	if s.hasActiveConflictLocked() {
		s.mu.Unlock()
		return nil, ErrConflictActive
	}
	if baseRev != s.revision {
		s.mu.Unlock()
		return nil, ErrRevisionMismatch
	}

	effectiveOp := op
	if rOp, isFull := op.(mdpatch.ReplaceFullDocumentOp); isFull && s.doc != nil && s.doc.Style.HasUTF8BOM {
		if !strings.HasPrefix(rOp.RawMarkdown, utf8BOMString) {
			effectiveOp = mdpatch.ReplaceFullDocumentOp{
				RawMarkdown: utf8BOMString + rOp.RawMarkdown,
			}
		}
	}

	res, err := mdpatch.Apply(s.currentBytes, s.doc, effectiveOp)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}

	if bytes.Equal(res.NewBytes, s.currentBytes) {
		dto := s.toViewDTO()
		s.mu.Unlock()
		return dto, nil
	}

	newDoc, err := mdscan.Scan(res.NewBytes, s.doc)
	if err != nil {
		s.mu.Unlock()
		return nil, fmt.Errorf("session: rescan after mutation: %w", err)
	}

	s.history.pushUndo(s.currentBytes, limitsForFile(s.isLargeFile))
	s.currentBytes = res.NewBytes
	s.doc = newDoc
	s.isLargeFile = int64(len(s.currentBytes)) > m.maxRichBytes
	s.dirty = (sha256Hex(s.currentBytes) != s.lastSavedSHA256) || s.orphaned
	s.revision++

	if s.autoSaveEnabled && s.dirty && !s.orphaned && !s.hasActiveConflictLocked() {
		s.autoSaver.Reset()
	} else if !s.dirty {
		s.autoSaver.Cancel()
	}

	dto := s.toViewDTO()
	ev := SessionEvent{
		EventName: "session:updated",
		SessionID: s.id,
		Revision:  s.revision,
		Payload:   dto,
	}
	s.mu.Unlock()

	m.emit("session:updated", ev)
	return dto, nil
}

// UpdateUIState patches and persists out-of-band UI state for the session.
func (m *DocumentSessionManager) UpdateUIState(ctx context.Context, sessionID string, patch sidecar.UIStatePatch) (*sidecar.DocumentUIState, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s, ok := m.lookupSession(sessionID)
	if !ok {
		return nil, ErrSessionNotFound
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrSessionNotFound
	}

	next := cloneUIState(s.uiState)
	next.CanonicalPath = s.canonicalPath
	next.LastContentHash = sha256Hex(s.currentBytes)

	if patch.ActiveLens != nil {
		next.ActiveLens = *patch.ActiveLens
	}
	if next.ActiveLens == "" {
		next.ActiveLens = sidecar.LensDocument
	}
	if patch.KanbanHeadingLv != nil {
		next.KanbanHeadingLv = *patch.KanbanHeadingLv
	}
	if patch.SectionLenses != nil {
		for k, v := range patch.SectionLenses {
			if v == "" {
				delete(next.SectionLenses, k)
			} else {
				next.SectionLenses[k] = v
			}
		}
	}
	if patch.GridViews != nil {
		for k, v := range patch.GridViews {
			next.GridViews[k] = cloneGridViewConfig(v)
		}
	}
	if patch.CardViews != nil {
		for k, v := range patch.CardViews {
			norm := normalizeCardViewConfig(v)
			if strings.TrimSpace(norm.SearchQuery) == "" && len(norm.AttributeFilters) == 0 {
				delete(next.CardViews, k)
			} else {
				next.CardViews[k] = norm
			}
		}
	}
	if patch.ScratchNotes != nil {
		next.ScratchNotes = slices.Clone(*patch.ScratchNotes)
		if next.ScratchNotes == nil {
			next.ScratchNotes = []sidecar.ScratchNote{}
		}
	}
	next.UpdatedAt = time.Now().UTC()

	if m.store != nil {
		if err := m.store.Save(ctx, next); err != nil {
			return nil, err
		}
		s.uiPersisted = true
	}
	s.uiState = next

	out := cloneUIState(next)
	return &out, nil
}

// Save atomically persists the current RAM bytes to disk and emits "session:saved".
func (m *DocumentSessionManager) Save(ctx context.Context, sessionID string) (*SaveReceiptDTO, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s, ok := m.lookupSession(sessionID)
	if !ok {
		return nil, ErrSessionNotFound
	}

	s.emitMu.Lock()
	defer s.emitMu.Unlock()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, ErrSessionNotFound
	}
	if s.hasActiveConflictLocked() {
		s.mu.Unlock()
		return nil, ErrConflictActive
	}

	s.autoSaver.Cancel()

	receipt, err := m.files.WriteAtomic(ctx, s.canonicalPath, s.currentBytes)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}

	m.files.RecordSavedHash(s.canonicalPath, receipt.SHA256)
	s.lastSavedSHA256 = receipt.SHA256
	s.dirty = false
	s.orphaned = false

	dto := s.toViewDTO()
	saveReceipt := &SaveReceiptDTO{
		SessionID:     s.id,
		CanonicalPath: s.canonicalPath,
		Revision:      s.revision,
		SHA256:        receipt.SHA256,
		Size:          receipt.Size,
		SavedAt:       receipt.ModTime,
	}
	ev := SessionEvent{
		EventName: "session:saved",
		SessionID: s.id,
		Revision:  s.revision,
		Payload:   dto,
	}
	s.mu.Unlock()

	m.emit("session:saved", ev)
	return saveReceipt, nil
}

// SetAutoSave enables or disables debounced auto-save for the session.
func (m *DocumentSessionManager) SetAutoSave(ctx context.Context, sessionID string, enabled bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	s, ok := m.lookupSession(sessionID)
	if !ok {
		return ErrSessionNotFound
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrSessionNotFound
	}

	s.autoSaveEnabled = enabled
	if enabled && s.dirty && !s.orphaned && !s.hasActiveConflictLocked() {
		s.autoSaver.Reset()
	} else if !enabled {
		s.autoSaver.Cancel()
	}
	return nil
}

// ResolveExternalConflict resolves (or inspects) an active external modification conflict.
func (m *DocumentSessionManager) ResolveExternalConflict(ctx context.Context, sessionID string, action ConflictAction) (*SessionViewDTO, *DiffPayload, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	s, ok := m.lookupSession(sessionID)
	if !ok {
		return nil, nil, ErrSessionNotFound
	}

	s.emitMu.Lock()
	defer s.emitMu.Unlock()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, nil, ErrSessionNotFound
	}
	if !s.hasActiveConflictLocked() {
		s.mu.Unlock()
		return nil, nil, ErrNoConflict
	}

	switch action {
	case ConflictInspectDiff:
		diskBytes := copyBytes(s.externalBytes)
		diskSHA := s.conflict.ExternalSHA256
		if len(diskBytes) == 0 && diskSHA == "" {
			if readBytes, receipt, err := m.files.Read(ctx, s.canonicalPath); err == nil {
				diskBytes = readBytes
				diskSHA = receipt.SHA256
			}
		}
		memSHA := sha256Hex(s.currentBytes)
		diff := &DiffPayload{
			SessionID:     s.id,
			DiskContent:   string(diskBytes),
			MemoryContent: string(s.currentBytes),
			DiskSHA256:    diskSHA,
			MemorySHA256:  memSHA,
		}
		dto := s.toViewDTO()
		s.mu.Unlock()
		return dto, diff, nil

	case ConflictReloadFromDisk:
		diskBytes, receipt, err := m.files.Read(ctx, s.canonicalPath)
		if err != nil {
			s.mu.Unlock()
			return nil, nil, err
		}
		diskSHA := receipt.SHA256
		if diskSHA == "" {
			diskSHA = sha256Hex(diskBytes)
		}
		newDoc, err := mdscan.Scan(diskBytes, s.doc)
		if err != nil {
			s.mu.Unlock()
			return nil, nil, fmt.Errorf("session: rescan on conflict reload: %w", err)
		}

		if err := m.reconcileSessionSidecarOnReloadLocked(ctx, s, newDoc, diskSHA); err != nil {
			s.mu.Unlock()
			return nil, nil, err
		}

		s.currentBytes = diskBytes
		s.doc = newDoc
		s.lastSavedSHA256 = diskSHA
		s.dirty = false
		s.orphaned = false
		s.conflict = nil
		s.externalBytes = nil
		s.isLargeFile = int64(len(diskBytes)) > m.maxRichBytes
		s.history.clear()
		s.revision++
		s.autoSaver.Cancel()
		m.files.RecordSavedHash(s.canonicalPath, diskSHA)

		dto := s.toViewDTO()
		ev := SessionEvent{
			EventName: "session:reloaded",
			SessionID: s.id,
			Revision:  s.revision,
			Payload:   dto,
		}
		s.mu.Unlock()

		m.emit("session:reloaded", ev)
		return dto, nil, nil

	case ConflictOverwriteDisk:
		s.autoSaver.Cancel()
		receipt, err := m.files.WriteAtomic(ctx, s.canonicalPath, s.currentBytes)
		if err != nil {
			s.mu.Unlock()
			return nil, nil, err
		}

		m.files.RecordSavedHash(s.canonicalPath, receipt.SHA256)
		s.lastSavedSHA256 = receipt.SHA256
		s.dirty = false
		s.orphaned = false
		s.conflict = nil
		s.externalBytes = nil

		dto := s.toViewDTO()
		ev := SessionEvent{
			EventName: "session:saved",
			SessionID: s.id,
			Revision:  s.revision,
			Payload:   dto,
		}
		s.mu.Unlock()

		m.emit("session:saved", ev)
		return dto, nil, nil

	default:
		s.mu.Unlock()
		return nil, nil, fmt.Errorf("%w: %q", ErrInvalidAction, action)
	}
}

// Undo reverts the session to the previous snapshot in the undo stack.
func (m *DocumentSessionManager) Undo(ctx context.Context, sessionID string) (*SessionViewDTO, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s, ok := m.lookupSession(sessionID)
	if !ok {
		return nil, ErrSessionNotFound
	}

	s.emitMu.Lock()
	defer s.emitMu.Unlock()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, ErrSessionNotFound
	}
	if s.hasActiveConflictLocked() {
		s.mu.Unlock()
		return nil, ErrConflictActive
	}

	prevBytes, ok := s.history.stepUndo(s.currentBytes, limitsForFile(s.isLargeFile))
	if !ok {
		s.mu.Unlock()
		return nil, ErrNothingToUndo
	}

	newDoc, err := mdscan.Scan(prevBytes, s.doc)
	if err != nil {
		// Restore stack on scan failure.
		_, _ = s.history.stepRedo(prevBytes, limitsForFile(s.isLargeFile))
		s.mu.Unlock()
		return nil, fmt.Errorf("session: rescan on undo: %w", err)
	}

	s.currentBytes = prevBytes
	s.doc = newDoc
	s.isLargeFile = int64(len(s.currentBytes)) > m.maxRichBytes
	s.dirty = (sha256Hex(s.currentBytes) != s.lastSavedSHA256) || s.orphaned
	s.revision++

	if s.autoSaveEnabled && s.dirty && !s.orphaned && !s.hasActiveConflictLocked() {
		s.autoSaver.Reset()
	} else if !s.dirty {
		s.autoSaver.Cancel()
	}

	dto := s.toViewDTO()
	ev := SessionEvent{
		EventName: "session:updated",
		SessionID: s.id,
		Revision:  s.revision,
		Payload:   dto,
	}
	s.mu.Unlock()

	m.emit("session:updated", ev)
	return dto, nil
}

// Redo advances the session to the next snapshot in the redo stack.
func (m *DocumentSessionManager) Redo(ctx context.Context, sessionID string) (*SessionViewDTO, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s, ok := m.lookupSession(sessionID)
	if !ok {
		return nil, ErrSessionNotFound
	}

	s.emitMu.Lock()
	defer s.emitMu.Unlock()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, ErrSessionNotFound
	}
	if s.hasActiveConflictLocked() {
		s.mu.Unlock()
		return nil, ErrConflictActive
	}

	nextBytes, ok := s.history.stepRedo(s.currentBytes, limitsForFile(s.isLargeFile))
	if !ok {
		s.mu.Unlock()
		return nil, ErrNothingToRedo
	}

	newDoc, err := mdscan.Scan(nextBytes, s.doc)
	if err != nil {
		_, _ = s.history.stepUndo(nextBytes, limitsForFile(s.isLargeFile))
		s.mu.Unlock()
		return nil, fmt.Errorf("session: rescan on redo: %w", err)
	}

	s.currentBytes = nextBytes
	s.doc = newDoc
	s.isLargeFile = int64(len(s.currentBytes)) > m.maxRichBytes
	s.dirty = (sha256Hex(s.currentBytes) != s.lastSavedSHA256) || s.orphaned
	s.revision++

	if s.autoSaveEnabled && s.dirty && !s.orphaned && !s.hasActiveConflictLocked() {
		s.autoSaver.Reset()
	} else if !s.dirty {
		s.autoSaver.Cancel()
	}

	dto := s.toViewDTO()
	ev := SessionEvent{
		EventName: "session:updated",
		SessionID: s.id,
		Revision:  s.revision,
		Payload:   dto,
	}
	s.mu.Unlock()

	m.emit("session:updated", ev)
	return dto, nil
}

// AllowedRootsForSession returns the document parent directory plus any registered
// workspace roots for local asset sandboxing.
func (m *DocumentSessionManager) AllowedRootsForSession(sessionID string) ([]string, bool) {
	s, ok := m.lookupSession(sessionID)
	if !ok {
		return nil, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, false
	}

	docDir := filepath.Dir(s.canonicalPath)
	roots := make([]string, 0, 1+len(s.workspaceRoots))
	seen := make(map[string]struct{}, 1+len(s.workspaceRoots))

	add := func(dir string) {
		key := normalizeSessionPathKey(dir)
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		roots = append(roots, dir)
	}

	add(docDir)
	for _, r := range s.workspaceRoots {
		add(r)
	}
	return roots, true
}

// RegisterWorkspaceRoot registers an additional allowed root directory for the session.
func (m *DocumentSessionManager) RegisterWorkspaceRoot(sessionID string, rootDir string) error {
	if strings.TrimSpace(rootDir) == "" {
		return errors.New("session: workspace root must not be empty")
	}

	s, ok := m.lookupSession(sessionID)
	if !ok {
		return ErrSessionNotFound
	}

	canonRoot := rootDir
	if m.files != nil {
		var err error
		canonRoot, err = m.files.Canonicalize(rootDir)
		if err != nil {
			return err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrSessionNotFound
	}

	key := normalizeSessionPathKey(canonRoot)
	for _, existing := range s.workspaceRoots {
		if normalizeSessionPathKey(existing) == key {
			return nil
		}
	}
	s.workspaceRoots = append(s.workspaceRoots, canonRoot)
	return nil
}

// SessionDir returns the canonical parent directory of the session's document.
func (m *DocumentSessionManager) SessionDir(sessionID string) (string, bool) {
	s, ok := m.lookupSession(sessionID)
	if !ok {
		return "", false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "", false
	}
	return filepath.Dir(s.canonicalPath), true
}

// CloseSubscriber detaches subscriberWindowID from the session, stopping the watcher and
// evicting the session when the last subscriber disconnects.
func (m *DocumentSessionManager) CloseSubscriber(ctx context.Context, sessionID string, subscriberWindowID string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	m.mu.Lock()
	s, ok := m.byID[sessionID]
	if !ok {
		m.mu.Unlock()
		return ErrSessionNotFound
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		m.mu.Unlock()
		return ErrSessionNotFound
	}

	_, hadSubscriber := s.subscribers[subscriberWindowID]
	delete(s.subscribers, subscriberWindowID)
	remaining := len(s.subscribers)
	if remaining > 0 {
		var ev *SessionEvent
		if hadSubscriber {
			dto := s.toViewDTO()
			ev = &SessionEvent{
				EventName: "session:subscribers",
				SessionID: s.id,
				Revision:  dto.Revision,
				Payload:   dto,
			}
		}
		s.mu.Unlock()
		m.mu.Unlock()
		if ev != nil {
			m.emit("session:subscribers", *ev)
		}
		return nil
	}

	s.closed = true
	s.autoSaver.Cancel()
	autoSaver := s.autoSaver
	stopWatch := s.stopWatch
	s.stopWatch = nil
	sessCancel := s.sessionCancel

	delete(m.byID, s.id)
	delete(m.byPath, s.pathKey)

	s.mu.Unlock()
	m.mu.Unlock()

	if sessCancel != nil {
		sessCancel()
	}
	if autoSaver != nil {
		autoSaver.Stop()
	}
	if stopWatch != nil {
		stopWatch()
	}
	return nil
}

// CloseAll shuts down all active sessions, auto-save timers, and file watchers.
func (m *DocumentSessionManager) CloseAll(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true

	type cleanupTarget struct {
		autoSaver *autoSaver
		stopWatch func()
		cancel    context.CancelFunc
	}
	targets := make([]cleanupTarget, 0, len(m.byID))

	for _, s := range m.byID {
		s.mu.Lock()
		if !s.closed {
			s.closed = true
			s.autoSaver.Cancel()
			targets = append(targets, cleanupTarget{
				autoSaver: s.autoSaver,
				stopWatch: s.stopWatch,
				cancel:    s.sessionCancel,
			})
			s.stopWatch = nil
		}
		s.mu.Unlock()
	}

	clear(m.byID)
	clear(m.byPath)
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
	return ctx.Err()
}

func (m *DocumentSessionManager) runAutoSave(s *docSession) {
	s.emitMu.Lock()
	defer s.emitMu.Unlock()

	s.mu.Lock()
	if s.closed || !s.autoSaveEnabled || !s.dirty || s.orphaned || s.hasActiveConflictLocked() {
		s.mu.Unlock()
		return
	}

	receipt, err := m.files.WriteAtomic(s.sessionCtx, s.canonicalPath, s.currentBytes)
	if err != nil {
		s.mu.Unlock()
		return
	}

	m.files.RecordSavedHash(s.canonicalPath, receipt.SHA256)
	s.lastSavedSHA256 = receipt.SHA256
	s.dirty = false

	dto := s.toViewDTO()
	ev := SessionEvent{
		EventName: "session:saved",
		SessionID: s.id,
		Revision:  s.revision,
		Payload:   dto,
	}
	s.mu.Unlock()

	m.emit("session:saved", ev)
}

func (m *DocumentSessionManager) handleWatchEvent(s *docSession, ev fsatomic.WatchEvent) {
	s.emitMu.Lock()
	defer s.emitMu.Unlock()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}

	switch ev.Kind {
	case fsatomic.WatchDeleted, fsatomic.WatchRenamed:
		s.orphaned = true
		s.dirty = true
		s.conflict = nil
		s.externalBytes = nil
		s.autoSaver.Cancel()

		dto := s.toViewDTO()
		outEv := SessionEvent{
			EventName: "session:orphaned",
			SessionID: s.id,
			Revision:  s.revision,
			Payload:   dto,
		}
		s.mu.Unlock()
		m.emit("session:orphaned", outEv)
		return

	case fsatomic.WatchModified:
		if !s.hasActiveConflictLocked() && ev.DiskSHA256 != "" && ev.DiskSHA256 == s.lastSavedSHA256 {
			s.mu.Unlock()
			return
		}

		diskBytes, receipt, err := m.files.Read(s.sessionCtx, s.canonicalPath)
		if err != nil {
			if errors.Is(err, fsatomic.ErrNotFound) {
				s.orphaned = true
				s.dirty = true
				s.conflict = nil
				s.externalBytes = nil
				s.autoSaver.Cancel()
				dto := s.toViewDTO()
				outEv := SessionEvent{
					EventName: "session:orphaned",
					SessionID: s.id,
					Revision:  s.revision,
					Payload:   dto,
				}
				s.mu.Unlock()
				m.emit("session:orphaned", outEv)
				return
			}
			s.mu.Unlock()
			return
		}

		diskSHA := receipt.SHA256
		if diskSHA == "" {
			diskSHA = sha256Hex(diskBytes)
		}

		if !s.hasActiveConflictLocked() && diskSHA == s.lastSavedSHA256 && !s.orphaned {
			s.mu.Unlock()
			return
		}

		if !s.dirty {
			newDoc, err := mdscan.Scan(diskBytes, s.doc)
			if err != nil {
				s.mu.Unlock()
				return
			}
			_ = m.reconcileSessionSidecarOnReloadLocked(s.sessionCtx, s, newDoc, diskSHA)

			s.currentBytes = diskBytes
			s.doc = newDoc
			s.lastSavedSHA256 = diskSHA
			s.dirty = false
			s.orphaned = false
			s.conflict = nil
			s.externalBytes = nil
			s.isLargeFile = int64(len(diskBytes)) > m.maxRichBytes
			s.history.clear()
			s.revision++
			s.autoSaver.Cancel()
			m.files.RecordSavedHash(s.canonicalPath, diskSHA)

			dto := s.toViewDTO()
			outEv := SessionEvent{
				EventName: "session:reloaded",
				SessionID: s.id,
				Revision:  s.revision,
				Payload:   dto,
			}
			s.mu.Unlock()
			m.emit("session:reloaded", outEv)
			return
		}

		// Dirty RAM state vs modified disk state -> enter external conflict.
		s.externalBytes = diskBytes
		s.conflict = &ConflictState{
			Active:         true,
			ExternalSHA256: diskSHA,
			DetectedAt:     time.Now().UTC(),
		}
		s.autoSaver.Cancel()

		dto := s.toViewDTO()
		outEv := SessionEvent{
			EventName: "session:conflict",
			SessionID: s.id,
			Revision:  s.revision,
			Payload:   dto,
		}
		s.mu.Unlock()
		m.emit("session:conflict", outEv)
		return
	default:
		s.mu.Unlock()
	}
}

func (m *DocumentSessionManager) loadAndReconcileUIState(
	ctx context.Context,
	canon string,
	doc *mdscan.ParsedDocument,
	contentHash string,
	isLarge bool,
) (sidecar.DocumentUIState, bool, error) {
	defaultState := sidecar.DocumentUIState{
		CanonicalPath:   canon,
		LastContentHash: contentHash,
		ActiveLens:      defaultLensForFile(isLarge),
		SectionLenses:   make(map[string]string),
		GridViews:       make(map[string]sidecar.GridViewConfig),
		CardViews:       make(map[string]sidecar.CardViewConfig),
		ScratchNotes:    []sidecar.ScratchNote{},
		UpdatedAt:       time.Now().UTC(),
	}
	if m.store == nil {
		return defaultState, false, nil
	}

	loaded, err := m.store.Get(ctx, canon)
	if err != nil {
		return sidecar.DocumentUIState{}, false, err
	}
	if loaded == nil {
		return defaultState, false, nil
	}

	cleaned, drifted := sidecar.ReconcileWithDocument(loaded, buildDocumentSchema(doc), contentHash)
	if drifted {
		cleaned.UpdatedAt = time.Now().UTC()
		if err := m.store.Save(ctx, *cleaned); err != nil {
			return sidecar.DocumentUIState{}, false, err
		}
	}
	return cloneUIState(*cleaned), true, nil
}

func (m *DocumentSessionManager) reconcileSessionSidecarOnReloadLocked(
	ctx context.Context,
	s *docSession,
	newDoc *mdscan.ParsedDocument,
	diskSHA string,
) error {
	base := s.uiState
	persisted := s.uiPersisted

	if m.store != nil {
		if loaded, err := m.store.Get(ctx, s.canonicalPath); err == nil && loaded != nil {
			base = *loaded
			persisted = true
		}
	}

	cleaned, drifted := sidecar.ReconcileWithDocument(&base, buildDocumentSchema(newDoc), diskSHA)
	if cleaned != nil {
		if drifted {
			cleaned.UpdatedAt = time.Now().UTC()
			if m.store != nil && persisted {
				if err := m.store.Save(ctx, *cleaned); err != nil {
					return err
				}
			}
		}
		s.uiState = cloneUIState(*cleaned)
		s.uiPersisted = persisted
	}
	return nil
}

func (m *DocumentSessionManager) lookupSession(sessionID string) (*docSession, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed {
		return nil, false
	}
	s, ok := m.byID[sessionID]
	return s, ok
}

func (m *DocumentSessionManager) emit(eventName string, ev SessionEvent) {
	if m.broadcaster != nil {
		m.broadcaster.Emit(eventName, ev)
	}
}

func (s *docSession) hasActiveConflictLocked() bool {
	return s.conflict != nil && s.conflict.Active
}

func (s *docSession) toViewDTO() *SessionViewDTO {
	rawView := s.currentBytes
	hasBOM := s.doc != nil && s.doc.Style.HasUTF8BOM
	if hasBOM && bytes.HasPrefix(rawView, utf8BOMBytes) {
		rawView = rawView[len(utf8BOMBytes):]
	}

	var style mdscan.FileStyle
	var warnings []mdscan.ScanWarning
	if s.doc != nil {
		style = s.doc.Style
		if s.doc.Warnings != nil {
			warnings = slices.Clone(s.doc.Warnings)
		}
	}
	if warnings == nil {
		warnings = []mdscan.ScanWarning{}
	}

	var conflictCopy *ConflictState
	if s.conflict != nil {
		c := *s.conflict
		conflictCopy = &c
	}

	return &SessionViewDTO{
		SessionID:       s.id,
		CanonicalPath:   s.canonicalPath,
		FileName:        filepath.Base(s.canonicalPath),
		Revision:        s.revision,
		Dirty:           s.dirty,
		Orphaned:        s.orphaned,
		IsLargeFile:     s.isLargeFile,
		RawMarkdown:     string(rawView),
		HasUTF8BOM:      hasBOM,
		Style:           style,
		Document:        s.doc,
		UIState:         cloneUIState(s.uiState),
		Conflict:        conflictCopy,
		SubscriberCount: len(s.subscribers),
		AutoSaveEnabled: s.autoSaveEnabled,
		Warnings:        warnings,
	}
}

func buildDocumentSchema(doc *mdscan.ParsedDocument) sidecar.DocumentSchema {
	schema := sidecar.DocumentSchema{
		Tables:        make(map[string][]string),
		SectionAttrs:  make(map[string][]string),
		HeadingLevels: make([]int, 0),
	}
	if doc == nil {
		return schema
	}

	tableIdx := 0
	for _, blk := range doc.Blocks {
		if blk.Kind == mdscan.BlockKindTable && blk.Table != nil {
			key := fmt.Sprintf("table#%d", tableIdx)
			schema.Tables[key] = slices.Clone(blk.Table.Headers)
			tableIdx++
		}
		if blk.Kind == mdscan.BlockKindHeading && blk.Heading != nil {
			schema.HeadingLevels = append(schema.HeadingLevels, blk.Heading.Level)
		}
	}
	for _, grp := range doc.StructuredSectionGroups {
		seen := make(map[string]struct{})
		var attrs []string
		for _, sec := range grp.Sections {
			for _, kv := range sec.KeyValues {
				if _, ok := seen[kv.Key]; !ok {
					seen[kv.Key] = struct{}{}
					attrs = append(attrs, kv.Key)
				}
			}
		}
		schema.SectionAttrs[grp.Anchor] = attrs
	}
	return schema
}

func defaultLensForFile(isLarge bool) sidecar.LensKind {
	if isLarge {
		return sidecar.LensRaw
	}
	return sidecar.LensDocument
}

func cloneGridViewConfig(cfg sidecar.GridViewConfig) sidecar.GridViewConfig {
	return sidecar.GridViewConfig{
		Sort:          slices.Clone(cfg.Sort),
		Filters:       slices.Clone(cfg.Filters),
		HiddenColumns: slices.Clone(cfg.HiddenColumns),
	}
}

func normalizeCardViewConfig(cfg sidecar.CardViewConfig) sidecar.CardViewConfig {
	var filters map[string][]string
	for k, vals := range cfg.AttributeFilters {
		if len(vals) == 0 {
			continue
		}
		if filters == nil {
			filters = make(map[string][]string)
		}
		filters[k] = slices.Clone(vals)
	}
	return sidecar.CardViewConfig{
		SearchQuery:      cfg.SearchQuery,
		AttributeFilters: filters,
	}
}

func cloneUIState(s sidecar.DocumentUIState) sidecar.DocumentUIState {
	out := s
	if s.SectionLenses != nil {
		out.SectionLenses = maps.Clone(s.SectionLenses)
	} else {
		out.SectionLenses = make(map[string]string)
	}
	if s.GridViews != nil {
		out.GridViews = make(map[string]sidecar.GridViewConfig, len(s.GridViews))
		for k, v := range s.GridViews {
			out.GridViews[k] = cloneGridViewConfig(v)
		}
	} else {
		out.GridViews = make(map[string]sidecar.GridViewConfig)
	}
	if s.CardViews != nil {
		out.CardViews = make(map[string]sidecar.CardViewConfig, len(s.CardViews))
		for k, v := range s.CardViews {
			out.CardViews[k] = normalizeCardViewConfig(v)
		}
	} else {
		out.CardViews = make(map[string]sidecar.CardViewConfig)
	}
	if s.ScratchNotes != nil {
		out.ScratchNotes = slices.Clone(s.ScratchNotes)
	} else {
		out.ScratchNotes = []sidecar.ScratchNote{}
	}
	return out
}

func normalizeSessionPathKey(canon string) string {
	cleaned := filepath.Clean(canon)
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func copyBytes(b []byte) []byte {
	if len(b) == 0 {
		return []byte{}
	}
	cp := make([]byte, len(b))
	copy(cp, b)
	return cp
}

func newSessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("sess-%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
