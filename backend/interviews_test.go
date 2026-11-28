package main

import (
	"testing"
	"time"
)

func TestInterviewTimeValidation(t *testing.T) {
	instant, zone, ok := interviewTime(map[string]string{"starts_at": "2026-03-09T09:30:00-04:00", "time_zone": "America/New_York"})
	if !ok || zone != "America/New_York" || !instant.Equal(time.Date(2026, 3, 9, 13, 30, 0, 0, time.UTC)) {
		t.Fatal("valid interview instant was not preserved")
	}
	for _, input := range []map[string]string{
		{"starts_at": "2026-03-09T09:30:00", "time_zone": "UTC"},
		{"starts_at": "2026-03-09T09:30:00Z", "time_zone": "Local"},
		{"starts_at": "2026-03-09T09:30:00Z", "time_zone": "Not/A_Real_Zone"},
	} {
		if _, _, ok = interviewTime(input); ok {
			t.Fatal("invalid interview time accepted")
		}
	}
}
