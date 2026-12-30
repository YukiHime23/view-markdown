//go:build windows

package fsatomic

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"golang.org/x/sys/windows"
)

func replaceFile(ctx context.Context, srcTmp, dst string, retryTimeout time.Duration) error {
	srcPtr, err := windows.UTF16PtrFromString(srcTmp)
	if err != nil {
		return fmt.Errorf("fsatomic: invalid temp path: %w", err)
	}
	dstPtr, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return fmt.Errorf("fsatomic: invalid target path: %w", err)
	}

	const flags = windows.MOVEFILE_REPLACE_EXISTING | windows.MOVEFILE_WRITE_THROUGH

	var deadline time.Time
	if retryTimeout > 0 {
		deadline = time.Now().Add(retryTimeout)
	}

	backoff := 10 * time.Millisecond
	const maxBackoff = 100 * time.Millisecond

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		err := windows.MoveFileEx(srcPtr, dstPtr, flags)
		if err == nil {
			return nil
		}

		if !isWindowsLockError(err) {
			return fmt.Errorf("fsatomic: MoveFileEx %q -> %q: %w", srcTmp, dst, err)
		}

		if retryTimeout <= 0 {
			return fmt.Errorf("%w: %v", ErrFileLocked, err)
		}

		remaining := time.Until(deadline)
		if remaining <= 0 {
			return fmt.Errorf("%w: %v", ErrFileLocked, err)
		}

		wait := backoff
		if wait > remaining {
			wait = remaining
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func isWindowsLockError(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

func normalizePathKey(canonicalPath string) string {
	return strings.ToLower(filepath.Clean(canonicalPath))
}

func pathsEqual(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func canonicalizeExistingPlatform(resolved string) (string, error) {
	pPtr, err := windows.UTF16PtrFromString(resolved)
	if err != nil {
		return normalizeNonExistentPath(resolved), nil
	}

	h, err := windows.CreateFile(
		pPtr,
		0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		return fallbackWindowsLongPath(resolved), nil
	}
	defer windows.CloseHandle(h)

	const (
		fileNameNormalized = 0x0
		volumeNameDOS      = 0x0
	)
	buf := make([]uint16, windows.MAX_PATH+1)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), fileNameNormalized|volumeNameDOS)
		if err != nil {
			return fallbackWindowsLongPath(resolved), nil
		}
		if int(n) < len(buf) {
			finalPath := stripWindowsExtendedPrefix(windows.UTF16ToString(buf[:n]))
			return normalizeDriveLetter(filepath.Clean(finalPath)), nil
		}
		buf = make([]uint16, n+1)
	}
}

func fallbackWindowsLongPath(p string) string {
	if pPtr, err := windows.UTF16PtrFromString(p); err == nil {
		buf := make([]uint16, windows.MAX_PATH+1)
		for {
			n, err := windows.GetLongPathName(pPtr, &buf[0], uint32(len(buf)))
			if err != nil || n == 0 {
				break
			}
			if int(n) < len(buf) {
				return normalizeDriveLetter(filepath.Clean(windows.UTF16ToString(buf[:n])))
			}
			buf = make([]uint16, n+1)
		}
	}
	return normalizeNonExistentPath(p)
}

func stripWindowsExtendedPrefix(p string) string {
	if strings.HasPrefix(p, `\\?\UNC\`) {
		return `\\` + strings.TrimPrefix(p, `\\?\UNC\`)
	}
	return strings.TrimPrefix(p, `\\?\`)
}

func normalizeNonExistentPath(p string) string {
	return normalizeDriveLetter(filepath.Clean(p))
}

func normalizeDriveLetter(p string) string {
	if len(p) >= 2 && p[1] == ':' {
		r := rune(p[0])
		if r >= 'a' && r <= 'z' {
			return string(unicode.ToUpper(r)) + p[1:]
		}
	}
	return p
}
