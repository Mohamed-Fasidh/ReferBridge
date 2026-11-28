package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"time"
)

func setJobExpiration(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	if len(b) != 1 {
		fail(w, 400, "Provide an expiration time")
		return
	}
	raw, ok := b["expires_at"]
	if !ok {
		fail(w, 400, "Provide an expiration time")
		return
	}
	var expires any
	if raw != "" {
		value, err := time.Parse(time.RFC3339, raw)
		if err != nil || !value.After(time.Now()) || value.After(time.Now().AddDate(5, 0, 0)) {
			fail(w, 400, "Choose a future expiration time within five years")
			return
		}
		expires = value.UTC()
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	defer tx.Rollback()
	if err = lockApplicationOwner(r.Context(), tx, u); err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	id := number(r.PathValue("id"))
	var previous sql.NullTime
	err = tx.QueryRowContext(r.Context(), "SELECT expires_at FROM jobs WHERE id=$1 AND owner_id=$2 FOR UPDATE", id, u).Scan(&previous)
	if err == sql.ErrNoRows {
		fail(w, 404, "Listing not found")
		return
	}
	if err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	var next sql.NullTime
	if expires != nil {
		next = sql.NullTime{Time: expires.(time.Time), Valid: true}
	}
	if previous.Valid != next.Valid || (previous.Valid && !previous.Time.Equal(next.Time)) {
		if _, err = tx.ExecContext(r.Context(), "UPDATE jobs SET expires_at=$1 WHERE id=$2 AND owner_id=$3", expires, id, u); err != nil {
			fail(w, 503, "Listing temporarily unavailable")
			return
		}
		if _, err = tx.ExecContext(r.Context(), "INSERT INTO job_expiration_history(job_id,owner_id,previous_expires_at,expires_at) VALUES($1,$2,$3,$4)", id, u, previous, expires); err != nil {
			fail(w, 503, "Listing temporarily unavailable")
			return
		}
	}

	if tx.Commit() != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}

func listMyJobs(w http.ResponseWriter, r *http.Request, u int64) {
	before := int64(0)
	var err error
	if raw := r.URL.Query().Get("before"); raw != "" {
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before <= 0 {
			fail(w, 400, "Invalid cursor")
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	rows(w, "SELECT id,title,company,location,expires_at FROM jobs WHERE owner_id=$1 AND ($2=0 OR id<$2) ORDER BY id DESC LIMIT 50", u, before)
}
func jobExpirationHistory(w http.ResponseWriter, r *http.Request, u int64) {
	id := number(r.PathValue("id"))
	var exists bool
	before := int64(0)
	var err error
	if raw := r.URL.Query().Get("before"); raw != "" {
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before <= 0 {
			fail(w, 400, "Invalid cursor")
			return
		}
	}
	err = db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM jobs WHERE id=$1 AND owner_id=$2)", id, u).Scan(&exists)
	if err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	if !exists {
		fail(w, 404, "Listing not found")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	rows(w, "SELECT id,previous_expires_at,expires_at,changed_at FROM job_expiration_history WHERE job_id=$1 AND owner_id=$2 AND ($3=0 OR id<$3) ORDER BY id DESC LIMIT 50", id, u, before)
}

func readMyJob(w http.ResponseWriter, r *http.Request, u int64) {
	row := db.QueryRowContext(r.Context(), `SELECT j.id,j.owner_id,j.title,j.company,j.location,j.description,EXISTS(SELECT 1 FROM job_verification_requests v WHERE v.job_id=j.id AND v.status='approved'),j.workplace_type,j.employment_type,j.experience_level,j.salary_min,j.salary_max,j.salary_currency,j.salary_period,j.skills,j.posted_at,j.edit_version FROM jobs j WHERE j.id=$1 AND j.owner_id=$2`, number(r.PathValue("id")), u)
	item, err := scanJob(row)
	if err == sql.ErrNoRows {
		fail(w, 404, "Listing not found")
		return
	}
	if err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	reply(w, 200, item)
}
