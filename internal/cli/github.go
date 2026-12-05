package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/library"
)

// isGitHubRef reports whether an import argument names a GitHub repository
// rather than a folder. A bare owner/repo could be a relative path, so it
// needs the github: prefix.
func isGitHubRef(arg string) bool {
	for _, prefix := range []string{"github:", "github.com/", "https://github.com/", "http://github.com/", "cubby://"} {
		if strings.HasPrefix(arg, prefix) {
			return true
		}
	}
	return false
}

// importGitHub downloads an app, shows what it will run, and installs it
// once the user agrees.
func importGitHub(cmd *cobra.Command, lib *library.Library, arg string, yes bool) error {
	ctx := cmd.Context()
	out := cmd.OutOrStdout()
	if strings.HasPrefix(arg, "cubby://") {
		ref, err := github.ParseInstallLink(arg)
		if err != nil {
			return err
		}
		arg = ref.String()
	}
	session := github.DefaultSession()
	lib.UseGitHub(github.NewClient(session), session.SignedIn)

	if _, err := fmt.Fprintf(out, "Downloading %s...\n", strings.TrimPrefix(arg, "github:")); err != nil {
		return err
	}
	review, result, err := lib.PrepareGitHub(ctx, arg)
	if werr := writeDiagnostics(out, result.Diagnostics); werr != nil {
		return werr
	}
	if errors.Is(err, library.ErrNeedsSignIn) {
		return fmt.Errorf("%w (run cubby login)", err)
	}
	if err != nil {
		return err
	}
	return installReviewed(cmd, lib, review, yes)
}

// installReviewed prints a review, asks unless yes is set, and installs.
func installReviewed(cmd *cobra.Command, lib *library.Library, review library.Review, yes bool) error {
	out := cmd.OutOrStdout()
	if err := writeReview(out, review); err != nil {
		return err
	}
	if !yes {
		question := "Install?"
		if review.Update {
			question = "Update?"
		}
		ok, err := confirm(cmd.InOrStdin(), out, question)
		if err != nil || !ok {
			return errors.Join(err, lib.Discard(review.ID))
		}
	}
	result, err := lib.Install(cmd.Context(), review.ID)
	if err != nil {
		return err
	}
	return reportInstalled(cmd, lib, result, "Installed")
}

// reportInstalled says what an import or install did, and waits for the
// app's setup if it has one.
func reportInstalled(cmd *cobra.Command, lib *library.Library, result library.ImportResult, verb string) error {
	out := cmd.OutOrStdout()
	app := result.App
	if result.Unchanged {
		_, err := fmt.Fprintf(out, "%s %s is already in your library, unchanged\n", app.Name, app.Version)
		return err
	}
	version := app.Version
	if app.Incoming != nil {
		version, verb = app.Incoming.Version, "Copied"
	}
	if _, err := fmt.Fprintf(out, "%s %s %s (%s)\n", verb, app.Name, version, app.ID); err != nil {
		return err
	}
	// A setup this started can be at any stage by now, even done; one that
	// was already running shows as installing. A version with no setup step
	// has nothing to wait for.
	if result.SetupStarted || app.Status == library.StatusInstalling || app.Incoming != nil {
		return waitForSetup(cmd, lib, app.ID)
	}
	return nil
}

// writeReview prints what an app from GitHub will do, before it runs.
func writeReview(w io.Writer, r library.Review) error {
	visibility := "public"
	if r.Private {
		visibility = "private"
	}
	action := "Install"
	if r.Update {
		action = "Update " + r.FromVersion + " to"
	}
	network := r.Network
	if network == "" {
		network = "not declared"
	}
	lines := []string{fmt.Sprintf("%s %s %s", action, r.Name, r.Version)}
	if r.Source == "file" {
		lines = append(lines,
			fmt.Sprintf("  From        %s", r.File),
			"  Publisher   unknown: .cubby files aren't signed, so only install files from people you trust")
	} else {
		lines = append(lines,
			fmt.Sprintf("  From        github.com/%s (%s) at %s, commit %s", r.Repo, visibility, r.Ref, r.Commit[:min(7, len(r.Commit))]),
			fmt.Sprintf("  Publisher   %s", r.Publisher))
	}
	lines = append(lines,
		fmt.Sprintf("  Runtime     %s", r.Runtime),
		fmt.Sprintf("  Network     %s", network))
	for i, step := range r.Setup {
		label := ""
		if i == 0 {
			label = "Setup"
		}
		lines = append(lines, fmt.Sprintf("  %-11s %s", label, step))
	}
	lines = append(lines, fmt.Sprintf("  Launch      %s", r.Launch))
	for i, env := range r.Env {
		label := ""
		if i == 0 {
			label = "Environment"
		}
		lines = append(lines, fmt.Sprintf("  %-11s %s", label, env))
	}
	if len(r.Changes) > 0 {
		lines = append(lines, "  Changes:")
		for _, c := range r.Changes {
			lines = append(lines, "    - "+c)
		}
	}
	lines = append(lines, "Nothing runs until you install it.")
	_, err := fmt.Fprintln(w, strings.Join(lines, "\n"))
	return err
}

// confirm asks a yes/no question; anything but yes is no.
func confirm(in io.Reader, out io.Writer, question string) (bool, error) {
	if _, err := fmt.Fprintf(out, "%s [y/N] ", question); err != nil {
		return false, err
	}
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes", nil
}

func newLoginCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: "Sign in to GitHub to install apps from private repositories",
		Long: `Login signs in to GitHub with a one-time code you enter on github.com. Cubby
never sees your password. The sign-in is kept in your OS keychain and can only
read repositories where the Cubby GitHub App is installed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			out := cmd.OutOrStdout()
			session := github.DefaultSession()
			code, err := session.Flow.Start(ctx)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(out, "Open %s and enter the code %s\n", code.VerificationURI, code.UserCode); err != nil {
				return err
			}
			token, err := session.Flow.Wait(ctx, code)
			if err != nil {
				return err
			}
			if err := session.SignIn(token); err != nil {
				return err
			}
			return writeAccount(ctx, out, session)
		},
	}
}

func writeAccount(ctx context.Context, w io.Writer, session *github.Session) error {
	login, err := github.NewClient(session).User(ctx)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "Signed in to GitHub as %s\n", login)
	return err
}

func newLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Sign out of GitHub",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := github.DefaultSession().SignOut(); err != nil {
				return err
			}
			_, err := fmt.Fprintln(cmd.OutOrStdout(), "Signed out of GitHub")
			return err
		},
	}
}
