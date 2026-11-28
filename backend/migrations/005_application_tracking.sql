ALTER TABLE applications ADD COLUMN title_snapshot text;
ALTER TABLE applications ADD COLUMN company_snapshot text;
ALTER TABLE applications ADD COLUMN notes text NOT NULL DEFAULT '';
ALTER TABLE applications ADD COLUMN created_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE applications ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();
UPDATE applications a SET title_snapshot=j.title,company_snapshot=j.company FROM jobs j WHERE a.job_id=j.id;
ALTER TABLE applications ALTER COLUMN title_snapshot SET NOT NULL;
ALTER TABLE applications ALTER COLUMN company_snapshot SET NOT NULL;
ALTER TABLE applications ALTER COLUMN job_id DROP NOT NULL;
DO $$
DECLARE fk record;
BEGIN
 IF EXISTS (SELECT 1 FROM pg_constraint c JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=ANY(c.conkey)
  WHERE c.conrelid='applications'::regclass AND c.confrelid='jobs'::regclass AND c.contype='f' AND a.attname='job_id' AND cardinality(c.conkey)<>1)
 THEN RAISE EXCEPTION 'Unsupported multi-column application/job foreign key'; END IF;
 FOR fk IN SELECT c.conname FROM pg_constraint c JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=ANY(c.conkey)
  WHERE c.conrelid='applications'::regclass AND c.confrelid='jobs'::regclass AND c.contype='f' AND a.attname='job_id' AND cardinality(c.conkey)=1
 LOOP EXECUTE format('ALTER TABLE applications DROP CONSTRAINT %I',fk.conname); END LOOP;
END $$;
ALTER TABLE applications ADD CONSTRAINT applications_job_retained_fkey FOREIGN KEY(job_id) REFERENCES jobs(id) ON DELETE SET NULL;
CREATE INDEX applications_owner_updated_idx ON applications(user_id,updated_at DESC,id DESC);
CREATE TABLE application_status_history (
 id bigserial PRIMARY KEY,
 application_id bigint NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
 status text NOT NULL CHECK(status IN ('saved','applied','interview','closed')),
 recorded_at timestamptz NOT NULL DEFAULT now(),
 origin text NOT NULL CHECK(origin IN ('migration_snapshot','created','changed'))
);
INSERT INTO application_status_history(application_id,status,origin) SELECT id,status,'migration_snapshot' FROM applications;
CREATE FUNCTION record_application_status() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  INSERT INTO application_status_history(application_id,status,origin) VALUES(NEW.id,NEW.status,'created');
 ELSIF NEW.status IS DISTINCT FROM OLD.status THEN
  INSERT INTO application_status_history(application_id,status,origin) VALUES(NEW.id,NEW.status,'changed');
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER application_status_history_trigger AFTER INSERT OR UPDATE OF status ON applications FOR EACH ROW EXECUTE FUNCTION record_application_status();
CREATE OR REPLACE FUNCTION application_activity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  INSERT INTO activity(user_id,message) VALUES(NEW.user_id,'Application status: ' || NEW.status);
 ELSIF NEW.status IS DISTINCT FROM OLD.status THEN
  INSERT INTO activity(user_id,message) VALUES(NEW.user_id,'Application status: ' || NEW.status);
 END IF;
 RETURN NEW;
END $$;
