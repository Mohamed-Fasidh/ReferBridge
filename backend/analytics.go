package main

import (
	"net/http"
	"time"
)

func analyticsRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/analytics/applications", protected(applicationAnalytics))
}
func percent(numerator, denominator int64) any {
	if denominator == 0 {
		return nil
	}
	return float64(numerator) * 100 / float64(denominator)
}
func applicationAnalytics(w http.ResponseWriter, r *http.Request, u int64) {
	from, err := time.Parse("2006-01-02", r.URL.Query().Get("from"))
	if err != nil || from.Year() < 1 {
		fail(w, 400, "Enter a valid start date")
		return
	}
	to, err := time.Parse("2006-01-02", r.URL.Query().Get("to"))
	if err != nil || to.Year() < 1 || to.Before(from) || to.Year() > 9998 || to.Sub(from) > 3660*24*time.Hour {
		fail(w, 400, "Enter a valid date range of at most 3661 days")
		return
	}
	end := to.AddDate(0, 0, 1)
	var total, applied, interviewed, converted, closed, legacy int64
	err = db.QueryRowContext(r.Context(), `WITH cohort AS (
  SELECT a.id,a.status,
   EXISTS(SELECT 1 FROM application_status_history h WHERE h.application_id=a.id AND h.status='applied') AS applied,
   EXISTS(SELECT 1 FROM application_status_history h WHERE h.application_id=a.id AND h.status='interview') AS interviewed,
   EXISTS(SELECT 1 FROM application_status_history h JOIN application_status_history i ON i.application_id=h.application_id AND i.status='interview' AND i.id>h.id WHERE h.application_id=a.id AND h.status='applied') AS converted
  FROM applications a WHERE a.user_id=$1 AND a.created_at_known AND a.created_at >= $2 AND a.created_at < $3
 ) SELECT count(*),count(*) FILTER(WHERE applied),count(*) FILTER(WHERE interviewed),count(*) FILTER(WHERE converted),count(*) FILTER(WHERE status='closed'),
 (SELECT count(*) FROM applications WHERE user_id=$1 AND NOT created_at_known) FROM cohort`, u, from, end).Scan(&total, &applied, &interviewed, &converted, &closed, &legacy)
	if err != nil {
		fail(w, 503, "Analytics temporarily unavailable")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	reply(w, 200, map[string]any{"from": from.Format("2006-01-02"), "to": to.Format("2006-01-02"), "applications": total, "reached_applied": applied, "reached_interview": interviewed, "applied_then_interview": converted, "currently_closed": closed, "legacy_excluded": legacy, "application_rate": percent(applied, total), "interview_rate": percent(converted, applied)})
}
