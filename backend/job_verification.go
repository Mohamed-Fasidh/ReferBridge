package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

// Job evidence is submitted only by the listing owner. Evidence is text supplied
// for human review; the service never fetches a submitted URL.
func verificationRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/jobs/{id}/verification", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		b := body(w, r)
		if !valid(b["evidence"]) {
			fail(w, 400, "Describe the evidence for review")
			return
		}
		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			fail(w, 503, "Request temporarily unavailable")
			return
		}
		defer tx.Rollback()
		var jobID int64
		err = tx.QueryRowContext(r.Context(), "SELECT id FROM jobs WHERE id=$1 AND owner_id=$2 FOR UPDATE", number(r.PathValue("id")), u).Scan(&jobID)
		if err == sql.ErrNoRows {
			fail(w, 404, "Listing not found or not permitted")
			return
		}
		if err != nil {
			fail(w, 503, "Request temporarily unavailable")
			return
		}
		var requestID int64
		err = tx.QueryRowContext(r.Context(), `INSERT INTO job_verification_requests(job_id,requester_id,evidence)
   SELECT $1,$2,$3 WHERE NOT EXISTS (SELECT 1 FROM job_verification_requests WHERE job_id=$1 AND status IN ('pending','approved'))
   ON CONFLICT DO NOTHING RETURNING id`, jobID, u, b["evidence"]).Scan(&requestID)
		if err == sql.ErrNoRows {
			fail(w, 409, "A review is pending or already approved")
			return
		}
		if err != nil || tx.Commit() != nil {
			fail(w, 503, "Request temporarily unavailable")
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
	}))
	m.HandleFunc("GET /api/verification-requests", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		rows(w, `SELECT v.id,j.title,j.company,v.status,v.requested_at,v.reviewed_at,v.review_note
   FROM job_verification_requests v JOIN jobs j ON j.id=v.job_id WHERE j.owner_id=$1 ORDER BY v.id DESC LIMIT 100`, u)
	}))
	m.HandleFunc("GET /api/admin/verification-requests", admin(listVerificationRequests))
	m.HandleFunc("POST /api/admin/verification-requests/{id}/decision", admin(reviewVerification))
	m.HandleFunc("POST /api/admin/verification-requests/{id}/evidence", admin(viewVerificationEvidence))
}

func reviewVerification(w http.ResponseWriter, r *http.Request, actor int64) {
	b := body(w, r)
	decision, note := b["decision"], b["note"]
	if (decision != "approved" && decision != "rejected" && decision != "revoked") || !valid(note) {
		fail(w, 400, "Select a decision and provide a review note")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Review temporarily unavailable")
		return
	}
	defer tx.Rollback()
	var jobID, ownerID, lockedRequestID int64
	previous := "pending"
	if decision == "revoked" {
		previous = "approved"
	}
	requestID := number(r.PathValue("id"))
	err = tx.QueryRowContext(r.Context(), "SELECT job_id FROM job_verification_requests WHERE id=$1", requestID).Scan(&jobID)
	if err == sql.ErrNoRows {
		fail(w, 404, "Reviewable request not found")
		return
	}
	if err != nil {
		fail(w, 503, "Review temporarily unavailable")
		return
	}
	// Lock the job before the request, the same order used by submissions.
	err = tx.QueryRowContext(r.Context(), "SELECT owner_id FROM jobs WHERE id=$1 FOR UPDATE", jobID).Scan(&ownerID)
	if err == sql.ErrNoRows {
		fail(w, 404, "Reviewable request not found")
		return
	}
	if err != nil {
		fail(w, 503, "Review temporarily unavailable")
		return
	}
	err = tx.QueryRowContext(r.Context(), "SELECT id FROM job_verification_requests WHERE id=$1 AND job_id=$2 AND status=$3 FOR UPDATE", requestID, jobID, previous).Scan(&lockedRequestID)
	if err == sql.ErrNoRows {
		fail(w, 404, "Reviewable request not found")
		return
	}
	if err != nil {
		fail(w, 503, "Review temporarily unavailable")
		return
	}
	if actor == ownerID {
		fail(w, 403, "A different administrator must review this listing")
		return
	}
	if decision == "approved" || decision == "rejected" {
		var viewed bool
		err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM verification_evidence_view_audit WHERE request_id=$1 AND actor_id=$2)", requestID, actor).Scan(&viewed)
		if err != nil {
			fail(w, 503, "Review temporarily unavailable")
			return
		}
		if !viewed {
			fail(w, 409, "View the submitted evidence before recording a decision")
			return
		}
	}

	if _, err = tx.ExecContext(r.Context(), "UPDATE job_verification_requests SET status=$2,reviewer_id=$3,review_note=$4,reviewed_at=now() WHERE id=$1", number(r.PathValue("id")), decision, actor, note); err == nil {
		_, err = tx.ExecContext(r.Context(), "INSERT INTO job_verification_history(request_id,actor_id,previous_status,new_status,note) VALUES($1,$2,$3,$4,$5)", number(r.PathValue("id")), actor, previous, decision, note)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "INSERT INTO admin_audit_events(actor_id,action,target_type,target_id) VALUES($1,$2,'job_verification_request',$3)", actor, "job_verification_"+decision, number(r.PathValue("id")))
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Review temporarily unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}

func viewVerificationEvidence(w http.ResponseWriter, r *http.Request, u int64) {
	purpose := body(w, r)["purpose"]
	if !valid(purpose) || len(purpose) > 500 {
		fail(w, 400, "Provide a review purpose")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Review temporarily unavailable")
		return
	}
	defer tx.Rollback()
	var evidence string
	var owner int64
	id := number(r.PathValue("id"))
	err = tx.QueryRowContext(r.Context(), `SELECT v.evidence,j.owner_id FROM job_verification_requests v JOIN jobs j ON j.id=v.job_id WHERE v.id=$1 AND v.status IN ('pending','approved') FOR SHARE OF v`, id).Scan(&evidence, &owner)
	if err == sql.ErrNoRows {
		fail(w, 404, "Reviewable request not found")
		return
	}
	if err != nil {
		fail(w, 503, "Review temporarily unavailable")
		return
	}
	if owner == u {
		fail(w, 403, "A different administrator must review this listing")
		return
	}
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO verification_evidence_view_audit(actor_id,request_id,purpose) VALUES($1,$2,$3)", u, id, strings.TrimSpace(purpose)); err != nil || tx.Commit() != nil {
		fail(w, 503, "Review temporarily unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	reply(w, 200, map[string]string{"evidence": evidence})
}

func listVerificationRequests(w http.ResponseWriter, r *http.Request, u int64) {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "pending"
	}
	if status != "pending" && status != "approved" {
		fail(w, 400, "Invalid review status")
		return
	}
	after := int64(0)
	var err error
	if raw := r.URL.Query().Get("after"); raw != "" {
		after, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || after <= 0 {
			fail(w, 400, "Invalid cursor")
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	rows(w, `SELECT v.id,v.job_id,j.title,j.company,v.status,v.requested_at FROM job_verification_requests v JOIN jobs j ON j.id=v.job_id WHERE v.status=$1 AND ($2=0 OR v.id>$2) ORDER BY v.id ASC LIMIT 50`, status, after)
}
