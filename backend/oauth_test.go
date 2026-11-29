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

func TestGoogleOAuthRequiresCompleteHTTPSConfiguration(t *testing.T) {
	t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "")
	t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "")
	t.Setenv("GOOGLE_OAUTH_REDIRECT_URL", "")
	if _, ok := configuredGoogleOAuth(); ok {
		t.Fatal("Google OAuth enabled without configuration")
	}

	t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "test-client")
	t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "test-secret")
	t.Setenv("GOOGLE_OAUTH_REDIRECT_URL", "http://localhost/callback")
	if _, ok := configuredGoogleOAuth(); ok {
		t.Fatal("Google OAuth accepted an insecure callback")
	}

	t.Setenv("GOOGLE_OAUTH_REDIRECT_URL", "https://example.test/oauth/google/callback")
	c, ok := configuredGoogleOAuth()
	if !ok || c.clientID != "test-client" || c.redirect != "https://example.test/oauth/google/callback" {
		t.Fatal("Google OAuth rejected a complete HTTPS configuration")
	}
}

func TestGoogleOAuthCompletionAccountStateAndMFA(t *testing.T) {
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
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	schema := "rb_oauth_test_" + random()[:16]
	if _, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	isolation, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer isolation.Close()
	if err = applyMigrations(ctx, isolation); err != nil {
		t.Fatal(err)
	}
	previous := db
	db = isolation
	defer func() { db = previous }()
	t.Setenv("EMAIL_QUEUE_KEY", base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901")))
	const secret = "JBSWY3DPEHPK3PXP"
	key, err := queueKey()
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := seal(key, secret)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                    string
		suspended, deleted, mfa bool
		want                    int
	}{
		{"suspended", true, false, false, http.StatusUnauthorized},
		{"deleted", false, true, false, http.StatusUnauthorized},
		{"mfa", false, false, true, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var id int64
			err := db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at,suspended_at,deleted_at) VALUES($1,'test',now(),CASE WHEN $2 THEN now() ELSE NULL END,CASE WHEN $3 THEN now() ELSE NULL END) RETURNING id", tc.name+"@example.invalid", tc.suspended, tc.deleted).Scan(&id)
			if err != nil {
				t.Fatal(err)
			}
			if tc.mfa {
				if _, err = db.ExecContext(ctx, "INSERT INTO user_mfa(user_id,encrypted_secret,enabled_at) VALUES($1,$2,now())", id, encrypted); err != nil {
					t.Fatal(err)
				}
			}
			state := random()
			_, err = db.ExecContext(ctx, "INSERT INTO oauth_authorizations(state_hash,encrypted_verifier,encrypted_nonce,nonce_hash,result_user_id,used_at,expires_at) VALUES($1,'x','x','x',$2,now(),now()+interval '5 minutes')", tokenDigest(state), id)
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			completeGoogleOAuth(w, httptest.NewRequest(http.MethodGet, "/api/oauth/google/complete?state="+state, nil))
			if w.Code != tc.want {
				t.Fatalf("got %d, want %d", w.Code, tc.want)
			}
			var count int
			if err = db.QueryRowContext(ctx, "SELECT count(*) FROM sessions WHERE user_id=$1", id).Scan(&count); err != nil || count != 0 {
				t.Fatalf("unexpected session count %d: %v", count, err)
			}
			if tc.mfa {
				var result struct {
					MFARequired bool   `json:"mfa_required"`
					Challenge   string `json:"challenge"`
				}
				if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil || !result.MFARequired || len(result.Challenge) != 64 {
					t.Fatalf("missing MFA challenge: %v", err)
				}
				replay := httptest.NewRecorder()
				completeGoogleOAuth(replay, httptest.NewRequest(http.MethodGet, "/api/oauth/google/complete?state="+state, nil))
				if replay.Code != http.StatusBadRequest {
					t.Fatalf("OAuth completion replay returned %d", replay.Code)
				}
				wrong := httptest.NewRecorder()
				completeMFALogin(wrong, httptest.NewRequest(http.MethodPost, "/api/login/mfa", strings.NewReader(fmt.Sprintf(`{"challenge":%q,"code":"invalid"}`, result.Challenge))))
				if wrong.Code != http.StatusUnauthorized {
					t.Fatalf("wrong MFA code returned %d", wrong.Code)
				}
				if err = db.QueryRowContext(ctx, "SELECT count(*) FROM sessions WHERE user_id=$1", id).Scan(&count); err != nil || count != 0 {
					t.Fatalf("session issued before valid MFA: %d, %v", count, err)
				}
				code, ok := totpValue(secret, time.Now().Unix()/30)
				if !ok {
					t.Fatal("cannot generate synthetic code")
				}
				payload := fmt.Sprintf(`{"challenge":%q,"code":%q}`, result.Challenge, code)
				if _, err = db.ExecContext(ctx, "UPDATE users SET suspended_at=now() WHERE id=$1", id); err != nil {
					t.Fatal(err)
				}
				suspended := httptest.NewRecorder()
				completeMFALogin(suspended, httptest.NewRequest(http.MethodPost, "/api/login/mfa", strings.NewReader(payload)))
				if suspended.Code != http.StatusUnauthorized {
					t.Fatalf("suspended MFA returned %d", suspended.Code)
				}
				if _, err = db.ExecContext(ctx, "UPDATE users SET suspended_at=NULL WHERE id=$1", id); err != nil {
					t.Fatal(err)
				}
				valid := httptest.NewRecorder()
				completeMFALogin(valid, httptest.NewRequest(http.MethodPost, "/api/login/mfa", strings.NewReader(payload)))
				if valid.Code != http.StatusOK {
					t.Fatalf("valid MFA code returned %d", valid.Code)
				}
				reused := httptest.NewRecorder()
				completeMFALogin(reused, httptest.NewRequest(http.MethodPost, "/api/login/mfa", strings.NewReader(payload)))
				if reused.Code != http.StatusUnauthorized {
					t.Fatalf("MFA challenge replay returned %d", reused.Code)
				}
			}
		})
	}
	t.Run("authorization revoked while waiting for account", func(t *testing.T) {
		var id int64
		if err := db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at) VALUES($1,'test',now()) RETURNING id", "oauth-race@example.invalid").Scan(&id); err != nil {
			t.Fatal(err)
		}
		state := random()
		if _, err := db.ExecContext(ctx, "INSERT INTO oauth_authorizations(state_hash,encrypted_verifier,encrypted_nonce,nonce_hash,result_user_id,used_at,expires_at) VALUES($1,'x','x','x',$2,now(),now()+interval '5 minutes')", tokenDigest(state), id); err != nil {
			t.Fatal(err)
		}
		lock, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Rollback()
		if _, err := lock.ExecContext(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", id); err != nil {
			t.Fatal(err)
		}
		done := make(chan int, 1)
		go func() {
			w := httptest.NewRecorder()
			completeGoogleOAuth(w, httptest.NewRequest(http.MethodGet, "/api/oauth/google/complete?state="+state, nil))
			done <- w.Code
		}()
		deadline := time.Now().Add(5 * time.Second)
		waiting := false
		for time.Now().Before(deadline) {
			if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE 'SELECT email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL,%')`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			select {
			case code := <-done:
				t.Fatalf("completion returned %d before account lock released", code)
			default:
			}
			time.Sleep(25 * time.Millisecond)
		}
		if !waiting {
			t.Fatal("completion did not reach the account lock")
		}
		if _, err := lock.ExecContext(ctx, "DELETE FROM oauth_authorizations WHERE state_hash=$1", tokenDigest(state)); err != nil {
			t.Fatal(err)
		}
		if err := lock.Commit(); err != nil {
			t.Fatal(err)
		}
		select {
		case code := <-done:
			if code != http.StatusBadRequest {
				t.Fatalf("revoked authorization returned %d", code)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		var count int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sessions WHERE user_id=$1", id).Scan(&count); err != nil || count != 0 {
			t.Fatalf("unexpected session count %d: %v", count, err)
		}
	})
	t.Run("database error differs from expired authorization", func(t *testing.T) {
		t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "synthetic-client")
		t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "synthetic-secret")
		t.Setenv("GOOGLE_OAUTH_REDIRECT_URL", "https://example.invalid/api/oauth/google/callback")
		state := random()
		for _, tc := range []struct {
			name    string
			handler http.HandlerFunc
			path    string
		}{
			{"callback", googleCallback, "/api/oauth/google/callback?code=synthetic&state="},
			{"completion", completeGoogleOAuth, "/api/oauth/google/complete?state="},
		} {
			w := httptest.NewRecorder()
			tc.handler(w, httptest.NewRequest(http.MethodGet, tc.path+state, nil))
			if w.Code != http.StatusBadRequest {
				t.Fatalf("%s missing state: got %d", tc.name, w.Code)
			}
		}
		emptySchema := "rb_oauth_empty_" + random()[:16]
		if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+emptySchema); err != nil {
			t.Fatal(err)
		}
		emptyURL := *u
		emptyQuery := emptyURL.Query()
		emptyQuery.Set("search_path", emptySchema)
		emptyURL.RawQuery = emptyQuery.Encode()
		empty, err := sql.Open("postgres", emptyURL.String())
		if err != nil {
			t.Fatal(err)
		}
		defer empty.Close()
		original := db
		db = empty
		defer func() { db = original }()
		for _, tc := range []struct {
			name    string
			handler http.HandlerFunc
			path    string
		}{
			{"callback", googleCallback, "/api/oauth/google/callback?code=synthetic&state="},
			{"completion", completeGoogleOAuth, "/api/oauth/google/complete?state="},
		} {
			w := httptest.NewRecorder()
			tc.handler(w, httptest.NewRequest(http.MethodGet, tc.path+state, nil))
			if w.Code != http.StatusServiceUnavailable {
				t.Fatalf("%s database error: got %d", tc.name, w.Code)
			}
		}
	})
}

func TestGoogleOAuthDisabledEndpointAndPKCE(t *testing.T) {
	t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "")
	t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "")
	t.Setenv("GOOGLE_OAUTH_REDIRECT_URL", "")
	w := httptest.NewRecorder()
	startGoogleOAuth(w, httptest.NewRequest(http.MethodGet, "/api/oauth/google/start", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled Google OAuth returned %d, want %d", w.Code, http.StatusServiceUnavailable)
	}
	if got, want := pkceChallenge("test-verifier"), "JBbiqONGWPaAmwXk_8bT6UnlPfrn65D32eZlJS-zGG0"; got != want {
		t.Fatalf("PKCE challenge = %q, want %q", got, want)
	}
}
