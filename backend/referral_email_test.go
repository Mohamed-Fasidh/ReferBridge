package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type referralMailTransport struct {
	calls atomic.Int32
	body  atomic.Value
}

func (m *referralMailTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	data, _ := io.ReadAll(r.Body)
	m.body.Store(string(data))
	status := http.StatusOK
	if m.calls.Add(1) == 1 {
		status = http.StatusInternalServerError
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"id":"synthetic"}`)), Request: r}, nil
}

func TestReferralEmailPayloadValidation(t *testing.T) {
	for _, data := range []referralEmailPayload{
		{ReferralID: 1, Event: "requested"},
		{ReferralID: 1, Event: "accepted"},
		{ReferralID: 1, Event: "declined"},
		{ReferralID: 1, Event: "message", MessageID: 2},
	} {
		if !validReferralEmailPayload(data) {
			t.Fatalf("valid event rejected: %+v", data)
		}
	}
	for _, data := range []referralEmailPayload{
		{Event: "requested"},
		{ReferralID: 1, Event: "unknown"},
		{ReferralID: 1, Event: "message"},
		{ReferralID: 1, Event: "accepted", MessageID: 2},
	} {
		if validReferralEmailPayload(data) {
			t.Fatalf("invalid event accepted: %+v", data)
		}
	}
}

func TestReferralEmailEligibility(t *testing.T) {
	if os.Getenv("REFERBRIDGE_ALLOW_MIGRATION_TESTS") != "1" {
		t.Skip("isolated database not explicitly enabled")
	}
	u, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") || strings.TrimPrefix(u.Path, "/") != "referbridge_test" {
		t.Fatal("test database must be isolated and local")
	}
	base, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	schema := "rb_referral_mail_" + random()[:16]
	if _, err = base.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	database, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err = applyMigrations(ctx, database); err != nil {
		t.Fatal(err)
	}
	var requester, owner, job, referral, queueID int64
	if err = database.QueryRowContext(ctx, `INSERT INTO users(email,password,email_verified_at) VALUES('requester@example.invalid','synthetic',now()) RETURNING id`).Scan(&requester); err != nil {
		t.Fatal(err)
	}
	if err = database.QueryRowContext(ctx, `INSERT INTO users(email,password,email_verified_at) VALUES('owner@example.invalid','synthetic',now()) RETURNING id`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if err = database.QueryRowContext(ctx, `INSERT INTO jobs(owner_id,title,company,location,description) VALUES($1,'Synthetic','Synthetic','Remote','Synthetic') RETURNING id`, owner).Scan(&job); err != nil {
		t.Fatal(err)
	}
	if err = database.QueryRowContext(ctx, `INSERT INTO referrals(user_id,job_id,message) VALUES($1,$2,'Synthetic') RETURNING id`, requester, job).Scan(&referral); err != nil {
		t.Fatal(err)
	}
	if _, err = database.ExecContext(ctx, `INSERT INTO notification_preferences(user_id,referral_email) VALUES($1,true)`, owner); err != nil {
		t.Fatal(err)
	}
	if err = database.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,referral_id,status,attempts,lease_until) VALUES('referral_event','owner@example.invalid',$1,'processing',1,now()+interval '1 minute') RETURNING id`, referral).Scan(&queueID); err != nil {
		t.Fatal(err)
	}
	payload := `{"referral_id":` + strconv.FormatInt(referral, 10) + `,"event":"requested"}`
	current, err := currentReferralEmail(ctx, database, "owner@example.invalid", queueID, 1, payload)
	if err != nil || !current {
		t.Fatalf("eligible email rejected: %v", err)
	}
	if _, err = database.ExecContext(ctx, `UPDATE users SET suspended_at=now() WHERE id=$1`, requester); err != nil {
		t.Fatal(err)
	}
	current, err = currentReferralEmail(ctx, database, "owner@example.invalid", queueID, 1, payload)
	if err != nil || current {
		t.Fatalf("suspended requester remained eligible: %v", err)
	}
	if _, err = database.ExecContext(ctx, `UPDATE users SET suspended_at=NULL WHERE id=$1`, requester); err != nil {
		t.Fatal(err)
	}
	current, err = currentReferralEmail(ctx, database, "owner@example.invalid", queueID, 2, payload)
	if err != nil || current {
		t.Fatalf("stale lease accepted: %v", err)
	}
	if _, err = database.ExecContext(ctx, `INSERT INTO user_blocks(blocker_id,blocked_id) VALUES($1,$2)`, owner, requester); err != nil {
		t.Fatal(err)
	}
	current, err = currentReferralEmail(ctx, database, "owner@example.invalid", queueID, 1, payload)
	if err != nil || current {
		t.Fatalf("blocked relationship accepted: %v", err)
	}
	if _, err = database.ExecContext(ctx, `DELETE FROM user_blocks WHERE blocker_id=$1 AND blocked_id=$2`, owner, requester); err != nil {
		t.Fatal(err)
	}
	if _, err = database.ExecContext(ctx, `UPDATE notification_preferences SET referral_email=false WHERE user_id=$1`, owner); err != nil {
		t.Fatal(err)
	}
	current, err = currentReferralEmail(ctx, database, "owner@example.invalid", queueID, 1, payload)
	if err != nil || current {
		t.Fatalf("opted-out recipient accepted: %v", err)
	}
	if _, err = database.ExecContext(ctx, `UPDATE referrals SET status='accepted' WHERE id=$1`, referral); err != nil {
		t.Fatal(err)
	}
	if _, err = database.ExecContext(ctx, `INSERT INTO notification_preferences(user_id,referral_email) VALUES($1,true)`, requester); err != nil {
		t.Fatal(err)
	}
	if _, err = database.ExecContext(ctx, `UPDATE email_queue SET recipient='requester@example.invalid' WHERE id=$1`, queueID); err != nil {
		t.Fatal(err)
	}
	payload = `{"referral_id":` + strconv.FormatInt(referral, 10) + `,"event":"accepted"}`
	current, err = currentReferralEmail(ctx, database, "requester@example.invalid", queueID, 1, payload)
	if err != nil || !current {
		t.Fatalf("accepted event rejected: %v", err)
	}
	var messageID int64
	if err = database.QueryRowContext(ctx, `INSERT INTO referral_messages(referral_id,sender_id,message) VALUES($1,$2,'Synthetic') RETURNING id`, referral, requester).Scan(&messageID); err != nil {
		t.Fatal(err)
	}
	if _, err = database.ExecContext(ctx, `UPDATE notification_preferences SET message_email=true WHERE user_id=$1`, owner); err != nil {
		t.Fatal(err)
	}
	if _, err = database.ExecContext(ctx, `UPDATE email_queue SET recipient='owner@example.invalid',referral_message_id=$2 WHERE id=$1`, queueID, messageID); err != nil {
		t.Fatal(err)
	}
	payload = `{"referral_id":` + strconv.FormatInt(referral, 10) + `,"message_id":` + strconv.FormatInt(messageID, 10) + `,"event":"message"}`
	current, err = currentReferralEmail(ctx, database, "owner@example.invalid", queueID, 1, payload)
	if err != nil || !current {
		t.Fatalf("unread message rejected: %v", err)
	}
	if _, err = database.ExecContext(ctx, `UPDATE referral_messages SET read_at=now() WHERE id=$1`, messageID); err != nil {
		t.Fatal(err)
	}
	current, err = currentReferralEmail(ctx, database, "owner@example.invalid", queueID, 1, payload)
	if err != nil || current {
		t.Fatalf("read message accepted: %v", err)
	}
	t.Setenv("EMAIL_QUEUE_KEY", base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901")))
	previousDB := db
	db = database
	defer func() { db = previousDB }()
	requesterToken, ownerToken := random(), random()
	if _, err = database.ExecContext(ctx, `INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour'),($3,$4,now()+interval '1 hour')`, tokenDigest(requesterToken), requester, tokenDigest(ownerToken), owner); err != nil {
		t.Fatal(err)
	}
	pref := httptest.NewRequest(http.MethodPatch, "/api/notification-preferences", strings.NewReader(`{"referral_email":"true","message_email":"true"}`))
	prefResponse := httptest.NewRecorder()
	updateNotificationPreferences(prefResponse, pref, owner)
	if prefResponse.Code != 200 {
		t.Fatalf("preference update returned %d", prefResponse.Code)
	}
	var failedJob int64
	if err = database.QueryRowContext(ctx, `INSERT INTO jobs(owner_id,title,company,location,description) VALUES($1,'Rollback synthetic','Synthetic','Remote','Synthetic') RETURNING id`, owner).Scan(&failedJob); err != nil {
		t.Fatal(err)
	}
	if _, err = database.ExecContext(ctx, `CREATE FUNCTION reject_referral_mail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.kind='referral_event' THEN RAISE EXCEPTION 'synthetic queue failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER reject_referral_mail BEFORE INSERT ON email_queue FOR EACH ROW EXECUTE FUNCTION reject_referral_mail()`); err != nil {
		t.Fatal(err)
	}
	failedRequest := httptest.NewRequest(http.MethodPost, "/api/referrals", strings.NewReader(`{"job_id":"`+strconv.FormatInt(failedJob, 10)+`","message":"Synthetic request"}`))
	failedRequest.Header.Set("Authorization", "Bearer "+requesterToken)
	failedResponse := httptest.NewRecorder()
	createReferral(failedResponse, failedRequest, requester)
	var exists bool
	if err = database.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM referrals WHERE user_id=$1 AND job_id=$2)`, requester, failedJob).Scan(&exists); err != nil || failedResponse.Code != 503 || exists {
		t.Fatalf("queue failure did not roll back referral: %v", err)
	}
	if _, err = database.ExecContext(ctx, `DROP TRIGGER reject_referral_mail ON email_queue; DROP FUNCTION reject_referral_mail()`); err != nil {
		t.Fatal(err)
	}
	var job2 int64
	if err = database.QueryRowContext(ctx, `INSERT INTO jobs(owner_id,title,company,location,description) VALUES($1,'Second synthetic','Synthetic','Remote','Synthetic') RETURNING id`, owner).Scan(&job2); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/referrals", strings.NewReader(`{"job_id":"`+strconv.FormatInt(job2, 10)+`","message":"Synthetic request"}`))
	req.Header.Set("Authorization", "Bearer "+requesterToken)
	resp := httptest.NewRecorder()
	createReferral(resp, req, requester)
	if resp.Code != 200 {
		t.Fatalf("create referral returned %d", resp.Code)
	}
	var newReferral, pendingID int64
	var cipher []byte
	if err = database.QueryRowContext(ctx, `SELECT r.id,q.id,q.encrypted_payload FROM referrals r JOIN email_queue q ON q.referral_id=r.id WHERE r.job_id=$1 AND q.kind='referral_event' AND q.status='pending'`, job2).Scan(&newReferral, &pendingID, &cipher); err != nil {
		t.Fatal(err)
	}
	key, err := queueKey()
	if err != nil {
		t.Fatal(err)
	}
	plain, err := unseal(key, cipher)
	if err != nil || strings.Contains(plain, "Synthetic request") {
		t.Fatalf("invalid queued payload: %v", err)
	}
	if _, err = database.ExecContext(ctx, `UPDATE email_queue SET status='processing',attempts=1,lease_until=now()+interval '1 minute' WHERE id=$1`, pendingID); err != nil {
		t.Fatal(err)
	}
	current, err = currentReferralEmail(ctx, database, "owner@example.invalid", pendingID, 1, plain)
	if err != nil || !current {
		t.Fatalf("queued request is ineligible: %v", err)
	}
	decision := httptest.NewRequest(http.MethodPost, "/api/referrals/decision", strings.NewReader(`{"status":"accepted"}`))
	decision.Header.Set("Authorization", "Bearer "+ownerToken)
	decision.SetPathValue("id", strconv.FormatInt(newReferral, 10))
	decisionResponse := httptest.NewRecorder()
	decideReferral(decisionResponse, decision, owner)
	if decisionResponse.Code != 200 {
		t.Fatalf("decision returned %d", decisionResponse.Code)
	}
	var decisions int
	if err = database.QueryRowContext(ctx, `SELECT count(*) FROM email_queue WHERE referral_id=$1 AND recipient='requester@example.invalid' AND kind='referral_event' AND status='pending'`, newReferral).Scan(&decisions); err != nil || decisions != 1 {
		t.Fatalf("decision email not queued: %v", err)
	}
	msg := httptest.NewRequest(http.MethodPost, "/api/referrals/message", strings.NewReader(`{"message":"Private message"}`))
	msg.Header.Set("Authorization", "Bearer "+requesterToken)
	msg.SetPathValue("id", strconv.FormatInt(newReferral, 10))
	msgResponse := httptest.NewRecorder()
	sendReferralMessage(msgResponse, msg, requester)
	if msgResponse.Code != 200 {
		t.Fatalf("message returned %d", msgResponse.Code)
	}
	var messageQueue int
	if err = database.QueryRowContext(ctx, `SELECT count(*) FROM email_queue WHERE referral_id=$1 AND recipient='owner@example.invalid' AND referral_message_id IS NOT NULL AND status='pending'`, newReferral).Scan(&messageQueue); err != nil || messageQueue != 1 {
		t.Fatalf("message email not queued: %v", err)
	}
	off := httptest.NewRequest(http.MethodPatch, "/api/notification-preferences", strings.NewReader(`{"message_email":"false"}`))
	offResponse := httptest.NewRecorder()
	updateNotificationPreferences(offResponse, off, owner)
	if offResponse.Code != 200 {
		t.Fatalf("opt-out returned %d", offResponse.Code)
	}
	if err = database.QueryRowContext(ctx, `SELECT count(*) FROM email_queue WHERE referral_id=$1 AND referral_message_id IS NOT NULL AND status='pending'`, newReferral).Scan(&messageQueue); err != nil || messageQueue != 0 {
		t.Fatalf("opt-out did not cancel pending mail: %v", err)
	}
	var decisionQueue int64
	if err = database.QueryRowContext(ctx, `SELECT id FROM email_queue WHERE referral_id=$1 AND recipient='requester@example.invalid' AND kind='referral_event' AND status='pending'`, newReferral).Scan(&decisionQueue); err != nil {
		t.Fatal(err)
	}
	previousClient := http.DefaultClient
	transport := &referralMailTransport{}
	http.DefaultClient = &http.Client{Transport: transport, Timeout: 5 * time.Second}
	defer func() { http.DefaultClient = previousClient }()
	t.Setenv("EMAIL_PROVIDER", "resend")
	t.Setenv("RESEND_API_KEY", "synthetic-key")
	t.Setenv("SMTP_FROM", "sender@example.invalid")
	start := func() (context.CancelFunc, <-chan struct{}) {
		workerCtx, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { defer close(done); runEmailWorker(workerCtx) }()
		return stop, done
	}
	waitStatus := func(status string, attempts int) {
		t.Helper()
		for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); {
			var state string
			var n int
			if e := database.QueryRowContext(ctx, `SELECT status,attempts FROM email_queue WHERE id=$1`, decisionQueue).Scan(&state, &n); e != nil {
				t.Fatal(e)
			}
			if state == status && n == attempts {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("worker did not reach %s attempt %d", status, attempts)
	}
	stop, done := start()
	waitStatus("pending", 1)
	stop()
	<-done
	if _, err = database.ExecContext(ctx, `UPDATE email_queue SET available_at=clock_timestamp()-interval '1 second' WHERE id=$1`, decisionQueue); err != nil {
		t.Fatal(err)
	}
	stop, done = start()
	waitStatus("sent", 2)
	stop()
	<-done
	var cleared bool
	if err = database.QueryRowContext(ctx, `SELECT encrypted_payload IS NULL FROM email_queue WHERE id=$1`, decisionQueue).Scan(&cleared); err != nil || !cleared || transport.calls.Load() != 2 {
		t.Fatalf("worker retry did not complete: %v", err)
	}
	mailBody, _ := transport.body.Load().(string)
	if !strings.Contains(mailBody, "referral update") || strings.Contains(mailBody, "Synthetic request") || strings.Contains(mailBody, "Private message") {
		t.Fatal("referral email did not use generic content")
	}
}
