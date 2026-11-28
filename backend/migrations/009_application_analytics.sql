ALTER TABLE applications ADD COLUMN created_at_known boolean NOT NULL DEFAULT true;
UPDATE applications a SET created_at_known=false WHERE EXISTS (
 SELECT 1 FROM application_status_history h WHERE h.application_id=a.id AND h.origin='migration_snapshot'
);
CREATE INDEX applications_known_creation_idx ON applications(user_id,created_at) WHERE created_at_known;
CREATE INDEX application_history_stage_idx ON application_status_history(application_id,status,id);
