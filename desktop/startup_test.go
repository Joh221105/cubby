package main

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/library"
)

func TestALibraryInUseIsReported(t *testing.T) {
	s, _ := startService(t)
	if s.lib == nil {
		t.Fatal("the library didn't open")
	}

	// A second Cubby waits a few seconds for the first, then gives up, and
	// can still shut down.
	var second LibraryService
	err := second.openLibrary(t.Context())
	if !errors.Is(err, library.ErrInUse) {
		t.Fatalf("opening a library that's in use = %v, want ErrInUse", err)
	}
	if !second.confirmQuit() {
		t.Error("quitting without a library asks first")
	}
	if err := second.ServiceShutdown(); err != nil {
		t.Errorf("ServiceShutdown() without a library = %v", err)
	}
}

func TestALibraryThatCantBeOpenedIsAnError(t *testing.T) {
	var s LibraryService
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"not a folder": ""})
	t.Setenv("CUBBY_HOME", filepath.Join(dir, "not a folder"))
	if err := s.openLibrary(t.Context()); err == nil || errors.Is(err, library.ErrInUse) || s.lib != nil {
		t.Errorf("openLibrary() = %v with library %v, want some other error", err, s.lib)
	}
}

// Whatever happens next, the reason is in the log before the dialog is up,
// and only a library in use counts as a normal exit.
func TestAnOpenErrorIsLoggedShownAndSetsTheExitCode(t *testing.T) {
	inUse := fmt.Errorf("opening the library: %w", library.ErrInUse)
	broken := errors.New("the database is damaged")
	for _, tt := range []struct {
		name         string
		err          error
		dialogs      bool
		runErr       error
		title, shown string
		quits        bool
		exit         int
	}{
		{name: "in use", err: inUse, dialogs: true, title: "Cubby's library is in use", shown: "then open Cubby again", quits: true, exit: 0},
		{name: "broken", err: broken, dialogs: true, title: "Cubby couldn't open its library", shown: "the database is damaged", exit: 1},
		{name: "in use, and the dialog can't be shown", err: inUse, dialogs: true, runErr: errors.New("no display"), title: "Cubby's library is in use", shown: "then open Cubby again", exit: 1},
		// Nobody sees a dialog in server mode, so the exit code has to say
		// that Cubby didn't start.
		{name: "in use, in server mode", err: inUse, exit: 1},
		{name: "broken, in server mode", err: broken, exit: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logged bytes.Buffer
			log.SetOutput(&logged)
			t.Cleanup(func() { log.SetOutput(os.Stderr) })

			var title, message, loggedFirst string
			var dismissed func()
			quits, exits := 0, []int{}
			host := errorHost{
				onStart: func(start func()) { start() },
				show: func(gotTitle, gotMessage string, onDismiss func()) {
					title, message, dismissed, loggedFirst = gotTitle, gotMessage, onDismiss, logged.String()
				},
				run: func() error {
					if tt.runErr == nil {
						dismissed()
					}
					return tt.runErr
				},
				quit: func() { quits++ },
				exit: func(code int) { exits = append(exits, code) },
			}
			if !tt.dialogs {
				host.onStart, host.show, host.run = nil, nil, nil
			}
			reportOpenError(host, tt.err, func() []OpenRequest { return []OpenRequest{{Kind: openGitHub, Target: "john/serve"}} })

			if !strings.Contains(logged.String(), tt.err.Error()) {
				t.Errorf("log = %q, want the error", logged.String())
			}
			if tt.dialogs && !strings.Contains(loggedFirst, tt.err.Error()) {
				t.Errorf("log when the dialog was shown = %q, want the error in it already", loggedFirst)
			}
			if title != tt.title || !strings.Contains(message, tt.shown) {
				t.Errorf("shown %q, %q; want %q, %q", title, message, tt.title, tt.shown)
			}
			if tt.dialogs && !strings.Contains(message, "john/serve wasn't installed") {
				t.Errorf("message = %q, want what Cubby was opened with", message)
			}
			if (quits > 0) != tt.quits {
				t.Errorf("quit %d times, want %v", quits, tt.quits)
			}
			// The first exit is the one that happens.
			if len(exits) == 0 || exits[0] != tt.exit {
				t.Errorf("exits = %v, want %d first", exits, tt.exit)
			}
		})
	}
}

func TestWhatCubbyWasOpenedWithIsNamedWhenItCantStart(t *testing.T) {
	asked := []OpenRequest{{Kind: "github", Target: "john/serve@v1"}, {Kind: "file", Target: filepath.Join("a", "b", "Notes-1.0.0.cubby")}}
	_, message := openProblem(library.ErrInUse, asked)
	for _, want := range []string{"john/serve@v1", "Notes-1.0.0.cubby", "weren't installed"} {
		if !strings.Contains(message, want) {
			t.Errorf("message = %q, want %q in it", message, want)
		}
	}
	if strings.Contains(message, filepath.Join("a", "b")) {
		t.Errorf("message = %q, want only the file's name", message)
	}
	if _, message := openProblem(errors.New("damaged"), asked[:1]); !strings.Contains(message, "john/serve@v1 wasn't installed") {
		t.Errorf("message = %q, want what wasn't installed", message)
	}
	if _, message := openProblem(library.ErrInUse, nil); strings.Contains(message, "installed") {
		t.Errorf("message = %q with nothing asked for", message)
	}
}
