package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRegression_WorkspaceTraversalUNCDriveSymlinkCycle(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeTestFile(t, filepath.Join(outside, "secret.md"), []byte("# secret"))
	writeTestFile(t, filepath.Join(root, "real.md"), []byte("# real"))

	// Symlink cycle: root/sub/self -> root, plus escaping file & dir symlinks.
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	makeSymlinkOrSkip(t, root, filepath.Join(root, "sub", "self"))
	makeSymlinkOrSkip(t, filepath.Join(outside, "secret.md"), filepath.Join(root, "escape.md"))
	makeSymlinkOrSkip(t, outside, filepath.Join(root, "escape-dir"))

	tree, err := ScanTree(root, "")
	if err != nil {
		t.Fatalf("ScanTree with symlink cycle/escape failed: %v", err)
	}
	var found []string
	collectFiles(tree, &found)
	if len(found) != 1 || found[0] != "real.md" {
		t.Fatalf("expected only [real.md], got %v", found)
	}

	// UNC, drive-relative, mixed slash, and backslash escapes on Create/Rename/Delete.
	badPaths := []string{
		`\\server\share\a.md`,
		`//server/share/a.md`,
		`D:relative.md`,
		`C:\Windows\win.ini.md`,
		`..\/outside.md`,
		`sub\..\inside.md`,
		`sub/..\/outside.md`,
	}
	for _, bad := range badPaths {
		if _, err := CreateMarkdownFile(root, bad); !errors.Is(err, ErrPathEscape) {
			t.Errorf("CreateMarkdownFile(%q) = %v, want ErrPathEscape", bad, err)
		}
		if _, err := RenameFile(root, "real.md", bad); !errors.Is(err, ErrPathEscape) {
			t.Errorf("RenameFile dest(%q) = %v, want ErrPathEscape", bad, err)
		}
		if err := DeleteFile(root, bad); !errors.Is(err, ErrPathEscape) {
			t.Errorf("DeleteFile(%q) = %v, want ErrPathEscape", bad, err)
		}
	}

	// Case-only rename on Windows/case-insensitive FS should work cleanly.
	renamed, err := RenameFile(root, "real.md", "Real.md")
	if err != nil {
		t.Fatalf("case-only RenameFile failed: %v", err)
	}
	if !strings.HasSuffix(renamed, "Real.md") {
		t.Fatalf("expected Real.md suffix, got %q", renamed)
	}
}
