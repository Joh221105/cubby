package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A folder imported through a link installs what the link points to, and
// keeps following the link when it's updated.
func TestImportingThroughALinkedFolder(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "v1"})
	link := filepath.Join(t.TempDir(), "current")
	if err := os.Symlink(src, link); err != nil {
		t.Skipf("can't make links here: %v", err)
	}
	// page is what the installed copy serves.
	page := func() string {
		t.Helper()
		a, err := lib.store.App(ctx, textbookID)
		if err != nil {
			t.Fatal(err)
		}
		if a.Current.SourcePath != link {
			t.Errorf("source path = %s, want the link %s the user chose", a.Current.SourcePath, link)
		}
		data, err := os.ReadFile(filepath.Join(lib.versionDir(a.Current), "site", "index.html"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	if _, err := lib.Import(ctx, link); err != nil {
		t.Fatal(err)
	}
	if got := page(); got != "v1" {
		t.Errorf("page = %q", got)
	}
	if result, err := lib.Import(ctx, filepath.Join(link, "cubby.toml")); err != nil || !result.Unchanged {
		t.Errorf("importing its manifest through the link = %+v, %v; want unchanged", result, err)
	}
	if result, err := lib.UpdateFromSource(ctx, textbookID); err != nil || !result.Unchanged {
		t.Errorf("UpdateFromSource() with no changes = %+v, %v; want unchanged", result, err)
	}

	// The link moves to another folder.
	next := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "v2"})
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(next, link); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.UpdateFromSource(ctx, textbookID); err != nil {
		t.Fatal(err)
	}
	if got := page(); got != "v2" {
		t.Errorf("page after the link moved = %q", got)
	}

	if err := os.RemoveAll(next); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.UpdateFromSource(ctx, textbookID); err == nil || !strings.Contains(err.Error(), "is gone") {
		t.Errorf("UpdateFromSource() through a broken link = %v", err)
	}
}

// A copy without its manifest could never be launched.
func TestImportRefusesAnAppThatExcludesItsManifest(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest + "\n[package]\nexclude = [\"*.toml\"]\n", "site/index.html": "hi"})
	if _, err := lib.Import(ctx, src); err == nil || !strings.Contains(err.Error(), "cubby.toml") {
		t.Errorf("Import() = %v, want an error about the missing cubby.toml", err)
	}
	if apps, _ := lib.Apps(ctx); len(apps) != 0 {
		t.Errorf("it was added anyway: %+v", apps)
	}
}
