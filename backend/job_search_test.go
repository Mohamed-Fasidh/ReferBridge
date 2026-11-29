package main

import (
	"context"
	"database/sql"
	"encoding/base64"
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

func TestJobSearchFiltersAndPagination(t *testing.T) {
	t.Setenv("EMAIL_QUEUE_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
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
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	schema := "rb_job_search_test_" + random()[:16]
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
	previous := db
	db = isolated
	defer func() { db = previous }()
	var owner int64
	if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES('owner@example.invalid','test',now()) RETURNING id").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')", tokenDigest("owner-token"), owner); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		_, err = db.ExecContext(ctx, `INSERT INTO jobs(owner_id,title,company,location,description,workplace_type,employment_type,experience_level,salary_min,salary_max,salary_currency,salary_period,skills) VALUES($1,$2,'Synthetic','Remote','Distributed analysis','remote','internship','entry',50000,80000,'USD','year',ARRAY['go','sql'])`, owner, fmt.Sprintf("Go Analyst %02d", i))
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO jobs(owner_id,title,company,location,description,posted_at) VALUES($1,'Archive listing','Old','Remote','Test',NULL)", owner); err != nil {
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
	type jobPage struct {
		Total int `json:"total"`
		Items []struct {
			ID       int64      `json:"id"`
			PostedAt *time.Time `json:"posted_at"`
			Verified bool       `json:"verified"`
			Version  int64      `json:"edit_version"`
		} `json:"items"`
	}
	get := func(path string, want int) jobPage {
		t.Helper()
		w := call("GET", path, "", "", want)
		var page jobPage
		if want == 200 {
			if err = json.Unmarshal(w.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
		}
		return page
	}
	first := get("/api/v1/jobs?q=analysis&workplace=remote&skills=go%2Csql&days=30&size=5&page=1", 200)
	second := get("/api/v1/jobs?q=analysis&workplace=remote&skills=go%2Csql&days=30&size=5&page=2", 200)
	if first.Total != 12 || len(first.Items) != 5 || len(second.Items) != 5 || first.Items[0].ID == second.Items[0].ID {
		t.Fatal("search pagination mismatch")
	}
	// Alert matching must use the same filters and traverse all matching IDs.
	_, alertFilters, err := savedSearchInput(map[string]string{"name": "Fixture", "q": "analysis", "workplace": "remote", "skills": "go,sql", "days": "30", "size": "5"})
	if err != nil {
		t.Fatal(err)
	}
	alertRaw, err := json.Marshal(alertFilters)
	if err != nil {
		t.Fatal(err)
	}
	alertTx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer alertTx.Rollback()
	alertIDs := []int64{}
	cursor := int64(0)
	for {
		page, e := matchJobAlertPage(ctx, alertTx, alertRaw, cursor, 5)
		if e != nil {
			t.Fatal(e)
		}
		if len(page) == 0 {
			break
		}
		for _, id := range page {
			if id <= cursor {
				t.Fatal("alert pagination did not advance")
			}
			cursor = id
			alertIDs = append(alertIDs, id)
		}
	}
	if len(alertIDs) != first.Total {
		t.Fatalf("alert match count=%d, search total=%d", len(alertIDs), first.Total)
	}
	matched := map[int64]bool{}
	for _, id := range alertIDs {
		matched[id] = true
	}
	for _, item := range append(first.Items, second.Items...) {
		if !matched[item.ID] {
			t.Fatal("search result missing from alert matches")
		}
	}
	if _, err = matchJobAlertPage(ctx, alertTx, alertRaw, 0, 101); err == nil {
		t.Fatal("unbounded alert page accepted")
	}
	if err = alertTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	salary := get("/api/v1/jobs?salary_min=75000&salary_max=90000&currency=USD&period=year&sort=salary_high", 200)
	if salary.Total != 12 {
		t.Fatal("salary overlap filter mismatch")
	}
	get("/api/v1/jobs?salary_min=10", 400)
	get("/api/v1/jobs?page=0", 400)
	if get("/api/v1/jobs?q=Archive&days=30", 200).Total != 0 {
		t.Fatal("unknown posting date treated as recent")
	}
	legacy := get("/api/v1/jobs?q=Archive", 200)
	if legacy.Total != 1 || legacy.Items[0].PostedAt != nil {
		t.Fatal("legacy posting date was invented")
	}
	call("POST", "/api/jobs", `{"title":"Backend trainee","company":"Synthetic","location":"Remote","description":"Test","salary_min":"10"}`, "owner-token", 400)
	call("POST", "/api/jobs", `{"title":"Backend trainee","company":"Synthetic","location":"Remote","description":"Test","workplace_type":"remote","employment_type":"internship","salary_min":"10","salary_currency":"USD","salary_period":"hour","skills":"Go, SQL"}`, "owner-token", 200)
	if get("/api/v1/jobs?q=Backend+trainee&workplace=remote&skills=go%2Csql", 200).Total != 1 {
		t.Fatal("new listing metadata not searchable")
	}
	call("POST", "/api/jobs", `{"title":" backend TRAINEE ","company":" synthetic ","location":" remote ","description":"Another description"}`, "owner-token", 409)

	created := get("/api/v1/jobs?q=Backend+trainee&workplace=remote&skills=go%2Csql", 200)
	jobID := created.Items[0].ID
	if created.Items[0].Version < 1 {
		t.Fatal("listing version missing from search")
	}
	var reviewer int64
	if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES('reviewer@example.invalid','test',now()) RETURNING id").Scan(&reviewer); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')", tokenDigest("other-token"), reviewer); err != nil {
		t.Fatal(err)
	}
	call("GET", "/api/v1/jobs/recommendations", "", "", 401)
	var recommended struct {
		NeedsSkills bool `json:"needs_skills"`
		Items       []struct {
			ID      int64    `json:"id"`
			Matched []string `json:"matched_skills"`
			Listed  int      `json:"listed_skill_count"`
		} `json:"items"`
	}
	w := call("GET", "/api/v1/jobs/recommendations", "", "other-token", 200)
	if err = json.Unmarshal(w.Body.Bytes(), &recommended); err != nil || !recommended.NeedsSkills || len(recommended.Items) != 0 {
		t.Fatalf("empty profile response mismatch: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE users SET skills='Go, SQL' WHERE id IN ($1,$2)", owner, reviewer); err != nil {
		t.Fatal(err)
	}
	w = call("GET", "/api/v1/jobs/recommendations", "", "other-token", 200)
	recommended.Items = nil
	if err = json.Unmarshal(w.Body.Bytes(), &recommended); err != nil || recommended.NeedsSkills || len(recommended.Items) != 13 || len(recommended.Items[0].Matched) != 2 || recommended.Items[0].Listed != 2 {
		t.Fatalf("skill matches mismatch: %v", err)
	}
	call("POST", "/api/applications", fmt.Sprintf(`{"job_id":"%d"}`, jobID), "other-token", 200)
	if _, err = db.ExecContext(ctx, "INSERT INTO jobs(owner_id,title,company,location,description,skills) VALUES($1,'Reviewer listing','Synthetic','Remote','Test',ARRAY['go'])", reviewer); err != nil {
		t.Fatal(err)
	}
	w = call("GET", "/api/v1/jobs/recommendations", "", "other-token", 200)
	recommended.Items = nil
	if err = json.Unmarshal(w.Body.Bytes(), &recommended); err != nil || len(recommended.Items) != 12 {
		t.Fatalf("own or saved listing not excluded: %v", err)
	}
	w = call("GET", "/api/v1/jobs/recommendations", "", "owner-token", 200)
	recommended.Items = nil
	if err = json.Unmarshal(w.Body.Bytes(), &recommended); err != nil || len(recommended.Items) != 1 || len(recommended.Items[0].Matched) != 1 {
		t.Fatalf("owner exclusion mismatch: %v", err)
	}
	savedBody := `{"name":"Remote skills","workplace":"remote","skills":"Go, SQL","size":"5"}`
	w = call("POST", "/api/v1/saved-searches", savedBody, "owner-token", 200)
	var saved struct {
		ID int64 `json:"id"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &saved); err != nil || saved.ID <= 0 {
		t.Fatalf("saved search not created: %v", err)
	}
	for _, tc := range []struct{ method, path, payload string }{
		{"POST", "/api/v1/saved-searches", `{"name":"Race search"}`},
		{"PATCH", fmt.Sprintf("/api/v1/saved-searches/%d", saved.ID), `{"name":"Changed race search"}`},
		{"DELETE", fmt.Sprintf("/api/v1/saved-searches/%d", saved.ID), ""},
		{"PUT", fmt.Sprintf("/api/v1/saved-searches/%d/alert", saved.ID), `{"frequency":"off"}`},
	} {
		hold, e := db.BeginTx(ctx, nil)
		if e != nil {
			t.Fatal(e)
		}
		if e = lockApplicationOwner(ctx, hold, owner); e != nil {
			hold.Rollback()
			t.Fatal(e)
		}
		done := make(chan int, 1)
		go func() {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.payload))
			r.Header.Set("Authorization", "Bearer owner-token")
			w := httptest.NewRecorder()
			routes().ServeHTTP(w, r)
			done <- w.Code
		}()
		waiting := false
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
			if e = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query='SELECT id FROM users WHERE id=$1 FOR UPDATE')`).Scan(&waiting); e != nil {
				hold.Rollback()
				t.Fatal(e)
			}
			if waiting {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if !waiting {
			hold.Rollback()
			t.Fatalf("saved search %s did not wait for lock", tc.method)
		}
		if _, e = hold.ExecContext(ctx, "DELETE FROM sessions WHERE token=$1", tokenDigest("owner-token")); e != nil {
			hold.Rollback()
			t.Fatal(e)
		}
		if e = hold.Commit(); e != nil {
			t.Fatal(e)
		}
		if got := <-done; got != 401 {
			t.Fatalf("revoked saved search %s returned %d", tc.method, got)
		}
		var count int
		var name string
		if e = db.QueryRowContext(ctx, "SELECT count(*) FROM saved_job_searches WHERE user_id=$1", owner).Scan(&count); e != nil || count != 1 {
			t.Fatalf("saved search count changed: %v", e)
		}
		if e = db.QueryRowContext(ctx, "SELECT name FROM saved_job_searches WHERE id=$1", saved.ID).Scan(&name); e != nil || name != "Remote skills" {
			t.Fatalf("saved search changed: %v", e)
		}
		if _, e = db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')", tokenDigest("owner-token"), owner); e != nil {
			t.Fatal(e)
		}
	}
	savedPath := fmt.Sprintf("/api/v1/saved-searches/%d", saved.ID)
	t.Setenv("ENABLE_JOB_ALERT_SCANNER", "true")
	configure := func(user int64, frequency string, want int) {
		t.Helper()
		r := httptest.NewRequest("PUT", savedPath+"/alert", strings.NewReader(`{"frequency":"`+frequency+`"}`))
		r.SetPathValue("id", fmt.Sprint(saved.ID))
		if user == owner {
			r.Header.Set("Authorization", "Bearer owner-token")
		} else {
			r.Header.Set("Authorization", "Bearer other-token")
		}
		response := httptest.NewRecorder()
		configureJobAlert(response, r, user)
		if response.Code != want {
			t.Fatalf("alert setting %q: got %d, want %d", frequency, response.Code, want)
		}
	}
	configure(reviewer, "daily", 404)
	configure(owner, "hourly", 400)
	configure(owner, "daily", 200)
	var alertFrequency string
	var hasSchedule bool
	if err = db.QueryRowContext(ctx, "SELECT alert_frequency,alert_next_at>clock_timestamp() FROM saved_job_searches WHERE id=$1", saved.ID).Scan(&alertFrequency, &hasSchedule); err != nil || alertFrequency != "daily" || !hasSchedule {
		t.Fatalf("daily schedule: %s, %v", alertFrequency, err)
	}
	t.Setenv("ENABLE_JOB_ALERT_SCANNER", "false")
	configure(reviewer, "off", 404)
	configure(owner, "off", 200)
	configure(owner, "daily", 503)
	call("PATCH", "/api/notification-preferences", `{"job_alert_email":"true"}`, "owner-token", 503)
	call("PATCH", "/api/notification-preferences", `{"job_alert_email":"false"}`, "owner-token", 200)
	t.Setenv("ENABLE_JOB_ALERT_SCANNER", "true")
	configure(owner, "daily", 200)
	var generationBefore, generationAfter int64
	var scheduleBefore, scheduleAfter time.Time
	if err = db.QueryRowContext(ctx, "SELECT alert_generation,alert_next_at FROM saved_job_searches WHERE id=$1", saved.ID).Scan(&generationBefore, &scheduleBefore); err != nil {
		t.Fatal(err)
	}
	configure(owner, "daily", 200)
	if err = db.QueryRowContext(ctx, "SELECT alert_generation,alert_next_at FROM saved_job_searches WHERE id=$1", saved.ID).Scan(&generationAfter, &scheduleAfter); err != nil || generationAfter != generationBefore || !scheduleAfter.Equal(scheduleBefore) {
		t.Fatalf("repeated alert setting changed schedule: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE saved_job_searches SET alert_next_at=clock_timestamp()-interval '1 second' WHERE id=$1", saved.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `ALTER TABLE notifications ADD CONSTRAINT test_reject_job_alert CHECK(kind<>'job_alert') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	if err = deliverJobAlertBatch(ctx, db, owner, saved.ID); err == nil {
		t.Fatal("notification failure was not reported")
	}
	var rolledBackMatches int
	var stillDue bool
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM job_alert_matches WHERE search_id=$1", saved.ID).Scan(&rolledBackMatches); err != nil || rolledBackMatches != 0 {
		t.Fatalf("failed batch retained matches: %d, %v", rolledBackMatches, err)
	}
	if err = db.QueryRowContext(ctx, "SELECT alert_next_at<=clock_timestamp() FROM saved_job_searches WHERE id=$1", saved.ID).Scan(&stillDue); err != nil || !stillDue {
		t.Fatalf("failed batch lost due schedule: %v", err)
	}
	if _, err = db.ExecContext(ctx, `ALTER TABLE notifications DROP CONSTRAINT test_reject_job_alert`); err != nil {
		t.Fatal(err)
	}
	concurrentResults := make(chan error, 2)
	var alertWorkers sync.WaitGroup
	for i := 0; i < 2; i++ {
		alertWorkers.Add(1)
		go func() { defer alertWorkers.Done(); concurrentResults <- deliverJobAlertBatch(ctx, db, owner, saved.ID) }()
	}
	alertWorkers.Wait()
	close(concurrentResults)
	for workerErr := range concurrentResults {
		if workerErr != nil {
			t.Fatal(workerErr)
		}
	}
	var matchedCount, noticeCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM job_alert_matches WHERE search_id=$1 AND generation=$2", saved.ID, generationBefore).Scan(&matchedCount); err != nil || matchedCount != 13 {
		t.Fatalf("alert matches: %d, %v", matchedCount, err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='job_alert'", owner).Scan(&noticeCount); err != nil || noticeCount != 1 {
		t.Fatalf("alert notices: %d, %v", noticeCount, err)
	}
	var namedCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='job_alert' AND body LIKE '%13 opportunities%Remote skills%'", owner).Scan(&namedCount); err != nil || namedCount != 1 {
		t.Fatalf("alert summary: %d, %v", namedCount, err)
	}
	if err = db.QueryRowContext(ctx, "SELECT alert_next_at>clock_timestamp() FROM saved_job_searches WHERE id=$1", saved.ID).Scan(&hasSchedule); err != nil || !hasSchedule {
		t.Fatalf("alert was not rescheduled: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE saved_job_searches SET alert_next_at=clock_timestamp()-interval '1 second' WHERE id=$1", saved.ID); err != nil {
		t.Fatal(err)
	}
	if err = processDueJobAlerts(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='job_alert'", owner).Scan(&noticeCount); err != nil || noticeCount != 1 {
		t.Fatalf("duplicate alert notices: %d, %v", noticeCount, err)
	}
	// Exercise the opt-in scanner through the actual worker with an isolated DB.
	var workerJobID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO jobs(owner_id,title,company,location,description,workplace_type,skills) VALUES($1,'Worker alert fixture','Synthetic','Remote','Test','remote',ARRAY['go','sql']) RETURNING id`, owner).Scan(&workerJobID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE saved_job_searches SET alert_next_at=clock_timestamp()-interval '1 second' WHERE id=$1", saved.ID); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ENABLE_JOB_ALERT_SCANNER", "true")
	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); runEmailWorker(workerCtx) }()
	workerDeadline := time.Now().Add(15 * time.Second)
	processed := false
	for time.Now().Before(workerDeadline) {
		var count int
		if err = db.QueryRowContext(ctx, "SELECT count(*) FROM job_alert_matches WHERE search_id=$1 AND generation=$2 AND job_id=$3", saved.ID, generationBefore, workerJobID).Scan(&count); err != nil {
			break
		}
		if count == 1 {
			processed = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	stopWorker()
	select {
	case <-workerDone:
	case <-ctx.Done():
		t.Fatal("worker did not stop")
	}
	if err != nil || !processed {
		t.Fatalf("worker did not process due alert: %v", err)
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM notifications WHERE user_id=$1 AND dedupe_key=$2", owner, fmt.Sprintf("job-alert:%d:%d:%d", saved.ID, generationBefore, workerJobID)); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM jobs WHERE id=$1", workerJobID); err != nil {
		t.Fatal(err)
	}
	call("PATCH", "/api/notification-preferences", `{"job_alert_email":"true"}`, "owner-token", 200)
	var emailJobID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO jobs(owner_id,title,company,location,description,workplace_type,skills) VALUES($1,'Email alert fixture','Synthetic','Remote','Test','remote',ARRAY['go','sql']) RETURNING id`, owner).Scan(&emailJobID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE saved_job_searches SET alert_next_at=clock_timestamp()-interval '1 second' WHERE id=$1", saved.ID); err != nil {
		t.Fatal(err)
	}
	if err = deliverJobAlertBatch(ctx, db, owner, saved.ID); err != nil {
		t.Fatal(err)
	}
	var emailQueueID int64
	if err = db.QueryRowContext(ctx, "SELECT id FROM email_queue WHERE kind='job_alert' AND saved_search_id=$1 AND status='pending'", saved.ID).Scan(&emailQueueID); err != nil {
		t.Fatal(err)
	}
	cancelledCtx, cancelClaim := context.WithCancel(ctx)
	cancelClaim()
	if _, _, _, _, _, err = claimEmail(cancelledCtx, db, true); err == nil {
		t.Fatal("cancelled claim unexpectedly succeeded")
	}
	var untouched bool
	if err = db.QueryRowContext(ctx, "SELECT status='pending' AND attempts=0 FROM email_queue WHERE id=$1", emailQueueID).Scan(&untouched); err != nil || !untouched {
		t.Fatalf("cancelled claim changed pending email: %v", err)
	}
	var otherQueueID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload) VALUES('verification','fixture@example.invalid',decode('01','hex')) RETURNING id`).Scan(&otherQueueID); err != nil {
		t.Fatal(err)
	}
	otherClaim, otherKind, _, _, _, err := claimEmail(ctx, db, false)
	if err != nil || otherClaim != otherQueueID || otherKind != "verification" {
		t.Fatalf("paused alerts blocked other email: %v", err)
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM email_queue WHERE id=$1", otherQueueID); err != nil {
		t.Fatal(err)
	}
	_, _, _, _, _, err = claimEmail(ctx, db, false)
	if err != sql.ErrNoRows {
		t.Fatalf("paused job alert was claimed or query failed: %v", err)
	}
	claimedQueue, claimedKind, _, _, _, err := claimEmail(ctx, db, true)
	if err != nil || claimedQueue != emailQueueID || claimedKind != "job_alert" {
		t.Fatalf("enabled job alert was not claimed: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET lease_until=clock_timestamp()-interval '1 second' WHERE id=$1", emailQueueID); err != nil {
		t.Fatal(err)
	}
	_, _, _, _, _, err = claimEmail(ctx, db, false)
	if err != sql.ErrNoRows {
		t.Fatalf("paused expired alert lease was reclaimed: %v", err)
	}
	recoveredID, _, _, _, recoveredAttempt, err := claimEmail(ctx, db, true)
	if err != nil || recoveredID != emailQueueID || recoveredAttempt != 2 {
		t.Fatalf("expired alert lease was not recovered: %v", err)
	}
	updated, err := finishEmailAttempt(ctx, db, emailQueueID, 1, true)
	if err != nil || updated {
		t.Fatalf("stale attempt changed queue state: %v", err)
	}
	var retained bool
	if err = db.QueryRowContext(ctx, "SELECT status='processing' AND attempts=2 AND encrypted_payload IS NOT NULL FROM email_queue WHERE id=$1", emailQueueID).Scan(&retained); err != nil || !retained {
		t.Fatalf("reclaimed attempt was not retained: %v", err)
	}
	updated, err = finishEmailAttempt(ctx, db, emailQueueID, 2, false)
	if err != nil || !updated {
		t.Fatalf("failed email attempt was not scheduled for retry: %v", err)
	}
	if err = db.QueryRowContext(ctx, "SELECT status='pending' AND available_at>clock_timestamp() AND encrypted_payload IS NOT NULL FROM email_queue WHERE id=$1", emailQueueID).Scan(&retained); err != nil || !retained {
		t.Fatalf("retry lost payload or delay: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET available_at=clock_timestamp()-interval '1 second' WHERE id=$1", emailQueueID); err != nil {
		t.Fatal(err)
	}
	recoveredID, _, _, _, recoveredAttempt, err = claimEmail(ctx, db, true)
	if err != nil || recoveredID != emailQueueID || recoveredAttempt != 3 {
		t.Fatalf("scheduled retry not claimed: %v", err)
	}
	updated, err = finishEmailAttempt(ctx, db, emailQueueID, 3, true)
	if err != nil || !updated {
		t.Fatalf("successful email attempt not recorded: %v", err)
	}
	if err = db.QueryRowContext(ctx, "SELECT status='sent' AND encrypted_payload IS NULL AND sent_at IS NOT NULL FROM email_queue WHERE id=$1", emailQueueID).Scan(&retained); err != nil || !retained {
		t.Fatalf("sent email state invalid: %v", err)
	}
	exhaustedCipher, err := seal(make([]byte, 32), "synthetic exhausted fixture")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET status='processing',attempts=5,sent_at=NULL,encrypted_payload=$2,lease_until=clock_timestamp()-interval '1 second' WHERE id=$1", emailQueueID, exhaustedCipher); err != nil {
		t.Fatal(err)
	}
	if err = deadLetterExpiredEmail(ctx, db); err != nil {
		t.Fatal(err)
	}
	var exhaustedDead bool
	if err = db.QueryRowContext(ctx, "SELECT status='dead' AND encrypted_payload IS NULL AND lease_until IS NULL FROM email_queue WHERE id=$1", emailQueueID).Scan(&exhaustedDead); err != nil || !exhaustedDead {
		t.Fatalf("exhausted lease was not dead-lettered: %v", err)
	}
	// Restore the synthetic fixture so the remaining opt-out checks can run.
	payloadForFixture, err := json.Marshal(jobAlertEmailPayload{SearchID: saved.ID, Generation: generationBefore, Count: 1})
	if err != nil {
		t.Fatal(err)
	}
	restoredCipher, err := seal(make([]byte, 32), string(payloadForFixture))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET status='pending',attempts=0,lease_until=NULL,encrypted_payload=$2 WHERE id=$1", emailQueueID, restoredCipher); err != nil {
		t.Fatal(err)
	}
	var claimedID int64
	var claimedCipher []byte
	if err = db.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload,saved_search_id,saved_search_generation,status,attempts,lease_until) SELECT kind,recipient,encrypted_payload,saved_search_id,saved_search_generation,'processing',1,clock_timestamp()+interval '2 minutes' FROM email_queue WHERE id=$1 RETURNING id,encrypted_payload`, emailQueueID).Scan(&claimedID, &claimedCipher); err != nil {
		t.Fatal(err)
	}
	claimedPayload, err := unseal(make([]byte, 32), claimedCipher)
	if err != nil {
		t.Fatal(err)
	}
	emailCurrent, _, _, err := currentJobAlertEmail(ctx, db, "owner@example.invalid", claimedID, 1, claimedPayload)
	if err != nil || !emailCurrent {
		t.Fatalf("valid claimed job alert rejected: %v", err)
	}
	emailCurrent, _, _, err = currentJobAlertEmail(ctx, db, "other@example.invalid", claimedID, 1, claimedPayload)
	if err != nil || emailCurrent {
		t.Fatalf("wrong job alert recipient accepted: %v", err)
	}
	call("PATCH", "/api/notification-preferences", `{"job_alert_email":"false"}`, "owner-token", 200)
	var cancelled bool
	if err = db.QueryRowContext(ctx, "SELECT status='dead' AND encrypted_payload IS NULL FROM email_queue WHERE id=$1", emailQueueID).Scan(&cancelled); err != nil || !cancelled {
		t.Fatalf("job alert email opt-out did not cancel: %v", err)
	}
	emailCurrent, _, _, err = currentJobAlertEmail(ctx, db, "owner@example.invalid", claimedID, 1, claimedPayload)
	if err != nil || emailCurrent {
		t.Fatalf("claimed job alert remained eligible after opt-out: %v", err)
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM email_queue WHERE id=$1", claimedID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM notifications WHERE user_id=$1 AND dedupe_key=$2", owner, fmt.Sprintf("job-alert:%d:%d:%d", saved.ID, generationBefore, emailJobID)); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM jobs WHERE id=$1", emailJobID); err != nil {
		t.Fatal(err)
	}
	var badSearchID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO saved_job_searches(user_id,name,filters,alert_frequency,alert_next_at) VALUES($1,'Invalid alert fixture','{"unknown":"value"}'::jsonb,'daily',clock_timestamp()-interval '2 minutes') RETURNING id`, owner).Scan(&badSearchID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE saved_job_searches SET alert_next_at=clock_timestamp()-interval '1 minute' WHERE id=$1", saved.ID); err != nil {
		t.Fatal(err)
	}
	if err = processDueJobAlerts(ctx, db); err == nil {
		t.Fatal("invalid search failure not reported")
	}
	var deferred bool
	var failures int
	if err = db.QueryRowContext(ctx, "SELECT alert_retry_at>clock_timestamp(),alert_failures FROM saved_job_searches WHERE id=$1", badSearchID).Scan(&deferred, &failures); err != nil || !deferred || failures != 1 {
		t.Fatalf("failed search not deferred: %d, %v", failures, err)
	}
	if err = deliverJobAlertBatch(ctx, db, owner, badSearchID); err != nil {
		t.Fatalf("deferred search ran early: %v", err)
	}
	if err = db.QueryRowContext(ctx, "SELECT alert_next_at>clock_timestamp() FROM saved_job_searches WHERE id=$1", saved.ID).Scan(&hasSchedule); err != nil || !hasSchedule {
		t.Fatalf("healthy search was blocked: %v", err)
	}
	statsResponse := httptest.NewRecorder()
	jobAlertStats(statsResponse, httptest.NewRequest("GET", "/", nil), owner)
	var alertStats []struct {
		Enabled     int `json:"enabled"`
		Due         int `json:"due"`
		EligibleDue int `json:"eligible_due"`
		Deferred    int `json:"deferred"`
		Failing     int `json:"failing"`
	}
	if err = json.Unmarshal(statsResponse.Body.Bytes(), &alertStats); err != nil || len(alertStats) != 1 || alertStats[0].Enabled != 2 || alertStats[0].Due != 1 || alertStats[0].EligibleDue != 0 || alertStats[0].Deferred != 1 || alertStats[0].Failing != 1 {
		t.Fatalf("alert counts mismatch: %+v, %v", alertStats, err)
	}
	deleteCipher, err := seal(make([]byte, 32), fmt.Sprintf(`{"search_id":%d,"generation":1,"count":1}`, badSearchID))
	if err != nil {
		t.Fatal(err)
	}
	var deleteQueueID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload,saved_search_id,saved_search_generation) VALUES('job_alert','owner@example.invalid',$1,$2,1) RETURNING id`, deleteCipher, badSearchID).Scan(&deleteQueueID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM saved_job_searches WHERE id=$1", badSearchID); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "SELECT status='dead' AND encrypted_payload IS NULL AND saved_search_id IS NULL FROM email_queue WHERE id=$1", deleteQueueID).Scan(&cancelled); err != nil || !cancelled {
		t.Fatalf("deleted search did not cancel queued email: %v", err)
	}
	call("PATCH", "/api/notification-preferences", `{"job_alert_email":"true"}`, "owner-token", 200)
	changePayload := fmt.Sprintf(`{"search_id":%d,"generation":%d,"count":1}`, saved.ID, generationBefore)
	changeCipher, err := seal(make([]byte, 32), changePayload)
	if err != nil {
		t.Fatal(err)
	}
	var changePending, changeClaimed int64
	if err = db.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload,saved_search_id,saved_search_generation) VALUES('job_alert','owner@example.invalid',$1,$2,$3) RETURNING id`, changeCipher, saved.ID, generationBefore).Scan(&changePending); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload,saved_search_id,saved_search_generation,status,attempts,lease_until) VALUES('job_alert','owner@example.invalid',$1,$2,$3,'processing',1,clock_timestamp()+interval '2 minutes') RETURNING id`, changeCipher, saved.ID, generationBefore).Scan(&changeClaimed); err != nil {
		t.Fatal(err)
	}
	configure(owner, "weekly", 200)
	if err = db.QueryRowContext(ctx, "SELECT status='dead' AND encrypted_payload IS NULL FROM email_queue WHERE id=$1", changePending).Scan(&cancelled); err != nil || !cancelled {
		t.Fatalf("changed search did not cancel queued email: %v", err)
	}
	emailCurrent, _, _, err = currentJobAlertEmail(ctx, db, "owner@example.invalid", changeClaimed, 1, changePayload)
	if err != nil || emailCurrent {
		t.Fatalf("changed search left claimed email eligible: %v", err)
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM email_queue WHERE id=$1", changeClaimed); err != nil {
		t.Fatal(err)
	}
	call("PATCH", "/api/notification-preferences", `{"job_alert_email":"false"}`, "owner-token", 200)
	var outdatedCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='job_alert' AND saved_search_id=$2 AND obsolete_at IS NOT NULL", owner, saved.ID).Scan(&outdatedCount); err != nil || outdatedCount != 1 {
		t.Fatalf("changed alert not marked outdated: %d, %v", outdatedCount, err)
	}
	configure(owner, "off", 200)
	if err = db.QueryRowContext(ctx, "SELECT alert_frequency,alert_next_at IS NULL FROM saved_job_searches WHERE id=$1", saved.ID).Scan(&alertFrequency, &hasSchedule); err != nil || alertFrequency != "off" || !hasSchedule {
		t.Fatalf("disabled schedule: %s, %v", alertFrequency, err)
	}
	call("POST", "/api/v1/saved-searches", savedBody, "owner-token", 409)
	call("GET", savedPath+"/run", "", "other-token", 404)
	call("PATCH", savedPath, savedBody, "other-token", 404)
	call("DELETE", savedPath, "", "other-token", 404)
	w = call("GET", savedPath+"/run?page=2", "", "owner-token", 200)
	var savedPage jobPage
	if err = json.Unmarshal(w.Body.Bytes(), &savedPage); err != nil || savedPage.Total != 13 || len(savedPage.Items) != 5 {
		t.Fatalf("saved search returned incorrect results: %v", err)
	}
	call("PATCH", savedPath, `{"name":"Renamed","q":"Backend trainee"}`, "owner-token", 200)
	w = call("GET", savedPath+"/run", "", "owner-token", 200)
	savedPage = jobPage{}
	if err = json.Unmarshal(w.Body.Bytes(), &savedPage); err != nil || savedPage.Total != 1 {
		t.Fatalf("updated saved search mismatch: %v", err)
	}
	call("DELETE", savedPath, "", "owner-token", 200)
	call("GET", savedPath+"/run", "", "owner-token", 404)
	var reviewID int64
	if err = db.QueryRowContext(ctx, "INSERT INTO job_verification_requests(job_id,requester_id,evidence,status,reviewer_id,review_note,reviewed_at) VALUES($1,$2,'test evidence','approved',$3,'test review',now()) RETURNING id", jobID, owner, reviewer).Scan(&reviewID); err != nil {
		t.Fatal(err)
	}
	editPath := fmt.Sprintf("/api/jobs/%d", jobID)
	unchanged := `{"edit_version":"1","title":"Backend trainee","company":"Synthetic","location":"Remote","description":"Test","workplace_type":"remote","employment_type":"internship","salary_min":"10","salary_currency":"USD","salary_period":"hour","skills":"Go, SQL"}`
	call("PATCH", editPath, unchanged, "other-token", 404)
	call("PATCH", editPath, unchanged, "owner-token", 200)
	call("PATCH", editPath, strings.Replace(unchanged, `"edit_version":"1",`, "", 1), "owner-token", 400)
	duplicateEdit := strings.Replace(unchanged, `"title":"Backend trainee"`, `"title":" go analyst 00 "`, 1)
	call("PATCH", editPath, duplicateEdit, "owner-token", 409)

	var status string
	if err = db.QueryRowContext(ctx, "SELECT status FROM job_verification_requests WHERE id=$1", reviewID).Scan(&status); err != nil || status != "approved" {
		t.Fatalf("unchanged listing lost review: %v", err)
	}
	changed := strings.Replace(unchanged, `"description":"Test"`, `"description":"Updated description"`, 1)
	call("PATCH", editPath, changed, "owner-token", 200)
	if err = db.QueryRowContext(ctx, "SELECT status FROM job_verification_requests WHERE id=$1", reviewID).Scan(&status); err != nil || status != "revoked" {
		t.Fatalf("changed listing kept review: %v", err)
	}
	var history int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM job_verification_history WHERE request_id=$1 AND new_status='revoked'", reviewID).Scan(&history); err != nil || history != 1 {
		t.Fatalf("review invalidation missing history: %v", err)
	}
	edited := get("/api/v1/jobs?q=Backend+trainee&workplace=remote&skills=go%2Csql", 200)
	if edited.Total != 1 || edited.Items[0].Verified {
		t.Fatal("changed listing still shows review badge")
	}
	expirationPath := fmt.Sprintf("/api/jobs/%d/expiration", jobID)
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	call("PUT", expirationPath, fmt.Sprintf(`{"expires_at":%q}`, future), "other-token", 404)
	call("PUT", expirationPath, `{"expires_at":"bad"}`, "owner-token", 400)
	call("PUT", expirationPath, fmt.Sprintf(`{"expires_at":%q}`, future), "owner-token", 200)
	if _, err = db.ExecContext(ctx, "UPDATE jobs SET expires_at=now()-interval '1 minute' WHERE id=$1", jobID); err != nil {
		t.Fatal(err)
	}
	if get("/api/v1/jobs?q=Backend+trainee", 200).Total != 0 {
		t.Fatal("expired listing discoverable")
	}
	ownerJobPath := fmt.Sprintf("/api/my-jobs/%d", jobID)
	call("GET", ownerJobPath, "", "other-token", 404)
	if page := call("GET", ownerJobPath, "", "owner-token", 200); !strings.Contains(page.Body.String(), "Updated description") {
		t.Fatal("owner cannot inspect expired listing")
	}
	expiredEdit := strings.Replace(strings.Replace(changed, `"edit_version":"1"`, `"edit_version":"2"`, 1), `"description":"Updated description"`, `"description":"Edited while expired"`, 1)
	call("PATCH", editPath, expiredEdit, "owner-token", 200)
	var editVersion int64
	if err = db.QueryRowContext(ctx, "SELECT edit_version FROM jobs WHERE id=$1", jobID).Scan(&editVersion); err != nil {
		t.Fatal(err)
	}
	staleEdit := strings.Replace(expiredEdit, `"edit_version":"2"`, fmt.Sprintf(`"edit_version":"%d"`, editVersion-1), 1)
	call("PATCH", editPath, staleEdit, "owner-token", 409)
	currentEdit := strings.Replace(expiredEdit, `"edit_version":"2"`, fmt.Sprintf(`"edit_version":"%d"`, editVersion), 1)
	call("PATCH", editPath, currentEdit, "owner-token", 200)

	if get("/api/v1/jobs?q=Backend+trainee", 200).Total != 0 {
		t.Fatal("editing reopened expired listing")
	}

	call("POST", "/api/referrals", fmt.Sprintf(`{"job_id":"%d","message":"test"}`, jobID), "other-token", 404)
	call("PUT", expirationPath, `{"expires_at":""}`, "owner-token", 200)
	call("GET", fmt.Sprintf("/api/jobs/%d/expiration-history", jobID), "", "other-token", 404)
	var expirationHistory []struct {
		ExpiresAt *time.Time `json:"expires_at"`
	}
	expirationPage := call("GET", fmt.Sprintf("/api/jobs/%d/expiration-history", jobID), "", "owner-token", 200)
	if err = json.Unmarshal(expirationPage.Body.Bytes(), &expirationHistory); err != nil || len(expirationHistory) != 2 || expirationHistory[0].ExpiresAt != nil {
		t.Fatalf("expiration history mismatch: %v", err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO job_expiration_history(job_id,owner_id,expires_at) SELECT $1,$2,now()+n*interval '1 hour' FROM generate_series(1,55) n`, jobID, owner); err != nil {
		t.Fatal(err)
	}
	type expirationRow struct {
		ID int64 `json:"id"`
	}
	var firstHistory, nextHistory []expirationRow
	historyURL := fmt.Sprintf("/api/jobs/%d/expiration-history", jobID)
	page1 := call("GET", historyURL, "", "owner-token", 200)
	if err = json.Unmarshal(page1.Body.Bytes(), &firstHistory); err != nil || len(firstHistory) != 50 {
		t.Fatalf("first expiration page mismatch: %v", err)
	}
	page2 := call("GET", fmt.Sprintf("%s?before=%d", historyURL, firstHistory[49].ID), "", "owner-token", 200)
	if err = json.Unmarshal(page2.Body.Bytes(), &nextHistory); err != nil || len(nextHistory) != 7 || nextHistory[0].ID >= firstHistory[49].ID {
		t.Fatalf("second expiration page mismatch: %v", err)
	}
	call("GET", historyURL+"?before=bad", "", "owner-token", 400)

	call("GET", "/api/my-jobs?before=bad", "", "owner-token", 400)

	if get("/api/v1/jobs?q=Backend+trainee", 200).Total != 1 {
		t.Fatal("reopened listing unavailable")
	}
	// Two distinct edits based on one version must not both succeed.
	if err = db.QueryRowContext(ctx, "SELECT edit_version FROM jobs WHERE id=$1", jobID).Scan(&editVersion); err != nil {
		t.Fatal(err)
	}
	statuses := make(chan int, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, description := range []string{"Concurrent one", "Concurrent two"} {
		wg.Add(1)
		go func(text string) {
			defer wg.Done()
			payload := fmt.Sprintf(`{"edit_version":"%d","title":"Backend trainee","company":"Synthetic","location":"Remote","description":%q}`, editVersion, text)
			r := httptest.NewRequest("PATCH", editPath, strings.NewReader(payload))
			r.Header.Set("Authorization", "Bearer owner-token")
			w := httptest.NewRecorder()
			<-start
			routes().ServeHTTP(w, r)
			statuses <- w.Code
		}(description)
	}
	close(start)
	wg.Wait()
	close(statuses)
	successes, conflicts := 0, 0
	for code := range statuses {
		if code == 200 {
			successes++
		} else if code == 409 {
			conflicts++
		} else {
			t.Fatalf("unexpected concurrent edit status %d", code)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent edits: %d successes, %d conflicts", successes, conflicts)
	}

}
