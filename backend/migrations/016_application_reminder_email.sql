ALTER TABLE notification_preferences ADD COLUMN application_email boolean NOT NULL DEFAULT false;
ALTER TABLE email_queue ADD COLUMN application_id bigint REFERENCES applications(id) ON DELETE SET NULL;
ALTER TABLE email_queue ADD COLUMN application_generation bigint;
CREATE TABLE application_email_reminder_deliveries (
 id bigserial PRIMARY KEY,
 application_id bigint NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
 generation bigint NOT NULL,
 email_queue_id bigint REFERENCES email_queue(id) ON DELETE SET NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(application_id,generation)
);
CREATE FUNCTION cancel_pending_application_email() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE application_id=OLD.id AND kind='application_reminder' AND status='pending';
  RETURN OLD;
 ELSIF NEW.reminder_at IS DISTINCT FROM OLD.reminder_at THEN
  UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE application_id=NEW.id AND kind='application_reminder' AND status='pending';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER cancel_application_email_change_trigger AFTER UPDATE OF reminder_at ON applications FOR EACH ROW EXECUTE FUNCTION cancel_pending_application_email();
CREATE TRIGGER cancel_application_email_delete_trigger BEFORE DELETE ON applications FOR EACH ROW EXECUTE FUNCTION cancel_pending_application_email();
