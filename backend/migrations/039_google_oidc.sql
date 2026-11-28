CREATE TABLE oauth_identities (
 provider text NOT NULL CHECK (provider IN ('google')),
 subject text NOT NULL,
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 linked_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(provider,subject),
 UNIQUE(provider,user_id)
);

CREATE TABLE oauth_authorizations (
 state_hash text PRIMARY KEY,
 encrypted_verifier bytea NOT NULL,
 encrypted_nonce bytea NOT NULL,
 nonce_hash text NOT NULL,
 link_user_id bigint REFERENCES users(id) ON DELETE CASCADE,
 result_user_id bigint REFERENCES users(id) ON DELETE CASCADE,
 used_at timestamptz,
 completed_at timestamptz,
 expires_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX oauth_authorizations_expiry_idx ON oauth_authorizations(expires_at);
