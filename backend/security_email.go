package main

import (
	"context"
	"database/sql"
	"errors"
)

// Enqueue within the password transaction; payload never contains credentials.
func enqueuePasswordAlert(ctx context.Context, tx *sql.Tx, userID int64, event string) error {
	if event != "changed" && event != "reset" {
		return errors.New("invalid security event")
	}
	key, err := queueKey()
	if err != nil {
		return err
	}
	payload, err := seal(key, event)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload) SELECT 'password_alert',email,$2 FROM users WHERE id=$1 AND email_verified_at IS NOT NULL`, userID, payload)
	return err
}
func enqueueLoginAlert(ctx context.Context, tx *sql.Tx, userID int64) error {
	key, err := queueKey()
	if err != nil {
		return err
	}
	payload, err := seal(key, "login")
	if err != nil {
		return err
	}
	// A recent queued or sent alert is enough notification; do not turn repeated
	// successful logins into an unbounded email stream.
	_, err = tx.ExecContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload)
 SELECT 'login_alert',u.email,$2 FROM users u
 WHERE u.id=$1 AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL
 AND NOT EXISTS (SELECT 1 FROM email_queue q WHERE q.kind='login_alert' AND q.recipient=u.email AND q.created_at>clock_timestamp()-interval '15 minutes')`, userID, payload)
	return err
}
func currentLoginAlert(ctx context.Context, database *sql.DB, recipient string, id int64, attempt int, payload string) (bool, error) {
	if payload != "login" {
		return false, errors.New("invalid security event")
	}
	var current bool
	err := database.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM email_queue q JOIN users u ON u.email=q.recipient WHERE q.id=$1 AND q.attempts=$2 AND q.status='processing' AND q.lease_until>now() AND q.kind='login_alert' AND q.recipient=$3 AND u.email_verified_at IS NOT NULL)`, id, attempt, recipient).Scan(&current)
	return current, err
}
func currentPasswordAlert(ctx context.Context, database *sql.DB, recipient string, id int64, attempt int, payload string) (bool, error) {
	if payload != "changed" && payload != "reset" {
		return false, errors.New("invalid security event")
	}
	var current bool
	err := database.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM email_queue q JOIN users u ON u.email=q.recipient WHERE q.id=$1 AND q.attempts=$2 AND q.status='processing' AND q.lease_until>now() AND q.kind='password_alert' AND q.recipient=$3 AND u.email_verified_at IS NOT NULL)`, id, attempt, recipient).Scan(&current)
	return current, err
}
