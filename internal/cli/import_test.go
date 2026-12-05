package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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

func TestInitWritesAValidManifestOnce(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>hi</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, "init", dir)
	if code != 0 || !strings.Contains(stdout, "Wrote ") {
		t.Fatalf("init: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, stdout, _ := run(t, "validate", dir); code != 0 {
		t.Errorf("the written manifest doesn't validate:\n%s", stdout)
	}
	if code, _, stderr := run(t, "init", dir); code != 1 || !strings.Contains(stderr, "already exists") {
		t.Errorf("second init: exit %d, stderr %q; want a refusal to overwrite", code, stderr)
	}
}

// A cubby.toml that's a link, even to nowhere, isn't written through: the
// draft would land wherever the project's author pointed it.
func TestInitDoesntWriteThroughALink(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<h1>hi</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	escape := filepath.Join(outside, "planted.toml")
	if err := os.Symlink(escape, filepath.Join(dir, "cubby.toml")); err != nil {
		t.Skipf("can't make links here: %v", err)
	}
	if code, _, stderr := run(t, "init", dir); code != 1 || !strings.Contains(stderr, "already exists") {
		t.Errorf("init: exit %d, stderr %q; want a refusal", code, stderr)
	}
	if _, err := os.Lstat(escape); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("init wrote through the link to %s", escape)
	}
}
