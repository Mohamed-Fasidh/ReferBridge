package main

import "net/http"

// Aggregate operational state only: no recipient, payload or message detail.
func emailQueueStats(w http.ResponseWriter, r *http.Request, u int64) {
	w.Header().Set("Cache-Control", "no-store")
	rows(w, `SELECT status,count(*) AS count,min(created_at) AS oldest_created_at FROM email_queue WHERE status IN ('pending','processing','dead') GROUP BY status ORDER BY status`)
}
