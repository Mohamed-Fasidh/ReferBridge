package main

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func configuredLocalResumeStore() (*localResumeStore, error) {
	if os.Getenv("RESUME_LOCAL_DEVELOPMENT") != "true" {
		return nil, errors.New("disabled")
	}
	store, err := newLocalResumeStore(os.Getenv("RESUME_LOCAL_DIR"))
	if err != nil {
		return nil, err
	}
	if staticDir := os.Getenv("STATIC_DIR"); staticDir != "" {
		staticPath, e1 := filepath.EvalSymlinks(staticDir)
		privatePath, e2 := filepath.EvalSymlinks(store.root)
		rel, e3 := filepath.Rel(staticPath, privatePath)
		if e1 != nil || e2 != nil || e3 != nil || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
			return nil, errors.New("unsafe storage location")
		}
	}
	return store, nil
}

func localResumeCapability(w http.ResponseWriter, r *http.Request, userID int64) {
	store, err := configuredResumeStorage()
	host, port, addrErr := net.SplitHostPort(os.Getenv("RESUME_SCANNER_ADDRESS"))
	ip := net.ParseIP(host)
	p, portErr := strconv.Atoi(port)
	enabled := err == nil && addrErr == nil && ip != nil && ip.IsLoopback() && portErr == nil && p > 0 && p <= 65535
	if enabled {
		enabled = ensureResumeStorageBinding(r.Context(), db, store) == nil
	}
	reply(w, 200, map[string]bool{"enabled": enabled})
}

// Allow the scanner and remote storage their bounded operation time while
// retaining a deadline for a slow client or stalled database.
func resumeRequestDeadline(w http.ResponseWriter, r *http.Request) (*http.Request, context.CancelFunc, error) {
	deadline := time.Now().Add(55 * time.Second)
	if err := http.NewResponseController(w).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return r, func() {}, err
	}
	ctx, cancel := context.WithDeadline(r.Context(), deadline)
	return r.WithContext(ctx), cancel, nil
}

// Experimental entry point. Real private storage, scanner operation and
// cleanup deployment must be verified before enabling a public workflow.
func uploadLocalResumeHTTP(w http.ResponseWriter, r *http.Request, userID int64) {
	uploadResumeWithStorage(w, r, userID, configuredResumeStorage)
}

func uploadResumeWithStorage(w http.ResponseWriter, r *http.Request, userID int64, configure func() (configuredResume, error)) {
	r, cancel, deadlineErr := resumeRequestDeadline(w, r)
	defer cancel()
	if deadlineErr != nil {
		fail(w, 503, "Résumé uploads are unavailable")
		return
	}
	host, port, err := net.SplitHostPort(os.Getenv("RESUME_SCANNER_ADDRESS"))
	ip := net.ParseIP(host)
	if err != nil || ip == nil || !ip.IsLoopback() {
		fail(w, 503, "Résumé uploads are unavailable")
		return
	}
	p, e := strconv.Atoi(port)
	if e != nil || p < 1 || p > 65535 {
		fail(w, 503, "Résumé uploads are unavailable")
		return
	}
	store, err := configure()
	if err != nil {
		fail(w, 503, "Résumé uploads are unavailable")
		return
	}
	if err = ensureResumeStorageBinding(r.Context(), db, store); err != nil {
		fail(w, 503, "Résumé uploads are unavailable")
		return
	}
	allowed, err := consumeAuthRate(r.Context(), db, "resume-upload", strconv.FormatInt(userID, 10), 10, 3600)
	if err != nil {
		fail(w, 503, "Résumé uploads are unavailable")
		return
	}
	if !allowed {
		fail(w, 429, "Too many upload attempts. Try again later.")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxResumeBytes))
	if err != nil {
		fail(w, 413, "Résumé exceeds the 5 MiB limit")
		return
	}
	if _, err = validateResume(data); err != nil {
		fail(w, 400, "Upload a valid PDF or DOCX file up to 5 MiB")
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	err = uploadReservedResume(r.Context(), db, store.backend, store.write, func(ctx context.Context, data []byte) error {
		return scanResumeClamAV(ctx, net.JoinHostPort(host, port), data)
	}, userID, token, data)
	if errors.Is(err, errResumeRejected) {
		fail(w, 400, "The résumé could not be accepted")
		return
	}
	if err != nil {
		fail(w, 503, "Résumé upload could not be completed")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}

func localResumeAccess(w http.ResponseWriter, r *http.Request, userID int64) {
	resumeAccessWithStorage(w, r, userID, configuredResumeStorage)
}

func resumeAccessWithStorage(w http.ResponseWriter, r *http.Request, userID int64, configure func() (configuredResume, error)) {
	r, cancel, deadlineErr := resumeRequestDeadline(w, r)
	defer cancel()
	if deadlineErr != nil {
		fail(w, 503, "Résumé access unavailable")
		return
	}
	store, err := configure()
	if err != nil {
		fail(w, 503, "Résumé access unavailable")
		return
	}
	if err = ensureResumeStorageBinding(r.Context(), db, store); err != nil {
		fail(w, 503, "Résumé access unavailable")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Résumé access unavailable")
		return
	}
	defer tx.Rollback()
	var id int64
	if err = tx.QueryRowContext(r.Context(), `SELECT id FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FOR UPDATE`, userID).Scan(&id); err == sql.ErrNoRows {
		fail(w, 401, "Sign in required")
		return
	}
	if err != nil {
		fail(w, 503, "Résumé access unavailable")
		return
	}
	var active bool
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if err = tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM sessions WHERE user_id=$1 AND token=$2 AND expires>clock_timestamp())`, userID, tokenDigest(token)).Scan(&active); err != nil {
		fail(w, 503, "Résumé access unavailable")
		return
	}
	if !active {
		fail(w, 401, "Sign in required")
		return
	}
	if r.Method == http.MethodDelete {
		if err = removeResumeMetadata(r.Context(), tx, userID); err != nil {
			fail(w, 503, "Résumé deletion unavailable")
			return
		}
		if err = tx.Commit(); err != nil {
			fail(w, 503, "Résumé deletion unavailable")
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
		return
	}
	var objectKey string
	err = tx.QueryRowContext(r.Context(), `SELECT object_key FROM user_resumes WHERE user_id=$1 AND storage_backend=$2`, userID, store.backend).Scan(&objectKey)
	if err == sql.ErrNoRows {
		fail(w, 404, "No résumé found")
		return
	}
	if err != nil {
		fail(w, 503, "Résumé access unavailable")
		return
	}
	secret, err := queueKey()
	if err != nil {
		fail(w, 503, "Résumé access unavailable")
		return
	}
	if r.Method == http.MethodPost {
		downloadToken, e := issueResumeDownloadToken(secret, userID, objectKey, time.Now())
		if e != nil {
			fail(w, 503, "Résumé access unavailable")
			return
		}
		if err = tx.Commit(); err != nil {
			fail(w, 503, "Résumé access unavailable")
			return
		}
		// Fragments are not transmitted as part of HTTP request URLs. The client
		// sends the token in a dedicated header together with its bearer session.
		reply(w, 200, map[string]string{"url": "/api/account/resume#download_token=" + downloadToken})
		return
	}
	if !verifyResumeDownloadToken(secret, r.Header.Get("X-Resume-Download-Token"), userID, objectKey, time.Now()) {
		fail(w, 403, "Résumé download link is invalid or expired")
		return
	}
	data, media, err := readOwnResume(r.Context(), tx, store.store, store.backend, userID)
	if err == sql.ErrNoRows {
		fail(w, 404, "No résumé found")
		return
	}
	if err != nil {
		fail(w, 503, "Résumé access unavailable")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 503, "Résumé access unavailable")
		return
	}
	ext := ".pdf"
	if media != "application/pdf" {
		ext = ".docx"
	}
	w.Header().Set("Content-Type", media)
	w.Header().Set("Content-Disposition", `attachment; filename="resume`+ext+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}
