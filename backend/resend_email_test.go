package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResendEmailRequestAndFailure(t *testing.T) {
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer test-key" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("incorrect request headers or method")
		}
		var data struct {
			From    string   `json:"from"`
			To      []string `json:"to"`
			Subject string   `json:"subject"`
			Text    string   `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil || data.From != "sender@example.test" || len(data.To) != 1 || data.To[0] != "recipient@example.test" || data.Text != "test message" {
			t.Error("incorrect email request body")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte("sensitive provider response"))
	}))
	defer server.Close()
	send := func() error {
		return sendResendEmail(server.Client(), server.URL, "test-key", "sender@example.test", "recipient@example.test", "Subject", "test message")
	}
	if err := send(); err != nil {
		t.Fatal(err)
	}
	status = http.StatusTooManyRequests
	err := send()
	if err == nil || !strings.Contains(err.Error(), "429") || strings.Contains(err.Error(), "sensitive") {
		t.Fatal("provider failure was not safely reported")
	}
	if sendResendEmail(server.Client(), server.URL, "", "sender@example.test", "recipient@example.test", "Subject", "test message") == nil {
		t.Fatal("missing key accepted")
	}
}

func TestResendEmailDoesNotFollowRedirects(t *testing.T) {
	redirected := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected = true }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	if err := sendResendEmail(server.Client(), server.URL, "test-key", "sender@example.test", "recipient@example.test", "Subject", "body"); err == nil || redirected {
		t.Fatal("redirect was followed or accepted")
	}
}
