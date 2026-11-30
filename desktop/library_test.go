package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/layout"
)

func TestLibraryServiceOpensTheLibrary(t *testing.T) {
	ctx := context.Background()
	s, root := startService(t)

	status, err := s.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status.DataDir != root || status.SchemaVersion < 1 {
		t.Errorf("Status() = %+v, want data dir %q and a migrated schema", status, root)
	}
	if apps, err := s.Apps(ctx); err != nil || len(apps) != 0 {
		t.Errorf("Apps() = %v, %v; want an empty library", apps, err)
	}
}

func TestImportFolderReportsProblemsAsData(t *testing.T) {
	ctx := context.Background()
	s, _ := startService(t)

	if got := s.importFolder(ctx, t.TempDir()); !strings.Contains(got.Error, "There's no cubby.toml") {
		t.Errorf("folder without a manifest: Error = %q", got.Error)
	}

	invalid := t.TempDir()
	if err := os.WriteFile(filepath.Join(invalid, "cubby.toml"), []byte("schema = 1\n[app]\nid = \"Bad\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := s.importFolder(ctx, invalid)
	if got.Error == "" || len(got.Import.Diagnostics) == 0 || got.Import.App != nil {
		t.Errorf("invalid manifest: result = %+v, want an error and its diagnostics", got)
	}
}

func startService(t *testing.T) (*LibraryService, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv(layout.HomeEnv, root)
	var s LibraryService
	if err := s.openLibrary(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.ServiceShutdown(); err != nil {
			t.Error(err)
		}
	})
	return &s, root
}

func TestAppFilesServesOnlyImagesFromAnApp(t *testing.T) {
	s, _ := startService(t)
	importSite(t, s, "1.0.0")

	for path, want := range map[string]int{
		"/dev.john.site/icon.png":        http.StatusOK,
		"/dev.john.site/index.html":      http.StatusNotFound, // not an image
		"/dev.john.site/missing.png":     http.StatusNotFound,
		"/dev.john.other/icon.png":       http.StatusNotFound,
		"/dev.john.site/../../cubby.png": http.StatusNotFound,
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, want)
		}
		if rec.Code == http.StatusOK && (rec.Header().Get("Content-Type") != "image/png" || rec.Body.String() != "png bytes") {
			t.Errorf("GET %s = %q (%s), want the icon", path, rec.Body.String(), rec.Header().Get("Content-Type"))
		}
	}
}
