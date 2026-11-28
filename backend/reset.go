package main

import (
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"strings"
	"time"
)

func tokenDigest(t string) string { h := sha256.Sum256([]byte(t)); return hex.EncodeToString(h[:]) }
func sendReset(email, token string) error {
	base, e := url.Parse(os.Getenv("PUBLIC_URL"))
	if e != nil || base.Host == "" || (base.Scheme != "https" && !(base.Scheme == "http" && (base.Hostname() == "localhost" || base.Hostname() == "127.0.0.1"))) {
		return fmt.Errorf("invalid PUBLIC_URL")
	}
	base.Path = "/reset-password"
	base.RawQuery = ""
	base.Fragment = "token=" + token
	return sendMail(email, "Reset your ReferBridge password", "Reset your password using this link (expires in 30 minutes):\r\n"+base.String()+"\r\n\r\nIf you did not request this, ignore this email.")
}
func sendVerification(email, code string) error {
	return sendMail(email, "Verify your ReferBridge email", "Your verification code is "+code+". If you did not request this, ignore this email.")
}
func sendWelcome(email string) error {
	return sendMail(email, "Welcome to ReferBridge", "Your email is verified. Sign in to explore opportunities and manage your career network.")
}
func sendLoginAlert(email string) error {
	return sendMail(email, "ReferBridge sign-in notice", "Your ReferBridge account was signed in. If this was not you, reset your password and review your active sessions.")
}
func sendInterviewReminder(email string, start time.Time, zone string) error {
	location, err := time.LoadLocation(zone)
	if err != nil {
		return err
	}
	when := start.In(location).Format("2006-01-02 15:04 MST (-07:00)")
	return sendMail(email, "Upcoming ReferBridge interview", "You have an interview scheduled for "+when+" ("+zone+"). Please sign in to review the current details.")
}
func sendApplicationReminder(email string) error {
	return sendMail(email, "ReferBridge application reminder", "You have a scheduled application reminder. Please sign in to review your applications.")
}
func sendPasswordAlert(email, event string) error {
	if event != "changed" && event != "reset" {
		return fmt.Errorf("invalid security event")
	}
	return sendMail(email, "ReferBridge password security notice", "Your ReferBridge password was "+event+". If you did not do this, contact support and secure your account.")
}
func sendMail(email, subject, content string) error {
	host, port, from := os.Getenv("SMTP_HOST"), os.Getenv("SMTP_PORT"), os.Getenv("SMTP_FROM")
	if err := validateMailHeaders(email, subject); err != nil {
		return err
	}
	a, e := mail.ParseAddress(from)
	if e != nil || a.Address != from || strings.ContainsAny(from, "\r\n") {
		return fmt.Errorf("invalid SMTP_FROM")
	}
	if os.Getenv("EMAIL_PROVIDER") == "resend" {
		return sendResendEmail(http.DefaultClient, "https://api.resend.com/emails", os.Getenv("RESEND_API_KEY"), from, email, subject, content)
	}
	if os.Getenv("EMAIL_PROVIDER") == "brevo" {
		return sendBrevoEmail(http.DefaultClient, "https://api.brevo.com/v3/smtp/email", os.Getenv("BREVO_API_KEY"), from, email, subject, content)
	}
	if provider := os.Getenv("EMAIL_PROVIDER"); provider != "" && provider != "smtp" {
		return fmt.Errorf("unsupported email provider")
	}
	conn, e := net.DialTimeout("tcp", net.JoinHostPort(host, port), 5*time.Second)
	if e != nil {
		return e
	}
	defer conn.Close()
	if e = conn.SetDeadline(time.Now().Add(10 * time.Second)); e != nil {
		return e
	}
	c, e := smtp.NewClient(conn, host)
	if e != nil {
		return e
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if e = c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); e != nil {
			return e
		}
	} else if os.Getenv("SMTP_ALLOW_LOCAL_PLAINTEXT") != "true" || host != "mailpit" || os.Getenv("SMTP_USER") != "" {
		return fmt.Errorf("SMTP STARTTLS required")
	}
	if user := os.Getenv("SMTP_USER"); user != "" {
		if e = c.Auth(smtp.PlainAuth("", user, os.Getenv("SMTP_PASSWORD"), host)); e != nil {
			return e
		}
	}
	if e = c.Mail(from); e != nil {
		return e
	}
	if e = c.Rcpt(email); e != nil {
		return e
	}
	w, e := c.Data()
	if e != nil {
		return e
	}
	_, e = fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n", from, email, subject, content)
	if e != nil {
		return e
	}
	return w.Close()
}
func validateMailHeaders(email, subject string) error {
	if strings.ContainsAny(email, "\r\n") || strings.ContainsAny(subject, "\r\n") || subject == "" {
		return fmt.Errorf("invalid email headers")
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 {
		return fmt.Errorf("invalid email recipient")
	}
	return nil
}
func forgotPassword(w http.ResponseWriter, r *http.Request) {
	email, ok := validEmail(body(w, r)["email"])
	if !ok {
		fail(w, 400, "Enter a valid email address")
		return
	}
	allowed, err := consumeAuthRate(r.Context(), db, "password-recovery", email, 5, 3600)
	if err != nil {
		fail(w, 503, "Recovery temporarily unavailable")
		return
	}
	if !allowed {
		reply(w, 200, map[string]string{"message": "If an account exists, a reset link will be sent. Check your inbox and spam folder."})
		return
	}
	allowed, err = consumeAuthRate(r.Context(), db, "password-recovery-ip", clientNetworkSubject(r), 50, 3600)
	if err != nil {
		fail(w, 503, "Recovery temporarily unavailable")
		return
	}
	if !allowed {
		reply(w, 200, map[string]string{"message": "If an account exists, a reset link will be sent. Check your inbox and spam folder."})
		return
	}
	key, err := queueKey()
	if err != nil {
		fail(w, 503, "Recovery temporarily unavailable")
		return
	}
	token := random()
	encrypted, err := seal(key, token)
	if err != nil {
		fail(w, 503, "Recovery temporarily unavailable")
		return
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Recovery temporarily unavailable")
		return
	}
	defer tx.Rollback()
	var id int64
	// Lock the user before reset rows, matching login and password change.
	err = tx.QueryRowContext(r.Context(), "SELECT id FROM users WHERE email=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL FOR UPDATE", email).Scan(&id)
	if err == sql.ErrNoRows {
		reply(w, 200, map[string]string{"message": "If an account exists, a reset link will be sent. Check your inbox and spam folder."})
		return
	}
	if err != nil {
		fail(w, 503, "Recovery temporarily unavailable")
		return
	}
	err = tx.QueryRowContext(r.Context(), `INSERT INTO password_resets(user_id,token_hash,expires,requested_at)
 SELECT id,$2,now()+interval '30 minutes',now() FROM users WHERE email=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL
 ON CONFLICT(user_id) DO UPDATE SET token_hash=EXCLUDED.token_hash,expires=EXCLUDED.expires,requested_at=now()
 WHERE password_resets.requested_at < now()-interval '2 minutes' RETURNING user_id`, email, tokenDigest(token)).Scan(&id)
	if err == nil {
		if _, err = tx.ExecContext(r.Context(), "UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE kind='password_reset' AND recipient=$1 AND status='pending'", email); err != nil {
			fail(w, 503, "Recovery temporarily unavailable")
			return
		}
		if _, err = tx.ExecContext(r.Context(), "INSERT INTO email_queue(kind,recipient,encrypted_payload) VALUES('password_reset',$1,$2)", email, encrypted); err != nil {
			fail(w, 503, "Recovery temporarily unavailable")
			return
		}
	} else if err != sql.ErrNoRows {
		fail(w, 503, "Recovery temporarily unavailable")
		return
	}
	if tx.Commit() != nil {
		fail(w, 503, "Recovery temporarily unavailable")
		return
	}
	reply(w, 200, map[string]string{"message": "If an account exists, a reset link will be sent. Check your inbox and spam folder."})
}
func resetPassword(w http.ResponseWriter, r *http.Request) {
	b := body(w, r)
	t, p := b["token"], b["password"]
	if len(t) != 64 || !validNewPassword(p) || p != b["confirm_password"] {
		fail(w, 400, "Enter a valid reset link and matching passwords of 12–128 characters including an uppercase letter, a lowercase letter, a number and a special character")
		return
	}
	salt := random()
	stored := salt + ":" + hash(salt, p)
	tx, e := db.BeginTx(r.Context(), nil)
	if e != nil {
		fail(w, 503, "Try again later")
		return
	}
	defer tx.Rollback()
	var id int64

	e = tx.QueryRowContext(r.Context(), "SELECT user_id FROM password_resets WHERE token_hash=$1 AND expires>now()", tokenDigest(t)).Scan(&id)
	if e == sql.ErrNoRows {
		fail(w, 400, "Reset link is invalid or expired. Request a new link.")
		return
	}
	if e != nil {
		fail(w, 503, "Try again later")
		return
	}
	var lockedID int64
	e = tx.QueryRowContext(r.Context(), "SELECT id FROM users WHERE id=$1 AND email_verified_at IS NOT NULL AND suspended_at IS NULL FOR UPDATE", id).Scan(&lockedID)
	if e == sql.ErrNoRows {
		fail(w, 400, "Reset link is invalid or expired. Request a new link.")
		return
	}
	if e != nil {
		fail(w, 503, "Try again later")
		return
	}
	e = tx.QueryRowContext(r.Context(), "DELETE FROM password_resets WHERE user_id=$1 AND token_hash=$2 AND expires>clock_timestamp() RETURNING user_id", id, tokenDigest(t)).Scan(&lockedID)
	if e == sql.ErrNoRows {
		fail(w, 400, "Reset link is invalid or expired. Request a new link.")
		return
	}
	if e != nil {
		fail(w, 503, "Try again later")
		return
	}

	if _, e = tx.Exec("UPDATE users SET password=$1 WHERE id=$2", stored, id); e == nil {
		_, e = tx.Exec("DELETE FROM sessions WHERE user_id=$1", id)
	}
	if e == nil {
		_, e = tx.ExecContext(r.Context(), "INSERT INTO notifications(user_id,kind,title,body,dedupe_key) VALUES($1,'security','Password reset','Your password was reset and your sessions were signed out.','password-reset:' || $2)", id, random())
	}
	if e == nil {
		e = enqueuePasswordAlert(r.Context(), tx, id, "reset")
	}
	if e != nil || tx.Commit() != nil {
		fail(w, 500, "Password update failed")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
