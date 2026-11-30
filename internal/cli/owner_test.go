package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/library"
	"github.com/Joh221105/cubby/internal/proc"
	"github.com/Joh221105/cubby/internal/store"
)

// With SLEEPY_APP set, the test binary acts as an app that runs until it's
// stopped, instead of running tests.
func init() {
	if os.Getenv("SLEEPY_APP") != "" {
		time.Sleep(time.Hour)
		os.Exit(0)
	}
}

const desktopEnv = "CUBBY_TEST_DESKTOP"

// TestActAsTheDesktopApp isn't a test by itself: run in another process with
// desktopEnv naming an app folder, it holds the library open with that app
// running, as the desktop app does, until its stdin closes.
func TestActAsTheDesktopApp(t *testing.T) {
	src := os.Getenv(desktopEnv)
	if src == "" {
		t.Skip("only runs as a helper process")
	}
	ctx := context.Background()
	l, err := layout.Default()
	if err != nil {
		t.Fatal(err)
	}
	lib, err := library.Open(ctx, l, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := lib.Import(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Launch(ctx, result.App.ID); err != nil {
		t.Fatal(err)
	}
	fmt.Println("\nrunning")
	_, _ = io.Copy(io.Discard, os.Stdin)
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}
}

// startDesktop runs TestActAsTheDesktopApp in another process against the
// library in home, and waits until it has launched the app. It returns the
// app's PID and a function that quits the desktop.
func startDesktop(t *testing.T, home string) (pid int, quit func()) {
	t.Helper()
	exe := "sleepy"
	if runtime.GOOS == "windows" {
		exe = "sleepy.exe"
	}
	src := appFolder(t, `schema = 1
[app]
id = "dev.john.sleepy"
name = "Sleepy"
version = "1.0.0"
[runtime]
kind = "native"
[launch]
type = "window"
run = "`+exe+`"
env = { SLEEPY_APP = "1" }
`)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, exe), data, 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(self, "-test.run=^TestActAsTheDesktopApp$", "-test.v")
	cmd.Env = append(os.Environ(), layout.HomeEnv+"="+home, desktopEnv+"="+src)
	cmd.Stderr = os.Stderr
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
	done := false
	quit = func() {
		if done {
			return
		}
		done = true
		_ = stdin.Close()
		_, _ = io.Copy(io.Discard, stdout)
		if err := cmd.Wait(); err != nil {
			t.Errorf("the desktop process: %v", err)
		}
	}
	t.Cleanup(quit)

	lines := bufio.NewScanner(stdout)
	for lines.Scan() && lines.Text() != "running" {
		t.Log("desktop:", lines.Text())
	}
	open := openSessions(t, home)
	if len(open) != 1 {
		t.Fatalf("the desktop has %d open sessions, want 1", len(open))
	}
	return open[0].PID, quit
}

// openSessions reads the library's open sessions without changing anything.
func openSessions(t *testing.T, home string) []store.Session {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, layout.Layout{Root: home}.Database())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close() //nolint:errcheck // only read from
	open, err := db.OpenSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return open
}

// A cubby command must never disturb the apps the desktop app is running.
func TestCommandsLeaveTheDesktopsAppsRunning(t *testing.T) {
	home := t.TempDir()
	t.Setenv(layout.HomeEnv, home)
	pid, quit := startDesktop(t, home)
	textbook := appFolder(t, validManifest, "site/index.html")
	exported := filepath.Join(t.TempDir(), "sleepy.cubby")

	for _, c := range []struct {
		args    []string
		refused bool
	}{
		{[]string{"versions", "dev.john.sleepy"}, false},
		{[]string{"export", "dev.john.sleepy", "-o", exported}, false},
		{[]string{"validate", textbook}, false},
		{[]string{"import", textbook}, true},
		{[]string{"update", "dev.john.sleepy"}, true},
		{[]string{"rollback", "dev.john.sleepy"}, true},
	} {
		code, _, stderr := run(t, c.args...)
		if refused := code != 0 && strings.Contains(stderr, "Cubby is open"); refused != c.refused || (!c.refused && code != 0) {
			t.Errorf("cubby %s: exit %d, stderr %q; want refused = %v", c.args[0], code, stderr, c.refused)
		}
		if !proc.Alive(pid) {
			t.Fatalf("cubby %s killed the desktop's app (PID %s)", c.args[0], strconv.Itoa(pid))
		}
		if open := openSessions(t, home); len(open) != 1 {
			t.Fatalf("after cubby %s: %d open sessions, want the desktop's 1", c.args[0], len(open))
		}
	}

	// Once the desktop quits, the same commands work.
	quit()
	if code, _, stderr := run(t, "import", textbook); code != 0 {
		t.Errorf("import after the desktop quit: exit %d, stderr %q", code, stderr)
	}
}
