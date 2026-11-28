package main

import (
	"net/http"
	"path/filepath"
	"strings"
)

// applicationHandler serves the built frontend alongside the API when enabled.
func applicationHandler(api http.Handler, staticDir string) http.Handler {
	if staticDir == "" {
		return api
	}
	assets := http.FileServer(http.Dir(filepath.Join(staticDir, "assets")))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			api.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'self'; object-src 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/reset-password" || r.URL.Path == "/reset-password/" || r.URL.Path == "/privacy" || r.URL.Path == "/privacy/" {
			http.ServeFile(w, r, filepath.Join(staticDir, "index.html"))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			http.StripPrefix("/assets/", assets).ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}
