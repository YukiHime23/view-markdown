package assetserver

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// RoutePrefix is the HTTP path prefix where the local asset handler is mounted.
const RoutePrefix = "/__local_asset__"

// SessionRootResolver resolves the ordered list of allowed root directories for an
// active document session. roots[0] is the document's parent directory (docDir),
// and subsequent entries may include registered workspace root directories.
type SessionRootResolver interface {
	AllowedRootsForSession(sessionID string) ([]string, bool)
}

var allowedImageContentTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".gif":  "image/gif",
	".svg":  "image/svg+xml; charset=utf-8",
	".avif": "image/avif",
	".bmp":  "image/bmp",
}

// NewHandler returns an http.Handler that safely serves local image assets for
// active document sessions with strict path traversal and SVG XSS protections.
func NewHandler(resolver SessionRootResolver) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Step 1: Method & Required Query Params.
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			http.Error(w, "invalid query parameters", http.StatusBadRequest)
			return
		}
		sessionID := query.Get("session")
		rel := query.Get("rel")
		if sessionID == "" || rel == "" {
			http.Error(w, "missing required session or rel parameter", http.StatusBadRequest)
			return
		}

		// Step 2: Lexical & Extension Guard (403 Forbidden).
		if !isSafeRelSyntax(rel) {
			http.Error(w, "forbidden asset path", http.StatusForbidden)
			return
		}
		relSlash := strings.ReplaceAll(rel, "\\", "/")
		ext := strings.ToLower(filepath.Ext(filepath.FromSlash(relSlash)))
		contentType, extAllowed := allowedImageContentTypes[ext]
		if !extAllowed {
			http.Error(w, "forbidden asset extension", http.StatusForbidden)
			return
		}

		// Step 3: Session Lookup (404 Not Found).
		if resolver == nil {
			http.Error(w, "session not found", http.StatusNotFound)
			return
		}
		rawRoots, ok := resolver.AllowedRootsForSession(sessionID)
		if !ok || len(rawRoots) == 0 {
			http.Error(w, "session not found", http.StatusNotFound)
			return
		}
		roots := normalizeRoots(rawRoots)
		if len(roots) == 0 {
			http.Error(w, "session not found", http.StatusNotFound)
			return
		}

		// Step 4: Lexical Containment (403 Forbidden).
		relFS := filepath.FromSlash(relSlash)
		candidate := filepath.Clean(filepath.Join(roots[0], relFS))
		if !isContainedInAny(roots, candidate, false) {
			http.Error(w, "asset path outside allowed roots", http.StatusForbidden)
			return
		}

		// Step 5: Symlink Escape, Existence & Hardened Response.
		resolvedRoots := resolveRoots(roots)
		resolved, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				if ancestorEscapes(candidate, roots, resolvedRoots) {
					http.Error(w, "asset path escapes allowed roots", http.StatusForbidden)
					return
				}
				http.Error(w, "asset not found", http.StatusNotFound)
				return
			}
			http.Error(w, "forbidden asset path", http.StatusForbidden)
			return
		}

		if !isContainedInAny(resolvedRoots, resolved, false) {
			http.Error(w, "asset path escapes allowed roots", http.StatusForbidden)
			return
		}

		f, err := os.Open(resolved)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				http.Error(w, "asset not found", http.StatusNotFound)
				return
			}
			http.Error(w, "forbidden asset path", http.StatusForbidden)
			return
		}
		defer f.Close()

		info, err := f.Stat()
		if err != nil {
			http.Error(w, "forbidden asset path", http.StatusForbidden)
			return
		}
		if info.IsDir() || !info.Mode().IsRegular() {
			http.Error(w, "forbidden non-regular asset", http.StatusForbidden)
			return
		}

		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", contentType)
		if ext == ".svg" {
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
		}

		http.ServeContent(w, r, info.Name(), info.ModTime(), f)
	})
}

func isSafeRelSyntax(rel string) bool {
	if strings.ContainsRune(rel, '\x00') {
		return false
	}
	if strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "\\") {
		return false
	}
	if strings.HasPrefix(rel, "//") || strings.HasPrefix(rel, "\\\\") {
		return false
	}
	if filepath.VolumeName(rel) != "" {
		return false
	}
	// Guard against Windows drive prefix even when running on non-Windows hosts.
	if len(rel) >= 2 && rel[1] == ':' {
		return false
	}
	if filepath.IsAbs(rel) {
		return false
	}
	return true
}

func normalizeRoots(rawRoots []string) []string {
	out := make([]string, 0, len(rawRoots))
	for _, r := range rawRoots {
		if strings.TrimSpace(r) == "" {
			continue
		}
		cleaned := filepath.Clean(r)
		if !filepath.IsAbs(cleaned) {
			if abs, err := filepath.Abs(cleaned); err == nil {
				cleaned = abs
			}
		}
		out = append(out, cleaned)
	}
	return out
}

func resolveRoots(roots []string) []string {
	resolved := make([]string, 0, len(roots))
	for _, r := range roots {
		if eval, err := filepath.EvalSymlinks(r); err == nil {
			resolved = append(resolved, filepath.Clean(eval))
		} else {
			resolved = append(resolved, filepath.Clean(r))
		}
	}
	return resolved
}

func isContainedInAny(roots []string, target string, allowExactRoot bool) bool {
	for _, root := range roots {
		if isContained(root, target, allowExactRoot) {
			return true
		}
	}
	return false
}

func isContained(root, target string, allowExactRoot bool) bool {
	cleanRoot := filepath.Clean(root)
	cleanTarget := filepath.Clean(target)

	if !strings.EqualFold(filepath.VolumeName(cleanRoot), filepath.VolumeName(cleanTarget)) {
		return false
	}

	rel, err := filepath.Rel(cleanRoot, cleanTarget)
	if err != nil {
		return false
	}
	if rel == "." {
		return allowExactRoot
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

func ancestorEscapes(candidate string, roots, resolvedRoots []string) bool {
	cur := candidate
	for {
		if !isContainedInAny(roots, cur, true) {
			return false
		}

		// Check broken symlinks explicitly so a dangling symlink escaping root returns 403.
		if linfo, lerr := os.Lstat(cur); lerr == nil && linfo.Mode()&os.ModeSymlink != 0 {
			if target, rerr := os.Readlink(cur); rerr == nil {
				if !filepath.IsAbs(target) {
					target = filepath.Join(filepath.Dir(cur), target)
				}
				target = filepath.Clean(target)
				if !isContainedInAny(roots, target, true) && !isContainedInAny(resolvedRoots, target, true) {
					return true
				}
			}
		}

		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			return !isContainedInAny(resolvedRoots, resolved, true)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return true
		}
		cur = parent
	}
}
