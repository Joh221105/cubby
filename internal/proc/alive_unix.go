//go:build !windows

package proc

import "syscall"

// Alive reports whether a process with this PID exists. A killed orphan is
// briefly a zombie until launchd reaps it, so callers waiting for a process
// to die should poll.
func Alive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}
