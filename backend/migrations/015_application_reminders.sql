ALTER TABLE applications ADD COLUMN reminder_at timestamptz;
ALTER TABLE applications ADD COLUMN reminder_generation bigint NOT NULL DEFAULT 0;
ALTER TABLE applications ADD COLUMN reminder_delivered_generation bigint NOT NULL DEFAULT 0;
ALTER TABLE notification_preferences ADD COLUMN application_in_app boolean NOT NULL DEFAULT true;
ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_kind_check CHECK(kind IN ('referral','message','interview','connection','application'));
ALTER TABLE notifications ADD COLUMN application_id bigint REFERENCES applications(id) ON DELETE SET NULL;
CREATE INDEX applications_reminder_due_idx ON applications(reminder_at,id) WHERE reminder_at IS NOT NULL;
CREATE FUNCTION application_reminder_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.reminder_at IS DISTINCT FROM OLD.reminder_at THEN
  NEW.reminder_generation=OLD.reminder_generation+1;
  UPDATE notifications SET obsolete_at=now() WHERE application_id=OLD.id AND kind='application' AND obsolete_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER application_reminder_change_trigger BEFORE UPDATE OF reminder_at ON applications FOR EACH ROW EXECUTE FUNCTION application_reminder_change();
CREATE FUNCTION application_reminder_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 UPDATE notifications SET obsolete_at=now() WHERE application_id=OLD.id AND kind='application' AND obsolete_at IS NULL;
 RETURN OLD;
END $$;
CREATE TRIGGER application_reminder_delete_trigger BEFORE DELETE ON applications FOR EACH ROW EXECUTE FUNCTION application_reminder_delete();
