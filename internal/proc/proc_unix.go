//go:build !windows

package proc

import (
	"errors"
	"os"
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

// kill sends SIGKILL to every process in the group. After release it does
// nothing, so a reused process group ID is never signaled.
func (s *sysGroup) kill(pid int) error {
	if s.released {
		return nil
	}
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil // the group is already empty
	}
	return err
}

func (s *sysGroup) release() {
	s.released = true
}
