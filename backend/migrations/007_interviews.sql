CREATE TABLE interviews (
 id bigserial PRIMARY KEY,
 application_id bigint NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
 title text NOT NULL CHECK(length(trim(title)) BETWEEN 1 AND 200),
 starts_at timestamptz NOT NULL,
 time_zone text NOT NULL,
 status text NOT NULL DEFAULT 'scheduled' CHECK(status IN ('scheduled','cancelled')),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX interviews_application_time_idx ON interviews(application_id,starts_at);
CREATE TABLE interview_history (
 id bigserial PRIMARY KEY,
 interview_id bigint NOT NULL REFERENCES interviews(id) ON DELETE CASCADE,
 event text NOT NULL CHECK(event IN ('scheduled','rescheduled','cancelled')),
 starts_at timestamptz NOT NULL,
 time_zone text NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE FUNCTION record_interview_event() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  INSERT INTO interview_history(interview_id,event,starts_at,time_zone) VALUES(NEW.id,'scheduled',NEW.starts_at,NEW.time_zone);
 ELSIF NEW.status='cancelled' AND OLD.status<>'cancelled' THEN
  INSERT INTO interview_history(interview_id,event,starts_at,time_zone) VALUES(NEW.id,'cancelled',NEW.starts_at,NEW.time_zone);
 ELSIF NEW.starts_at IS DISTINCT FROM OLD.starts_at OR NEW.time_zone IS DISTINCT FROM OLD.time_zone THEN
  INSERT INTO interview_history(interview_id,event,starts_at,time_zone) VALUES(NEW.id,'rescheduled',NEW.starts_at,NEW.time_zone);
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER interview_event_trigger AFTER INSERT OR UPDATE OF starts_at,time_zone,status ON interviews FOR EACH ROW EXECUTE FUNCTION record_interview_event();
