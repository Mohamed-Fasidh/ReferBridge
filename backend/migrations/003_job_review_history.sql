CREATE TABLE job_verification_history (
 id bigserial PRIMARY KEY,
 request_id bigint NOT NULL REFERENCES job_verification_requests(id) ON DELETE CASCADE,
 actor_id bigint REFERENCES users(id) ON DELETE SET NULL,
 previous_status text NOT NULL,
 new_status text NOT NULL,
 note text NOT NULL,
 occurred_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO job_verification_history(request_id,actor_id,previous_status,new_status,note,occurred_at)
SELECT id,reviewer_id,'pending',status,review_note,reviewed_at FROM job_verification_requests
WHERE status IN ('approved','rejected') AND review_note IS NOT NULL AND reviewed_at IS NOT NULL;
