ALTER TABLE referrals ADD COLUMN owner_id bigint REFERENCES users(id);
ALTER TABLE referrals ADD COLUMN title_snapshot text;
ALTER TABLE referrals ADD COLUMN company_snapshot text;
UPDATE referrals r SET owner_id=j.owner_id,title_snapshot=j.title,company_snapshot=j.company FROM jobs j WHERE j.id=r.job_id;
ALTER TABLE referrals ALTER COLUMN owner_id SET NOT NULL;
ALTER TABLE referrals ALTER COLUMN title_snapshot SET NOT NULL;
ALTER TABLE referrals ALTER COLUMN company_snapshot SET NOT NULL;
ALTER TABLE referrals ALTER COLUMN job_id DROP NOT NULL;
DO $$
DECLARE fk record;
BEGIN
 IF EXISTS (SELECT 1 FROM pg_constraint c JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=ANY(c.conkey)
  WHERE c.conrelid='referrals'::regclass AND c.confrelid='jobs'::regclass AND c.contype='f' AND a.attname='job_id' AND cardinality(c.conkey)<>1)
 THEN RAISE EXCEPTION 'Unsupported multi-column referral/job foreign key'; END IF;
 FOR fk IN SELECT c.conname FROM pg_constraint c JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=ANY(c.conkey)
  WHERE c.conrelid='referrals'::regclass AND c.confrelid='jobs'::regclass AND c.contype='f' AND a.attname='job_id' AND cardinality(c.conkey)=1
 LOOP EXECUTE format('ALTER TABLE referrals DROP CONSTRAINT %I',fk.conname); END LOOP;
END $$;
ALTER TABLE referrals ADD CONSTRAINT referrals_job_retained_fkey FOREIGN KEY(job_id) REFERENCES jobs(id) ON DELETE SET NULL;
CREATE FUNCTION snapshot_referral_job() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 SELECT owner_id,title,company INTO NEW.owner_id,NEW.title_snapshot,NEW.company_snapshot FROM jobs WHERE id=NEW.job_id;
 IF NEW.owner_id IS NULL OR NEW.owner_id=NEW.user_id THEN RAISE EXCEPTION 'Referral requires another user''s listing'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER referral_job_snapshot_trigger BEFORE INSERT ON referrals FOR EACH ROW EXECUTE FUNCTION snapshot_referral_job();
CREATE OR REPLACE FUNCTION notify_referral_event() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE recipient bigint; event_key text; event_title text; event_body text;
BEGIN
 IF TG_OP='INSERT' THEN
  recipient=NEW.owner_id;event_key='referral:' || NEW.id || ':created';event_title='Referral request received';event_body='A referral request is awaiting your response.';
 ELSIF NEW.status IS DISTINCT FROM OLD.status AND NEW.status IN ('accepted','declined') THEN
  recipient=NEW.user_id;event_key='referral:' || NEW.id || ':' || NEW.status;event_title='Referral request updated';event_body='Your referral request was ' || NEW.status || '.';
 ELSIF NEW.status IS DISTINCT FROM OLD.status AND NEW.status='withdrawn' THEN
  recipient=NEW.owner_id;event_key='referral:' || NEW.id || ':withdrawn';event_title='Referral request updated';event_body='A referral request was withdrawn.';
 ELSE RETURN NEW;
 END IF;
 IF recipient IS NOT NULL AND COALESCE((SELECT referral_in_app FROM notification_preferences WHERE user_id=recipient),true) THEN
  INSERT INTO notifications(user_id,kind,title,body,dedupe_key) VALUES(recipient,'referral',event_title,event_body,event_key) ON CONFLICT(user_id,dedupe_key) DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION notify_referral_message() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE requester bigint; owner bigint; recipient bigint;
BEGIN
 SELECT user_id,owner_id INTO requester,owner FROM referrals WHERE id=NEW.referral_id;
 IF NEW.sender_id=requester THEN recipient=owner;
 ELSIF NEW.sender_id=owner THEN recipient=requester;
 ELSE RETURN NEW; END IF;
 IF recipient IS NOT NULL AND recipient<>NEW.sender_id AND COALESCE((SELECT message_in_app FROM notification_preferences WHERE user_id=recipient),true) THEN
  INSERT INTO notifications(user_id,kind,title,body,dedupe_key) VALUES(recipient,'message','New referral message','You have a new referral message.','message:' || NEW.id) ON CONFLICT(user_id,dedupe_key) DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
