package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"time"
)

// The queue key must be a stable, randomly generated 32-byte secret, shared by
// all API and worker processes. Losing it invalidates pending messages/codes.
func queueKey() ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(os.Getenv("EMAIL_QUEUE_KEY"))
	if err != nil || len(key) != 32 {
		return nil, errors.New("EMAIL_QUEUE_KEY must encode 32 bytes")
	}
	return key, nil
}
func seal(key []byte, text string) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, []byte(text), nil), nil
}
func unseal(key, data []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(data) < gcm.NonceSize() {
		return "", errors.New("invalid ciphertext")
	}
	plain, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
	return string(plain), err
}
func otpMAC(key []byte, email, code string) string {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(email))
	h.Write([]byte{0})
	h.Write([]byte(code))
	return hex.EncodeToString(h.Sum(nil))
}
func validEmail(raw string) (string, bool) {
	email := strings.ToLower(strings.TrimSpace(raw))
	a, err := mail.ParseAddress(email)
	return email, err == nil && a.Address == email && len(email) <= 254
}
func configuredSeconds(name string, fallback, maximum int) int {
	n, err := strconv.Atoi(os.Getenv(name))
	if err != nil || n <= 0 || n > maximum {
		return fallback
	}
	return n
}
func requestVerification(w http.ResponseWriter, r *http.Request) {
	email, ok := validEmail(body(w, r)["email"])
	if !ok {
		fail(w, 400, "Enter a valid email address")
		return
	}
	allowed, err := consumeAuthRate(r.Context(), db, "verification-request", email, 5, 3600)
	if err != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	if !allowed {
		reply(w, 200, map[string]string{"message": "If verification is needed, a code will be sent. Check your inbox."})
		return
	}
	allowed, err = consumeAuthRate(r.Context(), db, "verification-request-ip", clientNetworkSubject(r), 50, 3600)
	if err != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	if !allowed {
		reply(w, 200, map[string]string{"message": "If verification is needed, a code will be sent. Check your inbox."})
		return
	}
	key, err := queueKey()
	if err != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	code := fmt.Sprintf("%06d", n.Int64())
	encrypted, err := seal(key, code)
	if err != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	defer tx.Rollback()
	// Only create a code for a new or unverified account. A generic response is
	// returned for verified accounts and for requests within the cooldown.
	var isVerified bool
	err = tx.QueryRowContext(r.Context(), "SELECT email_verified_at IS NOT NULL FROM users WHERE email=$1", email).Scan(&isVerified)
	if err != nil && err != sql.ErrNoRows {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	if !isVerified {
		var returned string
		expiry := configuredSeconds("OTP_EXPIRY_SECONDS", 600, 86400)
		cooldown := configuredSeconds("OTP_COOLDOWN_SECONDS", 60, 86400)
		err = tx.QueryRowContext(r.Context(), `INSERT INTO registration_codes(email,code_mac,expires_at,requested_at,attempts) VALUES($1,$2,now()+$3*interval '1 second',now(),0)
   ON CONFLICT(email) DO UPDATE SET code_mac=EXCLUDED.code_mac,expires_at=EXCLUDED.expires_at,requested_at=now(),attempts=CASE WHEN registration_codes.attempt_window_started <= now()-interval '15 minutes' THEN 0 ELSE registration_codes.attempts END,attempt_window_started=CASE WHEN registration_codes.attempt_window_started <= now()-interval '15 minutes' THEN now() ELSE registration_codes.attempt_window_started END
   WHERE registration_codes.requested_at <= now()-$4*interval '1 second' RETURNING email`, email, otpMAC(key, email, code), expiry, cooldown).Scan(&returned)
		if err == nil {
			if _, err = tx.ExecContext(r.Context(), "UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE kind='verification' AND recipient=$1 AND status='pending'", email); err != nil {
				fail(w, 503, "Verification temporarily unavailable")
				return
			}
			if _, err = tx.ExecContext(r.Context(), "INSERT INTO email_queue(kind,recipient,encrypted_payload) VALUES('verification',$1,$2)", email, encrypted); err != nil {
				fail(w, 503, "Verification temporarily unavailable")
				return
			}
		} else if err != sql.ErrNoRows {
			fail(w, 503, "Verification temporarily unavailable")
			return
		}
	}
	if tx.Commit() != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	reply(w, 200, map[string]string{"message": "If verification is needed, a code will be sent. Check your inbox."})
}
func verifyRegistration(w http.ResponseWriter, r *http.Request) {
	b := body(w, r)
	email, ok := validEmail(b["email"])
	code, password := b["code"], b["password"]
	if !ok || len(code) != 6 || strings.Trim(code, "0123456789") != "" || !validNewPassword(password) || password != b["confirm_password"] {
		fail(w, 400, "Enter a valid code and matching passwords of 12–128 characters including an uppercase letter, a lowercase letter, a number and a special character")
		return
	}
	key, err := queueKey()
	if err != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	defer tx.Rollback()
	var stored string
	var attempts int
	err = tx.QueryRowContext(r.Context(), "SELECT code_mac,attempts FROM registration_codes WHERE email=$1 FOR UPDATE", email).Scan(&stored, &attempts)
	if err == sql.ErrNoRows {
		fail(w, 400, "Code invalid or expired")
		return
	}
	if err != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	var unexpired bool
	err = tx.QueryRowContext(r.Context(), "SELECT expires_at>clock_timestamp() FROM registration_codes WHERE email=$1", email).Scan(&unexpired)
	if err != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	if attempts >= 5 || !unexpired || !hmac.Equal([]byte(stored), []byte(otpMAC(key, email, code))) {
		if _, err = tx.ExecContext(r.Context(), "UPDATE registration_codes SET attempts=CASE WHEN attempts<5 THEN attempts+1 ELSE attempts END WHERE email=$1", email); err != nil || tx.Commit() != nil {
			fail(w, 503, "Verification temporarily unavailable")
			return
		}
		fail(w, 400, "Code invalid or expired")
		return
	}
	salt := random()
	passwordHash := salt + ":" + hash(salt, password)
	// A verified account is never overwritten, even if a stale code exists.
	var id int64
	err = tx.QueryRowContext(r.Context(), `INSERT INTO users(email,password,email_verified_at) VALUES($1,$2,now()) ON CONFLICT(email) DO UPDATE SET password=EXCLUDED.password,email_verified_at=now() WHERE users.email_verified_at IS NULL RETURNING id`, email, passwordHash).Scan(&id)
	if err == sql.ErrNoRows {
		fail(w, 400, "Code invalid or expired")
		return
	}
	if err != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	if _, err = tx.ExecContext(r.Context(), "DELETE FROM registration_codes WHERE email=$1", email); err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM sessions WHERE user_id=$1", id)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "DELETE FROM password_resets WHERE user_id=$1", id)
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), "UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE recipient=$1 AND status='pending' AND kind IN ('verification','password_reset')", email)
	}
	if err == nil {
		var welcome []byte
		welcome, err = seal(key, "welcome")
		if err == nil {
			_, err = tx.ExecContext(r.Context(), "INSERT INTO email_queue(kind,recipient,encrypted_payload) VALUES('welcome',$1,$2)", email, welcome)
		}
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Verification temporarily unavailable")
		return
	}
	reply(w, 200, map[string]string{"message": "Email verified. Sign in with your new password."})
}

// Run as a separate process using ROLE=email-worker. Delivery is at least once:
// a crash after SMTP acceptance may cause a duplicate email on lease recovery.
func runEmailWorker(ctx context.Context) {
	key, err := queueKey()
	if err != nil {
		return
	}
	nextRateCleanup := time.Now()
	nextReminderScan := time.Now()
	nextQueueErrorLog := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if time.Now().After(nextReminderScan) {
			scanCtx, cancelScan := context.WithTimeout(ctx, 10*time.Second)
			scanErr := processInterviewReminders(scanCtx, db)
			cancelScan()
			if scanErr != nil && ctx.Err() == nil {
				log.Print("Interview reminder processing failed")
			}
			appScanCtx, cancelAppScan := context.WithTimeout(ctx, 10*time.Second)
			appScanErr := processApplicationReminders(appScanCtx, db)
			cancelAppScan()
			if appScanErr != nil && ctx.Err() == nil {
				log.Print("Application reminder processing failed")
			}
			if os.Getenv("ENABLE_JOB_ALERT_SCANNER") == "true" {
				alertScanCtx, cancelAlertScan := context.WithTimeout(ctx, 10*time.Second)
				alertScanErr := processDueJobAlerts(alertScanCtx, db)
				cancelAlertScan()
				if alertScanErr != nil && ctx.Err() == nil {
					log.Print("Job alert processing failed")
				}
			}
			nextReminderScan = time.Now().Add(30 * time.Second)
		}
		if time.Now().After(nextRateCleanup) {
			cleanupCtx, cancelCleanup := context.WithTimeout(ctx, 10*time.Second)
			_, _ = db.ExecContext(cleanupCtx, "DELETE FROM auth_rate_limits WHERE window_started<now()-interval '1 day'")
			cancelCleanup()
			nextRateCleanup = time.Now().Add(5 * time.Minute)
		}
		// Exhausted leases are dead-lettered after worker crashes as well as failures.
		maintenanceCtx, cancelMaintenance := context.WithTimeout(ctx, 10*time.Second)
		cleanupErr := deadLetterExpiredEmail(maintenanceCtx, db)
		cancelMaintenance()
		if cleanupErr != nil && ctx.Err() == nil && time.Now().After(nextQueueErrorLog) {
			log.Print("Email queue maintenance unavailable")
			nextQueueErrorLog = time.Now().Add(time.Minute)
		}
		claimCtx, cancelClaim := context.WithTimeout(ctx, 10*time.Second)
		id, kind, recipient, encrypted, attempts, claimErr := claimEmail(claimCtx, db, os.Getenv("ENABLE_JOB_ALERT_SCANNER") == "true")
		cancelClaim()
		err = claimErr
		if err != nil {
			if err != sql.ErrNoRows && ctx.Err() == nil && time.Now().After(nextQueueErrorLog) {
				log.Print("Email queue claim unavailable")
				nextQueueErrorLog = time.Now().Add(time.Minute)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
			continue
		}
		payload, err := unseal(key, encrypted)
		if err == nil {
			var current bool
			var interviewStart time.Time
			var interviewZone, alertName string
			var alertCount int
			checkCtx, cancelCheck := context.WithTimeout(ctx, 10*time.Second)
			switch kind {
			case "verification":
				current, err = currentVerificationEmail(checkCtx, db, recipient, otpMAC(key, recipient, payload), id, attempts)
			case "password_reset":
				current, err = currentResetEmail(checkCtx, db, recipient, tokenDigest(payload), id, attempts)
			case "interview_reminder":
				current, interviewStart, interviewZone, err = currentInterviewEmail(checkCtx, db, recipient, id, attempts, payload)
			case "application_reminder":
				current, err = currentApplicationEmail(checkCtx, db, recipient, id, attempts, payload)
			case "password_alert":
				current, err = currentPasswordAlert(checkCtx, db, recipient, id, attempts, payload)
			case "welcome":
				current, err = currentWelcomeEmail(checkCtx, db, recipient, id, attempts, payload)
			case "login_alert":
				current, err = currentLoginAlert(checkCtx, db, recipient, id, attempts, payload)
			case "job_alert":
				current, alertName, alertCount, err = currentJobAlertEmail(checkCtx, db, recipient, id, attempts, payload)
			case "referral_event":
				current, err = currentReferralEmail(checkCtx, db, recipient, id, attempts, payload)
			default:
				err = errors.New("unsupported email kind")
			}
			cancelCheck()
			if err != nil && ctx.Err() == nil && time.Now().After(nextQueueErrorLog) {
				log.Print("Email eligibility check failed")
				nextQueueErrorLog = time.Now().Add(time.Minute)
			}
			if err == nil && !current {
				updateCtx, cancelUpdate := context.WithTimeout(ctx, 10*time.Second)
				_, updateErr := db.ExecContext(updateCtx, "UPDATE email_queue SET status='dead',encrypted_payload=NULL,lease_until=NULL WHERE id=$1 AND status='processing' AND attempts=$2 AND lease_until>now()", id, attempts)
				cancelUpdate()
				if updateErr != nil && ctx.Err() == nil {
					log.Print("Email queue state update failed")
				}
				continue
			}
			if err == nil {
				if kind == "verification" {
					err = sendVerification(recipient, payload)
				} else if kind == "password_reset" {
					err = sendReset(recipient, payload)
				} else if kind == "interview_reminder" {
					err = sendInterviewReminder(recipient, interviewStart, interviewZone)
				} else if kind == "application_reminder" {
					err = sendApplicationReminder(recipient)
				} else if kind == "welcome" {
					err = sendWelcome(recipient)
				} else if kind == "login_alert" {
					err = sendLoginAlert(recipient)
				} else if kind == "job_alert" {
					err = sendJobAlert(recipient, alertName, alertCount)
				} else if kind == "referral_event" {
					err = sendReferralEvent(recipient, payload)
				} else {
					err = sendPasswordAlert(recipient, payload)
				}
				if err != nil && ctx.Err() == nil && time.Now().After(nextQueueErrorLog) {
					log.Print("Email delivery attempt failed")
					nextQueueErrorLog = time.Now().Add(time.Minute)
				}
			}
		}
		finishCtx, cancelFinish := context.WithTimeout(ctx, 10*time.Second)
		_, updateErr := finishEmailAttempt(finishCtx, db, id, attempts, err == nil)
		cancelFinish()
		if updateErr != nil && ctx.Err() == nil {
			log.Print("Email queue state update failed")
		}

	}
}
func finishEmailAttempt(ctx context.Context, database *sql.DB, id int64, attempt int, sent bool) (bool, error) {
	if id <= 0 || attempt < 1 || attempt > 5 {
		return false, errors.New("invalid email attempt")
	}
	var result sql.Result
	var err error
	if sent {
		result, err = database.ExecContext(ctx, "UPDATE email_queue SET status='sent',encrypted_payload=NULL,sent_at=now(),lease_until=NULL WHERE id=$1 AND status='processing' AND attempts=$2", id, attempt)
	} else if attempt >= 5 {
		result, err = database.ExecContext(ctx, "UPDATE email_queue SET status='dead',encrypted_payload=NULL,lease_until=NULL WHERE id=$1 AND status='processing' AND attempts=$2", id, attempt)
	} else {
		delay := 1 << uint(attempt)
		result, err = database.ExecContext(ctx, "UPDATE email_queue SET status='pending',available_at=now()+$2*interval '1 minute',lease_until=NULL WHERE id=$1 AND status='processing' AND attempts=$3", id, delay, attempt)
	}
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}
func deadLetterExpiredEmail(ctx context.Context, database *sql.DB) error {
	_, err := database.ExecContext(ctx, "UPDATE email_queue SET status='dead',encrypted_payload=NULL,lease_until=NULL WHERE status='processing' AND lease_until<now() AND attempts>=5")
	return err
}
func claimEmail(ctx context.Context, database *sql.DB, alertsEnabled bool) (id int64, kind, recipient string, encrypted []byte, attempts int, err error) {
	err = database.QueryRowContext(ctx, `WITH picked AS (SELECT id FROM email_queue WHERE attempts<5 AND ($1 OR kind<>'job_alert') AND ((status='pending' AND available_at<=now()) OR (status='processing' AND lease_until<now())) ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1) UPDATE email_queue q SET status='processing',lease_until=now()+interval '2 minutes',attempts=q.attempts+1 FROM picked WHERE q.id=picked.id RETURNING q.id,q.kind,q.recipient,q.encrypted_payload,q.attempts`, alertsEnabled).Scan(&id, &kind, &recipient, &encrypted, &attempts)
	return
}
func currentVerificationEmail(ctx context.Context, database *sql.DB, recipient, mac string, id int64, attempt int) (bool, error) {
	var current bool
	err := database.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM registration_codes c JOIN email_queue q ON q.recipient=c.email WHERE c.email=$1 AND c.code_mac=$2 AND c.expires_at>now() AND c.attempts<5 AND q.id=$3 AND q.attempts=$4 AND q.status='processing' AND q.kind='verification' AND q.lease_until>now())", recipient, mac, id, attempt).Scan(&current)
	return current, err
}
func currentResetEmail(ctx context.Context, database *sql.DB, recipient, digest string, id int64, attempt int) (bool, error) {
	var current bool
	err := database.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM password_resets p JOIN users u ON u.id=p.user_id JOIN email_queue q ON q.recipient=u.email WHERE u.email=$1 AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL AND p.token_hash=$2 AND p.expires>now() AND q.id=$3 AND q.attempts=$4 AND q.status='processing' AND q.kind='password_reset' AND q.lease_until>now())", recipient, digest, id, attempt).Scan(&current)
	return current, err
}
func currentWelcomeEmail(ctx context.Context, database *sql.DB, recipient string, id int64, attempt int, payload string) (bool, error) {
	if payload != "welcome" {
		return false, errors.New("invalid welcome payload")
	}
	var current bool
	err := database.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM email_queue q JOIN users u ON u.email=q.recipient WHERE q.id=$1 AND q.attempts=$2 AND q.status='processing' AND q.lease_until>now() AND q.kind='welcome' AND q.recipient=$3 AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL)`, id, attempt, recipient).Scan(&current)
	return current, err
}
