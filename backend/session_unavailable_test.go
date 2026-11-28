package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProtectedDatabaseFailureDoesNotExpireSession(t *testing.T) {
	database, err := sql.Open("postgres", "")
	if err != nil {
		t.Fatal(err)
	}
	if err = database.Close(); err != nil {
		t.Fatal(err)
	}
	previous := db
	db = database
	defer func() { db = previous }()
	called := false
	handler := protected(func(http.ResponseWriter, *http.Request, int64) { called = true })
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer test-token")
	response := httptest.NewRecorder()
	handler(response, request)
	if response.Code != http.StatusServiceUnavailable || called {
		t.Fatalf("database failure: status=%d, handler called=%v", response.Code, called)
	}
}
