package library

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/store"
)

// init adds helper modes to the ones TestMain runs, and gives the tests'
// apps ports of their own.
func init() {
	mode := os.Getenv(helperEnv)
	if mode == "" {
		isolatePorts()
	}
	if override := os.Getenv("GAME_MODE"); mode != "" && override != "" {
		mode = override
	}
	dataFile := func(name string) string { return filepath.Join(os.Getenv("CUBBY_DATA_DIR"), name) }
	switch mode {
	case "dump-env": // records its environment, then exits
		if err := os.WriteFile(dataFile("environ.txt"), []byte(strings.Join(os.Environ(), "\n")), 0o644); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	default:
		runPlatformHelper(mode, dataFile)
	}
}

// portSlot holds this process's range of preferred ports until it exits.
var portSlot net.Listener

// productionPorts is where preferred ports are outside tests.
var productionPorts = struct{ base, size int }{preferredPortBase, preferredPortRange}

// isolatePorts moves preferred ports to a range no other test process is
// using, since apps with the same ID would otherwise prefer the same port.
// Each range's first port is never an app's; holding it reserves the range.
func isolatePorts() {
	const base, size, slots = 20000, 500, 40
	for slot := range slots {
		first := base + slot*size
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", first))
		if err != nil {
			continue
		}
		portSlot = l
		preferredPortBase, preferredPortRange = first+1, size-1
		return
	}
}

// Apps keep their port across Cubby updates, so how it's derived mustn't
// change (D-038).
func TestPreferredPortsDontChange(t *testing.T) {
	base, size := preferredPortBase, preferredPortRange
	t.Cleanup(func() { preferredPortBase, preferredPortRange = base, size })
	preferredPortBase, preferredPortRange = productionPorts.base, productionPorts.size
	for id, want := range map[string]int{"dev.john.game": 44793, "dev.john.textbook": 44465} {
		if got := preferredPort(id); got != want {
			t.Errorf("preferredPort(%s) = %d, want %d", id, got, want)
		}
	}
}

// Cubby's GitHub token must not reach the apps it sets up and launches.
func TestAppsDontSeeCubbysGitHubSettings(t *testing.T) {
	t.Setenv("CUBBY_GITHUB_TOKEN", "s3cret-token")
	t.Setenv("CUBBY_GITHUB_CLIENT_ID", "s3cret-client")
	ctx := context.Background()
	lib, _ := openLibrary(t)
	dump := "env > environ.txt"
	if runtime.GOOS == "windows" {
		dump = "set > environ.txt"
	}
	if _, err := lib.Import(ctx, helperApp(t, "dump-env", "", dump)); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, "dev.john.game")
	if _, err := lib.Launch(ctx, "dev.john.game"); err != nil {
		t.Fatal(err)
	}
	waitForExit(t, lib, "dev.john.game")

	a, err := lib.store.App(ctx, "dev.john.game")
	if err != nil {
		t.Fatal(err)
	}
	for what, file := range map[string]string{
		"setup":  filepath.Join(lib.versionDir(a.Current), "environ.txt"),
		"launch": filepath.Join(lib.layout.Data("dev.john.game"), "environ.txt"),
	} {
		// Failures never print the environment: it's the developer's own.
		env := readFile(t, file)
		if strings.Contains(env, "s3cret") || strings.Contains(env, "CUBBY_GITHUB") {
			t.Errorf("%s got Cubby's GitHub settings", what)
		}
		if !strings.Contains(env, helperEnv+"=dump-env") || !strings.Contains(env, "CUBBY_DATA_DIR=") {
			t.Errorf("%s is missing the rest of its environment", what)
		}
	}
}

// waitForExit waits for an app's launch to end, and returns how it did.
func waitForExit(t *testing.T, lib *Library, id string) *Exit {
	t.Helper()
	var exit *Exit
	eventually(t, func() bool {
		app, err := lib.App(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		exit = app.LastExit
		return exit != nil && !lib.IsRunning(id)
	}, "the launch to end")
	return exit
}

// Pressing Stop before a web server answers is a stop, not a crash.
func TestStoppingAStartingAppIsNotACrash(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	// A web server that never listens.
	if _, err := lib.Import(ctx, helperApp(t, "server", `env = { GAME_MODE = "native" }`, "")); err != nil {
		t.Fatal(err)
	}
	for range 5 { // Launch and watch race to notice the exit
		launched := make(chan error, 1)
		go func() {
			_, err := lib.Launch(ctx, "dev.john.game")
			launched <- err
		}()
		eventually(t, func() bool {
			lib.mu.Lock()
			inst := lib.running["dev.john.game"]
			lib.mu.Unlock()
			if inst == nil {
				return false
			}
			<-inst.prepared
			return true
		}, "the app to start")
		assertStatus(t, lib, "dev.john.game", StatusStarting)
		if err := lib.Stop("dev.john.game"); err != nil {
			t.Fatal(err)
		}
		if err := <-launched; !errors.Is(err, ErrStopped) {
			t.Errorf("Launch() error = %v, want ErrStopped", err)
		}
		if exit := waitForExit(t, lib, "dev.john.game"); exit.Reason != store.EndStopped {
			t.Errorf("last exit = %+v, want a stop", exit)
		}
		assertStatus(t, lib, "dev.john.game", StatusReady)
	}
}

// Once an app has failed its readiness check, pressing Stop while Cubby ends
// it doesn't hide that.
func TestEndReason(t *testing.T) {
	for _, tt := range []struct {
		name    string
		inst    *instance
		exitErr error
		want    store.EndReason
	}{
		{"quit", &instance{}, nil, store.EndExited},
		{"crash", &instance{}, errors.New("exit status 1"), store.EndCrashed},
		{"stop", &instance{stopping: true}, errors.New("signal: terminated"), store.EndStopped},
		{"never ready", &instance{failed: true}, nil, store.EndCrashed},
		{"quit before ready", &instance{starting: true}, nil, store.EndCrashed},
		{"stop before ready", &instance{starting: true, stopping: true}, nil, store.EndStopped},
		{"never ready, then stop", &instance{failed: true, stopping: true}, nil, store.EndCrashed},
	} {
		if got := tt.inst.endReason(tt.exitErr); got != tt.want {
			t.Errorf("%s: endReason() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// An answer from another program's server mustn't pass for the app's own.
func TestLaunchRefusesAFixedPortThatsTaken(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	port := serveElse(t, "tcp", "127.0.0.1:0")
	src := helperApp(t, "server", fmt.Sprintf("port = %d\nenv = { GAME_MODE = \"native\" }", port), "")
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}

	_, err := lib.Launch(ctx, "dev.john.game")
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("port %d is already in use", port)) {
		t.Fatalf("Launch() error = %v, want one saying port %d is already in use", err, port)
	}
	app, err := lib.App(ctx, "dev.john.game")
	if err != nil {
		t.Fatal(err)
	}
	if app.Status != StatusReady || app.LastLaunchedAt != nil {
		t.Errorf("app = %+v, want it ready and never started", app)
	}
}

// Another program can hold an app's preferred port without holding
// 127.0.0.1, where Cubby's own check listens.
func TestLaunchAvoidsAPreferredPortThatAnswers(t *testing.T) {
	for _, host := range []string{"::1", "::", "0.0.0.0"} {
		t.Run(host, func(t *testing.T) {
			ctx := context.Background()
			lib, _ := openLibrary(t)
			if _, err := lib.Import(ctx, helperApp(t, "server", `env = { GREETING = "hello" }`, "")); err != nil {
				t.Fatal(err)
			}
			network := "tcp6"
			if host == "0.0.0.0" {
				network = "tcp4"
			}
			port := serveElse(t, network, net.JoinHostPort(host, strconv.Itoa(preferredPort("dev.john.game"))))

			launched, err := lib.Launch(ctx, "dev.john.game")
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(launched.URL, fmt.Sprintf(":%d/", port)) {
				t.Errorf("launched on port %d, which another program answers on", port)
			}
			if body := get(t, launched.URL); body != "hello" {
				t.Errorf("GET %s = %q, want the app's own answer", launched.URL, body)
			}
		})
	}
}

// Two of Cubby's own apps can want the same port before either listens.
func TestRunningAppsDontShareAPort(t *testing.T) {
	lib, _ := openLibrary(t)
	const id = "dev.john.game"
	first, second := &instance{}, &instance{}
	if err := lib.claimPort(first, id, "Game", 0); err != nil {
		t.Fatal(err)
	}
	if first.port != preferredPort(id) {
		t.Skip("another program has the preferred port")
	}
	lib.mu.Lock()
	lib.running[id] = first
	lib.mu.Unlock()
	t.Cleanup(func() {
		lib.mu.Lock()
		delete(lib.running, id) // it never really ran
		lib.mu.Unlock()
	})

	if err := lib.claimPort(second, id, "Other", 0); err != nil || second.port == first.port {
		t.Errorf("second port = %d, %v; want one other than %d", second.port, err, first.port)
	}
	err := lib.claimPort(second, "dev.john.other", "Other", first.port)
	if err == nil || !strings.Contains(err.Error(), "Game") {
		t.Errorf("claiming Game's port: error = %v, want one naming Game", err)
	}
}

// serveElse runs a server that isn't an app's, until the test ends, and
// returns its port.
func serveElse(t *testing.T, network, addr string) int {
	t.Helper()
	l, err := net.Listen(network, addr)
	if err != nil {
		t.Skipf("couldn't listen on %s: %v", addr, err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "someone else")
	})}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return l.Addr().(*net.TCPAddr).Port
}

// What the validator suggests for $CUBBY_DATA_DIR in a command works in this
// platform's shell, with the space macOS puts in its path.
func TestQuotedDataDirWorksInACommand(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Application Support", "Cubby")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd, err := shellRuntime{}.command("", `echo hi> "$CUBBY_DATA_DIR/out.txt"`, map[string]string{"CUBBY_DATA_DIR": dir})
	if err != nil {
		t.Fatal(err)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got := strings.TrimSpace(readFile(t, filepath.Join(dir, "out.txt"))); got != "hi" {
		t.Errorf("out.txt = %q, want hi", got)
	}
}
