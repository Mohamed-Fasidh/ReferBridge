package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type configuredResume struct {
	backend      string
	store        resumeStore
	write        func(context.Context, string, []byte) error
	locationHash string
}

func resumeLocationHash(parts ...string) string {
	encoded, _ := json.Marshal(parts)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

// Existing unbound objects require explicit operator reconciliation; guessing
// their original location could delete or hide data in the wrong bucket.
func ensureResumeStorageBinding(ctx context.Context, database *sql.DB, configured configuredResume) error {
	if database == nil || (configured.backend != "local" && configured.backend != "s3") || !resumeObjectKey.MatchString(configured.locationHash) {
		return errors.New("invalid résumé storage binding")
	}
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "resume-location:"+configured.backend); err != nil {
		return err
	}
	var existing string
	err = tx.QueryRowContext(ctx, `SELECT location_hash FROM resume_storage_bindings WHERE storage_backend=$1`, configured.backend).Scan(&existing)
	if err == sql.ErrNoRows {
		var legacy bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_resumes WHERE storage_backend=$1) OR EXISTS(SELECT 1 FROM resume_upload_reservations WHERE storage_backend=$1) OR EXISTS(SELECT 1 FROM resume_object_cleanup WHERE storage_backend=$1)`, configured.backend).Scan(&legacy)
		if err != nil {
			return err
		}
		if legacy {
			return errors.New("existing résumé storage requires reconciliation")
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO resume_storage_bindings(storage_backend,location_hash) VALUES($1,$2)`, configured.backend, configured.locationHash)
		if err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if existing != configured.locationHash {
		return errors.New("résumé storage location changed")
	}
	return tx.Commit()
}

// The S3 option requires explicit credentials, a private bucket and HTTPS.
// Scanner transport remains loopback-only; operators must run a trusted scanner.
func configuredResumeStorage() (configuredResume, error) {
	return configuredResumeStorageWithClient(nil)
}

// A test may supply a client trusting its own isolated TLS server.
func configuredResumeStorageWithClient(httpClient *http.Client) (configuredResume, error) {
	local := os.Getenv("RESUME_LOCAL_DEVELOPMENT") == "true"
	cloud := os.Getenv("RESUME_S3_ENABLED") == "true"
	if local == cloud {
		return configuredResume{}, errors.New("choose exactly one résumé backend")
	}
	if local {
		store, err := configuredLocalResumeStore()
		if err != nil {
			return configuredResume{}, err
		}
		return configuredResume{backend: "local", store: store, write: func(_ context.Context, key string, data []byte) error {
			return store.putReserved(key, data)
		}, locationHash: resumeLocationHash("local", store.root)}, nil
	}
	region := strings.TrimSpace(os.Getenv("RESUME_S3_REGION"))
	access := os.Getenv("RESUME_S3_ACCESS_KEY_ID")
	secret := os.Getenv("RESUME_S3_SECRET_ACCESS_KEY")
	if region == "" || strings.ContainsAny(region, "/\\ \t\r\n") || access == "" || secret == "" {
		return configuredResume{}, errors.New("incomplete résumé S3 configuration")
	}
	opts := s3.Options{Region: region, Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{AccessKeyID: access, SecretAccessKey: secret, SessionToken: os.Getenv("RESUME_S3_SESSION_TOKEN")}, nil
	})}
	if httpClient != nil {
		opts.HTTPClient = httpClient
	}
	if endpoint := os.Getenv("RESUME_S3_ENDPOINT"); endpoint != "" {
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return configuredResume{}, errors.New("invalid résumé S3 endpoint")
		}
		opts.BaseEndpoint = aws.String(endpoint)
		opts.UsePathStyle = true
	}
	store, err := newS3ResumeStore(s3.New(opts), os.Getenv("RESUME_S3_BUCKET"), os.Getenv("RESUME_S3_PREFIX"))
	if err != nil {
		return configuredResume{}, err
	}
	endpoint := strings.TrimSuffix(os.Getenv("RESUME_S3_ENDPOINT"), "/")
	return configuredResume{backend: "s3", store: store, write: store.putReserved, locationHash: resumeLocationHash("s3", region, endpoint, store.bucket, store.prefix)}, nil
}
