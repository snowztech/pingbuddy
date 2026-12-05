// Package web holds the dashboard, built by Vite into dist and embedded in the binary.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var dist embed.FS

// Handler serves the dashboard. Paths that aren't files get index.html, so a
// reload on /monitors/3 still lands in the app.
func Handler() http.Handler { return handler(false) }

// StatusSite serves a status page on its own domain: the page at / and the
// files it loads, nothing of the dashboard.
func StatusSite() http.Handler { return handler(true) }

func handler(status bool) http.Handler {
	root, _ := fs.Sub(dist, "dist")
	index, err := fs.ReadFile(root, "index.html")
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "The dashboard isn't built. Run `make web`, then rebuild.", http.StatusNotFound)
		})
	}
	files := http.FileServerFS(root)
	if status {
		// Tells the app to show the status page, not the dashboard.
		index = []byte(strings.Replace(string(index), "<head>", `<head><meta name="pingbuddy-page" content="status">`, 1))
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "" && name != "index.html" {
			if _, err := fs.Stat(root, name); err == nil {
				// Vite puts a content hash in every asset name, so they never change.
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		if status && name != "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(index)
	})
}
