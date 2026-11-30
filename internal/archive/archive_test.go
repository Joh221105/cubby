package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/snapshot"
)

func TestCleanRefusesNamesLeavingTheFolder(t *testing.T) {
	for _, name := range []string{"../evil", "a/../../evil", "/etc/evil", `..\evil`, strings.Repeat("a/", 1000)} {
		if _, err := clean(name); err == nil {
			t.Errorf("clean(%q) succeeded", name)
		}
	}
	for name, want := range map[string]string{"node-v24/bin/node": "node-v24/bin/node", "./": ".", `a\b`: "a/b"} {
		if got, err := clean(name); err != nil || got != want {
			t.Errorf("clean(%q) = %q, %v", name, got, err)
		}
	}
}

func TestExtractEnforcesLimits(t *testing.T) {
	data := tarGz(t, []tarEntry{{name: "a/b/one", body: "12345"}, {name: "a/b/two", body: "12345"}}) // 2 folders, 2 files
	file := filepath.Join(t.TempDir(), "x.zip")
	if err := os.WriteFile(file, zipOf(t, []string{"a/b/one", "a/b/two"}), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, limits := range map[string]Limits{
		"fits":     {MaxBytes: 10, MaxEntries: 4},
		"too big":  {MaxBytes: 1, MaxEntries: 4},
		"too many": {MaxBytes: 10, MaxEntries: 3},
	} {
		tarErr := extractTarGz(bytes.NewReader(data), filepath.Join(t.TempDir(), "out"), limits)
		zipErr := extractZip(file, filepath.Join(t.TempDir(), "out"), limits)
		if name == "fits" {
			if tarErr != nil || zipErr != nil {
				t.Errorf("%s: %v, %v", name, tarErr, zipErr)
			}
			continue
		}
		for _, err := range []error{tarErr, zipErr} {
			if err == nil || !strings.Contains(err.Error(), "more than") {
				t.Errorf("%s: error = %v", name, err)
			}
		}
	}

	// Entries that aren't unpacked still count: they cost time to read.
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "x", Typeflag: 'Z', Size: 600}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(make([]byte, 600)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	err := extractTarGz(bytes.NewReader(gzipped(t, buf.Bytes())), filepath.Join(t.TempDir(), "out"), Limits{MaxBytes: 500, MaxEntries: 4})
	if err == nil {
		t.Error("a skipped entry over the limit was accepted")
	}
}

func TestExtractTarGz(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "out")
	data := tarGz(t, []tarEntry{{name: "repo-abc123/cubby.toml", body: "schema = 1"}, {name: "repo-abc123/site/index.html", body: "hi"}})
	if err := ExtractTarGz(bytes.NewReader(data), dst); err != nil {
		t.Fatal(err)
	}
	top, err := OnlyChild(dst)
	if err != nil || filepath.Base(top) != "repo-abc123" {
		t.Fatalf("OnlyChild() = %q, %v", top, err)
	}
	if got, err := os.ReadFile(filepath.Join(top, "site", "index.html")); err != nil || string(got) != "hi" {
		t.Errorf("site/index.html = %q, %v", got, err)
	}
}

func TestExtractRecordsExecutablesOnWindows(t *testing.T) {
	defer func(old bool) { hasExecBits = old }(hasExecBits)
	hasExecBits = false

	entries := []tarEntry{{name: "repo-abc123/cubby.toml", body: "schema = 1"},
		{name: "repo-abc123/bin/run", body: "#!/bin/sh", mode: 0o755}}
	dst := filepath.Join(t.TempDir(), "out")
	if err := ExtractTarGz(bytes.NewReader(tarGz(t, entries)), dst); err != nil {
		t.Fatal(err)
	}
	s, err := snapshot.ReadIndex(filepath.Join(dst, "repo-abc123"))
	if err != nil || len(s.Files) != 1 || s.Files[0].Path != "bin/run" || s.Files[0].Kind != snapshot.KindExec {
		t.Errorf("recorded %+v, %v; want bin/run", s, err)
	}

	// The archive's own record is never the one Copy reads.
	for _, own := range []string{".cubby", ".cubby/files.json", ".Cubby/files.json", ".cubby./files.json"} {
		entries := []tarEntry{{name: "repo-abc123/" + own, body: "its own"}, {name: "repo-abc123/readme", body: "hi"}}
		dst := filepath.Join(t.TempDir(), "out")
		if err := ExtractTarGz(bytes.NewReader(tarGz(t, entries)), dst); err != nil {
			t.Errorf("an archive holding %s: %v", own, err)
		}
		if _, err := snapshot.ReadIndex(filepath.Join(dst, "repo-abc123")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("an archive holding %s: ReadIndex() = %v, want no record", own, err)
		}
	}

	// The record goes where OnlyChild says the app is, links included.
	if runtime.GOOS != "windows" {
		dst := filepath.Join(t.TempDir(), "out")
		if err := ExtractTarGz(bytes.NewReader(tarGz(t, append(entries, tarEntry{name: "link", link: "repo-abc123"}))), dst); err != nil {
			t.Fatal(err)
		}
		top, err := OnlyChild(dst)
		if err != nil {
			t.Fatal(err)
		}
		if s, err := snapshot.ReadIndex(top); err != nil || len(s.Files) != 1 || s.Files[0].Path != "repo-abc123/bin/run" {
			t.Errorf("recorded %+v, %v; want repo-abc123/bin/run", s, err)
		}
	}
}

func TestExtractRefusesEscapingEntries(t *testing.T) {
	for name, entries := range map[string][]tarEntry{
		"a path":           {{name: "../escaped", body: "x"}},
		"an absolute link": {{name: "link", link: "/etc/passwd"}},
		"a climbing link":  {{name: "dir/link", link: "../../outside"}},
	} {
		if name != "a path" && runtime.GOOS == "windows" {
			continue // symlinks need extra privileges on Windows
		}
		if err := ExtractTarGz(bytes.NewReader(tarGz(t, entries)), filepath.Join(t.TempDir(), "out")); err == nil {
			t.Errorf("%s: extracting succeeded", name)
		}
	}
}

func TestExtractZip(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("uv-x86_64/uv.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("binary")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "uv.zip")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "out")
	if err := Extract(path, "uv.zip", dst); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dst, "uv-x86_64", "uv.exe")); err != nil || string(got) != "binary" {
		t.Errorf("uv.exe = %q, %v", got, err)
	}
	if err := Extract(path, "uv.rar", filepath.Join(t.TempDir(), "x")); err == nil {
		t.Error("Extract accepted an unknown format")
	}
}

type tarEntry struct {
	name, body, link string
	mode             int64 // 0o644 if zero
	dir, linkTo      bool  // linkTo makes a link even if link is empty
}

func tarGz(t testing.TB, entries []tarEntry) []byte {
	t.Helper()
	return gzipped(t, tarOf(t, entries))
}

func tarOf(t testing.TB, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		if e.mode != 0 {
			hdr.Mode = e.mode
		}
		if e.dir {
			hdr.Typeflag = tar.TypeDir
		}
		if e.link != "" || e.linkTo {
			hdr = &tar.Header{Name: e.name, Linkname: e.link, Typeflag: tar.TypeSymlink}
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gzipped(t testing.TB, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
