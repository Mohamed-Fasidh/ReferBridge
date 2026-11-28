CREATE TABLE job_verification_requests (
 id bigserial PRIMARY KEY,
 job_id bigint NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
 requester_id bigint REFERENCES users(id) ON DELETE SET NULL,
 evidence text NOT NULL CHECK (length(trim(evidence)) BETWEEN 1 AND 4000),
 status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','revoked')),
 reviewer_id bigint REFERENCES users(id) ON DELETE SET NULL,
 review_note text,
 requested_at timestamptz NOT NULL DEFAULT now(),
 reviewed_at timestamptz
);
CREATE UNIQUE INDEX one_pending_job_review ON job_verification_requests(job_id) WHERE status='pending';
CREATE UNIQUE INDEX one_approved_job_review ON job_verification_requests(job_id) WHERE status='approved';
CREATE INDEX job_review_queue ON job_verification_requests(status,requested_at);
CREATE TABLE admin_audit_events (
 id bigserial PRIMARY KEY,
 actor_id bigint REFERENCES users(id) ON DELETE SET NULL,
 action text NOT NULL,
 target_type text NOT NULL,
 target_id bigint NOT NULL,
 occurred_at timestamptz NOT NULL DEFAULT now()
);
