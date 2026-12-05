// Package store owns cubby.db, the SQLite database behind Cubby's library:
// apps, installed versions, launch sessions, collections, and toolchains.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // pure-Go SQLite driver, registered as "sqlite"
)

//go:embed migrations/*.sql
var embedded embed.FS

// Per-connection settings: enforce foreign keys, let readers and the writer
// work at the same time (WAL), and wait briefly instead of failing when the
// database is busy.
const pragmas = "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"

// What a read-only connection needs instead: it never writes, so it can't
// disturb the process that owns the library.
const readOnlyPragmas = "?_pragma=query_only(1)&_pragma=busy_timeout(5000)"

// ErrOldSchema means the database must be migrated before it can be read.
var ErrOldSchema = errors.New("the library database needs upgrading")

// Store is an open, fully migrated library database.
type Store struct {
	db *sql.DB
}

// Open opens the database at path, creating it and its folder if needed, and
// migrates it to the newest schema.
func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("creating the data folder: %w", err)
	}
	db, err := sql.Open("sqlite", path+pragmas)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	if err := migrate(ctx, db); err != nil {
		return nil, errors.Join(fmt.Errorf("migrating %s: %w", path, err), db.Close())
	}
	return &Store{db: db}, nil
}

// OpenReadOnly opens an existing database for reading only. It never creates
// or migrates one: it returns ErrOldSchema for a database that's missing or
// not yet at the newest schema, and ErrNewerSchema for a newer Cubby's.
func OpenReadOnly(ctx context.Context, path string) (*Store, error) {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, ErrOldSchema
	}
	db, err := sql.Open("sqlite", path+readOnlyPragmas)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	if err := checkSchema(ctx, db); err != nil {
		return nil, errors.Join(fmt.Errorf("opening %s: %w", path, err), db.Close())
	}
	return &Store{db: db}, nil
}

// checkSchema returns an error unless db is at the newest schema.
func checkSchema(ctx context.Context, db *sql.DB) error {
	migrations, err := embeddedMigrations()
	if err != nil {
		return err
	}
	switch version, err := schemaVersion(ctx, db); {
	case err != nil:
		return err
	case version > len(migrations):
		return fmt.Errorf("%w (schema %d; this version reads up to %d)", ErrNewerSchema, version, len(migrations))
	case version < len(migrations):
		return fmt.Errorf("%w (schema %d of %d)", ErrOldSchema, version, len(migrations))
	}
	return nil
}

// SchemaVersion returns the database's current schema version.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	return schemaVersion(ctx, s.db)
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

func migrate(ctx context.Context, db *sql.DB) error {
	migrations, err := embeddedMigrations()
	if err != nil {
		return err
	}
	return applyMigrations(ctx, db, migrations)
}

func embeddedMigrations() ([]migration, error) {
	dir, err := fs.Sub(embedded, "migrations")
	if err != nil {
		return nil, err
	}
	return loadMigrations(dir)
}
