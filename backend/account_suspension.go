package main

import (
	"database/sql"
	"net/http"
)

func setAccountSuspension(w http.ResponseWriter, r *http.Request, actor int64, suspend bool) {
	target := number(r.PathValue("id"))
	reason := body(w, r)["reason"]
	if target <= 0 || target == actor || !valid(reason) || len(reason) > 500 {
		fail(w, 400, "A reason is required and administrators cannot change their own suspension")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Account suspension unavailable")
		return
	}
	defer tx.Rollback()
	var locked int64
	err = tx.QueryRowContext(r.Context(), "SELECT id FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE", target).Scan(&locked)
	if err == sql.ErrNoRows {
		fail(w, 404, "Account not found")
		return
	}
	if err != nil {
		fail(w, 503, "Account suspension unavailable")
		return
	}
	action, event := "restored", "account_restored"
	query := "UPDATE users SET suspended_at=NULL WHERE id=$1"
	if suspend {
		action, event = "suspended", "account_suspended"
		query = "UPDATE users SET suspended_at=clock_timestamp() WHERE id=$1"
	}
	if _, err = tx.ExecContext(r.Context(), query, target); err == nil && suspend {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM sessions WHERE user_id=$1", target)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "INSERT INTO account_suspension_audit(actor_id,target_id,action,reason) VALUES($1,$2,$3,$4)", actor, target, action, reason)
	}
	if err == nil {
		err = recordSecurityEvent(r.Context(), tx, target, event, r)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Account suspension unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}

func suspendAccount(w http.ResponseWriter, r *http.Request, u int64) {
	setAccountSuspension(w, r, u, true)
}
func restoreAccount(w http.ResponseWriter, r *http.Request, u int64) {
	setAccountSuspension(w, r, u, false)
}
