package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Joh221105/cubby/internal/store"
)

// Uninstalled reports what an uninstall removed.
type Uninstalled struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Bytes is how much disk space it freed.
	Bytes int64 `json:"bytes"`
	// DataDir is the app's data folder if it was kept, or "" if it was
	// deleted or the app had none. Installing the app again picks it up.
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
	if err := lib.forget(ctx, a, versions, deleteData); err != nil {
		return Uninstalled{}, err
	}
	for _, v := range versions {
		lib.manifests.Delete(lib.versionDir(v))
	}
	defer lib.notify()

	result := Uninstalled{ID: a.ID, Name: a.Name}
	for _, dir := range lib.appFolders(appID, deleteData) {
		result.Bytes += diskUse(dir)
	}
	if err := lib.removeUninstalled(ctx, store.Uninstall{AppID: appID, DeleteData: deleteData}); err != nil {
		return result, fmt.Errorf("%s is uninstalled, but some of its files couldn't be removed; "+
			"Cubby will try again the next time it starts: %w", a.Name, err)
	}
	if info, err := os.Stat(lib.layout.Data(appID)); err == nil && info.IsDir() {
		result.DataDir = lib.layout.Data(appID)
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

// appFolders are the folders an uninstall removes.
func (lib *Library) appFolders(appID string, deleteData bool) []string {
	dirs := []string{lib.layout.App(appID), lib.layout.Logs(appID)}
	if deleteData {
		dirs = append(dirs, lib.layout.Data(appID))
	}
	return dirs
}

// removeUninstalled removes an uninstalled app's files, and clears the record
// that they're to be removed once they're all gone.
func (lib *Library) removeUninstalled(ctx context.Context, u store.Uninstall) error {
	var errs []error
	for _, dir := range lib.appFolders(u.AppID, u.DeleteData) {
		errs = append(errs, lib.remove(dir))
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

// remove deletes a file or folder inside Cubby's folder, along with
// everything in it. Links are deleted, never followed, so nothing outside
// Cubby's folder can be touched.
func (lib *Library) remove(path string) error {
	rel, err := filepath.Rel(lib.layout.Root, path)
	if err != nil {
		return err
	}
	if rel == "." || !filepath.IsLocal(rel) {
		return fmt.Errorf("refusing to delete %s: it isn't inside Cubby's folder", path)
	}
	root, err := os.OpenRoot(lib.layout.Root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close() //nolint:errcheck // only a handle to the folder
	err = root.RemoveAll(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // a parent folder is missing, so there's nothing to delete
	}
	return err
}

// diskUse is how many bytes the files in a file or folder hold, counting a
// file with several names once per name and not following links. Whatever
// can't be read counts as nothing.
func diskUse(path string) int64 {
	var total int64
	_ = filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // unreadable files just aren't counted
		}
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total
}
