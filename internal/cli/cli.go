// Package cli implements the cubby command-line tool, a thin front end over
// the same core packages the desktop app uses.
package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// Version is the build's version, set at release time with
// -ldflags "-X github.com/Joh221105/cubby/internal/cli.Version=v1.2.3".
var Version = "dev"

// errReported means a command has already printed why it failed, so Run only
// needs to set the exit code.
var errReported = errors.New("failure already reported")

// Run executes cubby with args and returns the process exit code.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	root := newRootCmd()
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.Execute(); err != nil {
		if !errors.Is(err, errReported) {
			fmt.Fprintf(stderr, "cubby: %v\n", err) //nolint:errcheck // nowhere left to report a failed write
		}
		return 1
	}
	return 0
}

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "cubby",
		Short:         "Validate and manage Cubby apps",
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newInitCmd(), newValidateCmd(), newImportCmd(), newLoginCmd(), newLogoutCmd(),
		newUpdateCmd(), newVersionsCmd(), newRollbackCmd(), newExportCmd(),
		newUninstallCmd(), newCleanCmd())
	return root
}
