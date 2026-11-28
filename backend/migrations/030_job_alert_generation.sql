ALTER TABLE saved_job_searches ADD COLUMN alert_generation bigint NOT NULL DEFAULT 1 CHECK(alert_generation>0);
