package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/library"
)

const siteID = "dev.john.site"

func TestUninstallKeepsOrDeletesTheData(t *testing.T) {
	ctx := t.Context()
	s, root := startService(t)
	data := filepath.Join(root, "data", siteID)

	importSite(t, s, "1.0.0")
	writeFiles(t, data, map[string]string{"notes.txt": "my notes"})
	result, err := s.Uninstall(ctx, siteID, false)
	if err != nil || result.Warning != "" || result.App.Name != "Site" || result.App.Bytes == 0 || result.App.DataDir != data {
		t.Errorf("Uninstall() = %+v, %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(data, "notes.txt")); err != nil {
		t.Errorf("the data is gone: %v", err)
	}
	if _, err := s.Uninstall(ctx, siteID, false); err == nil {
		t.Error("uninstalling an app that isn't installed succeeded")
	}

	importSite(t, s, "1.0.0")
	if result, err := s.Uninstall(ctx, siteID, true); err != nil || result.App.DataDir != "" {
		t.Errorf("Uninstall() with its data = %+v, %v", result, err)
	}
	if _, err := os.Stat(data); !os.IsNotExist(err) {
		t.Errorf("the data is still there (%v)", err)
	}
}

// If some files can't be removed, the app is uninstalled all the same, with
// a warning rather than an error.
func TestUninstallWarnsAboutFilesThatStay(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a folder its owner can't change")
	}
	s, root := startService(t)
	importSite(t, s, "1.0.0")
	data := filepath.Join(root, "data")
	writeFiles(t, filepath.Join(data, siteID), map[string]string{"notes.txt": "my notes"})
	if err := os.Chmod(data, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(data, 0o700) })

	result, err := s.Uninstall(t.Context(), siteID, true)
	if err != nil || result.App.ID != siteID || !strings.Contains(result.Warning, "couldn't be removed") {
		t.Errorf("Uninstall() = %+v, %v; want a warning", result, err)
	}
	if apps, err := s.Apps(t.Context()); err != nil || len(apps) != 0 {
		t.Errorf("Apps() = %+v, %v; want none", apps, err)
	}
}

func TestAPartialUninstallSaysWhereTheDataIs(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a folder its owner can't change")
	}
	s, root := startService(t)
	importSite(t, s, "1.0.0")
	data := filepath.Join(root, "data", siteID)
	writeFiles(t, data, map[string]string{"notes.txt": "my notes"})
	apps := filepath.Join(root, "apps")
	if err := os.Chmod(apps, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(apps, 0o700) })

	result, err := s.Uninstall(t.Context(), siteID, false)
	if err != nil || result.Warning == "" || result.App.DataDir != data {
		t.Errorf("Uninstall() = %+v, %v; want a warning, and the data's folder", result, err)
	}
}

func TestFreeUpSpaceRemovesWhatItPreviews(t *testing.T) {
	ctx := t.Context()
	s, _ := startService(t)
	for _, version := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		importSite(t, s, version)
	}

	plan, err := s.Reclaimable(ctx)
	if err != nil || len(plan.Items) != 1 || plan.Items[0].Label != "Site 1.0.0" || plan.Bytes == 0 {
		t.Fatalf("Reclaimable() = %+v, %v; want version 1.0.0", plan, err)
	}
	previewed := []string{plan.Items[0].ID}
	importSite(t, s, "1.3.0") // makes 1.1.0 removable, but that wasn't shown

	result := s.FreeUpSpace(ctx, previewed)
	if result.Error != "" || result.Cleanup.Removed.Bytes != plan.Bytes || len(result.Cleanup.Removed.Items) != 1 || len(result.Cleanup.Skipped) != 0 {
		t.Errorf("FreeUpSpace() = %+v, want what Reclaimable listed", result)
	}
	if plan, err := s.Reclaimable(ctx); err != nil || len(plan.Items) != 1 || plan.Items[0].Label != "Site 1.1.0" {
		t.Errorf("Reclaimable() afterwards = %+v, %v; want version 1.1.0", plan, err)
	}
	if result := s.FreeUpSpace(ctx, previewed); result.Error != "" || len(result.Cleanup.Removed.Items) != 0 || !slices.Equal(result.Cleanup.Skipped, previewed) {
		t.Errorf("FreeUpSpace() again = %+v, want 1.0.0 skipped", result)
	}
}

// What can't be removed is reported, and isn't counted as removed.
func TestFreeUpSpaceReportsWhatStays(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a folder its owner can't change")
	}
	s, root := startService(t)
	for _, version := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		importSite(t, s, version)
	}
	app := filepath.Join(root, "apps", siteID)
	if err := os.Chmod(app, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(app, 0o700) })

	plan, err := s.Reclaimable(t.Context())
	if err != nil || len(plan.Items) != 1 {
		t.Fatalf("Reclaimable() = %+v, %v; want version 1.0.0", plan, err)
	}
	result := s.FreeUpSpace(t.Context(), []string{plan.Items[0].ID})
	removed := result.Cleanup.Removed
	if !strings.Contains(result.Error, "removing Site 1.0.0") || len(removed.Items) != 0 || removed.Bytes != 0 {
		t.Errorf("FreeUpSpace() = %+v, want 1.0.0 reported as staying", result)
	}
	if versions, err := s.Versions(t.Context(), siteID); err != nil || len(versions) != 3 {
		t.Errorf("Versions() = %+v, %v; want all three", versions, err)
	}
}

func TestDismissIncomingKeepsTheCurrentVersion(t *testing.T) {
	ctx := t.Context()
	s, _ := startService(t)
	importSite(t, s, "1.0.0")
	importBroken(t, s, "1.1.0")

	app, err := s.lib.App(ctx, siteID)
	if err != nil || app.Version != "1.0.0" || app.Incoming == nil || app.Incoming.Status != library.StatusSetupFailed {
		t.Fatalf("App() = %+v, %v; want 1.0.0 with 1.1.0 failed", app, err)
	}
	if err := s.DismissIncoming(ctx, siteID); err != nil {
		t.Fatal(err)
	}
	app, err = s.lib.App(ctx, siteID)
	if err != nil || app.Version != "1.0.0" || app.Incoming != nil {
		t.Errorf("App() = %+v, %v; want 1.0.0 with nothing incoming", app, err)
	}
	versions, err := s.Versions(ctx, siteID)
	failed := slices.ContainsFunc(versions, func(v library.VersionInfo) bool {
		return v.Version == "1.1.0" && v.SetupStatus == "failed" && !v.Current
	})
	if err != nil || len(versions) != 2 || !failed {
		t.Errorf("Versions() = %+v, %v; want 1.1.0 still listed as failed", versions, err)
	}
	if err := s.DismissIncoming(ctx, "dev.john.other"); err == nil {
		t.Error("dismissing for an app that isn't installed succeeded")
	}
}

const siteManifest = `schema = 1
[app]
id = "dev.john.site"
name = "Site"
version = "1.0.0"
icon = "icon.png"
[runtime]
kind = "static"
[launch]
type = "static-site"
root = "."
`

// importSite imports a small static site.
func importSite(t *testing.T, s *LibraryService, version string) {
	t.Helper()
	importApp(t, s, map[string]string{
		"cubby.toml": strings.Replace(siteManifest, "1.0.0", version, 1),
		"icon.png":   "png bytes",
		"index.html": "<script>alert(1)</script>",
	})
}

// importBroken imports a version of the same app whose setup fails.
func importBroken(t *testing.T, s *LibraryService, version string) {
	t.Helper()
	importApp(t, s, map[string]string{"cubby.toml": brokenManifest(version, "exit 1"), "icon.png": "", "site.exe": ""})
	s.lib.WaitForSetups()
}

// brokenManifest is siteManifest for a native app with the given setup.
func brokenManifest(version, setup string) string {
	manifest, _, _ := strings.Cut(strings.Replace(siteManifest, "1.0.0", version, 1), "[runtime]")
	return manifest + `[runtime]
kind = "native"
[launch]
type = "window"
run = "site.exe"
[setup]
run = ` + strconv.Quote(setup) + "\n"
}

// needsFile is a setup command that fails until the data folder holds a file
// called "needed".
var needsFile = map[bool]string{
	false: `test -f "$CUBBY_DATA_DIR/needed"`,
	true:  `if not exist "$CUBBY_DATA_DIR\needed" exit 1`,
}[runtime.GOOS == "windows"]

func importApp(t *testing.T, s *LibraryService, files map[string]string) {
	t.Helper()
	src := t.TempDir()
	writeFiles(t, src, files)
	if result := s.importFolder(t.Context(), src); result.Error != "" {
		t.Fatalf("%s: %+v", result.Error, result.Import.Diagnostics)
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
