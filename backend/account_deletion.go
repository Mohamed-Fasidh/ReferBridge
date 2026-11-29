package main

import (
	"crypto/subtle"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

// deleteAccount removes credentials and selected personal data while retaining
// records required by the service's current operational and audit workflows.
func deleteAccount(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	password := b["password"]
	_, hasCode := b["mfa_code"]
	if (len(b) != 2 && !(len(b) == 3 && hasCode)) || len(b["mfa_code"]) > 128 || b["confirmation"] != "DELETE" || !validLoginPassword(password) {
		fail(w, 400, "Enter your password and type DELETE to confirm account deletion")
		return
	}
	allowed, err := consumeAuthRate(r.Context(), db, "account-delete", strconv.FormatInt(u, 10), 5, 900)
	if err != nil {
		fail(w, 503, "Account deletion temporarily unavailable")
		return
	}
	if !allowed {
		fail(w, 429, "Too many attempts; try again later")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Account deletion temporarily unavailable")
		return
	}
	defer tx.Rollback()
	var stored, email string
	err = tx.QueryRowContext(r.Context(), "SELECT password,email FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FOR UPDATE", u).Scan(&stored, &email)
	if err == sql.ErrNoRows {
		fail(w, 401, "Sign in required")
		return
	}
	if err != nil {
		fail(w, 503, "Account deletion temporarily unavailable")
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	var active bool
	err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM sessions WHERE token=$1 AND user_id=$2 AND expires>clock_timestamp())", tokenDigest(token), u).Scan(&active)
	if err != nil {
		fail(w, 503, "Account deletion temporarily unavailable")
		return
	}
	if !active {
		fail(w, 401, "Sign in required")
		return
	}
	parts := strings.Split(stored, ":")
	if len(parts) != 2 || subtle.ConstantTimeCompare([]byte(parts[1]), []byte(hash(parts[0], password))) != 1 {
		fail(w, 400, "Password is incorrect")
		return
	}
	// Lock an existing MFA row, including pending setup, before deciding whether
	// the second factor is required. The account lock serializes new setup.
	var mfaEnabled bool
	err = tx.QueryRowContext(r.Context(), "SELECT enabled_at IS NOT NULL FROM user_mfa WHERE user_id=$1 FOR UPDATE", u).Scan(&mfaEnabled)
	if err != nil && err != sql.ErrNoRows {
		fail(w, 503, "Account deletion temporarily unavailable")
		return
	}
	if mfaEnabled {
		ok, err := consumeMFACode(r.Context(), tx, u, b["mfa_code"])
		if err != nil {
			fail(w, 503, "Account deletion temporarily unavailable")
			return
		}
		if !ok {
			fail(w, 400, "Enter a valid authenticator or recovery code")
			return
		}
	}
	tombstone := "deleted-" + strconv.FormatInt(u, 10) + "-" + random()[:16] + "@deleted.invalid"
	salt := random()
	replacement := salt + ":" + hash(salt, random())
	if _, err = tx.ExecContext(r.Context(), "UPDATE users SET email=$1,password=$2,display_name='',skills='',bio='',work_experience='',education='',professional_links='',profile_visibility='private',email_verified_at=NULL,suspended_at=clock_timestamp(),deleted_at=clock_timestamp() WHERE id=$3", tombstone, replacement, u); err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM sessions WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM password_resets WHERE user_id=$1", u)
	}
	// Tombstoning does not delete the user row; retain a durable cleanup task
	// before removing the private object's association.
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO resume_object_cleanup(storage_backend,object_key) SELECT storage_backend,object_key FROM user_resumes WHERE user_id=$1 ON CONFLICT DO NOTHING`, u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `DELETE FROM user_resumes WHERE user_id=$1`, u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO resume_object_cleanup(storage_backend,object_key) SELECT storage_backend,object_key FROM resume_upload_reservations WHERE user_id=$1 ON CONFLICT DO NOTHING`, u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `DELETE FROM resume_upload_reservations WHERE user_id=$1`, u)
	}
	// Tombstoning the user does not trigger ON DELETE CASCADE. Remove linked
	// identity and authentication secrets explicitly in the same transaction.
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM oauth_authorizations WHERE link_user_id=$1 OR result_user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM oauth_identities WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM mfa_login_challenges WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM mfa_recovery_codes WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM user_mfa WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM registration_codes WHERE email=$1", email)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "UPDATE email_queue SET recipient=$1,encrypted_payload=NULL,status=CASE WHEN status IN ('pending','processing') THEN 'dead' ELSE status END,lease_until=NULL WHERE recipient=$2", tombstone, email)
	}
	// Cancel undelivered referral notifications to either participant. A send
	// already accepted by the mail provider cannot be recalled.
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `UPDATE email_queue SET status='dead',encrypted_payload=NULL,lease_until=NULL WHERE kind='referral_event' AND status IN ('pending','processing') AND referral_id IN (SELECT id FROM referrals WHERE user_id=$1 OR owner_id=$1)`, u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM notifications WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM notification_preferences WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM saved_job_searches WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM saved_jobs WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM applications WHERE user_id=$1", u)
	}
	// The referral row may be needed by the other participant, but its original
	// free-text request can contain personal information supplied by this user.
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `UPDATE referrals SET message='[Removed after account deletion]' WHERE user_id=$1`, u)
	}
	// Submitted verification evidence is free text and may contain personal
	// information. Preserve the review record without the original evidence.
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `UPDATE job_verification_requests SET evidence='[Removed after account deletion]' WHERE requester_id=$1`, u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM referral_messages WHERE sender_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM activity WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM user_blocks WHERE blocker_id=$1 OR blocked_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM professional_connections WHERE requester_id=$1 OR recipient_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "UPDATE jobs SET expires_at=clock_timestamp() WHERE owner_id=$1 AND (expires_at IS NULL OR expires_at>clock_timestamp())", u)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Account deletion temporarily unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
