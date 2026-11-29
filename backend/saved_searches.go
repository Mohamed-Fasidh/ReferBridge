package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lib/pq"
)

var savedSearchKeys = map[string]bool{"q": true, "location": true, "company": true, "workplace": true, "employment": true, "experience": true, "salary_min": true, "salary_max": true, "currency": true, "period": true, "skills": true, "days": true, "sort": true, "size": true}

func savedSearchQuery(raw []byte) (url.Values, error) {
	var filters map[string]string
	if err := json.Unmarshal(raw, &filters); err != nil || filters == nil {
		return nil, errors.New("invalid saved search")
	}
	query := url.Values{}
	for key, value := range filters {
		if !savedSearchKeys[key] {
			return nil, errors.New("invalid saved search field")
		}
		query.Set(key, value)
	}
	if _, err := parseJobSearch(query); err != nil {
		return nil, err
	}
	return query, nil
}
func savedSearchInput(b map[string]string) (string, map[string]string, error) {
	name := strings.TrimSpace(b["name"])
	if len(name) == 0 || len(name) > 120 {
		return "", nil, errors.New("Enter a name of at most 120 characters")
	}
	query := url.Values{}
	for key, value := range b {
		if key == "name" {
			continue
		}
		if !savedSearchKeys[key] {
			return "", nil, errors.New("Invalid search field")
		}
		query.Set(key, value)
	}
	parsed, err := parseJobSearch(query)
	if err != nil {
		return "", nil, err
	}
	filters := map[string]string{"q": parsed.Q, "location": parsed.Location, "company": parsed.Company, "workplace": parsed.Workplace, "employment": parsed.Employment, "experience": parsed.Experience, "currency": parsed.Currency, "period": parsed.Period, "skills": strings.Join(parsed.Skills, ","), "sort": parsed.Sort, "size": strconv.Itoa(parsed.Size)}
	if parsed.Min != nil {
		filters["salary_min"] = strconv.FormatInt(*parsed.Min, 10)
	}
	if parsed.Max != nil {
		filters["salary_max"] = strconv.FormatInt(*parsed.Max, 10)
	}
	if parsed.Days > 0 {
		filters["days"] = strconv.Itoa(parsed.Days)
	}
	return name, filters, nil
}
func savedSearchRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/saved-searches", protected(listSavedSearches))
	m.HandleFunc("POST /api/v1/saved-searches", protected(createSavedSearch))
	m.HandleFunc("PATCH /api/v1/saved-searches/{id}", protected(updateSavedSearch))
	m.HandleFunc("DELETE /api/v1/saved-searches/{id}", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		changeSavedSearch(w, r, u, "DELETE FROM saved_job_searches WHERE id=$1 AND user_id=$2", number(r.PathValue("id")), u)
	}))
	m.HandleFunc("GET /api/v1/saved-searches/{id}/run", protected(runSavedSearch))
	m.HandleFunc("PUT /api/v1/saved-searches/{id}/alert", protected(configureJobAlert))
}
func listSavedSearches(w http.ResponseWriter, r *http.Request, u int64) {
	rs, err := db.QueryContext(r.Context(), "SELECT id,name,filters,created_at,updated_at,alert_frequency FROM saved_job_searches WHERE user_id=$1 ORDER BY id DESC LIMIT 100", u)
	if err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	defer rs.Close()
	result := []map[string]any{}
	for rs.Next() {
		var id int64
		var name, frequency string
		var raw []byte
		var created, updated any
		if err = rs.Scan(&id, &name, &raw, &created, &updated, &frequency); err != nil {
			break
		}
		if !json.Valid(raw) {
			err = errors.New("invalid saved search")
			break
		}
		result = append(result, map[string]any{"id": id, "name": name, "filters": json.RawMessage(raw), "created_at": created, "updated_at": updated, "alert_frequency": frequency})
	}
	if err == nil {
		err = rs.Err()
	}
	if err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	reply(w, 200, result)
}
func createSavedSearch(w http.ResponseWriter, r *http.Request, u int64) {
	name, filters, err := savedSearchInput(body(w, r))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	raw, err := json.Marshal(filters)
	if err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	defer tx.Rollback()
	if err = lockApplicationOwner(r.Context(), tx, u); err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	if !activePairActor(w, r, tx, u) {
		return
	}
	var count int
	if err = tx.QueryRowContext(r.Context(), "SELECT count(*) FROM saved_job_searches WHERE user_id=$1", u).Scan(&count); err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	if count >= 100 {
		fail(w, 400, "Saved search limit reached")
		return
	}
	var id int64
	err = tx.QueryRowContext(r.Context(), "INSERT INTO saved_job_searches(user_id,name,filters) VALUES($1,$2,$3::jsonb) ON CONFLICT(user_id,name) DO NOTHING RETURNING id", u, name, string(raw)).Scan(&id)
	if err == sql.ErrNoRows {
		fail(w, 409, "A search with that name already exists")
		return
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	reply(w, 200, map[string]int64{"id": id})
}
func updateSavedSearch(w http.ResponseWriter, r *http.Request, u int64) {
	name, filters, err := savedSearchInput(body(w, r))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	raw, err := json.Marshal(filters)
	if err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	changeSavedSearch(w, r, u, `UPDATE saved_job_searches SET name=$1,alert_generation=CASE WHEN filters IS DISTINCT FROM $2::jsonb THEN alert_generation+1 ELSE alert_generation END,alert_retry_at=CASE WHEN filters IS DISTINCT FROM $2::jsonb THEN NULL ELSE alert_retry_at END,alert_failures=CASE WHEN filters IS DISTINCT FROM $2::jsonb THEN 0 ELSE alert_failures END,alert_next_at=CASE WHEN filters IS NOT DISTINCT FROM $2::jsonb OR alert_frequency='off' THEN alert_next_at WHEN alert_frequency='daily' THEN clock_timestamp()+interval '1 day' ELSE clock_timestamp()+interval '7 days' END,filters=$2::jsonb,updated_at=now() WHERE id=$3 AND user_id=$4`, name, string(raw), number(r.PathValue("id")), u)
}
func changeSavedSearch(w http.ResponseWriter, r *http.Request, user int64, query string, args ...any) {
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	defer tx.Rollback()
	if err = lockApplicationOwner(r.Context(), tx, user); err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	if !activePairActor(w, r, tx, user) {
		return
	}
	result, err := tx.ExecContext(r.Context(), query, args...)
	if err != nil {
		if e, ok := err.(*pq.Error); ok && e.Code == "23505" {
			fail(w, 409, "A search with that name already exists")
		} else {
			fail(w, 503, "Saved searches unavailable")
		}
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	if n == 0 {
		fail(w, 404, "Saved search not found")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func runSavedSearch(w http.ResponseWriter, r *http.Request, u int64) {
	var raw []byte
	err := db.QueryRowContext(r.Context(), "SELECT filters FROM saved_job_searches WHERE id=$1 AND user_id=$2", number(r.PathValue("id")), u).Scan(&raw)
	if err == sql.ErrNoRows {
		fail(w, 404, "Saved search not found")
		return
	}
	if err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	query, err := savedSearchQuery(raw)
	if err != nil {
		fail(w, 503, "Saved searches unavailable")
		return
	}
	if page := r.URL.Query().Get("page"); page != "" {
		query.Set("page", page)
	}
	if size := r.URL.Query().Get("size"); size != "" {
		query.Set("size", size)
	}
	clone := r.Clone(r.Context())
	urlCopy := *r.URL
	clone.URL = &urlCopy
	clone.URL.RawQuery = query.Encode()
	searchJobs(w, clone)
}
