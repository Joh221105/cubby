package bundle

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/snapshot"
)

func TestRoundTrip(t *testing.T) {
	dir, h := installed(t, map[string]string{"cubby.toml": "schema = 1", "site/index.html": "<h1>hi</h1>"})
	// Setup output next to the files isn't in the bundle.
	write(t, filepath.Join(dir, "node_modules", "big.js"), "junk")

	file := writeBundle(t, dir, h)
	dst := filepath.Join(t.TempDir(), "app")
	got, err := Read(file, dst)
	if err != nil {
		t.Fatal(err)
	}
	if got.AppID != "dev.john.textbook" || got.Hash != h.Hash || len(got.Files) != 2 {
		t.Errorf("header = %+v", got)
	}
	if data, _ := os.ReadFile(filepath.Join(dst, "site", "index.html")); string(data) != "<h1>hi</h1>" {
		t.Errorf("index.html = %q", data)
	}
	if _, err := os.Stat(filepath.Join(dst, "node_modules")); !errors.Is(err, os.ErrNotExist) {
		t.Error("setup output was bundled")
	}

	// Copying what was unpacked gives the sharer's content hash.
	again, err := snapshot.Copy(dst, filepath.Join(t.TempDir(), "copy"), snapshot.DefaultExclude)
	if err != nil || again.Hash != h.Hash {
		t.Errorf("unpacked hash = %s, %v; want %s", again.Hash, err, h.Hash)
	}
}

// A bundle keeps its executables, and so its hash, through any OS: Windows
// doesn't record them in the files themselves.
func TestRoundTripKeepsExecutables(t *testing.T) {
	dir, h := installed(t, map[string]string{"cubby.toml": "schema = 1", "run.sh": "#!/bin/sh"})
	h.Files[1].Kind = snapshot.KindExec // as macOS would have it
	h.Hash = snapshot.Digest(h.Files)
	for range 2 { // what is unpacked and installed exports the same again
		unpacked := filepath.Join(t.TempDir(), "app")
		if _, err := Read(writeBundle(t, dir, h), unpacked); err != nil {
			t.Fatal(err)
		}
		dir = filepath.Join(t.TempDir(), "installed")
		snap, err := snapshot.Copy(unpacked, dir, snapshot.DefaultExclude)
		if err != nil || snap.Hash != h.Hash {
			t.Fatalf("installed hash = %s, %v; want %s", snap.Hash, err, h.Hash)
		}
		h.Files = snap.Files
	}
}

func TestReadRefusesTamperedBundles(t *testing.T) {
	_, h := installed(t, map[string]string{"cubby.toml": "schema = 1", "site/index.html": "<h1>hi</h1>"})
	header := func(h Header) []byte {
		h.Format = Format
		data, _ := json.Marshal(h)
		return data
	}
	good := map[string][]byte{"cubby.json": header(h), "files/cubby.toml": []byte("schema = 1"),
		"files/site/index.html": []byte("<h1>hi</h1>")}
	with := func(changes map[string][]byte) map[string][]byte {
		out := map[string][]byte{}
		for k, v := range good {
			out[k] = v
		}
		for k, v := range changes {
			if v == nil {
				delete(out, k)
			} else {
				out[k] = v
			}
		}
		return out
	}
	escaped := h
	escaped.Files = append([]snapshot.File{{Path: "../evil", Kind: snapshot.KindFile, SHA256: h.Files[0].SHA256}}, h.Files...)
	escaped.Hash = snapshot.Digest(escaped.Files)
	link := h
	link.Files = append(append([]snapshot.File{}, h.Files...), snapshot.File{Path: "site/out", Kind: snapshot.KindLink, Target: "../../etc"})
	link.Hash = snapshot.Digest(link.Files)
	lied := h
	lied.Hash = strings.Repeat("0", 64)

	for name, entries := range map[string]map[string][]byte{
		"a changed file":  with(map[string][]byte{"files/site/index.html": []byte("<script>evil()</script>")}),
		"an extra file":   with(map[string][]byte{"files/run.sh": []byte("rm -rf ~")}),
		"a missing file":  with(map[string][]byte{"files/cubby.toml": nil}),
		"a stray entry":   with(map[string][]byte{"README": []byte("hi")}),
		"no header":       with(map[string][]byte{"cubby.json": nil}),
		"a path escape":   with(map[string][]byte{"cubby.json": header(escaped), "files/../evil": []byte("schema = 1")}),
		"a link outside":  with(map[string][]byte{"cubby.json": header(link)}),
		"a wrong hash":    with(map[string][]byte{"cubby.json": header(lied)}),
		"a future format": with(map[string][]byte{"cubby.json": []byte(`{"format": 2}`)}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Read(zipOf(t, entries), filepath.Join(t.TempDir(), "app")); err == nil {
				t.Error("Read() succeeded")
			}
		})
	}

	if _, err := Read(zipOf(t, good), filepath.Join(t.TempDir(), "app")); err != nil {
		t.Errorf("the untampered bundle failed: %v", err)
	}
	notZip := filepath.Join(t.TempDir(), "x.cubby")
	write(t, notZip, "hello")
	if _, err := Read(notZip, filepath.Join(t.TempDir(), "app")); !errors.Is(err, ErrNotABundle) {
		t.Errorf("Read(not a zip) = %v, want ErrNotABundle", err)
	}
}

// installed copies files the way an import does and returns the copy and its header.
func installed(t *testing.T, files map[string]string) (string, Header) {
	t.Helper()
	src := t.TempDir()
	for name, content := range files {
		write(t, filepath.Join(src, filepath.FromSlash(name)), content)
	}
	dir := filepath.Join(t.TempDir(), "installed")
	snap, err := snapshot.Copy(src, dir, snapshot.DefaultExclude)
	if err != nil {
		t.Fatal(err)
	}
	return dir, Header{AppID: "dev.john.textbook", Name: "Interactive Textbook", Version: "1.0.0", Hash: snap.Hash, Files: snap.Files}
}

func writeBundle(t *testing.T, dir string, h Header) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(&buf, dir, h); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "textbook-1.0.0.cubby")
	write(t, file, buf.String())
	return file
}

func zipOf(t *testing.T, entries map[string][]byte) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "app.cubby")
	write(t, file, buf.String())
	return file
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
