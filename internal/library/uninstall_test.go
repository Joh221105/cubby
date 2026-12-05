package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/store"
)

// installTextbook imports the textbook app, with saved data and a log.
func installTextbook(t *testing.T, lib *Library) {
	t.Helper()
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "hi"})
	if _, err := lib.Import(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(lib.layout.Data(textbookID), "notes.txt"), "my notes")
	write(t, filepath.Join(lib.layout.Logs(textbookID), "20260101T000000.000Z-launch.log"), "log")
}

func assertGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s is still there (%v)", path, err)
	}
}

func assertExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err != nil {
		t.Errorf("%s should still be there: %v", path, err)
	}
}

func TestUninstallKeepsTheData(t *testing.T) {
	ctx := context.Background()
	lib, changes := openLibrary(t)
	installTextbook(t, lib)
	other := lib.layout.Data("dev.john.other")
	write(t, filepath.Join(other, "notes.txt"), "someone else's")

	before := changes.Load()
	result, err := lib.Uninstall(ctx, textbookID, false)
	if err != nil {
		t.Fatal(err)
	}
	if result.Name != "Interactive Textbook" || result.Bytes < int64(len(textbookManifest)) || result.DataDir != lib.layout.Data(textbookID) {
		t.Errorf("Uninstall() = %+v", result)
	}
	if changes.Load() == before {
		t.Error("Uninstall didn't report a change")
	}
	if apps, err := lib.Apps(ctx); err != nil || len(apps) != 0 {
		t.Errorf("Apps() = %+v, %v; want none", apps, err)
	}
	assertGone(t, lib.layout.App(textbookID))
	assertGone(t, lib.layout.Logs(textbookID))
	assertExists(t, filepath.Join(lib.layout.Data(textbookID), "notes.txt"))
	if _, err := lib.Uninstall(ctx, textbookID, false); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("uninstalling it again = %v, want ErrNotFound", err)
	}

	// Installing it again picks its data up, and --delete-data removes it.
	installTextbook(t, lib)
	assertStatus(t, lib, textbookID, StatusReady)
	result, err = lib.Uninstall(ctx, textbookID, true)
	if err != nil || result.DataDir != "" {
		t.Errorf("Uninstall() with its data = %+v, %v", result, err)
	}
	assertGone(t, lib.layout.Data(textbookID))
	assertExists(t, filepath.Join(other, "notes.txt"))
}

func TestUninstallRefusesABusyApp(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, nativeApp(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Launch(ctx, gameID); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Uninstall(ctx, gameID, true); !errors.Is(err, ErrBusy) {
		t.Errorf("Uninstall() while running = %v, want ErrBusy", err)
	}
	assertStatus(t, lib, gameID, StatusRunning)
	assertExists(t, lib.layout.Data(gameID))
	stopGame(t, lib)

	update := helperApp(t, "native", "", slowSetup)
	renameVersion(t, update, "1.1.0")
	if _, err := lib.Import(ctx, update); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Uninstall(ctx, gameID, true); !errors.Is(err, ErrBusy) {
		t.Errorf("Uninstall() during an update's setup = %v, want ErrBusy", err)
	}
	assertStatus(t, lib, gameID, StatusReady)
}

// A crash after the app left the library but before its files went is
// finished on the next start, data included only if that was asked for.
func TestUninstallSurvivesACrash(t *testing.T) {
	for name, deleteData := range map[string]bool{"keeping data": false, "deleting data": true} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			l := layout.Layout{Root: t.TempDir()}
			lib, err := Open(ctx, l, nil)
			if err != nil {
				t.Fatal(err)
			}
			installTextbook(t, lib)
			if err := lib.store.Uninstall(ctx, textbookID, deleteData); err != nil { // and then Cubby dies
				t.Fatal(err)
			}
			if err := lib.Close(); err != nil {
				t.Fatal(err)
			}
			assertExists(t, l.App(textbookID))

			lib, err = Open(ctx, l, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = lib.Close() })
			assertGone(t, l.App(textbookID))
			assertGone(t, l.Logs(textbookID))
			if deleteData {
				assertGone(t, l.Data(textbookID))
			} else {
				assertExists(t, filepath.Join(l.Data(textbookID), "notes.txt"))
			}
			if unfinished, err := lib.store.UnfinishedUninstalls(ctx); err != nil || len(unfinished) != 0 {
				t.Errorf("unfinished uninstalls = %+v, %v", unfinished, err)
			}
		})
	}
}

// Installing an app again never lets an earlier, unfinished uninstall delete
// the new copy or its data later.
func TestReinstallingAfterAnUnfinishedUninstall(t *testing.T) {
	ctx := context.Background()
	l := layout.Layout{Root: t.TempDir()}
	lib, err := Open(ctx, l, nil)
	if err != nil {
		t.Fatal(err)
	}
	installTextbook(t, lib)
	if err := lib.store.Uninstall(ctx, textbookID, true); err != nil {
		t.Fatal(err)
	}
	installTextbook(t, lib)
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}
	lib, err = Open(ctx, l, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	assertStatus(t, lib, textbookID, StatusReady)
	assertExists(t, filepath.Join(l.Data(textbookID), "notes.txt"))
}

func TestRemoveStaysInsideCubbysFolder(t *testing.T) {
	lib, _ := openLibrary(t)
	const id = "dev.john.a"
	outside := t.TempDir()
	precious := filepath.Join(outside, "precious.txt")
	write(t, precious, "keep me")

	for _, bad := range []target{
		{}, {topApps, "", ""}, {topApps, ".", ""}, {topApps, "..", ""}, {topApps, "../data", ""}, {topApps, id + "/..", ""},
		{topApps, id, ".."}, {topApps, id, "../../data/" + id}, {topApps, id, "notes"}, {topApps, id, "1.0.0+abcdef0/x"},
		{topApps, id, ".import-1/../.."}, {topApps, id, `.removed-1\..\..`}, {topApps, id, "1.0.0+abcdef0\n"}, {topApps, "", "1.0.0+abcdef0"},
		{topLogs, id, "../" + id}, {topLogs, id, "../../x.log"}, {topLogs, id, "notes.txt"}, {topLogs, "", "x.log"},
		{topData, "", ""}, {topData, id, "notes.txt"}, {topData, "../apps", ""},
		{topToolchains, "", ""}, {topToolchains, "node", ""}, {topToolchains, "node", ".."}, {topToolchains, "cache", "npm"},
		{"", "cubby.db", ""}, {"cubby.db", id, ""}, {"staging", id, ""}, {"..", id, ""}, {outside, id, ""},
	} {
		if bad.valid() {
			t.Errorf("%q counts as valid", bad)
		}
		if err := lib.remove(bad); err == nil {
			t.Errorf("remove(%q) succeeded", bad)
		}
		if err := lib.removeVersionFolder(bad, func() error { t.Errorf("%q: the row was removed", bad); return nil }); err == nil {
			t.Errorf("removeVersionFolder(%q) succeeded", bad)
		}
	}
	for _, good := range []target{
		{topApps, id, ""}, {topApps, id, "1.0.0+abcdef0"}, {topApps, id, "1.0.0-rc.1+abcdef0123456789"}, {topApps, id, ".import-123"},
		{topApps, id, ".removed-1.0.0+abcdef0"}, {topLogs, id, ""}, {topLogs, id, "20260101T000000.000Z-setup.log"}, {topData, id, ""},
		{topToolchains, "node", "24.1.0"}, {topToolchains, "python", "cpython-3.12.9-macos-aarch64-none"}, {topToolchains, "uv", "0.1.0"},
	} {
		write(t, filepath.Join(lib.path(good), "file"), "x")
		if err := lib.remove(good); err != nil {
			t.Errorf("remove(%q) = %v", good, err)
		}
		assertGone(t, lib.path(good))
	}

	// Links below Cubby's own folders aren't followed: not the last part of a
	// path, and not one before it.
	version := target{topApps, id, "1.0.0+abcdef0"}
	write(t, filepath.Join(lib.path(version), "file"), "x")
	if err := os.Symlink(outside, filepath.Join(lib.path(version), "link")); err != nil {
		t.Skipf("can't make links here: %v", err)
	}
	if err := lib.remove(version); err != nil {
		t.Error(err)
	}
	assertGone(t, lib.path(version))
	write(t, filepath.Join(outside, "old.log"), "x")
	if err := os.RemoveAll(lib.layout.Logs(id)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, lib.layout.Logs(id)); err != nil {
		t.Fatal(err)
	}
	if err := lib.remove(target{topLogs, id, "old.log"}); err == nil {
		t.Error("remove() went through a link out of Cubby's folder")
	}
	if err := lib.remove(target{top: topLogs, owner: id}); err != nil {
		t.Error(err)
	}
	assertGone(t, lib.layout.Logs(id))
	assertExists(t, precious)
	assertExists(t, filepath.Join(outside, "old.log"))
}
