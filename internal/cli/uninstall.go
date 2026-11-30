package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Joh221105/cubby/internal/library"
)

func newUninstallCmd() *cobra.Command {
	var yes, deleteData bool
	cmd := &cobra.Command{
		Use:   "uninstall <app-id>",
		Short: "Remove an app from your library",
		Long: `Uninstall removes an app: every installed version, its logs, and its launch
history. It asks first. The app's saved data is kept, so installing the app again
picks up where it left off; --delete-data deletes that too, which can't be undone.
The app must not be running.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withLibrary(cmd, func(lib *library.Library) error {
				ctx := cmd.Context()
				out := cmd.OutOrStdout()
				app, err := lib.App(ctx, args[0])
				if err != nil {
					return err
				}
				if !yes {
					question := fmt.Sprintf("Uninstall %s (%s) and keep its data?", app.Name, app.ID)
					if deleteData {
						question = fmt.Sprintf("Uninstall %s (%s) and delete its data for good?", app.Name, app.ID)
					}
					if ok, err := confirm(cmd.InOrStdin(), out, question); err != nil || !ok {
						_, werr := fmt.Fprintln(out, "Not uninstalled")
						return errors.Join(err, werr)
					}
				}
				result, err := lib.Uninstall(ctx, app.ID, deleteData)
				if err != nil {
					return err
				}
				if _, err := fmt.Fprintf(out, "Uninstalled %s (%s freed)\n", result.Name, size(result.Bytes)); err != nil {
					return err
				}
				if result.DataDir != "" {
					_, err = fmt.Fprintf(out, "Its data is still in %s\n", result.DataDir)
				}
				return err
			})
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "uninstall without asking")
	cmd.Flags().BoolVar(&deleteData, "delete-data", false, "also delete everything the app saved")
	return cmd
}

func newCleanCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "clean",
		Short: "Free up disk space",
		Long: `Clean removes what no app needs: versions older than each app's current and
previous ones, Node and Python downloads no app uses, and logs over 30 days old.
It never touches apps' data, or apps that are running. Removed versions can't be
rolled back to. --dry-run shows what it would remove without removing it.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if dryRun {
				return withLibraryReadOnly(cmd, func(lib *library.Library) error {
					plan, err := lib.Reclaimable(cmd.Context())
					return errors.Join(err, writeCleanup(cmd, plan, err != nil, "Would remove", "would be freed"))
				})
			}
			return withLibrary(cmd, func(lib *library.Library) error {
				done, err := lib.FreeUpSpace(cmd.Context())
				return errors.Join(err, writeCleanup(cmd, done, err != nil, "Removed", "freed"))
			})
		},
	}
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would be removed, without removing it")
	return cmd
}

// writeCleanup lists what a cleanup removed or would remove.
func writeCleanup(cmd *cobra.Command, c library.Cleanup, failed bool, verb, freed string) error {
	out := cmd.OutOrStdout()
	if len(c.Items) == 0 && failed {
		return nil // the error says it all
	}
	for _, item := range c.Items {
		if _, err := fmt.Fprintf(out, "%s %s (%s)\n", verb, item.Label, size(item.Bytes)); err != nil {
			return err
		}
	}
	if len(c.Items) == 0 {
		_, err := fmt.Fprintln(out, "Nothing to clean up")
		return err
	}
	_, err := fmt.Fprintf(out, "%s %s\n", size(c.Bytes), freed)
	return err
}
