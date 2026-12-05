package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	// SetupStarted is true when the import started the version's setup,
	// which may already be over by the time this is returned.
	SetupStarted bool `json:"setupStarted"`
	// Diagnostics are the manifest's errors and warnings.
	Diagnostics manifest.Diagnostics `json:"diagnostics"`
}

// Import copies the app in the folder at path (or the folder holding the
// manifest at path) into the library as a new, immutable version. It becomes
// the app's current version, once its setup succeeds if it has one. The
// previous version is kept.
func (lib *Library) Import(ctx context.Context, path string) (ImportResult, error) {
	if err := lib.writable(); err != nil {
		return ImportResult{}, err
	}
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
	if err := lib.writable(); err != nil {
		return result, err
	}
	lib.changing.Lock()
	defer lib.changing.Unlock()
	if err := lib.clearUninstalled(ctx, m.App.ID); err != nil {
		return result, err
	}
	v, err := lib.install(ctx, src, m, origin)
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
	// Importing a version again whose setup failed tries its setup again.
	started := v.SetupStatus != store.SetupReady && lib.startSetup(v)

	app, err := lib.App(ctx, m.App.ID)
	if err != nil {
		return result, err
	}
	result.App = &app
	result.Unchanged = !created && !started
	result.SetupStarted = started
	lib.notify()
	return result, nil
}

// install copies src into a staging folder, then moves it into place under
// its version folder name. Staging keeps a half-finished copy from ever
// looking installed. If that exact version is already installed, the copy is
// discarded. The caller holds changing.
func (lib *Library) install(ctx context.Context, src string, m *manifest.Manifest, origin store.Version) (store.Version, error) {
	appDir := lib.layout.App(m.App.ID)
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		return store.Version{}, err
	}
	staging, err := os.MkdirTemp(appDir, stagingPrefix)
	if err != nil {
		return store.Version{}, err
	}
	defer os.RemoveAll(staging) //nolint:errcheck // leftovers in a hidden folder are harmless

	// A link to a folder would otherwise be copied as nothing at all.
	if info, err := os.Lstat(src); err != nil {
		return store.Version{}, err
	} else if !info.IsDir() {
		if src, err = filepath.EvalSymlinks(src); err != nil {
			return store.Version{}, err
		}
	}
	files := filepath.Join(staging, "files")
	exclude := append(slices.Clone(snapshot.DefaultExclude), m.Package.Exclude...)
	snap, err := snapshot.Copy(src, files, exclude)
	if err != nil {
		return store.Version{}, err
	}
	if !slices.ContainsFunc(snap.Files, func(f snapshot.File) bool { return f.Path == manifest.FileName }) {
		return store.Version{}, fmt.Errorf("the copy has no %s; check that [package].exclude doesn't leave it out", manifest.FileName)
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
	return lib.place(ctx, files, snap, v)
}

// stagingPrefix starts the name of the hidden folders imports are copied into.
const stagingPrefix = ".import-"

// place moves a staged copy of v into its version folder, unless it's
// already installed there, and returns v with its folder set. A folder is
// only trusted to hold v if the library says so: the part of the hash in its
// name isn't enough to tell two versions apart, and a folder no version
// claims may be what's left of one that was being removed.
func (lib *Library) place(ctx context.Context, files string, snap snapshot.Snapshot, v store.Version) (store.Version, error) {
	versions, err := lib.store.Versions(ctx, v.AppID)
	if err != nil {
		return store.Version{}, err
	}
	same := slices.IndexFunc(versions, func(o store.Version) bool {
		return o.Version == v.Version && o.ContentHash == v.ContentHash
	})
	var others []store.Version // every version but v itself
	for i, o := range versions {
		if i != same {
			others = append(others, o)
		}
	}
	if same >= 0 {
		if ok, err := lib.holds(versions[same], others, snap); err != nil || ok {
			v.Folder = versions[same].Folder
			return v, err
		}
	}

	v.Folder = lib.freeFolder(v, others)
	dir := lib.versionDir(v)
	if same >= 0 && lib.busy(v.AppID, versions) {
		return store.Version{}, ErrBusy // it may be using the folder
	}
	lib.manifests.Delete(dir)
	if err := os.RemoveAll(dir); err != nil {
		return store.Version{}, err
	}
	if err := os.Rename(files, dir); err != nil {
		return store.Version{}, err
	}
	if same >= 0 {
		return v, lib.store.Reinstalled(ctx, versions[same].ID, v.Folder, v.SetupStatus)
	}
	return v, nil
}

// holds reports whether an installed version's folder really holds its
// files, given the app's other versions. Before Cubby checked, a version
// whose name collided with another's was recorded against that one's folder.
func (lib *Library) holds(v store.Version, others []store.Version, snap snapshot.Snapshot) (bool, error) {
	dir := lib.versionDir(v)
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return false, nil // deleted behind Cubby's back
	} else if err != nil {
		return false, err
	}
	shared := slices.ContainsFunc(others, func(o store.Version) bool { return sameFolder(lib.versionDir(o), dir) })
	switch index, err := snapshot.ReadIndex(dir); {
	case err == nil:
		return index.Hash == v.ContentHash, nil
	case shared:
		return false, nil // no telling whose files these are
	case errors.Is(err, fs.ErrNotExist):
		// Installed before Cubby kept a record; the copy has the same files.
		return true, snapshot.WriteIndex(dir, snap)
	}
	return true, nil // the record is damaged, which says nothing about the files
}

// freeFolder picks a folder name for v that none of the app's other versions
// uses: the usual short one, or one with more of the hash.
func (lib *Library) freeFolder(v store.Version, others []store.Version) string {
	for _, length := range []int{shortHash, 16} {
		name := folderName(v, length)
		dir := lib.layout.Version(v.AppID, name)
		if !slices.ContainsFunc(others, func(o store.Version) bool { return sameFolder(lib.versionDir(o), dir) }) {
			return name
		}
	}
	return folderName(v, len(v.ContentHash)) // the whole hash, which no other version has
}

// sameFolder reports whether two paths are the same folder on a disk that
// ignores case, as macOS and Windows disks usually do.
func sameFolder(a, b string) bool {
	return strings.EqualFold(a, b)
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
// the manifest inside it. A link to the folder isn't resolved: it's where the
// user said the app is, and updates follow it wherever it points by then.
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
