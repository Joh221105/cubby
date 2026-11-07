package cli

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/spf13/cobra"

	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/library"
	"github.com/Joh221105/cubby/internal/manifest"
)

func newImportCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "import <path>",
		Short: "Add an app to your library",
		Long: `Import copies the app at path (its folder, or the cubby.toml inside it) into
your library as a new version. Importing code that hasn't changed does nothing,
and the previous version is kept.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			ctx := cmd.Context()
			l, err := layout.Default()
			if err != nil {
				return err
			}
			lib, err := library.Open(ctx, l, nil)
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, lib.Close()) }()

			result, err := lib.Import(ctx, args[0])
			out := cmd.OutOrStdout()
			if werr := writeDiagnostics(out, result.Diagnostics); werr != nil {
				return werr
			}
			switch {
			case errors.Is(err, library.ErrInvalidManifest):
				_, err = fmt.Fprintf(out, "Not imported: %s\n", plural(result.Diagnostics.Count(manifest.SeverityError), "error"))
				return errors.Join(err, errReported)
			case errors.Is(err, fs.ErrNotExist):
				return fmt.Errorf("no %s found at %s", manifest.FileName, args[0])
			case err != nil:
				return err
			}

			app := result.App
			if result.Unchanged {
				_, err = fmt.Fprintf(out, "%s %s is already in your library, unchanged\n", app.Name, app.Version)
				return err
			}
			if _, err := fmt.Fprintf(out, "Imported %s %s (%s)\n", app.Name, app.Version, app.ID); err != nil {
				return err
			}
			if app.Status != library.StatusInstalling {
				return nil
			}
			return waitForSetup(cmd, lib, app.ID)
		},
	}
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
	apps, err := lib.Apps(cmd.Context())
	if err != nil {
		return err
	}
	for _, app := range apps {
		if app.ID != id {
			continue
		}
		if app.Status == library.StatusSetupFailed {
			_, err := fmt.Fprintf(out, "Setup failed; see the newest log in %s\n", logs)
			return errors.Join(err, errReported)
		}
		_, err := fmt.Fprintln(out, "Ready")
		return err
	}
	return nil
}
