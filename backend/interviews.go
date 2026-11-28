package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

func interviewTime(b map[string]string) (time.Time, string, bool) {
	zone := strings.TrimSpace(b["time_zone"])
	if zone == "" || zone == "Local" || len(zone) > 64 || len(b["starts_at"]) > 40 {
		return time.Time{}, "", false
	}
	if _, err := time.LoadLocation(zone); err != nil {
		return time.Time{}, "", false
	}
	start, err := time.Parse(time.RFC3339, b["starts_at"])
	if err != nil {
		return time.Time{}, "", false
	}
	return start.UTC(), zone, true
}
func interviewRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/interviews", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		rows(w, `SELECT i.id,i.application_id,i.title,i.starts_at,i.time_zone,i.status,i.created_at,i.updated_at,a.title_snapshot AS application_title,a.company_snapshot AS company
   FROM interviews i JOIN applications a ON a.id=i.application_id WHERE a.user_id=$1 ORDER BY i.starts_at,i.id`, u)
	}))
	m.HandleFunc("POST /api/interviews", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		b := body(w, r)
		start, zone, ok := interviewTime(b)
		appID, err := strconv.ParseInt(b["application_id"], 10, 64)
		title := strings.TrimSpace(b["title"])
		if !ok || err != nil || appID <= 0 || len(title) == 0 || len(title) > 200 {
			fail(w, 400, "Enter a valid application, title, time and time zone")
			return
		}
		change(w, `INSERT INTO interviews(application_id,title,starts_at,time_zone) SELECT id,$3,$4,$5 FROM applications WHERE id=$1 AND user_id=$2`, appID, u, title, start, zone)
	}))
	m.HandleFunc("POST /api/interviews/{id}/reschedule", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		start, zone, ok := interviewTime(body(w, r))
		if !ok {
			fail(w, 400, "Enter a valid time and time zone")
			return
		}
		change(w, `UPDATE interviews i SET starts_at=$1,time_zone=$2,updated_at=now() FROM applications a WHERE i.application_id=a.id AND i.id=$3 AND a.user_id=$4 AND i.status='scheduled'`, start, zone, number(r.PathValue("id")), u)
	}))
	m.HandleFunc("POST /api/interviews/{id}/cancel", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		change(w, `UPDATE interviews i SET status='cancelled',updated_at=now() FROM applications a WHERE i.application_id=a.id AND i.id=$1 AND a.user_id=$2 AND i.status='scheduled'`, number(r.PathValue("id")), u)
	}))
	m.HandleFunc("GET /api/interviews/{id}/history", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		var id int64
		err := db.QueryRowContext(r.Context(), `SELECT i.id FROM interviews i JOIN applications a ON a.id=i.application_id WHERE i.id=$1 AND a.user_id=$2`, number(r.PathValue("id")), u).Scan(&id)
		if err == sql.ErrNoRows {
			fail(w, 404, "Interview not found")
			return
		}
		if err != nil {
			fail(w, 503, "History unavailable")
			return
		}
		rows(w, `SELECT h.event,h.starts_at,h.time_zone,h.recorded_at FROM interview_history h JOIN interviews i ON i.id=h.interview_id JOIN applications a ON a.id=i.application_id WHERE i.id=$1 AND a.user_id=$2 ORDER BY h.id DESC`, id, u)
	}))
}
