CREATE TABLE report_view_audit (
 id bigserial PRIMARY KEY,
 actor_id bigint REFERENCES users(id) ON DELETE SET NULL,
 report_id bigint NOT NULL REFERENCES reports(id) ON DELETE CASCADE,
 purpose text NOT NULL CHECK(length(trim(purpose)) BETWEEN 1 AND 500),
 viewed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX report_view_audit_report_idx ON report_view_audit(report_id,id DESC);
