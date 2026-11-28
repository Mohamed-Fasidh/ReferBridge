DO $$
DECLARE constraint_row record;
BEGIN
 IF EXISTS (SELECT 1 FROM pg_constraint c JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=ANY(c.conkey)
  WHERE c.conrelid='referrals'::regclass AND c.contype='c' AND a.attname='status' AND cardinality(c.conkey)<>1)
 THEN RAISE EXCEPTION 'Unsupported multi-column referral status constraint'; END IF;
 FOR constraint_row IN SELECT c.conname FROM pg_constraint c JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=ANY(c.conkey)
  WHERE c.conrelid='referrals'::regclass AND c.contype='c' AND a.attname='status'
 LOOP EXECUTE format('ALTER TABLE referrals DROP CONSTRAINT %I',constraint_row.conname); END LOOP;
END $$;
ALTER TABLE referrals ADD CONSTRAINT referrals_status_check CHECK(status IN ('pending','accepted','declined','withdrawn'));
CREATE TABLE referral_status_history (
 id bigserial PRIMARY KEY,
 referral_id bigint NOT NULL REFERENCES referrals(id) ON DELETE CASCADE,
 status text NOT NULL CHECK(status IN ('pending','accepted','declined','withdrawn')),
 recorded_at timestamptz NOT NULL DEFAULT now(),
 origin text NOT NULL CHECK(origin IN ('migration_snapshot','created','changed'))
);
INSERT INTO referral_status_history(referral_id,status,origin) SELECT id,status,'migration_snapshot' FROM referrals;
CREATE INDEX referral_history_idx ON referral_status_history(referral_id,id);
CREATE FUNCTION record_referral_status() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  INSERT INTO referral_status_history(referral_id,status,origin) VALUES(NEW.id,NEW.status,'created');
 ELSIF NEW.status IS DISTINCT FROM OLD.status THEN
  INSERT INTO referral_status_history(referral_id,status,origin) VALUES(NEW.id,NEW.status,'changed');
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER referral_status_history_trigger AFTER INSERT OR UPDATE OF status ON referrals FOR EACH ROW EXECUTE FUNCTION record_referral_status();
CREATE OR REPLACE FUNCTION notify_referral_event() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE recipient bigint; event_key text; event_title text; event_body text;
BEGIN
 IF TG_OP='INSERT' THEN
  SELECT owner_id INTO recipient FROM jobs WHERE id=NEW.job_id;
  IF recipient IS NULL OR recipient=NEW.user_id THEN RETURN NEW; END IF;
  event_key='referral:' || NEW.id || ':created';event_title='Referral request received';event_body='A referral request is awaiting your response.';
 ELSIF NEW.status IS DISTINCT FROM OLD.status AND NEW.status IN ('accepted','declined') THEN
  recipient=NEW.user_id;event_key='referral:' || NEW.id || ':' || NEW.status;event_title='Referral request updated';event_body='Your referral request was ' || NEW.status || '.';
 ELSIF NEW.status IS DISTINCT FROM OLD.status AND NEW.status='withdrawn' THEN
  SELECT owner_id INTO recipient FROM jobs WHERE id=NEW.job_id;
  IF recipient IS NULL OR recipient=NEW.user_id THEN RETURN NEW; END IF;
  event_key='referral:' || NEW.id || ':withdrawn';event_title='Referral request updated';event_body='A referral request was withdrawn.';
 ELSE RETURN NEW;
 END IF;
 IF COALESCE((SELECT referral_in_app FROM notification_preferences WHERE user_id=recipient),true) THEN
  INSERT INTO notifications(user_id,kind,title,body,dedupe_key) VALUES(recipient,'referral',event_title,event_body,event_key) ON CONFLICT(user_id,dedupe_key) DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
