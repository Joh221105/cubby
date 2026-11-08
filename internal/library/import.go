package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/snapshot"
	"github.com/Joh221105/cubby/internal/store"
)

// ErrInvalidManifest means the app's cubby.toml has errors; the import's
// Diagnostics list them.
var ErrInvalidManifest = errors.New("the app's cubby.toml has errors")

// ImportResult reports what an import did.
type ImportResult struct {
	// App is the imported app, or nil if the import failed.
	App *App `json:"app,omitempty"`
	// Unchanged is true when the same code was already installed, in which
	// case nothing was added.
	Unchanged bool `json:"unchanged"`
	// Diagnostics are the manifest's errors and warnings.
	Diagnostics manifest.Diagnostics `json:"diagnostics"`
}

// Import copies the app in the folder at path (or the folder holding the
// manifest at path) into the library as a new, immutable version, and makes
// it the app's current version. The previous version is kept.
func (lib *Library) Import(ctx context.Context, path string) (ImportResult, error) {
	m, diags, err := manifest.Load(path)
	if err != nil {
		return ImportResult{}, err
	}
	result := ImportResult{Diagnostics: diags}
	if result.Diagnostics == nil {
		result.Diagnostics = manifest.Diagnostics{}
	}
	if m == nil {
		return result, ErrInvalidManifest
	}
	if err := supported(m); err != nil {
		return result, err
	}

	src, err := appFolder(path)
	if err != nil {
		return result, err
	}
	return lib.importFrom(ctx, src, m, store.Version{Source: store.SourceFolder, SourcePath: src}, result)
}

// importFrom installs the app in src, whose manifest m has been validated,
// as a new version recording origin (a version with only its source fields
// set), and starts its setup.
func (lib *Library) importFrom(ctx context.Context, src string, m *manifest.Manifest, origin store.Version, result ImportResult) (ImportResult, error) {
	v, err := lib.install(src, m, origin)
	if err != nil {
		return result, fmt.Errorf("copying %s into the library: %w", m.App.Name, err)
	}
	_, findErr := lib.store.App(ctx, m.App.ID)
	newApp := errors.Is(findErr, store.ErrNotFound)
	v, created, err := lib.store.RecordImport(ctx, m.App.Name, v)
	if err != nil {
		return result, err
	}
	if newApp {
		if err := lib.seedCollections(ctx, m.App.ID, m.App.Tags); err != nil {
			return result, err
		}
	}
	if created && v.SetupStatus == store.SetupPending {
		lib.startSetup(v)
	}

	app, err := lib.App(ctx, m.App.ID)
	if err != nil {
		return result, err
	}
	result.App = &app
	result.Unchanged = !created
	lib.notify()
	return result, nil
}

// install copies src into a staging folder, then moves it into place under
// its version folder name. Staging keeps a half-finished copy from ever
// looking installed. If that exact version is already installed, the copy is
// discarded.
func (lib *Library) install(src string, m *manifest.Manifest, origin store.Version) (store.Version, error) {
	appDir := lib.layout.App(m.App.ID)
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		return store.Version{}, err
	}
	staging, err := os.MkdirTemp(appDir, ".import-")
	if err != nil {
		return store.Version{}, err
	}
	defer os.RemoveAll(staging) //nolint:errcheck // leftovers in a hidden folder are harmless

	files := filepath.Join(staging, "files")
	exclude := append(slices.Clone(snapshot.DefaultExclude), m.Package.Exclude...)
	snap, err := snapshot.Copy(src, files, exclude)
	if err != nil {
		return store.Version{}, err
	}
	// The record of what was copied lets exports leave out setup output.
	if err := snapshot.WriteIndex(files, snap); err != nil {
		return store.Version{}, err
	}

	v := origin
	v.AppID = m.App.ID
	v.Version = m.App.Version
	v.ContentHash = snap.Hash
	v.ImportedAt = time.Now()
	v.SetupStatus = store.SetupReady
	if needsSetup(m) {
		v.SetupStatus = store.SetupPending
	}
	switch _, err := os.Stat(lib.versionDir(v)); {
	case errors.Is(err, fs.ErrNotExist):
		err = os.Rename(files, lib.versionDir(v))
		return v, err
	case err != nil:
		return store.Version{}, err
	case !snapshot.HasIndex(lib.versionDir(v)):
		// Installed before Cubby kept a record; this copy has the same files.
		return v, snapshot.WriteIndex(lib.versionDir(v), snap)
	default:
		return v, nil // already installed
	}
}

// supported reports apps Cubby can't run yet: CLI apps need a terminal
// window to run in, which Cubby doesn't open yet.
func supported(m *manifest.Manifest) error {
	for _, p := range manifest.Platforms {
		if l, ok := m.LaunchFor(p); ok && l.Type == manifest.LaunchCLI {
			return fmt.Errorf("cli apps can't be added yet: Cubby doesn't open a terminal for them yet")
		}
	}
	return nil
}

// appFolder returns the absolute app folder for path, which is the folder or
// the manifest inside it.
func appFolder(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		path = filepath.Dir(path)
	}
	return filepath.Abs(path)
}
