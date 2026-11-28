package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInvalidRegistration(t *testing.T) {
	w := httptest.NewRecorder()
	routes().ServeHTTP(w, httptest.NewRequest("POST", "/api/register", strings.NewReader(`{"email":"bad","password":"short"}`)))
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
}
func TestValidation(t *testing.T) {
	if valid(" ") || !valid("Engineer") || number("bad") != 0 {
		t.Fatal("validation failed")
	}
}
func TestHash(t *testing.T) {
	if hash("a", "password") != hash("a", "password") || hash("a", "password") == hash("b", "password") {
		t.Fatal("hash failed")
	}
}
