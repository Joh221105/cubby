package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"

	"github.com/Joh221105/cubby/internal/store"
)

// ErrBusy means an app is running or setting up, so its versions can't change.
var ErrBusy = errors.New("the app is running or being set up; stop it, or wait for its setup, first")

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
// app's data folder. A version whose setup failed is set up again first, and
// becomes current only if that succeeds. The app must not be running or
// setting up.
func (lib *Library) UseVersion(ctx context.Context, appID string, versionID int64) error {
	if err := lib.writable(); err != nil {
		return err
	}
	lib.changing.Lock()
	defer lib.changing.Unlock()
	a, err := lib.store.App(ctx, appID)
	if err != nil {
		return err
	}
	versions, err := lib.store.Versions(ctx, appID)
	if err != nil {
		return err
	}
	incoming, err := lib.store.IncomingVersions(ctx)
	if err != nil {
		return err
	}
	if _, updating := incoming[appID]; a.Current.ID == versionID && !updating {
		return nil
	}
	if lib.busy(appID, versions) {
		return fmt.Errorf("%w (%s)", ErrBusy, a.Name)
	}
	i := slices.IndexFunc(versions, func(v store.Version) bool { return v.ID == versionID })
	if i < 0 {
		return fmt.Errorf("version %d of %s: %w", versionID, a.Name, store.ErrNotFound)
	}
	target := versions[i]
	m := lib.installedManifest(target)
	if m == nil {
		return fmt.Errorf("version %s of %s is missing or damaged on disk", target.Version, a.Name)
	}
	if target.SetupStatus != store.SetupReady && target.ID != a.Current.ID {
		if err := lib.store.SetIncoming(ctx, appID, target.ID); err != nil {
			return err
		}
		lib.dropUpdate(a, target)
		lib.startSetup(target)
		lib.notify()
		return nil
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

// ClearIncoming gives up on an app's update whose setup failed. The app's
// current version isn't touched, so it may be running, and the failed one
// stays installed. If there's no update to clear, it does nothing; one that's
// being set up is left to finish (ErrBusy).
func (lib *Library) ClearIncoming(ctx context.Context, appID string) error {
	if err := lib.writable(); err != nil {
		return err
	}
	lib.changing.Lock()
	defer lib.changing.Unlock()
	// Setups only start with changing held. So if this one isn't running now,
	// what's read next is how it ended, and stays so until this is done.
	lib.mu.Lock()
	settingUp := maps.Clone(lib.settingUp)
	lib.mu.Unlock()
	a, err := lib.store.App(ctx, appID)
	if err != nil {
		return err
	}
	incoming, err := lib.store.IncomingVersions(ctx)
	if err != nil {
		return err
	}
	v, updating := incoming[appID]
	if !updating {
		return nil
	}
	if settingUp[v.ID] || v.SetupStatus != store.SetupFailed {
		return fmt.Errorf("%w (%s)", ErrBusy, a.Name)
	}
	if err := lib.store.SetCurrent(ctx, appID, a.Current.ID, a.Name); err != nil {
		return err
	}
	lib.notify()
	return nil
}

// dropUpdate stops offering an update that v, which the app is now being
// updated to, already is. What else the last check learned still holds.
func (lib *Library) dropUpdate(a store.App, v store.Version) {
	ref, ok := trackedRef(a.Current)
	if !ok {
		return
	}
	lib.mu.Lock()
	defer lib.mu.Unlock()
	if state := lib.updates[a.ID]; state.update != nil && isCommit(v, ref, state.update.Commit) {
		state.update = nil
		lib.updates[a.ID] = state
	}
}

// UpdateFromSource imports an app again from the folder it came from.
func (lib *Library) UpdateFromSource(ctx context.Context, appID string) (ImportResult, error) {
	if err := lib.writable(); err != nil {
		return ImportResult{}, err
	}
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

// busy reports whether an app is running or setting up any of its versions.
func (lib *Library) busy(appID string, versions []store.Version) bool {
	lib.mu.Lock()
	defer lib.mu.Unlock()
	return lib.busyLocked(appID, versions)
}

// busyLocked is busy for callers holding mu.
func (lib *Library) busyLocked(appID string, versions []store.Version) bool {
	_, running := lib.running[appID]
	return running || slices.ContainsFunc(versions, func(v store.Version) bool { return lib.settingUp[v.ID] })
}
