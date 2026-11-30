package snapshot

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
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

// WriteIndex records s as the files of the installed copy in dir.
func WriteIndex(dir string, s Snapshot) error {
	data, err := EncodeIndex(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(indexPath(dir)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(indexPath(dir), data, 0o644)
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
