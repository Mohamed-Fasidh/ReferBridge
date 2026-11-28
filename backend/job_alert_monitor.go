package main

import "net/http"

// Operational counts only; search filters, user details and job content are
// deliberately excluded. This is not evidence that the worker is running.
func jobAlertStats(w http.ResponseWriter, r *http.Request, u int64) {
	w.Header().Set("Cache-Control", "no-store")
	rows(w, `SELECT count(*) FILTER(WHERE s.alert_frequency<>'off') AS enabled,
  count(*) FILTER(WHERE s.alert_frequency<>'off' AND s.alert_next_at<=clock_timestamp()) AS due,
  count(*) FILTER(WHERE s.alert_frequency<>'off' AND s.alert_next_at<=clock_timestamp() AND (s.alert_retry_at IS NULL OR s.alert_retry_at<=clock_timestamp()) AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL) AS eligible_due,
  count(*) FILTER(WHERE s.alert_frequency<>'off' AND s.alert_retry_at>clock_timestamp()) AS deferred,
  count(*) FILTER(WHERE s.alert_frequency<>'off' AND s.alert_failures>0) AS failing
  FROM saved_job_searches s JOIN users u ON u.id=s.user_id`)
}
