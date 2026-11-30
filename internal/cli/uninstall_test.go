package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/layout"
)

func TestUninstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv(layout.HomeEnv, home)
	l := layout.Layout{Root: home}
	const id = "dev.john.textbook"
	install := func() {
		t.Helper()
		if code, _, stderr := run(t, "import", appFolder(t, validManifest, "site/index.html")); code != 0 {
			t.Fatalf("import: %s", stderr)
		}
		if err := os.MkdirAll(l.Data(id), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	installed := func() bool {
		code, _, _ := run(t, "versions", id)
		return code == 0
	}
	hasData := func() bool {
		_, err := os.Stat(l.Data(id))
		return !errors.Is(err, os.ErrNotExist)
	}
	install()

	// Anything but yes keeps it.
	for _, answer := range []string{"", "n\n", "what\n"} {
		code, stdout, _ := runWithInput(t, answer, "uninstall", id)
		if code != 0 || !strings.Contains(stdout, "keep its data?") || !strings.Contains(stdout, "Not uninstalled") || !installed() {
			t.Fatalf("answering %q: exit %d, stdout %q", answer, code, stdout)
		}
	}
	code, stdout, stderr := runWithInput(t, "y\n", "uninstall", id)
	if code != 0 || !strings.Contains(stdout, "Uninstalled Interactive Textbook") || !strings.Contains(stdout, l.Data(id)) {
		t.Errorf("uninstall: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if installed() || !hasData() {
		t.Errorf("installed = %v, has data = %v; want only its data left", installed(), hasData())
	}
	if code, _, stderr := run(t, "uninstall", id, "--yes"); code != 1 || !strings.Contains(stderr, "not found") {
		t.Errorf("uninstalling a missing app: exit %d, stderr %q", code, stderr)
	}

	install()
	code, stdout, _ = runWithInput(t, "n\n", "uninstall", id, "--delete-data")
	if code != 0 || !strings.Contains(stdout, "delete its data for good?") || !hasData() {
		t.Errorf("declining --delete-data: exit %d, stdout %q", code, stdout)
	}
	if code, _, stderr := run(t, "uninstall", id, "--delete-data", "--yes"); code != 0 || installed() || hasData() {
		t.Errorf("--delete-data --yes: exit %d, stderr %q", code, stderr)
	}
}

func TestClean(t *testing.T) {
	t.Setenv(layout.HomeEnv, t.TempDir())
	dir := appFolder(t, validManifest, "site/index.html")
	for i := range 4 {
		toml := strings.Replace(validManifest, `version = "1.0.0"`, fmt.Sprintf(`version = "1.%d.0"`, i), 1)
		if err := os.WriteFile(filepath.Join(dir, "cubby.toml"), []byte(toml), 0o644); err != nil {
			t.Fatal(err)
		}
		if code, _, stderr := run(t, "import", dir); code != 0 {
			t.Fatalf("import: %s", stderr)
		}
	}
	countVersions := func() int {
		_, stdout, _ := run(t, "versions", "dev.john.textbook")
		return strings.Count(stdout, "\n")
	}

	code, stdout, _ := run(t, "clean", "--dry-run")
	if code != 0 || !strings.Contains(stdout, "Would remove Interactive Textbook 1.0.0") ||
		!strings.Contains(stdout, "Would remove Interactive Textbook 1.1.0") || !strings.Contains(stdout, "would be freed") || countVersions() != 4 {
		t.Errorf("dry run: exit %d with %d versions left, stdout:\n%s", code, countVersions(), stdout)
	}
	code, stdout, _ = run(t, "clean")
	if code != 0 || !strings.Contains(stdout, "Removed Interactive Textbook 1.0.0") || !strings.Contains(stdout, " freed") || countVersions() != 2 {
		t.Errorf("clean: exit %d with %d versions left, stdout:\n%s", code, countVersions(), stdout)
	}
	if code, stdout, _ := run(t, "clean"); code != 0 || stdout != "Nothing to clean up\n" {
		t.Errorf("clean again: exit %d, stdout %q", code, stdout)
	}
	if code, stdout, _ := run(t, "rollback", "dev.john.textbook"); code != 0 || !strings.Contains(stdout, "back on version 1.2.0") {
		t.Errorf("rollback after clean: exit %d, stdout %q", code, stdout)
	}
}

// Updating from a terminal says when an update's setup failed, and which
// version the app is still on.
func TestAFailedUpdateFromTheTerminal(t *testing.T) {
	t.Setenv(layout.HomeEnv, t.TempDir())
	const manifest = `schema = 1
[app]
id = "dev.john.game"
name = "Game"
version = "1.0.0"
[runtime]
kind = "native"
[launch]
type = "window"
run = "game"
`
	dir := appFolder(t, manifest, "game")
	if code, stdout, stderr := run(t, "import", dir); code != 0 {
		t.Fatalf("import: %s%s", stdout, stderr)
	}
	setup := func(version, command string) {
		t.Helper()
		toml := strings.Replace(manifest, `version = "1.0.0"`, `version = "`+version+`"`, 1) + "[setup]\nrun = \"" + command + "\"\n"
		if err := os.WriteFile(filepath.Join(dir, "cubby.toml"), []byte(toml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	setup("1.1.0", "exit 3")
	code, stdout, _ := run(t, "update", "dev.john.game")
	if code != 1 || !strings.Contains(stdout, "Game 1.1.0") || !strings.Contains(stdout, "stays on version 1.0.0") {
		t.Errorf("failed update: exit %d, stdout:\n%s", code, stdout)
	}
	_, stdout, _ = run(t, "versions", "dev.john.game")
	if lines := strings.Split(stdout, "\n"); !strings.HasSuffix(lines[0], "setup failed") || !strings.HasSuffix(lines[1], "current") {
		t.Errorf("versions:\n%s", stdout)
	}
	if code, stdout, _ := run(t, "rollback", "dev.john.game", "1.1.0"); code != 1 || !strings.Contains(stdout, "stays on version 1.0.0") {
		t.Errorf("switching to the failed version: exit %d, stdout:\n%s", code, stdout)
	}

	setup("1.2.0", "exit 0")
	if code, stdout, _ := run(t, "update", "dev.john.game"); code != 0 || !strings.Contains(stdout, "Ready: Game is on version 1.2.0") {
		t.Errorf("working update: exit %d, stdout:\n%s", code, stdout)
	}
}
