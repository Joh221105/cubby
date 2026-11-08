package library

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/proc"
	"github.com/Joh221105/cubby/internal/store"
)

// With helperEnv set, the test binary acts as a native app instead of
// running tests: it records the environment Cubby gave it, then keeps running.
const helperEnv = "CUBBY_LIBRARY_TEST_HELPER"

func TestMain(m *testing.M) {
	mode := os.Getenv(helperEnv)
	// A version's own [launch.env] can pick another mode (manifests can't
	// set CUBBY_ variables), so two versions of one app can behave differently.
	if override := os.Getenv("GAME_MODE"); mode != "" && override != "" {
		mode = override
	}
	switch mode {
	case "":
		os.Exit(m.Run())
	case "crash": // complains on stderr, then fails
		for i := 1; i <= 60; i++ {
			fmt.Fprintf(os.Stderr, "line %d\n", i)
		}
		fmt.Fprint(os.Stderr, "Error: out of cheese")
		os.Exit(2)
	case "quit": // exits cleanly at once
		os.Exit(0)
	case "tree": // starts a child of its own, then keeps running
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), helperEnv+"=native")
		if err := child.Start(); err != nil {
			os.Exit(1)
		}
		time.Sleep(time.Hour)
	case "server": // answers every request with $GREETING
		err := http.ListenAndServe("127.0.0.1:"+os.Getenv("CUBBY_PORT"), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, os.Getenv("GREETING"))
		}))
		panic(err)
	default: // records the environment Cubby gave it, then keeps running
		env := strings.Join([]string{os.Getenv("CUBBY_APP_ID"), os.Getenv("CUBBY_DATA_DIR"), os.Getenv("CUBBY_PORT")}, "\n")
		if err := os.WriteFile(filepath.Join(os.Getenv("CUBBY_DATA_DIR"), "env.txt"), []byte(env), 0o644); err != nil {
			os.Exit(1)
		}
		time.Sleep(time.Hour)
	}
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

	cli := newAppFolder(t, map[string]string{"cubby.toml": `schema = 1
[app]
id = "dev.john.notes"
name = "Notes"
version = "1.0.0"
[runtime]
kind = "python"
version = "3.12"
[launch]
type = "cli"
run = "python -m notes"
`})
	if _, err := lib.Import(ctx, cli); err == nil || !strings.Contains(err.Error(), "can't be added yet") {
		t.Errorf("cli app: Import() error = %v, want one saying it can't be added yet", err)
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

// nativeApp creates a native window app whose executable is this test binary.
func nativeApp(t *testing.T) string {
	return helperApp(t, "native", "", "")
}

// helperApp creates a native app, with ID dev.john.game, whose executable is
// this test binary running in the given helper mode. extraLaunch and setup
// are added to [launch] and [setup].
func helperApp(t *testing.T, mode, extraLaunch, setup string) string {
	t.Helper()
	exe := "game"
	if runtime.GOOS == "windows" {
		exe = "game.exe"
	}
	launchType := "window"
	if mode == "server" {
		launchType = "web-server"
	}
	manifest := `schema = 1
[app]
id = "dev.john.game"
name = "Game"
version = "1.0.0"
[runtime]
kind = "native"
[launch]
type = "` + launchType + `"
run = "` + exe + `"
` + extraLaunch + "\n"
	if setup != "" {
		manifest += "[setup]\nrun = " + strconv.Quote(setup) + "\n"
	}
	src := newAppFolder(t, map[string]string{"cubby.toml": manifest})
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	copyFile(t, self, filepath.Join(src, exe))
	t.Setenv(helperEnv, mode) // inherited by the app, which is this binary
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
	app, err := lib.App(context.Background(), id)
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

func TestSetupRunsInTheBackground(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	result, err := lib.Import(ctx, helperApp(t, "native", "", "echo built> built.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if result.App.Status != StatusInstalling {
		t.Errorf("status right after import = %q, want installing", result.App.Status)
	}
	waitForSetup(t, lib, "dev.john.game")
	assertStatus(t, lib, "dev.john.game", StatusReady)

	a, err := lib.store.App(ctx, "dev.john.game")
	if err != nil {
		t.Fatal(err)
	}
	if out := strings.TrimSpace(readFile(t, filepath.Join(lib.versionDir(a.Current), "built.txt"))); out != "built" {
		t.Errorf("setup output = %q, want the file setup wrote in the version folder", out)
	}
	if logs, _ := filepath.Glob(filepath.Join(lib.layout.Logs("dev.john.game"), "*-setup.log")); len(logs) != 1 {
		t.Errorf("setup logs = %v, want one", logs)
	}
}

func TestFailedSetupBlocksLaunchUntilRetried(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, helperApp(t, "native", "", "exit 3")); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, "dev.john.game")
	assertStatus(t, lib, "dev.john.game", StatusSetupFailed)

	if _, err := lib.Launch(ctx, "dev.john.game"); err == nil || !strings.Contains(err.Error(), "setup failed") {
		t.Errorf("Launch() error = %v, want one about the failed setup", err)
	}
	if err := lib.RetrySetup(ctx, "dev.john.game"); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, "dev.john.game")
	assertStatus(t, lib, "dev.john.game", StatusSetupFailed) // the command still fails
	if err := lib.RetrySetup(ctx, "dev.john.textbook"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("RetrySetup() of a missing app = %v, want ErrNotFound", err)
	}
}

func TestLaunchWaitsForAWebServer(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	src := helperApp(t, "server", `env = { GREETING = "hello from $CUBBY_APP_ID" }`, "")
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}

	launched, err := lib.Launch(ctx, "dev.john.game")
	if err != nil {
		t.Fatal(err)
	}
	assertStatus(t, lib, "dev.john.game", StatusRunning) // Launch returns once it answers
	if body := get(t, launched.URL); body != "hello from dev.john.game" {
		t.Errorf("GET %s = %q, want the greeting with $CUBBY_APP_ID filled in", launched.URL, body)
	}
}

func TestLaunchGivesUpOnAServerThatNeverAnswers(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	// The "native" helper never listens, as if it ignored $CUBBY_PORT.
	src := helperApp(t, "native", "", "")
	write(t, filepath.Join(src, "cubby.toml"), strings.Replace(
		strings.Replace(readFile(t, filepath.Join(src, "cubby.toml")), `type = "window"`, `type = "web-server"`, 1),
		"[launch]\n", "[launch]\nready = { timeout_secs = 1 }\n", 1))
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}

	_, err := lib.Launch(ctx, "dev.john.game")
	if err == nil || !strings.Contains(err.Error(), "didn't answer") || !strings.Contains(err.Error(), "$CUBBY_PORT") {
		t.Fatalf("Launch() error = %v, want a readiness timeout that suggests the fix", err)
	}
	// It never got going, so it counts as a crash, with its log to look at.
	eventually(t, func() bool { return statusOf(t, lib, "dev.john.game") == StatusCrashed }, "the app to be stopped")
}

// Real toolchains, for CI and manual checks: CUBBY_NETWORK_TESTS=1.
func TestRealNodeApp(t *testing.T) {
	if os.Getenv("CUBBY_NETWORK_TESTS") == "" {
		t.Skip("set CUBBY_NETWORK_TESTS=1 to download real toolchains")
	}
	ctx := context.Background()
	lib, _ := openLibrary(t)
	src := newAppFolder(t, map[string]string{
		"cubby.toml": `schema = 1
[app]
id = "dev.john.hello"
name = "Hello"
version = "1.0.0"
[runtime]
kind = "node"
version = "24"
[setup]
run = "node --version"
[launch]
type = "web-server"
run = "node server.js"
env = { PORT = "$CUBBY_PORT" }
`,
		"server.js": `require("http").createServer((_, res) => res.end("hello from node " + process.version)).listen(process.env.PORT);`,
	})
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, "dev.john.hello")
	assertStatus(t, lib, "dev.john.hello", StatusReady)

	launched, err := lib.Launch(ctx, "dev.john.hello")
	if err != nil {
		t.Fatal(err)
	}
	if body := get(t, launched.URL); !strings.HasPrefix(body, "hello from node v24.") {
		t.Errorf("GET = %q, want Cubby's Node 24 to answer", body)
	}
}

// waitForSetup waits until the app's setup has finished, either way.
func waitForSetup(t *testing.T, lib *Library, id string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Minute) // real toolchain downloads can be slow
	for {
		lib.mu.Lock()
		busy := len(lib.settingUp) > 0
		lib.mu.Unlock()
		if !busy && statusOf(t, lib, id) != StatusInstalling {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("setup of %s didn't finish", id)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestLaunchesAreRecorded(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "hi"})
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	if app, _ := lib.App(ctx, "dev.john.textbook"); app.LastLaunchedAt != nil || app.LastExit != nil {
		t.Errorf("never-launched app = %+v, want no launch history", app)
	}

	if _, err := lib.Launch(ctx, "dev.john.textbook"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if err := lib.Stop("dev.john.textbook"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { app, _ := lib.App(ctx, "dev.john.textbook"); return app.LastExit != nil }, "the launch to be recorded")
	app, err := lib.App(ctx, "dev.john.textbook")
	if err != nil {
		t.Fatal(err)
	}
	if app.LastLaunchedAt == nil || app.LastExit.Reason != store.EndStopped || app.PlayTimeMs <= 0 || app.Status != StatusReady {
		t.Errorf("app after a launch = %+v, last exit %+v; want a stopped launch with play time", app, *app.LastExit)
	}
}

func TestCrashesKeepTheEndOfStderr(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, helperApp(t, "crash", "", "")); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Launch(ctx, "dev.john.game"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return statusOf(t, lib, "dev.john.game") == StatusCrashed }, "the crash to be recorded")

	app, err := lib.App(ctx, "dev.john.game")
	if err != nil {
		t.Fatal(err)
	}
	exit := app.LastExit
	if exit == nil || exit.Reason != store.EndCrashed || exit.ExitCode == nil || *exit.ExitCode != 2 {
		t.Fatalf("last exit = %+v, want a crash with exit code 2", exit)
	}
	lines := strings.Split(exit.StderrTail, "\n")
	if len(lines) != stderrTailLines || lines[len(lines)-1] != "Error: out of cheese" || lines[0] != "line 12" {
		t.Errorf("stderr tail = %d lines from %q to %q, want the last %d", len(lines), lines[0], lines[len(lines)-1], stderrTailLines)
	}
	if app.LogPath == "" {
		t.Error("LogPath is empty")
	}

	// A crashed app can be launched again.
	if _, err := lib.Launch(ctx, "dev.john.game"); err != nil {
		t.Errorf("Launch() after a crash = %v", err)
	}
}

func TestQuittingNormallyIsNotACrash(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, helperApp(t, "quit", "", "")); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Launch(ctx, "dev.john.game"); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { app, _ := lib.App(ctx, "dev.john.game"); return app.LastExit != nil }, "the exit to be recorded")
	if app, _ := lib.App(ctx, "dev.john.game"); app.LastExit.Reason != store.EndExited || app.Status != StatusReady {
		t.Errorf("app = %+v, last exit %+v; want a normal exit", app, *app.LastExit)
	}
}

// After a hard quit, the next start ends the apps Cubby left running and
// closes their sessions as lost.
func TestOpenCleansUpAfterAHardQuit(t *testing.T) {
	ctx := context.Background()
	l := layout.Layout{Root: t.TempDir()}

	// What a crashed Cubby leaves behind: a running app and an open session.
	db, err := store.Open(ctx, l.Database())
	if err != nil {
		t.Fatal(err)
	}
	v, _, err := db.RecordImport(ctx, "Game", store.Version{AppID: "dev.john.game", Version: "1.0.0", ContentHash: "abcdefg",
		Source: store.SourceFolder, SourcePath: "/src", ImportedAt: time.Now(), SetupStatus: store.SetupReady})
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	leftover := exec.Command(self)
	leftover.Env = append(os.Environ(), helperEnv+"=native", "CUBBY_DATA_DIR="+t.TempDir())
	group, err := proc.Start(leftover)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = group.Stop() }) // in case the test fails before Open kills it
	if _, err := db.StartSession(ctx, store.Session{AppID: v.AppID, VersionID: v.ID, PID: group.Pid(),
		StartedAt: time.Now(), ProcessStartedAt: group.StartedAt()}); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	lib, err := Open(ctx, l, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	select {
	case <-group.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the leftover app is still running")
	}
	last, err := lib.store.LastSessions(ctx)
	if err != nil || last[v.AppID].EndReason != store.EndLost {
		t.Errorf("leftover session = %+v, %v; want it closed as lost", last[v.AppID], err)
	}
}

func TestAppsKeepTheirPortAcrossLaunches(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "hi"})
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	launchURL := func() string {
		t.Helper()
		launched, err := lib.Launch(ctx, "dev.john.textbook")
		if err != nil {
			t.Fatal(err)
		}
		if launched.Open != "window" {
			t.Errorf("Open = %q, want web apps to open in a window by default", launched.Open)
		}
		if err := lib.Stop("dev.john.textbook"); err != nil {
			t.Fatal(err)
		}
		eventually(t, func() bool { return !lib.IsRunning("dev.john.textbook") }, "the app to stop")
		return launched.URL
	}
	first, second := launchURL(), launchURL()
	want := fmt.Sprintf(":%d/", preferredPort("dev.john.textbook"))
	if first != second || !strings.HasSuffix(first, want) {
		t.Errorf("URLs = %s then %s, want the preferred port %s both times", first, second, want)
	}

	// With its port taken, the app still launches, on another port.
	taken, err := net.Listen("tcp", "127.0.0.1"+strings.TrimSuffix(want, "/"))
	if err != nil {
		t.Skipf("couldn't occupy the preferred port: %v", err)
	}
	defer taken.Close() //nolint:errcheck // test cleanup
	if third := launchURL(); third == first {
		t.Errorf("launched on the taken port %s", third)
	}
}
