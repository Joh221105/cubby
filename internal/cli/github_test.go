package cli

import (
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
