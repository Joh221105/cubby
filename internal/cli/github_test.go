package cli

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/github/githubtest"
	"github.com/Joh221105/cubby/internal/layout"
)

// fakeGitHub points the CLI at a fake GitHub holding the textbook app.
func fakeGitHub(t *testing.T, private bool) *githubtest.Server {
	t.Helper()
	t.Setenv(layout.HomeEnv, t.TempDir())
	gh := githubtest.New(t)
	gh.Push("john/textbook", private, "main", "aaaaaaa1",
		map[string]string{"cubby.toml": validManifest, "site/index.html": "<h1>hi</h1>"})
	t.Setenv("CUBBY_GITHUB_API_URL", gh.URL)
	// Never the developer's own sign-in.
	t.Setenv(github.TokenEnv, "")
	keyring.MockInit()
	return gh
}

func TestImportFromGitHubAsksFirst(t *testing.T) {
	fakeGitHub(t, false)

	code, stdout, stderr := runWithInput(t, "n\n", "import", "github:john/textbook")
	if code != 0 || !strings.Contains(stdout, "Publisher   john") || !strings.Contains(stdout, "Install? [y/N]") ||
		strings.Contains(stdout, "Installed") {
		t.Fatalf("declined import: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
	}

	code, stdout, stderr = runWithInput(t, "y\n", "import", "https://github.com/john/textbook")
	if code != 0 || !strings.Contains(stdout, "Installed Interactive Textbook 1.0.0") {
		t.Fatalf("accepted import: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
	}

	code, stdout, _ = run(t, "import", "--yes", "cubby://install?repo=john%2Ftextbook")
	if code != 0 || !strings.Contains(stdout, "already in your library, unchanged") {
		t.Errorf("install link: exit %d, stdout:\n%s", code, stdout)
	}
}

func TestImportFromAPrivateRepository(t *testing.T) {
	fakeGitHub(t, true)

	code, _, stderr := run(t, "import", "--yes", "github:john/textbook")
	if code != 1 || !strings.Contains(stderr, "sign in to GitHub") || !strings.Contains(stderr, "cubby login") {
		t.Errorf("signed out: exit %d, stderr %q", code, stderr)
	}

	t.Setenv(github.TokenEnv, githubtest.Token)
	code, stdout, stderr := run(t, "import", "--yes", "github:john/textbook")
	if code != 0 || !strings.Contains(stdout, "(private)") || !strings.Contains(stdout, "Installed") {
		t.Errorf("signed in: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
	}
}

func TestImportWithoutAccessToAPrivateRepository(t *testing.T) {
	gh := fakeGitHub(t, true)
	gh.Revoke("john/textbook")
	t.Setenv(github.TokenEnv, githubtest.Token)

	code, _, stderr := run(t, "import", "--yes", "github:john/textbook")
	if code != 1 || !strings.Contains(stderr, "ask the owner to invite you") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

// setupApp is an app whose setup runs command, as a repository's files.
func setupApp(version, command string) map[string]string {
	return map[string]string{"run": "", "cubby.toml": `schema = 1
[app]
id = "dev.john.textbook"
name = "Interactive Textbook"
version = "` + version + `"
[runtime]
kind = "native"
[setup]
run = "` + command + `"
[launch]
type = "window"
run = "run"
`}
}

// untilNeeded fails until the app's data folder holds a file called "needed".
var untilNeeded = map[bool]string{
	false: `test -f $CUBBY_DATA_DIR/needed`,
	true:  `if not exist $CUBBY_DATA_DIR\\needed exit 1`,
}[runtime.GOOS == "windows"]

// A failed setup says how to try again, and doing that does: for an update,
// and for a first install, which has nothing to update to.
func TestRetryingAFailedSetupFromTheTerminal(t *testing.T) {
	const retry = "cubby update dev.john.textbook"
	for name, update := range map[string]bool{"an update": true, "a first install": false} {
		t.Run(name, func(t *testing.T) {
			gh := fakeGitHub(t, false)
			if update {
				if code, stdout, stderr := run(t, "import", "-y", "github:john/textbook"); code != 0 {
					t.Fatalf("import: %s%s", stdout, stderr)
				}
			}
			gh.Push("john/textbook", false, "main", "bbbbbbb2", setupApp("1.1.0", untilNeeded))
			args := []string{"import", "-y", "github:john/textbook"}
			if update {
				args = []string{"update", "-y", "dev.john.textbook"}
			}
			for range 2 {
				if code, stdout, stderr := run(t, args...); code != 1 || !strings.Contains(stdout, "Setup failed") || !strings.Contains(stdout, retry) {
					t.Errorf("failed setup: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
				}
				args = []string{"update", "-y", "dev.john.textbook"}
			}
			needed := filepath.Join(os.Getenv(layout.HomeEnv), "data", "dev.john.textbook", "needed")
			if err := errors.Join(os.MkdirAll(filepath.Dir(needed), 0o755), os.WriteFile(needed, nil, 0o644)); err != nil {
				t.Fatal(err)
			}
			if code, stdout, stderr := run(t, args...); code != 0 || !strings.Contains(stdout, "is on version 1.1.0") {
				t.Errorf("retry: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
			}
			if code, stdout, _ := run(t, args...); code != 0 || !strings.Contains(stdout, "up to date") {
				t.Errorf("after it worked: exit %d, stdout:\n%s", code, stdout)
			}
		})
	}
}

// A .cubby file has no source to update from, but its setup can be retried.
func TestRetryingAFilesSetupFromTheTerminal(t *testing.T) {
	t.Setenv(layout.HomeEnv, t.TempDir())
	files := setupApp("1.0.0", untilNeeded)
	dir := appFolder(t, files["cubby.toml"], "run")
	run(t, "import", dir) // whose setup fails here too
	file := filepath.Join(t.TempDir(), "textbook.cubby")
	if code, stdout, stderr := run(t, "export", "dev.john.textbook", "-o", file); code != 0 {
		t.Fatalf("export: %s%s", stdout, stderr)
	}
	t.Setenv(layout.HomeEnv, t.TempDir()) // another machine
	if code, stdout, _ := run(t, "import", "-y", file); code != 1 || !strings.Contains(stdout, "cubby update dev.john.textbook") {
		t.Errorf("import: exit %d, stdout:\n%s", code, stdout)
	}
	needed := filepath.Join(os.Getenv(layout.HomeEnv), "data", "dev.john.textbook", "needed")
	if err := errors.Join(os.MkdirAll(filepath.Dir(needed), 0o755), os.WriteFile(needed, nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := run(t, "update", "dev.john.textbook"); code != 0 || !strings.Contains(stdout, "Ready") {
		t.Errorf("retry: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
	}
	if code, _, stderr := run(t, "update", "dev.john.textbook"); code != 1 || !strings.Contains(stderr, "didn't come from a folder") {
		t.Errorf("with nothing to retry: exit %d, stderr %q", code, stderr)
	}
}
