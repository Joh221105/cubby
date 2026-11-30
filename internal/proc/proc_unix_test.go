//go:build !windows

package proc

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

func runPlatformHelper(role string) {
	switch role {
	case "polite": // on SIGTERM, leaves a note and exits cleanly
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGTERM)
		<-stop
		_ = os.WriteFile(os.Getenv("CUBBY_PROC_TEST_NOTE"), []byte("bye"), 0o644)
		os.Exit(0)
	case "slow-polite": // on SIGTERM, takes a few seconds to leave a note
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGTERM)
		<-stop
		time.Sleep(3 * time.Second)
		_ = os.WriteFile(os.Getenv("CUBBY_PROC_TEST_NOTE"), []byte("bye"), 0o644)
	case "stubborn": // ignores SIGTERM
		signal.Ignore(syscall.SIGTERM)
		time.Sleep(time.Hour)
	case "daemonizer": // starts a child outside the group, and keeps running
		startEscapedChild()
		time.Sleep(time.Hour)
	case "daemonizer-quits": // starts a child outside the group, and exits cleanly
		startEscapedChild()
	case "daemonizer-crashes": // the same, but fails after complaining on stderr
		startEscapedChild()
		fmt.Fprintln(os.Stderr, "Error: out of cheese")
		os.Exit(3)
	}
}

// startEscapedChild starts a child in a session of its own, as a daemon is,
// which keeps the program's stderr open. It writes the child's PID to
// $CUBBY_PROC_TEST_NOTE.
func startEscapedChild() {
	child := helper("child")
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	child.Stderr = os.Stderr
	if err := child.Start(); err != nil {
		panic(err)
	}
	note := os.Getenv("CUBBY_PROC_TEST_NOTE")
	if err := os.WriteFile(note+".tmp", []byte(strconv.Itoa(child.Process.Pid)), 0o644); err != nil {
		panic(err)
	}
	if err := os.Rename(note+".tmp", note); err != nil {
		panic(err)
	}
}

// startDaemonizer starts a helper that starts an escaped child, with the
// program's stderr going to stderr through a pipe. The child is killed when
// the test ends, since stopping the group can't reach it.
func startDaemonizer(t *testing.T, role string, stderr io.Writer) *Group {
	t.Helper()
	note := filepath.Join(t.TempDir(), "pid")
	cmd := helper(role)
	cmd.Env = append(cmd.Env, "CUBBY_PROC_TEST_NOTE="+note)
	cmd.Stderr = stderr
	g, err := Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Stop() }) // cleanup after the assertions that matter

	deadline := time.Now().Add(10 * time.Second)
	for {
		data, err := os.ReadFile(note)
		if err == nil {
			pid, err := strconv.Atoi(string(data))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
			return g
		}
		if time.Now().After(deadline) {
			t.Fatal("the program didn't start its child")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A child that left the group outlives the group kill and holds the program's
// stderr open. Neither may keep Stop from returning.
func TestStopReturnsWhenAnEscapedChildHoldsStderr(t *testing.T) {
	t.Parallel()
	g := startDaemonizer(t, "daemonizer", io.MultiWriter(io.Discard))
	stopped := make(chan error, 1)
	go func() { stopped <- g.Stop() }()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(outputDelay + DefaultGrace + 10*time.Second):
		t.Fatal("Stop is still waiting for a child that left the group")
	}
	assertGone(t, g.Pid(), "the program")
}

func TestExitIsReportedWhenAnEscapedChildHoldsStderr(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		role     string
		wantCode int
		wantTail string
	}{
		{"daemonizer-quits", 0, ""},
		{"daemonizer-crashes", 3, "Error: out of cheese\n"},
	} {
		t.Run(tt.role, func(t *testing.T) {
			t.Parallel()
			var stderr bytes.Buffer
			g := startDaemonizer(t, tt.role, &stderr)
			select {
			case <-g.Done():
			case <-time.After(outputDelay + 10*time.Second):
				t.Fatal("the program exited, but its group never finished")
			}
			code := 0
			var exitErr *exec.ExitError
			switch err := g.Err(); {
			case errors.As(err, &exitErr):
				code = exitErr.ExitCode()
			case err != nil:
				t.Errorf("Err() = %v, want nil or an exit status", err)
			}
			if code != tt.wantCode || stderr.String() != tt.wantTail {
				t.Errorf("exit code %d, stderr %q; want %d, %q", code, stderr.String(), tt.wantCode, tt.wantTail)
			}
		})
	}
}

// A child that stays in the group gets the whole grace period to clean up,
// even when the program it belongs to quits at once.
func TestStopGivesChildrenTheGracePeriod(t *testing.T) {
	t.Parallel()
	note := filepath.Join(t.TempDir(), "note")
	cmd := Shell(os.Args[0] + " & wait")
	cmd.Env = append(os.Environ(), helperEnv+"=slow-polite", "CUBBY_PROC_TEST_NOTE="+note)
	cmd.Stderr = io.MultiWriter(io.Discard)
	g, err := Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond) // let the child install its signal handler
	if err := g.Stop(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(note); err != nil {
		t.Errorf("the child didn't get to clean up: %v", err)
	}
}

func TestStopAsksPolitelyFirst(t *testing.T) {
	note := filepath.Join(t.TempDir(), "note")
	cmd := helper("polite")
	cmd.Env = append(cmd.Env, "CUBBY_PROC_TEST_NOTE="+note)
	g, err := Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond) // let it install its signal handler
	if err := g.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := g.Err(); err != nil {
		t.Errorf("Err() = %v, want a clean exit after SIGTERM", err)
	}
	if _, err := os.Stat(note); err != nil {
		t.Errorf("the program didn't get to clean up: %v", err)
	}
}

func TestStopKillsAProgramThatIgnoresIt(t *testing.T) {
	g, err := Start(helper("stubborn"))
	if err != nil {
		t.Fatal(err)
	}
	g.Grace = 300 * time.Millisecond
	time.Sleep(200 * time.Millisecond) // let it ignore SIGTERM
	start := time.Now()
	if err := g.Stop(); err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(start); waited < g.Grace {
		t.Errorf("Stop returned after %s, before the %s grace period", waited, g.Grace)
	}
	assertGone(t, g.Pid(), "the stubborn program")
}

// macOS won't signal a group whose processes have all exited but haven't been
// reaped yet. Stop must treat that as already stopped.
func TestStopWhileTheProgramIsExiting(t *testing.T) {
	for i := range 200 {
		g, err := Start(exec.Command("/bin/sleep", "0.01"))
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(10*time.Millisecond + time.Duration(i%40)*100*time.Microsecond)
		if err := g.Stop(); err != nil {
			t.Fatalf("Stop() = %v on try %d, want nil", err, i)
		}
	}
}
