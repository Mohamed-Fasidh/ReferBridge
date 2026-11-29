package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
)

// readOwnResume returns a bounded verified copy. The caller must authenticate
// userID and provide a private store corresponding to backend. No route uses it.
func readOwnResume(ctx context.Context, database interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, store resumeStore, backend string, userID int64) ([]byte, string, error) {
	if store == nil || (backend != "local" && backend != "s3") {
		return nil, "", errors.New("resume storage unavailable")
	}
	var key, media, digest string
	var size int64
	err := database.QueryRowContext(ctx, `SELECT r.object_key,r.content_type,r.size_bytes,r.sha256 FROM user_resumes r JOIN users u ON u.id=r.user_id WHERE r.user_id=$1 AND r.storage_backend=$2 AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL AND u.deleted_at IS NULL`, userID, backend).Scan(&key, &media, &size, &digest)
	if err != nil {
		return nil, "", err
	}
	if size <= 0 || size > maxResumeBytes || !resumeObjectKey.MatchString(key) || !resumeObjectKey.MatchString(digest) {
		return nil, "", errors.New("invalid resume metadata")
	}
	var r io.ReadCloser
	if contextual, ok := store.(interface {
		OpenContext(context.Context, string) (io.ReadCloser, error)
	}); ok {
		r, err = contextual.OpenContext(ctx, key)
	} else {
		r, err = store.Open(key)
	}
	if err != nil {
		return nil, "", err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, maxResumeBytes+1))
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(data)
	if int64(len(data)) != size || hex.EncodeToString(sum[:]) != digest {
		return nil, "", errors.New("resume integrity check failed")
	}
	return data, media, nil
}
