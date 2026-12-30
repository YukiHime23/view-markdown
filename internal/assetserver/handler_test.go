package assetserver_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/antigravity/mdui/internal/assetserver"
)

type stubRootResolver struct {
	roots map[string][]string
}

func (s stubRootResolver) AllowedRootsForSession(sessionID string) ([]string, bool) {
	r, ok := s.roots[sessionID]
	return r, ok
}

func buildAssetURL(sessionID, rel string) string {
	v := url.Values{}
	if sessionID != "" {
		v.Set("session", sessionID)
	}
	if rel != "" {
		v.Set("rel", rel)
	}
	return assetserver.RoutePrefix + "?" + v.Encode()
}

func TestHandler_ValidImagesAndHeaders(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	assetsDir := filepath.Join(root, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatalf("mkdir assets: %v", err)
	}

	cases := []struct {
		name        string
		relPath     string
		diskRelPath string
		payload     []byte
		wantType    string
		wantCSP     string
	}{
		{
			name:        "png",
			relPath:     "assets/diagram.png",
			diskRelPath: filepath.Join("assets", "diagram.png"),
			payload:     []byte("\x89PNG\r\n\x1a\nfake-png"),
			wantType:    "image/png",
		},
		{
			name:        "uppercase jpg",
			relPath:     "./assets/PHOTO.JPG",
			diskRelPath: filepath.Join("assets", "PHOTO.JPG"),
			payload:     []byte("fake-jpg"),
			wantType:    "image/jpeg",
		},
		{
			name:        "jpeg",
			relPath:     "assets/photo.jpeg",
			diskRelPath: filepath.Join("assets", "photo.jpeg"),
			payload:     []byte("fake-jpeg"),
			wantType:    "image/jpeg",
		},
		{
			name:        "webp",
			relPath:     "assets/pic.webp",
			diskRelPath: filepath.Join("assets", "pic.webp"),
			payload:     []byte("RIFFfakeWEBP"),
			wantType:    "image/webp",
		},
		{
			name:        "gif",
			relPath:     "assets/anim.gif",
			diskRelPath: filepath.Join("assets", "anim.gif"),
			payload:     []byte("GIF89a"),
			wantType:    "image/gif",
		},
		{
			name:        "avif",
			relPath:     "assets/hero.avif",
			diskRelPath: filepath.Join("assets", "hero.avif"),
			payload:     []byte("fake-avif"),
			wantType:    "image/avif",
		},
		{
			name:        "bmp",
			relPath:     "assets/icon.bmp",
			diskRelPath: filepath.Join("assets", "icon.bmp"),
			payload:     []byte("BMfake"),
			wantType:    "image/bmp",
		},
		{
			name:        "vietnamese utf8 and spaces",
			relPath:     "assets/ảnh chụp màn hình đẹp.png",
			diskRelPath: filepath.Join("assets", "ảnh chụp màn hình đẹp.png"),
			payload:     []byte("vn-utf8-png"),
			wantType:    "image/png",
		},
		{
			name:        "svg with strict csp",
			relPath:     "assets/vector.svg",
			diskRelPath: filepath.Join("assets", "vector.svg"),
			payload:     []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
			wantType:    "image/svg+xml; charset=utf-8",
			wantCSP:     "default-src 'none'; style-src 'unsafe-inline'; sandbox",
		},
	}

	for _, tc := range cases {
		full := filepath.Join(root, tc.diskRelPath)
		if err := os.WriteFile(full, tc.payload, 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}

	h := assetserver.NewHandler(stubRootResolver{
		roots: map[string][]string{"s1": {root}},
	})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, buildAssetURL("s1", tc.relPath), nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			res := rec.Result()
			defer res.Body.Close()

			if res.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body=%q)", res.StatusCode, rec.Body.String())
			}
			if got := res.Header.Get("Content-Type"); got != tc.wantType {
				t.Errorf("Content-Type = %q, want %q", got, tc.wantType)
			}
			if got := res.Header.Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
			}
			if got := res.Header.Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			if got := res.Header.Get("Content-Security-Policy"); got != tc.wantCSP {
				t.Errorf("Content-Security-Policy = %q, want %q", got, tc.wantCSP)
			}
			if !bytes.Equal(rec.Body.Bytes(), tc.payload) {
				t.Errorf("body mismatch: got %q, want %q", rec.Body.Bytes(), tc.payload)
			}
		})
	}

	t.Run("vietnamese space percent20 encoded", func(t *testing.T) {
		rawURL := assetserver.RoutePrefix + "?session=s1&rel=assets%2F%E1%BA%A3nh%20ch%E1%BB%A5p%20m%C3%A0n%20h%C3%ACnh%20%C4%91%E1%BA%B9p.png"
		req := httptest.NewRequest(http.MethodGet, rawURL, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got := rec.Body.String(); got != "vn-utf8-png" {
			t.Fatalf("body = %q, want vn-utf8-png", got)
		}
	})

	t.Run("HEAD request returns headers with empty body", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodHead, buildAssetURL("s1", "assets/vector.svg"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("HEAD body len = %d, want 0", rec.Body.Len())
		}
		if got := rec.Header().Get("Content-Security-Policy"); got != "default-src 'none'; style-src 'unsafe-inline'; sandbox" {
			t.Errorf("CSP = %q", got)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
		}
	})
}

func TestHandler_MethodAndQueryValidation(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	h := assetserver.NewHandler(stubRootResolver{
		roots: map[string][]string{"s1": {root}},
	})

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		req := httptest.NewRequest(method, buildAssetURL("s1", "a.png"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("method %s: status = %d, want 405", method, rec.Code)
		}
	}

	// Non-GET/HEAD still returns 405 even when query params are missing (Step 1 before query check).
	req405 := httptest.NewRequest(http.MethodPost, assetserver.RoutePrefix, nil)
	rec405 := httptest.NewRecorder()
	h.ServeHTTP(rec405, req405)
	if rec405.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST without params: status = %d, want 405", rec405.Code)
	}

	badQueryCases := []struct {
		name   string
		rawURL string
	}{
		{"missing both", assetserver.RoutePrefix},
		{"missing rel", assetserver.RoutePrefix + "?session=s1"},
		{"empty rel", assetserver.RoutePrefix + "?session=s1&rel="},
		{"missing session", assetserver.RoutePrefix + "?rel=a.png"},
		{"empty session", assetserver.RoutePrefix + "?session=&rel=a.png"},
		{"invalid percent encoding", assetserver.RoutePrefix + "?session=s1&rel=%ZZ.png"},
	}

	for _, tc := range badQueryCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.rawURL, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("%s: status = %d, want 400", tc.name, rec.Code)
			}
		})
	}
}

func TestHandler_SecurityGuardsAndEvaluationOrder(t *testing.T) {
	t.Parallel()

	workspace := t.TempDir()
	docDir := filepath.Join(workspace, "docs")
	sharedDir := filepath.Join(workspace, "shared")
	outsideDir := t.TempDir()
	if err := os.MkdirAll(docDir, 0o755); err != nil {
		t.Fatalf("mkdir docDir: %v", err)
	}
	if err := os.MkdirAll(sharedDir, 0o755); err != nil {
		t.Fatalf("mkdir sharedDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sharedDir, "shared.webp"), []byte("shared-webp"), 0o644); err != nil {
		t.Fatalf("write shared.webp: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outsideDir, "secret.png"), []byte("secret"), 0o644); err != nil {
		t.Fatalf("write secret.png: %v", err)
	}
	// Directory masquerading with an image extension.
	if err := os.MkdirAll(filepath.Join(docDir, "subdir.png"), 0o755); err != nil {
		t.Fatalf("mkdir subdir.png: %v", err)
	}

	h := assetserver.NewHandler(stubRootResolver{
		roots: map[string][]string{
			"doc-only":  {docDir},
			"workspace": {docDir, workspace},
		},
	})

	t.Run("workspace sibling allowed via roots[1]", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, buildAssetURL("workspace", "../shared/shared.webp"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body=%q)", rec.Code, rec.Body.String())
		}
		if rec.Body.String() != "shared-webp" {
			t.Fatalf("body = %q, want shared-webp", rec.Body.String())
		}
	})

	forbiddenCases := []struct {
		name      string
		sessionID string
		rawRel    string
	}{
		// Step 2 lexical/extension checks run even if session is unknown.
		{"traversal without image ext unknown session", "unknown", "../../../../etc/passwd"},
		{"traversal without image ext valid session", "doc-only", "../../../../etc/passwd"},
		{"leading slash", "doc-only", "/etc/passwd.png"},
		{"leading backslash", "doc-only", `\Windows\win.png`},
		{"UNC forward slash", "doc-only", "//server/share/a.png"},
		{"UNC backslash", "doc-only", `\\server\share\a.png`},
		{"windows drive backslash", "doc-only", `C:\Users\Admin\a.png`},
		{"windows drive forward slash", "doc-only", "c:/Users/Admin/a.png"},
		{"windows drive relative", "doc-only", "D:a.png"},
		{"null byte", "doc-only", "a.png\x00.jpg"},
		{"disallowed exe", "doc-only", "payload.exe"},
		{"disallowed md", "doc-only", "notes.md"},
		{"disallowed html", "doc-only", "page.html"},
		{"disallowed js", "doc-only", "script.js"},
		{"no extension", "doc-only", "README"},
		{"trailing slash", "doc-only", "a.png/"},
		{"trailing dot", "doc-only", "a.png."},

		// Step 4 lexical containment against AllowedRoots.
		{"traversal png outside doc-only", "doc-only", "../../../../etc/passwd.png"},
		{"traversal backslash outside doc-only", "doc-only", `..\..\outside.png`},
		{"traversal outside workspace", "workspace", "../../outside.png"},
		{"traversal nested escape", "doc-only", "sub/../../escape.png"},

		// Step 5 non-regular directory with image extension.
		{"directory with .png suffix", "doc-only", "subdir.png"},
	}

	for _, tc := range forbiddenCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, buildAssetURL(tc.sessionID, tc.rawRel), nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s (%q): status = %d, want 403", tc.name, tc.rawRel, rec.Code)
			}
		})
	}

	t.Run("unknown session with valid rel returns 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, buildAssetURL("nonexistent-session", "assets/img.png"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("nil resolver returns 404", func(t *testing.T) {
		nilHandler := assetserver.NewHandler(nil)
		req := httptest.NewRequest(http.MethodGet, buildAssetURL("s1", "assets/img.png"), nil)
		rec := httptest.NewRecorder()
		nilHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("missing file inside root returns 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, buildAssetURL("doc-only", "missing/photo.png"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("prefix collision directory outside root returns 403", func(t *testing.T) {
		parent := t.TempDir()
		rootA := filepath.Join(parent, "proj")
		rootB := filepath.Join(parent, "proj2")
		if err := os.MkdirAll(rootA, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(rootB, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(rootB, "leak.png"), []byte("leak"), 0o644); err != nil {
			t.Fatal(err)
		}

		prefixHandler := assetserver.NewHandler(stubRootResolver{
			roots: map[string][]string{"s1": {rootA}},
		})
		req := httptest.NewRequest(http.MethodGet, buildAssetURL("s1", "../proj2/leak.png"), nil)
		rec := httptest.NewRecorder()
		prefixHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})
}

func TestHandler_SymlinkEscapeAndInternalSymlink(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outside := t.TempDir()

	outsideFile := filepath.Join(outside, "secret.png")
	if err := os.WriteFile(outsideFile, []byte("outside-secret"), 0o644); err != nil {
		t.Fatalf("write outsideFile: %v", err)
	}
	insideReal := filepath.Join(root, "real.png")
	if err := os.WriteFile(insideReal, []byte("inside-real"), 0o644); err != nil {
		t.Fatalf("write insideReal: %v", err)
	}

	// Attempt to create symlinks; on Windows without Developer Mode/admin privilege, skip gracefully.
	fileLink := filepath.Join(root, "escape-file.png")
	if err := os.Symlink(outsideFile, fileLink); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("skipping symlink test on Windows without symlink privilege: %v", err)
		}
		t.Fatalf("symlink file: %v", err)
	}

	dirLink := filepath.Join(root, "escape-dir")
	if err := os.Symlink(outside, dirLink); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("skipping dir symlink test on Windows without symlink privilege: %v", err)
		}
		t.Fatalf("symlink dir: %v", err)
	}

	brokenLink := filepath.Join(root, "broken-escape.png")
	if err := os.Symlink(filepath.Join(outside, "does-not-exist.png"), brokenLink); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("skipping broken symlink test on Windows without symlink privilege: %v", err)
		}
		t.Fatalf("symlink broken: %v", err)
	}

	internalLink := filepath.Join(root, "internal-alias.png")
	if err := os.Symlink(insideReal, internalLink); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("skipping internal symlink test on Windows without symlink privilege: %v", err)
		}
		t.Fatalf("symlink internal: %v", err)
	}

	h := assetserver.NewHandler(stubRootResolver{
		roots: map[string][]string{"s1": {root}},
	})

	t.Run("file symlink escaping root returns 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, buildAssetURL("s1", "escape-file.png"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("dir symlink existing target escaping root returns 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, buildAssetURL("s1", "escape-dir/secret.png"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("dir symlink missing target escaping root returns 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, buildAssetURL("s1", "escape-dir/sub/missing.png"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("broken symlink pointing outside root returns 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, buildAssetURL("s1", "broken-escape.png"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("internal symlink within root returns 200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, buildAssetURL("s1", "internal-alias.png"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if rec.Body.String() != "inside-real" {
			t.Fatalf("body = %q, want inside-real", rec.Body.String())
		}
	})
}
