package main

import (
	"net/http"
	"os"
)

// The switch must also be set on the worker for scheduled delivery.
func configureJobAlert(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	frequency, ok := b["frequency"]
	if !ok || len(b) != 1 || (frequency != "off" && frequency != "daily" && frequency != "weekly") {
		fail(w, 400, "Choose off, daily, or weekly")
		return
	}
	if frequency != "off" && os.Getenv("ENABLE_JOB_ALERT_SCANNER") != "true" {
		fail(w, 503, "Job alerts are unavailable")
		return
	}
	id := number(r.PathValue("id"))
	if id <= 0 {
		fail(w, 400, "Invalid saved search")
		return
	}
	result, err := db.ExecContext(r.Context(), `UPDATE saved_job_searches SET alert_generation=CASE WHEN alert_frequency<>$1 THEN alert_generation+1 ELSE alert_generation END,alert_retry_at=CASE WHEN alert_frequency<>$1 THEN NULL ELSE alert_retry_at END,alert_failures=CASE WHEN alert_frequency<>$1 THEN 0 ELSE alert_failures END,alert_next_at=CASE WHEN alert_frequency=$1 THEN alert_next_at WHEN $1='off' THEN NULL WHEN $1='daily' THEN clock_timestamp()+interval '1 day' ELSE clock_timestamp()+interval '7 days' END,alert_frequency=$1 WHERE id=$2 AND user_id=$3`, frequency, id, u)
	if err != nil {
		fail(w, 503, "Alert settings unavailable")
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		fail(w, 503, "Alert settings unavailable")
		return
	}
	if n == 0 {
		fail(w, 404, "Saved search not found")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
