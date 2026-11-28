package main

import (
	"net/http"

	"github.com/lib/pq"
)

func recommendedJobs(w http.ResponseWriter, r *http.Request, u int64) {
	var rawSkills string
	if err := db.QueryRowContext(r.Context(), "SELECT skills FROM users WHERE id=$1", u).Scan(&rawSkills); err != nil {
		fail(w, 503, "Recommendations unavailable")
		return
	}
	skills, err := skillsList(rawSkills)
	if err != nil {
		fail(w, 400, "Use up to 20 non-empty comma-separated skills in your profile")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if len(skills) == 0 {
		reply(w, 200, map[string]any{"items": []any{}, "needs_skills": true})
		return
	}
	rs, err := db.QueryContext(r.Context(), `WITH candidates AS (
 SELECT j.*, ARRAY(SELECT DISTINCT listed.skill FROM unnest(j.skills) AS listed(skill) WHERE listed.skill=ANY($2::text[]) ORDER BY listed.skill) AS matched_skills,
 (SELECT count(DISTINCT listed.skill) FROM unnest(j.skills) AS listed(skill) WHERE listed.skill<>'') AS listed_skill_count
 FROM jobs j WHERE (j.expires_at IS NULL OR j.expires_at>now()) AND j.owner_id<>$1 AND j.skills && $2::text[] AND NOT EXISTS(SELECT 1 FROM applications a WHERE a.user_id=$1 AND a.job_id=j.id)
 ) SELECT c.id,c.owner_id,c.title,c.company,c.location,c.description,EXISTS(SELECT 1 FROM job_verification_requests v WHERE v.job_id=c.id AND v.status='approved'),c.workplace_type,c.employment_type,c.experience_level,c.salary_min,c.salary_max,c.salary_currency,c.salary_period,c.skills,c.posted_at,c.edit_version,c.matched_skills,c.listed_skill_count
 FROM candidates c ORDER BY cardinality(c.matched_skills)::numeric/NULLIF(c.listed_skill_count,0) DESC NULLS LAST,cardinality(c.matched_skills) DESC,c.posted_at DESC NULLS LAST,c.id DESC LIMIT 30`, u, pq.Array(skills))
	if err != nil {
		fail(w, 503, "Recommendations unavailable")
		return
	}
	defer rs.Close()
	result := []map[string]any{}
	for rs.Next() {
		var matched pq.StringArray
		var listedCount int64
		var item map[string]any
		item, err = scanJob(rs, &matched, &listedCount)
		if err != nil {
			break
		}
		item["matched_skills"] = []string(matched)
		item["listed_skill_count"] = listedCount
		result = append(result, item)
	}
	if err == nil {
		err = rs.Err()
	}
	if err != nil {
		fail(w, 503, "Recommendations unavailable")
		return
	}
	reply(w, 200, map[string]any{"items": result, "needs_skills": false})
}
