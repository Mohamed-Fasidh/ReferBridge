package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Revalidate the queued generation and recipient immediately before SMTP.
// SMTP acceptance is external and cannot be made atomic with this check.
func currentInterviewEmail(ctx context.Context, database *sql.DB, recipient string, queueID int64, attempt int, payload string) (bool, time.Time, string, error) {
	var data reminderEmailPayload
	if err := json.Unmarshal([]byte(payload), &data); err != nil || data.InterviewID <= 0 || data.Generation <= 0 {
		return false, time.Time{}, "", errors.New("invalid reminder payload")
	}
	var start time.Time
	var zone string
	err := database.QueryRowContext(ctx, `SELECT i.starts_at,i.time_zone FROM interviews i
 JOIN applications a ON a.id=i.application_id JOIN users u ON u.id=a.user_id
 LEFT JOIN notification_preferences p ON p.user_id=u.id JOIN email_queue q ON q.interview_id=i.id
 WHERE q.id=$1 AND q.attempts=$2 AND q.status='processing' AND q.lease_until>now() AND q.kind='interview_reminder'
 AND q.interview_generation=$3 AND i.id=$4 AND i.reminder_generation=$3 AND i.status='scheduled' AND i.starts_at>now()
 AND u.email=$5 AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL AND COALESCE(p.interview_email,false)`, queueID, attempt, data.Generation, data.InterviewID, recipient).Scan(&start, &zone)
	if err == sql.ErrNoRows {
		return false, time.Time{}, "", nil
	}
	if err != nil {
		return false, time.Time{}, "", err
	}
	return true, start, zone, nil
}
