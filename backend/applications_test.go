package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestApplicationsExistingDataAndOwnership(t *testing.T) {
	if os.Getenv("REFERBRIDGE_ALLOW_MIGRATION_TESTS") != "1" {
		t.Skip("isolated database not explicitly enabled")
	}
	raw := os.Getenv("TEST_DATABASE_URL")
	u, err := url.Parse(raw)
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") || strings.TrimPrefix(u.Path, "/") != "referbridge_test" {
		t.Fatal("test database must be isolated and local")
	}
	base, err := sql.Open("postgres", raw)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	schema := "rb_apps_test_" + random()[:16]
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
	_, err = isolated.ExecContext(ctx, `CREATE TABLE users(id bigserial PRIMARY KEY,email text UNIQUE NOT NULL,password text NOT NULL);
 CREATE TABLE jobs(id bigserial PRIMARY KEY,owner_id bigint NOT NULL REFERENCES users,title text NOT NULL,company text NOT NULL,location text NOT NULL,description text NOT NULL);
 CREATE TABLE applications(id bigserial PRIMARY KEY,user_id bigint NOT NULL REFERENCES users,job_id bigint NOT NULL REFERENCES jobs ON DELETE CASCADE,status text NOT NULL DEFAULT 'saved' CHECK(status IN ('saved','applied','interview','closed')),UNIQUE(user_id,job_id));
 INSERT INTO users(id,email,password) VALUES(100,'owner@example.invalid','test'),(101,'other@example.invalid','test');
 INSERT INTO jobs(id,owner_id,title,company,location,description) VALUES(100,100,'Legacy title','Legacy company','Remote','Test');
 INSERT INTO applications(id,user_id,job_id,status) VALUES(100,100,100,'applied')`)
	if err != nil {
		t.Fatal(err)
	}
	if err = applyMigrations(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	previous := db
	db = isolated
	defer func() { db = previous }()
	if _, err = db.ExecContext(ctx, "UPDATE users SET email_verified_at=now() WHERE id IN (100,101)"); err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct {
		id    int
		token string
	}{{100, "owner-token"}, {101, "other-token"}} {
		if _, err = db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')", tokenDigest(s.token), s.id); err != nil {
			t.Fatal(err)
		}
	}
	call := func(method, path, body, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		routes().ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, want)
		}
		return w
	}
	var history []struct {
		Origin string `json:"origin"`
	}
	w := call("GET", "/api/applications/100/history", "", "owner-token", 200)
	if err = json.Unmarshal(w.Body.Bytes(), &history); err != nil || len(history) != 1 || history[0].Origin != "migration_snapshot" {
		t.Fatalf("missing migration snapshot: %v", err)
	}
	call("GET", "/api/applications/100/history", "", "other-token", 404)
	call("PATCH", "/api/applications/100", `{"notes":"private note"}`, "other-token", 404)
	call("PATCH", "/api/applications/100", `{"notes":"private note"}`, "owner-token", 200)
	call("PATCH", "/api/applications/100", `{"status":"interview"}`, "owner-token", 200)
	call("PATCH", "/api/applications/100", `{"status":"invalid"}`, "owner-token", 400)
	w = call("GET", "/api/applications/100/history", "", "owner-token", 200)
	history = nil
	if err = json.Unmarshal(w.Body.Bytes(), &history); err != nil || len(history) != 2 {
		t.Fatalf("unexpected status history: %v", err)
	}
	call("POST", "/api/applications", `{"title":"Manual job","company":"Manual company","notes":"manual note"}`, "owner-token", 200)
	call("POST", "/api/applications", `{"title":"Another manual job","company":"Manual company","notes":""}`, "owner-token", 200)
	var firstID, secondID int64
	if err = db.QueryRowContext(ctx, "SELECT id FROM applications WHERE user_id=$1 AND title_snapshot='Manual job'", 100).Scan(&firstID); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "SELECT id FROM applications WHERE user_id=$1 AND title_snapshot='Another manual job'", 100).Scan(&secondID); err != nil {
		t.Fatal(err)
	}
	movePath := fmt.Sprintf("/api/applications/%d/move", secondID)
	moveBefore := fmt.Sprintf(`{"status":"saved","before_id":"%d"}`, firstID)
	call("POST", movePath, moveBefore, "other-token", 404)
	call("POST", movePath, moveBefore, "owner-token", 200)
	var firstPos, secondPos int64
	if err = db.QueryRowContext(ctx, "SELECT board_position FROM applications WHERE id=$1", firstID).Scan(&firstPos); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "SELECT board_position FROM applications WHERE id=$1", secondID).Scan(&secondPos); err != nil || secondPos >= firstPos {
		t.Fatalf("board order did not persist: %v", err)
	}
	call("POST", movePath, `{"status":"interview","before_id":"99999999"}`, "owner-token", 404)
	call("POST", movePath, `{"status":"interview","before_id":"100"}`, "owner-token", 200)
	var movedStatus string
	if err = db.QueryRowContext(ctx, "SELECT status FROM applications WHERE id=$1", secondID).Scan(&movedStatus); err != nil || movedStatus != "interview" {
		t.Fatalf("stage move failed: %v", err)
	}
	interviewBody := fmt.Sprintf(`{"application_id":"%d","title":"Synthetic interview","starts_at":"2026-03-09T13:30:00Z","time_zone":"America/New_York"}`, firstID)
	call("POST", "/api/interviews", interviewBody, "other-token", 404)
	call("POST", "/api/interviews", interviewBody, "owner-token", 200)
	var interviewID int64
	if err = db.QueryRowContext(ctx, "SELECT id FROM interviews WHERE application_id=$1", firstID).Scan(&interviewID); err != nil {
		t.Fatal(err)
	}
	interviewPath := fmt.Sprintf("/api/interviews/%d", interviewID)
	call("GET", interviewPath+"/history", "", "other-token", 404)
	reschedule := `{"starts_at":"2026-03-10T13:30:00Z","time_zone":"America/New_York"}`
	call("POST", interviewPath+"/reschedule", reschedule, "other-token", 404)
	call("POST", interviewPath+"/reschedule", reschedule, "owner-token", 200)
	call("POST", interviewPath+"/cancel", "", "owner-token", 200)
	call("POST", interviewPath+"/reschedule", reschedule, "owner-token", 404)
	var interviewEvents int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM interview_history WHERE interview_id=$1", interviewID).Scan(&interviewEvents); err != nil || interviewEvents != 3 {
		t.Fatalf("expected scheduled, rescheduled and cancelled events: %v", err)
	}
	statuses := make(chan int, 2)
	var wg sync.WaitGroup
	for _, appID := range []int64{firstID, secondID} {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			r := httptest.NewRequest("POST", fmt.Sprintf("/api/applications/%d/move", id), strings.NewReader(`{"status":"closed"}`))
			r.Header.Set("Authorization", "Bearer owner-token")
			w := httptest.NewRecorder()
			routes().ServeHTTP(w, r)
			statuses <- w.Code
		}(appID)
	}
	wg.Wait()
	close(statuses)
	for status := range statuses {
		if status != 200 {
			t.Fatalf("concurrent move failed: %d", status)
		}
	}
	var total, distinctPositions int
	if err = db.QueryRowContext(ctx, "SELECT count(*),count(DISTINCT board_position) FROM applications WHERE user_id=$1 AND status='closed'", 100).Scan(&total, &distinctPositions); err != nil || total != 2 || distinctPositions != 2 {
		t.Fatalf("concurrent moves lost order: %v", err)
	}
	call("PATCH", fmt.Sprintf("/api/applications/%d", firstID), `{"status":"applied"}`, "owner-token", 200)
	call("PATCH", fmt.Sprintf("/api/applications/%d", firstID), `{"status":"interview"}`, "owner-token", 200)
	today := time.Now().UTC().Format("2006-01-02")
	analyticsPath := "/api/analytics/applications?from=" + today + "&to=" + today
	var analytics struct {
		Applications int `json:"applications"`
		Applied      int `json:"reached_applied"`
		Interviewed  int `json:"reached_interview"`
		Converted    int `json:"applied_then_interview"`
		Legacy       int `json:"legacy_excluded"`
	}
	w = call("GET", analyticsPath, "", "owner-token", 200)
	if err = json.Unmarshal(w.Body.Bytes(), &analytics); err != nil || analytics.Applications != 2 || analytics.Applied != 1 || analytics.Interviewed != 2 || analytics.Converted != 1 || analytics.Legacy != 1 {
		t.Fatalf("unexpected analytics: %+v (%v)", analytics, err)
	}
	w = call("GET", analyticsPath, "", "other-token", 200)
	analytics = struct {
		Applications int `json:"applications"`
		Applied      int `json:"reached_applied"`
		Interviewed  int `json:"reached_interview"`
		Converted    int `json:"applied_then_interview"`
		Legacy       int `json:"legacy_excluded"`
	}{}
	if err = json.Unmarshal(w.Body.Bytes(), &analytics); err != nil || analytics.Applications != 0 || analytics.Legacy != 0 {
		t.Fatalf("cross-user analytics leak: %+v (%v)", analytics, err)
	}
	call("GET", "/api/analytics/applications?from=2026-03-02&to=2026-03-01", "", "owner-token", 400)
	otherExport := call("GET", "/api/applications/export", "", "other-token", 200)
	if strings.Contains(otherExport.Body.String(), "private note") || strings.Contains(otherExport.Body.String(), "Manual job") {
		t.Fatal("export leaked another user's records")
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM jobs WHERE id=$1", 100); err != nil {
		t.Fatal(err)
	}
	var jobID sql.NullInt64
	var title, notes string
	if err = db.QueryRowContext(ctx, "SELECT job_id,title_snapshot,notes FROM applications WHERE id=$1 AND user_id=$2", 100, 100).Scan(&jobID, &title, &notes); err != nil || jobID.Valid || title != "Legacy title" || notes != "private note" {
		t.Fatalf("linked application was not retained: %v", err)
	}
	w = call("GET", "/api/applications?q=Manual", "", "owner-token", 200)
	if !strings.Contains(w.Body.String(), "Manual job") {
		t.Fatal("manual search failed")
	}
	call("DELETE", fmt.Sprintf("/api/applications/%d", 100), "", "other-token", 404)
}
