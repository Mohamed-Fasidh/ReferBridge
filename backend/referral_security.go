package main

import (
	"database/sql"
	"net/http"
	"strconv"
)

// All referral mutations share the user-pair locks used by blocking. Once a
// block commits, subsequent mutations observe it before creating notifications.
func referralPair(w http.ResponseWriter, r *http.Request, tx *sql.Tx, u, id int64, ownerOnly bool) (int64, bool) {
	var requester, owner int64
	err := tx.QueryRowContext(r.Context(), `SELECT r.user_id,r.owner_id FROM referrals r WHERE r.id=$1 AND (r.user_id=$2 OR r.owner_id=$2)`, id, u).Scan(&requester, &owner)
	if err == sql.ErrNoRows || (err == nil && ownerOnly && owner != u) {
		fail(w, 404, "Record not found or not permitted")
		return 0, false
	}
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return 0, false
	}
	other := owner
	if other == u {
		other = requester
	}
	if other == u {
		fail(w, 404, "Record not found or not permitted")
		return 0, false
	}
	err = lockUserPair(r.Context(), tx, u, other)
	if err == sql.ErrNoRows {
		fail(w, 404, "Record not found or not permitted")
		return 0, false
	}
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return 0, false
	}
	blocked, err := blockedPair(r.Context(), tx, u, other)
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return 0, false
	}
	if blocked {
		fail(w, 404, "Record not found or not permitted")
		return 0, false
	}
	return other, true
}
func finishReferralMutation(w http.ResponseWriter, tx *sql.Tx, result sql.Result, err error) {
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return
	}
	if n == 0 {
		fail(w, 404, "Record not found or not permitted")
		return
	}
	if tx.Commit() != nil {
		fail(w, 503, "Referral unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func createReferral(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	if !valid(b["message"]) {
		fail(w, 400, "Message required")
		return
	}
	if !allowReferralAction(w, r, u, "referral-create", 30, 3600) {
		return
	}
	job := number(b["job_id"])
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return
	}
	defer tx.Rollback()
	var owner int64
	err = tx.QueryRowContext(r.Context(), "SELECT owner_id FROM jobs WHERE id=$1 AND owner_id<>$2 AND (expires_at IS NULL OR expires_at>now())", job, u).Scan(&owner)
	if err == sql.ErrNoRows {
		fail(w, 404, "Record not found or not permitted")
		return
	}
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return
	}
	err = lockUserPair(r.Context(), tx, u, owner)
	if err == sql.ErrNoRows {
		fail(w, 404, "Record not found or not permitted")
		return
	}
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return
	}
	blocked, err := blockedPair(r.Context(), tx, u, owner)
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return
	}
	if blocked {
		fail(w, 404, "Record not found or not permitted")
		return
	}
	result, err := tx.ExecContext(r.Context(), `INSERT INTO referrals(user_id,job_id,message) SELECT $1,id,$3 FROM jobs WHERE id=$2 AND owner_id=$4 AND (expires_at IS NULL OR expires_at>clock_timestamp()) ON CONFLICT(user_id,job_id) DO NOTHING`, u, job, b["message"], owner)
	finishReferralMutation(w, tx, result, err)
}
func decideReferral(w http.ResponseWriter, r *http.Request, u int64) {
	status := body(w, r)["status"]
	if status != "accepted" && status != "declined" {
		fail(w, 400, "Invalid decision")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return
	}
	defer tx.Rollback()
	id := number(r.PathValue("id"))
	other, ok := referralPair(w, r, tx, u, id, true)
	if !ok {
		return
	}
	result, err := tx.ExecContext(r.Context(), `UPDATE referrals SET status=$1 WHERE referrals.id=$2 AND referrals.owner_id=$3 AND referrals.user_id=$4 AND referrals.status='pending'`, status, id, u, other)
	finishReferralMutation(w, tx, result, err)
}
func readReferralMessages(w http.ResponseWriter, r *http.Request, u int64) {
	id := number(r.PathValue("id"))
	var allowed bool
	before, after := int64(0), int64(0)
	limit := 50
	var parseErr error
	if raw := r.URL.Query().Get("before"); raw != "" {
		before, parseErr = strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || before <= 0 {
			fail(w, 400, "Invalid cursor")
			return
		}
	}
	if raw := r.URL.Query().Get("after"); raw != "" {
		after, parseErr = strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || after <= 0 || before > 0 {
			fail(w, 400, "Invalid cursor")
			return
		}
	}
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, parseErr = strconv.Atoi(raw)
		if parseErr != nil || limit < 1 || limit > 100 {
			fail(w, 400, "Invalid page size")
			return
		}
	}
	err := db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM referrals r WHERE r.id=$1 AND (r.user_id=$2 OR r.owner_id=$2) AND NOT EXISTS(SELECT 1 FROM user_blocks b WHERE (b.blocker_id=r.user_id AND b.blocked_id=r.owner_id) OR (b.blocker_id=r.owner_id AND b.blocked_id=r.user_id)))`, id, u).Scan(&allowed)
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return
	}
	if !allowed {
		fail(w, 404, "Record not found or not permitted")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	rows(w, `SELECT page.id,page.sender_id,page.message,page.created_at FROM (SELECT rm.id,rm.sender_id,rm.message,rm.created_at FROM referral_messages rm JOIN referrals r ON r.id=rm.referral_id WHERE r.id=$1 AND (r.user_id=$2 OR r.owner_id=$2) AND ($3=0 OR rm.id>$3) AND ($4=0 OR rm.id<$4) AND NOT EXISTS(SELECT 1 FROM user_blocks b WHERE (b.blocker_id=r.user_id AND b.blocked_id=r.owner_id) OR (b.blocker_id=r.owner_id AND b.blocked_id=r.user_id)) ORDER BY CASE WHEN $3>0 THEN rm.id END ASC,CASE WHEN $3=0 THEN rm.id END DESC LIMIT $5) page ORDER BY page.id ASC`, id, u, after, before, limit)
}
func sendReferralMessage(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	if !valid(b["message"]) {
		fail(w, 400, "Message required")
		return
	}
	if !allowReferralAction(w, r, u, "referral-message", 120, 3600) {
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return
	}
	defer tx.Rollback()
	id := number(r.PathValue("id"))
	other, ok := referralPair(w, r, tx, u, id, false)
	if !ok {
		return
	}
	result, err := tx.ExecContext(r.Context(), `INSERT INTO referral_messages(referral_id,sender_id,message) SELECT r.id,$2,$3 FROM referrals r WHERE r.id=$1 AND ((r.user_id=$2 AND r.owner_id=$4) OR (r.user_id=$4 AND r.owner_id=$2))`, id, u, b["message"], other)
	finishReferralMutation(w, tx, result, err)
}

func withdrawReferral(w http.ResponseWriter, r *http.Request, u int64) {
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return
	}
	defer tx.Rollback()
	id := number(r.PathValue("id"))
	other, ok := referralPair(w, r, tx, u, id, false)
	if !ok {
		return
	}
	result, err := tx.ExecContext(r.Context(), `UPDATE referrals SET status='withdrawn' WHERE referrals.id=$1 AND referrals.user_id=$2 AND referrals.owner_id=$3 AND referrals.status='pending'`, id, u, other)
	finishReferralMutation(w, tx, result, err)
}
func referralHistory(w http.ResponseWriter, r *http.Request, u int64) {
	id := number(r.PathValue("id"))
	var allowed bool
	err := db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM referrals r WHERE r.id=$1 AND (r.user_id=$2 OR r.owner_id=$2) AND NOT EXISTS(SELECT 1 FROM user_blocks b WHERE (b.blocker_id=r.user_id AND b.blocked_id=r.owner_id) OR (b.blocker_id=r.owner_id AND b.blocked_id=r.user_id)))`, id, u).Scan(&allowed)
	if err != nil {
		fail(w, 503, "Referral unavailable")
		return
	}
	if !allowed {
		fail(w, 404, "Record not found or not permitted")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	rows(w, `SELECT h.status,h.recorded_at,h.origin FROM referral_status_history h JOIN referrals r ON r.id=h.referral_id WHERE r.id=$1 AND (r.user_id=$2 OR r.owner_id=$2) AND NOT EXISTS(SELECT 1 FROM user_blocks b WHERE (b.blocker_id=r.user_id AND b.blocked_id=r.owner_id) OR (b.blocker_id=r.owner_id AND b.blocked_id=r.user_id)) ORDER BY h.id`, id, u)
}

// Limits count attempts even when a later authorization check fails, preventing
// a blocked or invalid target from bypassing a distributed account bucket.
func allowReferralAction(w http.ResponseWriter, r *http.Request, u int64, scope string, limit, windowSeconds int) bool {
	allowed, err := consumeAuthRate(r.Context(), db, scope, strconv.FormatInt(u, 10), limit, windowSeconds)
	if err != nil {
		fail(w, 503, "Referral temporarily unavailable")
		return false
	}
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(windowSeconds))
		fail(w, 429, "Too many requests; try again later")
		return false
	}
	return true
}
