package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Joh221105/cubby/internal/bundle"
	"github.com/Joh221105/cubby/internal/library"
)

// isBundle reports whether an import argument is a .cubby file.
func isBundle(arg string) bool {
	info, err := os.Stat(arg)
	return err == nil && !info.IsDir() && strings.EqualFold(filepath.Ext(arg), bundle.Ext)
}

// importBundle shows what a .cubby file will run and installs it once the
// user agrees.
func importBundle(cmd *cobra.Command, lib *library.Library, path string, yes bool) error {
	review, result, err := lib.PrepareFile(cmd.Context(), path)
	if werr := writeDiagnostics(cmd.OutOrStdout(), result.Diagnostics); werr != nil {
		return werr
	}
	if err != nil {
		return err
	}
	return installReviewed(cmd, lib, review, yes)
}

func newExportCmd() *cobra.Command {
	var output string
	cmd := &cobra.Command{
		Use:   "export <app-id>",
		Short: "Write an app to a .cubby file to share it",
		Long: `Export writes the app's current version to a .cubby file that anyone with Cubby
can install. It holds the files the app was installed with, never its setup
output or its data. Files aren't signed yet, and the recipient's review says so.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withLibraryReadOnly(cmd, func(lib *library.Library) error {
				ctx := cmd.Context()
				path := output
				if path == "" {
					name, err := lib.ExportName(ctx, args[0])
					if err != nil {
						return err
					}
					path = name
				}
				result, err := lib.Export(ctx, args[0], path)
				if err != nil {
					return err
				}
				out := cmd.OutOrStdout()
				if _, err := fmt.Fprintf(out, "Wrote %s (%s)\n", result.Path, size(result.Size)); err != nil {
					return err
				}
				if result.Large {
					_, err = fmt.Fprintln(out, "That's large for an app; it may include build output or dependencies. "+
						"Add them to [package].exclude in cubby.toml.")
				}
				return err
			})
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", "where to write the file (default: <name>-<version>.cubby here)")
	return cmd
}

// size formats a byte count for people.
func size(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}
