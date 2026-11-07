//go:build !windows

package proc

import (
	"os"
	"os/signal"
	"path/filepath"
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
	case "stubborn": // ignores SIGTERM
		signal.Ignore(syscall.SIGTERM)
		time.Sleep(time.Hour)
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
