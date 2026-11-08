package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Joh221105/cubby/internal/bundle"
	"github.com/Joh221105/cubby/internal/snapshot"
	"github.com/Joh221105/cubby/internal/store"
)

// LargeExport is the size above which an export warns that it probably
// includes build output or dependencies.
const LargeExport = 100 << 20

// ExportResult reports a written .cubby file.
type ExportResult struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	// Large is true for files over LargeExport.
	Large bool `json:"large"`
}

// ExportName is the file name an app's current version exports to, such as
// "Interactive-Textbook-1.0.0.cubby".
func (lib *Library) ExportName(ctx context.Context, appID string) (string, error) {
	a, err := lib.store.App(ctx, appID)
	if err != nil {
		return "", err
	}
	name := strings.Trim(unsafeName.ReplaceAllString(a.Name, "-"), "-")
	if name == "" {
		name = a.ID
	}
	return name + "-" + a.Current.Version + bundle.Ext, nil
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._]+`)

// Export writes the app's current version to a .cubby file at path: the
// files it was installed with, never its setup output or its data.
func (lib *Library) Export(ctx context.Context, appID, path string) (ExportResult, error) {
	a, err := lib.store.App(ctx, appID)
	if err != nil {
		return ExportResult{}, err
	}
	dir := lib.versionDir(a.Current)
	snap, err := lib.installedFiles(a.Current)
	if err != nil {
		return ExportResult{}, err
	}

	// Write next to the destination, then move into place, so a failed
	// export never leaves a half-written file behind.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".cubby-export-*")
	if err != nil {
		return ExportResult{}, err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after the rename
	err = bundle.Write(tmp, dir, bundle.Header{AppID: a.ID, Name: a.Name, Version: a.Current.Version,
		Hash: snap.Hash, Files: snap.Files})
	if err = errors.Join(err, tmp.Close()); err != nil {
		return ExportResult{}, fmt.Errorf("exporting %s: %w", a.Name, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return ExportResult{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return ExportResult{}, err
	}
	return ExportResult{Path: path, Size: info.Size(), Large: info.Size() > LargeExport}, nil
}

// installedFiles lists the files a version was installed with. Versions
// installed before Cubby kept that record get one now, if their folder
// still holds exactly the files that were hashed on import.
func (lib *Library) installedFiles(v store.Version) (snapshot.Snapshot, error) {
	dir := lib.versionDir(v)
	snap, err := snapshot.ReadIndex(dir)
	if !errors.Is(err, fs.ErrNotExist) {
		return snap, err
	}
	m := lib.installedManifest(v)
	if m == nil {
		return snapshot.Snapshot{}, fmt.Errorf("version %s is missing or damaged on disk", v.Version)
	}
	scratch, err := os.MkdirTemp("", "cubby-scan-")
	if err != nil {
		return snapshot.Snapshot{}, err
	}
	defer os.RemoveAll(scratch) //nolint:errcheck // a temporary copy
	exclude := append(slices.Clone(snapshot.DefaultExclude), m.Package.Exclude...)
	snap, err = snapshot.Copy(dir, filepath.Join(scratch, "files"), exclude)
	if err != nil {
		return snapshot.Snapshot{}, err
	}
	if snap.Hash != v.ContentHash {
		return snapshot.Snapshot{}, fmt.Errorf("version %s was installed before Cubby kept a list of its files, and its "+
			"setup added files since; update it from its source, then export again", v.Version)
	}
	return snap, snapshot.WriteIndex(dir, snap)
}

// PrepareFile unpacks a .cubby file into a staging folder and returns its
// review. Nothing in it runs until Install is called with the review's ID.
// A file for an app already installed is reviewed as an update.
func (lib *Library) PrepareFile(ctx context.Context, path string) (Review, ImportResult, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return Review{}, ImportResult{}, err
	}
	id, err := newID()
	if err != nil {
		return Review{}, ImportResult{}, err
	}
	dir := filepath.Join(lib.layout.Staging(), id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Review{}, ImportResult{}, err
	}
	fail := func(result ImportResult, err error) (Review, ImportResult, error) {
		return Review{}, result, errors.Join(err, os.RemoveAll(dir))
	}

	src := filepath.Join(dir, "app")
	h, err := bundle.Read(path, src)
	if err != nil {
		return fail(ImportResult{}, err)
	}
	m, result, err := loadStaged(src, filepath.Base(path))
	if err != nil {
		return fail(result, err)
	}
	if m.App.ID != h.AppID || m.App.Version != h.Version {
		return fail(result, fmt.Errorf("%w: it says it holds %s %s, but its cubby.toml is %s %s",
			bundle.ErrNotABundle, h.AppID, h.Version, m.App.ID, m.App.Version))
	}

	review := lib.review(ctx, m, Review{Source: string(store.SourceFile), File: filepath.Base(path)})
	return lib.hold(review, result, &pendingInstall{dir: dir, src: src, m: m,
		origin: store.Version{Source: store.SourceFile, SourcePath: path}})
}
