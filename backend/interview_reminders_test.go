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

func TestInterviewReminderDeduplicationAndChanges(t *testing.T) {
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
	schema := "rb_reminder_test_" + random()[:16]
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
	var owner, other, app, interview int64
	var original time.Time
	if err = isolated.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES('owner@example.invalid','test',now()) RETURNING id").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if err = isolated.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES('other@example.invalid','test',now()) RETURNING id").Scan(&other); err != nil {
		t.Fatal(err)
	}
	if err = isolated.QueryRowContext(ctx, "INSERT INTO applications(user_id,title_snapshot,company_snapshot) VALUES($1,'Synthetic','Synthetic') RETURNING id", owner).Scan(&app); err != nil {
		t.Fatal(err)
	}
	if err = isolated.QueryRowContext(ctx, "INSERT INTO interviews(application_id,title,starts_at,time_zone) VALUES($1,'Synthetic',now()+interval '2 hours','UTC') RETURNING id,starts_at", app).Scan(&interview, &original); err != nil {
		t.Fatal(err)
	}
	if _, err = isolated.ExecContext(ctx, "INSERT INTO interviews(application_id,title,starts_at,time_zone) VALUES($1,'Too late',now()+interval '25 hours','UTC'),($1,'Past',now()-interval '1 hour','UTC')", app); err != nil {
		t.Fatal(err)
	}
	if _, err = isolated.ExecContext(ctx, "INSERT INTO notification_preferences(user_id,interview_in_app) VALUES($1,false)", owner); err != nil {
		t.Fatal(err)
	}
	if err = processInterviewReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = isolated.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='interview'", owner).Scan(&count); err != nil || count != 0 {
		t.Fatalf("opt-out ignored: %v", err)
	}
	if _, err = isolated.ExecContext(ctx, "UPDATE notification_preferences SET interview_in_app=true WHERE user_id=$1", owner); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- processInterviewReminders(ctx, isolated) }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	if err = isolated.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='interview'", owner).Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate or missing reminder: %v", err)
	}
	if err = isolated.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1", other).Scan(&count); err != nil || count != 0 {
		t.Fatalf("reminder sent to wrong user: %v", err)
	}
	if _, err = isolated.ExecContext(ctx, "DELETE FROM notifications WHERE user_id=$1 AND kind='interview'", owner); err != nil {
		t.Fatal(err)
	}
	if err = processInterviewReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	if err = isolated.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='interview'", owner).Scan(&count); err != nil || count != 0 {
		t.Fatalf("deleted reminder was recreated: %v", err)
	}
	if _, err = isolated.ExecContext(ctx, "UPDATE interviews SET starts_at=now()+interval '3 hours' WHERE id=$1", interview); err != nil {
		t.Fatal(err)
	}
	if err = processInterviewReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	if _, err = isolated.ExecContext(ctx, "UPDATE interviews SET starts_at=$1 WHERE id=$2", original, interview); err != nil {
		t.Fatal(err)
	}
	if err = processInterviewReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	var obsolete int
	if err = isolated.QueryRowContext(ctx, "SELECT count(*),count(*) FILTER(WHERE obsolete_at IS NOT NULL) FROM notifications WHERE user_id=$1 AND kind='interview'", owner).Scan(&count, &obsolete); err != nil || count != 2 || obsolete != 1 {
		t.Fatalf("reschedule history mismatch: %v", err)
	}
	if _, err = isolated.ExecContext(ctx, "UPDATE interviews SET status='cancelled' WHERE id=$1", interview); err != nil {
		t.Fatal(err)
	}
	if err = processInterviewReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	if err = isolated.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='interview' AND obsolete_at IS NOT NULL", owner).Scan(&obsolete); err != nil || obsolete != 2 {
		t.Fatalf("cancel did not invalidate reminder: %v", err)
	}
	if err = isolated.QueryRowContext(ctx, "SELECT count(*) FROM interview_reminder_deliveries WHERE interview_id=$1", interview).Scan(&count); err != nil || count != 3 {
		t.Fatalf("schedule generation deduplication mismatch: %v", err)
	}
}

func TestInterviewEmailReminderQueueAndOptOut(t *testing.T) {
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
	schema := "rb_reminder_email_test_" + random()[:16]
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
	previous := db
	db = isolated
	defer func() { db = previous }()
	var owner, app, interview int64
	if err = isolated.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES('owner@example.invalid','test',now()) RETURNING id").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if err = isolated.QueryRowContext(ctx, "INSERT INTO applications(user_id,title_snapshot,company_snapshot) VALUES($1,'Synthetic','Synthetic') RETURNING id", owner).Scan(&app); err != nil {
		t.Fatal(err)
	}
	if err = isolated.QueryRowContext(ctx, "INSERT INTO interviews(application_id,title,starts_at,time_zone) VALUES($1,'Synthetic',now()+interval '2 hours','UTC') RETURNING id", app).Scan(&interview); err != nil {
		t.Fatal(err)
	}
	if _, err = isolated.ExecContext(ctx, "INSERT INTO notification_preferences(user_id,interview_in_app,interview_email) VALUES($1,false,true)", owner); err != nil {
		t.Fatal(err)
	}
	if err = processInterviewReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	if err = processInterviewReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	var queueID int64
	var encrypted []byte
	var count int
	if err = isolated.QueryRowContext(ctx, "SELECT id,encrypted_payload FROM email_queue WHERE kind='interview_reminder' AND status='pending'").Scan(&queueID, &encrypted); err != nil {
		t.Fatal(err)
	}
	if err = isolated.QueryRowContext(ctx, "SELECT count(*) FROM interview_email_reminder_deliveries WHERE interview_id=$1", interview).Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate email reminder: %v", err)
	}
	if err = isolated.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1", owner).Scan(&count); err != nil || count != 0 {
		t.Fatalf("email-only preference ignored: %v", err)
	}
	payload, err := unseal(key, encrypted)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = isolated.ExecContext(ctx, "UPDATE email_queue SET status='processing',attempts=1,lease_until=now()+interval '2 minutes' WHERE id=$1", queueID); err != nil {
		t.Fatal(err)
	}
	current, _, _, err := currentInterviewEmail(ctx, isolated, "owner@example.invalid", queueID, 1, payload)
	if err != nil || !current {
		t.Fatalf("valid email rejected: %v", err)
	}
	if _, err = isolated.ExecContext(ctx, "UPDATE email_queue SET lease_until=now()-interval '1 second' WHERE id=$1", queueID); err != nil {
		t.Fatal(err)
	}
	current, _, _, err = currentInterviewEmail(ctx, isolated, "owner@example.invalid", queueID, 1, payload)
	if err != nil || current {
		t.Fatalf("expired lease accepted: %v", err)
	}
	if _, err = isolated.ExecContext(ctx, "UPDATE email_queue SET lease_until=now()+interval '2 minutes' WHERE id=$1", queueID); err != nil {
		t.Fatal(err)
	}
	current, _, _, err = currentInterviewEmail(ctx, isolated, "other@example.invalid", queueID, 1, payload)
	if err != nil || current {
		t.Fatalf("wrong recipient accepted: %v", err)
	}
	if _, err = isolated.ExecContext(ctx, "UPDATE interviews SET starts_at=now()+interval '3 hours' WHERE id=$1", interview); err != nil {
		t.Fatal(err)
	}
	current, _, _, err = currentInterviewEmail(ctx, isolated, "owner@example.invalid", queueID, 1, payload)
	if err != nil || current {
		t.Fatalf("old schedule accepted: %v", err)
	}
	if err = processInterviewReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	setPreference := func(value string) {
		t.Helper()
		r := httptest.NewRequest("PATCH", "/api/notification-preferences", strings.NewReader(`{"interview_email":"`+value+`"}`))
		w := httptest.NewRecorder()
		updateNotificationPreferences(w, r, owner)
		if w.Code != 200 {
			t.Fatalf("preference update: %d", w.Code)
		}
	}
	setPreference("false")
	if err = isolated.QueryRowContext(ctx, "SELECT count(*) FROM email_queue WHERE kind='interview_reminder' AND status='pending'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("opt-out did not cancel pending email: %v", err)
	}
	setPreference("true")
	if err = processInterviewReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	if err = isolated.QueryRowContext(ctx, "SELECT count(*) FROM email_queue WHERE kind='interview_reminder' AND status='pending'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("re-enabled email was not queued: %v", err)
	}
	if _, err = isolated.ExecContext(ctx, "UPDATE interviews SET status='cancelled' WHERE id=$1", interview); err != nil {
		t.Fatal(err)
	}
	if err = isolated.QueryRowContext(ctx, "SELECT count(*) FROM email_queue WHERE kind='interview_reminder' AND status='pending'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("cancelled interview left pending email: %v", err)
	}
}
