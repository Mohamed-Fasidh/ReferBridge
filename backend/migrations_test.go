package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMigrationLineEndingDiagnosis(t *testing.T) {
	lf := []byte("SELECT 1;\nSELECT 2;\n")
	crlf := []byte("SELECT 1;\r\nSELECT 2;\r\n")
	lfHash := fmt.Sprintf("%x", sha256.Sum256(lf))
	crlfHash := fmt.Sprintf("%x", sha256.Sum256(crlf))
	if !migrationLineEndingVariantMatches(lf, crlfHash) || !migrationLineEndingVariantMatches(crlf, lfHash) {
		t.Fatal("line-ending variant was not identified")
	}
	changed := fmt.Sprintf("%x", sha256.Sum256([]byte("SELECT 1;\nSELECT 3;\n")))
	if migrationLineEndingVariantMatches(lf, changed) {
		t.Fatal("changed SQL identified as a line-ending variant")
	}
}

// TestMigrationsExistingSchema deliberately leaves its uniquely named schema
// intact. It only runs against an explicitly selected local test database.
func TestMigrationsExistingSchema(t *testing.T) {
	if os.Getenv("REFERBRIDGE_ALLOW_MIGRATION_TESTS") != "1" {
		t.Skip("isolated database not explicitly enabled")
	}
	raw := os.Getenv("TEST_DATABASE_URL")
	u, err := url.Parse(raw)
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") || strings.TrimPrefix(u.Path, "/") != "referbridge_test" {
		t.Fatal("TEST_DATABASE_URL must be the local referbridge_test database")
	}
	dbAdmin, err := sql.Open("postgres", raw)
	if err != nil {
		t.Fatal(err)
	}
	defer dbAdmin.Close()
	// This test deliberately applies the full migration chain to multiple
	// schemas. Keep its setup deadline independent from the later concurrency
	// and verification phases below.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	schemaName := "rb_migration_test_" + random()[:16]
	if _, err = dbAdmin.ExecContext(ctx, "CREATE SCHEMA "+schemaName); err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schemaName)
	u.RawQuery = q.Encode()
	isolated, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer isolated.Close()
	if _, err = isolated.ExecContext(ctx, `CREATE TABLE users(id bigserial PRIMARY KEY,email text UNIQUE NOT NULL,password text NOT NULL); INSERT INTO users(email,password) VALUES('migration-test@example.invalid','preserve-this-value')`); err != nil {
		t.Fatal(err)
	}
	// Seed baseline referral data before applying the migration chain.
	if _, err = isolated.ExecContext(ctx, `CREATE TABLE jobs(id bigserial PRIMARY KEY,owner_id bigint NOT NULL REFERENCES users,title text NOT NULL,company text NOT NULL,location text NOT NULL,description text NOT NULL);
 CREATE TABLE referrals(id bigserial PRIMARY KEY,user_id bigint NOT NULL REFERENCES users,job_id bigint NOT NULL REFERENCES jobs ON DELETE CASCADE,message text NOT NULL,status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','accepted','declined')),UNIQUE(user_id,job_id));
 CREATE TABLE referral_messages(id bigserial PRIMARY KEY,referral_id bigint REFERENCES referrals ON DELETE CASCADE,sender_id bigint REFERENCES users ON DELETE CASCADE,message text NOT NULL,created_at timestamptz DEFAULT now());
 INSERT INTO users(email,password) VALUES('owner-migration@example.invalid','owner');
 INSERT INTO jobs(owner_id,title,company,location,description) SELECT id,'Legacy title','Legacy company','Remote','Legacy' FROM users WHERE email='owner-migration@example.invalid';
 INSERT INTO referrals(user_id,job_id,message) SELECT u.id,j.id,'legacy referral' FROM users u CROSS JOIN jobs j WHERE u.email='migration-test@example.invalid';
 INSERT INTO referral_messages(referral_id,sender_id,message) SELECT r.id,r.user_id,'legacy conversation' FROM referrals r`); err != nil {
		t.Fatal(err)
	}
	t.Log("applying legacy-schema migration chain")
	if err = applyMigrations(ctx, isolated); err != nil {
		t.Fatal(err)
	}
	if err = applyMigrations(ctx, isolated); err != nil {
		t.Fatal("repeated migration failed:", err)
	}
	firstMigration, err := migrationFiles.ReadFile("migrations/001_existing_schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	lf := bytes.ReplaceAll(firstMigration, []byte("\r\n"), []byte("\n"))
	crlf := bytes.ReplaceAll(lf, []byte("\n"), []byte("\r\n"))
	variant := crlf
	if bytes.Equal(firstMigration, crlf) {
		variant = lf
	}
	variantHash := fmt.Sprintf("%x", sha256.Sum256(variant))
	var originalHash string
	if err = isolated.QueryRowContext(ctx, `UPDATE schema_migrations SET checksum=$1 WHERE version='001_existing_schema.sql' RETURNING checksum`, variantHash).Scan(&originalHash); err != nil {
		t.Fatal(err)
	}
	if err = applyMigrations(ctx, isolated); err == nil || !strings.Contains(err.Error(), "possible line-ending difference") {
		t.Fatalf("line-ending mismatch not rejected with diagnostic: %v", err)
	}
	originalHash = fmt.Sprintf("%x", sha256.Sum256(firstMigration))
	if _, err = isolated.ExecContext(ctx, `UPDATE schema_migrations SET checksum=$1 WHERE version='001_existing_schema.sql'`, originalHash); err != nil {
		t.Fatal(err)
	}
	var password string
	if err = isolated.QueryRowContext(ctx, "SELECT password FROM users WHERE email=$1", "migration-test@example.invalid").Scan(&password); err != nil || password != "preserve-this-value" {
		t.Fatalf("existing row was not preserved: %v", err)
	}
	var ownerID int64
	var title, company, message, origin string
	if err = isolated.QueryRowContext(ctx, `SELECT r.owner_id,r.title_snapshot,r.company_snapshot,m.message,h.origin FROM referrals r JOIN referral_messages m ON m.referral_id=r.id JOIN referral_status_history h ON h.referral_id=r.id`).Scan(&ownerID, &title, &company, &message, &origin); err != nil || ownerID <= 0 || title != "Legacy title" || company != "Legacy company" || message != "legacy conversation" || origin != "migration_snapshot" {
		t.Fatalf("legacy referral backfill failed: %v", err)
	}
	if _, err = isolated.ExecContext(ctx, "DELETE FROM jobs WHERE title='Legacy title'"); err != nil {
		t.Fatal(err)
	}
	var retained bool
	if err = isolated.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM referrals r JOIN referral_messages m ON m.referral_id=r.id JOIN referral_status_history h ON h.referral_id=r.id WHERE r.job_id IS NULL AND r.owner_id=$1 AND m.message='legacy conversation' AND h.origin='migration_snapshot')`, ownerID).Scan(&retained); err != nil || !retained {
		t.Fatalf("legacy referral lost after listing deletion: %v", err)
	}
	if _, err = isolated.ExecContext(ctx, "INSERT INTO schema_migrations(version,checksum) VALUES('999_future.sql','synthetic')"); err != nil {
		t.Fatal(err)
	}
	if err = applyMigrations(ctx, isolated); err == nil {
		t.Fatal("unknown future migration was accepted")
	}
	if _, err = isolated.ExecContext(ctx, "DELETE FROM schema_migrations WHERE version='999_future.sql'"); err != nil {
		t.Fatal(err)
	}
	var removedChecksum string
	if err = isolated.QueryRowContext(ctx, "DELETE FROM schema_migrations WHERE version='005_application_tracking.sql' RETURNING checksum").Scan(&removedChecksum); err != nil {
		t.Fatal(err)
	}
	if err = applyMigrations(ctx, isolated); err == nil {
		t.Fatal("migration ledger gap was accepted")
	}
	if _, err = isolated.ExecContext(ctx, "INSERT INTO schema_migrations(version,checksum) VALUES('005_application_tracking.sql',$1)", removedChecksum); err != nil {
		t.Fatal(err)
	}
	if _, err = isolated.ExecContext(ctx, "UPDATE schema_migrations SET checksum='invalid' WHERE version='001_existing_schema.sql'"); err != nil {
		t.Fatal(err)
	}
	if err = applyMigrations(ctx, isolated); err == nil {
		t.Fatal("changed migration history was accepted")
	}
	cleanSchema := "rb_migration_test_" + random()[:16]
	if _, err = dbAdmin.ExecContext(ctx, "CREATE SCHEMA "+cleanSchema); err != nil {
		t.Fatal(err)
	}
	q.Set("search_path", cleanSchema)
	u.RawQuery = q.Encode()
	clean, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer clean.Close()
	t.Log("applying clean-schema migration chain")
	if err = applyMigrations(ctx, clean); err != nil {
		t.Fatal("clean migration failed:", err)
	}
	// API and worker can start together and must serialize the migration chain.
	concurrentSchema := "rb_migration_test_" + random()[:16]
	if _, err = dbAdmin.ExecContext(ctx, "CREATE SCHEMA "+concurrentSchema); err != nil {
		t.Fatal(err)
	}
	q.Set("search_path", concurrentSchema)
	u.RawQuery = q.Encode()
	concurrentDB, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer concurrentDB.Close()
	// The main test context covers legacy setup and migration compatibility
	// assertions above. Give the concurrent-startup check its own deadline so
	// setup time cannot turn a correct advisory-lock wait into a cancellation.
	concurrentCtx, cancelConcurrent := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelConcurrent()
	t.Log("checking concurrent migration startup")
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- applyMigrations(concurrentCtx, concurrentDB) }()
	}
	wg.Wait()
	close(results)
	for e := range results {
		if e != nil {
			t.Fatalf("concurrent migration failed: %v", e)
		}
	}

	verificationCtx, cancelVerification := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelVerification()
	var exists bool
	if err = clean.QueryRowContext(verificationCtx, "SELECT to_regclass('users') IS NOT NULL").Scan(&exists); err != nil || !exists {
		t.Fatalf("clean schema missing users: %v", err)
	}
}
