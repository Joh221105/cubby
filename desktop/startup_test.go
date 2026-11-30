package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/library"
)

func TestALibraryInUseIsExplained(t *testing.T) {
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
	title, message := openProblem(fmt.Errorf("opening the library: %w", err))
	if !strings.Contains(title, "in use") || !strings.Contains(message, "then open Cubby again") {
		t.Errorf("openProblem() = %q, %q", title, message)
	}

	// Anything else is shown as it is.
	broken := errors.New("the database is damaged")
	if title, message := openProblem(broken); !strings.Contains(title, "couldn't open") || message != broken.Error() {
		t.Errorf("openProblem() = %q, %q", title, message)
	}
}

func TestALibraryThatCantBeOpenedIsAnError(t *testing.T) {
	var s LibraryService
	file := filepath.Join(t.TempDir(), "not a folder")
	writeFiles(t, filepath.Dir(file), map[string]string{"not a folder": ""})
	t.Setenv("CUBBY_HOME", file)
	if err := s.openLibrary(t.Context()); err == nil || errors.Is(err, library.ErrInUse) || s.lib != nil {
		t.Errorf("openLibrary() = %v with library %v, want some other error", err, s.lib)
	}
}
