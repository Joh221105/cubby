// Package snapshot copies an app's source folder into the library and
// computes a content hash of exactly what it copied, so that a version number
// plus a hash always names the same code.
package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// DefaultExclude is never copied, on top of an app's [package].exclude:
// version-control data, Cubby's own metadata, OS clutter, and dependency
// folders that Cubby rebuilds for each installed version.
var DefaultExclude = []string{
	".git", ".cubby", ".DS_Store", "Thumbs.db",
	"node_modules", ".venv", "__pycache__",
}

// Copy copies the folder src to dst, which must not exist yet, skipping paths
// matched by exclude. It returns a hex SHA-256 hash of the copied files'
// paths, contents, executable bits, and symlink targets; timestamps don't
// count, so copying unchanged code always gives the same hash.
//
// An exclude pattern without a slash matches a file or folder name at any
// depth ("dist"); a pattern with a slash matches a path from the app's root
// ("assets/raw"). Both use path.Match syntax. Excluding a folder skips
// everything inside it.
func Copy(src, dst string, exclude []string) (string, error) {
	if err := os.Mkdir(dst, 0o755); err != nil {
		return "", err
	}
	digest := sha256.New()
	err := filepath.WalkDir(src, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil || rel == "." {
			return err
		}
		rel = filepath.ToSlash(rel)
		if excluded(rel, exclude) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		return copyEntry(p, filepath.Join(dst, filepath.FromSlash(rel)), rel, entry, digest)
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// copyEntry copies one walked entry and adds it to the digest. WalkDir visits
// entries in lexical order, so the digest doesn't depend on the file system.
func copyEntry(src, dst, rel string, entry fs.DirEntry, digest hash.Hash) error {
	info, err := entry.Info()
	if err != nil {
		return err
	}
	switch mode := info.Mode(); {
	case mode.IsDir():
		return os.Mkdir(dst, 0o755)
	case mode&fs.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if !insideRoot(rel, target) {
			return fmt.Errorf("%s is a link to %s, outside the app folder", rel, target)
		}
		record(digest, "%s\x00link\x00%s\n", rel, filepath.ToSlash(target))
		return os.Symlink(target, dst)
	case mode.IsRegular():
		kind := "file"
		if mode&0o111 != 0 {
			kind = "exec"
		}
		sum, err := copyFile(src, dst, mode.Perm())
		if err != nil {
			return err
		}
		record(digest, "%s\x00%s\x00%x\n", rel, kind, sum)
		return nil
	default:
		return fmt.Errorf("%s is a %s, which can't be part of an app", rel, mode.Type())
	}
}

// record adds one line to the digest. Writing to a hash never fails.
func record(digest hash.Hash, format string, args ...any) {
	_, _ = fmt.Fprintf(digest, format, args...)
}

// copyFile copies src to dst with the given permissions and returns the
// SHA-256 of the bytes it wrote.
func copyFile(src, dst string, perm fs.FileMode) (sum []byte, err error) {
	in, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer in.Close() //nolint:errcheck // read-only; the copy is checked through out

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, out.Close()) }()

	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h), in); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// excluded reports whether rel, a slash-separated path from the app's root,
// matches any pattern.
func excluded(rel string, patterns []string) bool {
	for _, pattern := range patterns {
		pattern = strings.TrimSuffix(pattern, "/")
		subject := rel
		if !strings.Contains(pattern, "/") {
			subject = path.Base(rel)
		}
		if ok, _ := path.Match(pattern, subject); ok {
			return true
		}
	}
	return false
}

// insideRoot reports whether a symlink at rel pointing to target stays inside
// the app folder, so the copy doesn't depend on files that won't travel.
func insideRoot(rel, target string) bool {
	target = filepath.ToSlash(target)
	if path.IsAbs(target) || filepath.IsAbs(target) {
		return false
	}
	resolved := path.Join(path.Dir(rel), target)
	return resolved != ".." && !strings.HasPrefix(resolved, "../")
}
