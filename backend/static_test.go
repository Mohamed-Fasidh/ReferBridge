package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestApplicationHandlerRoutesAndHeaders(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("frontend"), 0600); err != nil {
		t.Fatal(err)
	}
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) })
	h := applicationHandler(api, dir)
	for _, tc := range []struct {
		path string
		want int
	}{{"/", 200}, {"/reset-password", 200}, {"/privacy", 200}, {"/privacy/", 200}, {"/api/health", 418}, {"/unknown", 404}, {"/assets/missing.js", 404}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != tc.want {
			t.Errorf("%s: got %d, want %d", tc.path, w.Code, tc.want)
		}
		if tc.path == "/" && w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Error("frontend security header missing")
		}
	}
}
