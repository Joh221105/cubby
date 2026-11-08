package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validManifest = `schema = 1

[app]
id = "dev.john.textbook"
name = "Interactive Textbook"
version = "1.0.0"

[runtime]
kind = "static"

[launch]
type = "static-site"
root = "site"
`

func TestValidateAcceptsAValidApp(t *testing.T) {
	dir := appFolder(t, validManifest, "site/index.html")
	for _, path := range []string{dir, filepath.Join(dir, "cubby.toml")} {
		code, stdout, stderr := run(t, "validate", path)
		if code != 0 || stderr != "" {
			t.Fatalf("exit %d, stderr %q; want 0 and no stderr", code, stderr)
		}
		if !strings.Contains(stdout, "Valid: Interactive Textbook 1.0.0 (dev.john.textbook), 0 warnings") {
			t.Errorf("stdout = %q", stdout)
		}
	}
}

func TestValidateReportsErrorsWithLineAndFix(t *testing.T) {
	dir := appFolder(t, strings.Replace(validManifest, `"dev.john.textbook"`, `"Textbook"`, 1), "site/index.html")
	code, stdout, _ := run(t, "validate", dir)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	for _, want := range []string{
		"cubby.toml:4:1: error: `app.id` must be a reverse-DNS id",
		"    fix: use lowercase dot-separated names",
		"Invalid: 1 error, 0 warnings",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout is missing %q:\n%s", want, stdout)
		}
	}
}

func TestValidateChecksReferencedFiles(t *testing.T) {
	dir := appFolder(t, validManifest) // no site/ folder
	code, stdout, _ := run(t, "validate", dir)
	if code != 1 || !strings.Contains(stdout, `"site", which doesn't exist`) {
		t.Errorf("exit %d, stdout:\n%s", code, stdout)
	}
}

func TestValidateJSON(t *testing.T) {
	dir := appFolder(t, strings.Replace(validManifest, `"1.0.0"`, `"one"`, 1), "site/index.html")
	code, stdout, _ := run(t, "validate", "--json", dir)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	var result validateResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("output isn't JSON: %v\n%s", err, stdout)
	}
	if result.Valid || result.App != nil || len(result.Diagnostics) != 1 || result.Diagnostics[0].Line != 6 {
		t.Errorf("result = %+v, want one diagnostic on line 6", result)
	}
}

func TestValidateWithoutAManifest(t *testing.T) {
	code, _, stderr := run(t, "validate", t.TempDir())
	if code != 1 || !strings.Contains(stderr, "cubby: no cubby.toml found at") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return runWithInput(t, "", args...)
}

// runWithInput runs cubby with input as what the user types.
func runWithInput(t *testing.T, input string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Run(args, strings.NewReader(input), &out, &errOut)
	return code, out.String(), errOut.String()
}

// appFolder creates an app folder holding manifest and empty files at paths.
func appFolder(t *testing.T, manifest string, paths ...string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"cubby.toml": manifest}
	for _, p := range paths {
		files[p] = ""
	}
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
