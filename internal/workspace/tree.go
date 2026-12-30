package workspace

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

var (
	// ErrPathEscape indicates a path attempts to escape the workspace or session root boundary.
	ErrPathEscape = errors.New("workspace: path escapes root boundary")

	// ErrUnsupportedMedia indicates a dropped media file is missing, unreadable, or has an unsupported extension.
	ErrUnsupportedMedia = errors.New("workspace: unsupported or missing media file")

	// ErrAlreadyExists indicates the destination file already exists.
	ErrAlreadyExists = errors.New("workspace: target already exists")

	// ErrNotFound indicates the requested file or root directory does not exist.
	ErrNotFound = errors.New("workspace: target not found")

	// ErrInvalidName indicates an empty, malformed, or disallowed file or directory name.
	ErrInvalidName = errors.New("workspace: invalid file or directory name")
)

// FileTreeNode represents a directory or Markdown file within a workspace tree.
type FileTreeNode struct {
	Name     string         `json:"name"`
	RelPath  string         `json:"relPath"` // POSIX slash relative path from root ("" for root)
	AbsPath  string         `json:"absPath"`
	IsDir    bool           `json:"isDir"`
	Children []FileTreeNode `json:"children,omitempty"`
}

var ignoredDirNames = map[string]struct{}{
	".git":         {},
	"node_modules": {},
	".venv":        {},
	".dev-state":   {},
	".smoke-state": {},
	"dist":         {},
	"build":        {},
}

// ScanTree walks rootDir and returns a hierarchical tree of Markdown (.md, .markdown) files.
// Hidden/noise directories (.git, node_modules, .venv, .dev-state, .smoke-state, dist, build,
// and dot-directories except root) are skipped. When filter is non-empty, files are matched
// case-insensitively by substring or fuzzy subsequence against RelPath/Name and empty directories are pruned.
func ScanTree(rootDir string, filter string) (*FileTreeNode, error) {
	canonRoot, err := resolveRootDir(rootDir)
	if err != nil {
		return nil, err
	}

	normFilter := strings.TrimSpace(filter)
	visited := map[string]bool{
		canonicalKey(canonRoot): true,
	}

	children, err := scanDir(canonRoot, canonRoot, "", normFilter, visited)
	if err != nil {
		return nil, err
	}

	return &FileTreeNode{
		Name:     filepath.Base(canonRoot),
		RelPath:  "",
		AbsPath:  canonRoot,
		IsDir:    true,
		Children: children,
	}, nil
}

func scanDir(canonRoot, currentAbs, currentRel, filter string, visited map[string]bool) ([]FileTreeNode, error) {
	entries, err := os.ReadDir(currentAbs)
	if err != nil {
		return nil, fmt.Errorf("workspace: read dir %q: %w", currentAbs, err)
	}

	var nodes []FileTreeNode
	for _, entry := range entries {
		name := entry.Name()
		entryAbs := filepath.Join(currentAbs, name)
		entryRel := name
		if currentRel != "" {
			entryRel = path.Join(currentRel, name)
		}

		isDir := entry.IsDir()
		resolvedAbs := entryAbs

		if entry.Type()&os.ModeSymlink != 0 {
			resolved, err := filepath.EvalSymlinks(entryAbs)
			if err != nil {
				// Skip broken or unreadable symlinks.
				continue
			}
			if !isWithinRoot(canonRoot, resolved, false) {
				// Never follow symlinks escaping the workspace root.
				continue
			}
			info, err := os.Stat(resolved)
			if err != nil {
				continue
			}
			isDir = info.IsDir()
			resolvedAbs = resolved
		}

		if isDir {
			if isIgnoredDir(name) {
				continue
			}
			key := canonicalKey(resolvedAbs)
			if visited[key] {
				// Prevent symlink directory cycles.
				continue
			}
			visited[key] = true
			subChildren, err := scanDir(canonRoot, resolvedAbs, entryRel, filter, visited)
			delete(visited, key)
			if err != nil {
				return nil, err
			}
			if filter != "" && len(subChildren) == 0 {
				continue
			}
			nodes = append(nodes, FileTreeNode{
				Name:     name,
				RelPath:  entryRel,
				AbsPath:  resolvedAbs,
				IsDir:    true,
				Children: subChildren,
			})
			continue
		}

		if !isMarkdownFile(name) {
			continue
		}
		if filter != "" && !matchesFilter(entryRel, name, filter) {
			continue
		}

		nodes = append(nodes, FileTreeNode{
			Name:    name,
			RelPath: entryRel,
			AbsPath: resolvedAbs,
			IsDir:   false,
		})
	}

	sortTreeNodes(nodes)
	return nodes, nil
}

func sortTreeNodes(nodes []FileTreeNode) {
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].IsDir != nodes[j].IsDir {
			return nodes[i].IsDir
		}
		li := strings.ToLower(nodes[i].Name)
		lj := strings.ToLower(nodes[j].Name)
		if li != lj {
			return li < lj
		}
		return nodes[i].Name < nodes[j].Name
	})
}

func isIgnoredDir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	_, ignored := ignoredDirNames[strings.ToLower(name)]
	return ignored
}

func isMarkdownFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".md" || ext == ".markdown"
}

func matchesFilter(relPath, name, filter string) bool {
	q := strings.ToLower(filter)
	relLower := strings.ToLower(relPath)
	nameLower := strings.ToLower(name)

	if strings.Contains(relLower, q) || strings.Contains(nameLower, q) {
		return true
	}
	qRunes := []rune(q)
	return isSubsequence(qRunes, []rune(nameLower)) || isSubsequence(qRunes, []rune(relLower))
}

func isSubsequence(needle, haystack []rune) bool {
	if len(needle) == 0 {
		return true
	}
	ni := 0
	for _, r := range haystack {
		if unicode.ToLower(r) == unicode.ToLower(needle[ni]) {
			ni++
			if ni == len(needle) {
				return true
			}
		}
	}
	return false
}

// CreateMarkdownFile safely creates a new Markdown file at relPath inside rootDir,
// creating parent directories if needed. If relPath lacks a .md/.markdown extension,
// ".md" is appended. Returns the canonical absolute path of the newly created file.
func CreateMarkdownFile(rootDir string, relPath string) (string, error) {
	canonRoot, err := resolveRootDir(rootDir)
	if err != nil {
		return "", err
	}

	normalizedRel, err := normalizeAndValidateRelPath(relPath)
	if err != nil {
		return "", err
	}

	base := filepath.Base(normalizedRel)
	ext := strings.ToLower(filepath.Ext(base))
	if ext == ".md" || ext == ".markdown" {
		if strings.TrimSuffix(base, filepath.Ext(base)) == "" {
			return "", fmt.Errorf("%w: empty markdown filename %q", ErrInvalidName, relPath)
		}
	} else {
		normalizedRel += ".md"
	}

	targetPath, err := resolveContainedTarget(canonRoot, normalizedRel)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return "", fmt.Errorf("workspace: create parent dirs: %w", err)
	}

	f, err := os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("%w: %s", ErrAlreadyExists, relPath)
		}
		return "", fmt.Errorf("workspace: create file: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("workspace: close created file: %w", err)
	}

	if resolved, err := filepath.EvalSymlinks(targetPath); err == nil {
		return resolved, nil
	}
	return targetPath, nil
}

// RenameFile safely moves or renames an existing regular file from oldRelPath to newRelPath
// inside rootDir, verifying path and symlink containment for both paths.
func RenameFile(rootDir string, oldRelPath string, newRelPath string) (string, error) {
	canonRoot, err := resolveRootDir(rootDir)
	if err != nil {
		return "", err
	}

	oldNorm, err := normalizeAndValidateRelPath(oldRelPath)
	if err != nil {
		return "", err
	}
	newNorm, err := normalizeAndValidateRelPath(newRelPath)
	if err != nil {
		return "", err
	}

	oldTarget, err := resolveContainedParentAndLeaf(canonRoot, oldNorm)
	if err != nil {
		return "", err
	}
	newTarget, err := resolveContainedParentAndLeaf(canonRoot, newNorm)
	if err != nil {
		return "", err
	}

	oldLstat, err := os.Lstat(oldTarget)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%w: %s", ErrNotFound, oldRelPath)
		}
		return "", fmt.Errorf("workspace: stat source: %w", err)
	}
	if oldLstat.IsDir() {
		return "", fmt.Errorf("%w: source %q is a directory", ErrInvalidName, oldRelPath)
	}
	if oldLstat.Mode()&os.ModeSymlink != 0 {
		resolvedOld, err := filepath.EvalSymlinks(oldTarget)
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrPathEscape, err)
		}
		if !isWithinRoot(canonRoot, resolvedOld, false) {
			return "", fmt.Errorf("%w: symlink escapes root", ErrPathEscape)
		}
		oldStat, err := os.Stat(resolvedOld)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return "", fmt.Errorf("%w: %s", ErrNotFound, oldRelPath)
			}
			return "", fmt.Errorf("workspace: stat source target: %w", err)
		}
		if oldStat.IsDir() {
			return "", fmt.Errorf("%w: source %q is a directory", ErrInvalidName, oldRelPath)
		}
	}

	if newLstat, err := os.Lstat(newTarget); err == nil {
		if newLstat.Mode()&os.ModeSymlink != 0 {
			resolvedNew, evalErr := filepath.EvalSymlinks(newTarget)
			if evalErr != nil || !isWithinRoot(canonRoot, resolvedNew, false) {
				return "", fmt.Errorf("%w: destination symlink escapes root", ErrPathEscape)
			}
		}
		// On case-insensitive filesystems (e.g. Windows), allow case-only renames of the same file.
		if !os.SameFile(oldLstat, newLstat) {
			return "", fmt.Errorf("%w: %s", ErrAlreadyExists, newRelPath)
		}
		oldDiskBase := filepath.Base(oldTarget)
		if oldLstat.Mode()&os.ModeSymlink == 0 {
			if resolvedDiskOld, evalErr := filepath.EvalSymlinks(oldTarget); evalErr == nil {
				oldDiskBase = filepath.Base(resolvedDiskOld)
			}
		}
		newBase := filepath.Base(newTarget)
		if (oldDiskBase == newBase || filepath.Base(oldNorm) == newBase) && sameCleanPath(filepath.Dir(oldTarget), filepath.Dir(newTarget)) {
			return "", fmt.Errorf("%w: %s", ErrAlreadyExists, newRelPath)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("workspace: stat destination: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(newTarget), 0o755); err != nil {
		return "", fmt.Errorf("workspace: create destination parent dirs: %w", err)
	}

	if err := os.Rename(oldTarget, newTarget); err != nil {
		return "", fmt.Errorf("workspace: rename file: %w", err)
	}

	if resolvedParent, err := filepath.EvalSymlinks(filepath.Dir(newTarget)); err == nil {
		return filepath.Join(resolvedParent, filepath.Base(newTarget)), nil
	}
	return newTarget, nil
}

// DeleteFileWithTrash safely moves a regular file at relPath inside rootDir to
// Trash using mover (defaults to OSTrashMover if nil).
// Rejects deleting rootDir itself, directories, path traversals, or symlink escapes.
func DeleteFileWithTrash(rootDir string, relPath string, mover TrashMover) error {
	if mover == nil {
		mover = OSTrashMover{}
	}

	canonRoot, err := resolveRootDir(rootDir)
	if err != nil {
		return err
	}

	normRel, err := normalizeAndValidateRelPath(relPath)
	if err != nil {
		return err
	}

	target, err := resolveContainedTarget(canonRoot, normRel)
	if err != nil {
		return err
	}

	info, err := os.Lstat(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %s", ErrNotFound, relPath)
		}
		return fmt.Errorf("workspace: stat target: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("%w: cannot delete directory %q", ErrInvalidName, relPath)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		resolved, err := filepath.EvalSymlinks(target)
		if err != nil || !isWithinRoot(canonRoot, resolved, false) {
			return fmt.Errorf("%w: symlink escapes root", ErrPathEscape)
		}
	}

	if err := mover.MoveToTrash(target); err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, ErrNotFound) {
			return fmt.Errorf("%w: %s", ErrNotFound, relPath)
		}
		return fmt.Errorf("workspace: move file to trash: %w", err)
	}
	return nil
}

// DeleteFile safely moves a regular file at relPath inside rootDir to the OS Recycle Bin / Trash.
func DeleteFile(rootDir string, relPath string) error {
	return DeleteFileWithTrash(rootDir, relPath, OSTrashMover{})
}

func resolveRootDir(rootDir string) (string, error) {
	if strings.TrimSpace(rootDir) == "" || strings.IndexByte(rootDir, 0) >= 0 {
		return "", fmt.Errorf("%w: empty or invalid root directory", ErrInvalidName)
	}
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", fmt.Errorf("workspace: abs root: %w", err)
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%w: root directory %q", ErrNotFound, rootDir)
		}
		return "", fmt.Errorf("workspace: stat root: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%w: root %q is not a directory", ErrInvalidName, rootDir)
	}
	canonRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return "", fmt.Errorf("workspace: resolve root symlinks: %w", err)
	}
	return canonRoot, nil
}

func normalizeAndValidateRelPath(relPath string) (string, error) {
	if strings.IndexByte(relPath, 0) >= 0 {
		return "", fmt.Errorf("%w: null byte in path", ErrInvalidName)
	}
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" || trimmed == "." {
		return "", fmt.Errorf("%w: empty relative path", ErrInvalidName)
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) {
		return "", fmt.Errorf("%w: absolute path %q not allowed", ErrPathEscape, relPath)
	}
	if filepath.VolumeName(trimmed) != "" || filepath.IsAbs(filepath.FromSlash(trimmed)) {
		return "", fmt.Errorf("%w: absolute path %q not allowed", ErrPathEscape, relPath)
	}
	if strings.HasSuffix(trimmed, "/") || strings.HasSuffix(trimmed, `\`) {
		return "", fmt.Errorf("%w: trailing separator in file path %q", ErrInvalidName, relPath)
	}

	rawSegs := strings.FieldsFunc(trimmed, func(r rune) bool { return r == '/' || r == '\\' })
	if len(rawSegs) == 0 {
		return "", fmt.Errorf("%w: empty relative path", ErrInvalidName)
	}
	cleanSegs := make([]string, 0, len(rawSegs))
	for _, seg := range rawSegs {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", fmt.Errorf("%w: path traversal '..' in %q", ErrPathEscape, relPath)
		}
		cleanSegs = append(cleanSegs, seg)
	}
	if len(cleanSegs) == 0 {
		return "", fmt.Errorf("%w: path resolves to root", ErrInvalidName)
	}
	return filepath.Join(cleanSegs...), nil
}

// resolveContainedParentAndLeaf resolves the parent directory of cleanRel via
// resolveContainedTarget (checking ancestor symlink containment) while preserving
// the caller's exact leaf filename casing (required for case-only renames on Windows).
func resolveContainedParentAndLeaf(canonRoot string, cleanRel string) (string, error) {
	parentRel := filepath.Dir(cleanRel)
	leaf := filepath.Base(cleanRel)

	resolvedParent := canonRoot
	if parentRel != "." {
		var err error
		resolvedParent, err = resolveContainedTarget(canonRoot, parentRel)
		if err != nil {
			return "", err
		}
	}

	joined := filepath.Join(resolvedParent, leaf)
	if !isWithinRoot(canonRoot, joined, false) {
		return "", fmt.Errorf("%w: %q escapes root", ErrPathEscape, cleanRel)
	}
	return joined, nil
}

// resolveContainedTarget resolves canonRoot + cleanRel and checks symlink containment
// on the target itself (if it exists) or on the nearest existing ancestor directory.
func resolveContainedTarget(canonRoot string, cleanRel string) (string, error) {
	candidate := filepath.Join(canonRoot, cleanRel)

	// Walk upward to find the nearest existing path component via Lstat.
	curr := candidate
	var missing []string
	for {
		info, err := os.Lstat(curr)
		if err == nil {
			resolved, evalErr := filepath.EvalSymlinks(curr)
			if evalErr != nil {
				return "", fmt.Errorf("%w: cannot resolve symlink %q: %v", ErrPathEscape, curr, evalErr)
			}
			allowEqual := len(missing) > 0 && sameCleanPath(curr, canonRoot)
			if !isWithinRoot(canonRoot, resolved, allowEqual) {
				return "", fmt.Errorf("%w: %q escapes root", ErrPathEscape, cleanRel)
			}
			// If curr itself is a symlink to a file, ensure resolved target is inside root.
			if info.Mode()&os.ModeSymlink != 0 && len(missing) == 0 {
				if !isWithinRoot(canonRoot, resolved, false) {
					return "", fmt.Errorf("%w: symlink %q escapes root", ErrPathEscape, cleanRel)
				}
			}
			parts := make([]string, 0, len(missing)+1)
			parts = append(parts, resolved)
			for i := len(missing) - 1; i >= 0; i-- {
				parts = append(parts, missing[i])
			}
			joined := filepath.Join(parts...)
			if !isWithinRoot(canonRoot, joined, false) {
				return "", fmt.Errorf("%w: %q escapes root", ErrPathEscape, cleanRel)
			}
			return joined, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("workspace: lstat %q: %w", curr, err)
		}

		parent := filepath.Dir(curr)
		if parent == curr {
			return "", fmt.Errorf("%w: no existing ancestor for %q", ErrPathEscape, cleanRel)
		}
		missing = append(missing, filepath.Base(curr))
		curr = parent
	}
}

func isWithinRoot(canonRoot, candidate string, allowEqual bool) bool {
	rel, err := filepath.Rel(canonRoot, candidate)
	if err != nil {
		return false
	}
	if rel == "." {
		return allowEqual
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

func sameCleanPath(a, b string) bool {
	return canonicalKey(filepath.Clean(a)) == canonicalKey(filepath.Clean(b))
}

func canonicalKey(p string) string {
	// Normalize case for map keys on Windows while preserving exact path elsewhere.
	if os.PathSeparator == '\\' {
		return strings.ToLower(filepath.Clean(p))
	}
	return filepath.Clean(p)
}
