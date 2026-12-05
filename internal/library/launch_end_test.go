package library

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/proc"
	"github.com/Joh221105/cubby/internal/store"
)

// fakeRunner is a runner that ends when the test says.
type fakeRunner struct {
	done chan struct{}
	once sync.Once
}

func newFakeRunner() *fakeRunner { return &fakeRunner{done: make(chan struct{})} }

func (r *fakeRunner) Stop() error {
	r.once.Do(func() { close(r.done) })
	return nil
}
func (r *fakeRunner) Done() <-chan struct{} { return r.done }
func (r *fakeRunner) Err() error            { return nil }

// A launch whose caller gives up just as the app starts is still recorded, so
// the app doesn't run, or its session stay open, unseen.
func TestLaunchIsRecordedWhenItsCallerGivesUp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	lib, _ := openLibrary(t)
	const id = textbookID
	importTextbook(t, lib, "1.0.0")
	a, err := lib.store.App(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	runner := newFakeRunner()
	inst := &instance{runner: runner, versionID: a.Current.ID, cleanup: func() {}, stderr: newTailLines(1)}
	cancel()
	if err := lib.startSession(ctx, id, inst); err != nil {
		t.Fatalf("startSession() = %v", err)
	}
	if inst.sessionID == 0 || inst.runner == nil {
		t.Errorf("session %d, runner %v; want a recorded launch that's still running", inst.sessionID, inst.runner)
	}
	lib.recordEnd(inst, store.EndStopped, nil)
	assertNoOpenSessions(t, lib)
}

// Callers that give up at any point leave no app running or session open.
func TestLaunchesGivenUpOnLeaveNothingOpen(t *testing.T) {
	lib, _ := openLibrary(t)
	const id = textbookID
	importTextbook(t, lib, "1.0.0")
	for range 150 {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(rand.IntN(3000))*time.Microsecond)
		_, _ = lib.Launch(ctx, id) // either way
		cancel()
		if err := lib.Stop(id); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, func() bool { return !lib.IsRunning(id) }, "the last launch to end")
	lib.watchers.Wait()
	assertNoOpenSessions(t, lib)
}

// An answer that comes after the app has exited is someone else's.
func TestReadyNeedsTheAppToBeRunning(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	runner := newFakeRunner()
	inst := &instance{runner: runner, readyURL: srv.URL, readyTimeout: time.Minute, logPath: "launch.log"}
	if err := waitReady(context.Background(), inst); err != nil {
		t.Errorf("waitReady() = %v while the app runs", err)
	}
	if err := runner.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := waitReady(context.Background(), inst); err == nil || !strings.Contains(err.Error(), "exited before it was ready") {
		t.Errorf("waitReady() = %v after the app exited, want that it exited", err)
	}
}

// Play right after Stop starts the app again, rather than handing back the
// one that's ending.
func TestLaunchRightAfterStop(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	const id = textbookID
	importTextbook(t, lib, "1.0.0")
	for i := range 100 {
		launched, err := lib.Launch(ctx, id)
		if err != nil || launched.AlreadyRunning {
			t.Fatalf("launch %d = %+v, %v; want a new instance", i, launched, err)
		}
		if err := lib.Stop(id); err != nil {
			t.Fatal(err)
		}
	}
}

// An app that has exited, or is being ended, is waited for; one that's
// running is handed back.
func TestClaimWaitsOutAnEndingInstance(t *testing.T) {
	for name, end := range map[string]func(*instance){
		"stopping":    func(i *instance) { i.stopping = true },
		"never ready": func(i *instance) { i.failed = true },
		"exited":      func(i *instance) { _ = i.runner.Stop() },
	} {
		t.Run(name, func(t *testing.T) {
			lib, _ := openLibrary(t)
			old := newInstance(func() {})
			old.runner = newFakeRunner()
			close(old.prepared)
			lib.mu.Lock()
			lib.running["app"] = old
			lib.mu.Unlock()
			inst := newInstance(func() {})
			if other, err := lib.claim(context.Background(), "app", inst); err != nil || other != old {
				t.Fatalf("claim() = %v, %v; want the running instance", other, err)
			}

			lib.mu.Lock()
			end(old)
			lib.mu.Unlock()
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			if _, err := lib.claim(ctx, "app", inst); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("claim() = %v, want it to wait", err)
			}
			unregister := func(i *instance) {
				lib.mu.Lock()
				defer lib.mu.Unlock()
				lib.unregister("app", i)
			}
			time.AfterFunc(50*time.Millisecond, func() { unregister(old) })
			if other, err := lib.claim(context.Background(), "app", inst); err != nil || other != nil {
				t.Errorf("claim() = %v, %v; want the app claimed", other, err)
			}
			unregister(inst) // it never ran
		})
	}
}

// stuckRunner is an app that can't be stopped.
type stuckRunner struct{ *fakeRunner }

func (stuckRunner) Stop() error { return errors.New("operation not permitted") }

// An app that couldn't be stopped, and doesn't end, isn't waited for forever.
func TestLaunchGivesUpOnAnAppThatWontEnd(t *testing.T) {
	defer func(old time.Duration) { endingWait = old }(endingWait)
	endingWait = 100 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	lib, _ := openLibrary(t)
	importTextbook(t, lib, "1.0.0")
	runner := newFakeRunner()
	old := newInstance(func() {})
	old.runner = stuckRunner{runner}
	close(old.prepared)
	lib.mu.Lock()
	lib.running[textbookID] = old
	lib.mu.Unlock()
	if err := lib.Stop(textbookID); err == nil {
		t.Fatal("Stop() succeeded")
	}
	start := time.Now()
	for range 2 {
		if _, err := lib.Launch(ctx, textbookID); !errors.Is(err, ErrStillEnding) || errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Launch() = %v, want ErrStillEnding", err)
		}
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %s", took)
	}

	// Once it does end, the app can be launched again.
	lib.mu.Lock()
	lib.unregister(textbookID, old)
	lib.mu.Unlock()
	if launched, err := lib.Launch(ctx, textbookID); err != nil || launched.AlreadyRunning {
		t.Errorf("Launch() = %+v, %v; want a new instance", launched, err)
	}
}

// Quitting doesn't wait for an app that can't be stopped. The others are
// recorded as usual, and the next start finds out what became of that one.
func TestCloseDoesntWaitForAnAppThatWontEnd(t *testing.T) {
	ctx := context.Background()
	l := layout.Layout{Root: t.TempDir()}
	lib, err := Open(ctx, l, nil)
	if err != nil {
		t.Fatal(err)
	}
	importTextbook(t, lib, "1.0.0")
	const otherID = "dev.john.other"
	other := strings.Replace(textbookManifest, textbookID, otherID, 1)
	if _, err := lib.Import(ctx, newAppFolder(t, map[string]string{"cubby.toml": other, "site/index.html": "hi"})); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Launch(ctx, textbookID); err != nil {
		t.Fatal(err)
	}
	a, err := lib.store.App(ctx, otherID)
	if err != nil {
		t.Fatal(err)
	}
	stuck := newInstance(func() {})
	runner := newFakeRunner()
	stuck.runner, stuck.versionID = stuckRunner{runner}, a.Current.ID
	stuck.cleanup, stuck.stderr = func() {}, newTailLines(1)
	if err := lib.startSession(ctx, otherID, stuck); err != nil {
		t.Fatal(err)
	}
	close(stuck.prepared)
	lib.mu.Lock()
	lib.running[otherID] = stuck
	lib.watchers.Add(1)
	lib.mu.Unlock()
	watched := make(chan struct{})
	go func() { defer close(watched); lib.watch(otherID, stuck) }()

	closed := make(chan error, 1)
	go func() { closed <- lib.Close() }()
	select {
	case err := <-closed:
		if err == nil {
			t.Error("Close() = nil, want what couldn't be stopped")
		}
	case <-time.After(10 * time.Second):
		t.Error("Close() is still waiting")
	}
	_ = runner.Stop() // it ends after all, with the library closed
	<-watched
	if t.Failed() {
		return
	}

	lib, err = Open(ctx, l, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	last, err := lib.store.LastSessions(ctx)
	if err != nil || last[textbookID].EndReason != store.EndStopped || last[otherID].EndReason != store.EndLost {
		t.Errorf("last launches ended %q and %q, %v; want stopped and lost", last[textbookID].EndReason, last[otherID].EndReason, err)
	}
	assertNoOpenSessions(t, lib)
}

// A web app that quits before it answers never got ready, however it quit.
func TestQuittingBeforeReadyIsACrash(t *testing.T) {
	t.Setenv("GORACE", "atexit_sleep_ms=0") // or the app takes a second to quit under -race
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, helperApp(t, "server", `env = { GAME_MODE = "quit" }`, "")); err != nil {
		t.Fatal(err)
	}
	for range 10 { // Launch and watch race to notice the exit
		if _, err := lib.Launch(ctx, "dev.john.game"); err == nil {
			t.Fatal("Launch() succeeded")
		}
		if exit := waitForExit(t, lib, "dev.john.game"); exit.Reason != store.EndCrashed {
			t.Errorf("last exit = %+v, want a crash", exit)
		}
	}
}

// Giving up on a launch ends the app, but that isn't the app crashing.
func TestGivingUpOnAStartingAppIsNotACrash(t *testing.T) {
	lib, _ := openLibrary(t)
	// A web server that never listens.
	if _, err := lib.Import(context.Background(), helperApp(t, "server", `env = { GAME_MODE = "native" }`, "")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := lib.Launch(ctx, "dev.john.game"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Launch() error = %v, want the deadline", err)
	}
	if exit := waitForExit(t, lib, "dev.john.game"); exit.Reason != store.EndStopped {
		t.Errorf("last exit = %+v, want a stop", exit)
	}
}

// Quitting gives every app its grace period at the same time.
func TestCloseStopsAppsTogether(t *testing.T) {
	lib, err := Open(context.Background(), layout.Layout{Root: t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const apps = 4
	for i := range apps {
		runner := &slowRunner{fakeRunner: newFakeRunner()}
		inst := newInstance(func() {})
		inst.runner = runner
		close(inst.prepared)
		lib.running[fmt.Sprintf("app%d", i)] = inst
	}
	start := time.Now()
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > apps*slowStop/2 {
		t.Errorf("Close took %s to stop %d apps that take %s each", took, apps, slowStop)
	}
}

const slowStop = 500 * time.Millisecond

type slowRunner struct{ *fakeRunner }

func (r *slowRunner) Stop() error {
	time.Sleep(slowStop)
	return r.fakeRunner.Stop()
}

func assertNoOpenSessions(t *testing.T, lib *Library) {
	t.Helper()
	if open, err := lib.store.OpenSessions(context.Background()); err != nil || len(open) != 0 {
		t.Errorf("open sessions = %+v, %v; want none", open, err)
	}
}

// stubbornRunner is an app that won't end when told to, until the test lets it.
type stubbornRunner struct{ *fakeRunner }

func (r stubbornRunner) Stop() error { return proc.ErrStillRunning }
func (r stubbornRunner) end()        { r.once.Do(func() { close(r.done) }) }

// When Cubby gives up stopping an app, the app shows as running (which it
// is) rather than Stopping forever, and Stop can be tried again.
func TestStopThatGivesUpShowsTheAppRunning(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	const id = textbookID
	importTextbook(t, lib, "1.0.0")
	runner := stubbornRunner{newFakeRunner()}
	inst := newInstance(func() {})
	inst.runner, inst.starting, inst.cleanup, inst.stderr = runner, false, func() {}, newTailLines(1)
	close(inst.prepared)
	lib.mu.Lock()
	lib.running[id] = inst
	lib.watchers.Add(1)
	lib.mu.Unlock()
	go lib.watch(id, inst)

	for range 2 {
		if err := lib.Stop(id); !errors.Is(err, proc.ErrStillRunning) {
			t.Fatalf("Stop() = %v, want ErrStillRunning", err)
		}
		if app, err := lib.App(ctx, id); err != nil || app.Status != StatusRunning {
			t.Fatalf("status = %q, %v; want running", app.Status, err)
		}
	}
	runner.end()
	eventually(t, func() bool { return !lib.IsRunning(id) }, "the app to end")
}

// An app that started, couldn't be recorded, and couldn't be stopped is kept,
// rather than left running where nothing tracks it.
func TestUnrecordedLaunchThatCantBeStoppedIsKept(t *testing.T) {
	lib, _ := openLibrary(t)
	runner := stubbornRunner{newFakeRunner()}
	inst := &instance{runner: runner, cleanup: func() {}, stderr: newTailLines(1)}
	// No such app, so the session can't be recorded.
	err := lib.startSession(context.Background(), "dev.john.nowhere", inst)
	if err == nil {
		t.Fatal("a session for an app that doesn't exist was recorded")
	}
	if !errors.Is(err, proc.ErrStillRunning) || inst.runner == nil {
		t.Errorf("startSession() = %v, runner %v; want the still-running app kept", err, inst.runner)
	}
	runner.end()
}
