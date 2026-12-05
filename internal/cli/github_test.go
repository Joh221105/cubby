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
	const retry = "cubby update --retry dev.john.textbook"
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
			need(t)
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
	if code, stdout, _ := run(t, "import", "-y", file); code != 1 || !strings.Contains(stdout, "cubby update --retry dev.john.textbook") {
		t.Errorf("import: exit %d, stdout:\n%s", code, stdout)
	}
	need(t)
	if code, stdout, stderr := run(t, "update", "dev.john.textbook"); code != 0 || !strings.Contains(stdout, "Ready") {
		t.Errorf("retry: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
	}
	if code, _, stderr := run(t, "update", "dev.john.textbook"); code != 1 || !strings.Contains(stderr, "didn't come from a folder") {
		t.Errorf("with nothing to retry: exit %d, stderr %q", code, stderr)
	}
}

// failedFileOverFolder is the textbook from a folder, with an update from a
// .cubby file whose setup failed. It returns the folder.
func failedFileOverFolder(t *testing.T) string {
	t.Helper()
	t.Setenv(layout.HomeEnv, t.TempDir())
	run(t, "import", appFolder(t, setupApp("2.0.0", untilNeeded)["cubby.toml"], "run"))
	file := filepath.Join(t.TempDir(), "textbook.cubby")
	if code, stdout, stderr := run(t, "export", "dev.john.textbook", "-o", file); code != 0 {
		t.Fatalf("export: %s%s", stdout, stderr)
	}
	t.Setenv(layout.HomeEnv, t.TempDir())
	dir := appFolder(t, validManifest, "site/index.html")
	if code, stdout, stderr := run(t, "import", dir); code != 0 {
		t.Fatalf("import: %s%s", stdout, stderr)
	}
	if code, stdout, _ := run(t, "import", "-y", file); code != 1 || !strings.Contains(stdout, "cubby update --retry dev.john.textbook") {
		t.Fatalf("failed update: exit %d, stdout:\n%s", code, stdout)
	}
	return dir
}

func need(t *testing.T) {
	t.Helper()
	needed := filepath.Join(os.Getenv(layout.HomeEnv), "data", "dev.john.textbook", "needed")
	if err := errors.Join(os.MkdirAll(filepath.Dir(needed), 0o755), os.WriteFile(needed, nil, 0o644)); err != nil {
		t.Fatal(err)
	}
}

func setVersion(t *testing.T, dir, manifest, version string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "cubby.toml"),
		[]byte(strings.Replace(manifest, `version = "1.0.0"`, `version = "`+version+`"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The failed update isn't from where the app's updates come from.
func TestRetryingAnUpdateFromAnotherSource(t *testing.T) {
	const id = "dev.john.textbook"
	for _, args := range [][]string{{"update", id}, {"update", "--retry", id}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			failedFileOverFolder(t) // the folder is unchanged
			for range 2 {
				if code, stdout, stderr := run(t, args...); code != 1 || !strings.Contains(stdout, "Setup failed, so Interactive Textbook stays on version 1.0.0") {
					t.Errorf("retry: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
				}
			}
			need(t)
			if code, stdout, stderr := run(t, args...); code != 0 || !strings.Contains(stdout, "is on version 2.0.0") {
				t.Errorf("retry: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
			}
			if code, _, stderr := run(t, "update", "--retry", id); code != 1 || !strings.Contains(stderr, "hasn't failed") {
				t.Errorf("with nothing to retry: exit %d, stderr %q", code, stderr)
			}
		})
	}

	t.Run("with something newer", func(t *testing.T) {
		dir := failedFileOverFolder(t)
		setVersion(t, dir, validManifest, "1.1.0")
		need(t)
		if code, stdout, stderr := run(t, "update", "--retry", id); code != 0 || !strings.Contains(stdout, "is on version 2.0.0") {
			t.Errorf("retry: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
		}

		dir = failedFileOverFolder(t)
		setVersion(t, dir, validManifest, "1.1.0")
		code, stdout, stderr := run(t, "update", id)
		if code != 0 || !strings.Contains(stdout, "Updated Interactive Textbook 1.1.0") || !strings.Contains(stdout, "cubby rollback "+id+" 2.0.0") {
			t.Errorf("update: exit %d, stdout:\n%s\nstderr %q; want the failed version mentioned", code, stdout, stderr)
		}
		need(t)
		if code, stdout, stderr := run(t, "rollback", id, "2.0.0"); code != 0 || !strings.Contains(stdout, "is on version 2.0.0") {
			t.Errorf("going back to it: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
		}
	})
}

// A rollback whose setup failed isn't an update.
func TestUpdatingAfterAFailedRollback(t *testing.T) {
	const id, again = "dev.john.textbook", "cubby rollback dev.john.textbook 1.0.0"
	installs := map[string]func(t *testing.T){
		"folder": func(t *testing.T) {
			t.Setenv(layout.HomeEnv, t.TempDir())
			dir := appFolder(t, setupApp("1.0.0", untilNeeded)["cubby.toml"], "run")
			run(t, "import", dir)
			setVersion(t, dir, validManifest, "1.1.0")
			if err := errors.Join(os.Mkdir(filepath.Join(dir, "site"), 0o755),
				os.WriteFile(filepath.Join(dir, "site", "index.html"), nil, 0o644)); err != nil {
				t.Fatal(err)
			}
			if code, stdout, stderr := run(t, "import", dir); code != 0 {
				t.Fatalf("import: %s%s", stdout, stderr)
			}
		},
		"github": func(t *testing.T) {
			gh := fakeGitHub(t, false)
			gh.Push("john/textbook", false, "main", "bbbbbbb2", setupApp("1.0.0", untilNeeded))
			run(t, "import", "-y", "github:john/textbook")
			gh.Push("john/textbook", false, "main", "ccccccc3", map[string]string{"site/index.html": "",
				"cubby.toml": strings.Replace(validManifest, `version = "1.0.0"`, `version = "1.1.0"`, 1)})
			if code, stdout, stderr := run(t, "update", "-y", id); code != 0 {
				t.Fatalf("update: %s%s", stdout, stderr)
			}
		},
		"file": func(t *testing.T) {
			t.Setenv(layout.HomeEnv, t.TempDir())
			dir := appFolder(t, strings.Replace(validManifest, `version = "1.0.0"`, `version = "1.1.0"`, 1), "site/index.html")
			run(t, "import", dir)
			file := filepath.Join(t.TempDir(), "textbook.cubby")
			run(t, "export", id, "-o", file)
			t.Setenv(layout.HomeEnv, t.TempDir())
			run(t, "import", appFolder(t, setupApp("1.0.0", untilNeeded)["cubby.toml"], "run"))
			if code, stdout, stderr := run(t, "import", "-y", file); code != 0 {
				t.Fatalf("import: %s%s", stdout, stderr)
			}
		},
	}
	for name, install := range installs {
		t.Run(name, func(t *testing.T) {
			install(t)
			if code, stdout, _ := run(t, "rollback", id, "1.0.0"); code != 1 || !strings.Contains(stdout, again) || strings.Contains(stdout, "--retry") {
				t.Errorf("failed rollback: exit %d, stdout:\n%s", code, stdout)
			}
			need(t) // so that trying again would work
			for _, args := range [][]string{{"update", "-y", id}, {"update", "--retry", id}} {
				_, stdout, stderr := run(t, args...)
				if !strings.Contains(stdout+stderr, again) {
					t.Errorf("%v doesn't say how to retry the rollback:\n%s%s", args, stdout, stderr)
				}
				if _, stdout, _ := run(t, "versions", id); !strings.HasPrefix(stdout, "1.1.0") || !strings.Contains(strings.Split(stdout, "\n")[0], "current") {
					t.Errorf("after %v:\n%s", args, stdout)
				}
			}
			if code, stdout, stderr := run(t, "rollback", id, "1.0.0"); code != 0 || !strings.Contains(stdout, "on version 1.0.0") {
				t.Errorf("retried rollback: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
			}
		})
	}
}

// A folder app's first install whose setup failed is tried again, to the end.
func TestUpdatingAFolderAppThatNeverWorked(t *testing.T) {
	const id = "dev.john.textbook"
	for range 5 { // whether or not the setup has begun by then
		t.Setenv(layout.HomeEnv, t.TempDir())
		dir := appFolder(t, setupApp("1.0.0", untilNeeded)["cubby.toml"], "run")
		if code, stdout, _ := run(t, "import", dir); code != 1 || !strings.Contains(stdout, "Setup failed") {
			t.Fatalf("import: exit %d, stdout:\n%s", code, stdout)
		}
		if code, stdout, stderr := run(t, "update", id); code != 1 || !strings.Contains(stdout, "Setup failed") {
			t.Errorf("update that fails again: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
		}
		need(t)
		if code, stdout, stderr := run(t, "update", id); code != 0 || !strings.Contains(stdout, "Ready: Interactive Textbook is on version 1.0.0") {
			t.Errorf("update that works: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
		}
	}
}

// An update whose new version has no setup step doesn't say it's setting up,
// even when the version before it had one.
func TestUpdateWithoutSetupDoesntWait(t *testing.T) {
	gh := fakeGitHub(t, false)
	always := map[bool]string{false: "true", true: "exit 0"}[runtime.GOOS == "windows"]
	gh.Push("john/textbook", false, "main", "bbbbbbb2", setupApp("1.0.0", always))
	if code, stdout, stderr := run(t, "import", "-y", "github:john/textbook"); code != 0 || !strings.Contains(stdout, "Setting up") {
		t.Fatalf("import: exit %d, stdout:\n%s%s", code, stdout, stderr)
	}
	gh.Push("john/textbook", false, "main", "ccccccc3", map[string]string{"site/index.html": "",
		"cubby.toml": strings.Replace(validManifest, `version = "1.0.0"`, `version = "1.1.0"`, 1)})
	code, stdout, stderr := run(t, "update", "-y", "dev.john.textbook")
	if code != 0 || strings.Contains(stdout, "Setting up") || !strings.Contains(stdout, "Interactive Textbook 1.1.0") {
		t.Errorf("update: exit %d, stdout:\n%s%s", code, stdout, stderr)
	}
}
