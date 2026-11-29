package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAccountExportLimitsConcurrentSnapshots(t *testing.T) {
	accountExportSlots <- struct{}{}
	accountExportSlots <- struct{}{}
	defer func() { <-accountExportSlots; <-accountExportSlots }()
	w := httptest.NewRecorder()
	exportAccountData(w, httptest.NewRequest(http.MethodGet, "/api/account/export", nil), 1)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "30" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected response when export capacity is exhausted: %d", w.Code)
	}
}
