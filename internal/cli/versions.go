package cli

import (
	"errors"
	"fmt"
	"slices"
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

// setupFailed reports whether the setup of an app, or of its incoming version,
// failed.
func setupFailed(app library.App) bool {
	if app.Incoming != nil {
		return app.Incoming.Status == library.StatusSetupFailed
	}
	return app.Status == library.StatusSetupFailed
}

// retryCommand is the command that tries an app's failed setup again. An
// incoming version older than the current one is a rollback, which only
// another rollback goes on with.
func retryCommand(cmd *cobra.Command, lib *library.Library, app library.App) (command string, rollback bool, err error) {
	if app.Incoming != nil {
		versions, err := lib.Versions(cmd.Context(), app.ID) // newest first
		if err != nil {
			return "", false, err
		}
		current := slices.IndexFunc(versions, func(v library.VersionInfo) bool { return v.Current })
		incoming := slices.IndexFunc(versions, func(v library.VersionInfo) bool { return v.ID == app.Incoming.ID })
		if incoming > current {
			return fmt.Sprintf("cubby rollback %s %s", app.ID, app.Incoming.Version), true, nil
		}
	}
	return "cubby update --retry " + app.ID, false, nil
}

// retrySetup tries an app's failed setup again, unless it's a rollback's.
func retrySetup(cmd *cobra.Command, lib *library.Library, app library.App) error {
	command, rollback, err := retryCommand(cmd, lib, app)
	if err != nil {
		return err
	}
	if rollback {
		return fmt.Errorf("going back to %s %s failed in its setup, and isn't an update; to try it again, run: %s",
			app.Name, app.Incoming.Version, command)
	}
	if err := lib.RetrySetup(cmd.Context(), app.ID); err != nil {
		return err
	}
	return waitForSetup(cmd, lib, app.ID)
}

// nothingNewer ends an update that found nothing newer, saying so with found.
// If there's a setup that failed, it's tried again.
func nothingNewer(cmd *cobra.Command, lib *library.Library, app library.App, found string) error {
	out := cmd.OutOrStdout()
	if _, err := fmt.Fprintln(out, found); err != nil || !setupFailed(app) {
		return err
	}
	command, rollback, err := retryCommand(cmd, lib, app)
	if err != nil {
		return err
	}
	if rollback {
		_, err := fmt.Fprintf(out, "Going back to version %s failed in its setup; to try it again, run: %s\n", app.Incoming.Version, command)
		return err
	}
	return retrySetup(cmd, lib, app)
}

// noteReplaced says so if an update took the place of one whose setup had
// failed, and how to get back to it.
func noteReplaced(cmd *cobra.Command, lib *library.Library, before library.App) error {
	if before.Incoming == nil {
		return nil
	}
	after, err := lib.App(cmd.Context(), before.ID)
	if err != nil {
		return err
	}
	versions, err := lib.Versions(cmd.Context(), before.ID)
	if err != nil {
		return err
	}
	kept := after.Incoming != nil && after.Incoming.ID == before.Incoming.ID ||
		slices.ContainsFunc(versions, func(v library.VersionInfo) bool { return v.Current && v.ID == before.Incoming.ID })
	if kept {
		return nil
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "This replaced version %s, whose setup had failed; to go to that one instead, run: cubby rollback %s %s\n",
		before.Incoming.Version, before.ID, before.Incoming.Version)
	return err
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
	// Several imports can share a version number. Take the one whose setup
	// failed, which this is how to retry, or else the newest.
	app, err := lib.App(cmd.Context(), args[0])
	if err != nil {
		return library.VersionInfo{}, err
	}
	if app.Incoming != nil && app.Incoming.Version == args[1] {
		return library.VersionInfo{ID: app.Incoming.ID, Version: app.Incoming.Version}, nil
	}
	for _, v := range versions {
		if v.Version == args[1] {
			return v, nil
		}
	}
	return library.VersionInfo{}, fmt.Errorf("%s has no installed version %s (see cubby versions %s)", args[0], args[1], args[0])
}

func newUpdateCmd() *cobra.Command {
	var yes, retry bool
	cmd := &cobra.Command{
		Use:   "update <app-id>",
		Short: "Update an app from its folder or from GitHub",
		Long: `Update imports an app again from the folder it came from, or, for apps from
GitHub, shows what the newest commit will run and asks before installing it.
The previous version is kept, so cubby rollback can undo it; if the update needs
setup and that fails, the app stays on the version it had. Updating again gets
whatever is newest by then, or if nothing is newer, tries the failed setup
again. With --retry, it only tries the failed setup again, wherever that version
came from.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withLibrary(cmd, func(lib *library.Library) error {
				ctx := cmd.Context()
				out := cmd.OutOrStdout()
				app, err := lib.App(ctx, args[0])
				if err != nil {
					return err
				}
				if retry {
					return retrySetup(cmd, lib, app)
				}
				switch app.Source.Kind {
				case "github":
					session := github.DefaultSession()
					lib.UseGitHub(github.NewClient(session), session.SignedIn)
					review, _, err := lib.PrepareUpdate(ctx, app.ID)
					if errors.Is(err, library.ErrUpToDate) {
						return nothingNewer(cmd, lib, app, app.Name+" is up to date")
					}
					if err != nil {
						return err
					}
					return errors.Join(installReviewed(cmd, lib, review, yes), noteReplaced(cmd, lib, app))
				case "file":
					if setupFailed(app) {
						return nothingNewer(cmd, lib, app, app.Name+" came from a .cubby file, so there's nothing newer to get")
					}
				}

				result, err := lib.UpdateFromSource(ctx, app.ID)
				if werr := writeDiagnostics(out, result.Diagnostics); werr != nil {
					return werr
				}
				if err != nil {
					return err
				}
				if result.Unchanged {
					return nothingNewer(cmd, lib, *result.App, fmt.Sprintf("%s %s is already in your library, unchanged", app.Name, app.Version))
				}
				return errors.Join(reportInstalled(cmd, lib, result, "Updated"), noteReplaced(cmd, lib, app))
			})
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "install a GitHub update without asking")
	cmd.Flags().BoolVar(&retry, "retry", false, "only try a failed setup again")
	return cmd
}
