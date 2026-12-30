package fsatomic

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WriteReceipt summarizes the persisted state of a file after a read or atomic write.
type WriteReceipt struct {
	CanonicalPath string
	SHA256        string
	Size          int64
	ModTime       time.Time
}

// WatchEventKind classifies external filesystem changes detected by a FileStore watcher.
type WatchEventKind string

const (
	WatchModified WatchEventKind = "modified"
	WatchDeleted  WatchEventKind = "deleted"
	WatchRenamed  WatchEventKind = "renamed"
)

// WatchEvent describes a debounced external change for a watched canonical path.
type WatchEvent struct {
	CanonicalPath string
	Kind          WatchEventKind
	DiskSHA256    string
	Timestamp     time.Time
}

var (
	// ErrFileLocked is returned when an atomic replacement fails because the target
	// file remains locked by another process beyond the configured retry timeout.
	ErrFileLocked = errors.New("fsatomic: file locked")

	// ErrNotFound is returned when the requested target file does not exist.
	ErrNotFound = errors.New("fsatomic: file not found")
)

// FileStore abstracts atomic file persistence and debounced external-change watching.
type FileStore interface {
	Canonicalize(path string) (string, error)
	Read(ctx context.Context, canonicalPath string) ([]byte, WriteReceipt, error)
	WriteAtomic(ctx context.Context, canonicalPath string, data []byte) (WriteReceipt, error)
	Watch(ctx context.Context, canonicalPath string, onEvent func(WatchEvent)) (stop func(), err error)
	RecordSavedHash(canonicalPath, sha256Hex string)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// canonicalizeOS resolves path to an absolute, symlink-resolved, OS-normalized path.
// If the target file does not exist yet, it resolves the nearest existing ancestor
// directory and appends the remaining cleaned path segments.
func canonicalizeOS(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("fsatomic: empty path")
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("fsatomic: abs path: %w", err)
	}

	if resolved, ok, err := tryResolveExisting(abs); err != nil {
		return "", err
	} else if ok {
		return resolved, nil
	}

	// Target does not exist (or is a dangling symlink): walk upward to the nearest
	// existing ancestor, canonicalize it, and append the remaining relative parts.
	var missing []string
	curr := abs
	for {
		parent := filepath.Dir(curr)
		if parent == curr {
			// Reached volume/filesystem root without finding an existing path.
			return normalizeNonExistentPath(abs), nil
		}
		missing = append(missing, filepath.Base(curr))
		curr = parent

		if resolved, ok, err := tryResolveExisting(curr); err != nil {
			return "", err
		} else if ok {
			parts := make([]string, 0, len(missing)+1)
			parts = append(parts, resolved)
			for i := len(missing) - 1; i >= 0; i-- {
				parts = append(parts, missing[i])
			}
			return normalizeNonExistentPath(filepath.Join(parts...)), nil
		}
	}
}

func tryResolveExisting(p string) (string, bool, error) {
	if _, err := os.Stat(p); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, err
	}

	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("fsatomic: eval symlinks: %w", err)
	}

	canon, err := canonicalizeExistingPlatform(resolved)
	if err != nil {
		return "", false, err
	}
	return canon, true, nil
}
