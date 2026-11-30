package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/snapshot"
	"github.com/Joh221105/cubby/internal/store"
)

const (
	gameID     = "dev.john.game"
	textbookID = "dev.john.textbook"
)

// A failed update must leave the version that worked current and playable,
// and can be retried.
func TestAFailedUpdateLeavesTheOldVersionPlayable(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, nativeApp(t)); err != nil {
		t.Fatal(err)
	}
	before, _ := lib.App(ctx, gameID)

	// Setup fails until the file it needs shows up, in the data folder.
	update := helperApp(t, "native", "", needsFile)
	renameVersion(t, update, "1.1.0")
	if _, err := lib.Import(ctx, update); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, gameID)

	assertStatus(t, lib, gameID, StatusReady)
	app, err := lib.App(ctx, gameID)
	if err != nil || app.Version != before.Version {
		t.Errorf("version after a failed update = %s, %v; want %s", app.Version, err, before.Version)
	}
	if _, err := lib.Launch(ctx, gameID); err != nil {
		t.Errorf("Launch() after a failed update = %v", err)
	}
	stopGame(t, lib)

	if app.Incoming == nil || app.Incoming.Version != "1.1.0" || app.Incoming.Status != StatusSetupFailed || app.SetupLogPath == "" {
		t.Errorf("incoming = %+v, log %q; want the failed 1.1.0 and its log", app.Incoming, app.SetupLogPath)
	}
	assertVersions(t, lib, "1.1.0 failed", "1.0.0 ready current")

	// Importing the same code again tries again, and so does Retry.
	if result, err := lib.Import(ctx, update); err != nil || result.Unchanged {
		t.Errorf("importing a failed update again = %+v, %v; want its setup retried", result, err)
	}
	waitForSetup(t, lib, gameID)
	assertVersions(t, lib, "1.1.0 failed", "1.0.0 ready current")
	write(t, filepath.Join(lib.layout.Data(gameID), "needed"), "")
	if err := lib.RetrySetup(ctx, gameID); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, gameID)
	assertVersions(t, lib, "1.1.0 ready current", "1.0.0 ready")
	app, _ = lib.App(ctx, gameID)
	if app.Incoming != nil || app.Version != "1.1.0" || app.Previous == nil || app.Previous.Version != "1.0.0" {
		t.Errorf("after the retry: %+v", app)
	}
	if err := lib.RetrySetup(ctx, gameID); err == nil {
		t.Error("RetrySetup() of a working app succeeded")
	}
}

// needsFile is a setup command that fails until the data folder holds a file
// called "needed".
var needsFile = map[bool]string{
	false: `test -f "$CUBBY_DATA_DIR/needed"`,
	true:  `if not exist "$CUBBY_DATA_DIR\needed" exit 1`,
}[runtime.GOOS == "windows"]

// heldSetup is a setup command that takes until the data folder holds a file
// called "needed", or it's stopped.
var heldSetup = map[bool]string{
	false: `until test -f "$CUBBY_DATA_DIR/needed"; do sleep 0.02; done`,
	true:  `for /l %i in (1,1,60) do @if not exist "$CUBBY_DATA_DIR\needed" ping -n 2 127.0.0.1 >nul`,
}[runtime.GOOS == "windows"]

// slowSetup is a setup command that takes until it's stopped.
var slowSetup = map[bool]string{false: "sleep 60", true: "ping -n 60 127.0.0.1"}[runtime.GOOS == "windows"]

// While an update is being set up, the old version plays; the update takes
// over, name and all, when it's ready.
func TestAnUpdateTakesOverWhenItsReady(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, nativeApp(t)); err != nil {
		t.Fatal(err)
	}
	update := helperApp(t, "native", "", heldSetup)
	renameVersion(t, update, "1.1.0")
	toml := filepath.Join(update, "cubby.toml")
	write(t, toml, strings.Replace(readFile(t, toml), `name = "Game"`, `name = "Game Deluxe"`, 1))
	result, err := lib.Import(ctx, update)
	if err != nil {
		t.Fatal(err)
	}
	if app := result.App; result.Unchanged || app.Name != "Game" || app.Version != "1.0.0" || app.Status != StatusReady ||
		app.Incoming == nil || app.Incoming.Version != "1.1.0" || app.Incoming.Status != StatusInstalling {
		t.Errorf("Import() = %+v with incoming %+v; want 1.0.0 with 1.1.0 installing", *app, app.Incoming)
	}
	write(t, filepath.Join(lib.layout.Data(gameID), "needed"), "")
	waitForSetup(t, lib, gameID)
	app, _ := lib.App(ctx, gameID)
	if app.Name != "Game Deluxe" || app.Version != "1.1.0" || app.Incoming != nil || app.Status != StatusReady {
		t.Errorf("after its setup: %+v", app)
	}
}

// With no working version to keep, the newest import is what's shown.
func TestFixingAFirstInstallThatFailed(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, helperApp(t, "native", "", "exit 3")); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, gameID)
	assertStatus(t, lib, gameID, StatusSetupFailed)

	fixed := helperApp(t, "native", "", "exit 0")
	renameVersion(t, fixed, "1.0.1")
	result, err := lib.Import(ctx, fixed)
	if err != nil || result.App.Version != "1.0.1" || result.App.Status != StatusInstalling || result.App.Incoming != nil {
		t.Errorf("Import() = %+v, %v; want 1.0.1 installing", result.App, err)
	}
	waitForSetup(t, lib, gameID)
	assertStatus(t, lib, gameID, StatusReady)
	if app, _ := lib.App(ctx, gameID); app.Previous != nil {
		t.Errorf("previous = %+v; want none, since 1.0.0 never worked", app.Previous)
	}
}

// A first install overtaken by a second import hands over to it if it fails.
func TestAnUpdateImportedDuringAFirstInstallThatFails(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, helperApp(t, "native", "", "exit 3")); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, gameID)
	a, _ := lib.store.App(ctx, gameID)
	// As if its setup were still running when the next version arrived.
	if err := lib.store.SetSetupStatus(ctx, a.Current.ID, store.SetupInstalling); err != nil {
		t.Fatal(err)
	}
	next := helperApp(t, "native", "", "exit 4")
	renameVersion(t, next, "1.1.0")
	if _, err := lib.Import(ctx, next); err != nil {
		t.Fatal(err)
	}
	lib.WaitForSetups()
	if err := lib.finishSetup(ctx, a.Current, errors.New("failed")); err != nil {
		t.Fatal(err)
	}
	app, _ := lib.App(ctx, gameID)
	if app.Version != "1.1.0" || app.Status != StatusSetupFailed || app.Incoming != nil {
		t.Errorf("app = %+v; want 1.1.0, setup failed", app)
	}
}

// Quitting in the middle of an update's setup leaves it as a failed update.
func TestQuittingDuringAnUpdate(t *testing.T) {
	ctx := context.Background()
	l := layout.Layout{Root: t.TempDir()}
	lib, err := Open(ctx, l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Import(ctx, nativeApp(t)); err != nil {
		t.Fatal(err)
	}
	update := helperApp(t, "native", "", slowSetup)
	renameVersion(t, update, "1.1.0")
	if _, err := lib.Import(ctx, update); err != nil {
		t.Fatal(err)
	}
	app, _ := lib.App(ctx, gameID)
	if err := lib.UseVersion(ctx, gameID, app.Incoming.ID); !errors.Is(err, ErrBusy) {
		t.Errorf("UseVersion() during setup = %v, want ErrBusy", err)
	}
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}

	lib, err = Open(ctx, l, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	assertStatus(t, lib, gameID, StatusReady)
	assertVersions(t, lib, "1.1.0 failed", "1.0.0 ready current")

	// Choosing the version that works drops the failed update.
	app, _ = lib.App(ctx, gameID)
	versions, _ := lib.Versions(ctx, gameID)
	if app.Incoming == nil {
		t.Fatal("the failed update isn't shown")
	}
	if err := lib.UseVersion(ctx, gameID, versions[1].ID); err != nil {
		t.Fatal(err)
	}
	if app, _ := lib.App(ctx, gameID); app.Incoming != nil || app.Version != "1.0.0" {
		t.Errorf("after choosing 1.0.0: %+v", app)
	}
}

// Switching to a version whose setup failed sets it up first.
func TestUsingAVersionWhoseSetupFailed(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, nativeApp(t)); err != nil {
		t.Fatal(err)
	}
	update := helperApp(t, "native", "", needsFile)
	renameVersion(t, update, "1.1.0")
	if _, err := lib.Import(ctx, update); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, gameID)
	failed, _ := lib.Versions(ctx, gameID)

	if err := lib.UseVersion(ctx, gameID, failed[0].ID); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, gameID)
	assertVersions(t, lib, "1.1.0 failed", "1.0.0 ready current")
	assertStatus(t, lib, gameID, StatusReady)

	write(t, filepath.Join(lib.layout.Data(gameID), "needed"), "")
	if err := lib.UseVersion(ctx, gameID, failed[0].ID); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, gameID)
	assertVersions(t, lib, "1.1.0 ready current", "1.0.0 ready")
}

func TestOneOwnerAtATime(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "hi"})); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenWith(ctx, lib.layout, Options{}); !errors.Is(err, ErrInUse) {
		t.Fatalf("OpenWith() beside the owner = %v, want ErrInUse", err)
	}

	ro, err := OpenWith(ctx, lib.layout, Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ro.Close() })
	const id = "dev.john.textbook"
	if apps, err := ro.Apps(ctx); err != nil || len(apps) != 1 {
		t.Errorf("Apps() = %+v, %v", apps, err)
	}
	if _, err := ro.Export(ctx, id, filepath.Join(t.TempDir(), "a.cubby")); err != nil {
		t.Errorf("Export() = %v", err)
	}
	for name, change := range map[string]func() error{
		"Import": func() error {
			_, err := ro.Import(ctx, newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "new"}))
			return err
		},
		"UpdateFromSource":     func() error { _, err := ro.UpdateFromSource(ctx, id); return err },
		"UseVersion":           func() error { return ro.UseVersion(ctx, id, 1) },
		"RetrySetup":           func() error { return ro.RetrySetup(ctx, id) },
		"SetFavorite":          func() error { return ro.SetFavorite(ctx, id, true) },
		"AddToCollection":      func() error { return ro.AddToCollection(ctx, id, "Tools") },
		"RemoveFromCollection": func() error { return ro.RemoveFromCollection(ctx, id, 1) },
		"RenameCollection":     func() error { return ro.RenameCollection(ctx, 1, "Tools") },
		"DeleteCollection":     func() error { return ro.DeleteCollection(ctx, 1) },
		"Uninstall":            func() error { _, err := ro.Uninstall(ctx, id, true); return err },
		"FreeUpSpace":          func() error { _, err := ro.FreeUpSpace(ctx); return err },
	} {
		if err := change(); !errors.Is(err, ErrReadOnly) {
			t.Errorf("%s() in a read-only library = %v, want ErrReadOnly", name, err)
		}
	}
	if app, _ := lib.App(ctx, id); app.Favorite || app.Version != "1.0.0" {
		t.Errorf("the app changed: %+v", app)
	}
}

// Reading a library that doesn't exist yet, or is from an older Cubby, sets
// it up first.
func TestReadingANewLibrary(t *testing.T) {
	ctx := context.Background()
	l := layout.Layout{Root: filepath.Join(t.TempDir(), "Cubby")}
	ro, err := OpenWith(ctx, l, Options{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if apps, err := ro.Apps(ctx); err != nil || len(apps) != 0 {
		t.Errorf("Apps() = %+v, %v", apps, err)
	}
	if err := ro.Close(); err != nil {
		t.Error(err)
	}
	lib, err := OpenWith(ctx, l, Options{}) // the lock was let go
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Close(); err != nil {
		t.Error(err)
	}
}

// Two versions whose hashes start the same must not share a folder.
func TestVersionsWithCollidingHashesKeepTheirOwnFiles(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	a, b := collidingPages(t)
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": a})
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	first, _ := lib.store.App(ctx, textbookID)
	write(t, filepath.Join(src, "site", "index.html"), b)
	if result, err := lib.Import(ctx, src); err != nil || result.Unchanged {
		t.Fatalf("Import() = %+v, %v; want a new version", result, err)
	}
	second, _ := lib.store.App(ctx, textbookID)
	if first.Current.ContentHash[:7] != second.Current.ContentHash[:7] || first.Current.ID == second.Current.ID {
		t.Fatalf("hashes %s and %s don't collide", first.Current.ContentHash, second.Current.ContentHash)
	}

	for _, v := range []struct {
		page string
		dir  string
	}{{a, lib.versionDir(first.Current)}, {b, lib.versionDir(second.Current)}} {
		if got := readFile(t, filepath.Join(v.dir, "site", "index.html")); got != v.page {
			t.Errorf("%s holds page %q, want %q", v.dir, got, v.page)
		}
	}
}

// A library from before Cubby checked can hold a version recorded against
// another's folder. Importing it again gives it its own.
func TestImportingAVersionThatLostItsFilesToACollision(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	a, b := collidingPages(t)
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": b})
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	lost, _ := lib.store.App(ctx, textbookID)
	if err := os.RemoveAll(lib.versionDir(lost.Current)); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(src, "site", "index.html"), a)
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	kept, _ := lib.store.App(ctx, textbookID)
	// Both rows as an older Cubby wrote them, in one folder holding a's files.
	short := folderName(kept.Current, shortHash)
	if err := os.Rename(lib.versionDir(kept.Current), lib.layout.Version(textbookID, short)); err != nil {
		t.Fatal(err)
	}
	for _, v := range []store.Version{kept.Current, lost.Current} {
		if err := lib.store.Reinstalled(ctx, v.ID, "", store.SetupReady); err != nil {
			t.Fatal(err)
		}
	}

	write(t, filepath.Join(src, "site", "index.html"), b)
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	now, _ := lib.store.App(ctx, textbookID)
	if now.Current.ID != lost.Current.ID || readFile(t, filepath.Join(lib.versionDir(now.Current), "site", "index.html")) != b {
		t.Errorf("version %d in %s doesn't hold its own files", now.Current.ID, lib.versionDir(now.Current))
	}
	if readFile(t, filepath.Join(lib.layout.Version(textbookID, short), "site", "index.html")) != a {
		t.Error("the other version's files were replaced")
	}
}

// A folder no version claims, such as one whose removal was cut off, isn't
// mistaken for an installed version.
func TestImportingOverALeftoverFolder(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "hi"})
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	a, _ := lib.store.App(ctx, textbookID)
	dir := lib.versionDir(a.Current)
	if err := lib.store.Uninstall(ctx, textbookID, false); err != nil { // and then a crash, half way through its files
		t.Fatal(err)
	}
	if err := lib.store.FinishUninstall(ctx, textbookID); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "site")); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "site", "index.html")); got != "hi" {
		t.Errorf("page = %q", got)
	}
}

// A version whose folder was deleted is installed and set up again.
func TestImportingAVersionWhoseFolderIsGone(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	src := helperApp(t, "native", "", "echo built> built.txt")
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, gameID)
	a, _ := lib.store.App(ctx, gameID)
	if err := os.RemoveAll(lib.versionDir(a.Current)); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, gameID)
	if _, err := os.Stat(filepath.Join(lib.versionDir(a.Current), "built.txt")); err != nil {
		t.Errorf("its setup didn't run again: %v", err)
	}
	assertVersions(t, lib, "1.0.0 ready current")
}

// collidingPages finds two pages that give the textbook app content hashes
// with the same first seven characters.
func collidingPages(t *testing.T) (string, string) {
	t.Helper()
	sum := func(s string) string {
		h := sha256.Sum256([]byte(s))
		return hex.EncodeToString(h[:])
	}
	toml := snapshot.File{Path: "cubby.toml", Kind: snapshot.KindFile, SHA256: sum(textbookManifest)}
	seen := make(map[string]string)
	for i := range 1_000_000 {
		page := fmt.Sprintf("page %d", i)
		prefix := snapshot.Digest([]snapshot.File{toml, {Path: "site/index.html", Kind: snapshot.KindFile, SHA256: sum(page)}})[:7]
		if other, ok := seen[prefix]; ok {
			return other, page
		}
		seen[prefix] = page
	}
	t.Fatal("no collision found")
	return "", ""
}

// renameVersion sets the version number in an app folder's cubby.toml.
func renameVersion(t *testing.T, src, version string) {
	t.Helper()
	path := filepath.Join(src, "cubby.toml")
	write(t, path, strings.Replace(readFile(t, path), `version = "1.0.0"`, `version = "`+version+`"`, 1))
}

// assertVersions checks the game's versions, newest first, each described as
// "<version> <setup status>", with " current" on the current one.
func assertVersions(t *testing.T, lib *Library, want ...string) {
	t.Helper()
	versions, err := lib.Versions(context.Background(), gameID)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range versions {
		s := v.Version + " " + v.SetupStatus
		if v.Current {
			s += " current"
		}
		got = append(got, s)
	}
	if !slices.Equal(got, want) {
		t.Errorf("versions = %q, want %q", got, want)
	}
}

// stopGame stops the game and waits for it to be recorded as stopped.
func stopGame(t *testing.T, lib *Library) {
	t.Helper()
	if err := lib.Stop(gameID); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { app, _ := lib.App(context.Background(), gameID); return app.LastExit != nil }, "the game to stop")
}
