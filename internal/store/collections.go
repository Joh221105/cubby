package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Collection is a user-named group of apps in the sidebar.
type Collection struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// ErrDuplicateName means another collection already has that name.
var ErrDuplicateName = errors.New("a collection with that name already exists")

// Collections lists every collection, in sidebar order, then by name.
func (s *Store) Collections(ctx context.Context) ([]Collection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM collections ORDER BY sort_order, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // closing a read-only result set can't lose data
	var out []Collection
	for rows.Next() {
		var c Collection
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Memberships returns the IDs of the collections each app is in, by app ID.
func (s *Store) Memberships(ctx context.Context) (map[string][]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT app_id, collection_id FROM app_collections ORDER BY collection_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // closing a read-only result set can't lose data
	out := make(map[string][]int64)
	for rows.Next() {
		var app string
		var id int64
		if err := rows.Scan(&app, &id); err != nil {
			return nil, err
		}
		out[app] = append(out[app], id)
	}
	return out, rows.Err()
}

// AddToCollection puts the app in the named collection, creating the
// collection if needed. Names match without regard to case.
func (s *Store) AddToCollection(ctx context.Context, appID, name string) (Collection, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Collection{}, errors.New("a collection needs a name")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Collection{}, err
	}
	defer tx.Rollback() //nolint:errcheck // a no-op after Commit

	c := Collection{Name: name}
	err = tx.QueryRowContext(ctx, `SELECT id, name FROM collections WHERE name = ? COLLATE NOCASE`, name).Scan(&c.ID, &c.Name)
	if errors.Is(err, sql.ErrNoRows) {
		res, insertErr := tx.ExecContext(ctx, `
			INSERT INTO collections (name, sort_order) VALUES (?, (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM collections))`, name)
		if insertErr != nil {
			return Collection{}, insertErr
		}
		c.ID, err = res.LastInsertId()
	}
	if err != nil {
		return Collection{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO app_collections (app_id, collection_id) VALUES (?, ?)`, appID, c.ID); err != nil {
		return Collection{}, fmt.Errorf("adding %s to %s: %w", appID, name, err)
	}
	return c, tx.Commit()
}

// RemoveFromCollection takes the app out of a collection. The collection
// stays, even if empty, until it's deleted.
func (s *Store) RemoveFromCollection(ctx context.Context, appID string, collectionID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM app_collections WHERE app_id = ? AND collection_id = ?`, appID, collectionID)
	return err
}

// RenameCollection renames a collection.
func (s *Store) RenameCollection(ctx context.Context, id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("a collection needs a name")
	}
	_, err := s.db.ExecContext(ctx, `UPDATE collections SET name = ? WHERE id = ?`, name, id)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return ErrDuplicateName
	}
	return err
}

// DeleteCollection deletes a collection. Its apps stay in the library.
func (s *Store) DeleteCollection(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM collections WHERE id = ?`, id)
	return err
}

// SetFavorite marks or unmarks an app as a favorite.
func (s *Store) SetFavorite(ctx context.Context, appID string, favorite bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE apps SET favorite = ? WHERE id = ?`, favorite, appID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return fmt.Errorf("app %s: %w", appID, ErrNotFound)
	}
	return err
}
