package snapshot

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// IndexPath is where an installed version records the files it was copied
// with, slash-separated from its root. It lives in .cubby, which snapshots never copy, so the record
// doesn't change the version's hash. Setup output written next to the files
// later (a venv, node_modules, a build) isn't in it.
//
// Unpacked apps waiting for their review can have one too. On Windows, Copy
// reads it to learn which files are executable.
const IndexPath = ".cubby/files.json"

func indexPath(dir string) string {
	return filepath.Join(dir, filepath.FromSlash(IndexPath))
}

// EncodeIndex returns the contents of s's file record.
func EncodeIndex(s Snapshot) ([]byte, error) {
	return json.MarshalIndent(s, "", "  ")
}

// WriteIndex records s as the files of the installed copy in dir, replacing
// any earlier record in one step, so a crash can't leave part of one. It never
// writes through a link.
func WriteIndex(dir string, s Snapshot) error {
	data, err := EncodeIndex(s)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close() //nolint:errcheck // nothing is written through it

	folder, name := path.Split(IndexPath)
	folder = path.Clean(folder)
	if err := root.Mkdir(folder, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	info, err := root.Lstat(folder)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s must be a folder, but it's a file or a link", filepath.Join(dir, folder))
	}
	cubby, err := root.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer cubby.Close()                                             //nolint:errcheck // nothing is written through it
	if info, err := cubby.Lstat(name); err == nil && info.IsDir() { // which a file can't be renamed over
		if err := cubby.Remove(name); err != nil {
			return err
		}
	}
	// Renaming replaces a link rather than what it points to. The name is new
	// each time, as two processes may be recording the same copy.
	temp := name + "." + rand.Text()
	if err := writeNew(cubby, temp, data); err != nil {
		return errors.Join(err, removeIfThere(cubby, temp))
	}
	if err := cubby.Rename(temp, name); err != nil {
		return errors.Join(err, removeIfThere(cubby, temp))
	}
	return nil
}

func writeNew(root *os.Root, name string, data []byte) (err error) {
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Sync() // or the rename could reach the disk before the data
}

func removeIfThere(root *os.Root, name string) error {
	if err := root.Remove(name); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// ReadIndex returns the files recorded for dir by WriteIndex, or an error
// wrapping fs.ErrNotExist for copies made before Cubby kept the record.
func ReadIndex(dir string) (Snapshot, error) {
	data, err := os.ReadFile(indexPath(dir))
	if err != nil {
		return Snapshot{}, err
	}
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return Snapshot{}, err
	}
	if s.Hash != Digest(s.Files) {
		return Snapshot{}, errors.New("the installed file list is damaged")
	}
	return s, nil
}

// HasIndex reports whether dir has a file record.
func HasIndex(dir string) bool {
	_, err := os.Stat(indexPath(dir))
	return !errors.Is(err, fs.ErrNotExist)
}

// recordedExecs returns the files dir's record says are executable, with
// their hashes. It's empty if dir has no usable record.
func recordedExecs(dir string) map[string]string {
	s, err := ReadIndex(dir)
	if err != nil {
		return nil
	}
	execs := map[string]string{}
	for _, f := range s.Files {
		if f.Kind == KindExec {
			execs[f.Path] = f.SHA256
		}
	}
	return execs
}
