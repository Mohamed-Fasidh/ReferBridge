package main

import (
	"context"
	"testing"
)

func TestJobAlertEmailRejectsInvalidPayload(t *testing.T) {
	for _, payload := range []string{`not-json`, `{}`, `{"search_id":1,"generation":1,"count":0}`, `{"search_id":1,"generation":1,"count":101}`} {
		if _, _, _, err := currentJobAlertEmail(context.Background(), nil, "user@example.invalid", 1, 1, payload); err == nil {
			t.Fatal("invalid payload accepted")
		}
	}
}
