package main

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/lib/pq"
)

const jobSearchWhere = ` FROM jobs j WHERE (j.expires_at IS NULL OR j.expires_at>now()) AND
 ($1='' OR to_tsvector('english',coalesce(j.title,'') || ' ' || coalesce(j.company,'') || ' ' || coalesce(j.description,'')) @@ websearch_to_tsquery('english',$1)
 OR j.title ILIKE $2 ESCAPE E'\\' OR j.company ILIKE $2 ESCAPE E'\\')
 AND ($3='' OR j.location ILIKE $3 ESCAPE E'\\') AND ($4='' OR j.company ILIKE $4 ESCAPE E'\\')
 AND ($5='' OR j.workplace_type=$5) AND ($6='' OR j.employment_type=$6) AND ($7='' OR j.experience_level=$7)
 AND ($8::bigint IS NULL OR j.salary_max >= $8) AND ($9::bigint IS NULL OR j.salary_min <= $9)
 AND ($10='' OR j.salary_currency=$10) AND ($11='' OR j.salary_period=$11)
 AND (cardinality($12::text[])=0 OR j.skills @> $12::text[]) AND ($13=0 OR j.posted_at>=now()-$13*interval '1 day')`

func jobDiscoveryRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/jobs", searchJobs)
	m.HandleFunc("GET /api/v1/jobs/suggestions", func(w http.ResponseWriter, r *http.Request) {
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		if len(query) < 2 || len(query) > 100 {
			fail(w, 400, "Enter at least two search characters")
			return
		}
		rows(w, `SELECT DISTINCT title AS value FROM jobs WHERE (expires_at IS NULL OR expires_at>now()) AND title ILIKE $1 ESCAPE E'\\' ORDER BY title LIMIT 8`, strings.TrimPrefix(likeLiteral(query), "%"))
	})
}
func createJob(w http.ResponseWriter, r *http.Request, u int64) {
	input, err := parseJobInput(body(w, r))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	defer tx.Rollback()
	// Serialize the check and insert for listings created by the same owner.
	if err = lockApplicationOwner(r.Context(), tx, u); err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	var duplicate bool
	err = tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM jobs WHERE owner_id=$1 AND lower(btrim(title))=lower(btrim($2)) AND lower(btrim(company))=lower(btrim($3)) AND lower(btrim(location))=lower(btrim($4)))`, u, input.Title, input.Company, input.Location).Scan(&duplicate)
	if err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	if duplicate {
		fail(w, 409, "You already posted a listing with this title, company and location. Review your existing listing.")
		return
	}
	_, err = tx.ExecContext(r.Context(), `INSERT INTO jobs(owner_id,title,company,location,description,workplace_type,employment_type,experience_level,salary_min,salary_max,salary_currency,salary_period,skills)
 VALUES($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),$9,$10,NULLIF($11,''),NULLIF($12,''),$13)`, u, input.Title, input.Company, input.Location, input.Description, input.Workplace, input.Employment, input.Experience, input.Min, input.Max, input.Currency, input.Period, pq.Array(input.Skills))
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func nullableString(v sql.NullString) any {
	if !v.Valid {
		return nil
	}
	return v.String
}
func nullableInt(v sql.NullInt64) any {
	if !v.Valid {
		return nil
	}
	return v.Int64
}

type jobRowScanner interface{ Scan(...any) error }

func scanJob(scanner jobRowScanner, extra ...any) (map[string]any, error) {
	var id, owner, version int64
	var title, company, place, description string
	var verified bool
	var workplace, employment, experience, currency, period sql.NullString
	var min, max sql.NullInt64
	var posted sql.NullTime
	var skills pq.StringArray
	fields := []any{&id, &owner, &title, &company, &place, &description, &verified, &workplace, &employment, &experience, &min, &max, &currency, &period, &skills, &posted, &version}
	fields = append(fields, extra...)
	if err := scanner.Scan(fields...); err != nil {
		return nil, err
	}
	var postedValue any
	if posted.Valid {
		postedValue = posted.Time
	}
	return map[string]any{"id": id, "owner_id": owner, "title": title, "company": company, "location": place, "description": description, "verified": verified, "workplace_type": nullableString(workplace), "employment_type": nullableString(employment), "experience_level": nullableString(experience), "salary_min": nullableInt(min), "salary_max": nullableInt(max), "salary_currency": nullableString(currency), "salary_period": nullableString(period), "skills": []string(skills), "posted_at": postedValue, "edit_version": version}, nil
}
func jobSearchArgs(filter jobSearch) []any {
	likeQ, location, company := "", "", ""
	if filter.Q != "" {
		likeQ = likeLiteral(filter.Q)
	}
	if filter.Location != "" {
		location = likeLiteral(filter.Location)
	}
	if filter.Company != "" {
		company = likeLiteral(filter.Company)
	}
	return []any{filter.Q, likeQ, location, company, filter.Workplace, filter.Employment, filter.Experience, filter.Min, filter.Max, filter.Currency, filter.Period, pq.Array(filter.Skills), filter.Days}
}
func searchJobs(w http.ResponseWriter, r *http.Request) {
	filter, err := parseJobSearch(r.URL.Query())
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	args := jobSearchArgs(filter)
	orders := map[string]string{"newest": "j.posted_at DESC NULLS LAST,j.id DESC", "oldest": "j.posted_at ASC NULLS LAST,j.id ASC", "salary_high": "j.salary_max DESC NULLS LAST,j.id DESC", "salary_low": "j.salary_min ASC NULLS LAST,j.id DESC"}
	tx, err := db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		fail(w, 503, "Search temporarily unavailable")
		return
	}
	defer tx.Rollback()
	var total int64
	if err = tx.QueryRowContext(r.Context(), "SELECT count(*)"+jobSearchWhere, args...).Scan(&total); err != nil {
		fail(w, 503, "Search temporarily unavailable")
		return
	}
	query := `SELECT j.id,j.owner_id,j.title,j.company,j.location,j.description,EXISTS(SELECT 1 FROM job_verification_requests v WHERE v.job_id=j.id AND v.status='approved'),j.workplace_type,j.employment_type,j.experience_level,j.salary_min,j.salary_max,j.salary_currency,j.salary_period,j.skills,j.posted_at,j.edit_version` + jobSearchWhere + " ORDER BY " + orders[filter.Sort] + " LIMIT $14 OFFSET $15"
	args = append(args, filter.Size, (filter.Page-1)*filter.Size)
	rs, err := tx.QueryContext(r.Context(), query, args...)
	if err != nil {
		fail(w, 503, "Search temporarily unavailable")
		return
	}
	result := []map[string]any{}
	for rs.Next() {
		var item map[string]any
		item, err = scanJob(rs)
		if err != nil {
			break
		}
		result = append(result, item)
	}
	if err == nil {
		err = rs.Err()
	}
	closeErr := rs.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		fail(w, 503, "Search temporarily unavailable")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 503, "Search temporarily unavailable")
		return
	}
	reply(w, 200, map[string]any{"items": result, "total": total, "page": filter.Page, "page_size": filter.Size})
}
