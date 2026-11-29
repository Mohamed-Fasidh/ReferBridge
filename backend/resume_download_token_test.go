package main

import (
	"strings"
	"testing"
	"time"
)

func TestResumeDownloadToken(t *testing.T) {
	secret := []byte(strings.Repeat("s", 32))
	key := strings.Repeat("a", 64)
	now := time.Unix(1800000000, 0)
	token, err := issueResumeDownloadToken(secret, 7, key, now)
	if err != nil {
		t.Fatal(err)
	}
	if !verifyResumeDownloadToken(secret, token, 7, key, now) {
		t.Fatal("valid token rejected")
	}
	for _, tc := range []struct {
		name   string
		secret []byte
		token  string
		owner  int64
		key    string
		at     time.Time
	}{
		{"owner", secret, token, 8, key, now}, {"object", secret, token, 7, strings.Repeat("b", 64), now},
		{"key", []byte(strings.Repeat("x", 32)), token, 7, key, now}, {"expired", secret, token, 7, key, now.Add(5 * time.Minute)},
		{"before issue", secret, token, 7, key, now.Add(-time.Second)}, {"malformed", secret, token + "!", 7, key, now},
		{"short secret", []byte("short"), token, 7, key, now},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if verifyResumeDownloadToken(tc.secret, tc.token, tc.owner, tc.key, tc.at) {
				t.Fatal("invalid token accepted")
			}
		})
	}
	if _, err = issueResumeDownloadToken(secret, 0, key, now); err == nil {
		t.Fatal("invalid owner accepted")
	}
}
