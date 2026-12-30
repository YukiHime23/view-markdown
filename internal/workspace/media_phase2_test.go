package workspace_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/antigravity/mdui/internal/workspace"
)

var (
	validPNG  = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	validJPG  = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F'}
	validWEBP = []byte{'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P', 'V', 'P', '8', ' '}
	validGIF87 = []byte("GIF87a\x01\x00\x01\x00\x00\x00\x00;")
	validGIF89 = []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
)

func TestSaveClipboardImageValidFormatsAndCollisionSuffix(t *testing.T) {
	sessionDir := t.TempDir()
	ts := time.Date(2026, 12, 29, 15, 4, 5, 0, time.UTC)

	cases := []struct {
		name     string
		ext      string
		payload  []byte
		wantRel  string
		wantFile string
	}{
		{
			name:     "png",
			ext:      ".png",
			payload:  validPNG,
			wantRel:  "./assets/paste-20261229-150405.png",
			wantFile: filepath.Join("assets", "paste-20261229-150405.png"),
		},
		{
			name:     "jpeg_normalized_to_jpg",
			ext:      "JPEG",
			payload:  validJPG,
			wantRel:  "./assets/paste-20261229-150405.jpg",
			wantFile: filepath.Join("assets", "paste-20261229-150405.jpg"),
		},
		{
			name:     "webp",
			ext:      ".webp",
			payload:  validWEBP,
			wantRel:  "./assets/paste-20261229-150405.webp",
			wantFile: filepath.Join("assets", "paste-20261229-150405.webp"),
		},
		{
			name:     "gif87a",
			ext:      "gif",
			payload:  validGIF87,
			wantRel:  "./assets/paste-20261229-150405.gif",
			wantFile: filepath.Join("assets", "paste-20261229-150405.gif"),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rel, err := workspace.SaveClipboardImage(sessionDir, "assets", tc.payload, tc.ext, ts)
			if err != nil {
				t.Fatalf("SaveClipboardImage(%s): %v", tc.ext, err)
			}
			if rel != tc.wantRel {
				t.Fatalf("got rel %q, want %q", rel, tc.wantRel)
			}
			diskBytes, err := os.ReadFile(filepath.Join(sessionDir, tc.wantFile))
			if err != nil {
				t.Fatalf("read saved file: %v", err)
			}
			if !bytes.Equal(diskBytes, tc.payload) {
				t.Fatal("saved file content mismatch")
			}
		})
	}

	// Collisions on same timestamp & ext -> -2, -3 suffixes, plus GIF89a
	rel2, err := workspace.SaveClipboardImage(sessionDir, "assets", validPNG, ".png", ts)
	if err != nil {
		t.Fatalf("collision -2 failed: %v", err)
	}
	if rel2 != "./assets/paste-20261229-150405-2.png" {
		t.Fatalf("got %q, want -2 suffix", rel2)
	}

	rel3, err := workspace.SaveClipboardImage(sessionDir, "assets", validPNG, ".png", ts)
	if err != nil {
		t.Fatalf("collision -3 failed: %v", err)
	}
	if rel3 != "./assets/paste-20261229-150405-3.png" {
		t.Fatalf("got %q, want -3 suffix", rel3)
	}

	relGif2, err := workspace.SaveClipboardImage(sessionDir, "assets", validGIF89, ".gif", ts)
	if err != nil {
		t.Fatalf("gif89 collision -2 failed: %v", err)
	}
	if relGif2 != "./assets/paste-20261229-150405-2.gif" {
		t.Fatalf("got %q, want -2.gif", relGif2)
	}
}

func TestSaveClipboardImageRejectionsAndTraversal(t *testing.T) {
	sessionDir := t.TempDir()
	ts := time.Date(2026, 12, 29, 15, 4, 5, 0, time.UTC)

	// Empty payload
	if _, err := workspace.SaveClipboardImage(sessionDir, "assets", nil, ".png", ts); !errors.Is(err, workspace.ErrUnsupportedMedia) {
		t.Fatalf("empty payload: got %v, want ErrUnsupportedMedia", err)
	}

	// Payload > MaxClipboardImageBytes
	oversize := make([]byte, workspace.MaxClipboardImageBytes+1)
	copy(oversize, validPNG)
	if _, err := workspace.SaveClipboardImage(sessionDir, "assets", oversize, ".png", ts); !errors.Is(err, workspace.ErrUnsupportedMedia) {
		t.Fatalf("oversize payload: got %v, want ErrUnsupportedMedia", err)
	}

	// Spoofed magic bytes
	spoofCases := []struct {
		name    string
		ext     string
		payload []byte
	}{
		{name: "png_claimed_as_jpg", ext: ".jpg", payload: validPNG},
		{name: "jpg_claimed_as_png", ext: ".png", payload: validJPG},
		{name: "plain_text_as_png", ext: ".png", payload: []byte("<script>alert(1)</script>")},
		{name: "riff_wav_as_webp", ext: ".webp", payload: []byte("RIFF\x00\x00\x00\x00WAVEfmt ")},
		{name: "gif86_invalid", ext: ".gif", payload: []byte("GIF86a12345")},
		{name: "unsupported_svg", ext: ".svg", payload: []byte("<svg></svg>")},
		{name: "empty_ext", ext: "", payload: validPNG},
	}
	for _, tc := range spoofCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := workspace.SaveClipboardImage(sessionDir, "assets", tc.payload, tc.ext, ts); !errors.Is(err, workspace.ErrUnsupportedMedia) {
				t.Fatalf("got %v, want ErrUnsupportedMedia", err)
			}
		})
	}

	// Path traversal in assetRelDir
	traversalDirs := []struct {
		dir     string
		wantErr error
	}{
		{dir: "../escape", wantErr: workspace.ErrPathEscape},
		{dir: "sub/../../escape", wantErr: workspace.ErrPathEscape},
		{dir: "/abs/assets", wantErr: workspace.ErrPathEscape},
		{dir: `\abs\assets`, wantErr: workspace.ErrPathEscape},
		{dir: "", wantErr: workspace.ErrInvalidName},
		{dir: ".", wantErr: workspace.ErrInvalidName},
	}
	for _, tc := range traversalDirs {
		t.Run("traversal_"+tc.dir, func(t *testing.T) {
			_, err := workspace.SaveClipboardImage(sessionDir, tc.dir, validPNG, ".png", ts)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("dir %q: got %v, want %v", tc.dir, err, tc.wantErr)
			}
		})
	}
}
