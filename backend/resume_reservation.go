package main

import (
	"context"
	"database/sql"
	"errors"
)

// reserveResumeUpload is internal groundwork; only opaque, newly generated
// keys may be reserved. The caller must commit before writing the object.
func reserveResumeUpload(ctx context.Context, tx *sql.Tx, userID int64, backend, key string) error {
	if (backend != "local" && backend != "s3") || !resumeObjectKey.MatchString(key) {
		return errors.New("invalid resume reservation")
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FOR UPDATE`, userID).Scan(&id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "resume:"+backend+":"+key); err != nil {
		return err
	}
	var unavailable bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM resume_object_cleanup WHERE storage_backend=$1 AND object_key=$2) OR EXISTS(SELECT 1 FROM user_resumes WHERE storage_backend=$1 AND object_key=$2)`, backend, key).Scan(&unavailable); err != nil {
		return err
	}
	if unavailable {
		return errors.New("resume key unavailable")
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO resume_upload_reservations(storage_backend,object_key,user_id) VALUES($1,$2,$3)`, backend, key, userID)
	return err
}

// recoverExpiredResumeReservations atomically transfers a bounded batch to
// the cleanup queue. It is not started until the upload lifecycle is enabled.
func recoverExpiredResumeReservations(ctx context.Context, database *sql.DB) (int64, error) {
	result, err := database.ExecContext(ctx, `WITH expired AS (
 SELECT storage_backend,object_key FROM resume_upload_reservations
 WHERE expires_at<=clock_timestamp() ORDER BY expires_at,object_key
 FOR UPDATE SKIP LOCKED LIMIT 25
), removed AS (
 DELETE FROM resume_upload_reservations r USING expired e
 WHERE r.storage_backend=e.storage_backend AND r.object_key=e.object_key
 RETURNING r.storage_backend,r.object_key
)
INSERT INTO resume_object_cleanup(storage_backend,object_key)
SELECT storage_backend,object_key FROM removed ON CONFLICT DO NOTHING`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// finalizeResumeUpload must run in a transaction after a successful private
// object write. Its reservation lock serializes with expiry recovery; the
// database commit outcome must be checked before declaring success.
func finalizeResumeUpload(ctx context.Context, tx *sql.Tx, userID int64, backend, key, contentType, digest string, size int64) error {
	var locked int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FOR UPDATE`, userID).Scan(&locked); err != nil {
		return err
	}
	var reservedKey string
	if err := tx.QueryRowContext(ctx, `SELECT object_key FROM resume_upload_reservations WHERE storage_backend=$1 AND object_key=$2 AND user_id=$3 FOR UPDATE`, backend, key, userID).Scan(&reservedKey); err != nil {
		return err
	}
	var valid bool
	if err := tx.QueryRowContext(ctx, `SELECT expires_at>clock_timestamp() FROM resume_upload_reservations WHERE storage_backend=$1 AND object_key=$2 AND user_id=$3`, backend, key, userID).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return errors.New("resume reservation expired")
	}
	if err := replaceResumeMetadata(ctx, tx, userID, backend, key, contentType, digest, size); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM resume_upload_reservations WHERE storage_backend=$1 AND object_key=$2 AND user_id=$3`, backend, key, userID)
	return err
}
