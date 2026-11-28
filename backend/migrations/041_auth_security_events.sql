CREATE TABLE auth_security_events (
 id bigserial PRIMARY KEY,
 user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 event text NOT NULL,
 network_hash text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX auth_security_events_user_created_idx ON auth_security_events(user_id,created_at DESC);
