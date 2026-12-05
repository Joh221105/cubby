package lock

import (
	"errors"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// macOS doesn't lock pipes, which stand in for disks without locks.
func TestWithoutLocks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cubby.lock")
	if err := unix.Mkfifo(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(path); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Acquire() = %v, want ErrUnsupported", err)
	}
	if _, err := Acquire(t.TempDir()); err == nil || errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Acquire() of a folder = %v, want another error", err)
	}
}
