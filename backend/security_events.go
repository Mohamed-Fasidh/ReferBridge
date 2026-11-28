package main

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http"
)

// Only non-sensitive, fixed event names are retained. Network identifiers are
// keyed before storage so the event table cannot be used to recover raw IPs.
func recordSecurityEvent(ctx context.Context, tx *sql.Tx, userID int64, event string, r *http.Request) error {
	switch event {
	case "password_login", "mfa_login", "oauth_login", "mfa_enabled", "mfa_disabled", "password_changed", "session_rotated", "session_revoked", "sessions_revoked", "account_suspended", "account_restored":
	default:
		return fmt.Errorf("invalid security event")
	}
	key, err := queueKey()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO auth_security_events(user_id,event,network_hash) VALUES($1,$2,$3)", userID, event, authRateBucket(key, "security-event", clientNetworkSubject(r)))
	return err
}

// RemoteAddr is used directly because forwarded headers can be spoofed unless
// the deployment has an explicitly configured trusted proxy boundary.
func clientNetworkSubject(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if host == "" {
		return "unknown"
	}
	return host
}
