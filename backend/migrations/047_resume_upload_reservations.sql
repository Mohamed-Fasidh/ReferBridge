-- Reserve an opaque key before writing an object. A later recovery process can
-- find uploads interrupted before the account association was committed.
CREATE TABLE resume_upload_reservations (
 storage_backend text NOT NULL CHECK(storage_backend IN ('local','s3')),
 object_key text NOT NULL CHECK(object_key ~ '^[a-f0-9]{64}$'),
 user_id bigint NOT NULL REFERENCES users(id),
 created_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL DEFAULT now()+interval '30 minutes',
 PRIMARY KEY(storage_backend,object_key)
);
CREATE INDEX resume_upload_reservation_expiry_idx ON resume_upload_reservations(expires_at);
