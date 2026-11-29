package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"strconv"
	"strings"
)

// All pair mutations take the same user-row lock order before checking blocks.
func lockUserPair(ctx context.Context, tx *sql.Tx, a, b int64) error {
	rs, err := tx.QueryContext(ctx, "SELECT id FROM users WHERE id IN ($1,$2) ORDER BY id FOR UPDATE", a, b)
	if err != nil {
		return err
	}
	count := 0
	for rs.Next() {
		var id int64
		if err = rs.Scan(&id); err != nil {
			break
		}
		count++
	}
	if err == nil {
		err = rs.Err()
	}
	closeErr := rs.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if count != 2 {
		return sql.ErrNoRows
	}
	return nil
}
func blockedPair(ctx context.Context, tx *sql.Tx, a, b int64) (bool, error) {
	var blocked bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM user_blocks WHERE (blocker_id=$1 AND blocked_id=$2) OR (blocker_id=$2 AND blocked_id=$1))", a, b).Scan(&blocked)
	return blocked, err
}

// Called after locking both accounts so session revocation and deletion
// cannot complete between authorization and the pair mutation.
func activePairActor(w http.ResponseWriter, r *http.Request, tx *sql.Tx, actor int64) bool {
	var active bool
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM users u JOIN sessions s ON s.user_id=u.id
 WHERE u.id=$1 AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL AND u.deleted_at IS NULL
 AND s.token=$2 AND s.expires>clock_timestamp())`, actor, tokenDigest(token)).Scan(&active)
	if err != nil {
		fail(w, 503, "Request temporarily unavailable")
		return false
	}
	if !active {
		fail(w, 401, "Sign in required")
		return false
	}
	return true
}

func activePairPeer(w http.ResponseWriter, r *http.Request, tx *sql.Tx, peer int64) bool {
	var active bool
	err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL)`, peer).Scan(&active)
	if err != nil {
		fail(w, 503, "Request temporarily unavailable")
		return false
	}
	if !active {
		fail(w, 404, "Record not found or not permitted")
		return false
	}
	return true
}
func networkingRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/connections", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		company := strings.TrimSpace(r.URL.Query().Get("company"))
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		if len(company) > 200 || len(name) > 200 {
			fail(w, 400, "Search filter is too long")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		rows(w, `WITH own_skills AS (SELECT DISTINCT lower(btrim(skill)) AS skill FROM users me CROSS JOIN LATERAL regexp_split_to_table(me.skills,',') AS skill WHERE me.id=$1 AND btrim(skill)<>'')
   SELECT people.id,people.display_name,people.skills,COALESCE(j.company,'') AS company,matching.matched_count,matching.matched_skills FROM users people
   LEFT JOIN LATERAL (SELECT company FROM jobs WHERE owner_id=people.id AND company ILIKE $2 ESCAPE E'\\' ORDER BY id DESC LIMIT 1) j ON true
   CROSS JOIN LATERAL (SELECT count(*) AS matched_count,COALESCE(string_agg(s.skill,', ' ORDER BY s.skill),'') AS matched_skills FROM
    (SELECT DISTINCT lower(btrim(piece)) AS skill FROM regexp_split_to_table(people.skills,',') AS piece WHERE btrim(piece)<>'' AND lower(btrim(piece)) IN (SELECT skill FROM own_skills)) s) matching
   WHERE people.id<>$1 AND people.profile_visibility='members' AND people.display_name<>'' AND people.email_verified_at IS NOT NULL AND people.suspended_at IS NULL
   AND ($3='' OR j.company IS NOT NULL) AND people.display_name ILIKE $4 ESCAPE E'\\' AND NOT EXISTS(SELECT 1 FROM user_blocks b WHERE (b.blocker_id=$1 AND b.blocked_id=people.id) OR (b.blocker_id=people.id AND b.blocked_id=$1))
   ORDER BY matching.matched_count DESC,people.display_name,people.id LIMIT 100`, u, likeLiteral(company), company, likeLiteral(name))
	}))
	m.HandleFunc("GET /api/people/{id}", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		w.Header().Set("Cache-Control", "no-store")
		rows(w, `SELECT p.id,p.display_name,p.skills,p.bio,p.work_experience,p.education,p.professional_links FROM users p WHERE p.id=$2 AND p.email_verified_at IS NOT NULL AND p.suspended_at IS NULL
   AND (p.id=$1 OR p.profile_visibility='members' OR (p.profile_visibility='connections' AND EXISTS(SELECT 1 FROM professional_connections c WHERE c.status='accepted' AND c.pair_low=LEAST($1,p.id) AND c.pair_high=GREATEST($1,p.id))))
   AND NOT EXISTS(SELECT 1 FROM user_blocks b WHERE (b.blocker_id=$1 AND b.blocked_id=p.id) OR (b.blocker_id=p.id AND b.blocked_id=$1))`, u, number(r.PathValue("id")))
	}))
	m.HandleFunc("GET /api/connections/requests", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		rows(w, `SELECT c.id,c.status,(c.recipient_id=$1) AS incoming,c.created_at,c.updated_at,other.id AS other_user_id,other.display_name
   FROM professional_connections c JOIN users other ON other.id=CASE WHEN c.requester_id=$1 THEN c.recipient_id ELSE c.requester_id END
   WHERE (c.requester_id=$1 OR c.recipient_id=$1) AND NOT EXISTS(SELECT 1 FROM user_blocks b WHERE (b.blocker_id=c.requester_id AND b.blocked_id=c.recipient_id) OR (b.blocker_id=c.recipient_id AND b.blocked_id=c.requester_id)) ORDER BY c.id DESC LIMIT 100`, u)
	}))
	m.HandleFunc("POST /api/connections/requests", protected(requestConnection))
	m.HandleFunc("PATCH /api/connections/requests/{id}", protected(decideConnection))
	m.HandleFunc("DELETE /api/connections/{id}", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		change(w, "DELETE FROM professional_connections WHERE id=$1 AND status='accepted' AND (requester_id=$2 OR recipient_id=$2)", number(r.PathValue("id")), u)
	}))
	m.HandleFunc("GET /api/blocks", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		rows(w, "SELECT b.blocked_id AS id,u.display_name,b.created_at FROM user_blocks b JOIN users u ON u.id=b.blocked_id WHERE b.blocker_id=$1 ORDER BY b.created_at DESC LIMIT 100", u)
	}))
	m.HandleFunc("POST /api/users/{id}/block", protected(blockUser))
	m.HandleFunc("DELETE /api/users/{id}/block", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		target := number(r.PathValue("id"))
		if target <= 0 || target == u {
			fail(w, 400, "Invalid user")
			return
		}
		if _, err := db.ExecContext(r.Context(), "DELETE FROM user_blocks WHERE blocker_id=$1 AND blocked_id=$2", u, target); err != nil {
			fail(w, 503, "Block settings unavailable")
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
	}))
}
func requestConnection(w http.ResponseWriter, r *http.Request, u int64) {
	target, err := strconv.ParseInt(body(w, r)["user_id"], 10, 64)
	if err != nil || target <= 0 || target == u {
		fail(w, 400, "Invalid user")
		return
	}
	allowed, err := consumeAuthRate(r.Context(), db, "connection-request", strconv.FormatInt(u, 10), 20, 3600)
	if err != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	if !allowed {
		fail(w, 429, "Too many requests; try again later")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	defer tx.Rollback()
	err = lockUserPair(r.Context(), tx, u, target)
	if err == sql.ErrNoRows {
		fail(w, 404, "Profile unavailable")
		return
	}
	if err != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	if !activePairActor(w, r, tx, u) {
		return
	}
	blocked, err := blockedPair(r.Context(), tx, u, target)
	if err != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	if blocked {
		fail(w, 404, "Profile unavailable")
		return
	}
	var eligible bool
	err = tx.QueryRowContext(r.Context(), "SELECT profile_visibility='members' AND display_name<>'' AND email_verified_at IS NOT NULL AND suspended_at IS NULL FROM users WHERE id=$1", target).Scan(&eligible)
	if err != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	if !eligible {
		fail(w, 404, "Profile unavailable")
		return
	}
	var id int64
	err = tx.QueryRowContext(r.Context(), `INSERT INTO professional_connections(requester_id,recipient_id) VALUES($1,$2)
 ON CONFLICT(pair_low,pair_high) DO UPDATE SET requester_id=EXCLUDED.requester_id,recipient_id=EXCLUDED.recipient_id,status='pending',generation=professional_connections.generation+1,updated_at=now()
 WHERE professional_connections.status='rejected' AND professional_connections.updated_at<now()-interval '7 days' RETURNING id`, u, target).Scan(&id)
	if err == sql.ErrNoRows {
		fail(w, 409, "A connection exists or the retry cooldown has not expired")
		return
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	reply(w, 200, map[string]int64{"id": id})
}
func decideConnection(w http.ResponseWriter, r *http.Request, u int64) {
	status := body(w, r)["status"]
	if status != "accepted" && status != "rejected" {
		fail(w, 400, "Invalid decision")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	defer tx.Rollback()
	id := number(r.PathValue("id"))
	var requester int64
	err = tx.QueryRowContext(r.Context(), "SELECT requester_id FROM professional_connections WHERE id=$1 AND recipient_id=$2 AND status='pending'", id, u).Scan(&requester)
	if err == sql.ErrNoRows {
		fail(w, 404, "Request not found")
		return
	}
	if err != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	err = lockUserPair(r.Context(), tx, u, requester)
	if err == sql.ErrNoRows {
		fail(w, 404, "Request not found")
		return
	}
	if err != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	if !activePairActor(w, r, tx, u) {
		return
	}
	if !activePairPeer(w, r, tx, requester) {
		return
	}
	blocked, err := blockedPair(r.Context(), tx, u, requester)
	if err != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	if blocked {
		fail(w, 404, "Request not found")
		return
	}
	result, err := tx.ExecContext(r.Context(), "UPDATE professional_connections SET status=$1,updated_at=now() WHERE id=$2 AND recipient_id=$3 AND status='pending'", status, id, u)
	if err != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	if n == 0 {
		fail(w, 404, "Request not found")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 503, "Connections unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func blockUser(w http.ResponseWriter, r *http.Request, u int64) {
	target := number(r.PathValue("id"))
	if target <= 0 || target == u {
		fail(w, 400, "Invalid user")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Block settings unavailable")
		return
	}
	defer tx.Rollback()
	err = lockUserPair(r.Context(), tx, u, target)
	if err == sql.ErrNoRows {
		reply(w, 200, map[string]bool{"ok": true})
		return
	}
	if err != nil {
		fail(w, 503, "Block settings unavailable")
		return
	}
	if !activePairActor(w, r, tx, u) {
		return
	}
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO user_blocks(blocker_id,blocked_id) VALUES($1,$2) ON CONFLICT DO NOTHING", u, target); err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM professional_connections WHERE pair_low=LEAST($1::bigint,$2::bigint) AND pair_high=GREATEST($1::bigint,$2::bigint)", u, target)
	}
	if err != nil {
		log.Printf("block-user transaction failed: %v", err)
		fail(w, 503, "Block settings unavailable")
		return
	}
	if err = tx.Commit(); err != nil {
		log.Printf("block-user transaction commit failed: %v", err)
		fail(w, 503, "Block settings unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
