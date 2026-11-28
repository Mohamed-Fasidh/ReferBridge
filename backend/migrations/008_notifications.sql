CREATE TABLE notification_preferences (
 user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 referral_in_app boolean NOT NULL DEFAULT true,
 message_in_app boolean NOT NULL DEFAULT true
);
CREATE TABLE notifications (
 id bigserial PRIMARY KEY,
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 kind text NOT NULL CHECK(kind IN ('referral','message')),
 title text NOT NULL,
 body text NOT NULL,
 dedupe_key text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 read_at timestamptz,
 UNIQUE(user_id,dedupe_key)
);
CREATE INDEX notifications_owner_page_idx ON notifications(user_id,id DESC);
CREATE INDEX notifications_owner_unread_idx ON notifications(user_id,id DESC) WHERE read_at IS NULL;
CREATE FUNCTION notify_referral_event() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE recipient bigint; event_key text; event_title text; event_body text;
BEGIN
 IF TG_OP='INSERT' THEN
  SELECT owner_id INTO recipient FROM jobs WHERE id=NEW.job_id;
  IF recipient IS NULL OR recipient=NEW.user_id THEN RETURN NEW; END IF;
  event_key='referral:' || NEW.id || ':created';
  event_title='Referral request received';event_body='A referral request is awaiting your response.';
 ELSIF NEW.status IS DISTINCT FROM OLD.status AND NEW.status IN ('accepted','declined') THEN
  recipient=NEW.user_id;event_key='referral:' || NEW.id || ':' || NEW.status;
  event_title='Referral request updated';event_body='Your referral request was ' || NEW.status || '.';
 ELSE RETURN NEW;
 END IF;
 IF COALESCE((SELECT referral_in_app FROM notification_preferences WHERE user_id=recipient),true) THEN
  INSERT INTO notifications(user_id,kind,title,body,dedupe_key) VALUES(recipient,'referral',event_title,event_body,event_key) ON CONFLICT(user_id,dedupe_key) DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER referral_notification_trigger AFTER INSERT OR UPDATE OF status ON referrals FOR EACH ROW EXECUTE FUNCTION notify_referral_event();
CREATE FUNCTION notify_referral_message() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE requester bigint; owner bigint; recipient bigint;
BEGIN
 SELECT r.user_id,j.owner_id INTO requester,owner FROM referrals r JOIN jobs j ON j.id=r.job_id WHERE r.id=NEW.referral_id;
 IF NEW.sender_id=requester THEN recipient=owner;
 ELSIF NEW.sender_id=owner THEN recipient=requester;
 ELSE RETURN NEW; END IF;
 IF recipient IS NOT NULL AND recipient<>NEW.sender_id AND COALESCE((SELECT message_in_app FROM notification_preferences WHERE user_id=recipient),true) THEN
  INSERT INTO notifications(user_id,kind,title,body,dedupe_key) VALUES(recipient,'message','New referral message','You have a new referral message.','message:' || NEW.id) ON CONFLICT(user_id,dedupe_key) DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER referral_message_notification_trigger AFTER INSERT ON referral_messages FOR EACH ROW EXECUTE FUNCTION notify_referral_message();
