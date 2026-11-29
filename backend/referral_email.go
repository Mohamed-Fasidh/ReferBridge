package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

type referralEmailPayload struct {
	ReferralID int64  `json:"referral_id"`
	MessageID  int64  `json:"message_id,omitempty"`
	Event      string `json:"event"`
}

func validReferralEmailPayload(data referralEmailPayload) bool {
	if data.ReferralID <= 0 {
		return false
	}
	switch data.Event {
	case "requested", "accepted", "declined":
		return data.MessageID == 0
	case "message":
		return data.MessageID > 0
	default:
		return false
	}
}

// The caller holds the participant locks and commits the event and email
// together. No message text or personal details are included in the payload.
func enqueueReferralEmail(ctx context.Context, tx *sql.Tx, recipientID int64, data referralEmailPayload) error {
	if !validReferralEmailPayload(data) || recipientID <= 0 {
		return errors.New("invalid referral email")
	}
	var email string
	err := tx.QueryRowContext(ctx, `SELECT u.email FROM users u JOIN notification_preferences p ON p.user_id=u.id
WHERE u.id=$1 AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL AND u.deleted_at IS NULL
AND (($2='message' AND p.message_email) OR ($2<>'message' AND p.referral_email))`, recipientID, data.Event).Scan(&email)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	plain, err := json.Marshal(data)
	if err != nil {
		return err
	}
	key, err := queueKey()
	if err != nil {
		return err
	}
	encrypted, err := seal(key, string(plain))
	if err != nil {
		return err
	}
	var messageID any
	if data.MessageID > 0 {
		messageID = data.MessageID
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO email_queue(kind,recipient,encrypted_payload,referral_id,referral_message_id) VALUES('referral_event',$1,$2,$3,$4)`, email, encrypted, data.ReferralID, messageID)
	return err
}

func sendReferralEvent(email, payload string) error {
	var data referralEmailPayload
	if err := json.Unmarshal([]byte(payload), &data); err != nil || !validReferralEmailPayload(data) {
		return errors.New("invalid referral email payload")
	}
	text := "You have a referral update. Sign in to ReferBridge to review it."
	if data.Event == "message" {
		text = "You have a new referral message. Sign in to ReferBridge to read it."
	}
	return sendMail(email, "ReferBridge referral update", text)
}

// Revalidate the lease, user, preference, relationship and event immediately
// before sending. A concurrent change after this check can still race delivery.
func currentReferralEmail(ctx context.Context, database *sql.DB, recipient string, id int64, attempt int, payload string) (bool, error) {
	var data referralEmailPayload
	if err := json.Unmarshal([]byte(payload), &data); err != nil || !validReferralEmailPayload(data) {
		return false, errors.New("invalid referral email payload")
	}
	var current bool
	err := database.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM email_queue q
 JOIN referrals r ON r.id=q.referral_id
 JOIN users requester ON requester.id=r.user_id
 JOIN users owner ON owner.id=r.owner_id
 JOIN users u ON u.email=q.recipient
 JOIN notification_preferences p ON p.user_id=u.id
 LEFT JOIN referral_messages m ON m.id=q.referral_message_id AND m.referral_id=r.id
 WHERE q.id=$1 AND q.attempts=$2 AND q.status='processing'
 AND q.lease_until>clock_timestamp() AND q.kind='referral_event' AND q.recipient=$3
 AND q.referral_id=$4 AND u.email_verified_at IS NOT NULL
 AND u.suspended_at IS NULL AND u.deleted_at IS NULL
 AND requester.email_verified_at IS NOT NULL AND requester.suspended_at IS NULL AND requester.deleted_at IS NULL
 AND owner.email_verified_at IS NOT NULL AND owner.suspended_at IS NULL AND owner.deleted_at IS NULL
 AND NOT EXISTS(SELECT 1 FROM user_blocks b WHERE (b.blocker_id=r.user_id AND b.blocked_id=r.owner_id) OR (b.blocker_id=r.owner_id AND b.blocked_id=r.user_id))
 AND (
  ($5='requested' AND $6=0 AND q.referral_message_id IS NULL AND u.id=r.owner_id AND p.referral_email AND r.status='pending')
  OR ($5 IN ('accepted','declined') AND $6=0 AND q.referral_message_id IS NULL AND u.id=r.user_id AND p.referral_email AND r.status=$5)
  OR ($5='message' AND q.referral_message_id=$6 AND p.message_email AND m.read_at IS NULL
      AND ((u.id=r.owner_id AND m.sender_id=r.user_id) OR (u.id=r.user_id AND m.sender_id=r.owner_id)))
 ))`, id, attempt, recipient, data.ReferralID, data.Event, data.MessageID).Scan(&current)
	return current, err
}
