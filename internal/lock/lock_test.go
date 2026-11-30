package lock

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const holderEnv = "CUBBY_TEST_LOCK"

// TestHoldTheLock isn't a test by itself: run in another process with
// holderEnv naming a file, it holds that file's lock until its stdin closes.
func TestHoldTheLock(t *testing.T) {
	path := os.Getenv(holderEnv)
	if path == "" {
		t.Skip("only runs as a helper process")
	}
	l, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println("\nheld")
	_, _ = io.Copy(io.Discard, os.Stdin)
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
}

// holdElsewhere takes the lock in another process and waits until it's held.
func holdElsewhere(t *testing.T, path string) (*exec.Cmd, io.Closer) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "-test.run=^TestHoldTheLock$")
	cmd.Env = append(os.Environ(), holderEnv+"="+path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	lines := bufio.NewScanner(stdout)
	for lines.Scan() {
		if lines.Text() == "held" {
			return cmd, stdin
		}
	}
	t.Fatal("the other process didn't take the lock")
	return nil, nil
}

func TestOnlyOneProcessHoldsTheLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library", "cubby.lock")
	cmd, stdin := holdElsewhere(t, path)
	if _, err := Acquire(path); !errors.Is(err, ErrHeld) {
		t.Fatalf("Acquire() while another process holds the lock = %v, want ErrHeld", err)
	}

	// Waiting gets it once the other process lets go.
	go func() {
		time.Sleep(100 * time.Millisecond)
		_ = stdin.Close()
	}()
	l, err := AcquireWithin(context.Background(), path, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Error(err)
	}
	if err := l.Release(); err != nil {
		t.Error(err)
	}
}

func TestAKilledProcessReleasesTheLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cubby.lock")
	cmd, _ := holdElsewhere(t, path)
	if _, err := Acquire(path); !errors.Is(err, ErrHeld) {
		t.Fatalf("Acquire() = %v, want ErrHeld", err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	l, err := AcquireWithin(context.Background(), path, 10*time.Second)
	if err != nil {
		t.Fatalf("after the holder was killed: %v", err)
	}
	if err := l.Release(); err != nil {
		t.Error(err)
	}
}

func TestLocksExcludeEachOtherInOneProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cubby.lock")
	first, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(path); !errors.Is(err, ErrHeld) {
		t.Errorf("second Acquire() = %v, want ErrHeld", err)
	}
	started := time.Now()
	if _, err := AcquireWithin(context.Background(), path, 120*time.Millisecond); !errors.Is(err, ErrHeld) || time.Since(started) < 100*time.Millisecond {
		t.Errorf("AcquireWithin() = %v after %s, want ErrHeld once the wait is over", err, time.Since(started))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AcquireWithin(ctx, path, time.Minute); !errors.Is(err, context.Canceled) {
		t.Errorf("AcquireWithin() with a canceled context = %v", err)
	}
	for range 2 { // releasing twice is harmless
		if err := first.Release(); err != nil {
			t.Error(err)
		}
	}
	again, err := Acquire(path)
	if err != nil {
		t.Fatalf("Acquire() after Release() = %v", err)
	}
	if err := again.Release(); err != nil {
		t.Error(err)
	}
}
