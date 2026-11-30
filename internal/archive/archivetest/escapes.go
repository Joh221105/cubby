// Package archivetest checks, for tests, that unpacking stayed inside its
// folder.
package archivetest

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Escapes describes everything in parent besides the folder name, and every
// link in that folder that leads out of it, whether or not its target exists.
// A folder that wasn't created has no escapes.
func Escapes(parent, name string) ([]string, error) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return nil, err
	}
	var escapes []string
	for _, e := range entries {
		if e.Name() != name {
			escapes = append(escapes, e.Name()+" was created outside the folder")
		}
	}
	root := filepath.Join(parent, name)
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return escapes, nil
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink == 0 {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if leaves(root, strings.Split(filepath.ToSlash(rel), "/")) {
			escapes = append(escapes, fmt.Sprintf("the link %s leads outside the folder", rel))
		}
		return nil
	})
	return escapes, err
}

// leaves follows a path from root one name at a time, through every link, and
// reports whether it ever goes above root. A name that doesn't exist counts
// as a folder, since something could create it later.
func leaves(root string, todo []string) bool {
	const maxLinks = 255 // a loop leads nowhere
	var at []string
	for links := 0; len(todo) > 0 && links <= maxLinks; {
		part := todo[0]
		todo = todo[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if len(at) == 0 {
				return true
			}
			at = at[:len(at)-1]
			continue
		}
		p := filepath.Join(root, filepath.Join(at...), part)
		target, err := os.Readlink(p)
		if err != nil {
			at = append(at, part) // not a link
			continue
		}
		links++
		target = filepath.ToSlash(target)
		if strings.HasPrefix(target, "/") || filepath.VolumeName(target) != "" {
			return true
		}
		todo = append(strings.Split(target, "/"), todo...)
	}
	return false
}
