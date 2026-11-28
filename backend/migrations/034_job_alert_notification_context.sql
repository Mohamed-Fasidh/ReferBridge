ALTER TABLE notifications ADD COLUMN saved_search_id bigint REFERENCES saved_job_searches(id) ON DELETE SET NULL;
ALTER TABLE notifications ADD COLUMN saved_search_generation bigint;
CREATE INDEX notifications_saved_search_idx ON notifications(saved_search_id) WHERE saved_search_id IS NOT NULL AND kind='job_alert';
CREATE FUNCTION invalidate_saved_search_alerts() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  UPDATE notifications SET obsolete_at=now() WHERE saved_search_id=OLD.id AND kind='job_alert' AND obsolete_at IS NULL;
  RETURN OLD;
 END IF;
 IF NEW.alert_generation IS DISTINCT FROM OLD.alert_generation THEN
  UPDATE notifications SET obsolete_at=now() WHERE saved_search_id=NEW.id AND kind='job_alert' AND obsolete_at IS NULL;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER saved_search_alert_change AFTER UPDATE OF alert_generation ON saved_job_searches FOR EACH ROW EXECUTE FUNCTION invalidate_saved_search_alerts();
CREATE TRIGGER saved_search_alert_delete BEFORE DELETE ON saved_job_searches FOR EACH ROW EXECUTE FUNCTION invalidate_saved_search_alerts();
