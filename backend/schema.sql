-- Historical schema snapshot; executable migrations are in migrations/.
CREATE TABLE IF NOT EXISTS users(id bigserial PRIMARY KEY, email text UNIQUE NOT NULL, password text NOT NULL);
CREATE TABLE IF NOT EXISTS sessions(token text PRIMARY KEY, user_id bigint REFERENCES users ON DELETE CASCADE, expires timestamptz NOT NULL);
CREATE TABLE IF NOT EXISTS jobs(id bigserial PRIMARY KEY, owner_id bigint NOT NULL REFERENCES users, title text NOT NULL, company text NOT NULL, location text NOT NULL, description text NOT NULL);
CREATE TABLE IF NOT EXISTS applications(id bigserial PRIMARY KEY, user_id bigint NOT NULL REFERENCES users, job_id bigint NOT NULL REFERENCES jobs ON DELETE CASCADE, status text NOT NULL DEFAULT 'saved' CHECK(status IN ('saved','applied','interview','closed')), UNIQUE(user_id,job_id));
CREATE TABLE IF NOT EXISTS referrals(id bigserial PRIMARY KEY, user_id bigint NOT NULL REFERENCES users, job_id bigint NOT NULL REFERENCES jobs ON DELETE CASCADE, message text NOT NULL, status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','accepted','declined')), UNIQUE(user_id,job_id));

CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON sessions(expires);
CREATE INDEX IF NOT EXISTS jobs_owner_idx ON jobs(owner_id);
CREATE INDEX IF NOT EXISTS referrals_job_idx ON referrals(job_id);
CREATE INDEX IF NOT EXISTS applications_job_idx ON applications(job_id);
CREATE TABLE IF NOT EXISTS password_resets(user_id bigint PRIMARY KEY REFERENCES users ON DELETE CASCADE, token_hash text UNIQUE NOT NULL, expires timestamptz NOT NULL, requested_at timestamptz NOT NULL);
ALTER TABLE users ADD COLUMN IF NOT EXISTS role text NOT NULL DEFAULT 'member';
ALTER TABLE users ADD COLUMN IF NOT EXISTS display_name text NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS skills text NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS bio text NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN IF NOT EXISTS verified boolean NOT NULL DEFAULT false;
CREATE TABLE IF NOT EXISTS reports(id bigserial PRIMARY KEY, user_id bigint REFERENCES users ON DELETE CASCADE, job_id bigint REFERENCES jobs ON DELETE CASCADE, reason text NOT NULL, resolved boolean NOT NULL DEFAULT false);
CREATE TABLE IF NOT EXISTS referral_messages(id bigserial PRIMARY KEY, referral_id bigint REFERENCES referrals ON DELETE CASCADE, sender_id bigint REFERENCES users ON DELETE CASCADE, message text NOT NULL, created_at timestamptz DEFAULT now());
CREATE TABLE IF NOT EXISTS activity(id bigserial PRIMARY KEY,user_id bigint REFERENCES users ON DELETE CASCADE, message text NOT NULL, created_at timestamptz DEFAULT now());
CREATE OR REPLACE FUNCTION application_activity() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN INSERT INTO activity(user_id,message) VALUES(NEW.user_id,'Application status: ' || NEW.status); RETURN NEW; END $$;
DROP TRIGGER IF EXISTS application_activity_trigger ON applications;
CREATE TRIGGER application_activity_trigger AFTER INSERT OR UPDATE OF status ON applications FOR EACH ROW EXECUTE FUNCTION application_activity();
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified_at timestamptz;
ALTER TABLE users ADD COLUMN IF NOT EXISTS suspended_at timestamptz;
CREATE TABLE IF NOT EXISTS registration_codes (
 email text PRIMARY KEY, code_mac text NOT NULL, expires_at timestamptz NOT NULL,
 requested_at timestamptz NOT NULL, attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0)
);
CREATE TABLE IF NOT EXISTS email_queue (
 id bigserial PRIMARY KEY, kind text NOT NULL, recipient text NOT NULL,
 encrypted_payload bytea, status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','processing','sent','dead')),
 attempts integer NOT NULL DEFAULT 0, available_at timestamptz NOT NULL DEFAULT now(),
 lease_until timestamptz, created_at timestamptz NOT NULL DEFAULT now(), sent_at timestamptz
);
CREATE INDEX IF NOT EXISTS email_queue_ready_idx ON email_queue(status,available_at);

ALTER TABLE registration_codes ADD COLUMN IF NOT EXISTS attempt_window_started timestamptz NOT NULL DEFAULT now();

ALTER TABLE sessions ADD COLUMN IF NOT EXISTS id bigserial;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS created_at timestamptz NOT NULL DEFAULT now();
CREATE UNIQUE INDEX IF NOT EXISTS sessions_id_idx ON sessions(id);
