package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"time"
)

// Provider response bodies may contain personal information; do not log them.
func sendBrevoEmail(client *http.Client, endpoint, key, from, recipient, subject, body string) error {
	if key == "" {
		return errors.New("email provider key is missing")
	}
	payload, err := json.Marshal(map[string]any{
		"sender":      map[string]string{"email": from, "name": "ReferBridge"},
		"to":          []map[string]string{{"email": recipient}},
		"subject":     subject,
		"textContent": body,
		"htmlContent": "<html><body><pre>" + html.EscapeString(body) + "</pre></body></html>",
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("api-key", key)
	req.Header.Set("Content-Type", "application/json")
	bounded := *client
	bounded.Timeout = 10 * time.Second
	bounded.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := bounded.Do(req)
	if err != nil {
		return errors.New("email provider request failed")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("email provider rejected request (HTTP %d)", resp.StatusCode)
	}
	return nil
}
