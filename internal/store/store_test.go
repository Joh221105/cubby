package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

func TestOpenCreatesAndMigratesTheDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "Application Support", "Cubby", "cubby.db")

	for range 2 { // the second Open finds the schema current and changes nothing
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := s.SchemaVersion(ctx); err != nil || got != latest(t) {
			t.Errorf("SchemaVersion() = %d, %v; want %d", got, err, latest(t))
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOpenRefusesANewerSchema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cubby.db")
	db := openRaw(t, path)
	if _, err := db.Exec("PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(ctx, path); !errors.Is(err, ErrNewerSchema) {
		t.Errorf("Open() error = %v, want ErrNewerSchema", err)
	}
}

// Upgrading from any older schema must give the same result as a fresh install.
func TestMigrationsUpgradeFromEveryPreviousVersion(t *testing.T) {
	ctx := context.Background()
	migrations, err := embeddedMigrations()
	if err != nil {
		t.Fatal(err)
	}
	fresh := openRaw(t, filepath.Join(t.TempDir(), "fresh.db"))
	if err := applyMigrations(ctx, fresh, migrations); err != nil {
		t.Fatal(err)
	}
	want := schemaSQL(t, fresh)

	for from := range len(migrations) {
		db := openRaw(t, filepath.Join(t.TempDir(), "old.db"))
		if err := applyMigrations(ctx, db, migrations[:from]); err != nil {
			t.Fatalf("migrating to %d: %v", from, err)
		}
		if err := applyMigrations(ctx, db, migrations); err != nil {
			t.Fatalf("upgrading from %d: %v", from, err)
		}
		if got := schemaSQL(t, db); !reflect.DeepEqual(got, want) {
			t.Errorf("schema after upgrading from %d differs from a fresh install:\n%v\nwant\n%v", from, got, want)
		}
	}
}

func TestFailedMigrationRollsBack(t *testing.T) {
	ctx := context.Background()
	migrations, err := loadMigrations(fstest.MapFS{
		"0001_good.sql": {Data: []byte("CREATE TABLE a (id INTEGER);")},
		"0002_bad.sql":  {Data: []byte("CREATE TABLE b (id INTEGER); CREATE TABLE c (;")},
	})
	if err != nil {
		t.Fatal(err)
	}
	db := openRaw(t, filepath.Join(t.TempDir(), "cubby.db"))

	err = applyMigrations(ctx, db, migrations)
	if err == nil || !strings.Contains(err.Error(), "0002_bad.sql") {
		t.Fatalf("applyMigrations() error = %v, want one naming 0002_bad.sql", err)
	}
	if v, _ := schemaVersion(ctx, db); v != 1 {
		t.Errorf("schema version = %d, want 1 (the last migration that applied)", v)
	}
	if tables := schemaSQL(t, db); len(tables) != 1 {
		t.Errorf("tables = %v, want only table a; table b should have rolled back", tables)
	}
}

func TestLoadMigrationsRejectsGapsAndBadNames(t *testing.T) {
	for name, files := range map[string]fstest.MapFS{
		"gap":      {"0001_a.sql": {}, "0003_c.sql": {}},
		"bad name": {"init.sql": {}},
		"no start": {"0002_b.sql": {}},
	} {
		if _, err := loadMigrations(files); err == nil {
			t.Errorf("%s: loadMigrations() succeeded, want an error", name)
		}
	}
}

func TestSchemaEnforcesItsRules(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "cubby.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeOrFail(t, s.db) })
	mustExec(t, s.db, `INSERT INTO apps (id, name, added_at) VALUES ('dev.john.serve', 'Serve', 0)`)

	for name, stmt := range map[string]string{
		"version of an unknown app": `INSERT INTO versions (app_id, version, content_hash, source_kind, source_path, imported_at)
			VALUES ('dev.john.missing', '1.0.0', 'abc', 'folder', '/src', 0)`,
		"unknown source kind": `INSERT INTO versions (app_id, version, content_hash, source_kind, source_path, imported_at)
			VALUES ('dev.john.serve', '1.0.0', 'abc', 'ftp', '/src', 0)`,
		"github version without a commit": `INSERT INTO versions (app_id, version, content_hash, source_kind, repo, imported_at)
			VALUES ('dev.john.serve', '1.0.0', 'abc', 'github', 'john/serve', 0)`,
		"folder version without a path": `INSERT INTO versions (app_id, version, content_hash, source_kind, imported_at)
			VALUES ('dev.john.serve', '1.0.0', 'abc', 'folder', 0)`,
		"duplicate collection name": `INSERT INTO collections (name) VALUES ('Games'), ('games')`,
	} {
		if _, err := s.db.ExecContext(ctx, stmt); err == nil {
			t.Errorf("%s: insert succeeded, want a constraint error", name)
		}
	}

	// Deleting an app removes its versions.
	mustExec(t, s.db, `INSERT INTO versions (app_id, version, content_hash, source_kind, source_path, imported_at)
		VALUES ('dev.john.serve', '0.4.0', 'abc', 'folder', '/src', 0)`)
	mustExec(t, s.db, `DELETE FROM apps WHERE id = 'dev.john.serve'`)
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM versions`).Scan(&n); err != nil || n != 0 {
		t.Errorf("versions left after deleting the app = %d, %v; want 0", n, err)
	}
}

func latest(t *testing.T) int {
	t.Helper()
	migrations, err := embeddedMigrations()
	if err != nil {
		t.Fatal(err)
	}
	return len(migrations)
}

// openRaw opens a database without migrating it.
func openRaw(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path+pragmas)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeOrFail(t, db) })
	return db
}

func closeOrFail(t *testing.T, db *sql.DB) {
	t.Helper()
	if err := db.Close(); err != nil {
		t.Error(err)
	}
}

// schemaSQL returns the CREATE statements of every table and index.
func schemaSQL(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT sql FROM sqlite_master WHERE sql IS NOT NULL ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close() //nolint:errcheck // closing a read-only result set can't lose data
	var stmts []string
	for rows.Next() {
		var stmt string
		if err := rows.Scan(&stmt); err != nil {
			t.Fatal(err)
		}
		stmts = append(stmts, stmt)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return stmts
}

func mustExec(t *testing.T, db *sql.DB, stmt string) {
	t.Helper()
	if _, err := db.Exec(stmt); err != nil {
		t.Fatal(err)
	}
}
