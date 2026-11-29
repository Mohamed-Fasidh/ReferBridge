package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMetricsDisabledAndAuthentication(t *testing.T) {
	for _, token := range []string{"", "too-short"} {
		t.Setenv("METRICS_TOKEN", token)
		w := httptest.NewRecorder()
		metrics(w, httptest.NewRequest(http.MethodGet, "/api/metrics", nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("disabled metrics returned %d", w.Code)
		}
	}
	t.Setenv("METRICS_TOKEN", strings.Repeat("m", 32))
	for _, header := range []string{"", "Bearer incorrect", strings.Repeat("m", 32)} {
		r := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
		r.Header.Set("Authorization", header)
		w := httptest.NewRecorder()
		metrics(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("invalid monitoring authorization returned %d", w.Code)
		}
	}
}

func TestMetricsReportsDatabaseFailureWithoutSecrets(t *testing.T) {
	token := strings.Repeat("m", 32)
	t.Setenv("METRICS_TOKEN", token)
	broken, err := sql.Open("postgres", "postgres://127.0.0.1:1/does_not_exist?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer broken.Close()
	previous := db
	db = broken
	defer func() { db = previous }()
	r := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	metrics(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "referbridge_database_up 0") || strings.Contains(w.Body.String(), token) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected database failure metrics: %d", w.Code)
	}
}
