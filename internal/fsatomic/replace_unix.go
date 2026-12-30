//go:build !windows

package fsatomic

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func replaceFile(ctx context.Context, srcTmp, dst string, _ time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := os.Rename(srcTmp, dst); err != nil {
		return fmt.Errorf("fsatomic: rename %q -> %q: %w", srcTmp, dst, err)
	}

	// Best-effort directory fsync so the directory entry update is durable.
	if dir, err := os.Open(filepath.Dir(dst)); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

func normalizePathKey(canonicalPath string) string {
	return filepath.Clean(canonicalPath)
}

func pathsEqual(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}

func canonicalizeExistingPlatform(resolved string) (string, error) {
	return filepath.Clean(resolved), nil
}

func normalizeNonExistentPath(p string) string {
	return filepath.Clean(p)
}
