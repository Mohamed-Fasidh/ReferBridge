package main

import "testing"

func TestResumeStorageConfiguration(t *testing.T) {
	t.Setenv("RESUME_LOCAL_DEVELOPMENT", "")
	t.Setenv("RESUME_S3_ENABLED", "")
	if _, err := configuredResumeStorage(); err == nil {
		t.Fatal("disabled storage accepted")
	}
	t.Setenv("RESUME_S3_ENABLED", "true")
	t.Setenv("RESUME_S3_REGION", "us-east-1")
	t.Setenv("RESUME_S3_ACCESS_KEY_ID", "synthetic")
	t.Setenv("RESUME_S3_SECRET_ACCESS_KEY", "synthetic")
	t.Setenv("RESUME_S3_BUCKET", "private-bucket")
	t.Setenv("RESUME_S3_PREFIX", "resumes")
	t.Setenv("RESUME_S3_ENDPOINT", "http://example.invalid")
	if _, err := configuredResumeStorage(); err == nil {
		t.Fatal("insecure endpoint accepted")
	}
	t.Setenv("RESUME_S3_ENDPOINT", "https://example.invalid")
	store, err := configuredResumeStorage()
	if err != nil || store.backend != "s3" || store.store == nil || store.write == nil {
		t.Fatalf("S3 configuration rejected: %v", err)
	}
	t.Setenv("RESUME_LOCAL_DEVELOPMENT", "true")
	if _, err := configuredResumeStorage(); err == nil {
		t.Fatal("ambiguous storage configuration accepted")
	}
}
