-- Existing messages remain unread until their recipient opens the conversation.
ALTER TABLE referral_messages ADD COLUMN read_at timestamptz;
CREATE INDEX referral_unread_messages_idx ON referral_messages(referral_id, sender_id) WHERE read_at IS NULL;
