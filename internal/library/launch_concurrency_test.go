package library

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/store"
)

const nodeManifest = `schema = 1
[app]
id = "dev.john.slow"
name = "Slow"
version = "1.0.0"
[runtime]
kind = "node"
version = "24"
[launch]
type = "web-server"
run = "node server.js"
`

// slowLaunch imports a Node app into lib, marks it set up, and launches it
// with a Node download that hangs. It returns once the launch is waiting for
// the download, with the launch's eventual error. The download stays stuck
// until the launch gives up.
func slowLaunch(t *testing.T, lib *Library) <-chan error {
	t.Helper()
	ctx := context.Background()
	asked := make(chan struct{}, 1)
	var hang sync.Mutex
	hanging := false
	dist := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hang.Lock()
		stuck := hanging
		hang.Unlock()
		if !stuck {
			http.Error(w, "no Node here", http.StatusInternalServerError) // setup fails at once
			return
		}
		asked <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-time.After(20 * time.Second): // in case the launch can't be canceled
		}
	}))
	t.Cleanup(dist.Close)
	lib.tools.NodeDist = dist.URL

	if _, err := lib.Import(ctx, newAppFolder(t, map[string]string{"cubby.toml": nodeManifest})); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, "dev.john.slow")
	a, err := lib.store.App(ctx, "dev.john.slow")
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.store.SetSetupStatus(ctx, a.Current.ID, store.SetupReady); err != nil {
		t.Fatal(err)
	}
	hang.Lock()
	hanging = true
	hang.Unlock()

	launched := make(chan error, 1)
	go func() {
		_, err := lib.Launch(ctx, "dev.john.slow")
		launched <- err
	}()
	select {
	case <-asked:
	case err := <-launched:
		t.Fatalf("Launch() = %v before it needed Node", err)
	}
	return launched
}

// within fails the test if f takes longer than a couple of seconds.
func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		f()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("%s is blocked by a slow launch", what)
	}
}

// One app's slow launch doesn't hold up the rest of the library, and Stop
// ends it.
func TestASlowLaunchBlocksNothingElse(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "hi"})); err != nil {
		t.Fatal(err)
	}
	launched := slowLaunch(t, lib)

	within(t, "RunningCount", func() { lib.RunningCount() })
	within(t, "listing apps", func() {
		if _, err := lib.Apps(ctx); err != nil {
			t.Error(err)
		}
	})
	within(t, "launching another app", func() {
		if _, err := lib.Launch(ctx, "dev.john.textbook"); err != nil {
			t.Error(err)
		}
	})
	within(t, "stopping another app", func() {
		if err := lib.Stop("dev.john.textbook"); err != nil {
			t.Error(err)
		}
	})

	assertStatus(t, lib, "dev.john.slow", StatusStarting)
	within(t, "stopping the app itself", func() {
		if err := lib.Stop("dev.john.slow"); err != nil {
			t.Error(err)
		}
	})
	if err := <-launched; !errors.Is(err, ErrStopped) {
		t.Errorf("Launch() error = %v, want ErrStopped", err)
	}
	if lib.IsRunning("dev.john.slow") {
		t.Error("the app still counts as running")
	}
	assertStatus(t, lib, "dev.john.slow", StatusReady)
}

// While an app's launch is being prepared, launching it again waits for that
// launch, its version can't change, and giving up waiting works.
func TestLaunchingAnAppThatsBeingPrepared(t *testing.T) {
	lib, _ := openLibrary(t)
	first := slowLaunch(t, lib)
	if !lib.busy("dev.john.slow", nil) {
		t.Error("an app being prepared doesn't count as busy")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	within(t, "launching again", func() {
		if _, err := lib.Launch(ctx, "dev.john.slow"); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("second Launch() error = %v, want the deadline", err)
		}
	})
	if err := lib.Stop("dev.john.slow"); err != nil {
		t.Fatal(err)
	}
	if err := <-first; !errors.Is(err, ErrStopped) {
		t.Errorf("first Launch() error = %v, want ErrStopped", err)
	}
}

// Quitting Cubby abandons launches that are still being prepared, and starts
// no new ones.
func TestCloseAbandonsASlowLaunch(t *testing.T) {
	lib, err := Open(context.Background(), layout.Layout{Root: t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	launched := slowLaunch(t, lib)
	within(t, "Close", func() {
		if err := lib.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := <-launched; !errors.Is(err, ErrStopped) {
		t.Errorf("Launch() error = %v, want ErrStopped", err)
	}
	if _, err := lib.Launch(context.Background(), "dev.john.slow"); err == nil {
		t.Error("Launch() succeeded after Close")
	}
}

// Launching, stopping, and listing from many goroutines at once never runs
// an app twice, and leaves nothing running or unrecorded.
func TestConcurrentLaunchesAndStops(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "hi"})); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Import(ctx, helperApp(t, "server", "", "")); err != nil {
		t.Fatal(err)
	}
	ids := []string{"dev.john.textbook", "dev.john.game"}

	var wg sync.WaitGroup
	for worker := range 6 {
		wg.Go(func() {
			id := ids[worker%len(ids)]
			for range 6 {
				// A launch may be stopped by another goroutine, whether
				// before it's ready or just as its server answers.
				if _, err := lib.Launch(ctx, id); err != nil && !errors.Is(err, ErrStopped) {
					t.Errorf("Launch(%s) = %v", id, err)
				}
				if _, err := lib.Apps(ctx); err != nil {
					t.Error(err)
				}
				if err := lib.Stop(id); err != nil {
					t.Errorf("Stop(%s) = %v", id, err)
				}
			}
		})
	}
	wg.Wait()
	for _, id := range ids {
		if err := lib.Stop(id); err != nil {
			t.Error(err)
		}
		if exit := waitForExit(t, lib, id); exit.Reason != store.EndStopped {
			t.Errorf("%s's last exit = %+v, want a stop", id, exit)
		}
	}
	lib.watchers.Wait()
	if open, err := lib.store.OpenSessions(ctx); err != nil || len(open) != 0 {
		t.Errorf("open sessions = %+v, %v; want none", open, err)
	}
}

// Two launches at once start the app once.
func TestSimultaneousLaunchesStartOneInstance(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "hi"})); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var started int
	urls := map[string]bool{}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			launched, err := lib.Launch(ctx, "dev.john.textbook")
			if err != nil {
				t.Error(err)
			}
			mu.Lock()
			defer mu.Unlock()
			urls[launched.URL] = true
			if !launched.AlreadyRunning {
				started++
			}
		})
	}
	wg.Wait()
	if started != 1 || len(urls) != 1 {
		t.Errorf("%d launches started the app, at %v; want one", started, urls)
	}
}
