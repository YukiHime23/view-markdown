package testutil

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// RepoRoot locates the repository root directory containing go.mod by walking
// upward from the source file location. It never relies on hardcoded ../ depths.
func RepoRoot(t testing.TB) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("testutil.RepoRoot: runtime.Caller(0) failed")
	}

	dir := filepath.Dir(file)
	for {
		goMod := filepath.Join(dir, "go.mod")
		if info, err := os.Stat(goMod); err == nil && !info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("testutil.RepoRoot: could not locate go.mod above %s", file)
		}
		dir = parent
	}
}
