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
	"runtime"
	"strings"
	"syscall"
	"unicode"
)

// DefaultExclude is never copied, on top of an app's [package].exclude:
// version-control data, Cubby's own metadata, OS clutter, and dependency
// folders that Cubby rebuilds for each installed version.
var DefaultExclude = []string{
	".git", ".cubby", ".DS_Store", "Thumbs.db",
	"node_modules", ".venv", "__pycache__",
}

// Snapshot is what Copy copied: every file, and a hash of them all.
type Snapshot struct {
	// Hash is a hex SHA-256 of the files' paths, contents, executable bits,
	// and symlink targets; timestamps don't count, so copying unchanged code
	// always gives the same hash.
	Hash  string `json:"hash"`
	Files []File `json:"files"` // in lexical order
}

// File is one file in a snapshot.
type File struct {
	Path   string   `json:"path"` // slash-separated, from the app's root
	Kind   FileKind `json:"kind"`
	SHA256 string   `json:"sha256,omitempty"` // hex, for files
	Target string   `json:"target,omitempty"` // for links
}

// FileKind is a regular file, an executable, or a symlink.
type FileKind string

// File kinds.
const (
	KindFile FileKind = "file"
	KindExec FileKind = "exec"
	KindLink FileKind = "link"
)

// hasExecBits is whether this OS's files say if they are executable. Windows'
// don't, so there Copy takes it from the folder's record, for apps that came
// from a .cubby file or GitHub, and hashes and exports match other OSes'.
var hasExecBits = runtime.GOOS != "windows"

// Digest is the hash of a list of files, in the order given. Copy lists
// files in lexical order, so the same files always give the same digest.
func Digest(files []File) string {
	digest := sha256.New()
	for _, f := range files {
		if f.Kind == KindLink {
			record(digest, "%s\x00link\x00%s\n", f.Path, f.Target)
		} else {
			record(digest, "%s\x00%s\x00%s\n", f.Path, f.Kind, f.SHA256)
		}
	}
	return hex.EncodeToString(digest.Sum(nil))
}

// Copy copies the folder src to dst, which must not exist yet, skipping paths
// matched by exclude, and returns what it copied.
//
// An exclude pattern without a slash matches a file or folder name at any
// depth ("dist"); a pattern with a slash matches a path from the app's root
// ("assets/raw"). Both use path.Match syntax. Excluding a folder skips
// everything inside it. Cubby's own folder is never copied (see Reserved).
func Copy(src, dst string, exclude []string) (Snapshot, error) {
	if err := os.Mkdir(dst, 0o755); err != nil {
		return Snapshot{}, err
	}
	var execs map[string]string
	if !hasExecBits {
		execs = recordedExecs(src)
	}
	var files []File
	err := filepath.WalkDir(src, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil || rel == "." {
			return err
		}
		rel = filepath.ToSlash(rel)
		if Reserved(rel) || excluded(rel, exclude) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		f, err := copyEntry(p, filepath.Join(dst, filepath.FromSlash(rel)), rel, entry)
		if err == nil && f != nil {
			if f.Kind == KindFile && execs[f.Path] == f.SHA256 {
				f.Kind = KindExec
			}
			files = append(files, *f)
		}
		return err
	})
	if err != nil {
		return Snapshot{}, err
	}
	// Links come last: Windows needs to see what a link points to, to make
	// the right kind.
	for _, f := range files {
		if f.Kind == KindLink {
			if err := os.Symlink(filepath.FromSlash(f.Target), filepath.Join(dst, filepath.FromSlash(f.Path))); err != nil {
				return Snapshot{}, LinkError(f.Path, err)
			}
		}
	}
	if files == nil {
		files = []File{}
	}
	return Snapshot{Hash: Digest(files), Files: files}, nil
}

// copyEntry copies one walked entry and returns it as a File (nil for a
// folder). It only describes links; Copy creates them. WalkDir visits entries in lexical order, so the list doesn't depend
// on the file system.
func copyEntry(src, dst, rel string, entry fs.DirEntry) (*File, error) {
	info, err := entry.Info()
	if err != nil {
		return nil, err
	}
	switch mode := info.Mode(); {
	case mode.IsDir():
		return nil, os.Mkdir(dst, 0o755)
	case mode&fs.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return nil, err
		}
		if !InsideRoot(rel, target) {
			return nil, fmt.Errorf("%s is a link to %s, which leads or could lead outside the app folder", rel, target)
		}
		return &File{Path: rel, Kind: KindLink, Target: filepath.ToSlash(target)}, nil
	case mode.IsRegular():
		kind := KindFile
		if mode&0o111 != 0 {
			kind = KindExec
		}
		sum, err := copyFile(src, dst, mode.Perm())
		if err != nil {
			return nil, err
		}
		return &File{Path: rel, Kind: kind, SHA256: hex.EncodeToString(sum)}, nil
	default:
		return nil, fmt.Errorf("%s is a %s, which can't be part of an app", rel, mode.Type())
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

// Reserved reports whether rel, a slash-separated path from the app's root,
// is Cubby's own .cubby folder or in it, under any name a file system could
// take for it: in capitals, with the trailing dots and spaces Windows drops,
// or with the invisible characters older Mac disks ignore.
func Reserved(rel string) bool {
	top, _, _ := strings.Cut(rel, "/")
	top = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, top)
	return strings.EqualFold(strings.TrimRight(top, " ."), path.Dir(IndexPath))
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

// InsideRoot reports whether a symlink at rel pointing to target stays inside
// the app folder, so the copy doesn't depend on files that won't travel.
//
// The target may only go up ("..") before it goes down. Where "a/.." leads
// depends on whether a is itself a link, so links that are each inside could
// otherwise climb out together. rel's own folders must be real folders, not
// links. Then every link's ".." climbs only through those, and no chain of
// links can leave.
func InsideRoot(rel, target string) bool {
	target = filepath.ToSlash(target)
	if target == "" || path.IsAbs(target) || filepath.VolumeName(target) != "" {
		return false
	}
	down := false
	for part := range strings.SplitSeq(target, "/") {
		switch part {
		case "", ".":
		case "..":
			if down {
				return false
			}
		default:
			down = true
		}
	}
	resolved := path.Join(path.Dir(rel), target)
	return resolved != ".." && !strings.HasPrefix(resolved, "../")
}

// LinkError explains why the symlink at rel couldn't be created.
func LinkError(rel string, err error) error {
	const privilegeNotHeld = syscall.Errno(1314) // ERROR_PRIVILEGE_NOT_HELD
	if runtime.GOOS == "windows" && errors.Is(err, privilegeNotHeld) {
		return fmt.Errorf("%s is a link, and Windows only lets Cubby create links when Developer Mode is on "+
			"(Settings > System > For developers); turn it on and try again", rel)
	}
	return err
}
