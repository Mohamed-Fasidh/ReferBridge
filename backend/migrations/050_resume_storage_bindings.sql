-- Pin each backend to one storage location. Never store provider credentials.
CREATE TABLE resume_storage_bindings (
 storage_backend text PRIMARY KEY CHECK (storage_backend IN ('local','s3')),
 location_hash text NOT NULL CHECK (location_hash ~ '^[a-f0-9]{64}$'),
 created_at timestamptz NOT NULL DEFAULT now()
);
