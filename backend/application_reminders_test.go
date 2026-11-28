package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestApplicationReminders(t *testing.T) {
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
	schema := "rb_app_reminders_" + random()[:16]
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
	var owner, other, app int64
	if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES('owner@example.invalid','test',now()) RETURNING id").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES('other@example.invalid','test',now()) RETURNING id").Scan(&other); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "INSERT INTO applications(user_id,title_snapshot,company_snapshot) VALUES($1,'Private title','Private company') RETURNING id", owner).Scan(&app); err != nil {
		t.Fatal(err)
	}
	set := func(user int64, value string, want int) {
		t.Helper()
		r := httptest.NewRequest("PUT", fmt.Sprintf("/api/applications/%d/reminder", app), strings.NewReader(fmt.Sprintf(`{"reminder_at":%q}`, value)))
		r.SetPathValue("id", fmt.Sprint(app))
		w := httptest.NewRecorder()
		setApplicationReminder(w, r, user)
		if w.Code != want {
			t.Fatalf("set reminder: got %d want %d", w.Code, want)
		}
	}
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	set(other, future, 404)
	set(owner, "invalid", 400)
	set(owner, future, 200)
	if err = processApplicationReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='application'", owner).Scan(&count); err != nil || count != 0 {
		t.Fatalf("early delivery: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE applications SET reminder_at=now()-interval '1 minute' WHERE id=$1", app); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO notification_preferences(user_id,application_in_app) VALUES($1,false)", owner); err != nil {
		t.Fatal(err)
	}
	if err = processApplicationReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='application'", owner).Scan(&count); err != nil || count != 0 {
		t.Fatalf("preference ignored: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE notification_preferences SET application_in_app=true WHERE user_id=$1", owner); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- processApplicationReminders(ctx, isolated) }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='application'", owner).Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate or missing reminder: %v", err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1", other).Scan(&count); err != nil || count != 0 {
		t.Fatalf("wrong recipient: %v", err)
	}
	set(owner, future, 200)
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='application' AND obsolete_at IS NOT NULL", owner).Scan(&count); err != nil || count != 1 {
		t.Fatalf("old reminder not marked obsolete: %v", err)
	}
	set(owner, "", 200)
	if err = processApplicationReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='application'", owner).Scan(&count); err != nil || count != 1 {
		t.Fatalf("cancelled reminder delivered: %v", err)
	}
	// Email is a separate opt-in channel; the queue contains encrypted references.
	if _, err = db.ExecContext(ctx, "UPDATE notification_preferences SET application_in_app=false,application_email=true WHERE user_id=$1", owner); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE applications SET reminder_at=now()-interval '1 minute' WHERE id=$1", app); err != nil {
		t.Fatal(err)
	}
	if err = processApplicationReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	if err = processApplicationReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	var queueID int64
	var encrypted []byte
	if err = db.QueryRowContext(ctx, "SELECT id,encrypted_payload FROM email_queue WHERE kind='application_reminder' AND status='pending'").Scan(&queueID, &encrypted); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM application_email_reminder_deliveries WHERE application_id=$1", app).Scan(&count); err != nil || count != 1 {
		t.Fatalf("duplicate email queue entry: %v", err)
	}
	payload, err := unseal(key, encrypted)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET status='processing',attempts=1,lease_until=now()+interval '2 minutes' WHERE id=$1", queueID); err != nil {
		t.Fatal(err)
	}
	current, err := currentApplicationEmail(ctx, isolated, "owner@example.invalid", queueID, 1, payload)
	if err != nil || !current {
		t.Fatalf("valid email rejected: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET lease_until=now()-interval '1 second' WHERE id=$1", queueID); err != nil {
		t.Fatal(err)
	}
	current, err = currentApplicationEmail(ctx, isolated, "owner@example.invalid", queueID, 1, payload)
	if err != nil || current {
		t.Fatalf("expired lease accepted: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET lease_until=now()+interval '2 minutes' WHERE id=$1", queueID); err != nil {
		t.Fatal(err)
	}
	current, err = currentApplicationEmail(ctx, isolated, "other@example.invalid", queueID, 1, payload)
	if err != nil || current {
		t.Fatalf("wrong recipient accepted: %v", err)
	}
	set(owner, future, 200)
	current, err = currentApplicationEmail(ctx, isolated, "owner@example.invalid", queueID, 1, payload)
	if err != nil || current {
		t.Fatalf("stale reminder accepted: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE applications SET reminder_at=now()-interval '1 minute' WHERE id=$1", app); err != nil {
		t.Fatal(err)
	}
	if err = processApplicationReminders(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	pref := httptest.NewRequest("PATCH", "/api/notification-preferences", strings.NewReader(`{"application_email":"false"}`))
	recorder := httptest.NewRecorder()
	updateNotificationPreferences(recorder, pref, owner)
	if recorder.Code != 200 {
		t.Fatalf("preference update: %d", recorder.Code)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM email_queue WHERE kind='application_reminder' AND status='pending'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("opt-out left pending email: %v", err)
	}

}
