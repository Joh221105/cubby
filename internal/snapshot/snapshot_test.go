package snapshot

import (
	"errors"
	"fmt"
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
func tree(t testing.TB, files map[string]string) string {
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

func TestCopyTakesExecutablesFromTheRecordOnWindows(t *testing.T) {
	defer func(old bool) { hasExecBits = old }(hasExecBits)
	hasExecBits = false

	src := tree(t, map[string]string{"run": "#!/bin/sh", "edited": "new", "readme": "hi"})
	plain, err := Copy(src, filepath.Join(t.TempDir(), "copy"), DefaultExclude)
	if err != nil {
		t.Fatal(err)
	}
	recorded := Snapshot{Files: slices.Clone(plain.Files)}
	for i, f := range recorded.Files {
		if f.Path != "readme" {
			recorded.Files[i].Kind = KindExec
		}
	}
	recorded.Hash = Digest(recorded.Files)
	if err := WriteIndex(src, recorded); err != nil {
		t.Fatal(err)
	}

	got, err := Copy(src, filepath.Join(t.TempDir(), "copy"), DefaultExclude)
	if err != nil || got.Hash != recorded.Hash {
		t.Errorf("Copy() = %+v, %v; want the recorded kinds", got, err)
	}

	// A file that isn't the one recorded isn't taken to be executable.
	if err := os.WriteFile(filepath.Join(src, "edited"), []byte("newer"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = Copy(src, filepath.Join(t.TempDir(), "copy"), DefaultExclude)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Files {
		if want := f.Path == "run"; (f.Kind == KindExec) != want {
			t.Errorf("%s is %s", f.Path, f.Kind)
		}
	}

	// Where files have executable bits, only those count.
	hasExecBits = true
	if runtime.GOOS != "windows" {
		if got, err := Copy(tree(t, map[string]string{"run": "x"}), filepath.Join(t.TempDir(), "copy"), nil); err != nil || got.Files[0].Kind != KindFile {
			t.Errorf("Copy() = %+v, %v", got, err)
		}
		if err := os.WriteFile(filepath.Join(src, "edited"), []byte("new"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := Copy(src, filepath.Join(t.TempDir(), "copy"), DefaultExclude); err != nil || got.Hash != plain.Hash {
			t.Errorf("Copy() = %+v, %v; want the record ignored", got, err)
		}
	}
}

// Installed versions are named by their hash, so it can never change.
func TestDigestIsStable(t *testing.T) {
	got := Digest([]File{
		{Path: "cubby.toml", Kind: KindFile, SHA256: strings.Repeat("a", 64)},
		{Path: "run", Kind: KindExec, SHA256: strings.Repeat("b", 64)},
		{Path: "sub/link", Kind: KindLink, Target: "../run"},
	})
	if want := "885987a6651a77e65da8649fb16a67c6428c70a155a31583eaa28c00f6fd6e6f"; got != want {
		t.Errorf("Digest() = %s, want %s", got, want)
	}
}

func BenchmarkDigest(b *testing.B) {
	files := make([]File, 5000)
	for i := range files {
		files[i] = File{Path: fmt.Sprintf("src/dir%d/file%d.js", i%100, i), Kind: KindFile, SHA256: strings.Repeat("a", 64)}
	}
	for b.Loop() {
		Digest(files)
	}
}

func BenchmarkCopySmallFiles(b *testing.B) {
	files := map[string]string{}
	for i := range 1000 {
		files[fmt.Sprintf("src/dir%d/file%d.js", i%50, i)] = strings.Repeat("x", 2048)
	}
	benchmarkCopy(b, files)
}

func BenchmarkCopyLargeFile(b *testing.B) {
	benchmarkCopy(b, map[string]string{"game.bin": strings.Repeat("x", 64<<20)})
}

func benchmarkCopy(b *testing.B, files map[string]string) {
	src := tree(b, files)
	dst := filepath.Join(b.TempDir(), "copy")
	var size int64
	for _, content := range files {
		size += int64(len(content))
	}
	b.SetBytes(size)
	for b.Loop() {
		if _, err := Copy(src, dst, DefaultExclude); err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		if err := os.RemoveAll(dst); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
}

func TestCopyNeverCopiesCubbysOwnFolder(t *testing.T) {
	for _, name := range []string{".cubby", ".Cubby", ".CUBBY", ".cubby.", ".cubby ", ".Cubby. .", ".cub\u200cby"} {
		if runtime.GOOS == "windows" && strings.TrimRight(name, " .") != name {
			continue // Windows can't hold it
		}
		src := tree(t, map[string]string{"cubby.toml": "", name + "/files.json": "x", "site/cubby": "kept"})
		snap, err := Copy(src, filepath.Join(t.TempDir(), "copy"), nil)
		if err != nil || len(snap.Files) != 2 {
			t.Errorf("with a %q folder, Copy() = %+v, %v", name, snap.Files, err)
		}
	}
}

func TestWriteIndexDoesNotFollowLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks on Windows needs extra privileges")
	}
	snap := Snapshot{Hash: Digest(nil), Files: []File{}}
	outside := tree(t, map[string]string{"files.json": "safe"})
	for name, plant := range map[string]func(dir string){
		"a linked file":         func(dir string) { link(t, "../run.sh", filepath.Join(dir, ".cubby", "files.json")) },
		"a dangling link":       func(dir string) { link(t, "../new.sh", filepath.Join(dir, ".cubby", "files.json")) },
		"a linked folder":       func(dir string) { link(t, "sub", filepath.Join(dir, ".cubby")) },
		"a folder linked away":  func(dir string) { link(t, outside, filepath.Join(dir, ".cubby")) },
		"a file for the folder": func(dir string) { _ = os.WriteFile(filepath.Join(dir, ".cubby"), nil, 0o644) },
	} {
		dir := tree(t, map[string]string{"run.sh": "safe", "sub/files.json": "safe"})
		plant(dir)
		if err := WriteIndex(dir, snap); err == nil {
			if _, err := ReadIndex(dir); err != nil {
				t.Errorf("%s: ReadIndex() after WriteIndex() = %v", name, err)
			}
		} else if strings.HasSuffix(name, "link") {
			t.Errorf("%s: WriteIndex() = %v", name, err)
		}
		for _, f := range []string{filepath.Join(dir, "run.sh"), filepath.Join(dir, "sub", "files.json"), filepath.Join(outside, "files.json")} {
			if got, err := os.ReadFile(f); err != nil || string(got) != "safe" {
				t.Errorf("%s: %s = %q, %v", name, f, got, err)
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "new.sh")); err == nil {
			t.Errorf("%s: wrote through it", name)
		}
	}
}

// Cubby can quit at any point while it writes the record, so there's never a
// moment when part of one is in its place.
func TestWriteIndexIsAllOrNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a file being read can't be replaced on Windows")
	}
	dir := t.TempDir()
	var snap Snapshot
	for i := range 500 {
		snap.Files = append(snap.Files, File{Path: fmt.Sprintf("file%d", i), Kind: KindFile, SHA256: strings.Repeat("a", 64)})
	}
	snap.Hash = Digest(snap.Files)
	if err := WriteIndex(dir, snap); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		var err error
		for range 100 {
			err = errors.Join(err, WriteIndex(dir, snap))
		}
		done <- err
	}()
	for {
		if _, err := ReadIndex(dir); err != nil {
			t.Fatalf("ReadIndex() during WriteIndex() = %v (and %v)", err, <-done)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
			if entries, err := os.ReadDir(filepath.Join(dir, ".cubby")); err != nil || len(entries) != 1 {
				t.Errorf("left %v, %v; want only the record", entries, err)
			}
			return
		default:
		}
	}
}

// Nothing is left behind, or lost, when the record can't be replaced.
func TestWriteIndexThatFails(t *testing.T) {
	dir := tree(t, map[string]string{".cubby/files.json/in the way": ""})
	if err := WriteIndex(dir, Snapshot{Hash: Digest(nil), Files: []File{}}); err == nil {
		t.Error("WriteIndex() over a folder with files in it succeeded")
	}
	if got := files(t, filepath.Join(dir, ".cubby")); len(got) != 1 {
		t.Errorf(".cubby holds %v, want only what it did", got)
	}
}

// The index of an app that brings its own .Cubby can't overwrite its files.
func TestInstallingAnAppWithItsOwnCubbyFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks on Windows needs extra privileges")
	}
	src := tree(t, map[string]string{"run.sh": "safe"})
	link(t, "../run.sh", filepath.Join(src, ".Cubby", "files.json"))
	dst := filepath.Join(t.TempDir(), "copy")
	snap, err := Copy(src, dst, DefaultExclude)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteIndex(dst, snap); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dst, "run.sh")); err != nil || string(got) != "safe" {
		t.Errorf("run.sh = %q, %v", got, err)
	}
}
