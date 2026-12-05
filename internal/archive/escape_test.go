package archive

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/archive/archivetest"
)

func TestExtractRefusesChainedLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra privileges on Windows")
	}
	for name, entries := range map[string][]tarEntry{
		// On disk a/b is b, so its ".." is the folder above.
		"a file through links": {{name: "a", link: "."}, {name: "a/b", link: ".."}, {name: "a/b/evil", body: "x"}},
		"links in links":       {{name: "a", link: "."}, {name: "a/b", link: ".."}},
		"a file through one link": {{name: "dir/keep", body: "x"}, {name: "a", link: "dir"},
			{name: "a/evil", body: "x"}},
		"a file before its link":   {{name: "a/evil", body: "x"}, {name: "a", link: "dir"}},
		"another case of its link": {{name: "A", link: "."}, {name: "a/B", link: ".."}, {name: "a/b/evil", body: "x"}},
		// a/b/up is the root, so going up from there leaves it.
		"a link through a link":          {{name: "a/b/up", link: "../.."}, {name: "out", link: "a/b/up/../.."}},
		"a dangling link through a link": {{name: "a/b/up", link: "../.."}, {name: "out", link: "a/b/up/../missing"}},
		"an empty link":                  {{name: "out", linkTo: true}},
		"an endless link":                {{name: "out", link: strings.Repeat("a/", 5000) + "a"}},
	} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			dst := filepath.Join(parent, "out")
			if err := ExtractTarGz(bytes.NewReader(tarGz(t, entries)), dst); err == nil {
				t.Error("extracting succeeded")
			}
			assertContained(t, parent)
		})
	}
}

func TestExtractKeepsLinksLikeNodes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra privileges on Windows")
	}
	dst := filepath.Join(t.TempDir(), "out")
	data := tarGz(t, []tarEntry{
		{name: "node-v24/bin/", dir: true},
		{name: "node-v24/bin/npm", link: "../lib/node_modules/npm/bin/npm-cli.js"}, // before its target
		{name: "node-v24/bin/here", link: "./npm"},
		{name: "node-v24/lib/node_modules/npm/bin/npm-cli.js", body: "cli", mode: 0o755},
		{name: "node-v24/lib/missing", link: "../nothing"},
	})
	if err := ExtractTarGz(bytes.NewReader(data), dst); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"npm", "here"} {
		if got, err := os.ReadFile(filepath.Join(dst, "node-v24", "bin", name)); err != nil || string(got) != "cli" {
			t.Errorf("bin/%s = %q, %v", name, got, err)
		}
	}
	if info, err := os.Stat(filepath.Join(dst, "node-v24", "bin", "npm")); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("npm isn't executable: %v, %v", info, err)
	}
}

// assertContained fails if anything but the folder "out" is in parent, or if
// a link in it leads out of it.
func assertContained(t *testing.T, parent string) {
	t.Helper()
	escapes, err := archivetest.Escapes(parent, "out")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range escapes {
		t.Error(e)
	}
}

func TestExtractExplainsClashingNames(t *testing.T) {
	clashes := [][]tarEntry{
		{{name: "a", body: "x"}, {name: "a", body: "y"}},
		{{name: "a", body: "x"}, {name: "a/b", body: "y"}},
		{{name: "a/b", body: "x"}, {name: "a", body: "y"}},
	}
	if runtime.GOOS != "windows" {
		clashes = append(clashes, []tarEntry{{name: "a", body: "x"}, {name: "a", link: "b"}})
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		clashes = append(clashes, []tarEntry{{name: "Read.me", body: "x"}, {name: "read.me", body: "y"}})
	}
	for _, entries := range clashes {
		err := ExtractTarGz(bytes.NewReader(tarGz(t, entries)), filepath.Join(t.TempDir(), "out"))
		if err == nil || !strings.Contains(err.Error(), "more than once") {
			t.Errorf("%+v: error = %v", entries, err)
		}
	}
}

// Run the fuzz targets with -fuzzminimizetime 20x: minimizing is slow when
// each run writes files, and would use up the whole -fuzztime.

func FuzzExtractTarGz(f *testing.F) {
	for _, entries := range [][]tarEntry{
		{{name: "repo/cubby.toml", body: "schema = 1"}, {name: "repo/run", body: "x", mode: 0o755}},
		{{name: "node/bin/npm", link: "../lib/npm.js"}, {name: "node/lib/npm.js", body: "x"}},
		{{name: "../evil", body: "x"}},
		{{name: "a", link: "."}, {name: "a/b", link: ".."}, {name: "a/b/evil", body: "x"}},
		{{name: "A", link: "."}, {name: "a/b", link: ".."}, {name: "a/b/evil", body: "x"}},
		{{name: "a/b/up", link: "../.."}, {name: "out", link: "a/b/up/../.."}},
		{{name: "a/b/up", link: "../.."}, {name: "out", link: "a/b/up/../missing"}},
	} {
		// Fuzzing the tar rather than the gzip around it lets mutations
		// reach the entries.
		f.Add(tarOf(f, entries))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		parent := t.TempDir()
		_ = ExtractTarGz(bytes.NewReader(gzipped(t, data)), filepath.Join(parent, "out"))
		assertContained(t, parent)
	})
}

func FuzzExtractZip(f *testing.F) {
	for _, names := range [][]string{{"uv/uv.exe"}, {"../evil"}, {"a/", "a/b"}, {`..\evil`}, {"/etc/evil"}, {"a", "a/b"}, {"a", "A/b"}} {
		f.Add(zipOf(f, names))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		file := filepath.Join(t.TempDir(), "x.zip")
		if err := os.WriteFile(file, data, 0o644); err != nil {
			t.Fatal(err)
		}
		parent := t.TempDir()
		_ = Extract(file, "x.zip", filepath.Join(parent, "out"))
		assertContained(t, parent)
	})
}

func zipOf(t testing.TB, names []string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "/") {
			continue
		}
		if _, err := w.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A zip entry marked as a symlink is written as a plain file holding its
// target, so it can't lead anywhere.
func TestExtractZipNeverMakesLinks(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{"a", "a/evil"} {
		h := &zip.FileHeader{Name: name}
		if name == "a" {
			h.SetMode(fs.ModeSymlink | 0o777)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("..")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "x.zip")
	if err := os.WriteFile(file, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	if err := Extract(file, "x.zip", filepath.Join(parent, "out")); err == nil {
		t.Error("extracting succeeded")
	}
	assertContained(t, parent)
}
