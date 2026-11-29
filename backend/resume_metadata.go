package main

import (
	"context"
	"database/sql"
	"errors"
)

// replaceResumeMetadata must run inside a transaction and after the new object
// is successfully scanned and saved. The caller must handle orphan cleanup if
// that transaction fails; no upload handler is enabled yet.
func replaceResumeMetadata(ctx context.Context, tx *sql.Tx, userID int64, backend, key, contentType, digest string, size int64) error {
	if (backend != "local" && backend != "s3") || !resumeObjectKey.MatchString(key) || !resumeObjectKey.MatchString(digest) || (contentType != "application/pdf" && contentType != "application/vnd.openxmlformats-officedocument.wordprocessingml.document") || size <= 0 || size > maxResumeBytes {
		return errors.New("invalid resume metadata")
	}
	var locked int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FOR UPDATE`, userID).Scan(&locked); err != nil {
		return err
	}
	var pending bool
	// Shared object-level lock serializes association with cleanup decisions.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "resume:"+backend+":"+key); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM resume_object_cleanup WHERE storage_backend=$1 AND object_key=$2)`, backend, key).Scan(&pending); err != nil {
		return err
	}
	if pending {
		return errors.New("resume object pending cleanup")
	}
	var oldBackend, oldKey string
	err := tx.QueryRowContext(ctx, `SELECT storage_backend,object_key FROM user_resumes WHERE user_id=$1 FOR UPDATE`, userID).Scan(&oldBackend, &oldKey)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == nil && (oldBackend != backend || oldKey != key) {
		if _, err = tx.ExecContext(ctx, `INSERT INTO resume_object_cleanup(storage_backend,object_key) VALUES($1,$2) ON CONFLICT DO NOTHING`, oldBackend, oldKey); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO user_resumes(user_id,storage_backend,object_key,content_type,size_bytes,sha256) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(user_id) DO UPDATE SET storage_backend=EXCLUDED.storage_backend,object_key=EXCLUDED.object_key,content_type=EXCLUDED.content_type,size_bytes=EXCLUDED.size_bytes,sha256=EXCLUDED.sha256,updated_at=now()`, userID, backend, key, contentType, size, digest)
	return err
}

// removeResumeMetadata records durable cleanup and removes only this owner's
// association. It is idempotent and must be called within a transaction.
func removeResumeMetadata(ctx context.Context, tx *sql.Tx, userID int64) error {
	var locked int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FOR UPDATE`, userID).Scan(&locked); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO resume_object_cleanup(storage_backend,object_key) SELECT storage_backend,object_key FROM user_resumes WHERE user_id=$1 ON CONFLICT DO NOTHING`, userID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM user_resumes WHERE user_id=$1`, userID)
	return err
}
