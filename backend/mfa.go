package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"database/sql"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

var totpEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func mfaSetupAvailable() bool { return os.Getenv("ENABLE_TOTP_MFA") == "true" }

func allowMFASettingsAttempt(w http.ResponseWriter, r *http.Request, userID int64, scope string) bool {
	allowed, err := consumeAuthRate(r.Context(), db, scope, strconv.FormatInt(userID, 10), 10, 900)
	if err != nil {
		fail(w, 503, "MFA update unavailable")
		return false
	}
	if !allowed {
		w.Header().Set("Retry-After", "900")
		fail(w, 429, "Too many attempts; try again later")
		return false
	}
	return true
}

// Call only after acquiring the account row lock. A session may have been
// revoked or expired while this request waited for that lock.
func mfaSettingsSessionActive(tx *sql.Tx, r *http.Request, userID int64) (bool, error) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	var active bool
	err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM sessions WHERE token=$1 AND user_id=$2 AND expires>clock_timestamp())", tokenDigest(token), userID).Scan(&active)
	return active, err
}

func newTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return totpEncoding.EncodeToString(b), nil
}
func totpValue(secret string, counter int64) (string, bool) {
	key, err := totpEncoding.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", false
	}
	var message [8]byte
	binary.BigEndian.PutUint64(message[:], uint64(counter))
	h := hmac.New(sha1.New, key)
	h.Write(message[:])
	sum := h.Sum(nil)
	offset := int(sum[len(sum)-1] & 15)
	value := (int(sum[offset]&127) << 24) | (int(sum[offset+1]) << 16) | (int(sum[offset+2]) << 8) | int(sum[offset+3])
	return fmt.Sprintf("%06d", value%1000000), true
}
func validTOTP(secret, code string, now time.Time, last int64) (int64, bool) {
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return 0, false
	}
	current := now.Unix() / 30
	for delta := int64(-1); delta <= 1; delta++ {
		counter := current + delta
		if counter <= last {
			continue
		}
		candidate, ok := totpValue(secret, counter)
		if ok && subtle.ConstantTimeCompare([]byte(candidate), []byte(code)) == 1 {
			return counter, true
		}
	}
	return 0, false
}
func recoveryHash(code string) string {
	return tokenDigest("mfa-recovery:" + strings.ToUpper(strings.TrimSpace(code)))
}
func newRecoveryCode() (string, error) {
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return totpEncoding.EncodeToString(b), nil
}

func mfaStatus(w http.ResponseWriter, r *http.Request, u int64) {
	var enabled, pending bool
	err := db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM user_mfa WHERE user_id=$1 AND enabled_at IS NOT NULL),EXISTS(SELECT 1 FROM user_mfa WHERE user_id=$1 AND enabled_at IS NULL)", u).Scan(&enabled, &pending)
	if err != nil {
		fail(w, 503, "MFA status unavailable")
		return
	}
	reply(w, 200, map[string]bool{"enabled": enabled, "pending": pending, "setup_available": mfaSetupAvailable()})
}
func beginMFASetup(w http.ResponseWriter, r *http.Request, u int64) {
	if !mfaSetupAvailable() {
		fail(w, 503, "MFA setup is unavailable")
		return
	}
	if !allowMFASettingsAttempt(w, r, u, "mfa-settings-setup") {
		return
	}
	key, err := queueKey()
	if err != nil {
		fail(w, 503, "MFA setup unavailable")
		return
	}
	secret, err := newTOTPSecret()
	if err != nil {
		fail(w, 503, "MFA setup unavailable")
		return
	}
	encrypted, err := seal(key, secret)
	if err != nil {
		fail(w, 503, "MFA setup unavailable")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "MFA setup unavailable")
		return
	}
	defer tx.Rollback()
	var email string
	err = tx.QueryRowContext(r.Context(), "SELECT email FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FOR UPDATE", u).Scan(&email)
	if err == sql.ErrNoRows {
		fail(w, 401, "Sign in required")
		return
	}
	if err != nil {
		fail(w, 503, "MFA setup unavailable")
		return
	}
	active, err := mfaSettingsSessionActive(tx, r, u)
	if err != nil {
		fail(w, 503, "MFA setup unavailable")
		return
	}
	if !active {
		fail(w, 401, "Sign in required")
		return
	}
	var enabled bool
	err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM user_mfa WHERE user_id=$1 AND enabled_at IS NOT NULL)", u).Scan(&enabled)
	if err != nil {
		fail(w, 503, "MFA setup unavailable")
		return
	}
	if enabled {
		fail(w, 409, "MFA is already enabled")
		return
	}
	if _, err = tx.ExecContext(r.Context(), "INSERT INTO user_mfa(user_id,encrypted_secret,last_counter) VALUES($1,$2,-1) ON CONFLICT(user_id) DO UPDATE SET encrypted_secret=EXCLUDED.encrypted_secret,enabled_at=NULL,last_counter=-1", u, encrypted); err != nil || tx.Commit() != nil {
		fail(w, 503, "MFA setup unavailable")
		return
	}
	label := url.QueryEscape("ReferBridge:" + email)
	issuer := url.QueryEscape("ReferBridge")
	reply(w, 200, map[string]string{"secret": secret, "otpauth_url": "otpauth://totp/" + label + "?secret=" + secret + "&issuer=" + issuer + "&algorithm=SHA1&digits=6&period=30"})
}
func confirmMFASetup(w http.ResponseWriter, r *http.Request, u int64) {
	if !mfaSetupAvailable() {
		fail(w, 503, "MFA setup is unavailable")
		return
	}
	if !allowMFASettingsAttempt(w, r, u, "mfa-settings-confirm") {
		return
	}
	code := body(w, r)["code"]
	key, err := queueKey()
	if err != nil {
		fail(w, 503, "MFA confirmation unavailable")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "MFA confirmation unavailable")
		return
	}
	defer tx.Rollback()
	var activeAccount bool
	err = tx.QueryRowContext(r.Context(), "SELECT true FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FOR UPDATE", u).Scan(&activeAccount)
	if err == sql.ErrNoRows {
		fail(w, 401, "Sign in required")
		return
	}
	if err != nil {
		fail(w, 503, "MFA confirmation unavailable")
		return
	}
	active, err := mfaSettingsSessionActive(tx, r, u)
	if err != nil {
		fail(w, 503, "MFA confirmation unavailable")
		return
	}
	if !active {
		fail(w, 401, "Sign in required")
		return
	}
	var encrypted []byte
	var enabled bool
	var last int64
	err = tx.QueryRowContext(r.Context(), "SELECT encrypted_secret,enabled_at IS NOT NULL,last_counter FROM user_mfa WHERE user_id=$1 FOR UPDATE", u).Scan(&encrypted, &enabled, &last)
	if err == sql.ErrNoRows {
		fail(w, 400, "Start MFA setup first")
		return
	}
	if err != nil {
		fail(w, 503, "MFA confirmation unavailable")
		return
	}
	if enabled {
		fail(w, 409, "MFA is already enabled")
		return
	}
	secret, err := unseal(key, encrypted)
	if err != nil {
		fail(w, 503, "MFA confirmation unavailable")
		return
	}
	counter, ok := validTOTP(secret, code, time.Now(), last)
	if !ok {
		fail(w, 400, "Invalid authenticator code")
		return
	}
	// Old recovery codes may remain from an earlier version that disabled MFA
	// without removing them. Never let those codes survive a new setup.
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM mfa_recovery_codes WHERE user_id=$1", u); err != nil {
		fail(w, 503, "MFA confirmation unavailable")
		return
	}
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM mfa_login_challenges WHERE user_id=$1", u); err != nil {
		fail(w, 503, "MFA confirmation unavailable")
		return
	}
	codes := make([]string, 10)
	for i := range codes {
		codes[i], err = newRecoveryCode()
		if err != nil {
			fail(w, 503, "MFA confirmation unavailable")
			return
		}
		if _, err = tx.ExecContext(r.Context(), "INSERT INTO mfa_recovery_codes(user_id,code_hash) VALUES($1,$2)", u, recoveryHash(codes[i])); err != nil {
			fail(w, 503, "MFA confirmation unavailable")
			return
		}
	}
	if _, err = tx.ExecContext(r.Context(), "UPDATE user_mfa SET enabled_at=clock_timestamp(),last_counter=$1 WHERE user_id=$2", counter, u); err == nil {
		err = recordSecurityEvent(r.Context(), tx, u, "mfa_enabled", r)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "MFA confirmation unavailable")
		return
	}
	reply(w, 200, map[string]any{"recovery_codes": codes})
}
func consumeMFACode(ctx context.Context, tx *sql.Tx, u int64, code string) (bool, error) {
	var encrypted []byte
	var last int64
	err := tx.QueryRowContext(ctx, "SELECT encrypted_secret,last_counter FROM user_mfa WHERE user_id=$1 AND enabled_at IS NOT NULL FOR UPDATE", u).Scan(&encrypted, &last)
	if err != nil {
		return false, err
	}
	key, err := queueKey()
	if err != nil {
		return false, err
	}
	secret, err := unseal(key, encrypted)
	if err != nil {
		return false, err
	}
	if counter, ok := validTOTP(secret, code, time.Now(), last); ok {
		_, err = tx.ExecContext(ctx, "UPDATE user_mfa SET last_counter=$1 WHERE user_id=$2", counter, u)
		return err == nil, err
	}
	result, err := tx.ExecContext(ctx, "UPDATE mfa_recovery_codes SET used_at=clock_timestamp() WHERE user_id=$1 AND code_hash=$2 AND used_at IS NULL", u, recoveryHash(code))
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}
func completeMFALogin(w http.ResponseWriter, r *http.Request) {
	b := body(w, r)
	challenge, code := b["challenge"], b["code"]
	if len(challenge) != 64 || len(code) > 128 {
		fail(w, 400, "Invalid MFA request")
		return
	}
	allowed, err := consumeAuthRate(r.Context(), db, "mfa-login", tokenDigest(challenge), 10, 900)
	if err != nil {
		fail(w, 503, "MFA sign-in temporarily unavailable")
		return
	}
	if !allowed {
		fail(w, 401, "Invalid authenticator code")
		return
	}
	allowed, err = consumeAuthRate(r.Context(), db, "mfa-login-ip", clientNetworkSubject(r), 50, 900)
	if err != nil {
		fail(w, 503, "MFA sign-in temporarily unavailable")
		return
	}
	if !allowed {
		fail(w, 401, "Invalid authenticator code")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "MFA sign-in temporarily unavailable")
		return
	}
	defer tx.Rollback()
	var u int64
	var remember bool
	// Determine the owner without locking, then lock the account before the
	// challenge. Security changes use the same account-first lock order.
	err = tx.QueryRowContext(r.Context(), "SELECT user_id FROM mfa_login_challenges WHERE token_hash=$1 AND expires_at>clock_timestamp()", tokenDigest(challenge)).Scan(&u)
	if err == sql.ErrNoRows {
		fail(w, 401, "MFA sign-in expired")
		return
	}
	if err != nil {
		fail(w, 503, "MFA sign-in temporarily unavailable")
		return
	}
	var active bool
	err = tx.QueryRowContext(r.Context(), "SELECT email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FROM users WHERE id=$1 FOR UPDATE", u).Scan(&active)
	if err == sql.ErrNoRows || (err == nil && !active) {
		fail(w, 401, "MFA sign-in expired")
		return
	}
	if err != nil {
		fail(w, 503, "MFA sign-in temporarily unavailable")
		return
	}
	err = tx.QueryRowContext(r.Context(), "SELECT remember FROM mfa_login_challenges WHERE token_hash=$1 AND user_id=$2 AND expires_at>clock_timestamp() FOR UPDATE", tokenDigest(challenge), u).Scan(&remember)
	if err == sql.ErrNoRows {
		fail(w, 401, "MFA sign-in expired")
		return
	}
	if err != nil {
		fail(w, 503, "MFA sign-in temporarily unavailable")
		return
	}
	ok, err := consumeMFACode(r.Context(), tx, u, code)
	if err != nil {
		fail(w, 503, "MFA sign-in temporarily unavailable")
		return
	}
	if !ok {
		fail(w, 401, "Invalid authenticator code")
		return
	}
	token := random()
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM mfa_login_challenges WHERE token_hash=$1", tokenDigest(challenge)); err == nil {
		_, err = tx.ExecContext(r.Context(), "INSERT INTO sessions(token,user_id,expires,remember) VALUES($1,$2,clock_timestamp()+CASE WHEN $3 THEN interval '30 days' ELSE interval '24 hours' END,$3)", tokenDigest(token), u, remember)
	}
	if err == nil {
		err = recordSecurityEvent(r.Context(), tx, u, "mfa_login", r)
	}
	if err == nil {
		err = enqueueLoginAlert(r.Context(), tx, u)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "MFA sign-in temporarily unavailable")
		return
	}
	reply(w, 200, map[string]any{"token": token, "user_id": u})
}
func disableMFA(w http.ResponseWriter, r *http.Request, u int64) {
	b := body(w, r)
	password, code := b["password"], b["code"]
	if !validLoginPassword(password) || len(code) > 128 {
		fail(w, 400, "Enter your password and authenticator or recovery code")
		return
	}
	if !allowMFASettingsAttempt(w, r, u, "mfa-settings-disable") {
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "MFA update unavailable")
		return
	}
	defer tx.Rollback()
	var stored string
	err = tx.QueryRowContext(r.Context(), "SELECT password FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL AND deleted_at IS NULL FOR UPDATE", u).Scan(&stored)
	if err == sql.ErrNoRows {
		fail(w, 401, "Sign in required")
		return
	}
	if err != nil {
		fail(w, 503, "MFA update unavailable")
		return
	}
	active, err := mfaSettingsSessionActive(tx, r, u)
	if err != nil {
		fail(w, 503, "MFA update unavailable")
		return
	}
	if !active {
		fail(w, 401, "Sign in required")
		return
	}
	parts := strings.Split(stored, ":")
	if len(parts) != 2 || subtle.ConstantTimeCompare([]byte(parts[1]), []byte(hash(parts[0], password))) != 1 {
		fail(w, 400, "Password is incorrect")
		return
	}
	ok, err := consumeMFACode(r.Context(), tx, u, code)
	if err != nil {
		fail(w, 503, "MFA update unavailable")
		return
	}
	if !ok {
		fail(w, 400, "Invalid authenticator code")
		return
	}
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM mfa_recovery_codes WHERE user_id=$1", u); err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM mfa_login_challenges WHERE user_id=$1", u)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM user_mfa WHERE user_id=$1", u)
	}
	if err == nil {
		err = recordSecurityEvent(r.Context(), tx, u, "mfa_disabled", r)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "MFA update unavailable")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
