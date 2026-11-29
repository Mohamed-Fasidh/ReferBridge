package main

import (
	"net/http"
	"os"
	"strconv"
)

func notificationRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/notifications", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		limit := 20
		before := int64(0)
		var err error
		if raw := r.URL.Query().Get("limit"); raw != "" {
			limit, err = strconv.Atoi(raw)
			if err != nil || limit < 1 || limit > 50 {
				fail(w, 400, "Invalid page size")
				return
			}
		}
		if raw := r.URL.Query().Get("before"); raw != "" {
			before, err = strconv.ParseInt(raw, 10, 64)
			if err != nil || before <= 0 {
				fail(w, 400, "Invalid cursor")
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		rows(w, `SELECT id,kind,title,body,created_at,read_at,obsolete_at,saved_search_id FROM notifications WHERE user_id=$1 AND ($2=0 OR id<$2) ORDER BY id DESC LIMIT $3`, u, before, limit)
	}))
	m.HandleFunc("GET /api/notifications/unread-count", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		w.Header().Set("Cache-Control", "no-store")
		rows(w, "SELECT count(*) AS count FROM notifications WHERE user_id=$1 AND read_at IS NULL", u)
	}))
	m.HandleFunc("POST /api/notifications/read-all", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		if _, err := db.ExecContext(r.Context(), "UPDATE notifications SET read_at=now() WHERE user_id=$1 AND read_at IS NULL", u); err != nil {
			fail(w, 503, "Notifications unavailable")
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
	}))
	m.HandleFunc("PATCH /api/notifications/{id}/read", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		change(w, "UPDATE notifications SET read_at=COALESCE(read_at,now()) WHERE id=$1 AND user_id=$2", number(r.PathValue("id")), u)
	}))
	m.HandleFunc("DELETE /api/notifications/{id}", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		change(w, "DELETE FROM notifications WHERE id=$1 AND user_id=$2", number(r.PathValue("id")), u)
	}))
	m.HandleFunc("GET /api/notification-preferences", protected(func(w http.ResponseWriter, r *http.Request, u int64) {
		w.Header().Set("Cache-Control", "no-store")
		rows(w, `SELECT COALESCE(p.referral_in_app,true) AS referral_in_app,COALESCE(p.message_in_app,true) AS message_in_app,COALESCE(p.referral_email,false) AS referral_email,COALESCE(p.message_email,false) AS message_email,COALESCE(p.interview_in_app,true) AS interview_in_app,COALESCE(p.interview_email,false) AS interview_email,COALESCE(p.connection_in_app,true) AS connection_in_app,COALESCE(p.application_in_app,true) AS application_in_app,COALESCE(p.application_email,false) AS application_email,COALESCE(p.job_alert_email,false) AS job_alert_email FROM users u LEFT JOIN notification_preferences p ON p.user_id=u.id WHERE u.id=$1`, u)
	}))
	m.HandleFunc("PATCH /api/notification-preferences", protected(updateNotificationPreferences))
}
func updateNotificationPreferences(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	if len(b) == 0 {
		fail(w, 400, "No preferences supplied")
		return
	}
	var referral, message, interview, emailOpt, connection, application, applicationEmail, jobAlertEmail any
	var referralEmail, messageEmail any
	for key, value := range b {
		if value != "true" && value != "false" {
			fail(w, 400, "Invalid preference")
			return
		}
		switch key {
		case "referral_in_app":
			referral = value == "true"
		case "message_in_app":
			message = value == "true"
		case "referral_email":
			referralEmail = value == "true"
		case "message_email":
			messageEmail = value == "true"
		case "interview_in_app":
			interview = value == "true"
		case "interview_email":
			emailOpt = value == "true"
		case "connection_in_app":
			connection = value == "true"
		case "application_in_app":
			application = value == "true"
		case "application_email":
			applicationEmail = value == "true"
		case "job_alert_email":
			jobAlertEmail = value == "true"
		default:
			fail(w, 400, "Invalid preference")
			return
		}
	}
	if jobAlertEmail != nil && jobAlertEmail.(bool) && os.Getenv("ENABLE_JOB_ALERT_SCANNER") != "true" {
		fail(w, 503, "Job alerts are unavailable")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Preferences unavailable")
		return
	}
	defer tx.Rollback()
	// Share user-row lock ordering with the reminder worker and application mutations.
	if err = lockApplicationOwner(r.Context(), tx, u); err != nil {
		fail(w, 503, "Preferences unavailable")
		return
	}
	_, err = tx.ExecContext(r.Context(), `INSERT INTO notification_preferences(user_id,referral_in_app,message_in_app,interview_in_app,interview_email,connection_in_app,application_in_app,application_email,job_alert_email) VALUES($1,COALESCE($2::boolean,true),COALESCE($3::boolean,true),COALESCE($4::boolean,true),COALESCE($5::boolean,false),COALESCE($6::boolean,true),COALESCE($7::boolean,true),COALESCE($8::boolean,false),COALESCE($9::boolean,false))
 ON CONFLICT(user_id) DO UPDATE SET referral_in_app=COALESCE($2::boolean,notification_preferences.referral_in_app),message_in_app=COALESCE($3::boolean,notification_preferences.message_in_app),interview_in_app=COALESCE($4::boolean,notification_preferences.interview_in_app),interview_email=COALESCE($5::boolean,notification_preferences.interview_email),connection_in_app=COALESCE($6::boolean,notification_preferences.connection_in_app),application_in_app=COALESCE($7::boolean,notification_preferences.application_in_app),application_email=COALESCE($8::boolean,notification_preferences.application_email),job_alert_email=COALESCE($9::boolean,notification_preferences.job_alert_email)`, u, referral, message, interview, emailOpt, connection, application, applicationEmail, jobAlertEmail)
	if err != nil {
		fail(w, 503, "Preferences unavailable")
		return
	}
	_, err = tx.ExecContext(r.Context(), `UPDATE notification_preferences SET referral_email=COALESCE($2::boolean,referral_email),message_email=COALESCE($3::boolean,message_email) WHERE user_id=$1`, u, referralEmail, messageEmail)
	if err == nil && referralEmail != nil && !referralEmail.(bool) {
		_, err = tx.ExecContext(r.Context(), `UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE kind='referral_event' AND status='pending' AND referral_message_id IS NULL AND recipient=(SELECT email FROM users WHERE id=$1)`, u)
	}
	if err == nil && messageEmail != nil && !messageEmail.(bool) {
		_, err = tx.ExecContext(r.Context(), `UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE kind='referral_event' AND status='pending' AND referral_message_id IS NOT NULL AND recipient=(SELECT email FROM users WHERE id=$1)`, u)
	}
	if err != nil {
		fail(w, 503, "Preferences unavailable")
		return
	}
	if emailOpt != nil && !emailOpt.(bool) {
		_, err = tx.ExecContext(r.Context(), `WITH cancelled AS (UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE kind='interview_reminder' AND status='pending' AND recipient=(SELECT email FROM users WHERE id=$1) RETURNING id) DELETE FROM interview_email_reminder_deliveries WHERE email_queue_id IN (SELECT id FROM cancelled)`, u)
	}
	if err == nil && applicationEmail != nil && !applicationEmail.(bool) {
		_, err = tx.ExecContext(r.Context(), `WITH cancelled AS (UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE kind='application_reminder' AND status='pending' AND application_id IN (SELECT id FROM applications WHERE user_id=$1) RETURNING id) DELETE FROM application_email_reminder_deliveries WHERE email_queue_id IN (SELECT id FROM cancelled)`, u)
	}
	if err == nil && jobAlertEmail != nil && !jobAlertEmail.(bool) {
		_, err = tx.ExecContext(r.Context(), `UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE kind='job_alert' AND status='pending' AND saved_search_id IN (SELECT id FROM saved_job_searches WHERE user_id=$1)`, u)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Preferences unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
