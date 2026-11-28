ALTER TABLE sessions ADD COLUMN remember boolean NOT NULL DEFAULT false;
ALTER TABLE mfa_login_challenges ADD COLUMN remember boolean NOT NULL DEFAULT false;
