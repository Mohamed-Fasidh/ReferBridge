package main

import (
	"context"
	"testing"
)

func TestInterviewEmailRejectsMalformedPayload(t *testing.T) {
	for _, payload := range []string{"not-json", `{}`, `{"interview_id":0,"generation":1}`, `{"interview_id":1,"generation":0}`} {
		current, _, _, err := currentInterviewEmail(context.Background(), nil, "nobody@example.invalid", 1, 1, payload)
		if err == nil || current {
			t.Fatal("malformed reminder payload was accepted")
		}
	}
}
