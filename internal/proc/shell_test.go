package proc

import (
	"strings"
	"testing"
)

func TestShellRunsChainedCommands(t *testing.T) {
	cmd := Shell("echo first && echo second")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(string(out)); len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Errorf("output = %q, want first and second", out)
	}
}

func TestShellReportsFailure(t *testing.T) {
	if err := Shell("exit 3").Run(); err == nil {
		t.Error("a failing command reported success")
	}
}
