package cli

import (
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/layout"
)

func TestImport(t *testing.T) {
	t.Setenv(layout.HomeEnv, t.TempDir())
	dir := appFolder(t, validManifest, "site/index.html")

	code, stdout, stderr := run(t, "import", dir)
	if code != 0 || !strings.Contains(stdout, "Imported Interactive Textbook 1.0.0 (dev.john.textbook)") {
		t.Fatalf("first import: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	code, stdout, _ = run(t, "import", dir)
	if code != 0 || !strings.Contains(stdout, "already in your library, unchanged") {
		t.Errorf("second import: exit %d, stdout %q; want unchanged", code, stdout)
	}
}

func TestImportReportsManifestErrors(t *testing.T) {
	t.Setenv(layout.HomeEnv, t.TempDir())
	dir := appFolder(t, strings.Replace(validManifest, `"1.0.0"`, `"one"`, 1), "site/index.html")

	code, stdout, _ := run(t, "import", dir)
	if code != 1 || !strings.Contains(stdout, "`app.version` must be a semver version") || !strings.Contains(stdout, "Not imported: 1 error") {
		t.Errorf("exit %d, stdout:\n%s", code, stdout)
	}
}

func TestImportWithoutAManifest(t *testing.T) {
	t.Setenv(layout.HomeEnv, t.TempDir())
	code, _, stderr := run(t, "import", t.TempDir())
	if code != 1 || !strings.Contains(stderr, "no cubby.toml found at") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}
