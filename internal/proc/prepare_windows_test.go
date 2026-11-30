package proc

import (
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

// Console programs mustn't flash a console window, but a windowed app's own
// windows must still show: Stop closes the visible ones (D-027).
func TestProgramsStartWithoutAConsoleWindow(t *testing.T) {
	cmd := Shell("echo hi")
	line := cmd.SysProcAttr.CmdLine
	prepare(cmd.SysProcAttr)
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Error("console programs open a console window")
	}
	if cmd.SysProcAttr.HideWindow {
		t.Error("windowed apps start hidden")
	}
	if cmd.SysProcAttr.CmdLine != line {
		t.Errorf("CmdLine = %q, want it unchanged from %q", cmd.SysProcAttr.CmdLine, line)
	}
}

func TestNoConsole(t *testing.T) {
	cmd := exec.Command("uv")
	NoConsole(cmd)
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Error("the program opens a console window")
	}
}
