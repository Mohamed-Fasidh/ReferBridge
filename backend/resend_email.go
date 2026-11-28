package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Do not log the key, message body, or provider response, which can contain PII.
func sendResendEmail(client *http.Client, endpoint, key, from, recipient, subject, body string) error {
	if key == "" {
		return errors.New("email provider key is missing")
	}
	payload, err := json.Marshal(map[string]any{"from": from, "to": []string{recipient}, "subject": subject, "text": body})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	// A provider redirect must never receive the authorization header.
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
