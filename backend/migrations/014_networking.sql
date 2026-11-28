ALTER TABLE users ADD COLUMN profile_visibility text NOT NULL DEFAULT 'private' CHECK(profile_visibility IN ('private','members','connections'));
CREATE TABLE user_blocks (
 blocker_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 blocked_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(blocker_id,blocked_id),
 CHECK(blocker_id<>blocked_id)
);
CREATE TABLE professional_connections (
 id bigserial PRIMARY KEY,
 requester_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 recipient_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 pair_low bigint GENERATED ALWAYS AS (LEAST(requester_id,recipient_id)) STORED,
 pair_high bigint GENERATED ALWAYS AS (GREATEST(requester_id,recipient_id)) STORED,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','accepted','rejected')),
 generation bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK(requester_id<>recipient_id),
 UNIQUE(pair_low,pair_high)
);
CREATE INDEX connection_recipient_status_idx ON professional_connections(recipient_id,status,id DESC);
CREATE INDEX connection_requester_status_idx ON professional_connections(requester_id,status,id DESC);
ALTER TABLE notification_preferences ADD COLUMN connection_in_app boolean NOT NULL DEFAULT true;
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN ('referral','message','interview','connection'));
CREATE FUNCTION notify_connection_event() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE target bigint; event_key text; event_title text; event_body text;
BEGIN
 IF TG_OP='INSERT' THEN
  target=NEW.recipient_id;event_key='connection:' || NEW.id || ':' || NEW.generation || ':request';
  event_title='Connection request';event_body='You have a connection request to review.';
 ELSIF NEW.status='pending' AND NEW.status IS DISTINCT FROM OLD.status THEN
  target=NEW.recipient_id;event_key='connection:' || NEW.id || ':' || NEW.generation || ':request';
  event_title='Connection request';event_body='You have a connection request to review.';
 ELSIF NEW.status IS DISTINCT FROM OLD.status AND NEW.status IN ('accepted','rejected') THEN
  target=NEW.requester_id;event_key='connection:' || NEW.id || ':' || NEW.generation || ':' || NEW.status;
  event_title='Connection request updated';event_body='Your connection request was ' || NEW.status || '.';
 ELSE RETURN NEW;
 END IF;
 IF COALESCE((SELECT connection_in_app FROM notification_preferences WHERE user_id=target),true) THEN
  INSERT INTO notifications(user_id,kind,title,body,dedupe_key) VALUES(target,'connection',event_title,event_body,event_key) ON CONFLICT(user_id,dedupe_key) DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER connection_notification_trigger AFTER INSERT OR UPDATE OF status ON professional_connections FOR EACH ROW EXECUTE FUNCTION notify_connection_event();
