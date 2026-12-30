//go:build windows

package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	foDelete          = 0x0003
	fofSilent         = 0x0004
	fofNoConfirmation = 0x0010
	fofAllowUndo      = 0x0040
	fofNoErrorUI      = 0x0400
)

var (
	shell32DLL           = windows.NewLazySystemDLL("shell32.dll")
	procSHFileOperationW = shell32DLL.NewProc("SHFileOperationW")
)

// shFileOpStructW mirrors Win32 SHFILEOPSTRUCTW with natural Win64 alignment.
type shFileOpStructW struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

func moveToOSTrash(absPath string) error {
	if strings.TrimSpace(absPath) == "" {
		return fmt.Errorf("%w: empty path", ErrInvalidName)
	}
	clean, err := filepath.Abs(absPath)
	if err != nil {
		return fmt.Errorf("workspace: resolve trash path %q: %w", absPath, err)
	}
	clean = filepath.Clean(clean)
	// SHFileOperationW does not accept \\?\ extended-length prefixes.
	if strings.HasPrefix(clean, `\\?\UNC\`) {
		clean = `\\` + strings.TrimPrefix(clean, `\\?\UNC\`)
	} else {
		clean = strings.TrimPrefix(clean, `\\?\`)
	}

	if _, err := os.Lstat(clean); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: %s", ErrNotFound, absPath)
		}
		return fmt.Errorf("workspace: stat before trash %q: %w", clean, err)
	}

	u16, err := windows.UTF16FromString(clean)
	if err != nil {
		return fmt.Errorf("workspace: encode trash path %q: %w", clean, err)
	}
	// SHFILEOPSTRUCTW.pFrom must be double-null-terminated.
	pFrom := append(u16, 0)

	op := shFileOpStructW{
		wFunc:  foDelete,
		pFrom:  &pFrom[0],
		fFlags: fofSilent | fofNoConfirmation | fofAllowUndo | fofNoErrorUI,
	}

	r1, _, callErr := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	runtime.KeepAlive(pFrom)

	if r1 != 0 || op.fAnyOperationsAborted != 0 {
		if callErr != nil && callErr != windows.ERROR_SUCCESS {
			return fmt.Errorf("workspace: SHFileOperationW failed (code=%#x, aborted=%d): %w", r1, op.fAnyOperationsAborted, callErr)
		}
		return fmt.Errorf("workspace: SHFileOperationW failed (code=%#x, aborted=%d)", r1, op.fAnyOperationsAborted)
	}
	return nil
}
