package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/store"
)

// init adds helper modes to the ones TestMain runs.
func init() {
	mode := os.Getenv(helperEnv)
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
		{"never ready, then stop", &instance{failed: true, stopping: true}, nil, store.EndCrashed},
	} {
		if got := tt.inst.endReason(tt.exitErr); got != tt.want {
			t.Errorf("%s: endReason() = %q, want %q", tt.name, got, tt.want)
		}
	}
}
