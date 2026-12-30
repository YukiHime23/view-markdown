//go:build !embed_dist

package frontend

import (
	"io/fs"
	"testing/fstest"
)

// Assets returns a minimal in-memory filesystem so builds, tests, and Wails
// binding generation succeed before frontend/dist exists.
func Assets() fs.FS {
	return fstest.MapFS{
		"index.html": &fstest.MapFile{
			Data: []byte("<!doctype html><html><head><meta charset=\"utf-8\"><title>mdui</title></head><body><div id=\"root\"></div></body></html>"),
		},
	}
}
