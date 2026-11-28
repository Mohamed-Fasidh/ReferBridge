ALTER TABLE notification_preferences ADD COLUMN interview_in_app boolean NOT NULL DEFAULT true;
ALTER TABLE interviews ADD COLUMN reminder_generation bigint NOT NULL DEFAULT 1;
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN ('referral','message','interview'));
ALTER TABLE notifications ADD COLUMN interview_id bigint REFERENCES interviews(id) ON DELETE SET NULL;
ALTER TABLE notifications ADD COLUMN obsolete_at timestamptz;
CREATE TABLE interview_reminder_deliveries (
 id bigserial PRIMARY KEY,
 interview_id bigint NOT NULL REFERENCES interviews(id) ON DELETE CASCADE,
 starts_at timestamptz NOT NULL,
 generation bigint NOT NULL,
 notification_id bigint REFERENCES notifications(id) ON DELETE SET NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(interview_id,generation)
);
CREATE INDEX interviews_scheduled_due_idx ON interviews(starts_at,id) WHERE status='scheduled';
CREATE FUNCTION increment_interview_reminder_generation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.starts_at IS DISTINCT FROM OLD.starts_at OR NEW.status IS DISTINCT FROM OLD.status THEN
  NEW.reminder_generation=OLD.reminder_generation+1;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER interview_reminder_generation_trigger BEFORE UPDATE OF starts_at,status ON interviews FOR EACH ROW EXECUTE FUNCTION increment_interview_reminder_generation();
CREATE FUNCTION invalidate_interview_reminders() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  UPDATE notifications SET obsolete_at=now() WHERE interview_id=OLD.id AND obsolete_at IS NULL;
  RETURN OLD;
 ELSIF NEW.starts_at IS DISTINCT FROM OLD.starts_at OR NEW.status IS DISTINCT FROM OLD.status THEN
  UPDATE notifications SET obsolete_at=now() WHERE interview_id=NEW.id AND obsolete_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER interview_reminder_change_trigger AFTER UPDATE OF starts_at,status ON interviews FOR EACH ROW EXECUTE FUNCTION invalidate_interview_reminders();
CREATE TRIGGER interview_reminder_delete_trigger BEFORE DELETE ON interviews FOR EACH ROW EXECUTE FUNCTION invalidate_interview_reminders();
