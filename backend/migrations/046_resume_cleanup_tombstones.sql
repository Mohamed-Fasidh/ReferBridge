-- Preserve completed object identifiers so a deleted key cannot be reattached.
ALTER TABLE resume_object_cleanup ADD COLUMN completed_at timestamptz;
CREATE INDEX resume_cleanup_pending_idx ON resume_object_cleanup(storage_backend,created_at,object_key) WHERE completed_at IS NULL;
