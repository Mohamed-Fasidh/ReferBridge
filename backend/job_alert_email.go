package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

type jobAlertEmailPayload struct {
	SearchID   int64 `json:"search_id"`
	Generation int64 `json:"generation"`
	Count      int   `json:"count"`
}

func currentJobAlertEmail(ctx context.Context, database *sql.DB, recipient string, id int64, attempt int, payload string) (bool, string, int, error) {
	var data jobAlertEmailPayload
	if err := json.Unmarshal([]byte(payload), &data); err != nil || data.SearchID <= 0 || data.Generation <= 0 || data.Count < 1 || data.Count > 100 {
		return false, "", 0, errors.New("invalid job alert payload")
	}
	var name string
	err := database.QueryRowContext(ctx, `SELECT s.name FROM email_queue q JOIN saved_job_searches s ON s.id=q.saved_search_id JOIN users u ON u.id=s.user_id JOIN notification_preferences p ON p.user_id=u.id WHERE q.id=$1 AND q.attempts=$2 AND q.status='processing' AND q.lease_until>clock_timestamp() AND q.kind='job_alert' AND q.recipient=$3 AND q.saved_search_id=$4 AND q.saved_search_generation=$5 AND s.alert_generation=$5 AND s.alert_frequency<>'off' AND u.email=$3 AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL AND p.job_alert_email`, id, attempt, recipient, data.SearchID, data.Generation).Scan(&name)
	if err == sql.ErrNoRows {
		return false, "", 0, nil
	}
	if err != nil {
		return false, "", 0, err
	}
	return true, name, data.Count, nil
}
func sendJobAlert(email, name string, count int) error {
	return sendMail(email, "ReferBridge job alert", fmt.Sprintf("%d opportunities match your saved search %q. Sign in to run the search and review them.", count, name))
}
