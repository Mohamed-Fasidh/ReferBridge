package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	_ "github.com/lib/pq"
	"golang.org/x/crypto/pbkdf2"
	"log"
	"net/http"
	"net/mail"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var db *sql.DB

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}
func body(w http.ResponseWriter, r *http.Request) map[string]string {
	var m map[string]string
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&m) != nil {
		return nil
	}
	return m
}
func random() string {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}

func hash(s, p string) string {
	return hex.EncodeToString(pbkdf2.Key([]byte(p), []byte(s), 600000, 32, sha256.New))
}
func auth(w http.ResponseWriter, r *http.Request) {
	m := body(w, r)
	email := strings.ToLower(strings.TrimSpace(m["email"]))
	p := m["password"]
	remember := m["remember"] == "true"
	address, emailErr := mail.ParseAddress(email)
	if emailErr != nil || address.Address != email || len(email) > 254 || !validLoginPassword(p) {
		fail(w, 400, "Valid email and password required")
		return
	}
	// Use the same response for throttled, unknown, and incorrect credentials.
	allowed, rateErr := consumeAuthRate(r.Context(), db, "login", email, 20, 15*60)
	if rateErr != nil {
		fail(w, 503, "Sign-in temporarily unavailable")
		return
	}
	if !allowed {
		fail(w, 401, "Invalid credentials")
		return
	}
	allowed, rateErr = consumeAuthRate(r.Context(), db, "login-ip", clientNetworkSubject(r), 100, 15*60)
	if rateErr != nil {
		fail(w, 503, "Sign-in temporarily unavailable")
		return
	}
	if !allowed {
		fail(w, 401, "Invalid credentials")
		return
	}
	// Serialize credential checks and session issuance with password resets and suspension.
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Sign-in temporarily unavailable")
		return
	}
	defer tx.Rollback()
	var id int64
	var stored string
	var verified bool
	var suspended bool
	err = tx.QueryRowContext(r.Context(), "SELECT id,password,email_verified_at IS NOT NULL,suspended_at IS NOT NULL FROM users WHERE email=$1 FOR UPDATE", email).Scan(&id, &stored, &verified, &suspended)
	if err == sql.ErrNoRows {
		_ = hash("referbridge-invalid-login", p)
		fail(w, 401, "Invalid credentials")
		return
	}
	if err != nil {
		fail(w, 503, "Sign-in temporarily unavailable")
		return
	}
	parts := strings.Split(stored, ":")
	if len(parts) != 2 || subtle.ConstantTimeCompare([]byte(parts[1]), []byte(hash(parts[0], p))) != 1 || !verified || suspended {
		fail(w, 401, "Invalid credentials")
		return
	}
	var mfaEnabled bool
	if err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM user_mfa WHERE user_id=$1 AND enabled_at IS NOT NULL)", id).Scan(&mfaEnabled); err != nil {
		fail(w, 503, "Sign-in temporarily unavailable")
		return
	}
	if mfaEnabled {
		challenge := random()
		if _, err = tx.ExecContext(r.Context(), "INSERT INTO mfa_login_challenges(token_hash,user_id,remember,expires_at) VALUES($1,$2,$3,clock_timestamp()+interval '5 minutes')", tokenDigest(challenge), id, remember); err != nil || tx.Commit() != nil {
			fail(w, 503, "Sign-in temporarily unavailable")
			return
		}
		reply(w, 200, map[string]any{"mfa_required": true, "challenge": challenge})
		return
	}
	t := random()
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO sessions(token,user_id,expires,remember) VALUES($1,$2,clock_timestamp()+CASE WHEN $3 THEN interval '30 days' ELSE interval '24 hours' END,$3)", tokenDigest(t), id, remember); err != nil {
		fail(w, 503, "Sign-in temporarily unavailable")
		return
	}
	if err = recordSecurityEvent(r.Context(), tx, id, "password_login", r); err != nil {
		fail(w, 503, "Sign-in temporarily unavailable")
		return
	}
	if err = enqueueLoginAlert(r.Context(), tx, id); err != nil {
		fail(w, 503, "Sign-in temporarily unavailable")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 503, "Sign-in temporarily unavailable")
		return
	}
	reply(w, 200, map[string]any{"token": t, "user_id": id})
}
func protected(f func(http.ResponseWriter, *http.Request, int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var id int64
		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			fail(w, 401, "Sign in required")
			return
		}
		t := strings.TrimPrefix(header, "Bearer ")
		err := db.QueryRowContext(r.Context(), "SELECT s.user_id FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token=$1 AND s.expires>now() AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL AND u.deleted_at IS NULL", tokenDigest(t)).Scan(&id)
		if err == sql.ErrNoRows {
			fail(w, 401, "Sign in required")
			return
		}
		if err != nil {
			fail(w, 503, "Session verification temporarily unavailable")
			return
		}
		f(w, r, id)
	}
}
func rows(w http.ResponseWriter, q string, args ...any) {
	rs, e := db.Query(q, args...)
	if e != nil {
		fail(w, 500, "Query failed")
		return
	}
	defer rs.Close()
	cols, _ := rs.Columns()
	out := []map[string]any{}
	for rs.Next() {
		v := make([]any, len(cols))
		ptr := make([]any, len(cols))
		for i := range v {
			ptr[i] = &v[i]
		}
		if rs.Scan(ptr...) != nil {
			fail(w, 500, "Read failed")
			return
		}
		m := map[string]any{}
		for i, c := range cols {
			if b, ok := v[i].([]byte); ok {
				m[c] = string(b)
			} else {
				m[c] = v[i]
			}
		}
		out = append(out, m)
	}
	if rs.Err() != nil {
		fail(w, 500, "Read failed")
		return
	}
	reply(w, 200, out)
}
func change(w http.ResponseWriter, q string, args ...any) {
	res, e := db.Exec(q, args...)
	if e != nil {
		fail(w, 400, "Operation rejected (check values or duplicates)")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		fail(w, 404, "Record not found or not permitted")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func number(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
func valid(s string) bool   { return len(strings.TrimSpace(s)) > 0 && len(s) <= 4000 }
func routes() *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if db.PingContext(r.Context()) != nil {
			fail(w, 503, "Database unavailable")
			return
		}
		reply(w, 200, map[string]string{"status": "ok"})
	})
	m.HandleFunc("GET /api/live-updates", protected(liveUpdateStream))
	m.HandleFunc("GET /api/metrics", metrics)
	m.HandleFunc("GET /api/live-updates/capability", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		reply(w, 200, map[string]bool{"enabled": liveUpdates != nil})
	}))
	m.HandleFunc("POST /api/register", requestVerification)
	m.HandleFunc("POST /api/verification/resend", requestVerification)
	m.HandleFunc("POST /api/verification/confirm", verifyRegistration)
	m.HandleFunc("POST /api/login", auth)
	m.HandleFunc("POST /api/login/mfa", completeMFALogin)
	m.HandleFunc("POST /api/oauth/google/start", startGoogleOAuth)
	m.HandleFunc("GET /api/oauth/google/callback", googleCallback)
	m.HandleFunc("GET /api/oauth/google/complete", completeGoogleOAuth)
	m.HandleFunc("POST /api/oauth/google/link/start", protected(startGoogleLink))
	m.HandleFunc("GET /api/security-events", protected(listSecurityEvents))
	m.HandleFunc("POST /api/sessions/rotate", protected(rotateSession))
	m.HandleFunc("POST /api/admin/users/{id}/suspend", admin(suspendAccount))
	m.HandleFunc("POST /api/admin/users/{id}/restore", admin(restoreAccount))
	m.HandleFunc("GET /api/job-alerts/capability", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		reply(w, 200, map[string]bool{"enabled": os.Getenv("ENABLE_JOB_ALERT_SCANNER") == "true"})
	}))
	m.HandleFunc("POST /api/forgot-password", forgotPassword)
	m.HandleFunc("POST /api/reset-password", resetPassword)
	m.HandleFunc("POST /api/logout", protected(func(w http.ResponseWriter, r *http.Request, u int64) { revokeSession(w, r, u, "current") }))
	m.HandleFunc("POST /api/password/change", protected(changePassword))
	m.HandleFunc("DELETE /api/account", protected(deleteAccount))
	m.HandleFunc("GET /api/account/export", protected(exportAccountData))
	m.HandleFunc("PUT /api/account/resume", protected(uploadLocalResumeHTTP))
	m.HandleFunc("GET /api/account/resume/capability", protected(localResumeCapability))
	m.HandleFunc("GET /api/account/resume", protected(localResumeAccess))
	m.HandleFunc("POST /api/account/resume/link", protected(localResumeAccess))
	m.HandleFunc("DELETE /api/account/resume", protected(localResumeAccess))
	m.HandleFunc("GET /api/mfa", protected(mfaStatus))
	m.HandleFunc("POST /api/mfa/setup", protected(beginMFASetup))
	m.HandleFunc("POST /api/mfa/confirm", protected(confirmMFASetup))
	m.HandleFunc("POST /api/mfa/disable", protected(disableMFA))
	m.HandleFunc("GET /api/sessions", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		rows(w, "SELECT id,created_at,expires,(token=$2) AS current FROM sessions WHERE user_id=$1 AND expires>now() ORDER BY created_at DESC", u, tokenDigest(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")))
	}))
	m.HandleFunc("DELETE /api/sessions/{id}", protected(func(w http.ResponseWriter, r *http.Request, u int64) { revokeSession(w, r, u, "one") }))
	m.HandleFunc("POST /api/sessions/revoke-all", protected(func(w http.ResponseWriter, r *http.Request, u int64) { revokeSession(w, r, u, "all") }))

	m.HandleFunc("GET /api/jobs", func(w http.ResponseWriter, r *http.Request) {
		rows(w, "SELECT j.id,j.owner_id,j.title,j.company,j.location,j.description,EXISTS(SELECT 1 FROM job_verification_requests v WHERE v.job_id=j.id AND v.status='approved') AS verified FROM jobs j WHERE (j.expires_at IS NULL OR j.expires_at>now()) AND (j.title ILIKE $1 OR j.company ILIKE $1) AND j.location ILIKE $2 ORDER BY j.id DESC LIMIT 100", "%"+r.URL.Query().Get("q")+"%", "%"+r.URL.Query().Get("location")+"%")
	})
	m.HandleFunc("GET /api/my-jobs", protected(listMyJobs))
	m.HandleFunc("GET /api/my-jobs/{id}", protected(readMyJob))
	m.HandleFunc("POST /api/jobs", protected(createJob))
	m.HandleFunc("PATCH /api/jobs/{id}", protected(editJob))
	m.HandleFunc("PUT /api/jobs/{id}/expiration", protected(setJobExpiration))
	m.HandleFunc("GET /api/jobs/{id}/expiration-history", protected(jobExpirationHistory))
	jobDiscoveryRoutes(m)
	m.HandleFunc("GET /api/v1/jobs/recommendations", protected(recommendedJobs))
	savedSearchRoutes(m)
	savedJobRoutes(m)
	m.HandleFunc("DELETE /api/jobs/{id}", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		change(w, "DELETE FROM jobs WHERE id=$1 AND owner_id=$2", number(r.PathValue("id")), u)
	}))
	applicationRoutes(m)
	interviewRoutes(m)
	notificationRoutes(m)
	analyticsRoutes(m)
	m.HandleFunc("GET /api/referrals", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		rows(w, `SELECT r.id,r.status,r.message,r.title_snapshot AS title,r.company_snapshot AS company,r.job_id,(r.owner_id=$1) AS incoming FROM referrals r
   WHERE (r.user_id=$1 OR r.owner_id=$1) AND NOT EXISTS (SELECT 1 FROM user_blocks b WHERE (b.blocker_id=r.user_id AND b.blocked_id=r.owner_id) OR (b.blocker_id=r.owner_id AND b.blocked_id=r.user_id)) ORDER BY r.id DESC`, u)
	}))
	m.HandleFunc("POST /api/referrals", protected(createReferral))
	m.HandleFunc("PATCH /api/referrals/{id}", protected(decideReferral))
	m.HandleFunc("POST /api/referrals/{id}/withdraw", protected(withdrawReferral))
	m.HandleFunc("GET /api/referrals/{id}/history", protected(referralHistory))

	professional(m)
	return m
}
func main() {
	var e error
	db, e = sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	// API and worker both validate the same migration ledger before serving work.
	// The advisory lock inside applyMigrations serializes concurrent startup.
	if os.Getenv("ROLE") == "email-worker" {
		if _, e = queueKey(); e != nil {
			log.Fatal("Invalid email queue key")
		}
	}
	// A clean database may need the entire migration chain; keep startup bounded
	// while allowing slower disks and concurrent instance initialization.
	migrationCtx, cancelMigration := context.WithTimeout(context.Background(), 3*time.Minute)
	e = applyMigrations(migrationCtx, db)
	cancelMigration()
	if e != nil {
		log.Fatal(e)
	}
	if os.Getenv("ROLE") == "email-worker" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		runEmailWorker(ctx)
		return
	}
	if os.Getenv("ROLE") == "resume-cleanup" {
		store, err := configuredResumeStorage()
		if err != nil {
			log.Fatal("Résumé cleanup is not configured")
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err = ensureResumeStorageBinding(ctx, db, store); err != nil {
			log.Fatal("Résumé storage location requires reconciliation")
		}
		runResumeCleanup(ctx, db, store.backend, store.store, time.Minute, func(error) { log.Print("Résumé cleanup failed; will retry") })
		return
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	portNumber, portErr := strconv.Atoi(port)
	if portErr != nil || portNumber < 1 || portNumber > 65535 {
		log.Fatal("Invalid PORT")
	}
	s := &http.Server{Addr: ":" + port, Handler: applicationHandler(routes(), os.Getenv("STATIC_DIR")), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if os.Getenv("ENABLE_REALTIME") == "true" {
		listener, err := startLiveUpdates(ctx, os.Getenv("DATABASE_URL"))
		if err != nil {
			log.Print("Live update listener unavailable; clients may use polling")
		} else {
			defer listener.Close()
		}
	}
	var workerDone chan struct{}
	if os.Getenv("INLINE_EMAIL_WORKER") == "true" {
		if _, e = queueKey(); e != nil {
			log.Fatal("Invalid email queue key")
		}
		workerDone = make(chan struct{})
		go func() { defer close(workerDone); runEmailWorker(ctx) }()
	}
	e = serveUntilShutdown(ctx, s, 20*time.Second)
	stop()
	if workerDone != nil {
		select {
		case <-workerDone:
		case <-time.After(15 * time.Second):
			log.Print("Email worker shutdown timed out")
		}
	}
	if e != nil {
		log.Print("HTTP server stopped with an error: ", e)
		os.Exit(1)
	}
}

// Stop accepting requests and allow in-flight handlers a bounded time to finish.
func serveUntilShutdown(ctx context.Context, server *http.Server, timeout time.Duration) error {
	stopped := make(chan error, 1)
	go func() { stopped <- server.ListenAndServe() }()
	select {
	case err := <-stopped:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		err := server.Shutdown(shutdownCtx)
		if err != nil {
			_ = server.Close()
			<-stopped
			return err
		}
		err = <-stopped
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
