package proc

import (
	"testing"
	"time"
)

func TestKillLeftoverEndsTheGroupItStarted(t *testing.T) {
	g, childPid := startTree(t, "parent")
	if g.StartedAt().IsZero() {
		t.Fatal("StartedAt() is zero")
	}
	killed, err := KillLeftover(g.Pid(), g.StartedAt())
	if err != nil || !killed {
		t.Fatalf("KillLeftover() = %v, %v; want the leftover group killed", killed, err)
	}
	assertGone(t, g.Pid(), "the leftover program")
	assertGone(t, childPid, "its child")
}

func TestKillLeftoverLeavesAReusedPidAlone(t *testing.T) {
	g, _ := startTree(t, "parent")
	// A different start time means the PID now belongs to another program.
	killed, err := KillLeftover(g.Pid(), g.StartedAt().Add(-time.Hour))
	if err != nil || killed {
		t.Fatalf("KillLeftover() = %v, %v; want nothing killed", killed, err)
	}
	if !Alive(g.Pid()) {
		t.Error("the unrelated program was killed")
	}
}
