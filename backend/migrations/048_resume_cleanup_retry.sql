ALTER TABLE resume_object_cleanup ADD COLUMN attempts integer NOT NULL DEFAULT 0 CHECK(attempts>=0);
ALTER TABLE resume_object_cleanup ADD COLUMN next_attempt_at timestamptz NOT NULL DEFAULT now();
DROP INDEX resume_cleanup_pending_idx;
CREATE INDEX resume_cleanup_pending_idx ON resume_object_cleanup(storage_backend,next_attempt_at,created_at,object_key) WHERE completed_at IS NULL;
