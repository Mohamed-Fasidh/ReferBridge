package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type dueApplicationReminder struct{ id, owner int64 }
type applicationReminderPayload struct {
	ApplicationID int64 `json:"application_id"`
	Generation    int64 `json:"generation"`
}

func setApplicationReminder(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	if len(b) != 1 {
		fail(w, 400, "Provide a reminder time")
		return
	}
	raw, ok := b["reminder_at"]
	if !ok {
		fail(w, 400, "Provide a reminder time")
		return
	}
	var value any
	if raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil || !t.After(time.Now()) || t.After(time.Now().AddDate(5, 0, 0)) {
			fail(w, 400, "Choose a future reminder time within five years")
			return
		}
		value = t.UTC()
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Reminder unavailable")
		return
	}
	defer tx.Rollback()
	if err = lockApplicationOwner(r.Context(), tx, u); err != nil {
		fail(w, 503, "Reminder unavailable")
		return
	}
	result, err := tx.ExecContext(r.Context(), "UPDATE applications SET reminder_at=$1,updated_at=now() WHERE id=$2 AND user_id=$3", value, number(r.PathValue("id")), u)
	if err != nil {
		fail(w, 503, "Reminder unavailable")
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		fail(w, 503, "Reminder unavailable")
		return
	}
	if n == 0 {
		fail(w, 404, "Application not found")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 503, "Reminder unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func processApplicationReminders(ctx context.Context, database *sql.DB) error {
	rs, err := database.QueryContext(ctx, `SELECT a.id,a.user_id FROM applications a JOIN users u ON u.id=a.user_id LEFT JOIN notification_preferences p ON p.user_id=u.id
 WHERE a.reminder_at<=now() AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL AND ((COALESCE(p.application_in_app,true) AND a.reminder_generation>a.reminder_delivered_generation) OR (COALESCE(p.application_email,false) AND NOT EXISTS(SELECT 1 FROM application_email_reminder_deliveries d WHERE d.application_id=a.id AND d.generation=a.reminder_generation)))
 ORDER BY a.reminder_at,a.id LIMIT 25`)
	if err != nil {
		return err
	}
	due := []dueApplicationReminder{}
	for rs.Next() {
		var item dueApplicationReminder
		if err = rs.Scan(&item.id, &item.owner); err != nil {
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
		if err = deliverApplicationReminder(ctx, database, item); err != nil {
			return err
		}
	}
	return nil
}
func deliverApplicationReminder(ctx context.Context, database *sql.DB, item dueApplicationReminder) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner int64
	var email string
	err = tx.QueryRowContext(ctx, "SELECT id,email FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL FOR UPDATE", item.owner).Scan(&owner, &email)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	var generation, delivered int64
	var inApp, emailEnabled bool
	err = tx.QueryRowContext(ctx, `SELECT a.reminder_generation,a.reminder_delivered_generation,COALESCE(p.application_in_app,true),COALESCE(p.application_email,false) FROM applications a LEFT JOIN notification_preferences p ON p.user_id=a.user_id WHERE a.id=$1 AND a.user_id=$2 AND a.reminder_at<=now() FOR UPDATE OF a`, item.id, owner).Scan(&generation, &delivered, &inApp, &emailEnabled)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if inApp && generation > delivered {
		_, err = tx.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,title,body,dedupe_key,application_id) VALUES($1,'application','Application reminder','You have a scheduled application reminder. Check your applications for details.',$2,$3) ON CONFLICT(user_id,dedupe_key) DO NOTHING`, owner, fmt.Sprintf("application-reminder:%d:%d", item.id, generation), item.id)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE applications SET reminder_delivered_generation=$1 WHERE id=$2 AND user_id=$3", generation, item.id, owner); err != nil {
			return err
		}
	}
	if emailEnabled {
		var delivery int64
		err = tx.QueryRowContext(ctx, `INSERT INTO application_email_reminder_deliveries(application_id,generation) VALUES($1,$2) ON CONFLICT(application_id,generation) DO NOTHING RETURNING id`, item.id, generation).Scan(&delivery)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if err == nil {
			key, e := queueKey()
			if e != nil {
				return e
			}
			payload, e := json.Marshal(applicationReminderPayload{ApplicationID: item.id, Generation: generation})
			if e != nil {
				return e
			}
			encrypted, e := seal(key, string(payload))
			if e != nil {
				return e
			}
			var queueID int64
			err = tx.QueryRowContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload,application_id,application_generation) VALUES('application_reminder',$1,$2,$3,$4) RETURNING id`, email, encrypted, item.id, generation).Scan(&queueID)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE application_email_reminder_deliveries SET email_queue_id=$1 WHERE id=$2", queueID, delivery); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
