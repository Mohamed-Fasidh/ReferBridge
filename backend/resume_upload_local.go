package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
)

// uploadLocalResume is not registered as a route. The caller must authenticate
// and recheck the session, enforce an upload size limit and configure a trusted
// scanner and private local storage. Reservation survives ambiguous failures.
func uploadLocalResume(ctx context.Context, database *sql.DB, store *localResumeStore, scan func(context.Context, []byte) error, userID int64, sessionToken string, data []byte) error {
	if store == nil {
		return errors.New("resume upload unavailable")
	}
	return uploadReservedResume(ctx, database, "local", func(_ context.Context, key string, data []byte) error { return store.putReserved(key, data) }, scan, userID, sessionToken, data)
}

// uploadReservedResume is internal. The backend write must be immutable and
// bounded; real S3 configuration must be independently verified.
func uploadReservedResume(ctx context.Context, database *sql.DB, backend string, write func(context.Context, string, []byte) error, scan func(context.Context, []byte) error, userID int64, sessionToken string, data []byte) error {
	if database == nil || write == nil || scan == nil || (backend != "local" && backend != "s3") {
		return errors.New("resume upload unavailable")
	}
	media, err := validateResume(data)
	if err != nil {
		return err
	}
	if err = scan(ctx, data); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	key := random()
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err = reserveResumeUpload(ctx, tx, userID, backend, key); err != nil {
		tx.Rollback()
		return err
	}
	var initiallyActive bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE user_id=$1 AND token=$2 AND expires>clock_timestamp())`, userID, tokenDigest(sessionToken)).Scan(&initiallyActive); err != nil {
		tx.Rollback()
		return err
	}
	if !initiallyActive {
		tx.Rollback()
		return errors.New("resume session expired")
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	tx, err = database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked int64
	if err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FOR UPDATE`, userID).Scan(&locked); err != nil {
		return err
	}
	var sessionActive bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE user_id=$1 AND token=$2 AND expires>clock_timestamp())`, userID, tokenDigest(sessionToken)).Scan(&sessionActive); err != nil {
		return err
	}
	if !sessionActive {
		return errors.New("resume session expired")
	}
	var reserved string
	if err = tx.QueryRowContext(ctx, `SELECT object_key FROM resume_upload_reservations WHERE storage_backend=$3 AND object_key=$1 AND user_id=$2 FOR UPDATE`, key, userID, backend).Scan(&reserved); err != nil {
		return err
	}
	var valid bool
	if err = tx.QueryRowContext(ctx, `SELECT expires_at>clock_timestamp() FROM resume_upload_reservations WHERE storage_backend=$3 AND object_key=$1 AND user_id=$2`, key, userID, backend).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return errors.New("resume reservation expired")
	}
	if err = write(ctx, key, data); err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if err = finalizeResumeUpload(ctx, tx, userID, backend, key, media, hex.EncodeToString(sum[:]), int64(len(data))); err != nil {
		return err
	}
	return tx.Commit()
}
