CREATE TABLE user_mfa (
 user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 encrypted_secret bytea NOT NULL,
 enabled_at timestamptz,
 last_counter bigint NOT NULL DEFAULT -1
);
CREATE TABLE mfa_recovery_codes (
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 code_hash text NOT NULL,
 used_at timestamptz,
 PRIMARY KEY(user_id,code_hash)
);
CREATE TABLE mfa_login_challenges (
 token_hash text PRIMARY KEY,
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 expires_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX mfa_login_challenges_expiry_idx ON mfa_login_challenges(expires_at);
