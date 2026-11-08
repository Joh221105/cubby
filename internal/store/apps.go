package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// ErrNotFound means the requested app isn't in the library.
var ErrNotFound = errors.New("not found")

// SourceKind is where an installed version came from.
type SourceKind string

// Sources an app can be imported from.
const (
	SourceFolder SourceKind = "folder"
	SourceGitHub SourceKind = "github"
	SourceFile   SourceKind = "file"
)

// SetupStatus is how far a version's one-time setup has got.
type SetupStatus string

// Setup states. Apps with no setup step are ready as soon as they're copied.
const (
	SetupPending    SetupStatus = "pending"
	SetupInstalling SetupStatus = "installing"
	SetupReady      SetupStatus = "ready"
	SetupFailed     SetupStatus = "failed"
)

// App is a library entry and its current version.
type App struct {
	ID       string
	Name     string
	Favorite bool
	AddedAt  time.Time
	Current  Version
}

// Version is one installed snapshot of an app.
type Version struct {
	ID          int64
	AppID       string
	Version     string
	ContentHash string
	Source      SourceKind
	SourcePath  string // for folder and file imports
	ImportedAt  time.Time
	SetupStatus SetupStatus

	// For GitHub imports: "owner/repo", the commit installed, the ref the
	// user asked for ("" for the latest release or default branch), and
	// whether the repository was private.
	Repo      string
	CommitSHA string
	SourceRef string
	Private   bool
}

// RecordImport makes v the current version of the app, adding the app and
// the version if they're new. A version with the same app, version number,
// and content hash is reused, so re-importing unchanged code adds nothing.
// It reports whether v was new.
func (s *Store) RecordImport(ctx context.Context, name string, v Version) (Version, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Version{}, false, err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO apps (id, name, added_at) VALUES (?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name`,
		v.AppID, name, v.ImportedAt.UnixMilli()); err != nil {
		return Version{}, false, fmt.Errorf("recording app %s: %w", v.AppID, err)
	}

	existing, err := scanVersionInto(tx.QueryRowContext(ctx, `
		SELECT `+versionColumns+` FROM versions
		WHERE app_id = ? AND version = ? AND content_hash = ?`,
		v.AppID, v.Version, v.ContentHash))
	created := errors.Is(err, sql.ErrNoRows)
	switch {
	case created:
		res, err := tx.ExecContext(ctx, `
			INSERT INTO versions (app_id, version, content_hash, source_kind, source_path, imported_at, setup_status,
				repo, commit_sha, source_ref, source_private)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			v.AppID, v.Version, v.ContentHash, v.Source, nullString(v.SourcePath), v.ImportedAt.UnixMilli(), v.SetupStatus,
			nullString(v.Repo), nullString(v.CommitSHA), nullString(v.SourceRef), v.Private)
		if err != nil {
			return Version{}, false, fmt.Errorf("recording version %s of %s: %w", v.Version, v.AppID, err)
		}
		if v.ID, err = res.LastInsertId(); err != nil {
			return Version{}, false, err
		}
	case err != nil:
		return Version{}, false, err
	default:
		v = existing
	}

	if _, err := tx.ExecContext(ctx, `UPDATE apps SET current_version_id = ? WHERE id = ?`, v.ID, v.AppID); err != nil {
		return Version{}, false, err
	}
	return v, created, tx.Commit()
}

// SetSetupStatus records how far a version's setup has got.
func (s *Store) SetSetupStatus(ctx context.Context, versionID int64, status SetupStatus) error {
	_, err := s.db.ExecContext(ctx, `UPDATE versions SET setup_status = ? WHERE id = ?`, status, versionID)
	return err
}

// FailInterruptedSetups marks setups that were running when Cubby last quit
// as failed, so they show a Retry button instead of installing forever.
func (s *Store) FailInterruptedSetups(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE versions SET setup_status = ? WHERE setup_status IN (?, ?)`,
		SetupFailed, SetupPending, SetupInstalling)
	return err
}

// Apps returns every app that has a current version, by name.
func (s *Store) Apps(ctx context.Context) ([]App, error) {
	rows, err := s.db.QueryContext(ctx, appQuery+` ORDER BY a.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // closing a read-only result set can't lose data

	var apps []App
	for rows.Next() {
		app, err := scanApp(rows)
		if err != nil {
			return nil, err
		}
		apps = append(apps, app)
	}
	return apps, rows.Err()
}

// App returns one app and its current version, or ErrNotFound.
func (s *Store) App(ctx context.Context, id string) (App, error) {
	app, err := scanApp(s.db.QueryRowContext(ctx, appQuery+` WHERE a.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return App{}, fmt.Errorf("app %s: %w", id, ErrNotFound)
	}
	return app, err
}

const versionColumns = `id, app_id, version, content_hash, source_kind, source_path, imported_at, setup_status,
	repo, commit_sha, source_ref, source_private`

const appQuery = `
	SELECT a.id, a.name, a.favorite, a.added_at,
		v.id, v.app_id, v.version, v.content_hash, v.source_kind, v.source_path, v.imported_at, v.setup_status,
		v.repo, v.commit_sha, v.source_ref, v.source_private
	FROM apps a JOIN versions v ON v.id = a.current_version_id`

// scanner is a *sql.Row or *sql.Rows.
type scanner interface {
	Scan(dest ...any) error
}

func scanApp(row scanner) (App, error) {
	var a App
	var addedAt int64
	v, err := scanVersionInto(row, &a.ID, &a.Name, &a.Favorite, &addedAt)
	if err != nil {
		return App{}, err
	}
	a.AddedAt = time.UnixMilli(addedAt)
	a.Current = v
	return a, nil
}

// scanVersionInto scans prefix columns into prefix, followed by the version
// columns in versionColumns order.
func scanVersionInto(row scanner, prefix ...any) (Version, error) {
	var v Version
	var sourcePath, repo, commit, ref sql.NullString
	var importedAt int64
	dest := slices.Concat(prefix, []any{&v.ID, &v.AppID, &v.Version, &v.ContentHash, &v.Source, &sourcePath, &importedAt,
		&v.SetupStatus, &repo, &commit, &ref, &v.Private})
	if err := row.Scan(dest...); err != nil {
		return Version{}, err
	}
	v.SourcePath, v.Repo, v.CommitSHA, v.SourceRef = sourcePath.String, repo.String, commit.String, ref.String
	v.ImportedAt = time.UnixMilli(importedAt)
	return v, nil
}

// Versions returns every installed version of an app, newest first.
func (s *Store) Versions(ctx context.Context, appID string) ([]Version, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+versionColumns+` FROM versions
		WHERE app_id = ? ORDER BY imported_at DESC, id DESC`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // closing a read-only result set can't lose data

	var versions []Version
	for rows.Next() {
		v, err := scanVersionInto(rows)
		if err != nil {
			return nil, err
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

// SetCurrent makes an installed version the app's current one, under the
// name that version's manifest gives the app. It returns ErrNotFound if the
// version isn't one of the app's.
func (s *Store) SetCurrent(ctx context.Context, appID string, versionID int64, name string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE apps SET current_version_id = ?, name = ?
		WHERE id = ? AND EXISTS (SELECT 1 FROM versions WHERE id = ? AND app_id = ?)`,
		versionID, name, appID, versionID, appID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, fmt.Errorf("version %d of %s: %w", versionID, appID, ErrNotFound))
	}
	return nil
}

// PreviousVersions returns, for each app with one, the version installed
// just before its current one: what a rollback goes back to.
func (s *Store) PreviousVersions(ctx context.Context) (map[string]Version, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+prefixed("v", versionColumns)+`
		FROM versions v
		JOIN apps a ON a.id = v.app_id
		JOIN versions c ON c.id = a.current_version_id
		WHERE v.imported_at < c.imported_at OR (v.imported_at = c.imported_at AND v.id < c.id)
		ORDER BY v.app_id, v.imported_at DESC, v.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // closing a read-only result set can't lose data

	previous := make(map[string]Version)
	for rows.Next() {
		v, err := scanVersionInto(rows)
		if err != nil {
			return nil, err
		}
		if _, seen := previous[v.AppID]; !seen {
			previous[v.AppID] = v
		}
	}
	return previous, rows.Err()
}

// prefixed qualifies each column in a comma-separated list with a table alias.
func prefixed(alias, columns string) string {
	parts := strings.Split(columns, ",")
	for i, p := range parts {
		parts[i] = alias + "." + strings.TrimSpace(p)
	}
	return strings.Join(parts, ", ")
}
