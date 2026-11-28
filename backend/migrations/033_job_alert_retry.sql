ALTER TABLE saved_job_searches ADD COLUMN alert_retry_at timestamptz;
ALTER TABLE saved_job_searches ADD COLUMN alert_failures integer NOT NULL DEFAULT 0 CHECK(alert_failures>=0);
