package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
)

// The bucket is keyed so a database reader cannot enumerate email addresses.
// PostgreSQL serializes updates to the same bucket across API replicas.
func authRateBucket(key []byte, scope, subject string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("rate-limit\x00"))
	mac.Write([]byte(scope))
	mac.Write([]byte{0})
	mac.Write([]byte(subject))
	return hex.EncodeToString(mac.Sum(nil))
}
func consumeAuthRate(ctx context.Context, database *sql.DB, scope, subject string, limit, windowSeconds int) (bool, error) {
	if limit < 1 || limit > 1000000 || windowSeconds < 1 {
		return false, fmt.Errorf("invalid rate limit")
	}
	key, err := queueKey()
	if err != nil {
		return false, err
	}
	var attempts int
	err = database.QueryRowContext(ctx, `INSERT INTO auth_rate_limits(bucket,attempts,window_started) VALUES($1,1,now())
 ON CONFLICT(bucket) DO UPDATE SET
 attempts=CASE WHEN auth_rate_limits.window_started<=now()-$2*interval '1 second' THEN 1 WHEN auth_rate_limits.attempts>$3 THEN auth_rate_limits.attempts ELSE auth_rate_limits.attempts+1 END,
 window_started=CASE WHEN auth_rate_limits.window_started<=now()-$2*interval '1 second' THEN now() ELSE auth_rate_limits.window_started END
 RETURNING attempts`, authRateBucket(key, scope, subject), windowSeconds, limit).Scan(&attempts)
	if err != nil {
		return false, err
	}
	return attempts <= limit, nil
}
