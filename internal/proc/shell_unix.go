//go:build !windows

package proc

import "os/exec"

// Shell returns a command that runs line with the system shell. Both sh and
// cmd.exe understand the `a && b` chaining that setup commands use.
func Shell(line string) *exec.Cmd {
	return exec.Command("/bin/sh", "-c", line)
}

// NoConsole keeps cmd from opening a console window on Windows. Programs run
// with Start never open one.
func NoConsole(*exec.Cmd) {}
