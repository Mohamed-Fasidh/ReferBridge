CREATE TABLE auth_rate_limits (
 bucket text PRIMARY KEY,
 attempts integer NOT NULL CHECK (attempts > 0),
 window_started timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX auth_rate_limits_expiry_idx ON auth_rate_limits(window_started);
