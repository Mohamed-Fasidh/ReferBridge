package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

func resolveReport(w http.ResponseWriter, r *http.Request, u int64) {
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Report temporarily unavailable")
		return
	}
	defer tx.Rollback()
	id := number(r.PathValue("id"))
	result, err := tx.ExecContext(r.Context(), "UPDATE reports SET resolved=true WHERE id=$1 AND resolved=false", id)
	if err != nil {
		fail(w, 503, "Report temporarily unavailable")
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		fail(w, 503, "Report temporarily unavailable")
		return
	}
	if n == 0 {
		fail(w, 404, "Open report not found")
		return
	}
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO admin_audit_events(actor_id,action,target_type,target_id) VALUES($1,'report_resolved','report',$2)", u, id); err != nil || tx.Commit() != nil {
		fail(w, 503, "Report temporarily unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}

// Report text is returned only after an explicit investigation purpose is
// recorded transactionally; the audit event deliberately excludes the text.
func viewReport(w http.ResponseWriter, r *http.Request, u int64) {
	purpose := body(w, r)["purpose"]
	if !valid(purpose) || len(purpose) > 500 {
		fail(w, 400, "Provide an investigation purpose")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Report temporarily unavailable")
		return
	}
	defer tx.Rollback()
	id := number(r.PathValue("id"))
	var reason string
	err = tx.QueryRowContext(r.Context(), "SELECT reason FROM reports WHERE id=$1 FOR SHARE", id).Scan(&reason)
	if err == sql.ErrNoRows {
		fail(w, 404, "Report not found")
		return
	}
	if err != nil {
		fail(w, 503, "Report temporarily unavailable")
		return
	}
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO report_view_audit(actor_id,report_id,purpose) VALUES($1,$2,$3)", u, id, strings.TrimSpace(purpose)); err != nil || tx.Commit() != nil {
		fail(w, 503, "Report temporarily unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	reply(w, 200, map[string]string{"reason": reason})
}

func listReports(w http.ResponseWriter, r *http.Request, u int64) {
	before := int64(0)
	var err error
	if raw := r.URL.Query().Get("before"); raw != "" {
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before <= 0 {
			fail(w, 400, "Invalid cursor")
			return
		}
	}
	status := r.URL.Query().Get("status")
	if status != "" && status != "open" && status != "resolved" {
		fail(w, 400, "Invalid status")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	rows(w, "SELECT id,COALESCE(title_snapshot,'Listing unavailable') AS title,company_snapshot AS company,job_id,resolved FROM reports WHERE ($1=0 OR id<$1) AND ($2='' OR ($2='open' AND NOT resolved) OR ($2='resolved' AND resolved)) ORDER BY id DESC LIMIT 50", before, status)
}
