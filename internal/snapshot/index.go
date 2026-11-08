package snapshot

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// indexPath is where an installed version records the files it was copied
// with. It lives in .cubby, which snapshots never copy, so the record
// doesn't change the version's hash. Setup output written next to the files
// later (a venv, node_modules, a build) isn't in it.
func indexPath(dir string) string {
	return filepath.Join(dir, ".cubby", "files.json")
}

// WriteIndex records s as the files of the installed copy in dir.
func WriteIndex(dir string, s Snapshot) error {
	data, err := json.MarshalIndent(s, "", "  ")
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
