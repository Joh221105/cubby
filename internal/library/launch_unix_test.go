//go:build !windows

package library

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/Joh221105/cubby/internal/store"
)

func runPlatformHelper(mode string, dataFile func(string) string) {
	if mode != "daemonize-and-crash" {
		return
	}
	// Leaves a child in its own session holding stderr.
	child := exec.Command("/bin/sleep", "3600")
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	child.Stderr = os.Stderr
	if err := child.Start(); err != nil {
		os.Exit(1)
	}
	if err := os.WriteFile(dataFile("escaped.pid"), []byte(strconv.Itoa(child.Process.Pid)), 0o644); err != nil {
		os.Exit(1)
	}
	fmt.Fprint(os.Stderr, "Error: out of cheese")
	os.Exit(2)
}

// A daemon the app left behind can't keep its crash, or the end of its
// stderr, from being recorded.
func TestCrashIsRecordedWhenADaemonHoldsStderr(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, helperApp(t, "daemonize-and-crash", "", "")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		data, err := os.ReadFile(filepath.Join(lib.layout.Data("dev.john.game"), "escaped.pid"))
		if err != nil {
			t.Errorf("the app didn't start its daemon: %v", err)
			return
		}
		if pid, err := strconv.Atoi(string(data)); err == nil {
			_ = syscall.Kill(pid, syscall.SIGKILL) // gone already is fine
		}
	})
	if _, err := lib.Launch(ctx, "dev.john.game"); err != nil {
		t.Fatal(err)
	}
	exit := waitForExit(t, lib, "dev.john.game")
	if exit.Reason != store.EndCrashed || exit.ExitCode == nil || *exit.ExitCode != 2 || exit.StderrTail != "Error: out of cheese" {
		t.Errorf("last exit = %+v, want a crash with exit code 2 and its stderr", exit)
	}
	app, err := lib.App(ctx, "dev.john.game")
	if err != nil {
		t.Fatal(err)
	}
	if log := readFile(t, app.LogPath); !strings.Contains(log, "Error: out of cheese") {
		t.Errorf("log = %q, want the app's stderr", log)
	}
}
