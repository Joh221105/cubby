package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/scaffold"
)

func newInitCmd() *cobra.Command {
	var printOnly bool
	cmd := &cobra.Command{
		Use:   "init [path]",
		Short: "Write a cubby.toml for an existing project",
		Long: `Init looks at the project in path (default: the current folder) and writes a
commented cubby.toml with what it could work out filled in. It never replaces
an existing cubby.toml. Review the file, then run ` + "`cubby validate`" + `.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) == 1 {
				dir = args[0]
			}
			abs, err := filepath.Abs(dir)
			if err != nil {
				return err
			}
			if info, err := os.Stat(abs); err != nil || !info.IsDir() {
				return fmt.Errorf("%s is not a folder", dir)
			}

			draft := scaffold.Detect(abs, author())
			out := cmd.OutOrStdout()
			if printOnly {
				_, err := out.Write(scaffold.Render(draft))
				return err
			}

			target := filepath.Join(abs, manifest.FileName)
			// O_EXCL refuses anything already there, a link included, even
			// one to nowhere, rather than writing through it out of the folder.
			f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if errors.Is(err, fs.ErrExist) {
				return fmt.Errorf("%s already exists; edit it, or delete it to start over", target)
			}
			if err != nil {
				return err
			}
			_, err = f.Write(scaffold.Render(draft))
			if err = errors.Join(err, f.Close()); err != nil {
				return err
			}
			return writeInitSummary(out, dir, target, draft)
		},
	}
	cmd.Flags().BoolVar(&printOnly, "print", false, "print the draft instead of writing it")
	return cmd
}

func writeInitSummary(w io.Writer, dir, target string, d scaffold.Draft) error {
	var lines []string
	lines = append(lines, "Wrote "+target)
	if len(d.Notes) > 0 {
		lines = append(lines, "", "Check these guesses:")
		for _, note := range d.Notes {
			lines = append(lines, "  - "+note)
		}
	}
	lines = append(lines, "", fmt.Sprintf("Then run `cubby validate %s` and `cubby import %s`.", dir, dir))
	for _, line := range lines {
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}

// author is the user's login name, used in drafted app IDs.
func author() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return filepath.Base(u.Username) // drop a Windows domain ("DOMAIN\john")
	}
	return "me"
}
