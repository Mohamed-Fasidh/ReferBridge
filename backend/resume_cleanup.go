package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"time"
)

// cleanupResumeObject processes one queued object using the configured store.
// The queue row is retained on failure; deletion must be idempotent because a
// crash may occur after removing the object but before committing the queue row.
// This helper is not started by any worker yet.
func cleanupResumeObject(ctx context.Context, database *sql.DB, backend string, store resumeStore) (bool, error) {
	if (backend != "local" && backend != "s3") || store == nil {
		return false, errors.New("invalid resume cleanup configuration")
	}
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var key string
	err = tx.QueryRowContext(ctx, `SELECT object_key FROM resume_object_cleanup WHERE storage_backend=$1 AND completed_at IS NULL AND next_attempt_at<=clock_timestamp() ORDER BY next_attempt_at,created_at,object_key FOR UPDATE SKIP LOCKED LIMIT 1`, backend).Scan(&key)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "resume:"+backend+":"+key); err != nil {
		return false, err
	}
	var inUse bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_resumes WHERE storage_backend=$1 AND object_key=$2)`, backend, key).Scan(&inUse); err != nil {
		return false, err
	}
	var deletionErr error
	if inUse {
		deletionErr = errors.New("resume cleanup object is still referenced")
	} else {
		if contextual, ok := store.(interface {
			DeleteContext(context.Context, string) error
		}); ok {
			err = contextual.DeleteContext(ctx, key)
		} else {
			err = store.Delete(key)
		}
		if err != nil && !os.IsNotExist(err) {
			deletionErr = err
		}
	}
	if deletionErr != nil {
		// Record only retry metadata; storage error text may contain sensitive paths.
		if _, err = tx.ExecContext(ctx, `UPDATE resume_object_cleanup SET attempts=LEAST(attempts+1,1000000),next_attempt_at=clock_timestamp()+LEAST(60,power(2,LEAST(attempts,6)))*interval '1 minute' WHERE storage_backend=$1 AND object_key=$2`, backend, key); err != nil {
			return false, err
		}
		if err = tx.Commit(); err != nil {
			return false, err
		}
		return false, deletionErr
	}
	if _, err = tx.ExecContext(ctx, `UPDATE resume_object_cleanup SET completed_at=clock_timestamp() WHERE storage_backend=$1 AND object_key=$2`, backend, key); err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// runResumeCleanup is deliberately not started by the application until the
// storage backend and its lifecycle are fully configured and verified.
func runResumeCleanup(ctx context.Context, database *sql.DB, backend string, store resumeStore, interval time.Duration, onError func(error)) {
	if interval <= 0 {
		interval = time.Minute
	}
	for {
		if ctx.Err() != nil {
			return
		}
		maintenanceCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, recoveryErr := recoverExpiredResumeReservations(maintenanceCtx, database)
		cancel()
		if recoveryErr != nil && ctx.Err() == nil && onError != nil {
			onError(recoveryErr)
		}
		processed, err := cleanupResumeObject(ctx, database, backend, store)
		if err != nil && ctx.Err() == nil && onError != nil {
			onError(err)
		}
		if err == nil && processed {
			continue
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
