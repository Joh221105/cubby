package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/spf13/cobra"

	"github.com/Joh221105/cubby/internal/manifest"
)

func newValidateCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "validate [path]",
		Short: "Check an app's cubby.toml",
		Long: `Validate checks an app's manifest. path is the app folder (default: the
current folder) or the manifest file itself. Validate also checks that the
files the manifest references exist, and exits with status 1 on any error.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			m, diags, err := manifest.Load(path)
			if errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("no %s found at %s", manifest.FileName, path)
			}
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			if asJSON {
				err = writeJSON(out, m, diags)
			} else {
				err = writeText(out, m, diags)
			}
			if err != nil {
				return err
			}
			if diags.HasErrors() {
				return errReported
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the result as JSON")
	return cmd
}

func writeText(w io.Writer, m *manifest.Manifest, diags manifest.Diagnostics) error {
	if err := writeDiagnostics(w, diags); err != nil {
		return err
	}
	errs, warnings := diags.Count(manifest.SeverityError), diags.Count(manifest.SeverityWarning)
	var err error
	if m == nil {
		_, err = fmt.Fprintf(w, "Invalid: %s, %s\n", plural(errs, "error"), plural(warnings, "warning"))
	} else {
		_, err = fmt.Fprintf(w, "Valid: %s %s (%s), %s\n",
			m.App.Name, m.App.Version, m.App.ID, plural(warnings, "warning"))
	}
	return err
}

// validateResult is the --json output.
type validateResult struct {
	Valid       bool                 `json:"valid"`
	App         *appSummary          `json:"app"`
	Diagnostics manifest.Diagnostics `json:"diagnostics"`
}

type appSummary struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

func writeJSON(w io.Writer, m *manifest.Manifest, diags manifest.Diagnostics) error {
	result := validateResult{Valid: m != nil, Diagnostics: diags}
	if result.Diagnostics == nil {
		result.Diagnostics = manifest.Diagnostics{} // print [] rather than null
	}
	if m != nil {
		result.App = &appSummary{ID: m.App.ID, Name: m.App.Name, Version: m.App.Version}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(result)
}

// writeDiagnostics prints each diagnostic followed by a blank line.
func writeDiagnostics(w io.Writer, diags manifest.Diagnostics) error {
	for _, d := range diags {
		if _, err := fmt.Fprintf(w, "%s\n\n", d); err != nil {
			return err
		}
	}
	return nil
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
