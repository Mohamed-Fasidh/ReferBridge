CREATE TABLE saved_jobs (
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 job_id bigint NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(user_id,job_id)
);
CREATE INDEX saved_jobs_owner_created_idx ON saved_jobs(user_id,created_at DESC,job_id DESC);
