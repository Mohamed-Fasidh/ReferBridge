CREATE TABLE job_alert_matches (
 search_id bigint NOT NULL REFERENCES saved_job_searches(id) ON DELETE CASCADE,
 generation bigint NOT NULL CHECK(generation>0),
 job_id bigint NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
 recorded_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(search_id,generation,job_id)
);
