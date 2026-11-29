CREATE TABLE user_resumes (
 user_id bigint PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 storage_backend text NOT NULL CHECK(storage_backend IN ('local','s3')),
 object_key text NOT NULL CHECK(object_key ~ '^[a-f0-9]{64}$'),
 content_type text NOT NULL CHECK(content_type IN ('application/pdf','application/vnd.openxmlformats-officedocument.wordprocessingml.document')),
 size_bytes bigint NOT NULL CHECK(size_bytes > 0 AND size_bytes <= 5242880),
 sha256 text NOT NULL CHECK(sha256 ~ '^[a-f0-9]{64}$'),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(storage_backend,object_key)
);
-- Outlives user deletion so an external cleanup worker can remove old objects.
CREATE TABLE resume_object_cleanup (
 storage_backend text NOT NULL CHECK(storage_backend IN ('local','s3')),
 object_key text NOT NULL CHECK(object_key ~ '^[a-f0-9]{64}$'),
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(storage_backend,object_key)
);
