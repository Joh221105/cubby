package scaffold

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
)

// Limits on what Detect looks at, so a huge or hostile folder can't make it
// slow. Folders are read breadth-first, so what's left out is the deepest.
const (
	maxDepth      = 6       // folders below the project's root
	maxEntries    = 20_000  // files and folders, in all
	maxDirEntries = 5_000   // files and folders in any one folder
	maxFileBytes  = 1 << 17 // read from any one file
	maxReadBytes  = 1 << 24 // read in all
	// sourceReserve is kept from source files for the small files that say
	// what the project is (requirements.txt, package.json, pyproject.toml),
	// which are read after them: a project with megabytes of generated code
	// still gets its framework found.
	sourceReserve = 2 << 20
)

// skipDirs hold dependencies, build output, or caches, never the app's source.
// They are noted as existing but not looked into.
var skipDirs = map[string]bool{
	"node_modules": true, "bower_components": true, "__pycache__": true, "site-packages": true,
	"venv": true, "env": true, "virtualenv": true,
	"dist": true, "build": true, "out": true, "target": true, "vendor": true,
}

// project is a bounded, read-only look at a folder. Symbolic links are left
// out entirely, and nothing in the folder is ever run.
type project struct {
	root  *os.Root
	files []string // regular files, shallowest first
	set   map[string]bool
	dirs  map[string]bool
	top   []string // names at the root, in order
	left  int64    // bytes that may still be read
	cache map[string][]byte
	rules Rules
	py    []pyFile // parsed once
}

// openProject scans dir. A folder that can't be read looks empty.
func openProject(dir string, rules Rules) *project {
	p := &project{set: make(map[string]bool), dirs: map[string]bool{".": true}, left: maxReadBytes,
		cache: make(map[string][]byte), rules: rules}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return p
	}
	p.root = root
	p.scan(maxEntries)
	return p
}

func (p *project) close() {
	if p.root != nil {
		_ = p.root.Close() // only read from
	}
}

// scan lists at most left entries.
func (p *project) scan(left int) {
	type folder struct {
		name  string
		depth int
	}
	for queue := []folder{{".", 0}}; len(queue) > 0 && left > 0; queue = queue[1:] {
		here := queue[0]
		entries := p.readDir(here.name, min(left, maxDirEntries))
		left -= len(entries)
		for _, e := range entries {
			rel := path.Join(here.name, e.Name())
			if here.name == "." {
				p.top = append(p.top, e.Name())
			}
			switch {
			case e.Type().IsRegular():
				p.files = append(p.files, rel)
				p.set[rel] = true
			case e.IsDir():
				p.dirs[rel] = true
				if here.depth < maxDepth && !strings.HasPrefix(e.Name(), ".") && !skipDirs[strings.ToLower(e.Name())] {
					queue = append(queue, folder{rel, here.depth + 1})
				}
			}
		}
	}
}

// readDir lists up to n entries of a folder, sorted by name.
func (p *project) readDir(rel string, n int) []fs.DirEntry {
	f, err := p.root.Open(rel)
	if err != nil {
		return nil
	}
	defer f.Close() //nolint:errcheck // read-only
	var out []fs.DirEntry
	for len(out) < n {
		batch, err := f.ReadDir(min(256, n-len(out)))
		out = append(out, batch...)
		if err != nil {
			break // the end, or unreadable: use what there is
		}
	}
	slices.SortFunc(out, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return out
}

// exists reports whether rel is a regular file or a folder in the project.
func (p *project) exists(rel string) bool {
	rel = path.Clean(rel)
	return p.set[rel] || p.dirs[rel]
}

// read returns the start of a file, or nothing if it's missing, isn't a
// regular file, or the budget is spent.
func (p *project) read(rel string) []byte {
	return p.readWithin(rel, 0)
}

// readSource is read for source code, which leaves sourceReserve of the
// budget for the files that describe the project.
func (p *project) readSource(rel string) []byte {
	return p.readWithin(rel, sourceReserve)
}

func (p *project) readWithin(rel string, keep int64) []byte {
	rel = path.Clean(rel)
	if data, ok := p.cache[rel]; ok {
		return data
	}
	if !p.set[rel] || p.left <= keep {
		return nil
	}
	data := p.readFile(rel)
	p.left -= int64(len(data))
	p.cache[rel] = data
	return data
}

func (p *project) readFile(rel string) []byte {
	// The file may have been swapped since the scan: os.Root keeps links from
	// leaving the folder, and anything but a regular file is refused unopened.
	info, err := p.root.Lstat(rel)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	f, err := p.root.Open(rel)
	if err != nil {
		return nil
	}
	defer f.Close() //nolint:errcheck // read-only
	data, err := io.ReadAll(io.LimitReader(f, min(maxFileBytes, p.left)))
	if err != nil && !errors.Is(err, io.EOF) {
		return nil
	}
	return data
}
