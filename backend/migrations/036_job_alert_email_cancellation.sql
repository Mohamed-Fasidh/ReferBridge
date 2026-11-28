CREATE FUNCTION cancel_saved_search_alert_emails() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE saved_search_id=OLD.id AND kind='job_alert' AND status='pending';
  RETURN OLD;
 END IF;
 IF NEW.alert_generation IS DISTINCT FROM OLD.alert_generation THEN
  UPDATE email_queue SET status='dead',encrypted_payload=NULL WHERE saved_search_id=NEW.id AND kind='job_alert' AND status='pending';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER saved_search_alert_email_change AFTER UPDATE OF alert_generation ON saved_job_searches FOR EACH ROW EXECUTE FUNCTION cancel_saved_search_alert_emails();
CREATE TRIGGER saved_search_alert_email_delete BEFORE DELETE ON saved_job_searches FOR EACH ROW EXECUTE FUNCTION cancel_saved_search_alert_emails();
