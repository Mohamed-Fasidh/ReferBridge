ALTER TABLE users ADD COLUMN deleted_at timestamptz;
CREATE INDEX users_active_account_idx ON users(id) WHERE deleted_at IS NULL;
