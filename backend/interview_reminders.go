package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

type dueInterview struct{ id, userID int64 }
type reminderEmailPayload struct {
	InterviewID int64 `json:"interview_id"`
	Generation  int64 `json:"generation"`
}

// Candidate selection is advisory; each event is rechecked under user then
// interview locks, and each channel has its own durable delivery record.
func processInterviewReminders(ctx context.Context, database *sql.DB) error {
	rs, err := database.QueryContext(ctx, `SELECT i.id,a.user_id FROM interviews i
 JOIN applications a ON a.id=i.application_id JOIN users u ON u.id=a.user_id
 LEFT JOIN notification_preferences p ON p.user_id=u.id
 WHERE i.status='scheduled' AND i.starts_at>now() AND i.starts_at<=now()+interval '24 hours'
 AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL AND (
 (COALESCE(p.interview_in_app,true) AND NOT EXISTS(SELECT 1 FROM interview_reminder_deliveries d WHERE d.interview_id=i.id AND d.generation=i.reminder_generation)) OR
 (COALESCE(p.interview_email,false) AND NOT EXISTS(SELECT 1 FROM interview_email_reminder_deliveries d WHERE d.interview_id=i.id AND d.generation=i.reminder_generation)))
 ORDER BY i.starts_at,i.id LIMIT 25`)
	if err != nil {
		return err
	}
	due := []dueInterview{}
	for rs.Next() {
		var item dueInterview
		if err = rs.Scan(&item.id, &item.userID); err != nil {
			break
		}
		due = append(due, item)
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
	for _, item := range due {
		if err = deliverInterviewReminder(ctx, database, item); err != nil {
			return err
		}
	}
	return nil
}
func deliverInterviewReminder(ctx context.Context, database *sql.DB, item dueInterview) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner int64
	var email string
	err = tx.QueryRowContext(ctx, "SELECT id,email FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL FOR UPDATE", item.userID).Scan(&owner, &email)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	var start time.Time
	var generation int64
	var inApp, emailEnabled bool
	err = tx.QueryRowContext(ctx, `SELECT i.starts_at,i.reminder_generation,COALESCE(p.interview_in_app,true),COALESCE(p.interview_email,false)
 FROM interviews i JOIN applications a ON a.id=i.application_id LEFT JOIN notification_preferences p ON p.user_id=a.user_id
 WHERE i.id=$1 AND a.user_id=$2 AND i.status='scheduled' AND i.starts_at>now() AND i.starts_at<=now()+interval '24 hours'
 FOR UPDATE OF i`, item.id, owner).Scan(&start, &generation, &inApp, &emailEnabled)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if inApp {
		var deliveryID int64
		err = tx.QueryRowContext(ctx, `INSERT INTO interview_reminder_deliveries(interview_id,starts_at,generation) VALUES($1,$2,$3) ON CONFLICT(interview_id,generation) DO NOTHING RETURNING id`, item.id, start, generation).Scan(&deliveryID)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if err == nil {
			var notificationID int64
			err = tx.QueryRowContext(ctx, `INSERT INTO notifications(user_id,kind,title,body,dedupe_key,interview_id) VALUES($1,'interview','Upcoming interview','An interview is scheduled within 24 hours. Check your interviews for current details.',$2,$3) RETURNING id`, owner, fmt.Sprintf("interview-reminder:%d", deliveryID), item.id).Scan(&notificationID)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE interview_reminder_deliveries SET notification_id=$1 WHERE id=$2", notificationID, deliveryID); err != nil {
				return err
			}
		}
	}
	if emailEnabled {
		var deliveryID int64
		err = tx.QueryRowContext(ctx, `INSERT INTO interview_email_reminder_deliveries(interview_id,generation) VALUES($1,$2) ON CONFLICT(interview_id,generation) DO NOTHING RETURNING id`, item.id, generation).Scan(&deliveryID)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if err == nil {
			key, e := queueKey()
			if e != nil {
				return e
			}
			payload, e := json.Marshal(reminderEmailPayload{InterviewID: item.id, Generation: generation})
			if e != nil {
				return e
			}
			encrypted, e := seal(key, string(payload))
			if e != nil {
				return e
			}
			var queueID int64
			err = tx.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload,interview_id,interview_generation) VALUES('interview_reminder',$1,$2,$3,$4) RETURNING id`, email, encrypted, item.id, generation).Scan(&queueID)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE interview_email_reminder_deliveries SET email_queue_id=$1 WHERE id=$2", queueID, deliveryID); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
