package main

import (
	"crypto/subtle"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

// deleteAccount removes credentials and personal profile data while retaining
// non-identifying relational history needed for integrity and audits.
func deleteAccount(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	password := b["password"]
	if len(b) != 2 || b["confirmation"] != "DELETE" || !validLoginPassword(password) {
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
	tombstone := "deleted-" + strconv.FormatInt(u, 10) + "-" + random()[:16] + "@deleted.invalid"
	salt := random()
	replacement := salt + ":" + hash(salt, random())
	if _, err = tx.ExecContext(r.Context(), "UPDATE users SET email=$1,password=$2,display_name='',skills='',bio='',work_experience='',education='',professional_links='',profile_visibility='private',email_verified_at=NULL,suspended_at=clock_timestamp(),deleted_at=clock_timestamp() WHERE id=$3", tombstone, replacement, u); err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM sessions WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM password_resets WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM registration_codes WHERE email=$1", email)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "UPDATE email_queue SET recipient=$1,encrypted_payload=NULL,status=CASE WHEN status IN ('pending','processing') THEN 'dead' ELSE status END,lease_until=NULL WHERE recipient=$2", tombstone, email)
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
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM referral_messages WHERE sender_id=$1", u)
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
