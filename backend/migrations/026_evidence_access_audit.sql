CREATE TABLE verification_evidence_view_audit (
 id bigserial PRIMARY KEY,
 actor_id bigint REFERENCES users(id) ON DELETE SET NULL,
 request_id bigint NOT NULL REFERENCES job_verification_requests(id) ON DELETE CASCADE,
 purpose text NOT NULL CHECK(length(trim(purpose)) BETWEEN 1 AND 500),
 viewed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX verification_evidence_view_request_idx ON verification_evidence_view_audit(request_id,id DESC);
