package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"fmt"
	"sort"
	"strings"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// A matching alternate line-ending hash is diagnostic only. SQL literals can
// contain line breaks, so it is never treated as proof of equivalent history.
func migrationLineEndingVariantMatches(content []byte, stored string) bool {
	lf := bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
	crlf := bytes.ReplaceAll(lf, []byte("\n"), []byte("\r\n"))
	return stored == fmt.Sprintf("%x", sha256.Sum256(lf)) || stored == fmt.Sprintf("%x", sha256.Sum256(crlf))
}

// applyMigrations serializes startup across API instances, applies each file in
// a transaction, and refuses changed history. It never drops tables or data.
func applyMigrations(ctx context.Context, database *sql.DB) error {
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("read migration list: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migrations: %w", err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(734522095)"); err != nil {
		return fmt.Errorf("lock migrations: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version text PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return fmt.Errorf("create migration ledger: %w", err)
	}
	// Refuse to run an older binary against a database with unknown migrations.
	known := make(map[string]bool, len(names))
	applied := make(map[string]bool, len(names))
	for _, name := range names {
		known[name] = true
	}
	ledger, err := tx.QueryContext(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return fmt.Errorf("read migration ledger: %w", err)
	}
	for ledger.Next() {
		var version string
		if err = ledger.Scan(&version); err != nil {
			break
		}
		if !known[version] {
			err = fmt.Errorf("database contains unknown migration %s", version)
			break
		}
		applied[version] = true
	}
	if err == nil {
		err = ledger.Err()
	}
	closeErr := ledger.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	missing := ""
	for _, name := range names {
		if !applied[name] && missing == "" {
			missing = name
		}
		if applied[name] && missing != "" {
			return fmt.Errorf("migration ledger has a gap at %s before %s", missing, name)
		}
	}
	for _, name := range names {
		content, err := migrationFiles.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		checksum := fmt.Sprintf("%x", sha256.Sum256(content))
		var stored string
		err = tx.QueryRowContext(ctx, "SELECT checksum FROM schema_migrations WHERE version=$1", name).Scan(&stored)
		if err == nil {
			if stored != checksum {
				if migrationLineEndingVariantMatches(content, stored) {
					return fmt.Errorf("migration %s checksum mismatch: possible line-ending difference; restore the original migration bytes and review the migration ledger", name)
				}
				return fmt.Errorf("migration %s checksum mismatch", name)
			}
			continue
		}
		if err != sql.ErrNoRows {
			return fmt.Errorf("read migration ledger: %w", err)
		}
		if _, err = tx.ExecContext(ctx, string(content)); err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO schema_migrations(version,checksum) VALUES($1,$2)", name, checksum); err != nil {
			return fmt.Errorf("record migration %s: %w", name, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}
	return nil
}
