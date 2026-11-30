package cli

import (
	"errors"
	"fmt"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/library"
)

// errInUse explains why a command that changes the library can't run beside
// the process that owns it.
var errInUse = errors.New("your library is in use: Cubby is open, or another cubby command is running, and only one " +
	"of them can change it at a time. Quit Cubby, or wait for the command, and try again")

// withLibrary opens the library for one command that changes it, and closes
// it afterwards. While the desktop app or another command has it open, it
// fails instead: changing it under them would stop the apps they're running.
func withLibrary(cmd *cobra.Command, run func(lib *library.Library) error) error {
	return openLibrary(cmd, library.Options{}, run)
}

// withLibraryReadOnly opens the library for one command that only reads it,
// which works while Cubby is open.
func withLibraryReadOnly(cmd *cobra.Command, run func(lib *library.Library) error) error {
	return openLibrary(cmd, library.Options{ReadOnly: true}, run)
}

func openLibrary(cmd *cobra.Command, opts library.Options, run func(lib *library.Library) error) (err error) {
	l, err := layout.Default()
	if err != nil {
		return err
	}
	lib, err := library.OpenWith(cmd.Context(), l, opts)
	if errors.Is(err, library.ErrInUse) {
		return errInUse
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lib.Close()) }()
	return run(lib)
}

func newVersionsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "versions <app-id>",
		Short: "List an app's installed versions",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withLibraryReadOnly(cmd, func(lib *library.Library) error {
				versions, err := lib.Versions(cmd.Context(), args[0])
				if err != nil {
					return err
				}
				w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
				for _, v := range versions {
					state := ""
					switch {
					case v.Current:
						state = "current"
					case v.SetupStatus == "failed":
						state = "setup failed"
					}
					imported := time.UnixMilli(v.ImportedAt).Format("2006-01-02 15:04")
					if _, err := fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", v.Version, imported, v.Source.Label, state); err != nil {
						return err
					}
				}
				return w.Flush()
			})
		},
	}
}

func newRollbackCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "rollback <app-id> [version]",
		Short: "Go back to the version installed before the current one",
		Long: `Rollback makes an earlier installed version current again: the one before the
current version, or the given version number. Nothing is reinstalled, and the
app's data is kept. The app must not be running. A version whose setup failed is
set up again first.`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withLibrary(cmd, func(lib *library.Library) error {
				ctx := cmd.Context()
				target, err := rollbackTarget(cmd, lib, args)
				if err != nil {
					return err
				}
				if err := lib.UseVersion(ctx, args[0], target.ID); err != nil {
					return err
				}
				app, err := lib.App(ctx, args[0])
				if err != nil {
					return err
				}
				if app.Incoming != nil {
					return waitForSetup(cmd, lib, app.ID)
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s is back on version %s\n", args[0], target.Version)
				return err
			})
		},
	}
}

// setupFailed reports whether the setup of an app, or of its update, failed.
func setupFailed(app library.App) bool {
	if app.Incoming != nil {
		return app.Incoming.Status == library.StatusSetupFailed
	}
	return app.Status == library.StatusSetupFailed
}

// retrySetup tries a failed setup again when there's nothing newer to get.
func retrySetup(cmd *cobra.Command, lib *library.Library, app library.App) error {
	if err := lib.RetrySetup(cmd.Context(), app.ID); err != nil {
		return err
	}
	return waitForSetup(cmd, lib, app.ID)
}

// rollbackTarget is the version a rollback switches to: the one named, or
// the one before the current version.
func rollbackTarget(cmd *cobra.Command, lib *library.Library, args []string) (library.VersionInfo, error) {
	if len(args) == 1 {
		app, err := lib.App(cmd.Context(), args[0])
		if err != nil {
			return library.VersionInfo{}, err
		}
		if app.Previous == nil {
			return library.VersionInfo{}, fmt.Errorf("%s has no earlier version", app.Name)
		}
		return library.VersionInfo{ID: app.Previous.ID, Version: app.Previous.Version}, nil
	}
	versions, err := lib.Versions(cmd.Context(), args[0])
	if err != nil {
		return library.VersionInfo{}, err
	}
	// Several imports can share a version number; take the newest.
	for _, v := range versions {
		if v.Version == args[1] {
			return v, nil
		}
	}
	return library.VersionInfo{}, fmt.Errorf("%s has no installed version %s (see cubby versions %s)", args[0], args[1], args[0])
}

func newUpdateCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "update <app-id>",
		Short: "Update an app from its folder or from GitHub",
		Long: `Update imports an app again from the folder it came from, or, for apps from
GitHub, shows what the newest commit will run and asks before installing it.
The previous version is kept, so cubby rollback can undo it; if the update needs
setup and that fails, the app stays on the version it had. Updating again then
tries again, with whatever is newest.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withLibrary(cmd, func(lib *library.Library) error {
				ctx := cmd.Context()
				out := cmd.OutOrStdout()
				app, err := lib.App(ctx, args[0])
				if err != nil {
					return err
				}
				switch app.Source.Kind {
				case "github":
					session := github.DefaultSession()
					lib.UseGitHub(github.NewClient(session), session.SignedIn)
					review, _, err := lib.PrepareUpdate(ctx, app.ID)
					if errors.Is(err, library.ErrUpToDate) {
						if setupFailed(app) {
							return retrySetup(cmd, lib, app)
						}
						_, err = fmt.Fprintf(out, "%s is up to date\n", app.Name)
						return err
					}
					if err != nil {
						return err
					}
					return installReviewed(cmd, lib, review, yes)
				case "file":
					if setupFailed(app) {
						return retrySetup(cmd, lib, app)
					}
				}

				result, err := lib.UpdateFromSource(ctx, app.ID)
				if werr := writeDiagnostics(out, result.Diagnostics); werr != nil {
					return werr
				}
				if err != nil {
					return err
				}
				return reportInstalled(cmd, lib, result, "Updated")
			})
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "install a GitHub update without asking")
	return cmd
}
