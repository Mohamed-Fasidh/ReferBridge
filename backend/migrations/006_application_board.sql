ALTER TABLE applications ADD COLUMN board_position bigint NOT NULL DEFAULT 0;
WITH ranked AS (
 SELECT id,row_number() OVER (PARTITION BY user_id,status ORDER BY id) AS position FROM applications
)
UPDATE applications a SET board_position=ranked.position FROM ranked WHERE a.id=ranked.id;
CREATE INDEX applications_board_idx ON applications(user_id,status,board_position,id);
