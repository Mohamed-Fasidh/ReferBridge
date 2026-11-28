package main

import (
	"net/http"
	"strings"
)

// Serialize revocation with login, password reset, and password change.
func revokeSession(w http.ResponseWriter, r *http.Request, u int64, mode string) {
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Session management unavailable")
		return
	}
	defer tx.Rollback()
	if err = lockApplicationOwner(r.Context(), tx, u); err != nil {
		fail(w, 503, "Session management unavailable")
		return
	}
	token := tokenDigest(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	var active bool
	err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM sessions WHERE token=$1 AND user_id=$2 AND expires>clock_timestamp())", token, u).Scan(&active)
	if err != nil {
		fail(w, 503, "Session management unavailable")
		return
	}
	if !active {
		fail(w, 401, "Sign in required")
		return
	}
	var query string
	var args []any
	switch mode {
	case "current":
		query = "DELETE FROM sessions WHERE token=$1 AND user_id=$2"
		args = []any{token, u}
	case "one":
		query = "DELETE FROM sessions WHERE id=$1 AND user_id=$2"
		args = []any{number(r.PathValue("id")), u}
	case "all":
		query = "DELETE FROM sessions WHERE user_id=$1"
		args = []any{u}
	default:
		fail(w, 500, "Session management unavailable")
		return
	}
	result, err := tx.ExecContext(r.Context(), query, args...)
	if err != nil {
		fail(w, 503, "Session management unavailable")
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		fail(w, 503, "Session management unavailable")
		return
	}
	if n == 0 {
		fail(w, 404, "Session not found")
		return
	}
	event := "session_revoked"
	if mode == "all" {
		event = "sessions_revoked"
	}
	if err = recordSecurityEvent(r.Context(), tx, u, event, r); err != nil {
		fail(w, 503, "Session management unavailable")
		return
	}
	if tx.Commit() != nil {
		fail(w, 503, "Session management unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
