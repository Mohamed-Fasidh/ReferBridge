CREATE TABLE job_expiration_history (
 id bigserial PRIMARY KEY,
 job_id bigint NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
 owner_id bigint NOT NULL REFERENCES users(id),
 previous_expires_at timestamptz,
 expires_at timestamptz,
 changed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX job_expiration_history_owner_idx ON job_expiration_history(owner_id,job_id,id DESC);
