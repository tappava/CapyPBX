package api

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed docs
var docsFS embed.FS

// registerDocs serves the interactive docs at /api/docs. They are part of the
// program and load nothing from the internet, so they also work offline.
func registerDocs(mux *http.ServeMux) {
	sub, _ := fs.Sub(docsFS, "docs")
	files := http.StripPrefix("/api/docs/", http.FileServer(http.FS(sub)))
	serve := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "no-cache")
		if r.URL.Path == "/api/docs" {
			http.ServeFileFS(w, r, sub, "index.html")
			return
		}
		files.ServeHTTP(w, r)
	}
	mux.HandleFunc("GET /api/docs", serve)
	mux.HandleFunc("GET /api/docs/", serve)
}
