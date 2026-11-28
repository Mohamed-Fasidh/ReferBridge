package main

import (
	"context"
	"database/sql"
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

func TestGoogleOAuthCompletionRejectsInactiveAndMFA(t *testing.T) {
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
	for _, tc := range []struct {
		name                    string
		suspended, deleted, mfa bool
		want                    int
	}{
		{"suspended", true, false, false, http.StatusUnauthorized},
		{"deleted", false, true, false, http.StatusUnauthorized},
		{"mfa", false, false, true, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var id int64
			err := db.QueryRowContext(ctx, "INSERT INTO users(email,password,email_verified_at,suspended_at,deleted_at) VALUES($1,'test',now(),CASE WHEN $2 THEN now() ELSE NULL END,CASE WHEN $3 THEN now() ELSE NULL END) RETURNING id", tc.name+"@example.invalid", tc.suspended, tc.deleted).Scan(&id)
			if err != nil {
				t.Fatal(err)
			}
			if tc.mfa {
				if _, err = db.ExecContext(ctx, "INSERT INTO user_mfa(user_id,encrypted_secret,enabled_at) VALUES($1,'x',now())", id); err != nil {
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
		})
	}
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
