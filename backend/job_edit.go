package main

import (
	"database/sql"
	"net/http"
	"strconv"

	"github.com/lib/pq"
)

// Updating a listing invalidates prior review decisions in the same transaction.
func editJob(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	input, err := parseJobInput(b)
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
	if err = lockApplicationOwner(r.Context(), tx, u); err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	var jobID, version int64
	var identityChanged bool
	err = tx.QueryRowContext(r.Context(), `SELECT id,edit_version,(lower(btrim(title)),lower(btrim(company)),lower(btrim(location))) IS DISTINCT FROM (lower(btrim($3)),lower(btrim($4)),lower(btrim($5))) FROM jobs WHERE id=$1 AND owner_id=$2 FOR UPDATE`, number(r.PathValue("id")), u, input.Title, input.Company, input.Location).Scan(&jobID, &version, &identityChanged)
	if err == sql.ErrNoRows {
		fail(w, 404, "Listing not found or not permitted")
		return
	}
	if err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	expected, e := strconv.ParseInt(b["edit_version"], 10, 64)
	if e != nil || expected <= 0 {
		fail(w, 400, "Listing version is required; reload before editing")
		return
	}
	if expected != version {
		fail(w, 409, "This listing changed. Reload it before saving.")
		return
	}
	if identityChanged {
		var duplicate bool
		err = tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM jobs WHERE owner_id=$1 AND id<>$2 AND lower(btrim(title))=lower(btrim($3)) AND lower(btrim(company))=lower(btrim($4)) AND lower(btrim(location))=lower(btrim($5)))`, u, jobID, input.Title, input.Company, input.Location).Scan(&duplicate)
		if err != nil {
			fail(w, 503, "Listing temporarily unavailable")
			return
		}
		if duplicate {
			fail(w, 409, "You already posted a listing with this title, company and location. Review your existing listing.")
			return
		}
	}

	result, err := tx.ExecContext(r.Context(), `UPDATE jobs SET title=$3,company=$4,location=$5,description=$6,workplace_type=NULLIF($7,''),employment_type=NULLIF($8,''),experience_level=NULLIF($9,''),salary_min=$10,salary_max=$11,salary_currency=NULLIF($12,''),salary_period=NULLIF($13,''),skills=$14,edit_version=edit_version+1
 WHERE id=$1 AND owner_id=$2 AND (title,company,location,description,workplace_type,employment_type,experience_level,salary_min,salary_max,salary_currency,salary_period,skills)
 IS DISTINCT FROM ($3,$4,$5,$6,NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),$10::bigint,$11::bigint,NULLIF($12,''),NULLIF($13,''),$14::text[])`, jobID, u, input.Title, input.Company, input.Location, input.Description, input.Workplace, input.Employment, input.Experience, input.Min, input.Max, input.Currency, input.Period, pq.Array(input.Skills))
	if err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	changed, err := result.RowsAffected()
	if err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	if changed > 0 {
		_, err = tx.ExecContext(r.Context(), `WITH prior AS (SELECT id,status FROM job_verification_requests WHERE job_id=$1 AND status IN ('pending','approved') FOR UPDATE),
 changed AS (UPDATE job_verification_requests v SET status='revoked',reviewer_id=NULL,review_note='Listing edited; a new review is required.',reviewed_at=now() FROM prior WHERE v.id=prior.id RETURNING v.id,prior.status AS previous_status)
 INSERT INTO job_verification_history(request_id,actor_id,previous_status,new_status,note) SELECT id,$2,previous_status,'revoked','Listing edited; a new review is required.' FROM changed`, jobID, u)
		if err != nil {
			fail(w, 503, "Listing temporarily unavailable")
			return
		}
	}
	if err = tx.Commit(); err != nil {
		fail(w, 503, "Listing temporarily unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
