//go:build windows

package proc

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// Shell returns a command that runs line with the system shell. Both sh and
// cmd.exe understand the `a && b` chaining that setup commands use.
//
// cmd.exe doesn't parse its command line the way Go quotes arguments, so the
// line is passed through as written: /s /c "<line>" runs exactly what's
// between the outer quotes.
func Shell(line string) *exec.Cmd {
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = "cmd.exe"
	}
	cmd := exec.Command(comspec)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + comspec + `" /d /s /c "` + line + `"`}
	return cmd
}

// NoConsole keeps cmd from opening a console window. Programs run with Start
// never open one.
func NoConsole(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}
