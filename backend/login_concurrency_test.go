package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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
	bad := httptest.NewRecorder()
	badRequest := httptest.NewRequest("DELETE", "/api/account", strings.NewReader(`{"password":"wrong-password","confirmation":"DELETE"}`))
	badRequest.Header.Set("Authorization", "Bearer "+token)
	routes().ServeHTTP(bad, badRequest)
	if bad.Code != 400 {
		t.Fatalf("wrong deletion password returned %d", bad.Code)
	}
	deleted := httptest.NewRecorder()
	deleteRequest := httptest.NewRequest("DELETE", "/api/account", strings.NewReader(`{"password":"Delete-account-123!","confirmation":"DELETE"}`))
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
