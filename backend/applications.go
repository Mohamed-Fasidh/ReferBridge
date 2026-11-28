package main

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

func applicationRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/applications", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		query := "%" + strings.TrimSpace(r.URL.Query().Get("q")) + "%"
		rows(w, `SELECT id,job_id,status,title_snapshot AS title,company_snapshot AS company,notes,created_at,created_at_known,updated_at,board_position,reminder_at FROM applications WHERE user_id=$1 AND (title_snapshot ILIKE $2 OR company_snapshot ILIKE $2) ORDER BY status,board_position,id`, u, query)
	}))
	m.HandleFunc("GET /api/applications/export", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Disposition", `attachment; filename="referbridge-applications.json"`)
		rows(w, `SELECT id,job_id,status,title_snapshot AS title,company_snapshot AS company,notes,created_at,created_at_known,updated_at,board_position,reminder_at FROM applications WHERE user_id=$1 ORDER BY id`, u)
	}))
	m.HandleFunc("POST /api/applications", protected(createApplication))
	m.HandleFunc("PATCH /api/applications/{id}", protected(editApplication))
	m.HandleFunc("POST /api/applications/{id}/move", protected(moveApplication))
	m.HandleFunc("PUT /api/applications/{id}/reminder", protected(setApplicationReminder))
	m.HandleFunc("DELETE /api/applications/{id}", protected(deleteApplication))
	m.HandleFunc("GET /api/applications/{id}/history", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		// Return 404 for a record the requester does not own, not an indistinguishable empty history.
		var owner int64
		if err := db.QueryRowContext(r.Context(), "SELECT user_id FROM applications WHERE id=$1 AND user_id=$2", number(r.PathValue("id")), u).Scan(&owner); err != nil {
			if err == sql.ErrNoRows {
				fail(w, 404, "Application not found")
			} else {
				fail(w, 503, "History unavailable")
			}
			return
		}
		rows(w, `SELECT h.status,h.recorded_at,h.origin FROM application_status_history h JOIN applications a ON a.id=h.application_id WHERE a.id=$1 AND a.user_id=$2 ORDER BY h.id DESC`, number(r.PathValue("id")), u)
	}))
}
func lockApplicationOwner(ctx context.Context, tx *sql.Tx, u int64) error {
	var id int64
	return tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", u).Scan(&id)
}
func createApplication(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	var jobID int64
	if b["job_id"] != "" {
		var err error
		jobID, err = strconv.ParseInt(b["job_id"], 10, 64)
		if err != nil || jobID <= 0 {
			fail(w, 400, "Invalid job")
			return
		}
	}
	if jobID == 0 && (!valid(b["title"]) || !valid(b["company"]) || len(b["notes"]) > 10000) {
		fail(w, 400, "Enter a title, company and valid notes")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	defer tx.Rollback()
	if err = lockApplicationOwner(r.Context(), tx, u); err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	var result sql.Result
	if jobID != 0 {
		result, err = tx.ExecContext(r.Context(), `INSERT INTO applications(user_id,job_id,title_snapshot,company_snapshot,board_position)
   SELECT $1,id,title,company,(SELECT COALESCE(MAX(board_position),0)+1 FROM applications WHERE user_id=$1 AND status='saved') FROM jobs WHERE id=$2 AND (expires_at IS NULL OR expires_at>now())
   ON CONFLICT(user_id,job_id) DO UPDATE SET job_id=EXCLUDED.job_id`, u, jobID)
	} else {
		result, err = tx.ExecContext(r.Context(), `INSERT INTO applications(user_id,title_snapshot,company_snapshot,notes,board_position)
   VALUES($1,$2,$3,$4,(SELECT COALESCE(MAX(board_position),0)+1 FROM applications WHERE user_id=$1 AND status='saved'))`, u, strings.TrimSpace(b["title"]), strings.TrimSpace(b["company"]), b["notes"])
	}
	if err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	if affected == 0 {
		fail(w, 404, "Job not found")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func deleteApplication(w http.ResponseWriter, r *http.Request, u int64) {
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	defer tx.Rollback()
	if err = lockApplicationOwner(r.Context(), tx, u); err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	result, err := tx.ExecContext(r.Context(), "DELETE FROM applications WHERE id=$1 AND user_id=$2", number(r.PathValue("id")), u)
	if err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	if n == 0 {
		fail(w, 404, "Application not found")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func editApplication(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	if len(b) == 0 {
		fail(w, 400, "No changes supplied")
		return
	}
	for k := range b {
		if k != "status" && k != "title" && k != "company" && k != "notes" {
			fail(w, 400, "Invalid field")
			return
		}
	}
	if value, ok := b["status"]; ok && value != "saved" && value != "applied" && value != "interview" && value != "closed" {
		fail(w, 400, "Invalid status")
		return
	}
	for _, key := range []string{"title", "company"} {
		if value, ok := b[key]; ok && !valid(value) {
			fail(w, 400, "Invalid "+key)
			return
		}
	}
	if len(b["notes"]) > 10000 {
		fail(w, 400, "Notes are too long")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	defer tx.Rollback()
	if err = lockApplicationOwner(r.Context(), tx, u); err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	var status, title, company, notes string
	var position int64
	err = tx.QueryRowContext(r.Context(), "SELECT status,title_snapshot,company_snapshot,notes,board_position FROM applications WHERE id=$1 AND user_id=$2 FOR UPDATE", number(r.PathValue("id")), u).Scan(&status, &title, &company, &notes, &position)
	if err == sql.ErrNoRows {
		fail(w, 404, "Application not found")
		return
	}
	if err != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	if v, ok := b["status"]; ok && v != status {
		status = v
		if err = tx.QueryRowContext(r.Context(), "SELECT COALESCE(MAX(board_position),0)+1 FROM applications WHERE user_id=$1 AND status=$2", u, status).Scan(&position); err != nil {
			fail(w, 503, "Application temporarily unavailable")
			return
		}
	}
	if v, ok := b["title"]; ok {
		title = strings.TrimSpace(v)
	}
	if v, ok := b["company"]; ok {
		company = strings.TrimSpace(v)
	}
	if v, ok := b["notes"]; ok {
		notes = v
	}
	if _, err = tx.ExecContext(r.Context(), "UPDATE applications SET status=$1,title_snapshot=$2,company_snapshot=$3,notes=$4,board_position=$5,updated_at=now() WHERE id=$6 AND user_id=$7", status, title, company, notes, position, number(r.PathValue("id")), u); err != nil || tx.Commit() != nil {
		fail(w, 503, "Application temporarily unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
