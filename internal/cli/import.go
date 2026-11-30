package cli

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/spf13/cobra"

	"github.com/Joh221105/cubby/internal/library"
	"github.com/Joh221105/cubby/internal/manifest"
)

func newImportCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "import <path | file.cubby | github:owner/repo[@ref]>",
		Short: "Add an app to your library",
		Long: `Import copies the app at path (its folder, or the cubby.toml inside it) into
your library as a new version. Importing code that hasn't changed does nothing
(unless its setup failed, which is tried again), and the previous version is kept.

It also installs apps from GitHub, given github:owner/repo, a github.com URL,
or a cubby:// install link. Cubby picks the latest release, or the default
branch if there are none; add @tag, @branch, or @commit to choose. It shows what
the app will run and asks before installing.

A .cubby file (from cubby export) gets the same review; a newer file for an
app you have installs as an update.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withLibrary(cmd, func(lib *library.Library) error {
				if isGitHubRef(args[0]) {
					return importGitHub(cmd, lib, args[0], yes)
				}
				if isBundle(args[0]) {
					return importBundle(cmd, lib, args[0], yes)
				}
				return importFolder(cmd, lib, args[0])
			})
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "install from GitHub or a .cubby file without asking")
	return cmd
}

func importFolder(cmd *cobra.Command, lib *library.Library, path string) error {
	result, err := lib.Import(cmd.Context(), path)
	out := cmd.OutOrStdout()
	if werr := writeDiagnostics(out, result.Diagnostics); werr != nil {
		return werr
	}
	switch {
	case errors.Is(err, library.ErrInvalidManifest):
		_, err = fmt.Fprintf(out, "Not imported: %s\n", plural(result.Diagnostics.Count(manifest.SeverityError), "error"))
		return errors.Join(err, errReported)
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("no %s found at %s", manifest.FileName, path)
	case err != nil:
		return err
	}
	return reportInstalled(cmd, lib, result, "Imported")
}

// waitForSetup waits for an imported app's setup, which downloads toolchains
// and installs dependencies, and reports how it went.
func waitForSetup(cmd *cobra.Command, lib *library.Library, id string) error {
	out := cmd.OutOrStdout()
	logs := lib.Logs(id)
	if _, err := fmt.Fprintf(out, "Setting up (this can take a few minutes the first time; log in %s)\n", logs); err != nil {
		return err
	}
	lib.WaitForSetups()
	app, err := lib.App(cmd.Context(), id)
	if err != nil {
		return err
	}
	switch {
	case app.Incoming != nil:
		retry, _, retryErr := retryCommand(cmd, lib, app)
		_, err = fmt.Fprintf(out, "Setup failed, so %s stays on version %s; see the newest log in %s\n"+
			"To try again, run: %s\n", app.Name, app.Version, logs, retry)
		err = errors.Join(err, retryErr)
		return errors.Join(err, errReported)
	case app.Status == library.StatusSetupFailed:
		_, err = fmt.Fprintf(out, "Setup failed; see the newest log in %s\nTo try again, run: cubby update --retry %s\n", logs, id)
		return errors.Join(err, errReported)
	}
	_, err = fmt.Fprintf(out, "Ready: %s is on version %s\n", app.Name, app.Version)
	return err
}
