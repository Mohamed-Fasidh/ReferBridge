package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

type exportDeadlineRecorder struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (r *exportDeadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	r.deadline = deadline
	return nil
}

type delayedExportWriter struct {
	http.ResponseWriter
	delayed bool
}

type blockedExportWriter struct {
	*httptest.ResponseRecorder
	started chan<- struct{}
	release <-chan struct{}
	waited  bool
}

func (r *blockedExportWriter) Write(p []byte) (int, error) {
	if !r.waited {
		r.waited = true
		r.started <- struct{}{}
		<-r.release
	}
	return r.ResponseRecorder.Write(p)
}

func (r *delayedExportWriter) Unwrap() http.ResponseWriter { return r.ResponseWriter }
func (r *delayedExportWriter) Write(p []byte) (int, error) {
	if !r.delayed {
		r.delayed = true
		time.Sleep(1200 * time.Millisecond)
	}
	return r.ResponseWriter.Write(p)
}

func TestNotificationOwnershipAndPreferences(t *testing.T) {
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
	// Migrations and all subsequent database assertions share this deadline.
	// Allow time for slower isolated Docker databases without unbounded waits.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	schema := "rb_notifications_test_" + random()[:16]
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
	insertUser := func(email, token string) int64 {
		t.Helper()
		var id int64
		if e := db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES($1,'test',now()) RETURNING id", email).Scan(&id); e != nil {
			t.Fatal(e)
		}
		if _, e := db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')", tokenDigest(token), id); e != nil {
			t.Fatal(e)
		}
		return id
	}
	owner := insertUser("owner@example.invalid", "owner-token")
	requester := insertUser("requester@example.invalid", "requester-token")
	_ = insertUser("other@example.invalid", "other-token")
	var jobID int64
	if err = db.QueryRowContext(ctx, "INSERT INTO jobs(owner_id,title,company,location,description) VALUES($1,'Test','Test','Remote','Test') RETURNING id", owner).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE jobs SET workplace_type='remote',employment_type='full_time',experience_level='senior',salary_min=100,salary_max=200,salary_currency='USD',salary_period='year',skills=ARRAY['Go','SQL'] WHERE id=$1`, jobID); err != nil {
		t.Fatal(err)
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
	t.Setenv("METRICS_TOKEN", strings.Repeat("m", 32))
	call("GET", "/api/metrics", "", "owner-token", 401)
	metricPage := call("GET", "/api/metrics", "", strings.Repeat("m", 32), 200)
	if !strings.Contains(metricPage.Body.String(), "referbridge_database_up 1") || !strings.Contains(metricPage.Body.String(), "referbridge_email_queue_messages") || strings.Contains(metricPage.Body.String(), "owner@example.invalid") || strings.Contains(metricPage.Body.String(), strings.Repeat("m", 32)) || metricPage.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("metrics exposed sensitive data or omitted expected aggregates")
	}
	call("GET", "/api/account/export", "", "", 401)
	var exportApplicationID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO applications(user_id,title_snapshot,company_snapshot,status) VALUES($1,'Export sample','Sample','applied') RETURNING id`, owner).Scan(&exportApplicationID); err != nil {
		t.Fatal(err)
	}
	var exportInterviewID int64
	if err = db.QueryRowContext(ctx, `INSERT INTO interviews(application_id,title,starts_at,time_zone) VALUES($1,'Export interview',now()+interval '7 days','UTC') RETURNING id`, exportApplicationID).Scan(&exportInterviewID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE applications SET reminder_at=now()+interval '2 days',board_position=42 WHERE id=$1`, exportApplicationID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO notification_preferences(user_id,message_in_app) VALUES($1,false) ON CONFLICT(user_id) DO UPDATE SET message_in_app=false`, owner); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO saved_job_searches(user_id,name,filters,alert_frequency,alert_next_at) VALUES($1,'Export search','{"q":"engineer"}'::jsonb,'daily',now()+interval '1 day')`, owner); err != nil {
		t.Fatal(err)
	}
	exportPeer := insertUser("export-peer@example.invalid", "export-peer-token")
	var exportPeerJob, exportReferral, ownReport, peerReport, ownReview, peerReview int64
	if err = db.QueryRowContext(ctx, `INSERT INTO jobs(owner_id,title,company,location,description) VALUES($1,'Export peer job','Synthetic','Remote','Synthetic') RETURNING id`, exportPeer).Scan(&exportPeerJob); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO referrals(user_id,job_id,message) VALUES($1,$2,'Owner export referral') RETURNING id`, owner, exportPeerJob).Scan(&exportReferral); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO reports(user_id,job_id,reason) VALUES($1,$2,'Owner export report') RETURNING id`, owner, exportPeerJob).Scan(&ownReport); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO reports(user_id,job_id,reason) VALUES($1,$2,'Peer private report') RETURNING id`, exportPeer, jobID).Scan(&peerReport); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO job_verification_requests(job_id,requester_id,evidence,review_note) VALUES($1,$2,'Owner export evidence','Private reviewer note') RETURNING id`, jobID, owner).Scan(&ownReview); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO job_verification_requests(job_id,requester_id,evidence) VALUES($1,$2,'Peer private evidence') RETURNING id`, exportPeerJob, exportPeer).Scan(&peerReview); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO professional_connections(requester_id,recipient_id) VALUES($1,$2)`, owner, exportPeer); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO user_blocks(blocker_id,blocked_id) VALUES($1,$2)`, owner, exportPeer); err != nil {
		t.Fatal(err)
	}
	ownerExport := call("GET", "/api/account/export", "", "owner-token", 200)
	var extraExport struct {
		Reports []struct {
			Reason string `json:"reason"`
		} `json:"submitted_reports"`
		Reviews []struct {
			Evidence string `json:"evidence"`
		} `json:"submitted_verification_requests"`
		Referrals []struct {
			ReferralID int64 `json:"referral_id"`
		} `json:"outgoing_referral_history"`
	}
	if err = json.Unmarshal(ownerExport.Body.Bytes(), &extraExport); err != nil || len(extraExport.Reports) != 1 || extraExport.Reports[0].Reason != "Owner export report" || len(extraExport.Reviews) != 1 || extraExport.Reviews[0].Evidence != "Owner export evidence" || len(extraExport.Referrals) != 1 || extraExport.Referrals[0].ReferralID != exportReferral || strings.Contains(ownerExport.Body.String(), "Peer private report") || strings.Contains(ownerExport.Body.String(), "Peer private evidence") || strings.Contains(ownerExport.Body.String(), "Private reviewer note") {
		t.Fatalf("additional account export ownership failed: %v", err)
	}
	deadlineProbe := &exportDeadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	exportAccountData(deadlineProbe, httptest.NewRequest("GET", "/api/account/export", nil), owner)
	if deadlineProbe.Code != 200 || !json.Valid(deadlineProbe.Body.Bytes()) || time.Until(deadlineProbe.deadline) < time.Minute || time.Until(deadlineProbe.deadline) > 2*time.Minute {
		t.Fatal("export write deadline not applied")
	}
	slowServer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		exportAccountData(&delayedExportWriter{ResponseWriter: w}, r, owner)
	}))
	slowServer.Config.WriteTimeout = time.Second
	slowServer.Start()
	defer slowServer.Close()
	slowResponse, err := slowServer.Client().Get(slowServer.URL)
	if err != nil {
		t.Fatalf("slow export connection failed: %v", err)
	}
	slowBody, err := io.ReadAll(slowResponse.Body)
	slowResponse.Body.Close()
	if err != nil || slowResponse.StatusCode != 200 || !json.Valid(slowBody) {
		t.Fatalf("slow export did not complete: %v", err)
	}
	started, release := make(chan struct{}, 2), make(chan struct{})
	done := make(chan *httptest.ResponseRecorder, 2)
	for i := 0; i < 2; i++ {
		go func() {
			rec := httptest.NewRecorder()
			exportAccountData(&blockedExportWriter{ResponseRecorder: rec, started: started, release: release}, httptest.NewRequest("GET", "/api/account/export", nil), owner)
			done <- rec
		}()
	}
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(10 * time.Second):
			close(release)
			t.Fatal("export did not reach blocked write")
		}
	}
	busy := httptest.NewRecorder()
	exportAccountData(busy, httptest.NewRequest("GET", "/api/account/export", nil), owner)
	close(release)
	for i := 0; i < 2; i++ {
		select {
		case completed := <-done:
			if completed.Code != 200 || !json.Valid(completed.Body.Bytes()) {
				t.Fatal("blocked export did not finish")
			}
		case <-time.After(10 * time.Second):
			t.Fatal("blocked export did not finish")
		}
	}
	if busy.Code != http.StatusTooManyRequests {
		t.Fatalf("third export returned %d", busy.Code)
	}
	recovered := httptest.NewRecorder()
	exportAccountData(recovered, httptest.NewRequest("GET", "/api/account/export", nil), owner)
	if recovered.Code != 200 || !json.Valid(recovered.Body.Bytes()) {
		t.Fatal("export capacity not restored")
	}
	var exported struct {
		History []struct {
			ApplicationID int64  `json:"application_id"`
			Status        string `json:"status"`
		} `json:"application_status_history"`
		Preferences []struct {
			MessageInApp bool `json:"message_in_app"`
		} `json:"notification_preferences"`
		Interviews []struct {
			InterviewID int64  `json:"interview_id"`
			Event       string `json:"event"`
		} `json:"interview_history"`
		Applications []struct {
			BoardPosition int        `json:"board_position"`
			ReminderAt    *time.Time `json:"reminder_at"`
		} `json:"applications"`
		Jobs []struct {
			Skills    []string `json:"skills"`
			SalaryMin int      `json:"salary_min"`
			Workplace string   `json:"workplace_type"`
		} `json:"posted_jobs"`
		Searches []struct {
			Filters   map[string]string `json:"filters"`
			Frequency string            `json:"alert_frequency"`
		} `json:"saved_searches"`
		Connections []struct {
			Requester int64 `json:"requester_id"`
			Recipient int64 `json:"recipient_id"`
		} `json:"connections"`
		Blocks []struct {
			Blocked int64 `json:"blocked_id"`
		} `json:"blocks"`
	}
	if err = json.Unmarshal(ownerExport.Body.Bytes(), &exported); err != nil || len(exported.History) != 1 || exported.History[0].ApplicationID != exportApplicationID || exported.History[0].Status != "applied" || len(exported.Preferences) != 1 || exported.Preferences[0].MessageInApp {
		t.Fatalf("missing exported history or preferences: %v", err)
	}
	if len(exported.Interviews) != 1 || exported.Interviews[0].InterviewID != exportInterviewID || exported.Interviews[0].Event != "scheduled" || len(exported.Applications) != 1 || exported.Applications[0].BoardPosition != 42 || exported.Applications[0].ReminderAt == nil {
		t.Fatal("missing interview history or application reminder")
	}
	if len(exported.Jobs) != 1 || len(exported.Jobs[0].Skills) != 2 || exported.Jobs[0].Skills[0] != "Go" || exported.Jobs[0].SalaryMin != 100 || exported.Jobs[0].Workplace != "remote" {
		t.Fatal("missing structured job details")
	}
	if len(exported.Searches) != 1 || exported.Searches[0].Filters["q"] != "engineer" || exported.Searches[0].Frequency != "daily" {
		t.Fatal("saved search filters or frequency missing")
	}
	if len(exported.Connections) != 1 || exported.Connections[0].Requester != owner || exported.Connections[0].Recipient != exportPeer || len(exported.Blocks) != 1 || exported.Blocks[0].Blocked != exportPeer {
		t.Fatal("owner connection or block missing")
	}
	if strings.Contains(ownerExport.Body.String(), "export-peer@example.invalid") {
		t.Fatal("peer private profile leaked into owner export")
	}
	peerExport := call("GET", "/api/account/export", "", "export-peer-token", 200)
	var peerData struct {
		Blocks []json.RawMessage `json:"blocks"`
	}
	if err = json.Unmarshal(peerExport.Body.Bytes(), &peerData); err != nil || len(peerData.Blocks) != 0 {
		t.Fatal("another user's block leaked into peer export")
	}
	if !strings.Contains(ownerExport.Body.String(), "owner@example.invalid") || !strings.Contains(ownerExport.Body.String(), `"title":"Test"`) || strings.Contains(ownerExport.Body.String(), "requester@example.invalid") || strings.Contains(ownerExport.Body.String(), "owner-token") || strings.Contains(ownerExport.Body.String(), `"password"`) || ownerExport.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("account export ownership, secret exclusion, or cache policy is incorrect")
	}
	requesterExport := call("GET", "/api/account/export", "", "requester-token", 200)
	var otherData struct {
		History          []json.RawMessage `json:"application_status_history"`
		InterviewHistory []json.RawMessage `json:"interview_history"`
		Connections      []json.RawMessage `json:"connections"`
		Blocks           []json.RawMessage `json:"blocks"`
	}
	if err = json.Unmarshal(requesterExport.Body.Bytes(), &otherData); err != nil || len(otherData.History) != 0 || len(otherData.InterviewHistory) != 0 || len(otherData.Connections) != 0 || len(otherData.Blocks) != 0 {
		t.Fatalf("another user's history exported: %v", err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE notification_preferences SET message_in_app=true WHERE user_id=$1`, owner); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(requesterExport.Body.String(), "requester@example.invalid") || strings.Contains(requesterExport.Body.String(), "owner@example.invalid") || strings.Contains(requesterExport.Body.String(), `"title":"Test"`) {
		t.Fatal("account export leaked another user's information")
	}
	if _, err = db.ExecContext(ctx, `DELETE FROM reports WHERE id IN ($1,$2)`, ownReport, peerReport); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `DELETE FROM job_verification_requests WHERE id IN ($1,$2)`, ownReview, peerReview); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `DELETE FROM referrals WHERE id=$1`, exportReferral); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `DELETE FROM jobs WHERE id=$1`, exportPeerJob); err != nil {
		t.Fatal(err)
	}
	// Large sections must be complete rather than truncated at 1,000 rows.
	if _, err = db.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,title,body,dedupe_key) SELECT $1,'security','Export limit fixture','Synthetic', 'export-limit:' || n FROM generate_series(1,1001) n`, owner); err != nil {
		t.Fatal(err)
	}
	largeExport := call("GET", "/api/account/export", "", "owner-token", 200)
	var largeData struct {
		Notifications []struct {
			Title string `json:"title"`
		} `json:"notifications"`
	}
	if err = json.Unmarshal(largeExport.Body.Bytes(), &largeData); err != nil {
		t.Fatalf("invalid large export: %v", err)
	}
	var fixtureCount int
	for _, n := range largeData.Notifications {
		if n.Title == "Export limit fixture" {
			fixtureCount++
		}
	}
	if fixtureCount != 1001 {
		t.Fatalf("large export lost records: got %d", fixtureCount)
	}
	if _, err = db.ExecContext(ctx, `DELETE FROM notifications WHERE user_id=$1 AND dedupe_key LIKE 'export-limit:%'`, owner); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `ALTER TABLE interview_history RENAME TO interview_history_test_hidden`); err != nil {
		t.Fatal(err)
	}
	incomplete := call("GET", "/api/account/export", "", "owner-token", 200)
	if json.Valid(incomplete.Body.Bytes()) {
		t.Fatal("failed export returned valid JSON")
	}
	if _, err = db.ExecContext(ctx, `ALTER TABLE interview_history_test_hidden RENAME TO interview_history`); err != nil {
		t.Fatal(err)
	}
	savedPath := fmt.Sprintf("/api/saved-jobs/%d", jobID)
	call("PUT", savedPath, "", "requester-token", 200)
	call("PUT", savedPath, "", "requester-token", 200)
	call("GET", savedPath, "", "requester-token", 200)
	call("GET", savedPath, "", "other-token", 404)
	call("GET", "/api/saved-jobs?before=invalid", "", "requester-token", 400)
	var savedCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM saved_jobs WHERE user_id=$1 AND job_id=$2", requester, jobID).Scan(&savedCount); err != nil || savedCount != 1 {
		t.Fatalf("saved job duplication: %d, %v", savedCount, err)
	}
	otherSaved := call("GET", "/api/saved-jobs", "", "other-token", 200)
	if strings.Contains(otherSaved.Body.String(), "Test") {
		t.Fatal("saved jobs exposed to another account")
	}
	call("DELETE", savedPath, "", "other-token", 200)
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM saved_jobs WHERE user_id=$1 AND job_id=$2", requester, jobID).Scan(&savedCount); err != nil || savedCount != 1 {
		t.Fatalf("another account removed saved job: %d, %v", savedCount, err)
	}
	call("DELETE", savedPath, "", "requester-token", 200)
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM saved_jobs WHERE user_id=$1 AND job_id=$2", requester, jobID).Scan(&savedCount); err != nil || savedCount != 0 {
		t.Fatalf("saved job was not removed: %d, %v", savedCount, err)
	}
	// Page boundaries stay owner-scoped and do not repeat or skip saved jobs.
	if _, err = db.ExecContext(ctx, `WITH created AS (INSERT INTO jobs(owner_id,title,company,location,description) SELECT $1,'Saved paging fixture','Test','Remote','Synthetic' FROM generate_series(1,51) RETURNING id) INSERT INTO saved_jobs(user_id,job_id) SELECT $2,id FROM created`, owner, requester); err != nil {
		t.Fatal(err)
	}
	firstPage := call("GET", "/api/saved-jobs", "", "requester-token", 200)
	var first []struct {
		ID int64 `json:"id"`
	}
	if err = json.Unmarshal(firstPage.Body.Bytes(), &first); err != nil || len(first) != 50 {
		t.Fatalf("first saved page: %d, %v", len(first), err)
	}
	secondPage := call("GET", fmt.Sprintf("/api/saved-jobs?before=%d", first[len(first)-1].ID), "", "requester-token", 200)
	var second []struct {
		ID int64 `json:"id"`
	}
	if err = json.Unmarshal(secondPage.Body.Bytes(), &second); err != nil || len(second) != 1 || second[0].ID >= first[len(first)-1].ID {
		t.Fatalf("second saved page: %d, %v", len(second), err)
	}
	call("GET", fmt.Sprintf("/api/saved-jobs/%d", second[0].ID), "", "other-token", 404)
	if _, err = db.ExecContext(ctx, "DELETE FROM jobs WHERE owner_id=$1 AND title='Saved paging fixture'", owner); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM saved_jobs WHERE user_id=$1", requester).Scan(&savedCount); err != nil || savedCount != 0 {
		t.Fatalf("deleted jobs remain saved: %d, %v", savedCount, err)
	}
	call("PUT", savedPath, "", "requester-token", 200)
	if _, err = db.ExecContext(ctx, "UPDATE jobs SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1", jobID); err != nil {
		t.Fatal(err)
	}
	expiredDetail := call("GET", savedPath, "", "requester-token", 200)
	var expiredJob struct {
		Expired bool `json:"expired"`
	}
	if err = json.Unmarshal(expiredDetail.Body.Bytes(), &expiredJob); err != nil || !expiredJob.Expired {
		t.Fatalf("saved expired listing not labeled: %v", err)
	}
	call("PUT", savedPath, "", "other-token", 404)
	call("POST", "/api/referrals", fmt.Sprintf(`{"job_id":"%d","message":"Expired fixture"}`, jobID), "requester-token", 404)
	call("DELETE", savedPath, "", "requester-token", 200)
	if _, err = db.ExecContext(ctx, "UPDATE jobs SET expires_at=NULL WHERE id=$1", jobID); err != nil {
		t.Fatal(err)
	}

	// Exhausted public email buckets retain generic responses and do not queue mail.
	for _, scope := range []string{"verification-request", "password-recovery"} {
		bucket := authRateBucket(make([]byte, 32), scope, "unknown@example.invalid")
		if _, err = db.ExecContext(ctx, "INSERT INTO auth_rate_limits(bucket,attempts,window_started) VALUES($1,5,now())", bucket); err != nil {
			t.Fatal(err)
		}
	}
	call("POST", "/api/register", `{"email":"unknown@example.invalid"}`, "", 200)
	call("POST", "/api/forgot-password", `{"email":"unknown@example.invalid"}`, "", 200)
	var queued int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM email_queue WHERE recipient='unknown@example.invalid'").Scan(&queued); err != nil || queued != 0 {
		t.Fatalf("throttled mail was queued: %v", err)
	}
	// Even a legacy maximum integer counter remains locked without overflowing.
	if _, err = db.ExecContext(ctx, `INSERT INTO registration_codes(email,code_mac,expires_at,requested_at,attempts) VALUES('locked@example.invalid','unused',now()+interval '5 minutes',now(),2147483647)`); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/verification/confirm", `{"email":"locked@example.invalid","code":"123456","password":"Example-password-123!","confirm_password":"Example-password-123!"}`, "", 400)
	var attempts int64
	if err = db.QueryRowContext(ctx, "SELECT attempts FROM registration_codes WHERE email='locked@example.invalid'").Scan(&attempts); err != nil || attempts != 2147483647 {
		t.Fatalf("locked attempts changed: %d, %v", attempts, err)
	}
	// Five incorrect attempts lock the code, including against a later correct code.
	codeEmail := "attempts@example.invalid"
	codeMAC := otpMAC(make([]byte, 32), codeEmail, "123456")
	if _, err = db.ExecContext(ctx, `INSERT INTO registration_codes(email,code_mac,expires_at,requested_at,attempts) VALUES($1,$2,now()+interval '5 minutes',now(),0)`, codeEmail, codeMAC); err != nil {
		t.Fatal(err)
	}
	badCode := `{"email":"attempts@example.invalid","code":"000000","password":"Example-password-123!","confirm_password":"Example-password-123!"}`
	goodCode := `{"email":"attempts@example.invalid","code":"123456","password":"Example-password-123!","confirm_password":"Example-password-123!"}`
	for i := 0; i < 5; i++ {
		call("POST", "/api/verification/confirm", badCode, "", 400)
	}
	call("POST", "/api/verification/confirm", goodCode, "", 400)
	if err = db.QueryRowContext(ctx, "SELECT attempts FROM registration_codes WHERE email=$1", codeEmail).Scan(&attempts); err != nil || attempts != 5 {
		t.Fatalf("lockout counter: %d, %v", attempts, err)
	}
	var verifiedCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE email=$1 AND email_verified_at IS NOT NULL", codeEmail).Scan(&verifiedCount); err != nil || verifiedCount != 0 {
		t.Fatalf("locked verification created account: %d, %v", verifiedCount, err)
	}
	expiredEmail := "expired@example.invalid"
	expiredMAC := otpMAC(make([]byte, 32), expiredEmail, "123456")
	if _, err = db.ExecContext(ctx, `INSERT INTO registration_codes(email,code_mac,expires_at,requested_at) VALUES($1,$2,now()-interval '1 second',now())`, expiredEmail, expiredMAC); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/verification/confirm", `{"email":"expired@example.invalid","code":"123456","password":"Example-password-123!","confirm_password":"Example-password-123!"}`, "", 400)
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE email=$1", expiredEmail).Scan(&verifiedCount); err != nil || verifiedCount != 0 {
		t.Fatalf("expired code created account: %d, %v", verifiedCount, err)
	}
	// A queue insertion failure must roll back both verification and code consumption.
	rollbackEmail := "rollback@example.invalid"
	rollbackMAC := otpMAC(make([]byte, 32), rollbackEmail, "123456")
	if _, err = db.ExecContext(ctx, `INSERT INTO registration_codes(email,code_mac,expires_at,requested_at) VALUES($1,$2,now()+interval '5 minutes',now())`, rollbackEmail, rollbackMAC); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `ALTER TABLE email_queue ADD CONSTRAINT test_reject_welcome CHECK(kind<>'welcome')`); err != nil {
		t.Fatal(err)
	}
	rollbackBody := `{"email":"rollback@example.invalid","code":"123456","password":"Example-password-123!","confirm_password":"Example-password-123!"}`
	call("POST", "/api/verification/confirm", rollbackBody, "", 503)
	var preservedCode, rolledBackUser int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM registration_codes WHERE email=$1", rollbackEmail).Scan(&preservedCode); err != nil || preservedCode != 1 {
		t.Fatalf("verification code was not preserved: %d, %v", preservedCode, err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM users WHERE email=$1", rollbackEmail).Scan(&rolledBackUser); err != nil || rolledBackUser != 0 {
		t.Fatalf("account was not rolled back: %d, %v", rolledBackUser, err)
	}
	if _, err = db.ExecContext(ctx, `ALTER TABLE email_queue DROP CONSTRAINT test_reject_welcome`); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/verification/confirm", rollbackBody, "", 200)
	call("POST", "/api/login", `{"email":"rollback@example.invalid","password":"Example-password-123!"}`, "", 200)
	var expiryWithinRange bool
	if err = db.QueryRowContext(ctx, `SELECT expires>clock_timestamp()+interval '23 hours 59 minutes' AND expires<=clock_timestamp()+interval '24 hours' FROM sessions s JOIN users u ON u.id=s.user_id WHERE u.email=$1`, rollbackEmail).Scan(&expiryWithinRange); err != nil || !expiryWithinRange {
		t.Fatalf("unexpected session expiry: %v", err)
	}
	var loginAlertCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM email_queue WHERE kind='login_alert' AND recipient=$1 AND status='pending'", rollbackEmail).Scan(&loginAlertCount); err != nil || loginAlertCount != 1 {
		t.Fatalf("login alert queue count: %d, %v", loginAlertCount, err)
	}
	call("POST", "/api/login", `{"email":"rollback@example.invalid","password":"Example-password-123!"}`, "", 200)
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM email_queue WHERE kind='login_alert' AND recipient=$1 AND status='pending'", rollbackEmail).Scan(&loginAlertCount); err != nil || loginAlertCount != 1 {
		t.Fatalf("login alert flood suppression failed: %d, %v", loginAlertCount, err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET created_at=clock_timestamp()-interval '16 minutes' WHERE kind='login_alert' AND recipient=$1", rollbackEmail); err != nil {
		t.Fatal(err)
	}
	var sessionsBefore, sessionsAfter int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM sessions s JOIN users u ON u.id=s.user_id WHERE u.email=$1", rollbackEmail).Scan(&sessionsBefore); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `ALTER TABLE email_queue ADD CONSTRAINT test_reject_login_alert CHECK(kind<>'login_alert') NOT VALID`); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/login", `{"email":"rollback@example.invalid","password":"Example-password-123!"}`, "", 503)
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM sessions s JOIN users u ON u.id=s.user_id WHERE u.email=$1", rollbackEmail).Scan(&sessionsAfter); err != nil || sessionsAfter != sessionsBefore {
		t.Fatalf("failed login alert left a session: %d before, %d after, %v", sessionsBefore, sessionsAfter, err)
	}
	if _, err = db.ExecContext(ctx, `ALTER TABLE email_queue DROP CONSTRAINT test_reject_login_alert`); err != nil {
		t.Fatal(err)
	}
	var loginAlertID int64
	var loginAlertPayload []byte
	if err = db.QueryRowContext(ctx, "UPDATE email_queue SET status='processing',attempts=1,lease_until=now()+interval '2 minutes' WHERE kind='login_alert' AND recipient=$1 RETURNING id,encrypted_payload", rollbackEmail).Scan(&loginAlertID, &loginAlertPayload); err != nil {
		t.Fatal(err)
	}
	loginAlertText, err := unseal(make([]byte, 32), loginAlertPayload)
	if err != nil {
		t.Fatal(err)
	}
	loginCurrent, err := currentLoginAlert(ctx, db, rollbackEmail, loginAlertID, 1, loginAlertText)
	if err != nil || !loginCurrent {
		t.Fatalf("valid login alert rejected: %v", err)
	}
	loginCurrent, err = currentLoginAlert(ctx, db, "other@example.invalid", loginAlertID, 1, loginAlertText)
	if err != nil || loginCurrent {
		t.Fatalf("wrong login alert recipient accepted: %v", err)
	}
	loginCurrent, err = currentLoginAlert(ctx, db, rollbackEmail, loginAlertID, 2, loginAlertText)
	if err != nil || loginCurrent {
		t.Fatalf("stale login alert accepted: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET lease_until=now()-interval '1 second' WHERE id=$1", loginAlertID); err != nil {
		t.Fatal(err)
	}
	loginCurrent, err = currentLoginAlert(ctx, db, rollbackEmail, loginAlertID, 1, loginAlertText)
	if err != nil || loginCurrent {
		t.Fatalf("expired login alert lease accepted: %v", err)
	}
	welcomeEmail := "welcome@example.invalid"
	welcomeMAC := otpMAC(make([]byte, 32), welcomeEmail, "123456")
	if _, err = db.ExecContext(ctx, `INSERT INTO registration_codes(email,code_mac,expires_at,requested_at) VALUES($1,$2,now()+interval '5 minutes',now())`, welcomeEmail, welcomeMAC); err != nil {
		t.Fatal(err)
	}
	welcomeBody := `{"email":"welcome@example.invalid","code":"123456","password":"Example-password-123!","confirm_password":"Example-password-123!"}`
	call("POST", "/api/verification/confirm", welcomeBody, "", 200)
	call("POST", "/api/verification/confirm", welcomeBody, "", 400)
	var welcomeCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM email_queue WHERE kind='welcome' AND recipient=$1 AND status='pending'", welcomeEmail).Scan(&welcomeCount); err != nil || welcomeCount != 1 {
		t.Fatalf("welcome queue count: %d, %v", welcomeCount, err)
	}
	var welcomeID int64
	var welcomePayload []byte
	if err = db.QueryRowContext(ctx, "UPDATE email_queue SET status='processing',attempts=1,lease_until=now()+interval '2 minutes' WHERE kind='welcome' AND recipient=$1 RETURNING id,encrypted_payload", welcomeEmail).Scan(&welcomeID, &welcomePayload); err != nil {
		t.Fatal(err)
	}
	welcomeText, err := unseal(make([]byte, 32), welcomePayload)
	if err != nil {
		t.Fatal(err)
	}
	welcomeCurrent, err := currentWelcomeEmail(ctx, db, welcomeEmail, welcomeID, 1, welcomeText)
	if err != nil || !welcomeCurrent {
		t.Fatalf("valid welcome rejected: %v", err)
	}
	welcomeCurrent, err = currentWelcomeEmail(ctx, db, welcomeEmail, welcomeID, 2, welcomeText)
	if err != nil || welcomeCurrent {
		t.Fatalf("stale welcome accepted: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE users SET suspended_at=now() WHERE email=$1", welcomeEmail); err != nil {
		t.Fatal(err)
	}
	welcomeCurrent, err = currentWelcomeEmail(ctx, db, welcomeEmail, welcomeID, 1, welcomeText)
	if err != nil || welcomeCurrent {
		t.Fatalf("suspended welcome accepted: %v", err)
	}
	// Claimed auth emails require an unexpired lease owned by the same attempt.
	if _, err = db.ExecContext(ctx, "UPDATE registration_codes SET attempts=0 WHERE email=$1", codeEmail); err != nil {
		t.Fatal(err)
	}
	var verificationQueue int64
	if err = db.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,status,attempts,lease_until) VALUES('verification',$1,'processing',1,now()+interval '2 minutes') RETURNING id`, codeEmail).Scan(&verificationQueue); err != nil {
		t.Fatal(err)
	}
	ok, err := currentVerificationEmail(ctx, db, codeEmail, codeMAC, verificationQueue, 1)
	if err != nil || !ok {
		t.Fatalf("valid verification lease rejected: %v", err)
	}
	ok, err = currentVerificationEmail(ctx, db, codeEmail, codeMAC, verificationQueue, 2)
	if err != nil || ok {
		t.Fatalf("wrong verification attempt accepted: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET lease_until=now()-interval '1 second' WHERE id=$1", verificationQueue); err != nil {
		t.Fatal(err)
	}
	ok, err = currentVerificationEmail(ctx, db, codeEmail, codeMAC, verificationQueue, 1)
	if err != nil || ok {
		t.Fatalf("expired verification lease accepted: %v", err)
	}
	var resetQueue int64
	resetDigest := tokenDigest("test-reset-token")
	if _, err = db.ExecContext(ctx, "INSERT INTO password_resets(user_id,token_hash,expires,requested_at) VALUES($1,$2,now()+interval '5 minutes',now())", owner, resetDigest); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,status,attempts,lease_until) VALUES('password_reset','owner@example.invalid','processing',1,now()+interval '2 minutes') RETURNING id`).Scan(&resetQueue); err != nil {
		t.Fatal(err)
	}
	ok, err = currentResetEmail(ctx, db, "owner@example.invalid", resetDigest, resetQueue, 1)
	if err != nil || !ok {
		t.Fatalf("valid reset lease rejected: %v", err)
	}
	ok, err = currentResetEmail(ctx, db, "owner@example.invalid", resetDigest, resetQueue, 2)
	if err != nil || ok {
		t.Fatalf("wrong reset attempt accepted: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET lease_until=now()-interval '1 second' WHERE id=$1", resetQueue); err != nil {
		t.Fatal(err)
	}
	ok, err = currentResetEmail(ctx, db, "owner@example.invalid", resetDigest, resetQueue, 1)
	if err != nil || ok {
		t.Fatalf("expired reset lease accepted: %v", err)
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM password_resets WHERE user_id=$1", owner); err != nil {
		t.Fatal(err)
	}
	referralBody := fmt.Sprintf(`{"job_id":"%d","message":"private referral message"}`, jobID)
	call("POST", "/api/referrals", referralBody, "requester-token", 200)
	var referralID, noticeID int64
	if err = db.QueryRowContext(ctx, "SELECT id FROM referrals WHERE user_id=$1 AND job_id=$2", requester, jobID).Scan(&referralID); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "SELECT id FROM notifications WHERE user_id=$1 AND kind='referral'", owner).Scan(&noticeID); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/notifications/%d", noticeID)
	call("PATCH", path+"/read", "", "other-token", 404)
	call("DELETE", path, "", "other-token", 404)
	ownerPage := call("GET", "/api/notifications", "", "owner-token", 200)
	if strings.Contains(ownerPage.Body.String(), "private referral message") {
		t.Fatal("private referral text leaked into notification")
	}
	call("PATCH", path+"/read", "", "owner-token", 200)
	call("PATCH", "/api/notification-preferences", `{"message_in_app":"false"}`, "owner-token", 200)
	var olderMessageID int64
	if err = db.QueryRowContext(ctx, "INSERT INTO referral_messages(referral_id,sender_id,message) VALUES($1,$2,'older unseen message') RETURNING id", referralID, requester).Scan(&olderMessageID); err != nil {
		t.Fatal(err)
	}
	call("POST", fmt.Sprintf("/api/messages/%d", referralID), `{"message":"private message"}`, "requester-token", 200)
	if own := call("GET", "/api/account/export", "", "requester-token", 200); !strings.Contains(own.Body.String(), "private message") {
		t.Fatal("own sent message missing from account export")
	}
	if otherExport := call("GET", "/api/account/export", "", "owner-token", 200); strings.Contains(otherExport.Body.String(), "private message") {
		t.Fatal("another user's message leaked into account export")
	}
	var unreadCounts []struct {
		ReferralID int64 `json:"referral_id"`
		Count      int64 `json:"count"`
	}
	if err = json.Unmarshal(call("GET", "/api/messages/unread-counts", "", "owner-token", 200).Body.Bytes(), &unreadCounts); err != nil || len(unreadCounts) != 1 || unreadCounts[0].ReferralID != referralID || unreadCounts[0].Count != 2 {
		t.Fatalf("recipient unread counts incorrect: %v", err)
	}
	for _, token := range []string{"requester-token", "other-token"} {
		var counts []struct {
			ReferralID int64 `json:"referral_id"`
		}
		if err = json.Unmarshal(call("GET", "/api/messages/unread-counts", "", token, 200).Body.Bytes(), &counts); err != nil || len(counts) != 0 {
			t.Fatalf("unread counts exposed to sender or outsider: %v", err)
		}
	}
	readPath := fmt.Sprintf("/api/messages/%d/read", referralID)
	var readMessageID int64
	if err = db.QueryRowContext(ctx, "SELECT id FROM referral_messages WHERE referral_id=$1 AND sender_id=$2 ORDER BY id DESC LIMIT 1", referralID, requester).Scan(&readMessageID); err != nil {
		t.Fatal(err)
	}
	readBody := fmt.Sprintf(`{"message_ids":"%d"}`, readMessageID)
	call("POST", readPath, `{"message_ids":"invalid"}`, "owner-token", 400)
	call("POST", readPath, readBody, "other-token", 404)
	call("POST", readPath, readBody, "requester-token", 404)
	call("POST", readPath, fmt.Sprintf(`{"message_ids":"%d,9223372036854775807"}`, readMessageID), "owner-token", 404)
	var readAt sql.NullTime
	if err = db.QueryRowContext(ctx, "SELECT read_at FROM referral_messages WHERE id=$1", readMessageID).Scan(&readAt); err != nil || readAt.Valid {
		t.Fatalf("invalid batch changed receipt: %v", err)
	}
	call("POST", readPath, readBody, "owner-token", 200)
	call("POST", readPath, readBody, "owner-token", 200)
	if err = db.QueryRowContext(ctx, "SELECT read_at FROM referral_messages WHERE id=$1", readMessageID).Scan(&readAt); err != nil || !readAt.Valid {
		t.Fatalf("recipient read receipt missing: %v", err)
	}
	if err = db.QueryRowContext(ctx, "SELECT read_at FROM referral_messages WHERE id=$1", olderMessageID).Scan(&readAt); err != nil || readAt.Valid {
		t.Fatalf("unlisted message was marked read: %v", err)
	}
	unreadCounts = nil
	if err = json.Unmarshal(call("GET", "/api/messages/unread-counts", "", "owner-token", 200).Body.Bytes(), &unreadCounts); err != nil || len(unreadCounts) != 1 || unreadCounts[0].Count != 1 {
		t.Fatalf("unread count did not decrease: %v", err)
	}
	var receiptPage []struct {
		ID     int64      `json:"id"`
		ReadAt *time.Time `json:"read_at"`
	}
	if err = json.Unmarshal(call("GET", fmt.Sprintf("/api/messages/%d", referralID), "", "requester-token", 200).Body.Bytes(), &receiptPage); err != nil || len(receiptPage) == 0 || receiptPage[len(receiptPage)-1].ID != readMessageID || receiptPage[len(receiptPage)-1].ReadAt == nil {
		t.Fatalf("sender did not receive read receipt: %v", err)
	}
	var messages int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='message'", owner).Scan(&messages); err != nil || messages != 0 {
		t.Fatalf("disabled message notifications not respected: %v", err)
	}
	call("PATCH", fmt.Sprintf("/api/referrals/%d", referralID), `{"status":"accepted"}`, "owner-token", 200)
	var requestNotices int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='referral'", requester).Scan(&requestNotices); err != nil || requestNotices != 1 {
		t.Fatalf("decision notification missing: %v", err)
	}
	call("POST", "/api/notifications/read-all", "", "requester-token", 200)
	call("POST", "/api/notifications/read-all", "", "requester-token", 200)
	var count []struct {
		Count int `json:"count"`
	}
	w := call("GET", "/api/notifications/unread-count", "", "requester-token", 200)
	if err = json.Unmarshal(w.Body.Bytes(), &count); err != nil || len(count) != 1 || count[0].Count != 0 {
		t.Fatalf("unread count mismatch: %v", err)
	}
	call("PATCH", "/api/notification-preferences", `{"unexpected":"true"}`, "owner-token", 400)
	call("DELETE", path, "", "owner-token", 200)
	for i := 0; i < 25; i++ {
		if _, err = db.ExecContext(ctx, "INSERT INTO notifications(user_id,kind,title,body,dedupe_key) VALUES($1,'message','Synthetic','Synthetic',$2)", owner, fmt.Sprintf("test:%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	var page []struct {
		ID int64 `json:"id"`
	}
	w = call("GET", "/api/notifications?limit=20", "", "owner-token", 200)
	if err = json.Unmarshal(w.Body.Bytes(), &page); err != nil || len(page) != 20 {
		t.Fatalf("first page mismatch: %v", err)
	}
	cursor := page[len(page)-1].ID
	page = nil
	w = call("GET", fmt.Sprintf("/api/notifications?limit=20&before=%d", cursor), "", "owner-token", 200)
	if err = json.Unmarshal(w.Body.Bytes(), &page); err != nil || len(page) != 5 {
		t.Fatalf("second page mismatch: %v", err)
	}
	call("GET", "/api/notifications?limit=51", "", "owner-token", 400)
	call("GET", "/api/notifications?before=invalid", "", "owner-token", 400)

	// Connection privacy, recipient-only decisions, and cross-feature blocking.
	req := fmt.Sprintf(`{"user_id":"%d"}`, owner)
	call("POST", "/api/connections/requests", req, "requester-token", 404)
	profilePath := fmt.Sprintf("/api/people/%d", owner)
	if page := call("GET", profilePath, "", "requester-token", 200); strings.Contains(page.Body.String(), "owner@example.invalid") || strings.TrimSpace(page.Body.String()) != "[]" {
		t.Fatal("private profile visible")
	}
	var secondJob, secondReferral, thirdJob int64
	if err = db.QueryRowContext(ctx, "INSERT INTO jobs(owner_id,title,company,location,description) VALUES($1,'Second','Test','Remote','Test') RETURNING id", owner).Scan(&secondJob); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "INSERT INTO referrals(user_id,job_id,message) VALUES($1,$2,'pending') RETURNING id", requester, secondJob).Scan(&secondReferral); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "INSERT INTO jobs(owner_id,title,company,location,description) VALUES($1,'Third','Test','Remote','Test') RETURNING id", owner).Scan(&thirdJob); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE users SET display_name='Owner',profile_visibility='members',skills='Go, SQL, Go' WHERE id=$1", owner); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE users SET skills=' sql , GO ' WHERE id=$1", requester); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE users SET suspended_at=now() WHERE id=$1`, owner); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/connections/requests", req, "requester-token", 404)
	call("POST", fmt.Sprintf("/api/messages/%d", secondReferral), `{"message":"Unavailable recipient"}`, "requester-token", 404)
	call("POST", "/api/referrals", fmt.Sprintf(`{"job_id":"%d","message":"Unavailable recipient"}`, thirdJob), "requester-token", 404)
	if _, err = db.ExecContext(ctx, `UPDATE users SET suspended_at=NULL WHERE id=$1`, owner); err != nil {
		t.Fatal(err)
	}
	var matches []struct {
		ID     int64  `json:"id"`
		Count  int    `json:"matched_count"`
		Skills string `json:"matched_skills"`
	}
	discovery := call("GET", "/api/connections?company=Test&name=Own", "", "requester-token", 200)
	if err = json.Unmarshal(discovery.Body.Bytes(), &matches); err != nil || len(matches) != 1 || matches[0].ID != owner || matches[0].Count != 2 || matches[0].Skills != "go, sql" {
		t.Fatalf("referrer matching mismatch: %v", err)
	}
	if page := call("GET", "/api/connections?company=absent", "", "requester-token", 200); strings.Contains(page.Body.String(), "Owner") {
		t.Fatal("company filter ignored")
	}
	if page := call("GET", "/api/connections?name=absent", "", "requester-token", 200); strings.Contains(page.Body.String(), "Owner") {
		t.Fatal("name filter ignored")
	}

	// Simulate a request that passed middleware, then waited for the account
	// lock while another transaction revoked its session.
	holding, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = holding.ExecContext(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, requester); err != nil {
		holding.Rollback()
		t.Fatal(err)
	}
	raceDone := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		r := httptest.NewRequest("POST", "/api/connections/requests", strings.NewReader(req))
		r.Header.Set("Authorization", "Bearer requester-token")
		w := httptest.NewRecorder()
		routes().ServeHTTP(w, r)
		raceDone <- w
	}()
	observed := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE 'SELECT id FROM users WHERE id IN (%')`).Scan(&observed); err != nil {
			holding.Rollback()
			t.Fatal(err)
		}
		if observed {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !observed {
		holding.Rollback()
		t.Fatal("connection request did not wait for account lock")
	}
	if _, err = holding.ExecContext(ctx, `DELETE FROM sessions WHERE token=$1`, tokenDigest("requester-token")); err != nil {
		holding.Rollback()
		t.Fatal(err)
	}
	if err = holding.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-raceDone:
		if got.Code != 401 {
			t.Fatalf("revoked connection request returned %d", got.Code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("connection request did not finish")
	}
	var raceCreated bool
	if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM professional_connections WHERE requester_id=$1 AND recipient_id=$2)`, requester, owner).Scan(&raceCreated); err != nil || raceCreated {
		t.Fatalf("revoked session created connection: %v", err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')`, tokenDigest("requester-token"), requester); err != nil {
		t.Fatal(err)
	}
	holding, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = holding.ExecContext(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, requester); err != nil {
		holding.Rollback()
		t.Fatal(err)
	}
	go func() {
		r := httptest.NewRequest("POST", fmt.Sprintf("/api/messages/%d", secondReferral), strings.NewReader(`{"message":"revoked synthetic message"}`))
		r.Header.Set("Authorization", "Bearer requester-token")
		w := httptest.NewRecorder()
		routes().ServeHTTP(w, r)
		raceDone <- w
	}()
	observed = false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE 'SELECT id FROM users WHERE id IN (%')`).Scan(&observed); err != nil {
			holding.Rollback()
			t.Fatal(err)
		}
		if observed {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !observed {
		holding.Rollback()
		t.Fatal("referral message did not wait for account lock")
	}
	if _, err = holding.ExecContext(ctx, `DELETE FROM sessions WHERE token=$1`, tokenDigest("requester-token")); err != nil {
		holding.Rollback()
		t.Fatal(err)
	}
	if err = holding.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-raceDone:
		if got.Code != 401 {
			t.Fatalf("revoked referral message returned %d", got.Code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("referral message did not finish")
	}
	var revokedMessage bool
	if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM referral_messages WHERE referral_id=$1 AND message='revoked synthetic message')`, secondReferral).Scan(&revokedMessage); err != nil || revokedMessage {
		t.Fatalf("revoked session sent referral message: %v", err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')`, tokenDigest("requester-token"), requester); err != nil {
		t.Fatal(err)
	}

	call("POST", "/api/connections/requests", req, "requester-token", 200)
	var connectionID int64
	if err = db.QueryRowContext(ctx, "SELECT id FROM professional_connections WHERE requester_id=$1 AND recipient_id=$2", requester, owner).Scan(&connectionID); err != nil {
		t.Fatal(err)
	}
	connPath := fmt.Sprintf("/api/connections/requests/%d", connectionID)
	call("PATCH", connPath, `{"status":"accepted"}`, "requester-token", 404)
	call("PATCH", connPath, `{"status":"accepted"}`, "other-token", 404)
	if _, err = db.ExecContext(ctx, `UPDATE users SET suspended_at=now() WHERE id=$1`, requester); err != nil {
		t.Fatal(err)
	}
	call("PATCH", connPath, `{"status":"accepted"}`, "owner-token", 404)
	if _, err = db.ExecContext(ctx, `UPDATE users SET suspended_at=NULL WHERE id=$1`, requester); err != nil {
		t.Fatal(err)
	}
	call("PATCH", connPath, `{"status":"accepted"}`, "owner-token", 200)
	if _, err = db.ExecContext(ctx, "UPDATE users SET profile_visibility='connections',work_experience='Synthetic experience' WHERE id=$1", owner); err != nil {
		t.Fatal(err)
	}
	if page := call("GET", profilePath, "", "requester-token", 200); !strings.Contains(page.Body.String(), "Synthetic experience") || strings.Contains(page.Body.String(), "owner@example.invalid") {
		t.Fatal("connection profile missing or exposes email")
	}
	if page := call("GET", profilePath, "", "other-token", 200); strings.TrimSpace(page.Body.String()) != "[]" {
		t.Fatal("connections-only profile visible to unrelated member")
	}
	if _, err = db.ExecContext(ctx, "UPDATE users SET profile_visibility='private' WHERE id=$1", owner); err != nil {
		t.Fatal(err)
	}
	if page := call("GET", profilePath, "", "requester-token", 200); strings.TrimSpace(page.Body.String()) != "[]" {
		t.Fatal("private profile visible to connection")
	}
	if _, err = db.ExecContext(ctx, "UPDATE users SET profile_visibility='connections' WHERE id=$1", owner); err != nil {
		t.Fatal(err)
	}
	blockPath := fmt.Sprintf("/api/users/%d/block", requester)
	call("POST", blockPath, "", "owner-token", 200)
	if page := call("GET", profilePath, "", "requester-token", 200); strings.TrimSpace(page.Body.String()) != "[]" {
		t.Fatal("blocked profile visible")
	}
	if page := call("GET", "/api/connections", "", "requester-token", 200); strings.Contains(page.Body.String(), "Owner") {
		t.Fatal("blocked member discoverable")
	}
	var remaining int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM professional_connections WHERE id=$1", connectionID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("connection survived block: %v", err)
	}
	call("POST", "/api/connections/requests", req, "requester-token", 404)
	msgPath := fmt.Sprintf("/api/messages/%d", referralID)
	call("GET", msgPath, "", "requester-token", 404)
	call("GET", msgPath, "", "owner-token", 404)
	call("GET", msgPath, "", "other-token", 404)
	unreadCounts = nil
	if err = json.Unmarshal(call("GET", "/api/messages/unread-counts", "", "owner-token", 200).Body.Bytes(), &unreadCounts); err != nil || len(unreadCounts) != 0 {
		t.Fatalf("blocked conversation present in unread counts: %v", err)
	}
	call("POST", msgPath, `{"message":"blocked"}`, "requester-token", 404)
	call("POST", msgPath, `{"message":"blocked"}`, "owner-token", 404)
	call("POST", readPath, readBody, "owner-token", 404)
	call("GET", fmt.Sprintf("/api/referrals/%d/history", secondReferral), "", "requester-token", 404)
	call("POST", fmt.Sprintf("/api/referrals/%d/withdraw", secondReferral), "", "requester-token", 404)
	call("PATCH", fmt.Sprintf("/api/referrals/%d", secondReferral), `{"status":"declined"}`, "owner-token", 404)
	call("POST", "/api/referrals", fmt.Sprintf(`{"job_id":"%d","message":"blocked"}`, thirdJob), "requester-token", 404)
	list := call("GET", "/api/referrals", "", "requester-token", 200)
	if strings.Contains(list.Body.String(), "private referral message") {
		t.Fatal("blocked referral visible")
	}
	call("DELETE", blockPath, "", "owner-token", 200)
	call("GET", msgPath, "", "requester-token", 200)
	call("POST", msgPath, `{"message":"after unblock"}`, "requester-token", 200)
	historyPath := fmt.Sprintf("/api/referrals/%d/history", secondReferral)
	withdrawPath := fmt.Sprintf("/api/referrals/%d/withdraw", secondReferral)
	call("GET", historyPath, "", "other-token", 404)
	call("POST", withdrawPath, "", "owner-token", 404)
	call("POST", withdrawPath, "", "other-token", 404)
	call("POST", withdrawPath, "", "requester-token", 200)
	call("POST", withdrawPath, "", "requester-token", 404)
	call("PATCH", fmt.Sprintf("/api/referrals/%d", secondReferral), `{"status":"accepted"}`, "owner-token", 404)
	var history []struct {
		Status string `json:"status"`
		Origin string `json:"origin"`
	}
	pageHistory := call("GET", historyPath, "", "owner-token", 200)
	if err = json.Unmarshal(pageHistory.Body.Bytes(), &history); err != nil || len(history) != 2 || history[0].Status != "pending" || history[1].Status != "withdrawn" {
		t.Fatalf("referral history mismatch: %v", err)
	}
	var withdrawnNotices int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='referral' AND dedupe_key=$2", owner, fmt.Sprintf("referral:%d:withdrawn", secondReferral)).Scan(&withdrawnNotices); err != nil || withdrawnNotices != 1 {
		t.Fatalf("withdrawal notice missing: %v", err)
	}
	call("POST", "/api/reports", fmt.Sprintf(`{"job_id":"%d","reason":"Synthetic concern"}`, secondJob), "requester-token", 200)
	var reportID int64
	if err = db.QueryRowContext(ctx, "SELECT id FROM reports WHERE job_id=$1", secondJob).Scan(&reportID); err != nil {
		t.Fatal(err)
	}
	call("GET", "/api/admin/reports", "", "requester-token", 403)
	// Deleting a listing retains the referral, history, messages and access rules.
	call("DELETE", fmt.Sprintf("/api/jobs/%d", secondJob), "", "owner-token", 200)
	var jobValue sql.NullInt64
	var retainedOwner int64
	var retainedTitle string
	if err = db.QueryRowContext(ctx, "SELECT job_id,owner_id,title_snapshot FROM referrals WHERE id=$1", secondReferral).Scan(&jobValue, &retainedOwner, &retainedTitle); err != nil || jobValue.Valid || retainedOwner != owner || retainedTitle != "Second" {
		t.Fatalf("referral not retained: %v", err)
	}
	call("GET", historyPath, "", "requester-token", 200)
	call("GET", historyPath, "", "other-token", 404)
	if _, err = db.ExecContext(ctx, "UPDATE users SET role='admin' WHERE id=$1", owner); err != nil {
		t.Fatal(err)
	}
	if page := call("GET", "/api/admin/reports", "", "owner-token", 200); strings.Contains(page.Body.String(), "Synthetic concern") || !strings.Contains(page.Body.String(), "Second") {
		t.Fatal("report summary lost or exposed reason")
	}
	viewPath := fmt.Sprintf("/api/admin/reports/%d/view", reportID)
	call("POST", viewPath, `{"purpose":"review"}`, "requester-token", 403)
	call("POST", viewPath, `{"purpose":""}`, "owner-token", 400)
	if page := call("POST", viewPath, `{"purpose":"review listing concern"}`, "owner-token", 200); !strings.Contains(page.Body.String(), "Synthetic concern") {
		t.Fatal("report detail missing")
	}
	var views int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM report_view_audit WHERE report_id=$1 AND actor_id=$2 AND purpose='review listing concern'", reportID, owner).Scan(&views); err != nil || views != 1 {
		t.Fatalf("report view audit missing: %v", err)
	}

	call("GET", "/api/admin/reports?before=bad", "", "owner-token", 400)
	call("GET", "/api/admin/reports?status=unknown", "", "owner-token", 400)
	if page := call("GET", "/api/admin/reports?status=open", "", "owner-token", 200); !strings.Contains(page.Body.String(), "Second") || strings.Contains(page.Body.String(), "Synthetic concern") {
		t.Fatal("open report summary mismatch")
	}
	reportPath := fmt.Sprintf("/api/admin/reports/%d", reportID)
	call("PATCH", reportPath, "", "requester-token", 403)
	call("PATCH", reportPath, "", "owner-token", 200)
	call("PATCH", reportPath, "", "owner-token", 404)
	if page := call("GET", "/api/admin/reports?status=open", "", "owner-token", 200); strings.Contains(page.Body.String(), "Second") {
		t.Fatal("resolved report appears open")
	}
	var auditCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM admin_audit_events WHERE target_type='report' AND target_id=$1 AND action='report_resolved'", reportID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("report resolution audit missing: %v", err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO reports(user_id,job_id,reason,title_snapshot,company_snapshot) SELECT $1,$2,'paging secret','Paging '||n,'Synthetic' FROM generate_series(1,55) n`, requester, thirdJob); err != nil {
		t.Fatal(err)
	}
	type reportRow struct {
		ID int64 `json:"id"`
	}
	var firstReports, secondReports []reportRow
	firstReportPage := call("GET", "/api/admin/reports?status=open", "", "owner-token", 200)
	if strings.Contains(firstReportPage.Body.String(), "paging secret") {
		t.Fatal("report reason leaked in summary")
	}
	if err = json.Unmarshal(firstReportPage.Body.Bytes(), &firstReports); err != nil || len(firstReports) != 50 {
		t.Fatalf("first report page mismatch: %v", err)
	}
	secondReportPage := call("GET", fmt.Sprintf("/api/admin/reports?status=open&before=%d", firstReports[49].ID), "", "owner-token", 200)
	if err = json.Unmarshal(secondReportPage.Body.Bytes(), &secondReports); err != nil || len(secondReports) != 5 || secondReports[0].ID >= firstReports[49].ID {
		t.Fatalf("second report page mismatch: %v", err)
	}

	retainedMessages := fmt.Sprintf("/api/messages/%d", secondReferral)
	call("POST", retainedMessages, `{"message":"retained thread"}`, "requester-token", 200)
	if page := call("GET", retainedMessages, "", "owner-token", 200); !strings.Contains(page.Body.String(), "retained thread") {
		t.Fatal("message lost after listing deletion")
	}
	if page := call("GET", "/api/referrals", "", "owner-token", 200); !strings.Contains(page.Body.String(), "Second") {
		t.Fatal("deleted listing referral missing")
	}
	for i := 0; i < 105; i++ {
		if _, err = db.ExecContext(ctx, "INSERT INTO referral_messages(referral_id,sender_id,message) VALUES($1,$2,$3)", secondReferral, requester, fmt.Sprintf("page-%03d", i)); err != nil {
			t.Fatal(err)
		}
	}
	type messageRow struct {
		ID      int64  `json:"id"`
		Message string `json:"message"`
	}
	readPage := func(path string, token string) []messageRow {
		t.Helper()
		w := call("GET", path, "", token, 200)
		var page []messageRow
		if err = json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	newestPage := readPage(retainedMessages, "owner-token")
	if len(newestPage) != 50 || newestPage[49].Message != "page-104" {
		t.Fatal("newest messages page mismatch")
	}
	olderPage := readPage(fmt.Sprintf("%s?before=%d", retainedMessages, newestPage[0].ID), "owner-token")
	if len(olderPage) != 50 || olderPage[49].ID >= newestPage[0].ID {
		t.Fatal("older messages page mismatch")
	}
	newerPage := readPage(fmt.Sprintf("%s?after=%d&limit=10", retainedMessages, olderPage[49].ID), "owner-token")
	if len(newerPage) != 10 || newerPage[0].ID != newestPage[0].ID {
		t.Fatal("newer messages page mismatch")
	}
	call("GET", retainedMessages+"?before=bad", "", "owner-token", 400)
	call("GET", retainedMessages+"?before=1&after=1", "", "owner-token", 400)
	call("GET", retainedMessages+"?limit=101", "", "owner-token", 400)
	call("GET", retainedMessages+"?limit=10", "", "other-token", 404)
	// Account buckets reject excess attempts without inserting messages or referrals.
	rateKey := make([]byte, 32)
	messageBucket := authRateBucket(rateKey, "referral-message", fmt.Sprint(requester))
	if _, err = db.ExecContext(ctx, `INSERT INTO auth_rate_limits(bucket,attempts,window_started) VALUES($1,120,now()) ON CONFLICT(bucket) DO UPDATE SET attempts=120,window_started=now()`, messageBucket); err != nil {
		t.Fatal(err)
	}
	var messagesBefore, messagesAfter int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM referral_messages WHERE referral_id=$1", secondReferral).Scan(&messagesBefore); err != nil {
		t.Fatal(err)
	}
	limited := call("POST", retainedMessages, `{"message":"over limit"}`, "requester-token", 429)
	if limited.Header().Get("Retry-After") == "" {
		t.Fatal("missing retry guidance")
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM referral_messages WHERE referral_id=$1", secondReferral).Scan(&messagesAfter); err != nil || messagesAfter != messagesBefore {
		t.Fatalf("rate-limited message inserted: %v", err)
	}
	call("POST", retainedMessages, `{"message":"separate account"}`, "owner-token", 200)
	createBucket := authRateBucket(rateKey, "referral-create", fmt.Sprint(requester))
	if _, err = db.ExecContext(ctx, `INSERT INTO auth_rate_limits(bucket,attempts,window_started) VALUES($1,30,now()) ON CONFLICT(bucket) DO UPDATE SET attempts=30,window_started=now()`, createBucket); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/referrals", fmt.Sprintf(`{"job_id":"%d","message":"over limit"}`, thirdJob), "requester-token", 429)
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM referrals WHERE user_id=$1 AND job_id=$2", requester, thirdJob).Scan(&messagesAfter); err != nil || messagesAfter != 0 {
		t.Fatalf("rate-limited referral inserted: %v", err)
	}
	if _, err = db.ExecContext(ctx, "DELETE FROM auth_rate_limits WHERE bucket IN ($1,$2)", messageBucket, createBucket); err != nil {
		t.Fatal(err)
	}

	call("POST", blockPath, "", "owner-token", 200)
	call("GET", historyPath, "", "requester-token", 404)
	call("POST", retainedMessages, `{"message":"blocked"}`, "requester-token", 404)
	// Password change invalidates both sessions and pending reset credentials.
	salt := "synthetic-salt"
	if _, err = db.ExecContext(ctx, "UPDATE users SET password=$1 WHERE id=$2", salt+":"+hash(salt, "current-password-123"), requester); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')", tokenDigest("second-token"), requester); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO password_resets(user_id,token_hash,expires,requested_at) VALUES($1,$2,now()+interval '1 hour',now())", requester, tokenDigest("synthetic-reset")); err != nil {
		t.Fatal(err)
	}
	passwordBody := `{"current_password":"current-password-123","password":"New-password-456!","confirm_password":"New-password-456!"}`
	call("POST", "/api/password/change", `{"current_password":"wrong-password-123","password":"New-password-456!","confirm_password":"New-password-456!"}`, "requester-token", 400)
	call("POST", "/api/password/change", passwordBody, "requester-token", 200)
	call("GET", "/api/admin/email-queue-stats", "", "other-token", 403)
	if _, err = db.ExecContext(ctx, "UPDATE users SET role='admin' WHERE id=$1", owner); err != nil {
		t.Fatal(err)
	}
	call("GET", "/api/admin/job-alert-stats", "", "other-token", 403)
	alertStats := call("GET", "/api/admin/job-alert-stats", "", "owner-token", 200)
	if strings.Contains(alertStats.Body.String(), "@example.invalid") || strings.Contains(alertStats.Body.String(), "filters") {
		t.Fatal("private alert data exposed")
	}
	stats := call("GET", "/api/admin/email-queue-stats", "", "owner-token", 200)
	if strings.Contains(stats.Body.String(), "@example.invalid") || strings.Contains(stats.Body.String(), "new-password") {
		t.Fatal("private queue data exposed")
	}

	call("GET", "/api/profile", "", "requester-token", 401)
	call("GET", "/api/profile", "", "second-token", 401)
	var alertID int64
	var alertPayload []byte
	if err = db.QueryRowContext(ctx, "SELECT id,encrypted_payload FROM email_queue WHERE kind='password_alert' AND recipient='requester@example.invalid' AND status='pending'").Scan(&alertID, &alertPayload); err != nil {
		t.Fatal(err)
	}
	payload, err := unseal(make([]byte, 32), alertPayload)
	if err != nil || payload != "changed" || strings.Contains(string(alertPayload), "new-password") {
		t.Fatalf("security email payload invalid: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET status='processing',attempts=1,lease_until=now()+interval '2 minutes' WHERE id=$1", alertID); err != nil {
		t.Fatal(err)
	}
	allowedAlert, err := currentPasswordAlert(ctx, db, "requester@example.invalid", alertID, 1, payload)
	if err != nil || !allowedAlert {
		t.Fatalf("current security alert rejected: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET lease_until=now()-interval '1 second' WHERE id=$1", alertID); err != nil {
		t.Fatal(err)
	}
	allowedAlert, err = currentPasswordAlert(ctx, db, "requester@example.invalid", alertID, 1, payload)
	if err != nil || allowedAlert {
		t.Fatalf("expired alert lease accepted: %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE email_queue SET lease_until=now()+interval '2 minutes' WHERE id=$1", alertID); err != nil {
		t.Fatal(err)
	}
	allowedAlert, err = currentPasswordAlert(ctx, db, "other@example.invalid", alertID, 1, payload)
	if err != nil || allowedAlert {
		t.Fatalf("wrong alert recipient accepted: %v", err)
	}
	var securityCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM notifications WHERE user_id=$1 AND kind='security'", requester).Scan(&securityCount); err != nil || securityCount != 1 {
		t.Fatalf("password change notice missing: %v", err)
	}
	var resetCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM password_resets WHERE user_id=$1", requester).Scan(&resetCount); err != nil || resetCount != 0 {
		t.Fatalf("reset survived password change: %v", err)
	}

}
