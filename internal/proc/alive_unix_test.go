//go:build !windows

package proc

import "syscall"

// alive reports whether a process with this PID exists. A killed orphan is
// briefly a zombie until launchd or init reaps it, so callers poll.
func alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}
