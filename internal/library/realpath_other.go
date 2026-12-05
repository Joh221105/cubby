//go:build !windows

package library

import "path/filepath"

// realPath is path without any links in it.
func realPath(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
