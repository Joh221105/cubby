package snapshot

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCopySkipsExcludedPaths(t *testing.T) {
	src := tree(t, map[string]string{
		"cubby.toml":                  "schema = 1",
		"site/index.html":             "<h1>hi</h1>",
		"site/dist/bundle.js":         "built",
		"dist/out.js":                 "built",
		"assets/raw/big.psd":          "raw",
		"assets/raw.txt":              "kept: only assets/raw is excluded",
		".git/HEAD":                   "ref",
		"node_modules/react/index.js": "dep",
		"app/node_modules/x/index.js": "dep",
		"notes.log":                   "log",
		"src/.DS_Store":               "clutter",
	})
	dst := filepath.Join(t.TempDir(), "copy")
	if _, err := Copy(src, dst, append(DefaultExclude, "dist", "assets/raw", "*.log")); err != nil {
		t.Fatal(err)
	}
	want := []string{"assets/raw.txt", "cubby.toml", "site/index.html"}
	if got := files(t, dst); !slices.Equal(got, want) {
		t.Errorf("copied %v, want %v", got, want)
	}
}

func TestCopyHashDependsOnContentOnly(t *testing.T) {
	content := map[string]string{"cubby.toml": "schema = 1", "site/index.html": "<h1>hi</h1>"}
	hashOf := func(src string) string {
		t.Helper()
		snap, err := Copy(src, filepath.Join(t.TempDir(), "copy"), DefaultExclude)
		if err != nil {
			t.Fatal(err)
		}
		return snap.Hash
	}

	a := tree(t, content)
	b := tree(t, content)
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(b, "cubby.toml"), old, old); err != nil {
		t.Fatal(err)
	}
	if hashOf(a) != hashOf(b) {
		t.Error("identical folders with different timestamps hashed differently")
	}

	changed := tree(t, map[string]string{"cubby.toml": "schema = 1", "site/index.html": "<h1>hello</h1>"})
	if hashOf(a) == hashOf(changed) {
		t.Error("a changed file didn't change the hash")
	}

	renamed := tree(t, map[string]string{"cubby.toml": "schema = 1", "site/home.html": "<h1>hi</h1>"})
	if hashOf(a) == hashOf(renamed) {
		t.Error("a renamed file didn't change the hash")
	}

	withJunk := tree(t, map[string]string{"cubby.toml": "schema = 1", "site/index.html": "<h1>hi</h1>", ".git/HEAD": "x"})
	if hashOf(a) != hashOf(withJunk) {
		t.Error("an excluded file changed the hash")
	}
}

func TestCopyKeepsExecutableBits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no executable bit")
	}
	src := tree(t, map[string]string{"game": "#!/bin/sh"})
	if err := os.Chmod(filepath.Join(src, "game"), 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "copy")
	execHash, err := Copy(src, dst, nil)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(dst, "game")); err != nil || info.Mode().Perm()&0o111 == 0 {
		t.Errorf("copied file mode = %v, %v; want it executable", info.Mode(), err)
	}

	plain := tree(t, map[string]string{"game": "#!/bin/sh"})
	plainHash, err := Copy(plain, filepath.Join(t.TempDir(), "copy"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if execHash.Hash == plainHash.Hash {
		t.Error("the executable bit didn't change the hash")
	}
}

func TestCopySymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks on Windows needs extra privileges")
	}
	// macOS .app bundles use relative links inside themselves.
	src := tree(t, map[string]string{"Game.app/Contents/Versions/A/lib": "code"})
	link(t, "A", filepath.Join(src, "Game.app/Contents/Versions/Current"))
	dst := filepath.Join(t.TempDir(), "copy")
	if _, err := Copy(src, dst, nil); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(filepath.Join(dst, "Game.app/Contents/Versions/Current")); err != nil || target != "A" {
		t.Errorf("copied link = %q, %v; want it to point at A", target, err)
	}

	for name, target := range map[string]string{"absolute": "/etc/hosts", "escaping": "../../outside"} {
		src := tree(t, map[string]string{"cubby.toml": ""})
		link(t, target, filepath.Join(src, "sub", "link"))
		_, err := Copy(src, filepath.Join(t.TempDir(), "copy"), nil)
		if err == nil || !strings.Contains(err.Error(), "outside the app folder") {
			t.Errorf("%s link: error = %v, want one about leaving the app folder", name, err)
		}
	}
}

func TestCopyRefusesAnExistingDestination(t *testing.T) {
	if _, err := Copy(tree(t, nil), t.TempDir(), nil); err == nil {
		t.Error("Copy into an existing folder succeeded")
	}
}

// tree creates a folder holding files (slash-separated paths to contents).
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func link(t *testing.T, target, at string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, at); err != nil {
		t.Fatal(err)
	}
}

// files lists the regular files under root, slash-separated and sorted.
func files(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, p)
		out = append(out, filepath.ToSlash(rel))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCopyListsWhatItCopied(t *testing.T) {
	src := tree(t, map[string]string{"cubby.toml": "schema = 1", "site/index.html": "<h1>hi</h1>", ".git/HEAD": "x"})
	dst := filepath.Join(t.TempDir(), "copy")
	snap, err := Copy(src, dst, DefaultExclude)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Files) != 2 || snap.Files[0].Path != "cubby.toml" || snap.Files[1].Path != "site/index.html" ||
		snap.Files[1].SHA256 == "" || snap.Hash != Digest(snap.Files) {
		t.Fatalf("snapshot = %+v", snap)
	}

	// The record survives in the copy, and setup output added later isn't in it.
	if err := WriteIndex(dst, snap); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dst, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	back, err := ReadIndex(dst)
	if err != nil || back.Hash != snap.Hash || len(back.Files) != 2 {
		t.Errorf("ReadIndex() = %+v, %v", back, err)
	}
	if _, err := ReadIndex(t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadIndex() without a record = %v, want fs.ErrNotExist", err)
	}

	// Copying the copy ignores the record, so the hash is unchanged.
	again, err := Copy(dst, filepath.Join(t.TempDir(), "again"), append(DefaultExclude, "dist"))
	if err != nil || again.Hash != snap.Hash {
		t.Errorf("copying the copy = %v, %v; want the same hash", again.Hash, err)
	}
}

func TestCopyRefusesLinksThatLeaveThroughOtherLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks on Windows needs extra privileges")
	}
	// a/b/up is the app folder itself, so "a/b/up/../.." climbs above it even
	// though the path alone reads as "a".
	src := tree(t, map[string]string{"cubby.toml": ""})
	link(t, "../..", filepath.Join(src, "a", "b", "up"))
	link(t, "a/b/up/../..", filepath.Join(src, "out"))
	if _, err := Copy(src, filepath.Join(t.TempDir(), "copy"), nil); err == nil {
		t.Error("Copy() succeeded")
	}
}

func TestInsideRoot(t *testing.T) {
	for _, tt := range []struct {
		rel, target string
		want        bool
	}{
		{"Versions/Current", "A", true},
		{"bin/npm", "../lib/npm.js", true},
		{"bin/npm", "./npm.js", true},
		{"a/b/up", "../..", true},
		{"link", ".", true},
		{"link", "missing/file", true},
		{"link", "a//b/", true},
		{"link", "..", false},
		{"bin/npm", "../../lib", false},
		{"bin/npm", "./../../lib", false},
		{"link", "/etc/hosts", false},
		{"link", "", false},
		// Where these lead depends on whether the first name is itself a link.
		{"link", "a/b/up/../..", false},
		{"link", "a/../b", false},
	} {
		if got := InsideRoot(tt.rel, tt.target); got != tt.want {
			t.Errorf("InsideRoot(%q, %q) = %v, want %v", tt.rel, tt.target, got, tt.want)
		}
	}
}
