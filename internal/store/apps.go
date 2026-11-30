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
	// Folder is the name of the folder its files are in. Empty for versions
	// recorded before Cubby stored it.
	Folder string

	// For GitHub imports: "owner/repo", the commit installed, the ref the
	// user asked for ("" for the latest release or default branch), and
	// whether the repository was private.
	Repo      string
	CommitSHA string
	SourceRef string
	Private   bool
}

// RecordImport adds v to the app, adding the app too if it's new. A version
// with the same app, version number, and content hash is reused, so
// re-importing unchanged code adds nothing. One imported again from the same
// GitHub repository takes the new commit and ref, or update checks would
// offer that commit forever. It reports whether v was new.
//
// A version that's ready becomes current. One that still needs setup becomes
// the app's incoming version, so a working app stays on the version that
// works until FinishSetup; with no working version to protect (a first
// install, or a current version whose setup failed), it becomes current
// straight away. If it's ready and current already, an incoming version, which
// may be from elsewhere, stays.
func (s *Store) RecordImport(ctx context.Context, name string, v Version) (Version, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Version{}, false, err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO apps (id, name, added_at) VALUES (?, ?, ?) ON CONFLICT (id) DO NOTHING`,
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
				repo, commit_sha, source_ref, source_private, folder)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			v.AppID, v.Version, v.ContentHash, v.Source, nullString(v.SourcePath), v.ImportedAt.UnixMilli(), v.SetupStatus,
			nullString(v.Repo), nullString(v.CommitSHA), nullString(v.SourceRef), v.Private, nullString(v.Folder))
		if err != nil {
			return Version{}, false, fmt.Errorf("recording version %s of %s: %w", v.Version, v.AppID, err)
		}
		if v.ID, err = res.LastInsertId(); err != nil {
			return Version{}, false, err
		}
	case err != nil:
		return Version{}, false, err
	default:
		if existing.Source == SourceGitHub && v.Source == SourceGitHub && strings.EqualFold(existing.Repo, v.Repo) {
			existing.CommitSHA, existing.SourceRef, existing.Private = v.CommitSHA, v.SourceRef, v.Private
			if _, err := tx.ExecContext(ctx, `UPDATE versions SET commit_sha = ?, source_ref = ?, source_private = ? WHERE id = ?`,
				nullString(v.CommitSHA), nullString(v.SourceRef), v.Private, existing.ID); err != nil {
				return Version{}, false, err
			}
		}
		v = existing
	}

	// What the app is on now. Both are NULL for a new app.
	var current sql.NullInt64
	var currentSetup sql.NullString
	if err := tx.QueryRowContext(ctx, `
		SELECT c.id, c.setup_status FROM apps a LEFT JOIN versions c ON c.id = a.current_version_id
		WHERE a.id = ?`, v.AppID).Scan(&current, &currentSetup); err != nil {
		return Version{}, false, err
	}
	working := current.Valid && current.Int64 != v.ID && SetupStatus(currentSetup.String) != SetupFailed
	switch {
	case v.SetupStatus == SetupReady && current.Valid && current.Int64 == v.ID:
		_, err = tx.ExecContext(ctx, `UPDATE apps SET name = ? WHERE id = ?`, name, v.AppID)
	case v.SetupStatus != SetupReady && working:
		_, err = tx.ExecContext(ctx, `UPDATE apps SET incoming_version_id = ? WHERE id = ?`, v.ID, v.AppID)
	default:
		_, err = tx.ExecContext(ctx, `
			UPDATE apps SET current_version_id = ?, incoming_version_id = NULL, name = ? WHERE id = ?`, v.ID, name, v.AppID)
	}
	if err != nil {
		return Version{}, false, err
	}
	return v, created, tx.Commit()
}

// SetIncoming makes an installed version the app's incoming one, which
// FinishSetup makes current if its setup succeeds.
func (s *Store) SetIncoming(ctx context.Context, appID string, versionID int64) error {
	return s.point(ctx, appID, versionID, `
		UPDATE apps SET incoming_version_id = ?
		WHERE id = ? AND EXISTS (SELECT 1 FROM versions WHERE id = ? AND app_id = ?)`,
		versionID, appID, versionID, appID)
}

// IncomingVersions returns the version each app with one is being updated
// to, by app ID: still being set up, or failed.
func (s *Store) IncomingVersions(ctx context.Context) (map[string]Version, error) {
	versions, err := s.versions(ctx, `SELECT `+prefixed("v", versionColumns)+`
		FROM versions v JOIN apps a ON a.incoming_version_id = v.id`)
	if err != nil {
		return nil, err
	}
	incoming := make(map[string]Version, len(versions))
	for _, v := range versions {
		incoming[v.AppID] = v
	}
	return incoming, nil
}

// FinishSetup records how a version's setup ended. If it's ready and is its
// app's incoming version, it becomes current, under the name its manifest
// gives the app, in the same step. It reports whether it became current.
func (s *Store) FinishSetup(ctx context.Context, versionID int64, status SetupStatus, name string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	if _, err := tx.ExecContext(ctx, `UPDATE versions SET setup_status = ? WHERE id = ?`, status, versionID); err != nil {
		return false, err
	}
	if status != SetupReady {
		return false, tx.Commit()
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE apps SET current_version_id = incoming_version_id, incoming_version_id = NULL, name = ?
		WHERE incoming_version_id = ?`, name, versionID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, tx.Commit()
}

// Reinstalled records that a version's files were installed afresh, into
// folder, so its setup has to run again.
func (s *Store) Reinstalled(ctx context.Context, versionID int64, folder string, status SetupStatus) error {
	_, err := s.db.ExecContext(ctx, `UPDATE versions SET folder = ?, setup_status = ? WHERE id = ?`,
		nullString(folder), status, versionID)
	return err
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
	repo, commit_sha, source_ref, source_private, folder`

const appQuery = `
	SELECT a.id, a.name, a.favorite, a.added_at,
		v.id, v.app_id, v.version, v.content_hash, v.source_kind, v.source_path, v.imported_at, v.setup_status,
		v.repo, v.commit_sha, v.source_ref, v.source_private, v.folder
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
	var sourcePath, repo, commit, ref, folder sql.NullString
	var importedAt int64
	dest := slices.Concat(prefix, []any{&v.ID, &v.AppID, &v.Version, &v.ContentHash, &v.Source, &sourcePath, &importedAt,
		&v.SetupStatus, &repo, &commit, &ref, &v.Private, &folder})
	if err := row.Scan(dest...); err != nil {
		return Version{}, err
	}
	v.SourcePath, v.Repo, v.CommitSHA, v.SourceRef = sourcePath.String, repo.String, commit.String, ref.String
	v.Folder = folder.String
	v.ImportedAt = time.UnixMilli(importedAt)
	return v, nil
}

// Versions returns every installed version of an app, newest first.
func (s *Store) Versions(ctx context.Context, appID string) ([]Version, error) {
	return s.versions(ctx, `SELECT `+versionColumns+` FROM versions
		WHERE app_id = ? ORDER BY imported_at DESC, id DESC`, appID)
}

// SetCurrent makes an installed version the app's current one, under the
// name that version's manifest gives the app, and drops any incoming version:
// the user has chosen this one. It returns ErrNotFound if the version isn't
// one of the app's.
func (s *Store) SetCurrent(ctx context.Context, appID string, versionID int64, name string) error {
	return s.point(ctx, appID, versionID, `
		UPDATE apps SET current_version_id = ?, incoming_version_id = NULL, name = ?
		WHERE id = ? AND EXISTS (SELECT 1 FROM versions WHERE id = ? AND app_id = ?)`,
		versionID, name, appID, versionID, appID)
}

// point runs an update that points an app at one of its versions, and
// returns ErrNotFound if it changed nothing.
func (s *Store) point(ctx context.Context, appID string, versionID int64, update string, args ...any) error {
	res, err := s.db.ExecContext(ctx, update, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, fmt.Errorf("version %d of %s: %w", versionID, appID, ErrNotFound))
	}
	return nil
}

// PreviousVersions returns, for each app with one, the working version
// installed just before its current one: what a rollback goes back to.
func (s *Store) PreviousVersions(ctx context.Context) (map[string]Version, error) {
	versions, err := s.versions(ctx, `
		SELECT `+prefixed("v", versionColumns)+`
		FROM versions v
		JOIN apps a ON a.id = v.app_id
		JOIN versions c ON c.id = a.current_version_id
		WHERE v.setup_status = ?
			AND (v.imported_at < c.imported_at OR (v.imported_at = c.imported_at AND v.id < c.id))
		ORDER BY v.app_id, v.imported_at DESC, v.id DESC`, SetupReady)
	if err != nil {
		return nil, err
	}
	previous := make(map[string]Version)
	for _, v := range versions {
		if _, seen := previous[v.AppID]; !seen {
			previous[v.AppID] = v
		}
	}
	return previous, nil
}

// versions runs a query for versionColumns.
func (s *Store) versions(ctx context.Context, query string, args ...any) ([]Version, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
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

// prefixed qualifies each column in a comma-separated list with a table alias.
func prefixed(alias, columns string) string {
	parts := strings.Split(columns, ",")
	for i, p := range parts {
		parts[i] = alias + "." + strings.TrimSpace(p)
	}
	return strings.Join(parts, ", ")
}
