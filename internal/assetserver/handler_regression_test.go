package assetserver_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/antigravity/mdui/internal/assetserver"
)

func TestRegression_EncodedTraversalUNCDriveNullAndCaseSVG(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.png"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "icon.SVG"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pic.PNG"), []byte("PNG"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := assetserver.NewHandler(stubRootResolver{
		roots: map[string][]string{"s1": {root}},
	})

	// Raw URL queries (bypassing url.Values.Encode so we test exact percent-encoded attack strings)
	attackURLs := []struct {
		name     string
		rawQuery string
		wantNot200 bool
		wantCode int // 0 means check != 200 (either 403 or 400 or 404, specifically 403 for traversal)
	}{
		{"url_encoded_dot_dot_slash", "session=s1&rel=%2e%2e%2fsecret.png", true, http.StatusForbidden},
		{"url_encoded_dot_dot_backslash", "session=s1&rel=%2e%2e%5csecret.png", true, http.StatusForbidden},
		{"mixed_dot_dot_backslash_slash", "session=s1&rel=..%5c%2fsecret.png", true, http.StatusForbidden},
		{"mixed_literal_backslash_slash", "session=s1&rel=..\\/secret.png", true, http.StatusForbidden},
		{"sub_nested_encoded_escape", "session=s1&rel=assets%2f%2e%2e%2f%2e%2e%2fsecret.png", true, http.StatusForbidden},
		{"null_byte_encoded", "session=s1&rel=pic.PNG%00.jpg", true, http.StatusForbidden},
		{"null_byte_traversal", "session=s1&rel=a%00%2f..%2fsecret.png", true, http.StatusForbidden},
		{"windows_drive_win_ini", "session=s1&rel=C%3A%5CWindows%5Cwin.ini", true, http.StatusForbidden},
		{"windows_drive_png", "session=s1&rel=C%3A%5CWindows%5Ca.png", true, http.StatusForbidden},
		{"windows_drive_leading_space", "session=s1&rel=%20C%3A%5CWindows%5Ca.png", true, 0},
		{"unc_encoded_backslash", "session=s1&rel=%5c%5cserver%5cshare%5ca.png", true, http.StatusForbidden},
		{"unc_encoded_slash", "session=s1&rel=%2f%2fserver%2fshare%2fa.png", true, http.StatusForbidden},
		{"double_encoded_traversal", "session=s1&rel=%252e%252e%252fsecret.png", true, http.StatusNotFound},
		{"multiple_rel_first_evil", "session=s1&rel=..%2fsecret.png&rel=pic.PNG", true, http.StatusForbidden},
		{"semicolon_in_query", "session=s1;rel=pic.PNG", true, http.StatusBadRequest},
	}

	for _, tc := range attackURLs {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, assetserver.RoutePrefix+"?"+tc.rawQuery, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code == http.StatusOK {
				t.Fatalf("SECURITY FAILURE: %s returned 200 OK!", tc.name)
			}
			if tc.wantCode != 0 && rec.Code != tc.wantCode {
				t.Fatalf("%s: got status %d, want %d (body=%q)", tc.name, rec.Code, tc.wantCode, rec.Body.String())
			}
		})
	}

	t.Run("uppercase_SVG_gets_CSP_and_nosniff", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, buildAssetURL("s1", "icon.SVG"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("Content-Security-Policy"); got != "default-src 'none'; style-src 'unsafe-inline'; sandbox" {
			t.Fatalf("uppercase .SVG missing strict CSP: got %q", got)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("uppercase .SVG missing nosniff: got %q", got)
		}
		if got := rec.Header().Get("Content-Type"); got != "image/svg+xml; charset=utf-8" {
			t.Fatalf("uppercase .SVG Content-Type = %q", got)
		}
	})

	t.Run("uppercase_PNG_gets_nosniff", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, buildAssetURL("s1", "pic.PNG"), nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("uppercase .PNG missing nosniff: got %q", got)
		}
	})
}
