package archive

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Joh221105/cubby/internal/snapshot"
)

// Limits caps what one archive may unpack to, so a small file can't fill the
// disk.
type Limits struct {
	MaxBytes   int64 // total size of the files
	MaxEntries int   // files, folders, and links
}

// DefaultLimits leaves plenty of room for the largest archives Cubby unpacks:
// a Node release is about 200 MB in 6,000 files.
var DefaultLimits = Limits{MaxBytes: 4 << 30, MaxEntries: 200_000}

// Longer names than these can't be used on macOS anyway, and would let one
// entry ask for thousands of folders.
const (
	maxName   = 1024
	maxTarget = 1024
)

// Folder is a new folder being filled from an archive that isn't trusted.
// Nothing is ever written outside it or through a link: links are only
// created once everything else is in place, and only where they stay inside.
type Folder struct {
	root    *os.Root
	limits  Limits
	bytes   int64
	entries int
	dirs    map[string]bool // folders already created
	links   []link
}

type link struct{ name, target string }

// Unpack creates dst, which must not exist, calls fill to write into it, and
// then creates the links fill asked for. If it fails, what it wrote so far is
// left for the caller to remove.
func Unpack(dst string, limits Limits, fill func(*Folder) error) (err error) {
	if err := os.Mkdir(dst, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	f := &Folder{root: root, limits: limits, dirs: map[string]bool{".": true}}
	if err := fill(f); err != nil {
		return err
	}
	return f.createLinks()
}

// Dir creates a folder, and the folders it is in.
func (f *Folder) Dir(name string) error {
	name, err := clean(name)
	if err != nil {
		return err
	}
	if f.dirs[name] {
		return f.count(0) // listing a folder twice still takes an entry
	}
	return f.mkdirAll(name)
}

// File creates a file holding what r reads. An existing file is never
// replaced.
func (f *Folder) File(name string, r io.Reader, perm fs.FileMode) (err error) {
	name, err = clean(name)
	if err != nil {
		return err
	}
	if err := f.mkdirAll(path.Dir(name)); err != nil {
		return err
	}
	if err := f.count(0); err != nil {
		return err
	}
	out, err := f.root.OpenFile(filepath.FromSlash(name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		// Something already there is a clash, however the OS words it: a
		// folder in the way is ErrExist on macOS but "is a directory" on
		// Windows.
		if _, statErr := f.root.Lstat(filepath.FromSlash(name)); errors.Is(err, fs.ErrExist) || statErr == nil {
			return taken(name)
		}
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	n, err := io.Copy(out, io.LimitReader(r, f.limits.MaxBytes-f.bytes+1))
	if err != nil {
		return err
	}
	return f.grow(n)
}

// Link asks for a symlink at name pointing to target. It is created once
// everything else is.
func (f *Folder) Link(name, target string) error {
	name, err := clean(name)
	if err != nil {
		return err
	}
	if !snapshot.InsideRoot(name, target) {
		return fmt.Errorf("%s is a link to %s, which leads or could lead outside its folder", name, target)
	}
	if len(target) > maxTarget {
		return fmt.Errorf("%s links to a path that is too long", name)
	}
	// Creating the folders it is in now means that if one of them is also a
	// link, that link finds a folder in its place.
	if err := f.mkdirAll(path.Dir(name)); err != nil {
		return err
	}
	f.links = append(f.links, link{name, target})
	return f.count(0)
}

// skip counts an entry of size bytes that isn't unpacked.
func (f *Folder) skip(size int64) error {
	return f.count(size)
}

// createLinks creates the links last. Every folder is real until now, so a
// link that another entry is inside of, under any spelling the file system
// considers the same name, is refused because something is already there.
func (f *Folder) createLinks() error {
	for _, l := range f.links {
		switch err := f.root.Symlink(filepath.FromSlash(l.target), filepath.FromSlash(l.name)); {
		case errors.Is(err, fs.ErrExist):
			return taken(l.name)
		case err != nil:
			return snapshot.LinkError(l.name, err)
		}
	}
	return nil
}

func (f *Folder) mkdirAll(name string) error {
	if f.dirs[name] {
		return nil
	}
	if err := f.mkdirAll(path.Dir(name)); err != nil {
		return err
	}
	if err := f.count(0); err != nil {
		return err
	}
	err := f.root.Mkdir(filepath.FromSlash(name), 0o755)
	if errors.Is(err, fs.ErrExist) {
		// The same folder spelled differently is fine: "Site" and "site" are
		// one folder on most Macs and PCs.
		info, statErr := f.root.Lstat(filepath.FromSlash(name))
		if statErr != nil {
			return statErr
		}
		if !info.IsDir() {
			return taken(name)
		}
		err = nil
	}
	if err != nil {
		return err
	}
	f.dirs[name] = true
	return nil
}

// count counts one entry of size bytes against the limits.
func (f *Folder) count(size int64) error {
	f.entries++
	if f.entries > f.limits.MaxEntries {
		return fmt.Errorf("it holds more than %d files and folders", f.limits.MaxEntries)
	}
	return f.grow(size)
}

func (f *Folder) grow(size int64) error {
	if size > f.limits.MaxBytes-f.bytes {
		return fmt.Errorf("it unpacks to more than %s", gigabytes(f.limits.MaxBytes))
	}
	f.bytes += size
	return nil
}

func taken(name string) error {
	return fmt.Errorf("%s is listed more than once, perhaps in different capitals or as both a file and a folder", name)
}

func gigabytes(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%d GB", n>>30)
	}
	return fmt.Sprintf("%d bytes", n)
}

// clean returns an archive entry's name as a slash-separated path inside the
// folder, refusing names that escape it ("../x", "/etc/x").
func clean(name string) (string, error) {
	rel := path.Clean(strings.ReplaceAll(name, `\`, "/"))
	if path.IsAbs(rel) || !filepath.IsLocal(filepath.FromSlash(rel)) {
		return "", fmt.Errorf("archive entry %q points outside its folder", name)
	}
	if len(rel) > maxName {
		return "", fmt.Errorf("archive entry %q has a name that is too long", rel[:40]+"...")
	}
	return rel, nil
}
