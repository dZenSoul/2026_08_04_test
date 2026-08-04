// Package mysqlmigration applies the SQL migrations shipped with the service.
package mysqlmigration

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Up applies every *.up.sql file from dir exactly once, in lexical order.
// Migration files must contain regular SQL statements separated by semicolons.
func Up(ctx context.Context, db *sql.DB, files fs.FS, dir string) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version BIGINT UNSIGNED NOT NULL PRIMARY KEY,
		applied_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
	)`); err != nil {
		return fmt.Errorf("create migration table: %w", err)
	}

	entries, err := fs.ReadDir(files, dir)
	if err != nil {
		return fmt.Errorf("read migration directory: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".up.sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		versionText, _, ok := strings.Cut(name, "_")
		if !ok {
			return fmt.Errorf("invalid migration name %q", name)
		}
		version, err := strconv.ParseUint(versionText, 10, 64)
		if err != nil {
			return fmt.Errorf("parse migration version %q: %w", name, err)
		}
		var applied bool
		if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=?)`, version).Scan(&applied); err != nil {
			return fmt.Errorf("check migration %q: %w", name, err)
		}
		if applied {
			continue
		}
		if err = executeFile(ctx, db, files, path.Join(dir, name)); err != nil {
			return fmt.Errorf("apply migration %q: %w", name, err)
		}
		if _, err = db.ExecContext(ctx, `INSERT INTO schema_migrations(version) VALUES (?)`, version); err != nil {
			return fmt.Errorf("record migration %q: %w", name, err)
		}
	}
	return nil
}

// Down rolls back every applied migration in reverse lexical order.
// It is intended for isolated test databases and explicit rollback workflows.
func Down(ctx context.Context, db *sql.DB, files fs.FS, dir string) error {
	entries, err := fs.ReadDir(files, dir)
	if err != nil {
		return fmt.Errorf("read migration directory: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".down.sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for _, name := range names {
		versionText, _, ok := strings.Cut(name, "_")
		if !ok {
			return fmt.Errorf("invalid migration name %q", name)
		}
		version, parseErr := strconv.ParseUint(versionText, 10, 64)
		if parseErr != nil {
			return fmt.Errorf("parse migration version %q: %w", name, parseErr)
		}
		var applied bool
		if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=?)`, version).Scan(&applied); err != nil {
			return fmt.Errorf("check migration %q: %w", name, err)
		}
		if !applied {
			continue
		}
		if err = executeFile(ctx, db, files, path.Join(dir, name)); err != nil {
			return fmt.Errorf("roll back migration %q: %w", name, err)
		}
		if _, err = db.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version=?`, version); err != nil {
			return fmt.Errorf("forget migration %q: %w", name, err)
		}
	}
	return nil
}

func executeFile(ctx context.Context, db *sql.DB, files fs.FS, name string) error {
	body, err := fs.ReadFile(files, name)
	if err != nil {
		return err
	}
	for _, statement := range strings.Split(string(body), ";") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		if _, err = db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
