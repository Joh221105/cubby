package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/store"
	"github.com/Joh221105/cubby/internal/toolchain"
)

// importTextbook imports the textbook at each version number in turn, and
// returns the stored versions in that order.
func importTextbook(t *testing.T, lib *Library, versions ...string) []store.Version {
	t.Helper()
	var out []store.Version
	for _, version := range versions {
		src := newAppFolder(t, map[string]string{
			"cubby.toml":      strings.Replace(textbookManifest, `version = "1.0.0"`, `version = "`+version+`"`, 1),
			"site/index.html": version,
		})
		if _, err := lib.Import(context.Background(), src); err != nil {
			t.Fatal(err)
		}
		a, err := lib.store.App(context.Background(), textbookID)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, a.Current)
	}
	return out
}

// labels lists a cleanup's items, sorted.
func labels(c Cleanup) []string {
	out := []string{}
	for _, item := range c.Items {
		out = append(out, item.Kind+": "+item.Label)
	}
	slices.Sort(out)
	return out
}

func assertCleanup(t *testing.T, c Cleanup, err error, want ...string) {
	t.Helper()
	if err != nil {
		t.Error(err)
	}
	slices.Sort(want)
	if got := labels(c); !slices.Equal(got, want) {
		t.Errorf("cleanup = %q, want %q", got, want)
	}
	var total int64
	for _, item := range c.Items {
		total += item.Bytes
	}
	if c.Bytes != total {
		t.Errorf("cleanup says %d bytes, but its items add up to %d", c.Bytes, total)
	}
}

func TestFreeUpSpaceKeepsCurrentAndPreviousVersions(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0", "1.3.0")
	write(t, filepath.Join(lib.layout.Data(textbookID), "notes.txt"), "my notes")

	plan, err := lib.Reclaimable(ctx)
	assertCleanup(t, plan, err, "version: Interactive Textbook 1.0.0", "version: Interactive Textbook 1.1.0")
	if plan.Bytes < int64(2*len(textbookManifest)) {
		t.Errorf("plan frees %d bytes; want at least the two versions' files", plan.Bytes)
	}
	for _, version := range v { // a plan changes nothing
		assertExists(t, lib.versionDir(version))
	}

	done, err := lib.FreeUpSpace(ctx)
	assertCleanup(t, done, err, labels(plan)...)
	if done.Bytes != plan.Bytes {
		t.Errorf("freed %d bytes, planned %d", done.Bytes, plan.Bytes)
	}
	assertGone(t, lib.versionDir(v[0]))
	assertGone(t, lib.versionDir(v[1]))
	assertExists(t, filepath.Join(lib.versionDir(v[2]), "site", "index.html"))
	assertExists(t, filepath.Join(lib.versionDir(v[3]), "site", "index.html"))
	assertExists(t, filepath.Join(lib.layout.Data(textbookID), "notes.txt"))
	if versions, _ := lib.Versions(ctx, textbookID); len(versions) != 2 {
		t.Errorf("versions = %+v, want two", versions)
	}

	again, err := lib.FreeUpSpace(ctx)
	assertCleanup(t, again, err)

	// The app still works, and still rolls back.
	if err := lib.UseVersion(ctx, textbookID, v[2].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Launch(ctx, textbookID); err != nil {
		t.Error(err)
	}
	// On its oldest version, it keeps the one to go forward to again.
	if err := lib.Stop(textbookID); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return !lib.IsRunning(textbookID) }, "the app to stop")
	after, err := lib.FreeUpSpace(ctx)
	assertCleanup(t, after, err)
	assertExists(t, lib.versionDir(v[3]))
	// A removed version can be installed again.
	if result, err := lib.Import(ctx, newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "1.0.0"})); err != nil || result.Unchanged {
		t.Errorf("importing a removed version = %+v, %v", result, err)
	}
	assertExists(t, filepath.Join(lib.versionDir(v[0]), "site", "index.html"))
}

func TestFreeUpSpaceLeavesBusyAppsAlone(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0")
	// A launch of the oldest version that hasn't ended, as another process
	// would see it.
	id, err := lib.store.StartSession(ctx, store.Session{AppID: textbookID, VersionID: v[0].ID, StartedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := lib.Reclaimable(ctx)
	assertCleanup(t, plan, err)
	if err := lib.store.EndSession(ctx, id, time.Now(), nil, store.EndStopped, ""); err != nil {
		t.Fatal(err)
	}

	if _, err := lib.Launch(ctx, textbookID); err != nil {
		t.Fatal(err)
	}
	done, err := lib.FreeUpSpace(ctx)
	assertCleanup(t, done, err)
	assertExists(t, lib.versionDir(v[0]))
}

// The update being set up stays, whether it's still going or failed.
func TestFreeUpSpaceKeepsTheIncomingVersion(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	importGame := func(version, setup string) {
		t.Helper()
		src := helperApp(t, "native", "", setup)
		renameVersion(t, src, version)
		if _, err := lib.Import(ctx, src); err != nil {
			t.Fatal(err)
		}
	}
	for _, version := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		importGame(version, "exit 0")
		waitForSetup(t, lib, gameID)
	}
	importGame("1.3.0", "exit 3")
	waitForSetup(t, lib, gameID)
	plan, err := lib.Reclaimable(ctx)
	assertCleanup(t, plan, err, "version: Game 1.0.0")

	importGame("1.4.0", slowSetup)
	plan, err = lib.Reclaimable(ctx)
	assertCleanup(t, plan, err) // the app is busy
}

// Two versions recorded against one folder, as before Cubby checked for that:
// removing one must not take the other's files.
func TestFreeUpSpaceKeepsASharedFolder(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0", "1.1.0", "1.2.0")
	if err := lib.store.Reinstalled(ctx, v[0].ID, filepath.Base(lib.versionDir(v[2])), store.SetupReady); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(lib.versionDir(v[0])); err != nil {
		t.Fatal(err)
	}
	done, err := lib.FreeUpSpace(ctx)
	assertCleanup(t, done, err, "version: Interactive Textbook 1.0.0")
	assertExists(t, filepath.Join(lib.versionDir(v[2]), "site", "index.html"))
}

func TestFreeUpSpaceRemovesOldLogsAndLeftovers(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	v := importTextbook(t, lib, "1.0.0")
	logs := lib.layout.Logs(textbookID)
	old := time.Now().Add(-logMaxAge - time.Hour)
	log := func(name string, modified time.Time) string {
		t.Helper()
		path := filepath.Join(logs, name)
		write(t, path, "output")
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatal(err)
		}
		return path
	}
	oldLaunch := log("20260101T000000.000Z-launch.log", old)
	newest := log("20260102T000000.000Z-launch.log", old) // old, but the app page links to it
	onlySetup := log("20260101T000000.000Z-setup.log", old)
	notes := log("notes.txt", old)

	appDir := lib.layout.App(textbookID)
	halfImport := filepath.Join(appDir, ".import-123", "files")
	orphan := filepath.Join(appDir, "0.9.0+abcdef0")
	unknown := filepath.Join(appDir, "my-notes")
	for _, dir := range []string{halfImport, orphan, unknown} {
		write(t, filepath.Join(dir, "file"), "x")
	}
	stranger := filepath.Join(lib.layout.App("dev.john.stranger"), "1.0.0+abcdef0")
	write(t, filepath.Join(stranger, "file"), "x")

	done, err := lib.FreeUpSpace(ctx)
	assertCleanup(t, done, err, "log: Interactive Textbook's launch log from "+old.Format(time.DateOnly),
		"leftover: leftovers of Interactive Textbook", "leftover: leftovers of Interactive Textbook")
	for _, path := range []string{oldLaunch, filepath.Dir(halfImport), orphan} {
		assertGone(t, path)
	}
	for _, path := range []string{newest, onlySetup, notes, unknown, stranger, lib.versionDir(v[0])} {
		assertExists(t, path)
	}
}

func TestFreeUpSpaceRemovesUnusedToolchains(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	// Apps as they'd be recorded, without downloading anything.
	install := func(id, version, runtime string) store.Version {
		t.Helper()
		v, _, err := lib.store.RecordImport(ctx, id, store.Version{AppID: id, Version: version, ContentHash: "abcdef0123",
			Source: store.SourceFolder, SourcePath: "/src", ImportedAt: time.Now(), SetupStatus: store.SetupReady})
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(lib.versionDir(v), "cubby.toml"), fmt.Sprintf("schema = 1\n[app]\nid = %q\nname = %q\nversion = %q\n"+
			"[runtime]\n%s\n[launch]\ntype = \"web-server\"\nrun = \"start\"\n", id, id, version, runtime))
		time.Sleep(2 * time.Millisecond) // so import times order the versions
		return v
	}
	install("dev.john.web", "1.0.0", "kind = \"node\"\nversion = \"18\"") // dropped, so its Node goes too
	install("dev.john.web", "1.1.0", "kind = \"node\"\nversion = \"20\"") // previous
	install("dev.john.web", "1.2.0", "kind = \"node\"\nversion = \"24\"") // current
	install("dev.john.py", "1.0.0", "kind = \"python\"\nversion = \"3.12\"\ntools = { node = \"22\" }")

	tools := lib.layout.Toolchains()
	keep := []string{"node/20.18.1", "node/24.22.2", "node/24.10.0", "node/22.1.0", "node/.download-1",
		"python/cpython-3.12.9-macos-aarch64-none", "python/cpython-3.12-macos-aarch64-none", "python/.temp", "python/mystery",
		"uv/" + toolchain.UVVersion, "cache/npm"}
	drop := []string{"node/18.20.4", "node/2.0.0", "python/cpython-3.1.0-macos-aarch64-none",
		"python/cpython-3.13.0rc1-macos-aarch64-none", "uv/0.1.0"}
	for _, dir := range slices.Concat(keep, drop) {
		write(t, filepath.Join(tools, filepath.FromSlash(dir), "bin"), "binary")
	}
	want := []string{"version: dev.john.web 1.0.0"}
	for _, dir := range drop {
		kind, name, _ := strings.Cut(dir, "/")
		kind = map[string]string{"node": "Node", "python": "Python", "uv": "uv"}[kind]
		want = append(want, "toolchain: "+kind+" "+name)
	}

	done, err := lib.FreeUpSpace(ctx)
	assertCleanup(t, done, err, want...)
	for _, dir := range keep {
		assertExists(t, filepath.Join(tools, filepath.FromSlash(dir)))
	}
	for _, dir := range drop {
		assertGone(t, filepath.Join(tools, filepath.FromSlash(dir)))
	}

	// Without knowing what every version needs, toolchains all stay.
	broken := install("dev.john.broken", "1.0.0", "kind = \"static\"")
	write(t, filepath.Join(lib.versionDir(broken), "cubby.toml"), "not toml at all [")
	lib.manifests.Delete(lib.versionDir(broken))
	write(t, filepath.Join(tools, "node", "18.20.4", "bin"), "binary")
	done, err = lib.FreeUpSpace(ctx)
	assertCleanup(t, done, err)
}
