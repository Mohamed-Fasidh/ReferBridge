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

// This test only creates a new schema in an explicitly named disposable database.
func TestJobVerificationAuthorization(t *testing.T) {
	if os.Getenv("REFERBRIDGE_ALLOW_MIGRATION_TESTS") != "1" {
		t.Skip("isolated database not explicitly enabled")
	}
	raw := os.Getenv("TEST_DATABASE_URL")
	u, err := url.Parse(raw)
	if err != nil || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1") || strings.TrimPrefix(u.Path, "/") != "referbridge_test" {
		t.Fatal("test database must be isolated and local")
	}
	adminDB, err := sql.Open("postgres", raw)
	if err != nil {
		t.Fatal(err)
	}
	defer adminDB.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	schema := "rb_job_test_" + random()[:16]
	if _, err = adminDB.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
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
	previous := db
	db = isolated
	defer func() { db = previous }()
	insertUser := func(email, role, token string) int64 {
		t.Helper()
		var id int64
		if e := db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at,role) VALUES($1,'test',now(),$2) RETURNING id", email, role).Scan(&id); e != nil {
			t.Fatal(e)
		}
		if _, e := db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')", tokenDigest(token), id); e != nil {
			t.Fatal(e)
		}
		return id
	}
	owner := insertUser("owner@example.invalid", "admin", "owner-token")
	_ = insertUser("reviewer@example.invalid", "admin", "reviewer-token")
	_ = insertUser("member@example.invalid", "member", "member-token")
	var jobID int64
	if err = db.QueryRowContext(ctx, "INSERT INTO jobs(owner_id,title,company,location,description,verified) VALUES($1,'synthetic','test','remote','test',true) RETURNING id", owner).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		routes().ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d", method, path, w.Code, want)
		}
		return w
	}
	checkBadge := func(expected bool) {
		t.Helper()
		w := call("GET", "/api/jobs?q=synthetic", "", "", 200)
		var result []struct {
			Verified bool `json:"verified"`
		}
		if e := json.Unmarshal(w.Body.Bytes(), &result); e != nil || len(result) != 1 || result[0].Verified != expected {
			t.Fatalf("badge mismatch: %v", e)
		}
		if strings.Contains(w.Body.String(), "private evidence") {
			t.Fatal("evidence leaked publicly")
		}
	}
	checkBadge(false) // A pre-existing legacy boolean is insufficient.
	path := fmt.Sprintf("/api/jobs/%d/verification", jobID)
	call("POST", path, `{"evidence":"private evidence"}`, "member-token", 404)
	call("POST", path, `{"evidence":"private evidence"}`, "owner-token", 200)
	call("POST", path, `{"evidence":"duplicate"}`, "owner-token", 409)
	var requestID int64
	if err = db.QueryRowContext(ctx, "SELECT id FROM job_verification_requests WHERE job_id=$1", jobID).Scan(&requestID); err != nil {
		t.Fatal(err)
	}

	if page := call("GET", "/api/admin/verification-requests", "", "reviewer-token", 200); strings.Contains(page.Body.String(), "private evidence") {
		t.Fatal("review summary leaked evidence")
	}
	call("GET", "/api/admin/verification-requests?status=invalid", "", "reviewer-token", 400)
	call("GET", "/api/admin/verification-requests?after=invalid", "", "reviewer-token", 400)

	unseenDecision := fmt.Sprintf("/api/admin/verification-requests/%d/decision", requestID)
	call("POST", unseenDecision, `{"decision":"approved","note":"unseen"}`, "reviewer-token", 409)

	evidencePath := fmt.Sprintf("/api/admin/verification-requests/%d/evidence", requestID)
	call("POST", evidencePath, `{"purpose":"review"}`, "member-token", 403)
	call("POST", evidencePath, `{"purpose":"review"}`, "owner-token", 403)
	call("POST", evidencePath, `{"purpose":""}`, "reviewer-token", 400)
	if page := call("POST", evidencePath, `{"purpose":"verify claim"}`, "reviewer-token", 200); !strings.Contains(page.Body.String(), "private evidence") {
		t.Fatal("evidence unavailable")
	}
	var viewCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM verification_evidence_view_audit WHERE request_id=$1 AND purpose='verify claim'", requestID).Scan(&viewCount); err != nil || viewCount != 1 {
		t.Fatalf("evidence audit missing: %v", err)
	}
	decisionPath := fmt.Sprintf("/api/admin/verification-requests/%d/decision", requestID)
	decision := `{"decision":"approved","note":"reviewed test evidence"}`
	call("POST", decisionPath, decision, "member-token", 403)
	call("POST", decisionPath, decision, "owner-token", 403)
	checkBadge(false)
	call("POST", decisionPath, decision, "reviewer-token", 200)
	call("POST", decisionPath, decision, "reviewer-token", 404)
	checkBadge(true)
	call("POST", path, `{"evidence":"duplicate"}`, "owner-token", 409)
	var auditCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM admin_audit_events WHERE target_id=$1 AND action='job_verification_approved'", requestID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("expected one audit record: %v", err)
	}
	call("POST", decisionPath, `{"decision":"revoked","note":"Test withdrawal"}`, "reviewer-token", 200)
	checkBadge(false)
	var historyCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM job_verification_history WHERE request_id=$1", requestID).Scan(&historyCount); err != nil || historyCount != 2 {
		t.Fatalf("expected approval and revocation history: %v", err)
	}
	// Competing submissions after revocation must leave only one pending review.
	statuses := make(chan int, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRequest("POST", path, strings.NewReader(`{"evidence":"concurrent evidence"}`))
			r.Header.Set("Authorization", "Bearer owner-token")
			w := httptest.NewRecorder()
			routes().ServeHTTP(w, r)
			statuses <- w.Code
		}()
	}
	wg.Wait()
	close(statuses)
	accepted, conflicts := 0, 0
	for status := range statuses {
		if status == 200 {
			accepted++
		} else if status == 409 {
			conflicts++
		} else {
			t.Fatalf("unexpected concurrent response: %d", status)
		}
	}
	if accepted != 1 || conflicts != 1 {
		t.Fatalf("unexpected submissions: %d accepted, %d conflicted", accepted, conflicts)
	}
	// Viewing an earlier request must not authorize a later request after an edit.
	var pendingID int64
	if err = db.QueryRowContext(ctx, "SELECT id FROM job_verification_requests WHERE job_id=$1 AND status='pending'", jobID).Scan(&pendingID); err != nil {
		t.Fatal(err)
	}
	pendingPath := fmt.Sprintf("/api/admin/verification-requests/%d", pendingID)
	call("POST", pendingPath+"/evidence", `{"purpose":"review pending"}`, "reviewer-token", 200)
	call("PATCH", fmt.Sprintf("/api/jobs/%d", jobID), `{"edit_version":"1","title":"synthetic","company":"test","location":"remote","description":"changed listing"}`, "owner-token", 200)
	call("POST", pendingPath+"/decision", decision, "reviewer-token", 404)
	call("POST", path, `{"evidence":"replacement evidence"}`, "owner-token", 200)
	var replacementID int64
	if err = db.QueryRowContext(ctx, "SELECT id FROM job_verification_requests WHERE job_id=$1 AND status='pending'", jobID).Scan(&replacementID); err != nil || replacementID == pendingID {
		t.Fatalf("replacement request missing: %v", err)
	}
	replacementPath := fmt.Sprintf("/api/admin/verification-requests/%d", replacementID)
	call("POST", replacementPath+"/decision", decision, "reviewer-token", 409)
	call("POST", replacementPath+"/evidence", `{"purpose":"review replacement"}`, "reviewer-token", 200)
	call("POST", replacementPath+"/decision", decision, "reviewer-token", 200)
	if _, err = db.ExecContext(ctx, `WITH generated AS (INSERT INTO jobs(owner_id,title,company,location,description) SELECT $1,'Paging '||n,'Synthetic','Remote','Test' FROM generate_series(1,55) n RETURNING id) INSERT INTO job_verification_requests(job_id,requester_id,evidence) SELECT id,$1,'paging secret' FROM generated`, owner); err != nil {
		t.Fatal(err)
	}
	type reviewRow struct {
		ID int64 `json:"id"`
	}
	var firstPage, secondPage []reviewRow
	first := call("GET", "/api/admin/verification-requests?status=pending", "", "reviewer-token", 200)
	if strings.Contains(first.Body.String(), "paging secret") {
		t.Fatal("evidence leaked in first page")
	}
	if err = json.Unmarshal(first.Body.Bytes(), &firstPage); err != nil || len(firstPage) != 50 {
		t.Fatalf("first review page mismatch: %v", err)
	}
	second := call("GET", fmt.Sprintf("/api/admin/verification-requests?status=pending&after=%d", firstPage[49].ID), "", "reviewer-token", 200)
	if err = json.Unmarshal(second.Body.Bytes(), &secondPage); err != nil || len(secondPage) != 5 || secondPage[0].ID <= firstPage[49].ID {
		t.Fatalf("second review page mismatch: %v", err)
	}

}
