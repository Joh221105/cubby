package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/layout"
)

func TestUpdateAndRollback(t *testing.T) {
	t.Setenv(layout.HomeEnv, t.TempDir())
	dir := appFolder(t, validManifest, "site/index.html")
	if code, stdout, stderr := run(t, "import", dir); code != 0 {
		t.Fatalf("import: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	newer := strings.Replace(validManifest, `version = "1.0.0"`, `version = "1.1.0"`, 1)
	if err := os.WriteFile(filepath.Join(dir, "cubby.toml"), []byte(newer), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := run(t, "update", "dev.john.textbook")
	if code != 0 || !strings.Contains(stdout, "Updated Interactive Textbook 1.1.0") {
		t.Fatalf("update: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	code, stdout, _ = run(t, "versions", "dev.john.textbook")
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if code != 0 || len(lines) != 2 || !strings.HasPrefix(lines[0], "1.1.0") || !strings.HasSuffix(lines[0], "current") {
		t.Errorf("versions: exit %d, stdout:\n%s", code, stdout)
	}

	code, stdout, stderr = run(t, "rollback", "dev.john.textbook")
	if code != 0 || !strings.Contains(stdout, "back on version 1.0.0") {
		t.Fatalf("rollback: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if code, _, stderr := run(t, "rollback", "dev.john.textbook"); code != 1 || !strings.Contains(stderr, "no earlier version") {
		t.Errorf("second rollback: exit %d, stderr %q", code, stderr)
	}
	if code, stdout, _ := run(t, "rollback", "dev.john.textbook", "1.1.0"); code != 0 || !strings.Contains(stdout, "1.1.0") {
		t.Errorf("rollback to 1.1.0: exit %d, stdout %q", code, stdout)
	}
}

func TestExportAndImportACubbyFile(t *testing.T) {
	t.Setenv(layout.HomeEnv, t.TempDir())
	dir := appFolder(t, validManifest, "site/index.html")
	if code, _, stderr := run(t, "import", dir); code != 0 {
		t.Fatalf("import: %s", stderr)
	}
	file := filepath.Join(t.TempDir(), "textbook.cubby")
	code, stdout, stderr := run(t, "export", "dev.john.textbook", "-o", file)
	if code != 0 || !strings.Contains(stdout, "Wrote "+file) {
		t.Fatalf("export: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	// On another machine.
	t.Setenv(layout.HomeEnv, t.TempDir())
	code, stdout, _ = runWithInput(t, "n\n", "import", file)
	if code != 0 || !strings.Contains(stdout, "aren't signed") || strings.Contains(stdout, "Installed") {
		t.Errorf("declined: exit %d, stdout:\n%s", code, stdout)
	}
	code, stdout, stderr = runWithInput(t, "y\n", "import", file)
	if code != 0 || !strings.Contains(stdout, "Installed Interactive Textbook 1.0.0") {
		t.Errorf("accepted: exit %d, stdout:\n%s\nstderr %q", code, stdout, stderr)
	}
}
