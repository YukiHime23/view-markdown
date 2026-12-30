//go:build !windows

package workspace

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

func moveToOSTrash(absPath string) error {
	if strings.TrimSpace(absPath) == "" {
		return fmt.Errorf("%w: empty path", ErrInvalidName)
	}
	clean, err := filepath.Abs(absPath)
	if err != nil {
		return fmt.Errorf("workspace: resolve trash path %q: %w", absPath, err)
	}
	clean = filepath.Clean(clean)

	info, err := os.Lstat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: %s", ErrNotFound, absPath)
		}
		return fmt.Errorf("workspace: stat before trash %q: %w", clean, err)
	}

	if runtime.GOOS == "darwin" {
		return moveToDarwinTrash(clean, info)
	}
	return moveToFreeDesktopTrash(clean, info)
}

func moveToDarwinTrash(clean string, info os.FileInfo) error {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return fmt.Errorf("workspace: locate home dir for Trash: %w", err)
	}
	trashDir := filepath.Join(home, ".Trash")
	if err := os.MkdirAll(trashDir, 0o700); err != nil {
		return fmt.Errorf("workspace: create Trash dir: %w", err)
	}

	base := filepath.Base(clean)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)

	for i := 0; i < 10000; i++ {
		candidateName := base
		if i > 0 {
			candidateName = fmt.Sprintf("%s-%d%s", stem, i, ext)
		}
		dst := filepath.Join(trashDir, candidateName)
		if _, err := os.Lstat(dst); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("workspace: check Trash destination: %w", err)
		}
		return moveFileWithCrossDeviceFallback(clean, dst, info)
	}
	return fmt.Errorf("workspace: failed to allocate unique Trash filename for %q", base)
}

func moveToFreeDesktopTrash(clean string, info os.FileInfo) error {
	dataHome := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
	if dataHome == "" {
		home, err := os.UserHomeDir()
		if err != nil || strings.TrimSpace(home) == "" {
			return fmt.Errorf("workspace: locate home dir for Trash: %w", err)
		}
		dataHome = filepath.Join(home, ".local", "share")
	}

	trashRoot := filepath.Join(dataHome, "Trash")
	filesDir := filepath.Join(trashRoot, "files")
	infoDir := filepath.Join(trashRoot, "info")
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return fmt.Errorf("workspace: create Trash files dir: %w", err)
	}
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		return fmt.Errorf("workspace: create Trash info dir: %w", err)
	}

	base := filepath.Base(clean)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	escapedPath := encodeFreeDesktopTrashPath(clean)
	deletedAt := time.Now().Format("2006-01-02T15:04:05")

	for i := 0; i < 10000; i++ {
		candidateName := base
		if i > 0 {
			candidateName = fmt.Sprintf("%s-%d%s", stem, i, ext)
		}
		dstFile := filepath.Join(filesDir, candidateName)
		if _, err := os.Lstat(dstFile); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("workspace: check Trash file destination: %w", err)
		}

		infoPath := filepath.Join(infoDir, candidateName+".trashinfo")
		f, err := os.OpenFile(infoPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return fmt.Errorf("workspace: create trashinfo %q: %w", infoPath, err)
		}

		meta := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", escapedPath, deletedAt)
		_, writeErr := io.WriteString(f, meta)
		syncErr := f.Sync()
		closeErr := f.Close()
		if writeErr != nil || syncErr != nil || closeErr != nil {
			_ = os.Remove(infoPath)
			return fmt.Errorf("workspace: write trashinfo %q: %v", infoPath, errors.Join(writeErr, syncErr, closeErr))
		}

		if err := moveFileWithCrossDeviceFallback(clean, dstFile, info); err != nil {
			_ = os.Remove(infoPath)
			return err
		}
		return nil
	}

	return fmt.Errorf("workspace: failed to allocate unique Trash entry for %q", base)
}

func encodeFreeDesktopTrashPath(absPath string) string {
	slash := filepath.ToSlash(absPath)
	parts := strings.Split(slash, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func moveFileWithCrossDeviceFallback(src, dst string, info os.FileInfo) error {
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	if !errors.Is(err, syscall.EXDEV) {
		return fmt.Errorf("workspace: move to Trash %q -> %q: %w", src, dst, err)
	}

	if info.Mode()&os.ModeSymlink != 0 {
		linkTarget, readErr := os.Readlink(src)
		if readErr != nil {
			return fmt.Errorf("workspace: read symlink before Trash: %w", readErr)
		}
		if symErr := os.Symlink(linkTarget, dst); symErr != nil {
			return fmt.Errorf("workspace: recreate symlink in Trash: %w", symErr)
		}
		if rmErr := os.Remove(src); rmErr != nil {
			_ = os.Remove(dst)
			return fmt.Errorf("workspace: remove original symlink after Trash copy: %w", rmErr)
		}
		return nil
	}

	in, openErr := os.Open(src)
	if openErr != nil {
		return fmt.Errorf("workspace: open source for Trash copy: %w", openErr)
	}
	out, createErr := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if createErr != nil {
		_ = in.Close()
		return fmt.Errorf("workspace: create Trash copy: %w", createErr)
	}

	_, copyErr := io.Copy(out, in)
	syncErr := out.Sync()
	closeOutErr := out.Close()
	closeInErr := in.Close()
	if copyErr != nil || syncErr != nil || closeOutErr != nil || closeInErr != nil {
		_ = os.Remove(dst)
		return fmt.Errorf("workspace: copy to Trash failed: %v", errors.Join(copyErr, syncErr, closeOutErr, closeInErr))
	}

	if rmErr := os.Remove(src); rmErr != nil {
		_ = os.Remove(dst)
		return fmt.Errorf("workspace: remove original after Trash copy: %w", rmErr)
	}
	return nil
}
