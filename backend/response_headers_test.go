package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestJSONResponsesPreventCaching(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusUnauthorized, http.StatusServiceUnavailable} {
		w := httptest.NewRecorder()
		reply(w, status, map[string]string{"message": "test"})
		if got := w.Result().Header.Get("Cache-Control"); got != "no-store" {
			t.Fatalf("status %d: Cache-Control=%q", status, got)
		}
	}
}
