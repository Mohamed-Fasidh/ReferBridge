package main

import (
	"database/sql"
	"net/http"
	"strings"
	"time"
)

// Rotate an active bearer token without extending its absolute expiry.
func rotateSession(w http.ResponseWriter, r *http.Request, u int64) {
	old := tokenDigest(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Session rotation unavailable")
		return
	}
	defer tx.Rollback()
	if err = lockApplicationOwner(r.Context(), tx, u); err != nil {
		fail(w, 503, "Session rotation unavailable")
		return
	}
	var expires time.Time
	var remember bool
	err = tx.QueryRowContext(r.Context(), "SELECT expires,remember FROM sessions WHERE token=$1 AND user_id=$2 AND expires>clock_timestamp() FOR UPDATE", old, u).Scan(&expires, &remember)
	if err == sql.ErrNoRows {
		fail(w, 401, "Sign in required")
		return
	}
	if err != nil {
		fail(w, 503, "Session rotation unavailable")
		return
	}
	next := random()
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM sessions WHERE token=$1 AND user_id=$2", old, u); err == nil {
		_, err = tx.ExecContext(r.Context(), "INSERT INTO sessions(token,user_id,expires,remember) VALUES($1,$2,$3,$4)", tokenDigest(next), u, expires, remember)
	}
	if err == nil {
		err = recordSecurityEvent(r.Context(), tx, u, "session_rotated", r)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Session rotation unavailable")
		return
	}
	reply(w, 200, map[string]any{"token": next, "user_id": u})
}
