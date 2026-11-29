-- Payloads are only account IDs. No message text, token or email is published.
CREATE FUNCTION publish_notification_update() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_notify('referbridge_live_update', COALESCE(NEW.user_id, OLD.user_id)::text);
 RETURN NULL;
END $$;
CREATE TRIGGER notification_live_update AFTER INSERT OR UPDATE OR DELETE ON notifications
 FOR EACH ROW EXECUTE FUNCTION publish_notification_update();

CREATE FUNCTION publish_referral_message_update() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE r record;
BEGIN
 SELECT user_id, owner_id INTO r FROM referrals WHERE id=COALESCE(NEW.referral_id, OLD.referral_id);
 IF r.user_id IS NOT NULL THEN PERFORM pg_notify('referbridge_live_update', r.user_id::text); END IF;
 IF r.owner_id IS NOT NULL AND r.owner_id IS DISTINCT FROM r.user_id THEN PERFORM pg_notify('referbridge_live_update', r.owner_id::text); END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER referral_message_live_update AFTER INSERT OR UPDATE OR DELETE ON referral_messages
 FOR EACH ROW EXECUTE FUNCTION publish_referral_message_update();
