package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/Joh221105/cubby/internal/store"
)

// ErrBusy means an app is running or setting up, so its version can't change.
var ErrBusy = errors.New("stop the app before switching versions")

// VersionInfo is one installed version of an app, for its version history.
type VersionInfo struct {
	ID      int64  `json:"id"`
	Version string `json:"version"`
	// ImportedAt is Unix milliseconds.
	ImportedAt  int64  `json:"importedAt"`
	Source      Source `json:"source"`
	SetupStatus string `json:"setupStatus"`
	Current     bool   `json:"current"`
}

// Versions lists an app's installed versions, newest first.
func (lib *Library) Versions(ctx context.Context, appID string) ([]VersionInfo, error) {
	a, err := lib.store.App(ctx, appID)
	if err != nil {
		return nil, err
	}
	stored, err := lib.store.Versions(ctx, appID)
	if err != nil {
		return nil, err
	}
	versions := make([]VersionInfo, 0, len(stored))
	for _, v := range stored {
		versions = append(versions, VersionInfo{
			ID:          v.ID,
			Version:     v.Version,
			ImportedAt:  v.ImportedAt.UnixMilli(),
			Source:      source(v),
			SetupStatus: string(v.SetupStatus),
			Current:     v.ID == a.Current.ID,
		})
	}
	return versions, nil
}

// UseVersion makes an installed version current, such as rolling back to
// the one before a broken update. Each version keeps its own setup (its venv
// or node_modules), so nothing is reinstalled, and all versions share the
// app's data folder. The app must not be running.
func (lib *Library) UseVersion(ctx context.Context, appID string, versionID int64) error {
	a, err := lib.store.App(ctx, appID)
	if err != nil {
		return err
	}
	if a.Current.ID == versionID {
		return nil
	}
	if lib.busy(a) {
		return fmt.Errorf("%w (%s)", ErrBusy, a.Name)
	}
	versions, err := lib.store.Versions(ctx, appID)
	if err != nil {
		return err
	}
	var target *store.Version
	for i := range versions {
		if versions[i].ID == versionID {
			target = &versions[i]
		}
	}
	if target == nil {
		return fmt.Errorf("version %d of %s: %w", versionID, a.Name, store.ErrNotFound)
	}
	m := lib.installedManifest(*target)
	if m == nil {
		return fmt.Errorf("version %s of %s is missing or damaged on disk", target.Version, a.Name)
	}
	if err := lib.store.SetCurrent(ctx, appID, versionID, m.App.Name); err != nil {
		return err
	}
	// The last update check compared against the old version.
	lib.mu.Lock()
	delete(lib.updates, appID)
	lib.mu.Unlock()
	lib.notify()
	return nil
}

// UpdateFromSource imports an app again from the folder it came from.
func (lib *Library) UpdateFromSource(ctx context.Context, appID string) (ImportResult, error) {
	a, err := lib.store.App(ctx, appID)
	if err != nil {
		return ImportResult{}, err
	}
	if a.Current.Source != store.SourceFolder {
		return ImportResult{}, fmt.Errorf("%s didn't come from a folder", a.Name)
	}
	if _, err := os.Stat(a.Current.SourcePath); errors.Is(err, fs.ErrNotExist) {
		return ImportResult{}, fmt.Errorf("%s's folder %s is gone; add it again from its new location",
			a.Name, displayPath(a.Current.SourcePath))
	}
	return lib.Import(ctx, a.Current.SourcePath)
}

// busy reports whether an app is running or setting up its current version.
func (lib *Library) busy(a store.App) bool {
	lib.mu.Lock()
	defer lib.mu.Unlock()
	_, running := lib.running[a.ID]
	return running || lib.settingUp[a.Current.ID]
}
