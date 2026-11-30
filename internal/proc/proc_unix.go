//go:build !windows

package proc

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// sysGroup is a Unix process group whose ID is the program's PID.
type sysGroup struct {
	released bool
}

// prepare makes the program the leader of a new process group, which every
// process it starts joins unless it deliberately leaves.
func prepare(attr *syscall.SysProcAttr) {
	attr.Setpgid = true
}

func (s *sysGroup) attach(*os.Process) error {
	return nil
}

// terminate asks every process in the group to quit.
func (s *sysGroup) terminate(pid int) error {
	return s.signal(pid, syscall.SIGTERM)
}

// kill ends every process in the group.
func (s *sysGroup) kill(pid int) error {
	return s.signal(pid, syscall.SIGKILL)
}

// signal signals the whole group. After release it does nothing, so a reused
// process group ID is never signaled.
func (s *sysGroup) signal(pid int, sig syscall.Signal) error {
	if s.released {
		return nil
	}
	err := syscall.Kill(-pid, sig)
	if errors.Is(err, syscall.ESRCH) {
		return nil // the group is already empty
	}
	if errors.Is(err, syscall.EPERM) && sig == syscall.SIGTERM {
		// macOS also says this of a group that has exited but hasn't been
		// reaped, so find out by waiting for it.
		return nil
	}
	return err
}

// empty reports whether no process in the group can run any more. One that
// can't be signaled has exited and waits to be reaped, or isn't Cubby's to
// stop.
func (s *sysGroup) empty(pid int) bool {
	return s.released || syscall.Kill(-pid, 0) != nil
}

func (s *sysGroup) release() {
	s.released = true
}

// pids lists the processes whose process group is pid.
func (s *sysGroup) pids(pid int) ([]int, error) {
	if s.released {
		return nil, nil
	}
	out, err := exec.Command("ps", "-A", "-o", "pid=,pgid=").Output()
	if err != nil {
		return nil, err
	}
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[1] != strconv.Itoa(pid) {
			continue
		}
		if p, err := strconv.Atoi(fields[0]); err == nil {
			pids = append(pids, p)
		}
	}
	return pids, nil
}
