package bundle

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/snapshot"
)

func TestReadRefusesChainedLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra privileges on Windows")
	}
	for name, files := range chained {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			file := filepath.Join(t.TempDir(), "app.cubby")
			write(t, file, string(bundleOf(t, files)))
			if _, err := Read(file, filepath.Join(parent, "app")); err == nil {
				t.Error("Read() succeeded")
			}
			assertContained(t, parent)
		})
	}
}

// chained are file lists whose links are inside the app one by one, but
// lead out of it together.
var chained = map[string][]snapshot.File{
	// On disk a/b is b, so its ".." is the folder above the app.
	"a file through links":     {symlink("a", "."), symlink("a/b", ".."), file("a/b/evil")},
	"links in links":           {symlink("a", "."), symlink("a/b", "..")},
	"a file through one link":  {file("dir/keep"), symlink("a", "dir"), file("a/evil")},
	"a file before its link":   {file("a/evil"), symlink("a", "dir")},
	"another case of its link": {symlink("A", "."), symlink("a/B", ".."), file("a/b/evil")},
	// a/b/up is the app folder, so going up from there leaves it.
	"a link through a link": {symlink("a/b/up", "../.."), symlink("out", "a/b/up/../..")},
}

func TestReadRefusesCubbysOwnFolder(t *testing.T) {
	for _, path := range []string{".cubby/files.json", ".Cubby/files.json", ".cubby", "."} {
		name := filepath.Join(t.TempDir(), "app.cubby")
		write(t, name, string(bundleOf(t, []snapshot.File{file("cubby.toml"), file(path)})))
		if _, err := Read(name, filepath.Join(t.TempDir(), "app")); !errors.Is(err, ErrNotABundle) {
			t.Errorf("Read() of a bundle holding %s = %v, want ErrNotABundle", path, err)
		}
	}
}

// Run the fuzz targets with -fuzzminimizetime 20x: minimizing is slow when
// each run writes files, and would use up the whole -fuzztime.

func FuzzRead(f *testing.F) {
	f.Add(bundleOf(f, []snapshot.File{file("cubby.toml"), file("site/index.html"), symlink("site/home", "index.html")}))
	f.Add(bundleOf(f, []snapshot.File{file("../evil")}))
	for _, files := range chained {
		f.Add(bundleOf(f, files))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		file := filepath.Join(t.TempDir(), "app.cubby")
		write(t, file, string(data))
		parent := t.TempDir()
		_, _ = Read(file, filepath.Join(parent, "app"))
		assertContained(t, parent)
	})
}

// FuzzReadFiles fuzzes the file list, which random bytes rarely get right:
// each line of list is a path, or "path -> target" for a link.
func FuzzReadFiles(f *testing.F) {
	f.Add("cubby.toml\nsite/index.html\nsite/home -> index.html")
	f.Add("../evil")
	for _, files := range chained {
		var lines []string
		for _, e := range files {
			if e.Kind == snapshot.KindLink {
				lines = append(lines, e.Path+" -> "+e.Target)
			} else {
				lines = append(lines, e.Path)
			}
		}
		f.Add(strings.Join(lines, "\n"))
	}
	f.Fuzz(func(t *testing.T, list string) {
		var files []snapshot.File
		for line := range strings.Lines(list) {
			path, target, isLink := strings.Cut(strings.TrimSuffix(line, "\n"), " -> ")
			if isLink {
				files = append(files, symlink(path, target))
			} else {
				files = append(files, file(path))
			}
		}
		name := filepath.Join(t.TempDir(), "app.cubby")
		write(t, name, string(bundleOf(t, files)))
		parent := t.TempDir()
		_, _ = Read(name, filepath.Join(parent, "app"))
		assertContained(t, parent)
	})
}

const body = "x"

func file(path string) snapshot.File {
	sum := sha256.Sum256([]byte(body))
	return snapshot.File{Path: path, Kind: snapshot.KindFile, SHA256: hex.EncodeToString(sum[:])}
}

func symlink(path, target string) snapshot.File {
	return snapshot.File{Path: path, Kind: snapshot.KindLink, Target: target}
}

// bundleOf builds a bundle whose header matches its files, which all hold body.
func bundleOf(t testing.TB, files []snapshot.File) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	header, err := json.Marshal(Header{Format: Format, AppID: "dev.john.evil", Hash: snapshot.Digest(files), Files: files})
	if err != nil {
		t.Fatal(err)
	}
	add := func(name string, data []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Skip(err) // a name a zip can't hold
		}
		if _, err := w.Write(data); err != nil {
			t.Skip(err)
		}
	}
	add(headerName, header)
	for _, f := range files {
		if f.Kind != snapshot.KindLink {
			add(filesDir+f.Path, []byte(body))
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// assertContained fails if parent holds anything but the app folder, or if a
// link in the app leads out of it.
func assertContained(t *testing.T, parent string) {
	t.Helper()
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "app" {
			t.Errorf("%s was created outside the app folder", e.Name())
		}
	}
	root, err := filepath.EvalSymlinks(filepath.Join(parent, "app"))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink == 0 {
			return err
		}
		if end, err := filepath.EvalSymlinks(p); err == nil && end != root && !strings.HasPrefix(end, root+string(filepath.Separator)) {
			t.Errorf("%s leads to %s, outside the app folder", p, end)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
