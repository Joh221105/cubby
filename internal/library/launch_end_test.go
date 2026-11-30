package library

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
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
