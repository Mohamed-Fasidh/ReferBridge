ALTER TABLE notification_preferences ADD COLUMN interview_email boolean NOT NULL DEFAULT false;
ALTER TABLE email_queue ADD COLUMN interview_id bigint REFERENCES interviews(id) ON DELETE SET NULL;
ALTER TABLE email_queue ADD COLUMN interview_generation bigint;
CREATE TABLE interview_email_reminder_deliveries (
 id bigserial PRIMARY KEY,
 interview_id bigint NOT NULL REFERENCES interviews(id) ON DELETE CASCADE,
 generation bigint NOT NULL,
 email_queue_id bigint REFERENCES email_queue(id) ON DELETE SET NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(interview_id,generation)
);
CREATE FUNCTION cancel_pending_interview_email() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE interview_id=OLD.id AND kind='interview_reminder' AND status='pending';
  RETURN OLD;
 ELSIF NEW.starts_at IS DISTINCT FROM OLD.starts_at OR NEW.status IS DISTINCT FROM OLD.status THEN
  UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE interview_id=NEW.id AND kind='interview_reminder' AND status='pending';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER cancel_interview_email_change_trigger AFTER UPDATE OF starts_at,status ON interviews FOR EACH ROW EXECUTE FUNCTION cancel_pending_interview_email();
CREATE TRIGGER cancel_interview_email_delete_trigger BEFORE DELETE ON interviews FOR EACH ROW EXECUTE FUNCTION cancel_pending_interview_email();
