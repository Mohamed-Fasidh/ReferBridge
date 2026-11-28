package main

import (
	"database/sql"
	"net/http"
	"strconv"
)

func savedJobRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/saved-jobs", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		w.Header().Set("Cache-Control", "no-store")
		before := int64(0)
		if raw := r.URL.Query().Get("before"); raw != "" {
			var err error
			before, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || before <= 0 {
				fail(w, 400, "Invalid cursor")
				return
			}
		}
		rows(w, `SELECT j.id,j.owner_id,j.title,j.company,j.location,j.description,j.edit_version,
   EXISTS(SELECT 1 FROM job_verification_requests v WHERE v.job_id=j.id AND v.status='approved') AS verified,
   (j.expires_at IS NOT NULL AND j.expires_at<=now()) AS expired,s.created_at AS saved_at
   FROM saved_jobs s JOIN jobs j ON j.id=s.job_id WHERE s.user_id=$1 AND ($2=0 OR s.job_id<$2) ORDER BY s.job_id DESC LIMIT 50`, u, before)
	}))
	m.HandleFunc("GET /api/saved-jobs/{id}", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		id := number(r.PathValue("id"))
		if id <= 0 {
			fail(w, 400, "Invalid listing")
			return
		}
		var expired bool
		item, err := scanJob(db.QueryRowContext(r.Context(), `SELECT j.id,j.owner_id,j.title,j.company,j.location,j.description,EXISTS(SELECT 1 FROM job_verification_requests v WHERE v.job_id=j.id AND v.status='approved'),j.workplace_type,j.employment_type,j.experience_level,j.salary_min,j.salary_max,j.salary_currency,j.salary_period,j.skills,j.posted_at,j.edit_version,(j.expires_at IS NOT NULL AND j.expires_at<=now()) FROM saved_jobs s JOIN jobs j ON j.id=s.job_id WHERE s.user_id=$1 AND s.job_id=$2`, u, id), &expired)
		if err == sql.ErrNoRows {
			fail(w, 404, "Saved job not found")
			return
		}
		if err != nil {
			fail(w, 503, "Saved jobs temporarily unavailable")
			return
		}
		item["expired"] = expired
		w.Header().Set("Cache-Control", "no-store")
		reply(w, 200, item)
	}))
	m.HandleFunc("PUT /api/saved-jobs/{id}", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		id := number(r.PathValue("id"))
		if id <= 0 {
			fail(w, 400, "Invalid listing")
			return
		}
		result, err := db.ExecContext(r.Context(), `INSERT INTO saved_jobs(user_id,job_id) SELECT $1,j.id FROM jobs j WHERE j.id=$2 AND (j.expires_at IS NULL OR j.expires_at>now()) ON CONFLICT(user_id,job_id) DO UPDATE SET job_id=EXCLUDED.job_id`, u, id)
		if err != nil {
			fail(w, 503, "Saved jobs temporarily unavailable")
			return
		}
		n, err := result.RowsAffected()
		if err != nil {
			fail(w, 503, "Saved jobs temporarily unavailable")
			return
		}
		if n == 0 {
			fail(w, 404, "Listing unavailable")
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
	}))
	m.HandleFunc("DELETE /api/saved-jobs/{id}", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		id := number(r.PathValue("id"))
		if id <= 0 {
			fail(w, 400, "Invalid listing")
			return
		}
		_, err := db.ExecContext(r.Context(), "DELETE FROM saved_jobs WHERE user_id=$1 AND job_id=$2", u, id)
		if err != nil {
			fail(w, 503, "Saved jobs temporarily unavailable")
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
	}))
}
