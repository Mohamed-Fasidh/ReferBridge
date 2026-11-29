package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLegacyShortPasswordLoginAndChange(t *testing.T) {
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
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	schema := "rb_legacy_test_" + random()[:16]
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
	t.Setenv("EMAIL_QUEUE_KEY", base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901")))
	previous := db
	db = isolated
	defer func() { db = previous }()
	if _, err = db.ExecContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES($1,$2,now())", "legacy@example.invalid", "salt:"+hash("salt", "old-short")); err != nil {
		t.Fatal(err)
	}
	login := httptest.NewRecorder()
	routes().ServeHTTP(login, httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"email":"legacy@example.invalid","password":"old-short"}`)))
	if login.Code != 200 {
		t.Fatalf("legacy login returned %d", login.Code)
	}
	var session struct {
		Token string `json:"token"`
	}
	if err = json.Unmarshal(login.Body.Bytes(), &session); err != nil || session.Token == "" {
		t.Fatal("legacy login did not return a token")
	}
	change := httptest.NewRecorder()
	request := httptest.NewRequest("POST", "/api/password/change", strings.NewReader(`{"current_password":"old-short","password":"New-password-123!","confirm_password":"New-password-123!"}`))
	request.Header.Set("Authorization", "Bearer "+session.Token)
	routes().ServeHTTP(change, request)
	if change.Code != 200 {
		t.Fatalf("legacy password change returned %d", change.Code)
	}
	sessions := httptest.NewRecorder()
	oldSession := httptest.NewRequest("GET", "/api/sessions", nil)
	oldSession.Header.Set("Authorization", "Bearer "+session.Token)
	routes().ServeHTTP(sessions, oldSession)
	if sessions.Code != 401 {
		t.Fatalf("old session after password change returned %d", sessions.Code)
	}
	retry := httptest.NewRecorder()
	routes().ServeHTTP(retry, httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"email":"legacy@example.invalid","password":"old-short"}`)))
	if retry.Code != 401 {
		t.Fatalf("old password after change returned %d", retry.Code)
	}
	fresh := httptest.NewRecorder()
	routes().ServeHTTP(fresh, httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"email":"legacy@example.invalid","password":"New-password-123!"}`)))
	if fresh.Code != 200 {
		t.Fatalf("new password after change returned %d", fresh.Code)
	}
	var freshSession struct {
		Token string `json:"token"`
	}
	if err = json.Unmarshal(fresh.Body.Bytes(), &freshSession); err != nil || freshSession.Token == "" {
		t.Fatal("new password login did not return a token")
	}
	usable := httptest.NewRecorder()
	usableRequest := httptest.NewRequest("GET", "/api/sessions", nil)
	usableRequest.Header.Set("Authorization", "Bearer "+freshSession.Token)
	routes().ServeHTTP(usable, usableRequest)
	if usable.Code != 200 {
		t.Fatalf("new session after password change returned %d", usable.Code)
	}
}

func TestAccountDeletionReauthAndSessionRevocation(t *testing.T) {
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
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	schema := "rb_delete_test_" + random()[:16]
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
	t.Setenv("EMAIL_QUEUE_KEY", base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901")))
	previous := db
	db = isolated
	defer func() { db = previous }()
	password := "Delete-account-123!"
	salt := "delete-test-salt"
	var id int64
	if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at,display_name,profile_visibility) VALUES($1,$2,now(),'Delete me','members') RETURNING id", "delete@example.invalid", salt+":"+hash(salt, password)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	token := "a" + random()[1:]
	if _, err = db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,clock_timestamp()+interval '1 hour')", tokenDigest(token), id); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO jobs(owner_id,title,company,location,description) VALUES($1,'Delete listing','Synthetic','Remote','Synthetic')", id); err != nil {
		t.Fatal(err)
	}
	firstResumeKey, currentResumeKey := random(), random()
	reservationKey := random()
	reservationTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = reserveResumeUpload(ctx, reservationTx, id, "local", reservationKey); err != nil {
		reservationTx.Rollback()
		t.Fatal(err)
	}
	if err = reservationTx.Commit(); err != nil {
		t.Fatal(err)
	}
	expiredReservationKey := random()
	expiredTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = reserveResumeUpload(ctx, expiredTx, id, "local", expiredReservationKey); err != nil {
		expiredTx.Rollback()
		t.Fatal(err)
	}
	if err = expiredTx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE resume_upload_reservations SET expires_at=clock_timestamp()-interval '1 second' WHERE object_key=$1`, expiredReservationKey); err != nil {
		t.Fatal(err)
	}
	holdingTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = holdingTx.ExecContext(ctx, `SELECT object_key FROM resume_upload_reservations WHERE object_key=$1 FOR UPDATE`, expiredReservationKey); err != nil {
		holdingTx.Rollback()
		t.Fatal(err)
	}
	if n, e := recoverExpiredResumeReservations(ctx, db); e != nil || n != 0 {
		holdingTx.Rollback()
		t.Fatalf("recovery took a locked reservation: %d, %v", n, e)
	}
	if err = holdingTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if n, e := recoverExpiredResumeReservations(ctx, db); e != nil || n != 1 {
		t.Fatalf("expired reservation recovery: %d, %v", n, e)
	}
	var reservationRecoveryOK bool
	if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM resume_upload_reservations WHERE object_key=$1) AND NOT EXISTS(SELECT 1 FROM resume_upload_reservations WHERE object_key=$2) AND EXISTS(SELECT 1 FROM resume_object_cleanup WHERE object_key=$2 AND completed_at IS NULL)`, reservationKey, expiredReservationKey).Scan(&reservationRecoveryOK); err != nil || !reservationRecoveryOK {
		t.Fatalf("expired reservation transfer incorrect: %v", err)
	}
	for _, resumeKey := range []string{firstResumeKey, currentResumeKey} {
		tx, e := db.BeginTx(ctx, nil)
		if e != nil {
			t.Fatal(e)
		}
		if e = replaceResumeMetadata(ctx, tx, id, "local", resumeKey, "application/pdf", random(), 42); e != nil {
			tx.Rollback()
			t.Fatal(e)
		}
		if e = tx.Commit(); e != nil {
			t.Fatal(e)
		}
	}
	var replacedQueued bool
	if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM resume_object_cleanup WHERE storage_backend='local' AND object_key=$1)`, firstResumeKey).Scan(&replacedQueued); err != nil || !replacedQueued {
		t.Fatalf("old resume was not queued: %v", err)
	}
	rolledBackKey := random()
	rollbackTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = replaceResumeMetadata(ctx, rollbackTx, id, "local", rolledBackKey, "application/pdf", random(), 42); err != nil {
		rollbackTx.Rollback()
		t.Fatal(err)
	}
	if err = rollbackTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var originalRetained, cleanupNotQueued bool
	if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_resumes WHERE user_id=$1 AND object_key=$2),NOT EXISTS(SELECT 1 FROM resume_object_cleanup WHERE storage_backend='local' AND object_key=$2)`, id, currentResumeKey).Scan(&originalRetained, &cleanupNotQueued); err != nil || !originalRetained || !cleanupNotQueued {
		t.Fatalf("resume replacement rollback was not atomic: %v", err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE users SET suspended_at=now() WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	suspendedTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = replaceResumeMetadata(ctx, suspendedTx, id, "local", rolledBackKey, "application/pdf", random(), 42)
	suspendedTx.Rollback()
	if err != sql.ErrNoRows {
		t.Fatalf("suspended account replacement returned %v", err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE users SET suspended_at=NULL WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"INSERT INTO oauth_identities(provider,subject,user_id) VALUES('google','synthetic-subject',$1)",
		"INSERT INTO oauth_authorizations(state_hash,encrypted_verifier,encrypted_nonce,nonce_hash,link_user_id,expires_at) VALUES('synthetic-state',decode('01','hex'),decode('01','hex'),'nonce',$1,now()+interval '1 hour')",
		"INSERT INTO user_mfa(user_id,encrypted_secret) VALUES($1,decode('01','hex'))",
		"INSERT INTO mfa_recovery_codes(user_id,code_hash) VALUES($1,'synthetic-code')",
		"INSERT INTO mfa_login_challenges(user_id,token_hash,expires_at) VALUES($1,'synthetic-challenge',now()+interval '1 hour')",
	} {
		if _, err = db.ExecContext(ctx, query, id); err != nil {
			t.Fatal(err)
		}
	}
	key, err := queueKey()
	if err != nil {
		t.Fatal(err)
	}
	secret, err := seal(key, "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE user_mfa SET encrypted_secret=$1,enabled_at=now() WHERE user_id=$2", secret, id); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO mfa_recovery_codes(user_id,code_hash) VALUES($1,$2)", id, recoveryHash("SYNTHETIC-RECOVERY")); err != nil {
		t.Fatal(err)
	}
	var otherUser, otherJob, outgoingReferral int64
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,password,email_verified_at) VALUES('deletion-peer@example.invalid','synthetic',now()) RETURNING id`).Scan(&otherUser); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO jobs(owner_id,title,company,location,description) VALUES($1,'Peer job','Synthetic','Remote','Synthetic') RETURNING id`, otherUser).Scan(&otherJob); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO referrals(user_id,job_id,message) VALUES($1,$2,'Private synthetic referral') RETURNING id`, id, otherJob).Scan(&outgoingReferral); err != nil {
		t.Fatal(err)
	}
	var pendingReferralMail, processingReferralMail int64
	if err = db.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload,referral_id,status) VALUES('referral_event','deletion-peer@example.invalid',$2,$1,'pending') RETURNING id`, outgoingReferral, []byte("synthetic")).Scan(&pendingReferralMail); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload,referral_id,status,attempts,lease_until) VALUES('referral_event','deletion-peer@example.invalid',$2,$1,'processing',1,now()+interval '1 minute') RETURNING id`, outgoingReferral, []byte("synthetic")).Scan(&processingReferralMail); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO activity(user_id,message) VALUES($1,'Private synthetic activity'),($2,'Other activity')`, id, otherUser); err != nil {
		t.Fatal(err)
	}
	var ownJob, ownEvidence, peerEvidence int64
	if err = db.QueryRowContext(ctx, `SELECT id FROM jobs WHERE owner_id=$1 LIMIT 1`, id).Scan(&ownJob); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO job_verification_requests(job_id,requester_id,evidence) VALUES($1,$2,'Private synthetic evidence') RETURNING id`, ownJob, id).Scan(&ownEvidence); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO job_verification_requests(job_id,requester_id,evidence) VALUES($1,$2,'Other evidence') RETURNING id`, otherJob, otherUser).Scan(&peerEvidence); err != nil {
		t.Fatal(err)
	}
	bad := httptest.NewRecorder()
	badRequest := httptest.NewRequest("DELETE", "/api/account", strings.NewReader(`{"password":"wrong-password","confirmation":"DELETE"}`))
	badRequest.Header.Set("Authorization", "Bearer "+token)
	routes().ServeHTTP(bad, badRequest)
	if bad.Code != 400 {
		t.Fatalf("wrong deletion password returned %d", bad.Code)
	}
	var identitiesBefore int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM oauth_identities WHERE user_id=$1", id).Scan(&identitiesBefore); err != nil || identitiesBefore != 1 {
		t.Fatalf("failed reauthentication changed linked identity: count=%d, error=%v", identitiesBefore, err)
	}
	var referralText string
	if err = db.QueryRowContext(ctx, `SELECT message FROM referrals WHERE id=$1`, outgoingReferral).Scan(&referralText); err != nil || referralText != "Private synthetic referral" {
		t.Fatalf("failed deletion changed referral: %v", err)
	}
	var untouchedMail bool
	if err = db.QueryRowContext(ctx, `SELECT status='pending' AND encrypted_payload IS NOT NULL FROM email_queue WHERE id=$1`, pendingReferralMail).Scan(&untouchedMail); err != nil || !untouchedMail {
		t.Fatalf("failed deletion changed queued email: %v", err)
	}
	for _, payload := range []string{`{"password":"Delete-account-123!","confirmation":"DELETE"}`, `{"password":"Delete-account-123!","confirmation":"DELETE","mfa_code":"wrong"}`} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("DELETE", "/api/account", strings.NewReader(payload))
		r.Header.Set("Authorization", "Bearer "+token)
		routes().ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatalf("missing or incorrect MFA returned %d", w.Code)
		}
	}
	var activeBefore bool
	if err = db.QueryRowContext(ctx, "SELECT deleted_at IS NULL FROM users WHERE id=$1", id).Scan(&activeBefore); err != nil || !activeBefore {
		t.Fatalf("MFA failure changed the account: %v", err)
	}
	var beforeResume int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM user_resumes WHERE user_id=$1`, id).Scan(&beforeResume); err != nil || beforeResume != 1 {
		t.Fatalf("failed deletion changed resume association: %v", err)
	}
	deleted := httptest.NewRecorder()
	deleteRequest := httptest.NewRequest("DELETE", "/api/account", strings.NewReader(`{"password":"Delete-account-123!","confirmation":"DELETE","mfa_code":"SYNTHETIC-RECOVERY"}`))
	deleteRequest.Header.Set("Authorization", "Bearer "+token)
	routes().ServeHTTP(deleted, deleteRequest)
	if deleted.Code != 200 {
		t.Fatalf("account deletion returned %d", deleted.Code)
	}
	var redacted bool
	if err = db.QueryRowContext(ctx, "SELECT deleted_at IS NOT NULL AND email LIKE 'deleted-%@deleted.invalid' AND email_verified_at IS NULL AND display_name='' FROM users WHERE id=$1", id).Scan(&redacted); err != nil || !redacted {
		t.Fatalf("account data was not redacted: %v", err)
	}
	var sessions int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM sessions WHERE user_id=$1", id).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("sessions retained after deletion: %v", err)
	}
	var referralRedacted, activityRemoved, peerPreserved bool
	if err = db.QueryRowContext(ctx, `SELECT (SELECT message='[Removed after account deletion]' FROM referrals WHERE id=$2),NOT EXISTS(SELECT 1 FROM activity WHERE user_id=$1),EXISTS(SELECT 1 FROM activity WHERE user_id=$3 AND message='Other activity')`, id, outgoingReferral, otherUser).Scan(&referralRedacted, &activityRemoved, &peerPreserved); err != nil || !referralRedacted || !activityRemoved || !peerPreserved {
		t.Fatalf("account free-text cleanup failed: %v", err)
	}
	var evidenceRedacted, peerEvidencePreserved bool
	if err = db.QueryRowContext(ctx, `SELECT (SELECT evidence='[Removed after account deletion]' FROM job_verification_requests WHERE id=$1),(SELECT evidence='Other evidence' FROM job_verification_requests WHERE id=$2)`, ownEvidence, peerEvidence).Scan(&evidenceRedacted, &peerEvidencePreserved); err != nil || !evidenceRedacted || !peerEvidencePreserved {
		t.Fatalf("verification evidence cleanup failed: %v", err)
	}
	var cancelledMail int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM email_queue WHERE id IN ($1,$2) AND status='dead' AND encrypted_payload IS NULL AND lease_until IS NULL`, pendingReferralMail, processingReferralMail).Scan(&cancelledMail); err != nil || cancelledMail != 2 {
		t.Fatalf("referral email cleanup failed: %v", err)
	}
	var deletedResume, queuedResume bool
	if err = db.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM user_resumes WHERE user_id=$1), EXISTS(SELECT 1 FROM resume_object_cleanup WHERE storage_backend='local' AND object_key=$2)`, id, currentResumeKey).Scan(&deletedResume, &queuedResume); err != nil || !deletedResume || !queuedResume {
		t.Fatalf("resume cleanup not recorded on deletion: %v", err)
	}
	var reservationQueued bool
	if err = db.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM resume_upload_reservations WHERE object_key=$1) AND EXISTS(SELECT 1 FROM resume_object_cleanup WHERE object_key=$1)`, reservationKey).Scan(&reservationQueued); err != nil || !reservationQueued {
		t.Fatalf("interrupted upload cleanup not retained: %v", err)
	}
	// The local object is absent, as if a previous worker deleted it and crashed
	// before committing. Repeating cleanup must remove the durable queue entry.
	store, err := newLocalResumeStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		processed, e := cleanupResumeObject(ctx, db, "local", store)
		if e != nil || !processed {
			t.Fatalf("cleanup retry failed: %v", e)
		}
	}
	processed, err := cleanupResumeObject(ctx, db, "local", store)
	if err != nil || processed {
		t.Fatalf("unexpected remaining cleanup: %v", err)
	}
	actualKey, err := store.Put([]byte("synthetic cleanup object"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO resume_object_cleanup(storage_backend,object_key) VALUES('local',$1)`, actualKey); err != nil {
		t.Fatal(err)
	}
	failedStore := &failingResumeDeleteStore{resumeStore: store}
	if processed, err = cleanupResumeObject(ctx, db, "local", failedStore); err == nil || processed {
		t.Fatal("storage failure was not reported")
	}
	var queued bool
	if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM resume_object_cleanup WHERE storage_backend='local' AND object_key=$1 AND attempts=1 AND next_attempt_at>clock_timestamp())`, actualKey).Scan(&queued); err != nil || !queued {
		t.Fatalf("failed cleanup lost queue entry: %v", err)
	}
	nextKey, err := store.Put([]byte("synthetic next object"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO resume_object_cleanup(storage_backend,object_key) VALUES('local',$1)`, nextKey); err != nil {
		t.Fatal(err)
	}
	if processed, err = cleanupResumeObject(ctx, db, "local", store); err != nil || !processed {
		t.Fatalf("next cleanup blocked by failed object: %v", err)
	}
	if reader, e := store.Open(nextKey); e == nil {
		reader.Close()
		t.Fatal("next object was not cleaned")
	}
	if _, err = db.ExecContext(ctx, `UPDATE resume_object_cleanup SET next_attempt_at=clock_timestamp()-interval '1 second' WHERE storage_backend='local' AND object_key=$1`, actualKey); err != nil {
		t.Fatal(err)
	}
	if processed, err = cleanupResumeObject(ctx, db, "local", store); err != nil || !processed {
		t.Fatalf("actual object cleanup failed: %v", err)
	}
	if reader, e := store.Open(actualKey); e == nil {
		reader.Close()
		t.Fatal("cleanup retained local object")
	}
	var completed bool
	if err = db.QueryRowContext(ctx, `SELECT completed_at IS NOT NULL FROM resume_object_cleanup WHERE storage_backend='local' AND object_key=$1`, actualKey).Scan(&completed); err != nil || !completed {
		t.Fatalf("cleanup tombstone missing: %v", err)
	}
	var checkUser int64
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,password,email_verified_at) VALUES('cleanup-check@example.invalid','synthetic',now()) RETURNING id`).Scan(&checkUser); err != nil {
		t.Fatal(err)
	}
	txCheck, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = replaceResumeMetadata(ctx, txCheck, checkUser, "local", actualKey, "application/pdf", random(), 42)
	txCheck.Rollback()
	if err == nil {
		t.Fatal("deleted object key was reattached")
	}
	raceKey, err := store.Put([]byte("synthetic concurrent object"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO resume_object_cleanup(storage_backend,object_key) VALUES('local',$1)`, raceKey); err != nil {
		t.Fatal(err)
	}
	held := &heldResumeDeleteStore{resumeStore: store, started: make(chan struct{}), release: make(chan struct{})}
	cleanupDone := make(chan error, 1)
	go func() { _, e := cleanupResumeObject(ctx, db, "local", held); cleanupDone <- e }()
	select {
	case <-held.started:
	case <-time.After(5 * time.Second):
		close(held.release)
		t.Fatal("cleanup did not start")
	}
	associationDone := make(chan error, 1)
	go func() {
		tx, e := db.BeginTx(ctx, nil)
		if e != nil {
			associationDone <- e
			return
		}
		defer tx.Rollback()
		e = replaceResumeMetadata(ctx, tx, checkUser, "local", raceKey, "application/pdf", random(), 42)
		associationDone <- e
	}()
	observed := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE 'SELECT pg_advisory_xact_lock(hashtextextended(%')`).Scan(&observed); err != nil {
			close(held.release)
			t.Fatal(err)
		}
		if observed {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	close(held.release)
	if !observed {
		t.Fatal("association did not wait for object lock")
	}
	if e := <-cleanupDone; e != nil {
		t.Fatalf("concurrent cleanup failed: %v", e)
	}
	if e := <-associationDone; e == nil {
		t.Fatal("association reused concurrently deleted object")
	}
	workerKey, err := store.Put([]byte("synthetic worker object"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO resume_object_cleanup(storage_backend,object_key) VALUES('local',$1)`, workerKey); err != nil {
		t.Fatal(err)
	}
	expiredWorkerKey, err := store.Put([]byte("synthetic abandoned upload"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO resume_upload_reservations(storage_backend,object_key,user_id,expires_at) VALUES('local',$1,$2,clock_timestamp()-interval '1 second')`, expiredWorkerKey, checkUser); err != nil {
		t.Fatal(err)
	}
	retryStore := &retryResumeDeleteStore{resumeStore: store}
	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	errorsSeen := make(chan error, 1)
	go func() {
		defer close(workerDone)
		runResumeCleanup(workerCtx, db, "local", retryStore, 50*time.Millisecond, func(e error) {
			select {
			case errorsSeen <- e:
			default:
			}
		})
	}()
	defer func() { stopWorker(); <-workerDone }()
	select {
	case <-errorsSeen:
	case <-time.After(5 * time.Second):
		t.Fatal("cleanup worker did not report failure")
	}
	// Accelerate the retry in this isolated fixture; production backoff remains unchanged.
	if _, err = db.ExecContext(ctx, `UPDATE resume_object_cleanup SET next_attempt_at=clock_timestamp()-interval '1 second' WHERE storage_backend='local' AND object_key IN ($1,$2) AND completed_at IS NULL`, workerKey, expiredWorkerKey); err != nil {
		t.Fatal(err)
	}
	workerCompleted := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if err = db.QueryRowContext(ctx, `SELECT count(*)=2 FROM resume_object_cleanup WHERE storage_backend='local' AND object_key IN ($1,$2) AND completed_at IS NOT NULL`, workerKey, expiredWorkerKey).Scan(&workerCompleted); err != nil {
			t.Fatal(err)
		}
		if workerCompleted {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	stopWorker()
	<-workerDone
	if !workerCompleted || retryStore.calls.Load() < 2 {
		t.Fatal("cleanup worker did not retry")
	}
	if reader, e := store.Open(workerKey); e == nil {
		reader.Close()
		t.Fatal("worker left object behind")
	}
	if reader, e := store.Open(expiredWorkerKey); e == nil {
		reader.Close()
		t.Fatal("worker left abandoned object behind")
	}
	ownerKey, otherKey := random(), random()
	var anotherUser int64
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,password,email_verified_at) VALUES('resume-other@example.invalid','synthetic',now()) RETURNING id`).Scan(&anotherUser); err != nil {
		t.Fatal(err)
	}
	for _, pair := range []struct {
		id  int64
		key string
	}{{checkUser, ownerKey}, {anotherUser, otherKey}} {
		tx, e := db.BeginTx(ctx, nil)
		if e != nil {
			t.Fatal(e)
		}
		if e = replaceResumeMetadata(ctx, tx, pair.id, "local", pair.key, "application/pdf", random(), 42); e != nil {
			tx.Rollback()
			t.Fatal(e)
		}
		if e = tx.Commit(); e != nil {
			t.Fatal(e)
		}
	}
	removeTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = removeResumeMetadata(ctx, removeTx, checkUser); err != nil {
		removeTx.Rollback()
		t.Fatal(err)
	}
	if err = removeTx.Commit(); err != nil {
		t.Fatal(err)
	}
	var ownerRemoved, otherRetained, ownerQueued bool
	if err = db.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM user_resumes WHERE user_id=$1),EXISTS(SELECT 1 FROM user_resumes WHERE user_id=$2 AND object_key=$3),EXISTS(SELECT 1 FROM resume_object_cleanup WHERE object_key=$4 AND completed_at IS NULL)`, checkUser, anotherUser, otherKey, ownerKey).Scan(&ownerRemoved, &otherRetained, &ownerQueued); err != nil || !ownerRemoved || !otherRetained || !ownerQueued {
		t.Fatalf("resume removal isolation failed: %v", err)
	}
	readContent := []byte("synthetic private resume")
	readKey, err := store.Put(readContent)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(readContent)
	readTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = replaceResumeMetadata(ctx, readTx, checkUser, "local", readKey, "application/pdf", fmt.Sprintf("%x", digest), int64(len(readContent))); err != nil {
		readTx.Rollback()
		t.Fatal(err)
	}
	if err = readTx.Commit(); err != nil {
		t.Fatal(err)
	}
	read, media, err := readOwnResume(ctx, db, store, "local", checkUser)
	if err != nil || string(read) != string(readContent) || media != "application/pdf" {
		t.Fatalf("owner read failed: %v", err)
	}
	if _, _, err = readOwnResume(ctx, db, store, "local", id); err != sql.ErrNoRows {
		t.Fatalf("deleted user read returned %v", err)
	}
	if _, _, err = readOwnResume(ctx, db, store, "s3", checkUser); err != sql.ErrNoRows {
		t.Fatalf("wrong backend read returned %v", err)
	}
	if err = os.WriteFile(filepath.Join(store.root, readKey), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = readOwnResume(ctx, db, store, "local", checkUser); err == nil {
		t.Fatal("tampered resume accepted")
	}
	removeTx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = removeResumeMetadata(ctx, removeTx, checkUser); err != nil {
		removeTx.Rollback()
		t.Fatal(err)
	}
	if err = removeTx.Commit(); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"SELECT count(*) FROM oauth_identities WHERE user_id=$1",
		"SELECT count(*) FROM oauth_authorizations WHERE link_user_id=$1 OR result_user_id=$1",
		"SELECT count(*) FROM user_mfa WHERE user_id=$1",
		"SELECT count(*) FROM mfa_recovery_codes WHERE user_id=$1",
		"SELECT count(*) FROM mfa_login_challenges WHERE user_id=$1",
	} {
		var remaining int
		if err = db.QueryRowContext(ctx, query, id).Scan(&remaining); err != nil || remaining != 0 {
			t.Fatalf("authentication data retained after deletion: count=%d, error=%v", remaining, err)
		}
	}
	var hidden bool
	if err = db.QueryRowContext(ctx, "SELECT expires_at<=clock_timestamp() FROM jobs WHERE owner_id=$1", id).Scan(&hidden); err != nil || !hidden {
		t.Fatalf("listing remained active after deletion: %v", err)
	}
	protected := httptest.NewRecorder()
	protectedRequest := httptest.NewRequest("GET", "/api/sessions", nil)
	protectedRequest.Header.Set("Authorization", "Bearer "+token)
	routes().ServeHTTP(protected, protectedRequest)
	if protected.Code != 401 {
		t.Fatalf("deleted session returned %d", protected.Code)
	}
	var secondID int64
	if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES($1,$2,now()) RETURNING id", "no-mfa-delete@example.invalid", salt+":"+hash(salt, password)).Scan(&secondID); err != nil {
		t.Fatal(err)
	}
	secondToken := random()
	if _, err = db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,clock_timestamp()+interval '1 hour')", tokenDigest(secondToken), secondID); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("DELETE", "/api/account", strings.NewReader(`{"password":"Delete-account-123!","confirmation":"DELETE","mfa_code":""}`))
	r.Header.Set("Authorization", "Bearer "+secondToken)
	routes().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("non-MFA account deletion returned %d", w.Code)
	}
	// Google-created accounts have an unknown random password. Mailbox recovery
	// can establish one before the normal reauthenticated deletion flow.
	var googleUser int64
	googleSalt := random()
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,password,email_verified_at) VALUES('google-delete@example.invalid',$1,now()) RETURNING id`, googleSalt+":"+hash(googleSalt, random())).Scan(&googleUser); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO oauth_identities(provider,subject,user_id) VALUES('google','synthetic-google-delete',$1)`, googleUser); err != nil {
		t.Fatal(err)
	}
	forgot := httptest.NewRecorder()
	routes().ServeHTTP(forgot, httptest.NewRequest(http.MethodPost, "/api/forgot-password", strings.NewReader(`{"email":"google-delete@example.invalid"}`)))
	if forgot.Code != 200 {
		t.Fatalf("Google account recovery request returned %d", forgot.Code)
	}
	var resetCipher []byte
	if err = db.QueryRowContext(ctx, `SELECT encrypted_payload FROM email_queue WHERE kind='password_reset' AND recipient='google-delete@example.invalid' AND status='pending'`).Scan(&resetCipher); err != nil {
		t.Fatal(err)
	}
	resetToken, err := unseal(key, resetCipher)
	if err != nil {
		t.Fatal(err)
	}
	reset := httptest.NewRecorder()
	routes().ServeHTTP(reset, httptest.NewRequest(http.MethodPost, "/api/reset-password", strings.NewReader(`{"token":"`+resetToken+`","password":"New-google-password-123!","confirm_password":"New-google-password-123!"}`)))
	if reset.Code != 200 {
		t.Fatalf("Google account password setup returned %d", reset.Code)
	}
	login := httptest.NewRecorder()
	routes().ServeHTTP(login, httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"email":"google-delete@example.invalid","password":"New-google-password-123!"}`)))
	var loginBody struct {
		Token string `json:"token"`
	}
	if login.Code != 200 || json.Unmarshal(login.Body.Bytes(), &loginBody) != nil || loginBody.Token == "" {
		t.Fatalf("Google account password sign-in returned %d", login.Code)
	}
	googleDeletion := httptest.NewRequest(http.MethodDelete, "/api/account", strings.NewReader(`{"password":"New-google-password-123!","confirmation":"DELETE"}`))
	googleDeletion.Header.Set("Authorization", "Bearer "+loginBody.Token)
	googleDeletionResponse := httptest.NewRecorder()
	routes().ServeHTTP(googleDeletionResponse, googleDeletion)
	if googleDeletionResponse.Code != 200 {
		t.Fatalf("Google account deletion returned %d", googleDeletionResponse.Code)
	}
	var finalizeUser int64
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,password,email_verified_at) VALUES('finalize@example.invalid','synthetic',now()) RETURNING id`).Scan(&finalizeUser); err != nil {
		t.Fatal(err)
	}
	finalKey := random()
	finalTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = reserveResumeUpload(ctx, finalTx, finalizeUser, "local", finalKey); err != nil {
		finalTx.Rollback()
		t.Fatal(err)
	}
	if err = finalTx.Commit(); err != nil {
		t.Fatal(err)
	}
	finalTx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = finalizeResumeUpload(ctx, finalTx, finalizeUser, "local", finalKey, "application/pdf", random(), 42); err != nil {
		finalTx.Rollback()
		t.Fatal(err)
	}
	if err = finalTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	var reservationStillExists bool
	if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM resume_upload_reservations WHERE object_key=$1) AND NOT EXISTS(SELECT 1 FROM user_resumes WHERE user_id=$2)`, finalKey, finalizeUser).Scan(&reservationStillExists); err != nil || !reservationStillExists {
		t.Fatalf("rollback lost reservation: %v", err)
	}
	finalTx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = finalizeResumeUpload(ctx, finalTx, finalizeUser, "local", finalKey, "application/pdf", random(), 42); err != nil {
		finalTx.Rollback()
		t.Fatal(err)
	}
	if err = finalTx.Commit(); err != nil {
		t.Fatal(err)
	}
	var finalized bool
	if err = db.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM resume_upload_reservations WHERE object_key=$1) AND EXISTS(SELECT 1 FROM user_resumes WHERE user_id=$2 AND object_key=$1)`, finalKey, finalizeUser).Scan(&finalized); err != nil || !finalized {
		t.Fatalf("reservation finalization failed: %v", err)
	}
	expiredKey := random()
	finalTx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = reserveResumeUpload(ctx, finalTx, finalizeUser, "local", expiredKey); err != nil {
		finalTx.Rollback()
		t.Fatal(err)
	}
	if err = finalTx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE resume_upload_reservations SET expires_at=clock_timestamp()-interval '1 second' WHERE object_key=$1`, expiredKey); err != nil {
		t.Fatal(err)
	}
	finalTx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = finalizeResumeUpload(ctx, finalTx, finalizeUser, "local", expiredKey, "application/pdf", random(), 42)
	finalTx.Rollback()
	if err == nil {
		t.Fatal("expired reservation finalized")
	}
	var uploadUser int64
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,password,email_verified_at) VALUES('upload@example.invalid','synthetic',now()) RETURNING id`).Scan(&uploadUser); err != nil {
		t.Fatal(err)
	}
	uploadToken := random()
	if _, err = db.ExecContext(ctx, `INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,clock_timestamp()+interval '1 hour')`, tokenDigest(uploadToken), uploadUser); err != nil {
		t.Fatal(err)
	}
	uploadData := []byte("%PDF-1.7\nsynthetic upload\n%%EOF\n")
	if err = uploadLocalResume(ctx, db, store, func(context.Context, []byte) error { return nil }, uploadUser, uploadToken, uploadData); err != nil {
		t.Fatalf("local upload failed: %v", err)
	}
	got, kind, err := readOwnResume(ctx, db, store, "local", uploadUser)
	if err != nil || string(got) != string(uploadData) || kind != "application/pdf" {
		t.Fatalf("uploaded file not readable: %v", err)
	}
	if err = uploadLocalResume(ctx, db, store, func(context.Context, []byte) error { return errResumeRejected }, uploadUser, uploadToken, uploadData); err != errResumeRejected {
		t.Fatalf("rejected scan was accepted: %v", err)
	}
	var uploadReservations int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM resume_upload_reservations WHERE user_id=$1`, uploadUser).Scan(&uploadReservations); err != nil || uploadReservations != 0 {
		t.Fatalf("unexpected upload reservations: %v", err)
	}
	uploadLock, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer uploadLock.Rollback()
	if _, err = uploadLock.ExecContext(ctx, `SELECT id FROM users WHERE id=$1 FOR UPDATE`, uploadUser); err != nil {
		t.Fatal(err)
	}
	uploadDone := make(chan error, 1)
	go func() {
		uploadDone <- uploadLocalResume(ctx, db, store, func(context.Context, []byte) error { return nil }, uploadUser, uploadToken, uploadData)
	}()
	uploadWaiting := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE 'SELECT id FROM users WHERE id=%FOR UPDATE')`).Scan(&uploadWaiting); err != nil {
			t.Fatal(err)
		}
		if uploadWaiting {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !uploadWaiting {
		t.Fatal("upload did not wait for account lock")
	}
	if _, err = uploadLock.ExecContext(ctx, `DELETE FROM sessions WHERE token=$1`, tokenDigest(uploadToken)); err != nil {
		t.Fatal(err)
	}
	if err = uploadLock.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-uploadDone:
		if e == nil {
			t.Fatal("revoked session uploaded a resume")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	got, _, err = readOwnResume(ctx, db, store, "local", uploadUser)
	if err != nil || string(got) != string(uploadData) {
		t.Fatalf("revoked upload changed prior resume: %v", err)
	}
	apiToken := random()
	if _, err = db.ExecContext(ctx, `INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,clock_timestamp()+interval '1 hour')`, tokenDigest(apiToken), uploadUser); err != nil {
		t.Fatal(err)
	}
	scanner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer scanner.Close()
	scannerDone := make(chan error, 1)
	go func() {
		conn, e := scanner.Accept()
		if e != nil {
			scannerDone <- e
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		var command [10]byte
		if _, e = io.ReadFull(conn, command[:]); e != nil || string(command[:]) != "zINSTREAM\x00" {
			scannerDone <- fmt.Errorf("scanner command: %v", e)
			return
		}
		for {
			var size [4]byte
			if _, e = io.ReadFull(conn, size[:]); e != nil {
				scannerDone <- e
				return
			}
			n := binary.BigEndian.Uint32(size[:])
			if n == 0 {
				break
			}
			if n > 32768 {
				scannerDone <- fmt.Errorf("scanner chunk too large")
				return
			}
			if _, e = io.CopyN(io.Discard, conn, int64(n)); e != nil {
				scannerDone <- e
				return
			}
		}
		_, e = io.WriteString(conn, "stream: OK\x00")
		scannerDone <- e
	}()
	t.Setenv("RESUME_LOCAL_DEVELOPMENT", "true")
	t.Setenv("RESUME_LOCAL_DIR", store.root)
	t.Setenv("RESUME_SCANNER_ADDRESS", scanner.Addr().String())
	t.Setenv("STATIC_DIR", "")
	localConfig, err := configuredResumeStorage()
	if err != nil {
		t.Fatal(err)
	}
	if err = ensureResumeStorageBinding(ctx, db, localConfig); err == nil {
		t.Fatal("unbound legacy local objects accepted")
	}
	// Explicit test-only reconciliation of this synthetic fixture.
	if _, err = db.ExecContext(ctx, `INSERT INTO resume_storage_bindings(storage_backend,location_hash) VALUES('local',$1)`, localConfig.locationHash); err != nil {
		t.Fatal(err)
	}
	apiRequest := httptest.NewRequest(http.MethodPut, "/api/account/resume", strings.NewReader(string(uploadData)))
	apiRequest.Header.Set("Authorization", "Bearer "+apiToken)
	apiResult := httptest.NewRecorder()
	routes().ServeHTTP(apiResult, apiRequest)
	if apiResult.Code != 200 {
		t.Fatalf("resume HTTP upload returned %d", apiResult.Code)
	}
	if err = <-scannerDone; err != nil {
		t.Fatal(err)
	}
	got, _, err = readOwnResume(ctx, db, store, "local", uploadUser)
	if err != nil || string(got) != string(uploadData) {
		t.Fatalf("HTTP upload not readable: %v", err)
	}
	invalidRequest := httptest.NewRequest(http.MethodPut, "/api/account/resume", strings.NewReader("not a resume"))
	invalidRequest.Header.Set("Authorization", "Bearer "+apiToken)
	invalidResponse := httptest.NewRecorder()
	routes().ServeHTTP(invalidResponse, invalidRequest)
	if invalidResponse.Code != 400 {
		t.Fatalf("invalid upload returned %d", invalidResponse.Code)
	}
	oversizeRequest := httptest.NewRequest(http.MethodPut, "/api/account/resume", strings.NewReader(strings.Repeat("x", maxResumeBytes+1)))
	oversizeRequest.Header.Set("Authorization", "Bearer "+apiToken)
	oversizeResponse := httptest.NewRecorder()
	routes().ServeHTTP(oversizeResponse, oversizeRequest)
	if oversizeResponse.Code != 413 {
		t.Fatalf("oversized resume returned %d", oversizeResponse.Code)
	}
	threatAddress, threatDone := syntheticResumeScanner(t, "stream: Synthetic-Detection FOUND\x00")
	t.Setenv("RESUME_SCANNER_ADDRESS", threatAddress)
	threatRequest := httptest.NewRequest(http.MethodPut, "/api/account/resume", strings.NewReader(string(uploadData)))
	threatRequest.Header.Set("Authorization", "Bearer "+apiToken)
	threatResponse := httptest.NewRecorder()
	routes().ServeHTTP(threatResponse, threatRequest)
	if threatResponse.Code != 400 {
		t.Fatalf("scanner detection returned %d", threatResponse.Code)
	}
	if err = <-threatDone; err != nil {
		t.Fatal(err)
	}
	got, _, err = readOwnResume(ctx, db, store, "local", uploadUser)
	if err != nil || string(got) != string(uploadData) {
		t.Fatalf("detected upload changed existing resume: %v", err)
	}
	unavailable, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	unavailableAddress := unavailable.Addr().String()
	unavailable.Close()
	t.Setenv("RESUME_SCANNER_ADDRESS", unavailableAddress)
	failedScanRequest := httptest.NewRequest(http.MethodPut, "/api/account/resume", strings.NewReader(string(uploadData)))
	failedScanRequest.Header.Set("Authorization", "Bearer "+apiToken)
	failedScanResponse := httptest.NewRecorder()
	routes().ServeHTTP(failedScanResponse, failedScanRequest)
	if failedScanResponse.Code != 503 {
		t.Fatalf("unavailable scanner returned %d", failedScanResponse.Code)
	}
	got, _, err = readOwnResume(ctx, db, store, "local", uploadUser)
	if err != nil || string(got) != string(uploadData) {
		t.Fatalf("scanner failure changed existing resume: %v", err)
	}
	linkRequest := httptest.NewRequest(http.MethodPost, "/api/account/resume/link", nil)
	linkRequest.Header.Set("Authorization", "Bearer "+apiToken)
	linkResponse := httptest.NewRecorder()
	routes().ServeHTTP(linkResponse, linkRequest)
	var linkBody struct {
		URL string `json:"url"`
	}
	if linkResponse.Code != 200 || json.Unmarshal(linkResponse.Body.Bytes(), &linkBody) != nil || !strings.HasPrefix(linkBody.URL, "/api/account/resume#download_token=") {
		t.Fatal("download link not issued")
	}
	unsignedRequest := httptest.NewRequest(http.MethodGet, "/api/account/resume", nil)
	unsignedRequest.Header.Set("Authorization", "Bearer "+apiToken)
	unsignedResponse := httptest.NewRecorder()
	routes().ServeHTTP(unsignedResponse, unsignedRequest)
	if unsignedResponse.Code != 403 {
		t.Fatalf("unsigned download returned %d", unsignedResponse.Code)
	}
	downloadToken := strings.TrimPrefix(linkBody.URL, "/api/account/resume#download_token=")
	downloadRequest := httptest.NewRequest(http.MethodGet, "/api/account/resume", nil)
	downloadRequest.Header.Set("Authorization", "Bearer "+apiToken)
	downloadRequest.Header.Set("X-Resume-Download-Token", downloadToken)
	downloadResponse := httptest.NewRecorder()
	routes().ServeHTTP(downloadResponse, downloadRequest)
	if downloadResponse.Code != 200 || downloadResponse.Body.String() != string(uploadData) || downloadResponse.Header().Get("Cache-Control") != "no-store" || downloadResponse.Header().Get("Content-Disposition") != `attachment; filename="resume.pdf"` {
		t.Fatal("owner download failed")
	}
	otherToken := random()
	if _, err = db.ExecContext(ctx, `INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')`, tokenDigest(otherToken), finalizeUser); err != nil {
		t.Fatal(err)
	}
	otherRequest := httptest.NewRequest(http.MethodGet, "/api/account/resume", nil)
	otherRequest.Header.Set("Authorization", "Bearer "+otherToken)
	otherRequest.Header.Set("X-Resume-Download-Token", downloadToken)
	otherResponse := httptest.NewRecorder()
	routes().ServeHTTP(otherResponse, otherRequest)
	if otherResponse.Code == 200 || strings.Contains(otherResponse.Body.String(), string(uploadData)) {
		t.Fatal("another account accessed owner resume")
	}
	replacementKey, err := store.Put(uploadData)
	if err != nil {
		t.Fatal(err)
	}
	replacementDigest := sha256.Sum256(uploadData)
	replacementTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = replaceResumeMetadata(ctx, replacementTx, uploadUser, "local", replacementKey, "application/pdf", fmt.Sprintf("%x", replacementDigest), int64(len(uploadData))); err != nil {
		replacementTx.Rollback()
		t.Fatal(err)
	}
	if err = replacementTx.Commit(); err != nil {
		t.Fatal(err)
	}
	staleResponse := httptest.NewRecorder()
	routes().ServeHTTP(staleResponse, downloadRequest.Clone(ctx))
	if staleResponse.Code != 403 {
		t.Fatalf("old download link after replacement returned %d", staleResponse.Code)
	}
	deleteResumeRequest := httptest.NewRequest(http.MethodDelete, "/api/account/resume", nil)
	deleteResumeRequest.Header.Set("Authorization", "Bearer "+apiToken)
	deleteResumeResponse := httptest.NewRecorder()
	routes().ServeHTTP(deleteResumeResponse, deleteResumeRequest)
	if deleteResumeResponse.Code != 200 {
		t.Fatalf("resume deletion returned %d", deleteResumeResponse.Code)
	}
	downloadAfterDelete := httptest.NewRecorder()
	routes().ServeHTTP(downloadAfterDelete, downloadRequest.Clone(ctx))
	if downloadAfterDelete.Code != 404 {
		t.Fatalf("deleted resume download returned %d", downloadAfterDelete.Code)
	}
}

func TestLoginWaitsForPasswordChange(t *testing.T) {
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
	schema := "rb_login_test_" + random()[:16]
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
	oldPassword := "Old-Test-Password-123!"
	newPassword := "New-Test-Password-456!"
	salt := "salt-for-test"
	var id int64
	if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES($1,$2,now()) RETURNING id", "account@example.invalid", salt+":"+hash(salt, oldPassword)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	change, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer change.Rollback()
	if _, err = change.ExecContext(ctx, "UPDATE users SET password=$1 WHERE id=$2", salt+":"+hash(salt, newPassword), id); err != nil {
		t.Fatal(err)
	}
	if _, err = change.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=$1", id); err != nil {
		t.Fatal(err)
	}
	result := make(chan int, 1)
	go func() {
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"email":"account@example.invalid","password":"Old-Test-Password-123!"}`))
		w := httptest.NewRecorder()
		routes().ServeHTTP(w, r)
		result <- w.Code
	}()
	bucket := authRateBucket(key, "login", "account@example.invalid")
	deadline := time.Now().Add(10 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		var n int
		if err = db.QueryRowContext(ctx, "SELECT count(*) FROM auth_rate_limits WHERE bucket=$1", bucket).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			found = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !found {
		_ = change.Rollback()
		select {
		case <-result:
		case <-time.After(5 * time.Second):
		}
		t.Fatal("login did not reach rate limiter")
	}
	if err = change.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case status := <-result:
		if status != 401 {
			t.Fatalf("old password produced status %d", status)
		}
	case <-ctx.Done():
		t.Fatal("login did not finish")
	}
	var sessions int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM sessions WHERE user_id=$1", id).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("old-password session issued: %v", err)
	}
}

// A revocation that passed middleware must recheck its session after waiting
// behind a password reset or another session operation.
func TestRevocationRechecksSessionAfterUserLock(t *testing.T) {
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
	schema := "rb_revoke_test_" + random()[:16]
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
	var id int64
	if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES('revoke@example.invalid','test',now()) RETURNING id").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,clock_timestamp()-interval '1 second'),($3,$2,clock_timestamp()+interval '1 hour')", tokenDigest("expired-token"), id, tokenDigest("still-valid-token")); err != nil {
		t.Fatal(err)
	}
	expiredRequest := httptest.NewRequest("POST", "/api/sessions/revoke-all", nil)
	expiredRequest.Header.Set("Authorization", "Bearer expired-token")
	expiredResponse := httptest.NewRecorder()
	revokeSession(expiredResponse, expiredRequest, id, "all")
	if expiredResponse.Code != 401 {
		t.Fatalf("expired session returned %d", expiredResponse.Code)
	}
	var remaining int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM sessions WHERE token=$1", tokenDigest("still-valid-token")).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("expired session revoked another session: %d, %v", remaining, err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')", tokenDigest("revoked-token"), id); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err = lockApplicationOwner(ctx, tx, id); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=$1", id); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		r := httptest.NewRequest("POST", "/api/sessions/revoke-all", nil)
		r.Header.Set("Authorization", "Bearer revoked-token")
		w := httptest.NewRecorder()
		revokeSession(w, r, id, "all")
		done <- w.Code
	}()
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code != 401 {
			t.Fatalf("revoked session returned %d", code)
		}
	case <-ctx.Done():
		t.Fatal("revocation did not finish")
	}
}
