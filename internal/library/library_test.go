package library

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/layout"
)

// With helperEnv set, the test binary acts as a native app instead of
// running tests: it records the environment Cubby gave it, then keeps running.
const helperEnv = "CUBBY_LIBRARY_TEST_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) == "" {
		os.Exit(m.Run())
	}
	env := strings.Join([]string{os.Getenv("CUBBY_APP_ID"), os.Getenv("CUBBY_DATA_DIR"), os.Getenv("CUBBY_PORT")}, "\n")
	if err := os.WriteFile(filepath.Join(os.Getenv("CUBBY_DATA_DIR"), "env.txt"), []byte(env), 0o644); err != nil {
		os.Exit(1)
	}
	time.Sleep(time.Hour)
}

const textbookManifest = `schema = 1

[app]
id = "dev.john.textbook"
name = "Interactive Textbook"
version = "1.0.0"
summary = "Chapters with live, editable examples"
network = "none"
tags = ["learning"]

[runtime]
kind = "static"

[launch]
type = "static-site"
root = "site"
`

func TestImportInstallsAVersion(t *testing.T) {
	ctx := context.Background()
	lib, changes := openLibrary(t)
	src := newAppFolder(t, map[string]string{
		"cubby.toml":      textbookManifest,
		"site/index.html": "<h1>Chapter 1</h1>",
		".git/HEAD":       "ref",
	})

	result, err := lib.Import(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	app := result.App
	if app == nil || result.Unchanged {
		t.Fatalf("Import() = %+v, want a new app", result)
	}
	want := App{
		ID: "dev.john.textbook", Name: "Interactive Textbook", Version: "1.0.0",
		Summary: "Chapters with live, editable examples", Runtime: "static", Status: StatusReady,
		Collections: []string{"learning"}, Network: "none",
	}
	if app.ID != want.ID || app.Name != want.Name || app.Version != want.Version || app.Summary != want.Summary ||
		app.Runtime != want.Runtime || app.Status != want.Status || app.Network != want.Network ||
		len(app.Collections) != 1 || app.Collections[0] != "learning" || app.Source.Kind != "folder" {
		t.Errorf("imported app = %+v, want %+v from a folder", *app, want)
	}
	if changes.Load() == 0 {
		t.Error("Import didn't report a change")
	}

	// The installed copy has the app's files but not excluded ones.
	versions, err := os.ReadDir(lib.layout.App(app.ID))
	if err != nil || len(versions) != 1 || !strings.HasPrefix(versions[0].Name(), "1.0.0+") {
		t.Fatalf("installed versions = %v, %v; want one 1.0.0+<hash> folder", versions, err)
	}
	installed := filepath.Join(lib.layout.App(app.ID), versions[0].Name())
	if _, err := os.Stat(filepath.Join(installed, "site", "index.html")); err != nil {
		t.Errorf("installed copy is missing site/index.html: %v", err)
	}
	if _, err := os.Stat(filepath.Join(installed, ".git")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("installed copy includes .git (err %v)", err)
	}

	// Unchanged code is a no-op; changed code is a new version.
	again, err := lib.Import(ctx, src)
	if err != nil || !again.Unchanged {
		t.Errorf("re-import = %+v, %v; want unchanged", again, err)
	}
	write(t, filepath.Join(src, "site", "index.html"), "<h1>Chapter 1, revised</h1>")
	if changed, err := lib.Import(ctx, src); err != nil || changed.Unchanged {
		t.Errorf("import after an edit = %+v, %v; want a new version", changed, err)
	}
	if versions, _ := os.ReadDir(lib.layout.App(app.ID)); len(versions) != 2 {
		t.Errorf("installed versions = %d, want 2 (the previous one is kept)", len(versions))
	}
}

func TestImportRejects(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)

	invalid := newAppFolder(t, map[string]string{"cubby.toml": strings.Replace(textbookManifest, `"dev.john.textbook"`, `"Textbook"`, 1)})
	result, err := lib.Import(ctx, invalid)
	if !errors.Is(err, ErrInvalidManifest) || len(result.Diagnostics) == 0 || result.App != nil {
		t.Errorf("invalid manifest: Import() = %+v, %v; want ErrInvalidManifest with diagnostics", result, err)
	}

	python := newAppFolder(t, map[string]string{"cubby.toml": `schema = 1
[app]
id = "dev.john.dash"
name = "Dash"
version = "1.0.0"
[runtime]
kind = "python"
version = "3.12"
[launch]
type = "web-server"
run = "python app.py"
`})
	if _, err := lib.Import(ctx, python); err == nil || !strings.Contains(err.Error(), "can't be added yet") {
		t.Errorf("python app: Import() error = %v, want one saying it can't be added yet", err)
	}

	if _, err := lib.Import(ctx, t.TempDir()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("folder without a manifest: Import() error = %v, want not-exist", err)
	}
}

func TestLaunchServesAStaticSite(t *testing.T) {
	ctx := context.Background()
	lib, changes := openLibrary(t)
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "<h1>Chapter 1</h1>"})
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}

	beforeLaunch := changes.Load()
	launched, err := lib.Launch(ctx, "dev.john.textbook")
	if err != nil {
		t.Fatal(err)
	}
	if changes.Load() == beforeLaunch {
		t.Error("Launch didn't report a change")
	}
	if body := get(t, launched.URL); body != "<h1>Chapter 1</h1>" {
		t.Errorf("GET %s = %q, want the app's index page", launched.URL, body)
	}
	assertStatus(t, lib, "dev.john.textbook", StatusRunning)

	// One instance at a time: launching again returns the same server.
	again, err := lib.Launch(ctx, "dev.john.textbook")
	if err != nil || !again.AlreadyRunning || again.URL != launched.URL {
		t.Errorf("second Launch() = %+v, %v; want the running instance", again, err)
	}

	before := changes.Load()
	if err := lib.Stop("dev.john.textbook"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return changes.Load() > before }, "Stop to report a change")
	assertStatus(t, lib, "dev.john.textbook", StatusReady)
	if err := lib.Stop("dev.john.textbook"); err != nil {
		t.Errorf("Stop() on a stopped app = %v, want nil", err)
	}
}

func TestLaunchRunsANativeApp(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	src := nativeApp(t)
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}

	launched, err := lib.Launch(ctx, "dev.john.game")
	if err != nil {
		t.Fatal(err)
	}
	if launched.URL != "" {
		t.Errorf("Launch() URL = %q, want none for a window app", launched.URL)
	}
	assertStatus(t, lib, "dev.john.game", StatusRunning)

	// The app got its ID, its data folder, and a port.
	envFile := filepath.Join(lib.layout.Data("dev.john.game"), "env.txt")
	eventually(t, func() bool { _, err := os.Stat(envFile); return err == nil }, "the app to start")
	env := strings.Split(readFile(t, envFile), "\n")
	if len(env) != 3 || env[0] != "dev.john.game" || env[1] != lib.layout.Data("dev.john.game") || env[2] == "" {
		t.Errorf("app environment = %q, want its ID, data folder, and a port", env)
	}

	if err := lib.Stop("dev.john.game"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return statusOf(t, lib, "dev.john.game") == StatusReady }, "the app to stop")
	if logs, err := os.ReadDir(lib.layout.Logs("dev.john.game")); err != nil || len(logs) != 1 {
		t.Errorf("log files = %v, %v; want one for the launch", logs, err)
	}
}

func TestCloseStopsRunningApps(t *testing.T) {
	ctx := context.Background()
	lib, err := Open(ctx, layout.Layout{Root: t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "hi"})
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	launched, err := lib.Launch(ctx, "dev.john.textbook")
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := http.Get(launched.URL); err == nil {
		t.Error("the app's server still answers after Close")
	}
}

func TestExecutableFindsTheBundleExecutable(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "Serve.app", "Contents", "Info.plist"), `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>serve-bin</string></dict></plist>`)
	got, err := executable(dir, "Serve.app")
	if want := filepath.Join(dir, "Serve.app", "Contents", "MacOS", "serve-bin"); err != nil || got != want {
		t.Errorf("executable(Serve.app) = %q, %v; want %q", got, err, want)
	}
	if got, err := executable(dir, "bin/serve.exe"); err != nil || got != filepath.Join(dir, "bin", "serve.exe") {
		t.Errorf("executable(bin/serve.exe) = %q, %v", got, err)
	}
	write(t, filepath.Join(dir, "Empty.app", "Contents", "Info.plist"), `<plist version="1.0"><dict></dict></plist>`)
	if _, err := executable(dir, "Empty.app"); err == nil {
		t.Error("executable(Empty.app) succeeded without CFBundleExecutable")
	}
}

// nativeApp creates a native app whose executable is this test binary.
func nativeApp(t *testing.T) string {
	t.Helper()
	exe := "game"
	if runtime.GOOS == "windows" {
		exe = "game.exe"
	}
	src := newAppFolder(t, map[string]string{"cubby.toml": `schema = 1
[app]
id = "dev.john.game"
name = "Game"
version = "1.0.0"
[runtime]
kind = "native"
[launch]
type = "window"
run = "` + exe + `"
`})
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	copyFile(t, self, filepath.Join(src, exe))
	t.Setenv(helperEnv, "1") // inherited by the app, which is this binary
	return src
}

func openLibrary(t *testing.T) (*Library, *atomic.Int64) {
	t.Helper()
	var changes atomic.Int64
	lib, err := Open(context.Background(), layout.Layout{Root: t.TempDir()}, func() { changes.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := lib.Close(); err != nil {
			t.Error(err)
		}
	})
	return lib, &changes
}

func assertStatus(t *testing.T, lib *Library, id string, want Status) {
	t.Helper()
	if got := statusOf(t, lib, id); got != want {
		t.Errorf("%s status = %q, want %q", id, got, want)
	}
}

func statusOf(t *testing.T, lib *Library, id string) Status {
	t.Helper()
	app, err := lib.app(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return app.Status
}

func eventually(t *testing.T, ok func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func newAppFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), content)
	}
	return dir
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

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

func get(t *testing.T, url string) string {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close() //nolint:errcheck // test helper
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}
