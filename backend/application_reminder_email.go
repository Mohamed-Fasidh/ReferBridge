package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// SMTP is external: cancellation after this check cannot revoke an accepted message.
func currentApplicationEmail(ctx context.Context, database *sql.DB, recipient string, queueID int64, attempt int, payload string) (bool, error) {
	var data applicationReminderPayload
	if err := json.Unmarshal([]byte(payload), &data); err != nil || data.ApplicationID <= 0 || data.Generation <= 0 {
		return false, errors.New("invalid reminder payload")
	}
	var current bool
	err := database.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM applications a JOIN users u ON u.id=a.user_id LEFT JOIN notification_preferences p ON p.user_id=u.id JOIN email_queue q ON q.application_id=a.id
 WHERE q.id=$1 AND q.attempts=$2 AND q.status='processing' AND q.lease_until>now() AND q.kind='application_reminder' AND q.application_generation=$3 AND a.id=$4 AND a.reminder_generation=$3 AND a.reminder_at<=now()
 AND u.email=$5 AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL AND COALESCE(p.application_email,false))`, queueID, attempt, data.Generation, data.ApplicationID, recipient).Scan(&current)
	return current, err
}
