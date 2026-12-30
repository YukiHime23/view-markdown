package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// MaxClipboardImageBytes caps decoded clipboard image size at 25 MiB.
const MaxClipboardImageBytes = 25 * 1024 * 1024

var allowedMediaExtensions = map[string]struct{}{
	".png":  {},
	".jpg":  {},
	".jpeg": {},
	".webp": {},
	".gif":  {},
	".svg":  {},
	".avif": {},
	".bmp":  {},
}

// ImportDroppedMedia copies external image files into <sessionDir>/<assetRelDir>
// without overwriting existing files (appending -2, -3, ... before extension on collision)
// and returns POSIX relative paths (e.g. "./assets/photo.png") ready for Markdown insertion.
func ImportDroppedMedia(sessionDir string, assetRelDir string, externalPaths []string) ([]string, error) {
	canonSessionDir, err := resolveRootDir(sessionDir)
	if err != nil {
		return nil, err
	}

	cleanAssetRel, posixAssetRel, err := validateAssetRelDir(assetRelDir)
	if err != nil {
		return nil, err
	}

	targetDir, err := resolveContainedTarget(canonSessionDir, cleanAssetRel)
	if err != nil {
		return nil, err
	}

	if len(externalPaths) == 0 {
		return []string{}, nil
	}

	// Pre-validate all inputs before creating directories or copying files so
	// rejected batches leave the target directory clean.
	for _, srcPath := range externalPaths {
		if err := validateSourceMediaFile(srcPath); err != nil {
			return nil, err
		}
	}

	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return nil, fmt.Errorf("workspace: create asset dir %q: %w", targetDir, err)
	}

	// Re-resolve targetDir after MkdirAll to guarantee containment.
	resolvedTargetDir, err := filepath.EvalSymlinks(targetDir)
	if err != nil {
		return nil, fmt.Errorf("workspace: resolve asset dir %q: %w", targetDir, err)
	}
	if !isWithinRoot(canonSessionDir, resolvedTargetDir, false) {
		return nil, fmt.Errorf("%w: asset dir %q escapes session dir", ErrPathEscape, assetRelDir)
	}

	imported := make([]string, 0, len(externalPaths))
	for _, srcPath := range externalPaths {
		finalName, err := copyMediaUnique(srcPath, resolvedTargetDir)
		if err != nil {
			return nil, err
		}
		imported = append(imported, "./"+path.Join(posixAssetRel, finalName))
	}

	return imported, nil
}

// SaveClipboardImage validates, atomically saves, and returns a POSIX relative path
// for a clipboard image payload inside <sessionDir>/<assetRelDir>.
func SaveClipboardImage(sessionDir string, assetRelDir string, imageBytes []byte, ext string, now time.Time) (string, error) {
	if len(imageBytes) == 0 || len(imageBytes) > MaxClipboardImageBytes {
		return "", fmt.Errorf("%w: clipboard image size %d outside (0, %d]", ErrUnsupportedMedia, len(imageBytes), MaxClipboardImageBytes)
	}

	normExt, err := normalizeClipboardExt(ext)
	if err != nil {
		return "", err
	}
	if !matchesClipboardImageMagic(normExt, imageBytes) {
		return "", fmt.Errorf("%w: image payload does not match %s magic bytes", ErrUnsupportedMedia, normExt)
	}

	canonSessionDir, err := resolveRootDir(sessionDir)
	if err != nil {
		return "", err
	}

	cleanAssetRel, posixAssetRel, err := validateAssetRelDir(assetRelDir)
	if err != nil {
		return "", err
	}

	targetDir, err := resolveContainedTarget(canonSessionDir, cleanAssetRel)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", fmt.Errorf("workspace: create asset dir %q: %w", targetDir, err)
	}

	resolvedTargetDir, err := filepath.EvalSymlinks(targetDir)
	if err != nil {
		return "", fmt.Errorf("workspace: resolve asset dir %q: %w", targetDir, err)
	}
	if !isWithinRoot(canonSessionDir, resolvedTargetDir, false) {
		return "", fmt.Errorf("%w: asset dir %q escapes session dir", ErrPathEscape, assetRelDir)
	}

	if now.IsZero() {
		now = time.Now()
	}
	stem := "paste-" + now.Format("20060102-150405")

	finalName, err := writeMediaBytesUnique(resolvedTargetDir, stem, normExt, imageBytes)
	if err != nil {
		return "", err
	}
	return "./" + path.Join(posixAssetRel, finalName), nil
}

func normalizeClipboardExt(ext string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(ext))
	if norm == "" {
		return "", fmt.Errorf("%w: empty clipboard image extension", ErrUnsupportedMedia)
	}
	if !strings.HasPrefix(norm, ".") {
		norm = "." + norm
	}
	if norm == ".jpeg" {
		norm = ".jpg"
	}
	switch norm {
	case ".png", ".jpg", ".webp", ".gif":
		return norm, nil
	default:
		return "", fmt.Errorf("%w: unsupported clipboard image extension %q", ErrUnsupportedMedia, ext)
	}
}

func matchesClipboardImageMagic(normExt string, b []byte) bool {
	switch normExt {
	case ".png":
		return len(b) >= 8 && bytes.Equal(b[:8], []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A})
	case ".jpg":
		return len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF
	case ".gif":
		return len(b) >= 6 && (bytes.Equal(b[:6], []byte("GIF87a")) || bytes.Equal(b[:6], []byte("GIF89a")))
	case ".webp":
		return len(b) >= 12 && bytes.Equal(b[0:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP"))
	default:
		return false
	}
}

func writeMediaBytesUnique(targetDir string, stem string, normExt string, data []byte) (string, error) {
	var dst *os.File
	var candidateName string
	var candidatePath string

	for n := 1; ; n++ {
		if n == 1 {
			candidateName = stem + normExt
		} else {
			candidateName = fmt.Sprintf("%s-%d%s", stem, n, normExt)
		}
		candidatePath = filepath.Join(targetDir, candidateName)

		f, openErr := os.OpenFile(candidatePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if openErr == nil {
			dst = f
			break
		}
		if errors.Is(openErr, os.ErrExist) {
			continue
		}
		return "", fmt.Errorf("workspace: create clipboard media %q: %w", candidatePath, openErr)
	}

	cleanupOnErr := true
	defer func() {
		if cleanupOnErr {
			_ = dst.Close()
			_ = os.Remove(candidatePath)
		}
	}()

	if _, err := io.Copy(dst, bytes.NewReader(data)); err != nil {
		return "", fmt.Errorf("workspace: write clipboard media %q: %w", candidatePath, err)
	}
	if err := dst.Sync(); err != nil {
		return "", fmt.Errorf("workspace: sync clipboard media %q: %w", candidatePath, err)
	}
	if err := dst.Close(); err != nil {
		return "", fmt.Errorf("workspace: close clipboard media %q: %w", candidatePath, err)
	}
	cleanupOnErr = false
	return candidateName, nil
}

func validateAssetRelDir(raw string) (osRel string, posixRel string, err error) {
	if strings.IndexByte(raw, 0) >= 0 {
		return "", "", fmt.Errorf("%w: null byte in assetRelDir", ErrInvalidName)
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "." {
		return "", "", fmt.Errorf("%w: assetRelDir must be a non-empty relative subdirectory", ErrInvalidName)
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) {
		return "", "", fmt.Errorf("%w: assetRelDir %q must be relative", ErrPathEscape, raw)
	}
	if filepath.VolumeName(trimmed) != "" || filepath.IsAbs(filepath.FromSlash(trimmed)) {
		return "", "", fmt.Errorf("%w: assetRelDir %q must be relative", ErrPathEscape, raw)
	}

	rawSegs := strings.FieldsFunc(trimmed, func(r rune) bool { return r == '/' || r == '\\' })
	cleanSegs := make([]string, 0, len(rawSegs))
	for _, seg := range rawSegs {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", "", fmt.Errorf("%w: assetRelDir %q must not escape via '..'", ErrPathEscape, raw)
		}
		cleanSegs = append(cleanSegs, seg)
	}
	if len(cleanSegs) == 0 {
		return "", "", fmt.Errorf("%w: assetRelDir %q must point to a subdirectory", ErrInvalidName, raw)
	}

	return filepath.Join(cleanSegs...), path.Join(cleanSegs...), nil
}

func validateSourceMediaFile(srcPath string) error {
	if strings.TrimSpace(srcPath) == "" || strings.IndexByte(srcPath, 0) >= 0 {
		return fmt.Errorf("%w: invalid source path %q", ErrUnsupportedMedia, srcPath)
	}

	base := filepath.Base(srcPath)
	ext := filepath.Ext(base)
	if _, ok := allowedMediaExtensions[strings.ToLower(ext)]; !ok {
		return fmt.Errorf("%w: unsupported extension %q for %q", ErrUnsupportedMedia, ext, srcPath)
	}
	if strings.TrimSuffix(base, ext) == "" {
		return fmt.Errorf("%w: empty filename stem for %q", ErrUnsupportedMedia, srcPath)
	}

	info, err := os.Stat(srcPath)
	if err != nil {
		return fmt.Errorf("%w: %q: %v", ErrUnsupportedMedia, srcPath, err)
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: %q is not a regular file", ErrUnsupportedMedia, srcPath)
	}
	return nil
}

func copyMediaUnique(srcPath string, targetDir string) (string, error) {
	base := filepath.Base(srcPath)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)

	src, err := os.Open(srcPath)
	if err != nil {
		return "", fmt.Errorf("%w: open %q: %v", ErrUnsupportedMedia, srcPath, err)
	}
	defer src.Close()

	var dst *os.File
	var candidateName string
	var candidatePath string

	for n := 1; ; n++ {
		if n == 1 {
			candidateName = base
		} else {
			candidateName = fmt.Sprintf("%s-%d%s", stem, n, ext)
		}
		candidatePath = filepath.Join(targetDir, candidateName)

		f, openErr := os.OpenFile(candidatePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if openErr == nil {
			dst = f
			break
		}
		if errors.Is(openErr, os.ErrExist) {
			continue
		}
		return "", fmt.Errorf("workspace: create destination media %q: %w", candidatePath, openErr)
	}

	cleanupOnErr := true
	defer func() {
		if cleanupOnErr {
			_ = dst.Close()
			_ = os.Remove(candidatePath)
		}
	}()

	if _, err := io.Copy(dst, src); err != nil {
		return "", fmt.Errorf("workspace: copy media %q to %q: %w", srcPath, candidatePath, err)
	}
	if err := dst.Sync(); err != nil {
		return "", fmt.Errorf("workspace: sync media %q: %w", candidatePath, err)
	}
	if err := dst.Close(); err != nil {
		return "", fmt.Errorf("workspace: close media %q: %w", candidatePath, err)
	}
	cleanupOnErr = false
	return candidateName, nil
}
