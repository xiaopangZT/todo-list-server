// Package web serves the embedded single-page frontend.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// dist holds the Vite build output (copied in at image build time, or written
// there directly by `npm run build`). placeholder is used when it is empty so
// that the backend still builds and tests run without a frontend build.
//
//go:embed all:dist
var distFS embed.FS

//go:embed placeholder
var placeholderFS embed.FS

func siteFS() fs.FS {
	if dist, err := fs.Sub(distFS, "dist"); err == nil {
		if _, err := fs.Stat(dist, "index.html"); err == nil {
			return dist
		}
	}
	sub, err := fs.Sub(placeholderFS, "placeholder")
	if err != nil {
		panic(err) // constant path
	}
	return sub
}

// Handler serves static files, and falls back to index.html for any other
// extension-less path so client-side routes survive reloads and deep links.
// Requests for missing files (paths with an extension) get a plain 404.
func Handler() http.Handler {
	site := siteFS()
	files := http.FileServerFS(site)
	index, _ := fs.ReadFile(site, "index.html")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean != "" {
			if info, err := fs.Stat(site, clean); err == nil && !info.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
			if path.Ext(clean) != "" {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}
