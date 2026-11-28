ALTER TABLE notification_preferences ADD COLUMN job_alert_email boolean NOT NULL DEFAULT false;
ALTER TABLE email_queue ADD COLUMN saved_search_id bigint REFERENCES saved_job_searches(id) ON DELETE SET NULL;
ALTER TABLE email_queue ADD COLUMN saved_search_generation bigint;
