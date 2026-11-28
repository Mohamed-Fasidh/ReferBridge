package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

type dueJobAlert struct{ userID, searchID, generation int64 }

// Candidate selection is advisory; deliverJobAlertBatch takes locks and
// rechecks eligibility. The worker calls it only when explicitly enabled.
func processDueJobAlerts(ctx context.Context, database *sql.DB) error {
	rs, err := database.QueryContext(ctx, `SELECT s.user_id,s.id,s.alert_generation FROM saved_job_searches s JOIN users u ON u.id=s.user_id WHERE s.alert_frequency<>'off' AND s.alert_next_at<=clock_timestamp() AND (s.alert_retry_at IS NULL OR s.alert_retry_at<=clock_timestamp()) AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL ORDER BY s.alert_next_at,s.id LIMIT 25`)
	if err != nil {
		return err
	}
	due := []dueJobAlert{}
	for rs.Next() {
		var item dueJobAlert
		if err = rs.Scan(&item.userID, &item.searchID, &item.generation); err != nil {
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
	var firstErr error
	for _, item := range due {
		if err = deliverJobAlertBatch(ctx, database, item.userID, item.searchID); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			_, retryErr := database.ExecContext(ctx, `UPDATE saved_job_searches SET alert_retry_at=clock_timestamp()+interval '5 minutes',alert_failures=CASE WHEN alert_failures<1000000 THEN alert_failures+1 ELSE alert_failures END WHERE id=$1 AND user_id=$2 AND alert_generation=$3 AND alert_frequency<>'off' AND alert_next_at<=clock_timestamp()`, item.searchID, item.userID, item.generation)
			if retryErr != nil {
				firstErr = errors.Join(firstErr, fmt.Errorf("schedule alert retry: %w", retryErr))
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return firstErr
}

// One transaction serializes a user's changes,
// records each matched job and creates corresponding in-app notifications.
func deliverJobAlertBatch(ctx context.Context, database *sql.DB, userID, searchID int64) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL FOR UPDATE", userID).Scan(&owner)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	var raw []byte
	var frequency, name string
	var generation int64
	err = tx.QueryRowContext(ctx, `SELECT filters,alert_frequency,alert_generation,name FROM saved_job_searches WHERE id=$1 AND user_id=$2 AND alert_frequency<>'off' AND alert_next_at<=clock_timestamp() AND (alert_retry_at IS NULL OR alert_retry_at<=clock_timestamp()) FOR UPDATE`, searchID, owner).Scan(&raw, &frequency, &generation, &name)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	ids, err := matchUnrecordedJobAlerts(ctx, tx, raw, searchID, generation, 100)
	if err != nil {
		return err
	}
	insertedCount := 0
	var firstID int64
	for _, jobID := range ids {
		var inserted int64
		err = tx.QueryRowContext(ctx, `INSERT INTO job_alert_matches(search_id,generation,job_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING RETURNING job_id`, searchID, generation, jobID).Scan(&inserted)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		if insertedCount == 0 {
			firstID = jobID
		}
		insertedCount++
	}
	if insertedCount > 0 {
		_, err = tx.ExecContext(ctx, `INSERT INTO notifications(user_id,kind,title,body,dedupe_key,saved_search_id,saved_search_generation) VALUES($1,'job_alert','Job alert',$2,$3,$4,$5) ON CONFLICT(user_id,dedupe_key) DO NOTHING`, owner, fmt.Sprintf("%d opportunities match your saved search %q. Run the search to review them.", insertedCount, name), fmt.Sprintf("job-alert:%d:%d:%d", searchID, generation, firstID), searchID, generation)
		if err != nil {
			return err
		}
		var emailEnabled bool
		var email string
		err = tx.QueryRowContext(ctx, `SELECT u.email,COALESCE(p.job_alert_email,false) FROM users u LEFT JOIN notification_preferences p ON p.user_id=u.id WHERE u.id=$1`, owner).Scan(&email, &emailEnabled)
		if err != nil {
			return err
		}
		if emailEnabled {
			key, e := queueKey()
			if e != nil {
				return e
			}
			payload, e := json.Marshal(jobAlertEmailPayload{SearchID: searchID, Generation: generation, Count: insertedCount})
			if e != nil {
				return e
			}
			encrypted, e := seal(key, string(payload))
			if e != nil {
				return e
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload,saved_search_id,saved_search_generation) VALUES('job_alert',$1,$2,$3,$4)`, email, encrypted, searchID, generation)
			if err != nil {
				return err
			}
		}
	}
	// Keep a full batch due for another pass; otherwise schedule from now.
	if len(ids) < 100 {
		_, err = tx.ExecContext(ctx, `UPDATE saved_job_searches SET alert_next_at=clock_timestamp()+CASE WHEN $1='daily' THEN interval '1 day' ELSE interval '7 days' END,alert_retry_at=NULL,alert_failures=0 WHERE id=$2 AND user_id=$3 AND alert_generation=$4`, frequency, searchID, owner, generation)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
