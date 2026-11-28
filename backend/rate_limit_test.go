package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAuthRateBucketSeparation(t *testing.T) {
	key := []byte("01234567890123456789012345678901")
	a := authRateBucket(key, "login", "user@example.invalid")
	if a == "user@example.invalid" || a == authRateBucket(key, "reset", "user@example.invalid") || a == authRateBucket(key, "login", "other@example.invalid") {
		t.Fatal("rate bucket is not separated")
	}
}

func TestClientNetworkSubjectUsesRemoteAddressOnly(t *testing.T) {
	request := httptest.NewRequest("POST", "http://example.invalid/api/login", nil)
	request.RemoteAddr = "203.0.113.9:44321"
	request.Header.Set("X-Forwarded-For", "198.51.100.7")
	if got := clientNetworkSubject(request); got != "203.0.113.9" {
		t.Fatalf("network subject = %q", got)
	}
	request.RemoteAddr = "malformed-address"
	if got := clientNetworkSubject(request); got != "malformed-address" {
		t.Fatalf("fallback subject = %q", got)
	}
}

func TestAuthRateLimitConcurrency(t *testing.T) {
	if os.Getenv("REFERBRIDGE_ALLOW_MIGRATION_TESTS") != "1" {
		t.Skip("isolated database not explicitly enabled")
	}
	raw := os.Getenv("TEST_DATABASE_URL")
	u, err := url.Parse(raw)
	if err != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1") || strings.TrimPrefix(u.Path, "/") != "referbridge_test" {
		t.Fatal("test database must be isolated and local")
	}
	base, err := sql.Open("postgres", raw)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	schema := "rb_rate_test_" + random()[:16]
	if _, err = base.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	isolated, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer isolated.Close()
	if err = applyMigrations(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	key := []byte("01234567890123456789012345678901")
	t.Setenv("EMAIL_QUEUE_KEY", base64.StdEncoding.EncodeToString(key))
	const workers = 16
	const maximum = 5
	results := make(chan bool, workers)
	errs := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			allowed, e := consumeAuthRate(ctx, isolated, "login", "test@example.invalid", maximum, 900)
			results <- allowed
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	allowedCount := 0
	for allowed := range results {
		if allowed {
			allowedCount++
		}
	}
	if allowedCount != maximum {
		t.Fatalf("got %d allowed attempts, want %d", allowedCount, maximum)
	}
	if _, err = isolated.ExecContext(ctx, "UPDATE auth_rate_limits SET window_started=now()-interval '1 hour' WHERE bucket=$1", authRateBucket(key, "login", "test@example.invalid")); err != nil {
		t.Fatal(err)
	}
	allowed, err := consumeAuthRate(ctx, isolated, "login", "test@example.invalid", maximum, 900)
	if err != nil || !allowed {
		t.Fatalf("expired window did not reset: %v", err)
	}
	if _, err = isolated.ExecContext(ctx, "UPDATE auth_rate_limits SET attempts=2147483647,window_started=now() WHERE bucket=$1", authRateBucket(key, "login", "test@example.invalid")); err != nil {
		t.Fatal(err)
	}
	allowed, err = consumeAuthRate(ctx, isolated, "login", "test@example.invalid", maximum, 900)
	if err != nil || allowed {
		t.Fatalf("maximum counter did not stay rate limited: %v", err)
	}
	var attempts int64
	if err = isolated.QueryRowContext(ctx, "SELECT attempts FROM auth_rate_limits WHERE bucket=$1", authRateBucket(key, "login", "test@example.invalid")).Scan(&attempts); err != nil || attempts != 2147483647 {
		t.Fatalf("maximum counter changed: %d, %v", attempts, err)
	}
}
