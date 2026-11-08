package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWithinRefusesNamesLeavingTheFolder(t *testing.T) {
	for _, name := range []string{"../evil", "a/../../evil", "/etc/evil", `..\evil`} {
		if _, err := within(t.TempDir(), name); err == nil {
			t.Errorf("within(%q) succeeded", name)
		}
	}
	if got, err := within("/dst", "node-v24/bin/node"); err != nil || got != filepath.Join("/dst", "node-v24", "bin", "node") {
		t.Errorf("within(node-v24/bin/node) = %q, %v", got, err)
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
}

func tarGz(t *testing.T, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		if e.link != "" {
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
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
