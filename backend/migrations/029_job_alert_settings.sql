ALTER TABLE saved_job_searches ADD COLUMN alert_frequency text NOT NULL DEFAULT 'off' CHECK(alert_frequency IN ('off','daily','weekly'));
ALTER TABLE saved_job_searches ADD COLUMN alert_next_at timestamptz;
ALTER TABLE saved_job_searches ADD CONSTRAINT saved_job_alert_schedule_check CHECK ((alert_frequency='off' AND alert_next_at IS NULL) OR (alert_frequency<>'off' AND alert_next_at IS NOT NULL));
CREATE INDEX saved_job_searches_alert_due_idx ON saved_job_searches(alert_next_at,id) WHERE alert_frequency<>'off';
