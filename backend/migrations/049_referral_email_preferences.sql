-- Referral and message emails are opt-in. Queue references allow eligibility
-- to be rechecked after a referral is withdrawn, blocked or deleted.
ALTER TABLE notification_preferences ADD COLUMN referral_email boolean NOT NULL DEFAULT false;
ALTER TABLE notification_preferences ADD COLUMN message_email boolean NOT NULL DEFAULT false;
ALTER TABLE email_queue ADD COLUMN referral_id bigint REFERENCES referrals(id) ON DELETE SET NULL;
ALTER TABLE email_queue ADD COLUMN referral_message_id bigint REFERENCES referral_messages(id) ON DELETE SET NULL;
CREATE INDEX email_queue_referral_pending_idx ON email_queue(referral_id,kind) WHERE status IN ('pending','processing');
