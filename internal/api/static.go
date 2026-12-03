package api

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const contentSecurityPolicy = "default-src 'self'; style-src 'self'; style-src-attr 'unsafe-inline'; img-src 'self' data:; " +
	"connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// static is a helper function that serves static files from the web UI, falling back to index.html for
// client-side routes.
func (s *server) static(w http.ResponseWriter, r *http.Request) {
	if s.ui == nil || r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, "not found")

		return
	}

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}

	if info, err := fs.Stat(s.ui, name); err == nil && !info.IsDir() {
		setStaticHeaders(w, name)
		http.ServeFileFS(w, r, s.ui, name)

		return
	}

	if path.Ext(name) != "" {
		writeError(w, http.StatusNotFound, "not found")

		return
	}

	setStaticHeaders(w, "index.html")
	http.ServeFileFS(w, r, s.ui, "index.html")
}

func setStaticHeaders(w http.ResponseWriter, name string) {
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy)

	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
}
