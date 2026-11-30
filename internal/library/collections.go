package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/Joh221105/cubby/internal/store"
)

// Collection is a user-named group of apps.
type Collection = store.Collection

// Collections lists every collection, including empty ones, in sidebar order.
func (lib *Library) Collections(ctx context.Context) ([]Collection, error) {
	c, err := lib.store.Collections(ctx)
	if c == nil {
		c = []Collection{}
	}
	return c, err
}

// AddToCollection puts an app in the named collection, creating it if needed.
func (lib *Library) AddToCollection(ctx context.Context, appID, name string) error {
	return lib.change(func() error {
		_, err := lib.store.AddToCollection(ctx, appID, name)
		return err
	})
}

// RemoveFromCollection takes an app out of a collection.
func (lib *Library) RemoveFromCollection(ctx context.Context, appID string, collectionID int64) error {
	return lib.change(func() error { return lib.store.RemoveFromCollection(ctx, appID, collectionID) })
}

// RenameCollection renames a collection.
func (lib *Library) RenameCollection(ctx context.Context, id int64, name string) error {
	return lib.change(func() error { return lib.store.RenameCollection(ctx, id, name) })
}

// DeleteCollection deletes a collection; its apps stay in the library.
func (lib *Library) DeleteCollection(ctx context.Context, id int64) error {
	return lib.change(func() error { return lib.store.DeleteCollection(ctx, id) })
}

// SetFavorite marks or unmarks an app as a favorite.
func (lib *Library) SetFavorite(ctx context.Context, appID string, favorite bool) error {
	return lib.change(func() error { return lib.store.SetFavorite(ctx, appID, favorite) })
}

// change runs do, if the library may be changed, and then notifies listeners.
func (lib *Library) change(do func() error) error {
	if err := lib.writable(); err != nil {
		return err
	}
	if err := do(); err != nil {
		return err
	}
	lib.notify()
	return nil
}

// seedCollections puts a newly added app in the collections named by its
// manifest's tags. Later imports leave collections alone, since the user may
// have rearranged them.
func (lib *Library) seedCollections(ctx context.Context, appID string, tags []string) error {
	for _, tag := range tags {
		if _, err := lib.store.AddToCollection(ctx, appID, tag); err != nil {
			return err
		}
	}
	return nil
}

// maxReadmeSize caps how much of a README the app page shows.
const maxReadmeSize = 1 << 20

// Readme returns the text of the app's README, if its manifest names one.
func (lib *Library) Readme(ctx context.Context, appID string) (string, error) {
	a, err := lib.store.App(ctx, appID)
	if err != nil {
		return "", err
	}
	m := lib.installedManifest(a.Current)
	if m == nil || m.App.Readme == "" {
		return "", nil
	}
	f, err := os.Open(filepath.Join(lib.versionDir(a.Current), filepath.FromSlash(m.App.Readme)))
	if err != nil {
		return "", err
	}
	defer f.Close() //nolint:errcheck // read-only
	buf := make([]byte, maxReadmeSize)
	n, err := f.Read(buf)
	if err != nil && n == 0 {
		return "", err
	}
	return string(buf[:n]), nil
}

// ErrNotAnAppFile means the requested path isn't a file inside the app.
var ErrNotAnAppFile = errors.New("not a file in the app")

// AppFile resolves a slash-separated path inside the app's installed
// version, such as its icon or a screenshot, to a file on disk. Paths that
// would leave the app's folder are refused.
func (lib *Library) AppFile(ctx context.Context, appID, rel string) (string, error) {
	rel = path.Clean(rel)
	if !fs.ValidPath(rel) || rel == "." {
		return "", fmt.Errorf("%q: %w", rel, ErrNotAnAppFile)
	}
	a, err := lib.store.App(ctx, appID)
	if err != nil {
		return "", err
	}
	file := filepath.Join(lib.versionDir(a.Current), filepath.FromSlash(rel))
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%q: %w", rel, ErrNotAnAppFile)
	}
	return file, nil
}
