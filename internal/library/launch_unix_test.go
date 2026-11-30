//go:build !windows

package library

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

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

// An app whose launcher script starts its server and exits is running for as
// long as the server is, and Stop ends it.
func TestALauncherScriptsServerKeepsRunning(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	src := helperApp(t, "server", `env = { GREETING = "hello" }`, "")
	script := filepath.Join(src, "launch.sh")
	write(t, script, "#!/bin/sh\n\"$(dirname \"$0\")/game\" &\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(src, "cubby.toml")
	write(t, file, strings.Replace(readFile(t, file), `run = "game"`, `run = "launch.sh"`, 1))
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}

	launched, err := lib.Launch(ctx, "dev.john.game")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(6 * time.Second) // longer than Cubby waits for anything after an exit
	assertStatus(t, lib, "dev.john.game", StatusRunning)
	if body := get(t, launched.URL); body != "hello" {
		t.Errorf("GET %s = %q, want the server's answer", launched.URL, body)
	}
	if err := lib.Stop("dev.john.game"); err != nil {
		t.Fatal(err)
	}
	if _, err := http.Get(launched.URL); err == nil {
		t.Error("the server still answers after Stop")
	}
	if exit := waitForExit(t, lib, "dev.john.game"); exit.Reason != store.EndStopped {
		t.Errorf("last exit = %+v, want a stop", exit)
	}
}
