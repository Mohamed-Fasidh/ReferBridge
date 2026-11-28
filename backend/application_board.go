package main

import (
	"database/sql"
	"net/http"
	"strconv"
)

// The owner's user row serializes board mutations across concurrent sessions.
func moveApplication(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	target := b["status"]
	if target != "saved" && target != "applied" && target != "interview" && target != "closed" {
		fail(w, 400, "Invalid status")
		return
	}
	id := number(r.PathValue("id"))
	var before int64
	if b["before_id"] != "" {
		var err error
		before, err = strconv.ParseInt(b["before_id"], 10, 64)
		if err != nil || before <= 0 || before == id {
			fail(w, 400, "Invalid insertion point")
			return
		}
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Board temporarily unavailable")
		return
	}
	defer tx.Rollback()
	if err = lockApplicationOwner(r.Context(), tx, u); err != nil {
		fail(w, 503, "Board temporarily unavailable")
		return
	}
	var current string
	err = tx.QueryRowContext(r.Context(), "SELECT status FROM applications WHERE id=$1 AND user_id=$2 FOR UPDATE", id, u).Scan(&current)
	if err == sql.ErrNoRows {
		fail(w, 404, "Application not found")
		return
	}
	if err != nil {
		fail(w, 503, "Board temporarily unavailable")
		return
	}
	rs, err := tx.QueryContext(r.Context(), "SELECT id FROM applications WHERE user_id=$1 AND status=$2 AND id<>$3 ORDER BY board_position,id FOR UPDATE", u, target, id)
	if err != nil {
		fail(w, 503, "Board temporarily unavailable")
		return
	}
	ordered := []int64{}
	found := before == 0
	for rs.Next() {
		var item int64
		if err = rs.Scan(&item); err != nil {
			break
		}
		if item == before {
			ordered = append(ordered, id)
			found = true
		}
		ordered = append(ordered, item)
	}
	if err == nil {
		err = rs.Err()
	}
	closeErr := rs.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		fail(w, 503, "Board temporarily unavailable")
		return
	}
	if !found {
		fail(w, 404, "Insertion point not found")
		return
	}
	if before == 0 {
		ordered = append(ordered, id)
	}
	if _, err = tx.ExecContext(r.Context(), "UPDATE applications SET status=$1,updated_at=now() WHERE id=$2 AND user_id=$3", target, id, u); err != nil {
		fail(w, 503, "Board temporarily unavailable")
		return
	}
	for index, item := range ordered {
		if _, err = tx.ExecContext(r.Context(), "UPDATE applications SET board_position=$1 WHERE id=$2 AND user_id=$3", index+1, item, u); err != nil {
			fail(w, 503, "Board temporarily unavailable")
			return
		}
	}
	if err = tx.Commit(); err != nil {
		fail(w, 503, "Board temporarily unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
