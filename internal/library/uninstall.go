package library

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/Joh221105/cubby/internal/store"
)

// Uninstalled reports what an uninstall removed.
type Uninstalled struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Bytes is how much disk space it freed.
	Bytes int64 `json:"bytes"`
	// DataDir is the app's data folder if it was kept, or "" if it wasn't
	// (or is yet to be removed) or the app had none. Installing the app again picks it up.
	DataDir string `json:"dataDir"`
}

// Uninstall removes an app: its versions, logs, launch history, and place in
// collections. Its data folder is kept unless deleteData is set. The app must
// not be running or setting up (ErrBusy).
//
// The app leaves the library first, in one step that also records that its
// files are to be removed, so a crash part way can't leave a broken app
// behind; the next start removes the rest. If some files can't be removed
// (say, another program has one open), Uninstall returns an error saying so,
// with the app already gone from the library.
func (lib *Library) Uninstall(ctx context.Context, appID string, deleteData bool) (Uninstalled, error) {
	if err := lib.writable(); err != nil {
		return Uninstalled{}, err
	}
	if !appIDs.MatchString(appID) {
		return Uninstalled{}, fmt.Errorf("%q isn't an app ID", appID)
	}
	lib.changing.Lock()
	defer lib.changing.Unlock()
	a, err := lib.store.App(ctx, appID)
	if err != nil {
		return Uninstalled{}, err
	}
	versions, err := lib.store.Versions(ctx, appID)
	if err != nil {
		return Uninstalled{}, err
	}
	targets := uninstallTargets(appID, deleteData)
	for _, t := range targets {
		top, err := lib.openTop(t.top)
		if err != nil { // its files couldn't be removed, so the app stays
			return Uninstalled{}, err
		}
		if top != nil {
			_ = top.Close() // only a handle to the folder
		}
	}
	if err := lib.forget(ctx, a, versions, deleteData); err != nil {
		return Uninstalled{}, err
	}
	for _, v := range versions {
		lib.manifests.Delete(lib.versionDir(v))
	}
	defer lib.notify()

	result := Uninstalled{ID: a.ID, Name: a.Name}
	for _, t := range targets {
		result.Bytes += diskUse(lib.path(t))
	}
	if info, err := os.Stat(lib.layout.Data(appID)); err == nil && info.IsDir() && !deleteData {
		result.DataDir = lib.layout.Data(appID)
	}
	if err := lib.removeUninstalled(ctx, store.Uninstall{AppID: appID, DeleteData: deleteData}); err != nil {
		return result, fmt.Errorf("%s is uninstalled, but some of its files couldn't be removed; "+
			"Cubby will try again the next time it starts: %w", a.Name, err)
	}
	return result, nil
}

// forget deletes an app's rows unless it's busy. Holding mu throughout means
// it can't be launched in between.
func (lib *Library) forget(ctx context.Context, a store.App, versions []store.Version, deleteData bool) error {
	lib.mu.Lock()
	defer lib.mu.Unlock()
	if lib.busyLocked(a.ID, versions) {
		return fmt.Errorf("%w (%s)", ErrBusy, a.Name)
	}
	if err := lib.store.Uninstall(ctx, a.ID, deleteData); err != nil {
		return err
	}
	delete(lib.updates, a.ID)
	return nil
}

// uninstallTargets are what an uninstall removes.
func uninstallTargets(appID string, deleteData bool) []target {
	targets := []target{{top: topApps, owner: appID}, {top: topLogs, owner: appID}}
	if deleteData {
		targets = append(targets, target{top: topData, owner: appID})
	}
	return targets
}

// removeUninstalled removes an uninstalled app's files, and clears the record
// that they're to be removed once they're all gone. A record that doesn't
// name an app is never acted on. It isn't cleared either: Cubby doesn't write
// those, refusing one costs nothing, and it may mean more to a newer Cubby.
func (lib *Library) removeUninstalled(ctx context.Context, u store.Uninstall) error {
	var errs []error
	for _, t := range uninstallTargets(u.AppID, u.DeleteData) {
		errs = append(errs, lib.remove(t))
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return lib.store.FinishUninstall(ctx, u.AppID)
}

// resumeUninstalls finishes uninstalls that were cut off. Files that still
// can't be removed wait for the next start.
func (lib *Library) resumeUninstalls(ctx context.Context) error {
	unfinished, err := lib.store.UnfinishedUninstalls(ctx)
	if err != nil {
		return err
	}
	for _, u := range unfinished {
		_ = lib.removeUninstalled(ctx, u) // still recorded, so it's tried again
	}
	return nil
}

// clearUninstalled finishes an earlier uninstall of an app that's about to be
// installed again, so that it isn't finished later, on the new copy.
func (lib *Library) clearUninstalled(ctx context.Context, appID string) error {
	unfinished, err := lib.store.UnfinishedUninstalls(ctx)
	if err != nil {
		return err
	}
	for _, u := range unfinished {
		if u.AppID != appID {
			continue
		}
		if err := lib.removeUninstalled(ctx, u); err != nil {
			return fmt.Errorf("%s was uninstalled, but some of its files couldn't be removed: %w", appID, err)
		}
	}
	return nil
}
