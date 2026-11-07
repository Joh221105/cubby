package proc

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The test binary doubles as the programs under test: with helperEnv set,
// TestMain runs one of these instead of the tests.
const helperEnv = "CUBBY_PROC_TEST_HELPER"

func TestMain(m *testing.M) {
	switch os.Getenv(helperEnv) {
	case "":
		os.Exit(m.Run())
	case "parent": // starts a child, prints its PID, and keeps running
		startChild()
		time.Sleep(time.Hour)
	case "orphaner": // starts a child, prints its PID, and exits at once
		startChild()
	case "child":
		time.Sleep(time.Hour)
	case "fail":
		os.Exit(3)
	default:
		runPlatformHelper(os.Getenv(helperEnv))
	}
}

func startChild() {
	child := helper("child")
	if err := child.Start(); err != nil {
		panic(err)
	}
	fmt.Println(child.Process.Pid)
}

func helper(role string) *exec.Cmd {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), helperEnv+"="+role)
	return cmd
}

func TestStopEndsTheWholeTree(t *testing.T) {
	g, childPid := startTree(t, "parent")
	if err := g.Stop(); err != nil {
		t.Fatal(err)
	}
	assertGone(t, g.Pid(), "the program")
	assertGone(t, childPid, "its child")
}

func TestChildrenDieWithTheProgram(t *testing.T) {
	g, childPid := startTree(t, "orphaner")
	<-g.Done()
	assertGone(t, childPid, "the child it left behind")
}

func TestErrReportsTheExitStatus(t *testing.T) {
	g, err := Start(helper("fail"))
	if err != nil {
		t.Fatal(err)
	}
	var exitErr *exec.ExitError
	if err := g.Err(); !errors.As(err, &exitErr) || exitErr.ExitCode() != 3 {
		t.Errorf("Err() = %v, want exit status 3", err)
	}
	if err := g.Stop(); err != nil {
		t.Errorf("Stop() after exit = %v, want nil", err)
	}
}

// startTree starts a helper that starts a child, and returns the group and
// the child's PID.
func startTree(t *testing.T, role string) (*Group, int) {
	t.Helper()
	cmd := helper(role)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	g, err := Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Stop() }) // cleanup after the assertions that matter

	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("reading the child's PID: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	return g, pid
}

func assertGone(t *testing.T, pid int, what string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for Alive(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("%s (PID %d) is still running", what, pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Start times go through the database at microsecond precision, so a
// leftover must still be recognized from the stored value.
func TestKillLeftoverRecognizesAStoredStartTime(t *testing.T) {
	g, err := Start(helper("child"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Stop() }) // in case the test fails before killing it
	stored := time.UnixMicro(g.StartedAt().UnixMicro())
	if killed, err := KillLeftover(g.Pid(), stored); err != nil || !killed {
		t.Fatalf("KillLeftover() = %v, %v; want the program killed", killed, err)
	}
	assertGone(t, g.Pid(), "the leftover program")
}

func TestPidsListsTheWholeTree(t *testing.T) {
	g, childPid := startTree(t, "parent")
	pids, err := g.Pids()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(pids, g.Pid()) || !slices.Contains(pids, childPid) {
		t.Errorf("Pids() = %v, want the program (%d) and its child (%d)", pids, g.Pid(), childPid)
	}
}
