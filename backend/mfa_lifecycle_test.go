package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMFADisableAndSetupRemoveOldRecoveryData(t *testing.T) {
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
	schema := "rb_mfa_lifecycle_" + random()[:16]
	if _, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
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
	previous := db
	db = database
	defer func() { db = previous }()
	t.Setenv("EMAIL_QUEUE_KEY", base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901")))
	t.Setenv("ENABLE_TOTP_MFA", "true")
	key, err := queueKey()
	if err != nil {
		t.Fatal(err)
	}
	secret, err := seal(key, "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	password, salt := "Synthetic-pass-123!", "synthetic-salt"
	var id int64
	if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES($1,$2,now()) RETURNING id", "mfa-lifecycle@example.invalid", salt+":"+hash(salt, password)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	token := random()
	if _, err = db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')", tokenDigest(token), id); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO user_mfa(user_id,encrypted_secret,enabled_at) VALUES($1,$2,now())", id, secret); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"OLD-USED-TO-DISABLE", "OLD-UNUSED"} {
		if _, err = db.ExecContext(ctx, "INSERT INTO mfa_recovery_codes(user_id,code_hash) VALUES($1,$2)", id, recoveryHash(code)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO mfa_login_challenges(token_hash,user_id,expires_at) VALUES('old-challenge',$1,now()+interval '1 hour')", id); err != nil {
		t.Fatal(err)
	}
	call := func(path, payload string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("POST", path, strings.NewReader(payload))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		routes().ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s returned %d, want %d", path, w.Code, want)
		}
		return w
	}
	call("/api/mfa/disable", `{"password":"Synthetic-pass-123!","code":"wrong"}`, 400)
	var n int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM mfa_recovery_codes WHERE user_id=$1", id).Scan(&n); err != nil || n != 2 {
		t.Fatalf("failed disable changed recovery codes: %d, %v", n, err)
	}
	call("/api/mfa/disable", `{"password":"Synthetic-pass-123!","code":"OLD-USED-TO-DISABLE"}`, 200)
	for _, table := range []string{"user_mfa", "mfa_recovery_codes", "mfa_login_challenges"} {
		if err = db.QueryRowContext(ctx, "SELECT count(*) FROM "+table+" WHERE user_id=$1", id).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s retained rows: %d, %v", table, n, err)
		}
	}
	setup := call("/api/mfa/setup", `{}`, 200)
	var result struct {
		Secret string `json:"secret"`
	}
	if err = json.Unmarshal(setup.Body.Bytes(), &result); err != nil || result.Secret == "" {
		t.Fatalf("setup response invalid: %v", err)
	}
	// Simulate stale records left by the previous application version.
	if _, err = db.ExecContext(ctx, "INSERT INTO mfa_recovery_codes(user_id,code_hash) VALUES($1,$2)", id, recoveryHash("OLD-UNUSED")); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO mfa_login_challenges(token_hash,user_id,expires_at) VALUES('stale-challenge',$1,now()+interval '1 hour')", id); err != nil {
		t.Fatal(err)
	}
	code, ok := totpValue(result.Secret, time.Now().Unix()/30)
	if !ok {
		t.Fatal("failed to create test TOTP")
	}
	call("/api/mfa/confirm", fmt.Sprintf(`{"code":%q}`, code), 200)
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM mfa_recovery_codes WHERE user_id=$1 AND code_hash=$2", id, recoveryHash("OLD-UNUSED")).Scan(&n); err != nil || n != 0 {
		t.Fatalf("old recovery code survived setup: %d, %v", n, err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM mfa_recovery_codes WHERE user_id=$1", id).Scan(&n); err != nil || n != 10 {
		t.Fatalf("expected new recovery codes: %d, %v", n, err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM mfa_login_challenges WHERE user_id=$1", id).Scan(&n); err != nil || n != 0 {
		t.Fatalf("old challenges survived setup: %d, %v", n, err)
	}
	// A challenge cancelled while completion waits for the account must never
	// issue a session or consume a newly configured factor.
	challenge := random()
	if _, err = db.ExecContext(ctx, "INSERT INTO mfa_login_challenges(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '1 hour')", tokenDigest(challenge), id); err != nil {
		t.Fatal(err)
	}
	lock, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err = lock.ExecContext(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", id); err != nil {
		t.Fatal(err)
	}
	response := make(chan int, 1)
	go func() {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/login/mfa", strings.NewReader(fmt.Sprintf(`{"challenge":%q,"code":%q}`, challenge, code)))
		completeMFALogin(w, r)
		response <- w.Code
	}()
	waiting := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE 'SELECT email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FROM users WHERE id=%')`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case status := <-response:
			t.Fatalf("challenge finished before account unlock: %d", status)
		default:
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("challenge did not reach the account lock")
	}
	if _, err = lock.ExecContext(ctx, "DELETE FROM mfa_login_challenges WHERE token_hash=$1", tokenDigest(challenge)); err != nil {
		t.Fatal(err)
	}
	if err = lock.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case status := <-response:
		if status != 401 {
			t.Fatalf("cancelled challenge returned %d", status)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("challenge did not complete")
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM sessions WHERE user_id=$1", id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("cancelled challenge changed sessions: %d, %v", n, err)
	}
	// Simulate a request admitted before another transaction revokes its session.
	for _, tc := range []struct {
		name    string
		handler func(http.ResponseWriter, *http.Request, int64)
		payload string
	}{
		{"setup", beginMFASetup, `{}`},
		{"confirm", confirmMFASetup, `{"code":"123456"}`},
		{"disable", disableMFA, `{"password":"Synthetic-pass-123!","code":"invalid"}`},
	} {
		t.Run(tc.name+"_revoked", func(t *testing.T) {
			stale := random()
			if _, err := db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')", tokenDigest(stale), id); err != nil {
				t.Fatal(err)
			}
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err = tx.ExecContext(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", id); err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest("POST", "/api/mfa/"+tc.name, strings.NewReader(tc.payload))
			request.Header.Set("Authorization", "Bearer "+stale)
			result := make(chan int, 1)
			go func() { w := httptest.NewRecorder(); tc.handler(w, request, id); result <- w.Code }()
			select {
			case status := <-result:
				t.Fatalf("request completed before account unlock: %d", status)
			case <-time.After(250 * time.Millisecond):
			}
			if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE token=$1", tokenDigest(stale)); err != nil {
				t.Fatal(err)
			}
			if err = tx.Commit(); err != nil {
				t.Fatal(err)
			}
			select {
			case status := <-result:
				if status != 401 {
					t.Fatalf("revoked session returned %d", status)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("request did not complete")
			}
		})
	}
	for i := 0; i < 11; i++ {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/mfa/confirm", nil)
		allowed := allowMFASettingsAttempt(w, r, id, "mfa-test-throttle")
		if i < 10 && !allowed {
			t.Fatalf("attempt %d unexpectedly blocked", i+1)
		}
		if i == 10 && (allowed || w.Code != 429) {
			t.Fatalf("rate limit not enforced: %d", w.Code)
		}
	}
	var limitedUser int64
	if err = db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES('mfa-limit@example.invalid','synthetic',now()) RETURNING id").Scan(&limitedUser); err != nil {
		t.Fatal(err)
	}
	limitedToken := random()
	if _, err = db.ExecContext(ctx, "INSERT INTO sessions(token,user_id,expires) VALUES($1,$2,now()+interval '1 hour')", tokenDigest(limitedToken), limitedUser); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 11; i++ {
		r := httptest.NewRequest("POST", "/api/mfa/confirm", strings.NewReader(`{"code":"000000"}`))
		r.Header.Set("Authorization", "Bearer "+limitedToken)
		w := httptest.NewRecorder()
		routes().ServeHTTP(w, r)
		want := 400
		if i == 10 {
			want = 429
		}
		if w.Code != want {
			t.Fatalf("confirmation attempt %d returned %d, want %d", i+1, w.Code, want)
		}
	}
}
