package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBrevoEmailRequestAndFailure(t *testing.T) {
	status := http.StatusCreated
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("api-key") != "test-key" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("incorrect request")
		}
		var data struct {
			Sender struct {
				Email string `json:"email"`
			} `json:"sender"`
			To []struct {
				Email string `json:"email"`
			} `json:"to"`
			Text string `json:"textContent"`
			HTML string `json:"htmlContent"`
		}
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil || data.Sender.Email != "sender@example.test" || len(data.To) != 1 || data.To[0].Email != "recipient@example.test" || data.Text != "test <message>" || !strings.Contains(data.HTML, "&lt;message&gt;") {
			t.Error("incorrect email request body")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte("sensitive provider response"))
	}))
	defer server.Close()
	send := func() error {
		return sendBrevoEmail(server.Client(), server.URL, "test-key", "sender@example.test", "recipient@example.test", "Subject", "test <message>")
	}
	if err := send(); err != nil {
		t.Fatal(err)
	}
	status = http.StatusForbidden
	err := send()
	if err == nil || !strings.Contains(err.Error(), "403") || strings.Contains(err.Error(), "sensitive") {
		t.Fatal("provider rejection was not safely reported")
	}
	if sendBrevoEmail(server.Client(), server.URL, "", "sender@example.test", "recipient@example.test", "Subject", "body") == nil {
		t.Fatal("missing key accepted")
	}
}

func TestBrevoEmailDoesNotFollowRedirects(t *testing.T) {
	redirected := false
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected = true }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	if err := sendBrevoEmail(server.Client(), server.URL, "test-key", "sender@example.test", "recipient@example.test", "Subject", "body"); err == nil || redirected {
		t.Fatal("redirect was followed or accepted")
	}
}
