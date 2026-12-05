package store

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrVersionInUse means a version can't be removed: it's an app's current or
// incoming version, or a launch of it hasn't ended.
var ErrVersionInUse = errors.New("that version is in use")

// Uninstall is an app whose rows are gone but whose files may not be.
type Uninstall struct {
	AppID      string
	DeleteData bool
}

// Uninstall deletes an app's rows (its versions, launches, and place in
// collections) and, in the same step, records that its files are still to be
// removed, so that a crash can't leave an app half uninstalled for good.
// FinishUninstall clears the record.
func (s *Store) Uninstall(ctx context.Context, appID string, deleteData bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit
	res, err := tx.ExecContext(ctx, `DELETE FROM apps WHERE id = ?`, appID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, fmt.Errorf("app %s: %w", appID, ErrNotFound))
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO uninstalls (app_id, delete_data, requested_at) VALUES (?, ?, ?)`,
		appID, deleteData, time.Now().UnixMilli()); err != nil {
		return err
	}
	return tx.Commit()
}

// UnfinishedUninstalls returns uninstalled apps whose files may remain.
func (s *Store) UnfinishedUninstalls(ctx context.Context) ([]Uninstall, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT app_id, delete_data FROM uninstalls ORDER BY app_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // closing a read-only result set can't lose data
	var out []Uninstall
	for rows.Next() {
		var u Uninstall
		if err := rows.Scan(&u.AppID, &u.DeleteData); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// FinishUninstall records that an uninstalled app's files are gone.
func (s *Store) FinishUninstall(ctx context.Context, appID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM uninstalls WHERE app_id = ?`, appID)
	return err
}

// RemoveVersion deletes an installed version's row. Its launches stay, for
// recents and play time. It refuses, with ErrVersionInUse, a version that's
// current, incoming, or has a launch that hasn't ended.
func (s *Store) RemoveVersion(ctx context.Context, versionID int64) error {
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM versions WHERE id = ?
			AND NOT EXISTS (SELECT 1 FROM apps WHERE current_version_id = versions.id OR incoming_version_id = versions.id)
			AND NOT EXISTS (SELECT 1 FROM sessions WHERE version_id = versions.id AND ended_at IS NULL)`, versionID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrVersionInUse)
	}
	return nil
}
