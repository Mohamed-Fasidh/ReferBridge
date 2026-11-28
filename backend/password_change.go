package main

import (
	"crypto/subtle"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

// Password changes invalidate every session, including the current one.
func changePassword(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	current, next := b["current_password"], b["password"]
	if !validLoginPassword(current) || !validNewPassword(next) || next != b["confirm_password"] {
		fail(w, 400, "Enter your current password and matching new passwords of 12–128 characters including an uppercase letter, a lowercase letter, a number and a special character")
		return
	}
	allowed, err := consumeAuthRate(r.Context(), db, "password-change", strconv.FormatInt(u, 10), 10, 900)
	if err != nil {
		fail(w, 503, "Password change temporarily unavailable")
		return
	}
	if !allowed {
		fail(w, 429, "Too many attempts; try again later")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Password change temporarily unavailable")
		return
	}
	defer tx.Rollback()
	var stored, email string
	err = tx.QueryRowContext(r.Context(), "SELECT password,email FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL FOR UPDATE", u).Scan(&stored, &email)
	if err == sql.ErrNoRows {
		fail(w, 401, "Sign in required")
		return
	}
	if err != nil {
		fail(w, 503, "Password change temporarily unavailable")
		return
	}
	// Recheck the actual bearer session after taking the user lock: a password
	// reset or another change may have revoked it since middleware ran.
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	var active bool
	err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM sessions WHERE token=$1 AND user_id=$2 AND expires>clock_timestamp())", tokenDigest(token), u).Scan(&active)
	if err != nil {
		fail(w, 503, "Password change temporarily unavailable")
		return
	}
	if !active {
		fail(w, 401, "Sign in required")
		return
	}
	parts := strings.Split(stored, ":")
	if len(parts) != 2 || subtle.ConstantTimeCompare([]byte(parts[1]), []byte(hash(parts[0], current))) != 1 {
		fail(w, 400, "Current password is incorrect")
		return
	}
	salt := random()
	updated := salt + ":" + hash(salt, next)
	if _, err = tx.ExecContext(r.Context(), "UPDATE users SET password=$1 WHERE id=$2", updated, u); err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM sessions WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM password_resets WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE recipient=$1 AND kind='password_reset' AND status='pending'", email)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "INSERT INTO notifications(user_id,kind,title,body,dedupe_key) VALUES($1,'security','Password changed','Your password was changed and your sessions were signed out.','password-change:' || $2)", u, random())
	}
	if err == nil {
		err = recordSecurityEvent(r.Context(), tx, u, "password_changed", r)
	}
	if err == nil {
		err = enqueuePasswordAlert(r.Context(), tx, u, "changed")
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Password change temporarily unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
