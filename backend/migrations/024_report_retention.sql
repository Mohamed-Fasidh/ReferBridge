ALTER TABLE reports ADD COLUMN title_snapshot text;
ALTER TABLE reports ADD COLUMN company_snapshot text;
UPDATE reports r SET title_snapshot=j.title,company_snapshot=j.company FROM jobs j WHERE j.id=r.job_id;
DO $$
DECLARE fk record;
BEGIN
 IF EXISTS(SELECT 1 FROM pg_constraint c JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=ANY(c.conkey) WHERE c.conrelid='reports'::regclass AND c.confrelid='jobs'::regclass AND c.contype='f' AND a.attname='job_id' AND cardinality(c.conkey)<>1) THEN RAISE EXCEPTION 'Unsupported multi-column report/job foreign key'; END IF;
 FOR fk IN SELECT c.conname FROM pg_constraint c JOIN pg_attribute a ON a.attrelid=c.conrelid AND a.attnum=ANY(c.conkey) WHERE c.conrelid='reports'::regclass AND c.confrelid='jobs'::regclass AND c.contype='f' AND a.attname='job_id' AND cardinality(c.conkey)=1
 LOOP EXECUTE format('ALTER TABLE reports DROP CONSTRAINT %I',fk.conname); END LOOP;
END $$;
ALTER TABLE reports ADD CONSTRAINT reports_job_retained_fkey FOREIGN KEY(job_id) REFERENCES jobs(id) ON DELETE SET NULL;
