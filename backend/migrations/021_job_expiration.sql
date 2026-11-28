ALTER TABLE jobs ADD COLUMN expires_at timestamptz;
CREATE INDEX jobs_expiration_idx ON jobs(expires_at) WHERE expires_at IS NOT NULL;
