package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type workerTestTransport struct{ calls atomic.Int32 }

func (s *workerTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	status := http.StatusInternalServerError
	if s.calls.Add(1) > 1 {
		status = http.StatusOK
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"id":"synthetic"}`)), Request: r}, nil
}

func TestEmailWorkerRetryAfterRestart(t *testing.T) {
	if os.Getenv("REFERBRIDGE_ALLOW_MIGRATION_TESTS") != "1" {
		t.Skip("isolated database not explicitly enabled")
	}
	u, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1") || strings.TrimPrefix(u.Path, "/") != "referbridge_test" {
		t.Fatal("test database must be isolated and local")
	}
	admin, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	schema := "rb_worker_test_" + random()[:16]
	if _, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	isolation, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer isolation.Close()
	if err = applyMigrations(ctx, isolation); err != nil {
		t.Fatal(err)
	}
	previousDB, previousClient := db, http.DefaultClient
	db = isolation
	transport := &workerTestTransport{}
	http.DefaultClient = &http.Client{Transport: transport, Timeout: 5 * time.Second}
	defer func() { db = previousDB; http.DefaultClient = previousClient }()
	t.Setenv("EMAIL_QUEUE_KEY", base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901")))
	t.Setenv("EMAIL_PROVIDER", "resend")
	t.Setenv("RESEND_API_KEY", "synthetic-key")
	t.Setenv("SMTP_FROM", "sender@example.invalid")
	if _, err = db.ExecContext(ctx, `INSERT INTO users(email,password,email_verified_at) VALUES('worker@example.invalid','test',now())`); err != nil {
		t.Fatal(err)
	}
	key, err := queueKey()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := seal(key, "welcome")
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	if err = db.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload) VALUES('welcome','worker@example.invalid',$1) RETURNING id`, payload).Scan(&id); err != nil {
		t.Fatal(err)
	}
	start := func() (context.CancelFunc, <-chan struct{}) {
		workerCtx, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { defer close(done); runEmailWorker(workerCtx) }()
		return stop, done
	}
	wait := func(want string, attempts int) {
		t.Helper()
		for until := time.Now().Add(15 * time.Second); time.Now().Before(until); {
			var status string
			var count int
			if err := db.QueryRowContext(ctx, `SELECT status,attempts FROM email_queue WHERE id=$1`, id).Scan(&status, &count); err != nil {
				t.Fatal(err)
			}
			if status == want && count == attempts {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("queue did not reach %s attempt %d", want, attempts)
	}
	stop, done := start()
	defer func() { stop(); <-done }()
	wait("pending", 1)
	stop()
	<-done
	var retained bool
	if err = db.QueryRowContext(ctx, `SELECT encrypted_payload IS NOT NULL AND available_at>clock_timestamp() FROM email_queue WHERE id=$1`, id).Scan(&retained); err != nil || !retained {
		t.Fatalf("failed delivery did not retain encrypted retry: %v", err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE email_queue SET available_at=clock_timestamp()-interval '1 second' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	stop, done = start()
	wait("sent", 2)
	stop()
	<-done
	var cleared bool
	if err = db.QueryRowContext(ctx, `SELECT encrypted_payload IS NULL AND sent_at IS NOT NULL FROM email_queue WHERE id=$1`, id).Scan(&cleared); err != nil || !cleared || transport.calls.Load() != 2 {
		t.Fatalf("delivery did not complete correctly: %v", err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload,status,attempts,lease_until) VALUES('welcome','worker@example.invalid',$1,'processing',1,clock_timestamp()-interval '1 second') RETURNING id`, payload).Scan(&id); err != nil {
		t.Fatal(err)
	}
	stop, done = start()
	wait("sent", 2)
	stop()
	<-done
	if err = db.QueryRowContext(ctx, `SELECT encrypted_payload IS NULL AND sent_at IS NOT NULL FROM email_queue WHERE id=$1`, id).Scan(&cleared); err != nil || !cleared || transport.calls.Load() != 3 {
		t.Fatalf("expired processing lease was not recovered: %v", err)
	}
}
