package library

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Joh221105/cubby/internal/store"
)

// The folders at the top of Cubby's folder that things are removed from.
const (
	topApps       = "apps"
	topLogs       = "logs"
	topData       = "data"
	topToolchains = "toolchains"
	topStaging    = "staging"
)

// target is something Cubby may delete. It's built from names rather than
// paths, and only these forms are valid, so that no name, wherever it came
// from, can point anywhere else:
//
//	apps/<app id>
//	apps/<app id>/<version folder, or a hidden one being installed or removed>
//	logs/<app id>
//	logs/<app id>/<log>
//	data/<app id>
//	toolchains/<node, python, or uv>/<toolchain>
type target struct {
	top, owner, leaf string
}

var (
	// appIDs matches what a manifest allows as an app ID.
	appIDs = regexp.MustCompile(`\A[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+\z`)
	// versionFolders matches the names Cubby gives version folders.
	versionFolders = regexp.MustCompile(`\A\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?\+[0-9a-f]{7,64}\z`)
)

// removedPrefix starts the name a version folder gets while it's deleted.
const removedPrefix = ".removed-"

func (t target) valid() bool {
	switch t.top {
	case topApps:
		hidden := strings.HasPrefix(t.leaf, stagingPrefix) || strings.HasPrefix(t.leaf, removedPrefix)
		return appIDs.MatchString(t.owner) && (t.leaf == "" || versionFolders.MatchString(t.leaf) || hidden && oneName(t.leaf))
	case topLogs:
		return appIDs.MatchString(t.owner) && (t.leaf == "" || oneName(t.leaf) && strings.HasSuffix(t.leaf, ".log"))
	case topData:
		return appIDs.MatchString(t.owner) && t.leaf == ""
	case topToolchains:
		return (t.owner == "node" || t.owner == "python" || t.owner == "uv") && oneName(t.leaf)
	}
	return false
}

// oneName reports whether name is the name of something in a folder, rather
// than a path that could lead out of it on any OS.
func oneName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\:\x00")
}

// inTop is the target's path from its top folder.
func (t target) inTop() string {
	return filepath.Join(t.owner, t.leaf)
}

// path is where a target is.
func (lib *Library) path(t target) string {
	return filepath.Join(lib.layout.Root, t.top, t.inTop())
}

// versionFolder is the name of a version's folder, or false if the library's
// record of it is damaged.
func versionFolder(v store.Version) (string, bool) {
	folder := v.Folder
	if folder == "" { // recorded before Cubby stored it
		folder = folderName(v, shortHash)
	}
	return folder, target{topApps, v.AppID, folder}.valid()
}

// remove deletes a target and everything in it. Links are deleted, never
// followed, so nothing outside Cubby's folder can be touched. A target that
// doesn't exist is fine.
func (lib *Library) remove(t target) error {
	if !t.valid() {
		return fmt.Errorf("refusing to delete %q: that's not something Cubby installed", t)
	}
	top, err := lib.openTop(t.top)
	if err != nil || top == nil {
		return err
	}
	defer top.Close() //nolint:errcheck // only a handle to the folder
	return removeAll(top, t.inTop())
}

// openTop opens one of the top folders for removing things from it, or
// returns nil if there's no such folder. People move these to another disk
// and leave a link behind, so this one link is followed; nothing below it is.
// It refuses a folder that overlaps another of Cubby's: what's removed from a
// "logs" that links into "data" would be data.
func (lib *Library) openTop(name string) (*os.Root, error) {
	path := filepath.Join(lib.layout.Root, name)
	top, err := os.OpenRoot(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s links to a folder that can't be found; if it's on another disk, connect it: %w", path, err)
	}
	if err != nil {
		return nil, err
	}
	info, err := top.Stat(".") // of the folder opened, wherever path leads by now
	if err == nil {
		err = lib.checkTop(name, info)
	}
	if err != nil {
		return nil, errors.Join(err, top.Close())
	}
	return top, nil
}

// checkTop refuses a top folder, given what was opened for it, that overlaps
// another one (either is the other, or is in it) or holds Cubby's folder.
func (lib *Library) checkTop(name string, opened fs.FileInfo) error {
	path := filepath.Join(lib.layout.Root, name)
	top, err := foldersTo(path)
	if err != nil {
		return fmt.Errorf("Cubby can't tell where %s leads, so it won't delete anything in it: %w", path, err) //nolint:staticcheck // starts with a name
	}
	if !os.SameFile(top[0], opened) {
		return fmt.Errorf("%s was just replaced, so Cubby won't delete anything in it; try again", path)
	}
	for _, other := range []string{topApps, topLogs, topData, topToolchains, topStaging} {
		if other == name {
			continue
		}
		p := filepath.Join(lib.layout.Root, other)
		folders, err := foldersTo(p)
		if err != nil {
			continue // missing, or on a disk that is, so not where anything is deleted
		}
		if among(folders, top[0]) || among(top, folders[0]) {
			return fmt.Errorf("%s and %s are the same folder, or one is in the other, so Cubby won't delete anything in them; "+
				"give each a folder of its own", path, p)
		}
	}
	root, err := foldersTo(lib.layout.Root)
	if err != nil {
		return err
	}
	if among(root, top[0]) {
		return fmt.Errorf("%s leads to a folder that holds all of Cubby's files, so Cubby won't delete anything in it; "+
			"give it a folder of its own", path)
	}
	return nil
}

// foldersTo returns the folder at path, wherever links lead, and every folder
// it's in.
func foldersTo(path string) ([]fs.FileInfo, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if path, err = realPath(path); err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	folders := []fs.FileInfo{info}
	for parent := filepath.Dir(path); parent != path; path, parent = parent, filepath.Dir(parent) {
		if info, err := os.Stat(parent); err == nil {
			folders = append(folders, info)
		}
	}
	return folders, nil
}

// among reports whether a folder is one of folders, under any name.
func among(folders []fs.FileInfo, folder fs.FileInfo) bool {
	return slices.ContainsFunc(folders, func(f fs.FileInfo) bool { return os.SameFile(f, folder) })
}

// removeAll deletes a path in root. Folders made read-only, as some package
// caches are, are made writable first.
func removeAll(root *os.Root, path string) error {
	err := root.RemoveAll(path)
	if errors.Is(err, fs.ErrPermission) {
		_ = fs.WalkDir(root.FS(), filepath.ToSlash(path), func(p string, entry fs.DirEntry, err error) error {
			if err == nil && entry.IsDir() {
				_ = root.Chmod(filepath.FromSlash(p), 0o755) // removing it says what's wrong
			}
			return nil
		})
		err = root.RemoveAll(path)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil // a parent folder is missing, so there's nothing to delete
	}
	return err
}

// removeVersionFolder deletes a version's folder along with its row, which
// forget deletes. The folder is moved aside first: if it can't be (its disk
// is missing, a program has it open), the version stays whole; once it has
// been, whatever is left of it can't be mistaken for an installed version.
func (lib *Library) removeVersionFolder(t target, forget func() error) error {
	if !t.valid() {
		return fmt.Errorf("refusing to delete %q: that's not something Cubby installed", t)
	}
	top, err := lib.openTop(t.top)
	if err != nil {
		return err
	}
	if top == nil {
		return forget()
	}
	defer top.Close() //nolint:errcheck // only a handle to the folder

	aside := target{t.top, t.owner, removedPrefix + t.leaf}
	if err := removeAll(top, aside.inTop()); err != nil { // left by an earlier try
		return err
	}
	err = top.Rename(t.inTop(), aside.inTop())
	if errors.Is(err, fs.ErrNotExist) {
		return forget() // its folder is already gone
	}
	if err != nil {
		return err
	}
	if err := forget(); err != nil {
		return errors.Join(err, top.Rename(aside.inTop(), t.inTop()))
	}
	return removeAll(top, aside.inTop())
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
