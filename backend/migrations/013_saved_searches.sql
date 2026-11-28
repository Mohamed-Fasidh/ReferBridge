CREATE TABLE saved_job_searches (
 id bigserial PRIMARY KEY,
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 120),
 filters jsonb NOT NULL CHECK(jsonb_typeof(filters)='object'),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(user_id,name)
);
CREATE INDEX saved_job_searches_owner_idx ON saved_job_searches(user_id,id DESC);
