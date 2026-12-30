package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write file %q: %v", path, err)
	}
}

func makeSymlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable in this environment: %v", err)
	}
}

func TestScanTree_IgnoresNoiseAndNonMarkdown(t *testing.T) {
	root := t.TempDir()

	// Ignored directories with .md files inside (must be skipped)
	for _, dir := range []string{".git", "node_modules", ".venv", ".dev-state", ".smoke-state", "dist", "build", ".vscode", ".hidden-dir"} {
		writeTestFile(t, filepath.Join(root, dir, "ignored.md"), []byte("# ignored"))
	}

	// Non-markdown files (must be skipped)
	writeTestFile(t, filepath.Join(root, "main.go"), []byte("package main"))
	writeTestFile(t, filepath.Join(root, "notes.txt"), []byte("plain text"))
	writeTestFile(t, filepath.Join(root, "docs", "diagram.png"), []byte("png"))

	// Valid markdown files and empty non-ignored dir
	writeTestFile(t, filepath.Join(root, "README.md"), []byte("# root"))
	writeTestFile(t, filepath.Join(root, "alpha.MARKDOWN"), []byte("# alpha"))
	writeTestFile(t, filepath.Join(root, "docs", "Guide.md"), []byte("# guide"))
	writeTestFile(t, filepath.Join(root, "Beta", "spec.markdown"), []byte("# spec"))
	if err := os.MkdirAll(filepath.Join(root, "empty_folder"), 0o755); err != nil {
		t.Fatalf("mkdir empty_folder: %v", err)
	}

	tree, err := ScanTree(root, "")
	if err != nil {
		t.Fatalf("ScanTree failed: %v", err)
	}

	if !tree.IsDir || tree.RelPath != "" {
		t.Fatalf("unexpected root node: %+v", tree)
	}

	// Expected order at root: dirs sorted case-insensitively (Beta, docs, empty_folder),
	// then files sorted case-insensitively (alpha.MARKDOWN, README.md).
	gotNames := make([]string, len(tree.Children))
	for i, c := range tree.Children {
		gotNames[i] = c.Name
	}
	wantNames := []string{"Beta", "docs", "empty_folder", "alpha.MARKDOWN", "README.md"}
	if strings.Join(gotNames, ",") != strings.Join(wantNames, ",") {
		t.Fatalf("root children = %v, want %v", gotNames, wantNames)
	}

	if tree.Children[0].RelPath != "Beta" || !tree.Children[0].IsDir {
		t.Fatalf("unexpected Beta node: %+v", tree.Children[0])
	}
	if len(tree.Children[0].Children) != 1 || tree.Children[0].Children[0].RelPath != "Beta/spec.markdown" {
		t.Fatalf("unexpected Beta children: %+v", tree.Children[0].Children)
	}
	if tree.Children[1].Children[0].RelPath != "docs/Guide.md" {
		t.Fatalf("unexpected docs child RelPath: %q", tree.Children[1].Children[0].RelPath)
	}
	if len(tree.Children[2].Children) != 0 {
		t.Fatalf("expected empty_folder to have 0 children, got %d", len(tree.Children[2].Children))
	}

	// Verify JSON tags match exact contract
	rawJSON, err := json.Marshal(tree)
	if err != nil {
		t.Fatalf("json marshal failed: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(rawJSON, &decoded); err != nil {
		t.Fatalf("json unmarshal failed: %v", err)
	}
	for _, key := range []string{"name", "relPath", "absPath", "isDir", "children"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("missing expected JSON key %q in %s", key, string(rawJSON))
		}
	}
}

func TestScanTree_AllowsDotNamedRoot(t *testing.T) {
	parent := t.TempDir()
	dotRoot := filepath.Join(parent, ".my-vault")
	writeTestFile(t, filepath.Join(dotRoot, "note.md"), []byte("# note"))
	writeTestFile(t, filepath.Join(dotRoot, ".hidden", "secret.md"), []byte("# hidden"))

	tree, err := ScanTree(dotRoot, "")
	if err != nil {
		t.Fatalf("ScanTree on dot root failed: %v", err)
	}
	if len(tree.Children) != 1 || tree.Children[0].Name != "note.md" {
		t.Fatalf("expected only note.md, got %+v", tree.Children)
	}
}

func TestScanTree_FilterSubstringFuzzyAndPrunesEmptyDirs(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "README.md"), []byte("# readme"))
	writeTestFile(t, filepath.Join(root, "docs", "user-guide.md"), []byte("# guide"))
	writeTestFile(t, filepath.Join(root, "docs", "api.md"), []byte("# api"))
	writeTestFile(t, filepath.Join(root, "notes", "ghi-chú-tiếng-việt.md"), []byte("# vn"))
	if err := os.MkdirAll(filepath.Join(root, "empty_dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		filter    string
		wantPaths []string
	}{
		{
			name:      "case-insensitive substring",
			filter:    "GUIDE",
			wantPaths: []string{"docs/user-guide.md"},
		},
		{
			name:      "fuzzy subsequence on name",
			filter:    "rdme",
			wantPaths: []string{"README.md"},
		},
		{
			name:      "fuzzy subsequence across relPath",
			filter:    "doc/ugd",
			wantPaths: []string{"docs/user-guide.md"},
		},
		{
			name:      "unicode vietnamese substring",
			filter:    "TIẾNG-VIỆT",
			wantPaths: []string{"notes/ghi-chú-tiếng-việt.md"},
		},
		{
			name:      "no matches prunes everything",
			filter:    "zzzz_nonexistent",
			wantPaths: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tree, err := ScanTree(root, tc.filter)
			if err != nil {
				t.Fatalf("ScanTree(%q) error: %v", tc.filter, err)
			}
			var got []string
			collectFiles(tree, &got)
			if strings.Join(got, ",") != strings.Join(tc.wantPaths, ",") {
				t.Fatalf("got files %v, want %v", got, tc.wantPaths)
			}
			// Verify no empty directories remain when filter != ""
			assertNoEmptyDirs(t, tree.Children)
		})
	}
}

func collectFiles(n *FileTreeNode, out *[]string) {
	for i := range n.Children {
		c := &n.Children[i]
		if c.IsDir {
			collectFiles(c, out)
		} else {
			*out = append(*out, c.RelPath)
		}
	}
}

func assertNoEmptyDirs(t *testing.T, nodes []FileTreeNode) {
	t.Helper()
	for _, n := range nodes {
		if n.IsDir {
			if len(n.Children) == 0 {
				t.Fatalf("found unpruned empty directory %q during filtered scan", n.RelPath)
			}
			assertNoEmptyDirs(t, n.Children)
		}
	}
}

func TestScanTree_InvalidRoot(t *testing.T) {
	root := t.TempDir()
	missing := filepath.Join(root, "does-not-exist")
	if _, err := ScanTree(missing, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	filePath := filepath.Join(root, "file.md")
	writeTestFile(t, filePath, []byte("hi"))
	if _, err := ScanTree(filePath, ""); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName for non-dir root, got %v", err)
	}
}

func TestCreateMarkdownFile_ValidAndErrors(t *testing.T) {
	root := t.TempDir()

	// Create nested file without extension -> appends .md
	p1, err := CreateMarkdownFile(root, "notes/2026/sprint-plan")
	if err != nil {
		t.Fatalf("CreateMarkdownFile without ext failed: %v", err)
	}
	if !strings.HasSuffix(strings.ToLower(p1), filepath.Join("notes", "2026", "sprint-plan.md")) {
		t.Fatalf("unexpected created path %q", p1)
	}
	if _, err := os.Stat(p1); err != nil {
		t.Fatalf("created file missing: %v", err)
	}

	// Duplicate creation fails with ErrAlreadyExists
	if _, err := CreateMarkdownFile(root, "notes/2026/sprint-plan.md"); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("expected ErrAlreadyExists, got %v", err)
	}

	// Explicit .markdown extension preserved
	p2, err := CreateMarkdownFile(root, "doc.markdown")
	if err != nil {
		t.Fatalf("CreateMarkdownFile .markdown failed: %v", err)
	}
	if filepath.Base(p2) != "doc.markdown" {
		t.Fatalf("expected doc.markdown, got %q", p2)
	}

	// Traversal & invalid inputs
	invalidCases := []struct {
		name    string
		relPath string
		wantErr error
	}{
		{"parent escape", "../outside.md", ErrPathEscape},
		{"nested parent escape", "notes/../../outside.md", ErrPathEscape},
		{"mid traversal", "notes/../inside.md", ErrPathEscape},
		{"backslash escape", `notes\..\..\outside.md`, ErrPathEscape},
		{"unix abs", "/etc/passwd.md", ErrPathEscape},
		{"windows abs", `C:\temp\evil.md`, ErrPathEscape},
		{"null byte", "notes/bad\x00name.md", ErrInvalidName},
		{"empty", "", ErrInvalidName},
		{"dot", ".", ErrInvalidName},
		{"empty stem .md", ".md", ErrInvalidName},
		{"trailing slash", "notes/", ErrInvalidName},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CreateMarkdownFile(root, tc.relPath)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("CreateMarkdownFile(%q) error = %v, want %v", tc.relPath, err, tc.wantErr)
			}
		})
	}
}

func TestCreateRenameDelete_SymlinkContainment(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeTestFile(t, filepath.Join(outside, "secret.md"), []byte("secret"))

	dirLink := filepath.Join(root, "escape_dir")
	makeSymlinkOrSkip(t, outside, dirLink)

	fileLink := filepath.Join(root, "escape_file.md")
	makeSymlinkOrSkip(t, filepath.Join(outside, "secret.md"), fileLink)

	// Create inside symlinked dir (nested non-existent ancestor check)
	if _, err := CreateMarkdownFile(root, "escape_dir/new_sub/pwn.md"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape on symlink dir create, got %v", err)
	}

	// Rename from or to symlinked dir
	writeTestFile(t, filepath.Join(root, "legit.md"), []byte("legit"))
	if _, err := RenameFile(root, "legit.md", "escape_dir/new_sub/moved.md"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape on symlink dir rename dest, got %v", err)
	}
	if _, err := RenameFile(root, "escape_dir/secret.md", "stolen.md"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape on symlink dir rename src, got %v", err)
	}
	if _, err := RenameFile(root, "escape_file.md", "stolen2.md"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape on escaping file symlink rename, got %v", err)
	}

	// Delete via escaping dir symlink or escaping file symlink
	if err := DeleteFile(root, "escape_dir/secret.md"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape on symlink dir delete, got %v", err)
	}
	if err := DeleteFile(root, "escape_file.md"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape on escaping file symlink delete, got %v", err)
	}

	// Confirm outside secret.md is completely untouched
	data, err := os.ReadFile(filepath.Join(outside, "secret.md"))
	if err != nil || string(data) != "secret" {
		t.Fatalf("outside file was modified or deleted: data=%q err=%v", string(data), err)
	}
}

func TestRenameAndDeleteFile(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.md"), []byte("content A"))
	writeTestFile(t, filepath.Join(root, "existing.md"), []byte("existing"))
	if err := os.MkdirAll(filepath.Join(root, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Rename missing source -> ErrNotFound
	if _, err := RenameFile(root, "missing.md", "b.md"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	// Rename onto existing target -> ErrAlreadyExists
	if _, err := RenameFile(root, "a.md", "existing.md"); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("expected ErrAlreadyExists, got %v", err)
	}

	// Rename across nested new dir
	movedPath, err := RenameFile(root, "a.md", "sub/nested/b.md")
	if err != nil {
		t.Fatalf("RenameFile failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "a.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old file still exists")
	}
	gotData, err := os.ReadFile(movedPath)
	if err != nil || string(gotData) != "content A" {
		t.Fatalf("moved file content mismatch: %q, err=%v", string(gotData), err)
	}

	// Traversal checks on RenameFile
	if _, err := RenameFile(root, "../x.md", "y.md"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape on old traversal, got %v", err)
	}
	if _, err := RenameFile(root, "sub/nested/b.md", "../y.md"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape on new traversal, got %v", err)
	}

	// DeleteFile rejects root, directory, traversal, missing
	if err := DeleteFile(root, ""); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName deleting empty path, got %v", err)
	}
	if err := DeleteFile(root, "."); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName deleting '.', got %v", err)
	}
	if err := DeleteFile(root, "folder"); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("expected ErrInvalidName deleting directory, got %v", err)
	}
	if err := DeleteFile(root, "../outside.md"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape on delete traversal, got %v", err)
	}
	if err := DeleteFile(root, "nope.md"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on missing delete, got %v", err)
	}

	// Successful delete
	if err := DeleteFile(root, "sub/nested/b.md"); err != nil {
		t.Fatalf("DeleteFile failed: %v", err)
	}
	if _, err := os.Stat(movedPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted file still exists")
	}
}

func TestImportDroppedMedia_SuccessAndCollisionSuffixes(t *testing.T) {
	sessionDir := t.TempDir()
	extDir1 := t.TempDir()
	extDir2 := t.TempDir()

	img1 := filepath.Join(extDir1, "photo.png")
	img2 := filepath.Join(extDir2, "photo.png")
	img3 := filepath.Join(extDir1, "diagram.SVG")
	img4 := filepath.Join(extDir1, "ảnh chụp.webp")

	writeTestFile(t, img1, []byte("PNG_DATA_1"))
	writeTestFile(t, img2, []byte("PNG_DATA_2"))
	writeTestFile(t, img3, []byte("<svg></svg>"))
	writeTestFile(t, img4, []byte("WEBP_DATA"))

	// First import: includes two files with the same basename in one batch!
	got1, err := ImportDroppedMedia(sessionDir, "assets", []string{img1, img2, img3, img4})
	if err != nil {
		t.Fatalf("ImportDroppedMedia #1 failed: %v", err)
	}

	want1 := []string{
		"./assets/photo.png",
		"./assets/photo-2.png",
		"./assets/diagram.SVG",
		"./assets/ảnh chụp.webp",
	}
	if strings.Join(got1, "|") != strings.Join(want1, "|") {
		t.Fatalf("got1 = %v, want %v", got1, want1)
	}

	// Second import of photo.png -> must become photo-3.png
	got2, err := ImportDroppedMedia(sessionDir, "./assets/nested/", []string{img1})
	if err != nil {
		t.Fatalf("ImportDroppedMedia nested failed: %v", err)
	}
	if len(got2) != 1 || got2[0] != "./assets/nested/photo.png" {
		t.Fatalf("got2 = %v, want [./assets/nested/photo.png]", got2)
	}

	got3, err := ImportDroppedMedia(sessionDir, "assets", []string{img1})
	if err != nil {
		t.Fatalf("ImportDroppedMedia #3 failed: %v", err)
	}
	if len(got3) != 1 || got3[0] != "./assets/photo-3.png" {
		t.Fatalf("got3 = %v, want [./assets/photo-3.png]", got3)
	}

	// Verify file contents and that external files remain untouched
	b1, err := os.ReadFile(filepath.Join(sessionDir, "assets", "photo.png"))
	if err != nil || !bytes.Equal(b1, []byte("PNG_DATA_1")) {
		t.Fatalf("photo.png content mismatch: %q err=%v", string(b1), err)
	}
	b2, err := os.ReadFile(filepath.Join(sessionDir, "assets", "photo-2.png"))
	if err != nil || !bytes.Equal(b2, []byte("PNG_DATA_2")) {
		t.Fatalf("photo-2.png content mismatch: %q err=%v", string(b2), err)
	}
	b3, err := os.ReadFile(filepath.Join(sessionDir, "assets", "photo-3.png"))
	if err != nil || !bytes.Equal(b3, []byte("PNG_DATA_1")) {
		t.Fatalf("photo-3.png content mismatch: %q err=%v", string(b3), err)
	}

	extOrig, err := os.ReadFile(img1)
	if err != nil || !bytes.Equal(extOrig, []byte("PNG_DATA_1")) {
		t.Fatalf("original external file altered or removed: %v", err)
	}
}

func TestImportDroppedMedia_AllSupportedExtensions(t *testing.T) {
	sessionDir := t.TempDir()
	extDir := t.TempDir()

	exts := []string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".avif", ".bmp", ".PNG", ".JpEg"}
	var inputs []string
	for i, ext := range exts {
		p := filepath.Join(extDir, "img"+string(rune('a'+i))+ext)
		writeTestFile(t, p, []byte("data"))
		inputs = append(inputs, p)
	}

	got, err := ImportDroppedMedia(sessionDir, "assets", inputs)
	if err != nil {
		t.Fatalf("ImportDroppedMedia failed on valid extensions: %v", err)
	}
	if len(got) != len(exts) {
		t.Fatalf("imported %d files, want %d", len(got), len(exts))
	}
	for _, rel := range got {
		if !strings.HasPrefix(rel, "./assets/") {
			t.Fatalf("expected POSIX ./assets/ prefix, got %q", rel)
		}
	}
}

func TestImportDroppedMedia_RejectsUnsupportedAndTraversal(t *testing.T) {
	sessionDir := t.TempDir()
	extDir := t.TempDir()

	validImg := filepath.Join(extDir, "ok.png")
	writeTestFile(t, validImg, []byte("png"))

	badExe := filepath.Join(extDir, "payload.exe")
	badMd := filepath.Join(extDir, "note.md")
	badHtml := filepath.Join(extDir, "xss.html")
	writeTestFile(t, badExe, []byte("mz"))
	writeTestFile(t, badMd, []byte("# md"))
	writeTestFile(t, badHtml, []byte("<script>"))

	for _, bad := range []string{badExe, badMd, badHtml, filepath.Join(extDir, "missing.png"), extDir} {
		// Batch containing validImg + bad must fail atomically without creating assets/ok.png
		if _, err := ImportDroppedMedia(sessionDir, "assets", []string{validImg, bad}); !errors.Is(err, ErrUnsupportedMedia) {
			t.Fatalf("expected ErrUnsupportedMedia for %q, got %v", bad, err)
		}
	}
	if _, err := os.Stat(filepath.Join(sessionDir, "assets")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("assets dir should not have been created on rejected batch")
	}

	// assetRelDir traversal and invalid values
	badAssetDirs := []struct {
		dir     string
		wantErr error
	}{
		{"../outside", ErrPathEscape},
		{"assets/../other", ErrPathEscape},
		{"/abs/assets", ErrPathEscape},
		{`C:\abs\assets`, ErrPathEscape},
		{"", ErrInvalidName},
		{".", ErrInvalidName},
		{"assets\x00bad", ErrInvalidName},
	}
	for _, tc := range badAssetDirs {
		if _, err := ImportDroppedMedia(sessionDir, tc.dir, []string{validImg}); !errors.Is(err, tc.wantErr) {
			t.Fatalf("ImportDroppedMedia assetRelDir=%q err=%v, want %v", tc.dir, err, tc.wantErr)
		}
	}

	// Symlink escape on assetRelDir
	outside := t.TempDir()
	makeSymlinkOrSkip(t, outside, filepath.Join(sessionDir, "assets_link"))
	if _, err := ImportDroppedMedia(sessionDir, "assets_link", []string{validImg}); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("expected ErrPathEscape for symlinked assetRelDir, got %v", err)
	}
}
