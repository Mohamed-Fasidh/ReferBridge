package main

import (
	"net/http/httptest"
	"testing"
)

func TestAnalyticsRatesAndDateValidation(t *testing.T) {
	if percent(0, 0) != nil {
		t.Fatal("zero denominator must be unavailable")
	}
	value, ok := percent(1, 2).(float64)
	if !ok || value != 50 {
		t.Fatal("incorrect percentage")
	}
	for _, query := range []string{"?from=bad&to=2026-01-01", "?from=2026-02-02&to=2026-01-01", "?from=0000-01-01&to=0000-01-01"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/analytics/applications"+query, nil)
		applicationAnalytics(w, r, 1)
		if w.Code != 400 {
			t.Fatalf("invalid range: got %d", w.Code)
		}
	}
}
