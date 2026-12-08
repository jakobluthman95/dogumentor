package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/render"
)

// docAssets serves files from the docs folder under render.AssetPrefix, so
// relative images in a doc load. Hidden files and folders (state, snapshots,
// history) are not served.
func docAssets(dir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel := filepath.Clean(filepath.FromSlash(strings.TrimPrefix(r.URL.Path, render.AssetPrefix)))
		if rel == "." || filepath.IsAbs(rel) || strings.HasPrefix(rel, "..") {
			http.NotFound(w, r)
			return
		}
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			if strings.HasPrefix(part, ".") {
				http.NotFound(w, r)
				return
			}
		}
		p := filepath.Join(dir, rel)
		if info, err := os.Stat(p); err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, p)
	})
}
