CREATE TABLE account_suspension_audit (
 id bigserial PRIMARY KEY,
 actor_id bigint NOT NULL REFERENCES users(id),
 target_id bigint NOT NULL REFERENCES users(id),
 action text NOT NULL CHECK(action IN ('suspended','restored')),
 reason text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX account_suspension_audit_target_idx ON account_suspension_audit(target_id,created_at DESC);
