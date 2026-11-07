package proc

import (
	"errors"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// errNoProcess means no process has the PID.
var errNoProcess = errors.New("no such process")

// StartTime is when the OS started the process with this PID. Together with
// the PID it identifies a process even after the PID is reused.
func StartTime(pid int) (time.Time, error) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return time.Time{}, err
	}
	if info.Proc.P_pid != int32(pid) {
		return time.Time{}, errNoProcess // sysctl returns an empty record for a missing PID
	}
	tv := info.Proc.P_starttime
	return time.Unix(tv.Sec, int64(tv.Usec)*int64(time.Microsecond)), nil
}

// KillLeftover ends a group that an earlier Cubby started and then quit
// without stopping, such as after a crash. started is the leader's start
// time recorded at launch, so a group led by a different process that reused
// the PID is never touched. It reports whether it killed anything.
func KillLeftover(pid int, started time.Time) (bool, error) {
	leaderStarted, err := StartTime(pid)
	switch {
	case err == nil && !sameStart(leaderStarted, started):
		// The PID belongs to another process now. If that process leads
		// its own group, the group ID is taken by it; leave it alone.
		if pgid, _ := unix.Getpgid(pid); pgid == pid {
			return false, nil
		}
	case err != nil && !errors.Is(err, errNoProcess):
		return false, err
	}
	// Either the leader is ours, or it's gone and its group may still hold
	// the processes it started. A group ID can't be reused while the group
	// exists, so whatever is in it is ours.
	err = syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return false, nil
	}
	return err == nil, err
}
