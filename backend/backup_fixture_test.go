package main

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// This fixture is only used by the local backup rehearsal, never a normal DB.
func TestBackupRestoreFixture(t *testing.T) {
	if os.Getenv("REFERBRIDGE_BACKUP_FIXTURE") != "1" {
		t.Skip("synthetic backup fixture not explicitly enabled")
	}
	u, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	if err != nil || u.Hostname() != "127.0.0.1" || u.Port() != "15432" || !regexp.MustCompile(`^rb_backup_source_[a-f0-9]{16}$`).MatchString(strings.TrimPrefix(u.Path, "/")) {
		t.Fatal("backup fixture must use a newly created local synthetic database")
	}
	database, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if err := applyMigrations(ctx, database); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `WITH person AS (INSERT INTO users(email,password) VALUES('backup-fixture@example.invalid','synthetic-password') RETURNING id), listing AS (INSERT INTO jobs(owner_id,title,company,location,description) SELECT id,'Fixture job','Fixture company','Remote','Synthetic record' FROM person RETURNING id,owner_id) INSERT INTO applications(user_id,job_id,status,title_snapshot,company_snapshot) SELECT owner_id,id,'applied','Fixture job','Fixture company' FROM listing`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `CREATE TABLE restore_probe (id integer PRIMARY KEY, label text NOT NULL); INSERT INTO restore_probe VALUES (1, 'synthetic backup check')`); err != nil {
		t.Fatal(err)
	}
}
