package main

import (
	"bufio"
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLiveHubIsolationLimitsAndCoalescing(t *testing.T) {
	h := newLiveUpdateHub()
	a, ok := h.subscribe(1)
	if !ok {
		t.Fatal("first subscriber rejected")
	}
	b, ok := h.subscribe(2)
	if !ok {
		t.Fatal("second subscriber rejected")
	}
	h.signal(1)
	h.signal(1)
	select {
	case <-a:
	default:
		t.Fatal("recipient missed signal")
	}
	select {
	case <-a:
		t.Fatal("duplicate signals not coalesced")
	default:
	}
	select {
	case <-b:
		t.Fatal("signal leaked to another user")
	default:
	}
	for i := 0; i < 3; i++ {
		if _, ok = h.subscribe(1); !ok {
			t.Fatal("allowed subscriber rejected")
		}
	}
	if _, ok = h.subscribe(1); ok {
		t.Fatal("per-user connection limit not enforced")
	}
	h.unsubscribe(1, a)
	h.unsubscribe(1, a)
	if _, ok = h.subscribe(1); !ok {
		t.Fatal("subscriber slot not released")
	}
	for id := int64(3); h.total < 100; id++ {
		if _, ok = h.subscribe(id); !ok {
			t.Fatal("capacity prematurely rejected")
		}
	}
	if _, ok = h.subscribe(1000); ok {
		t.Fatal("global connection limit not enforced")
	}
}

func TestLiveHubConcurrentSubscriptions(t *testing.T) {
	h := newLiveUpdateHub()
	var workers sync.WaitGroup
	for i := 0; i < 20; i++ {
		workers.Add(1)
		go func(userID int64) {
			defer workers.Done()
			for j := 0; j < 100; j++ {
				ch, ok := h.subscribe(userID)
				if ok {
					h.signal(userID)
					h.unsubscribe(userID, ch)
				}
			}
		}(int64(i%5 + 1))
	}
	workers.Wait()
	if h.total != 0 || len(h.clients) != 0 {
		t.Fatalf("subscriptions leaked: %d", h.total)
	}
}

func TestLiveUpdatesDatabaseIntegration(t *testing.T) {
	if os.Getenv("REFERBRIDGE_ALLOW_MIGRATION_TESTS") != "1" {
		t.Skip("isolated database not explicitly enabled")
	}
	u, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") || strings.TrimPrefix(u.Path, "/") != "referbridge_test" {
		t.Fatal("test database must be isolated and local")
	}
	admin, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	schema := "rb_live_test_" + random()[:16]
	if _, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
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
	previousDB, previousHub := db, liveUpdates
	db = isolated
	defer func() { db = previousDB; liveUpdates = previousHub }()
	var id int64
	if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES('live@example.invalid','synthetic',now()) RETURNING id").Scan(&id); err != nil {
		t.Fatal(err)
	}
	token := random()
	if _, err = db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')", tokenDigest(token), id); err != nil {
		t.Fatal(err)
	}
	var other, job, referral int64
	if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES('other-live@example.invalid','synthetic',now()) RETURNING id").Scan(&other); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "INSERT INTO jobs(owner_id,title,company,location,description) VALUES($1,'Synthetic','Synthetic','Remote','Synthetic') RETURNING id", id).Scan(&job); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "INSERT INTO referrals(user_id,job_id,message) VALUES($1,$2,'synthetic') RETURNING id", other, job).Scan(&referral); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO notification_preferences(user_id,message_in_app) VALUES($1,false)", id); err != nil {
		t.Fatal(err)
	}
	listenerCtx, stop := context.WithCancel(ctx)
	listenerURL := *u
	listenerQuery := listenerURL.Query()
	listenerName := "rb_live_listener_" + random()[:16]
	listenerQuery.Set("application_name", listenerName)
	listenerURL.RawQuery = listenerQuery.Encode()
	listener, err := startLiveUpdates(listenerCtx, listenerURL.String())
	if err != nil {
		stop()
		t.Fatal(err)
	}
	defer func() { stop(); listener.Close() }()
	// A second independent listener/hub represents another API process sharing
	// this PostgreSQL database. Restore the primary hub before serving requests.
	primaryHub := liveUpdates
	secondListener, err := startLiveUpdates(listenerCtx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer secondListener.Close()
	secondHub := liveUpdates
	liveUpdates = primaryHub
	secondChannel, ok := secondHub.subscribe(id)
	if !ok {
		t.Fatal("second hub subscription failed")
	}
	defer secondHub.unsubscribe(id, secondChannel)
	server := httptest.NewServer(routes())
	defer server.Close()
	streamCtx, streamCancel := context.WithTimeout(ctx, 8*time.Second)
	defer streamCancel()
	req, err := http.NewRequestWithContext(streamCtx, http.MethodGet, server.URL+"/api/live-updates", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stream unavailable: %d", response.StatusCode)
	}
	reader := bufio.NewReader(response.Body)
	if line, err := reader.ReadString('\n'); err != nil || line != ": connected\n" {
		t.Fatalf("missing stream greeting: %q %v", line, err)
	}
	if _, err = reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO notifications(user_id,kind,title,body,dedupe_key) VALUES($1,'message','Synthetic','Synthetic','live-test-1')", id); err != nil {
		t.Fatal(err)
	}
	select {
	case <-secondChannel:
	case <-time.After(5 * time.Second):
		t.Fatal("second listener did not receive notification")
	}
	line, err := reader.ReadString('\n')
	if err != nil || line != "event: update\n" {
		t.Fatalf("notification event missing: %q %v", line, err)
	}
	if line, err = reader.ReadString('\n'); err != nil || line != "data: {}\n" {
		t.Fatalf("unexpected live event payload: %q %v", line, err)
	}
	if _, err = reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO referral_messages(referral_id,sender_id,message) VALUES($1,$2,'synthetic private message')", referral, other); err != nil {
		t.Fatal(err)
	}
	line, err = reader.ReadString('\n')
	if err != nil || line != "event: update\n" {
		t.Fatalf("message event missing: %q %v", line, err)
	}
	if _, err = reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if _, err = reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	// Terminate only this test's explicitly named listener, then verify that
	// reconnection emits an invalidation for the still-authenticated client.
	var listenerPID, listenerCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*), COALESCE(min(pid),0) FROM pg_stat_activity WHERE application_name=$1 AND datname=current_database()", listenerName).Scan(&listenerCount, &listenerPID); err != nil || listenerCount != 1 || listenerPID <= 0 {
		t.Fatalf("isolated listener not uniquely identified: %d %v", listenerCount, err)
	}
	var stopped bool
	if err = db.QueryRowContext(ctx, "SELECT pg_terminate_backend($1)", listenerPID).Scan(&stopped); err != nil || !stopped {
		t.Fatalf("test listener could not be stopped: %v", err)
	}
	line, err = reader.ReadString('\n')
	if err != nil || line != "event: update\n" {
		t.Fatalf("reconnect refresh missing: %q %v", line, err)
	}
	if _, err = reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if _, err = reader.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM sessions WHERE token=$1", tokenDigest(token)); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO notifications(user_id,kind,title,body,dedupe_key) VALUES($1,'message','Synthetic','Synthetic','live-test-2')", id); err != nil {
		t.Fatal(err)
	}
	line, err = reader.ReadString('\n')
	if err != io.EOF {
		t.Fatalf("revoked stream remained active: %q %v", line, err)
	}
}

func TestLiveStreamDisabledDoesNotStart(t *testing.T) {
	previous := liveUpdates
	liveUpdates = nil
	defer func() { liveUpdates = previous }()
	w := httptest.NewRecorder()
	liveUpdateStream(w, httptest.NewRequest(http.MethodGet, "/api/live-updates", nil), 1)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled stream returned %d", w.Code)
	}
	w = httptest.NewRecorder()
	routes().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/live-updates", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated stream returned %d", w.Code)
	}
}
