package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/lock"
	"github.com/Joh221105/cubby/internal/store"
)

// Rows in the database name what to delete, so a damaged or tampered-with one
// must never reach beyond the app it's about.
func TestUninstallRecordsCantReachOutsideTheirApp(t *testing.T) {
	for _, id := range []string{"", ".", "..", "../data", "../cubby.db", "../logs/dev.john.textbook", "dev.john.textbook/../../data",
		`..\data`, "/", "DEV.JOHN.TEXTBOOK", "dev.john.textbook/", "textbook", "dev.john.textbook\n"} {
		t.Run(id, func(t *testing.T) {
			ctx := context.Background()
			l := layout.Layout{Root: t.TempDir()}
			lib, err := Open(ctx, l, nil)
			if err != nil {
				t.Fatal(err)
			}
			installTextbook(t, lib)
			a, _ := lib.store.App(ctx, textbookID)
			dir := lib.versionDir(a.Current)
			if _, _, err := lib.store.RecordImport(ctx, "Hostile", store.Version{AppID: id, Version: "1.0.0", ContentHash: "abcdef0",
				Source: store.SourceFolder, SourcePath: "/src", ImportedAt: time.Now(), SetupStatus: store.SetupReady}); err != nil {
				t.Fatal(err)
			}
			if _, err := lib.Uninstall(ctx, id, true); err == nil {
				t.Error("Uninstall() of an app with an invalid ID succeeded")
			}
			if _, err := lib.store.App(ctx, id); err != nil {
				t.Errorf("a refused uninstall still removed the app's rows: %v", err)
			}
			if err := lib.store.Uninstall(ctx, id, true); err != nil {
				t.Fatal(err)
			}
			if err := lib.Close(); err != nil {
				t.Fatal(err)
			}

			lib, err = Open(ctx, l, nil)
			if err != nil {
				t.Fatalf("the record blocks startup: %v", err)
			}
			t.Cleanup(func() { _ = lib.Close() })
			assertExists(t, filepath.Join(dir, "site", "index.html"))
			assertExists(t, filepath.Join(l.Data(textbookID), "notes.txt"))
			assertExists(t, filepath.Join(l.Logs(textbookID), "20260101T000000.000Z-launch.log"))
			assertExists(t, l.Database())
			assertStatus(t, lib, textbookID, StatusReady)
			if _, err := lib.Uninstall(ctx, textbookID, true); err != nil {
				t.Errorf("uninstalling a real app beside it = %v", err)
			}
		})
	}
}

func TestVersionFoldersCantReachOutsideTheirApp(t *testing.T) {
	for _, folder := range []string{"../../data/" + textbookID, "../../data", "..", ".", "../../logs/" + textbookID, `..\..\data`,
		"../dev.john.other/1.0.0+abcdef0", "/", "1.2.0+abcdef0/..", ".import-1"} {
		t.Run(folder, func(t *testing.T) {
			ctx := context.Background()
			lib, _ := openLibrary(t)
			v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0")
			notes := filepath.Join(lib.layout.Data(textbookID), "notes.txt")
			write(t, notes, "my notes")
			write(t, filepath.Join(lib.layout.Data(textbookID), "cubby.toml"), textbookManifest) // a launchable folder
			write(t, filepath.Join(lib.layout.Data(textbookID), "site", "index.html"), "planted")
			other := filepath.Join(lib.layout.App("dev.john.other"), "1.0.0+abcdef0", "file")
			write(t, other, "x")
			if err := lib.store.Reinstalled(ctx, v[0].ID, folder, store.SetupReady); err != nil {
				t.Fatal(err)
			}

			if _, err := lib.Reclaimable(ctx); err != nil {
				t.Error(err)
			}
			_, _ = lib.FreeUpSpace(ctx) // whether or not it complains
			for _, path := range []string{notes, other, filepath.Join(lib.versionDir(v[1]), "cubby.toml"), filepath.Join(lib.versionDir(v[2]), "cubby.toml")} {
				assertExists(t, path)
			}
			assertStatus(t, lib, textbookID, StatusReady)

			// Nor can it be switched to or launched from there.
			if err := lib.store.SetCurrent(ctx, textbookID, v[0].ID, "Textbook"); err != nil {
				return // the version is gone
			}
			if launched, err := lib.Launch(ctx, textbookID); err == nil {
				t.Errorf("Launch() from %q = %+v", folder, launched)
			}
			if err := lib.UseVersion(ctx, textbookID, v[2].ID); err != nil {
				t.Errorf("switching away from it = %v", err)
			}
		})
	}
}

// With one version's record damaged, there's no telling which folder is its,
// so none of them is taken for a leftover.
func TestCleanKeepsTheFolderOfADamagedVersion(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0", "1.3.0")
	dir := lib.versionDir(v[0])
	if err := lib.store.Reinstalled(ctx, v[0].ID, "../../data", store.SetupReady); err != nil {
		t.Fatal(err)
	}
	done, err := lib.FreeUpSpace(ctx)
	assertCleanup(t, done, err, "version: Interactive Textbook 1.1.0")
	assertExists(t, filepath.Join(dir, "site", "index.html"))
	assertGone(t, lib.versionDir(v[1]))
}

// moveToAnotherDisk moves one of Cubby's folders elsewhere and leaves a link
// to it, as people do to free up space.
func moveToAnotherDisk(t *testing.T, root, name string) string {
	t.Helper()
	disk := filepath.Join(t.TempDir(), name)
	if err := os.Rename(filepath.Join(root, name), disk); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(disk, filepath.Join(root, name)); err != nil {
		t.Skipf("can't make links here: %v", err)
	}
	return disk
}

func TestUninstallAndCleanWithFoldersOnAnotherDisk(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0")
	installTextbook(t, lib)
	root := lib.layout.Root
	for _, name := range []string{"apps", "logs", "data"} {
		moveToAnotherDisk(t, root, name)
	}

	if _, err := lib.FreeUpSpace(ctx); err != nil {
		t.Error(err)
	}
	assertGone(t, lib.versionDir(v[0]))
	if _, err := lib.Uninstall(ctx, textbookID, true); err != nil {
		t.Error(err)
	}
	assertGone(t, lib.layout.App(textbookID))
	assertGone(t, lib.layout.Logs(textbookID))
	assertGone(t, lib.layout.Data(textbookID))
	installTextbook(t, lib)
	assertStatus(t, lib, textbookID, StatusReady)
}

// With the other disk unplugged, nothing is removed from the library either.
func TestUninstallAndCleanWithTheOtherDiskMissing(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0")
	disk := moveToAnotherDisk(t, lib.layout.Root, "apps")
	if err := os.Rename(disk, disk+"-unplugged"); err != nil {
		t.Fatal(err)
	}

	if _, err := lib.Uninstall(ctx, textbookID, true); err == nil {
		t.Error("Uninstall() succeeded without its files")
	}
	if done, err := lib.FreeUpSpace(ctx); err == nil || len(done.Items) != 0 {
		t.Errorf("FreeUpSpace() = %+v, %v", done, err)
	}
	if versions, err := lib.Versions(ctx, textbookID); err != nil || len(versions) != 3 {
		t.Errorf("Versions() = %+v, %v; want all three kept", versions, err)
	}

	if err := os.Rename(disk+"-unplugged", disk); err != nil {
		t.Fatal(err)
	}
	if done, err := lib.FreeUpSpace(ctx); err != nil || len(done.Items) != 1 {
		t.Errorf("FreeUpSpace() with it back = %+v, %v", done, err)
	}
	if _, err := lib.Uninstall(ctx, textbookID, true); err != nil {
		t.Error(err)
	}
}

// linkTops replaces Cubby's folders with links, by name, moving what they
// hold to the links' targets. "OUT" in a target stands for a folder elsewhere,
// and "ALIAS" for a link to it, as /tmp is one to /private/tmp.
func linkTops(t *testing.T, root string, links map[string]string) {
	t.Helper()
	out := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(out, alias); err != nil {
		t.Skipf("can't make links here: %v", err)
	}
	for _, top := range []string{"apps", "logs", "data", "toolchains", "staging"} {
		if err := os.MkdirAll(filepath.Join(root, top), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for top, to := range links {
		to = filepath.FromSlash(strings.NewReplacer("OUT", out, "ALIAS", alias, "ROOT", root).Replace(to))
		target := to
		if !filepath.IsAbs(to) {
			target = filepath.Join(root, to)
		}
		path := filepath.Join(root, top)
		if err := os.MkdirAll(target, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(target, os.DirFS(path)); err != nil && !errors.Is(err, fs.ErrExist) {
			t.Fatal(err)
		}
		if err := os.RemoveAll(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, path); err != nil {
			t.Fatal(err)
		}
	}
}

// A folder linked to another of Cubby's, or into one, would have one kind of
// thing deleted as if it were the other.
func TestNothingIsRemovedThroughAFolderLinkedToAnother(t *testing.T) {
	ctx := context.Background()
	for name, links := range map[string]map[string]string{
		"apps to data":                    {"apps": "data"},
		"data to apps":                    {"data": "apps"},
		"logs to data":                    {"logs": "data"},
		"apps to toolchains":              {"apps": "toolchains"},
		"apps to the downloads":           {"apps": "staging"},
		"apps to Cubby's folder":          {"apps": "."},
		"apps to the folder above":        {"apps": ".."},
		"apps far above":                  {"apps": "../.."},
		"apps and data to one folder":     {"apps": "OUT", "data": "OUT"},
		"one folder by two names":         {"apps": "OUT/x", "data": "ALIAS/x"},
		"apps through a link elsewhere":   {"apps": "ALIAS/x", "data": "OUT/x"},
		"logs to an app's data":           {"logs": "data/dev.john.other"},
		"logs deep in an app's data":      {"logs": "data/dev.john.other/a/b"},
		"logs in data, absolutely":        {"logs": "ROOT/data/dev.john.other"},
		"apps in toolchains":              {"apps": "toolchains/node"},
		"logs in data elsewhere":          {"data": "OUT/data", "logs": "OUT/data/dev.john.other"},
		"logs in data under another name": {"data": "OUT/data", "logs": "ALIAS/data/dev.john.other"},
		"data in apps elsewhere":          {"apps": "OUT", "data": "OUT/data"},
		"data in logs":                    {"data": "logs/dev.john.other"},
	} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "far", "above", "Cubby")
			lib, err := Open(ctx, layout.Layout{Root: root}, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = lib.Close() })
			installTextbook(t, lib)
			linkTops(t, root, links)
			notes := []string{filepath.Join(root, "data", textbookID, "notes.txt")}
			for top := range links {
				notes = append(notes, filepath.Join(root, top, textbookID, "notes.txt"))
			}
			for _, path := range notes {
				write(t, path, "my notes")
			}

			if _, err := lib.Uninstall(ctx, textbookID, true); err == nil {
				t.Error("Uninstall() succeeded")
			}
			if _, err := lib.store.App(ctx, textbookID); err != nil {
				t.Errorf("a refused uninstall still removed the app: %v", err)
			}
			for top := range links { // whatever asks for it
				if top == "data" || top == "logs" || top == "apps" {
					if err := lib.remove(target{top: top, owner: textbookID}); err == nil {
						t.Errorf("removing from %s succeeded", top)
					}
				}
			}
			for _, path := range notes {
				assertExists(t, path)
			}
		})
	}
}

// Folders people really move elsewhere work, next to each other or to Cubby's.
func TestRemovingFromFoldersLinkedElsewhere(t *testing.T) {
	ctx := context.Background()
	for name, links := range map[string]map[string]string{
		"three on another disk": {"apps": "OUT/apps", "logs": "OUT/logs", "data": "OUT/data"},
		"under another name":    {"apps": "ALIAS/apps", "logs": "ALIAS/logs", "data": "OUT/data"},
		"names alike":           {"apps": "OUT/data2", "logs": "OUT/data-logs", "data": "OUT/data"},
		"beside Cubby":          {"apps": "../Cubby apps", "data": "../Cubby data"},
		"elsewhere in Cubby":    {"logs": "my logs"},
		"all of one disk":       {"apps": "OUT"},
	} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "above", "Cubby")
			lib, err := Open(ctx, layout.Layout{Root: root}, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = lib.Close() })
			installTextbook(t, lib)
			linkTops(t, root, links)
			if _, err := lib.Uninstall(ctx, textbookID, true); err != nil {
				t.Error(err)
			}
			for _, top := range []string{"apps", "logs", "data"} {
				assertGone(t, filepath.Join(root, top, textbookID))
			}
		})
	}
}

// Disks that ignore case have each folder under many spellings, for Cubby's
// own folder and for what its folders link to.
func TestRemovingThroughLinksInAnotherCase(t *testing.T) {
	ctx := context.Background()
	parent := t.TempDir()
	write(t, filepath.Join(parent, "probe"), "")
	if _, err := os.Stat(filepath.Join(parent, "PROBE")); err != nil {
		t.Skip("this disk doesn't ignore case")
	}
	lib, err := Open(ctx, layout.Layout{Root: filepath.Join(parent, "Cubby")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	lib.layout.Root = filepath.Join(parent, "CUBBY")
	installTextbook(t, lib)
	write(t, filepath.Join(parent, "Cubby", "data", "dev.john.other", textbookID, "notes.txt"), "my notes")
	linkTops(t, lib.layout.Root, map[string]string{"logs": filepath.Join(parent, "cUBBY", "DATA", "dev.john.other")})
	if _, err := lib.Uninstall(ctx, textbookID, false); err == nil {
		t.Error("Uninstall() through a link into data succeeded")
	}
	assertExists(t, filepath.Join(parent, "Cubby", "data", "dev.john.other", textbookID, "notes.txt"))

	linkTops(t, lib.layout.Root, map[string]string{"logs": filepath.Join(parent, "cUBBY", "Logs elsewhere"),
		"apps": filepath.Join(parent, "cUBBY", "APPS elsewhere")})
	if _, err := lib.Uninstall(ctx, textbookID, false); err != nil {
		t.Error(err)
	}
	assertGone(t, lib.layout.App(textbookID))
}

// Old downloads are cleared on every start, so their folder can't be one of
// Cubby's others either.
func TestOldDownloadsArentClearedThroughALink(t *testing.T) {
	lib, _ := openLibrary(t)
	root := lib.layout.Root
	notes := filepath.Join(lib.layout.Data(textbookID), "notes.txt")
	write(t, notes, "my notes")
	stale := filepath.Join(root, "staging", "0123456789abcdef01234567")
	write(t, filepath.Join(stale, "file"), "x")
	old := time.Now().Add(-stagingMaxAge - time.Hour)
	for _, dir := range []string{filepath.Dir(notes), stale} {
		if err := os.Chtimes(dir, old, old); err != nil {
			t.Fatal(err)
		}
	}
	lib.cleanStaging()
	assertGone(t, stale)

	if err := os.Remove(filepath.Join(root, "staging")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("data", filepath.Join(root, "staging")); err != nil {
		t.Skipf("can't make links here: %v", err)
	}
	lib.cleanStaging()
	assertExists(t, notes)
}

// A version whose folder can't be deleted stays in the library, whole.
func TestCleanKeepsAVersionItCantDelete(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0")
	// The app's folder is a link, which is never followed.
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Rename(lib.layout.App(textbookID), elsewhere); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, lib.layout.App(textbookID)); err != nil {
		t.Skipf("can't make links here: %v", err)
	}
	done, err := lib.FreeUpSpace(ctx)
	if err == nil || len(done.Items) != 0 {
		t.Errorf("FreeUpSpace() = %+v, %v; want an error", done, err)
	}
	if versions, _ := lib.Versions(ctx, textbookID); len(versions) != 3 {
		t.Errorf("versions = %+v, want all three", versions)
	}
	assertExists(t, filepath.Join(lib.versionDir(v[0]), "site", "index.html"))
}

// A crash while a version is being removed is finished by the next cleanup.
func TestCleanAfterACrashDuringClean(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0", "1.3.0")
	// One version was moved aside but is still recorded; the other isn't.
	for _, version := range v[:2] {
		dir := lib.versionDir(version)
		if err := os.Rename(dir, filepath.Join(filepath.Dir(dir), removedPrefix+filepath.Base(dir))); err != nil {
			t.Fatal(err)
		}
	}
	if err := lib.store.RemoveVersion(ctx, v[1].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.FreeUpSpace(ctx); err != nil {
		t.Error(err)
	}
	if entries, err := os.ReadDir(lib.layout.App(textbookID)); err != nil || len(entries) != 2 {
		t.Errorf("version folders = %v, %v; want the two kept", entries, err)
	}
	if versions, _ := lib.Versions(ctx, textbookID); len(versions) != 2 {
		t.Errorf("versions = %+v, want two", versions)
	}
}

// Folders made read-only, as some package caches are, can still be removed.
func TestRemovingReadOnlyFolders(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0")
	for _, version := range v[:2] {
		cache := filepath.Join(lib.versionDir(version), "cache", "deep")
		write(t, filepath.Join(cache, "file"), "x")
		for _, dir := range []string{cache, filepath.Dir(cache)} {
			if err := os.Chmod(dir, 0o555); err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() {
			_ = os.Chmod(filepath.Dir(cache), 0o755)
			_ = os.Chmod(cache, 0o755)
		})
	}
	if done, err := lib.FreeUpSpace(ctx); err != nil || len(done.Items) != 1 {
		t.Errorf("FreeUpSpace() = %+v, %v", done, err)
	}
	assertGone(t, lib.versionDir(v[0]))
	if _, err := lib.Uninstall(ctx, textbookID, false); err != nil {
		t.Error(err)
	}
	assertGone(t, lib.layout.App(textbookID))
}

// The version rolled back from stays, along with everything else newer than
// the current one.
func TestCleanKeepsWhatWasRolledBackFrom(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0")
	for _, i := range []int{3, 2} { // rolled back twice
		if err := lib.UseVersion(ctx, textbookID, v[i].ID); err != nil {
			t.Fatal(err)
		}
	}
	done, err := lib.FreeUpSpace(ctx)
	assertCleanup(t, done, err, "version: Interactive Textbook 1.0.0")
	for _, version := range v[1:] {
		assertExists(t, lib.versionDir(version))
	}
	if err := lib.UseVersion(ctx, textbookID, v[3].ID); err != nil {
		t.Errorf("going forward again = %v", err)
	}
}

// Where locks don't work, such as on some network disks, reading still does.
func TestReadingWithoutLocks(t *testing.T) {
	ctx := context.Background()
	l := layout.Layout{Root: t.TempDir()}
	defer func(old func(context.Context, string, time.Duration) (*lock.Lock, error)) { acquireLock = old }(acquireLock)
	acquireLock = func(_ context.Context, path string, _ time.Duration) (*lock.Lock, error) {
		return nil, fmt.Errorf("locking %s: %w", path, errors.ErrUnsupported)
	}
	for range 2 { // creating the library, and then just reading it
		ro, err := OpenWith(ctx, l, Options{ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ro.Apps(ctx); err != nil {
			t.Error(err)
		}
		if err := ro.Close(); err != nil {
			t.Error(err)
		}
	}
	if _, err := OpenWith(ctx, l, Options{}); !errors.Is(err, errors.ErrUnsupported) || errors.Is(err, ErrInUse) {
		t.Errorf("OpenWith() for changes = %v, want the lock's own error", err)
	}
}

// Any other trouble with the lock doesn't mean that no one holds it, so the
// library isn't created or migrated.
func TestReadingWhenTheLockFails(t *testing.T) {
	ctx := context.Background()
	l := layout.Layout{Root: t.TempDir()}
	if err := os.Mkdir(l.Lock(), 0o755); err != nil { // can't be opened as a file
		t.Fatal(err)
	}
	if _, err := OpenWith(ctx, l, Options{ReadOnly: true}); err == nil || errors.Is(err, ErrInUse) {
		t.Errorf("OpenWith() = %v, want the lock's own error", err)
	}
	assertGone(t, l.Database())

	// Once the library is there, reading it doesn't take the lock.
	if err := os.Remove(l.Lock()); err != nil {
		t.Fatal(err)
	}
	lib, err := Open(ctx, l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(lib.Close(), os.Remove(l.Lock()), os.Mkdir(l.Lock(), 0o755)); err != nil {
		t.Fatal(err)
	}
	ro, err := OpenWith(ctx, l, Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := ro.Close(); err != nil {
		t.Error(err)
	}
}
