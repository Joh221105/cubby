package library

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCollectionsAndFavorites(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "hi"})
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}

	// The manifest's tags seed collections on the first import only.
	assertCollections(t, lib, []string{"learning"})
	if err := lib.AddToCollection(ctx, "dev.john.textbook", "Favorites to show"); err != nil {
		t.Fatal(err)
	}
	collections, err := lib.Collections(ctx)
	if err != nil {
		t.Fatal(err)
	}
	learning := collections[0]
	if err := lib.RemoveFromCollection(ctx, "dev.john.textbook", learning.ID); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(src, "site", "index.html"), "changed") // a new version
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	assertCollections(t, lib, []string{"Favorites to show"})

	if err := lib.RenameCollection(ctx, learning.ID, "Study"); err != nil {
		t.Fatal(err)
	}
	if err := lib.SetFavorite(ctx, "dev.john.textbook", true); err != nil {
		t.Fatal(err)
	}
	if app, _ := lib.App(ctx, "dev.john.textbook"); !app.Favorite {
		t.Error("app isn't a favorite")
	}
	collections, _ = lib.Collections(ctx)
	if len(collections) != 2 || collections[0].Name != "Study" {
		t.Errorf("Collections() = %+v, want the renamed, now empty Study collection kept", collections)
	}
}

func TestAppFilesAndReadme(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	manifest := strings.Replace(textbookManifest, `tags = ["learning"]`,
		`tags = ["learning"]`+"\n"+`icon = "assets/icon.png"`+"\n"+`readme = "README.md"`, 1)
	src := newAppFolder(t, map[string]string{
		"cubby.toml": manifest, "site/index.html": "hi", "assets/icon.png": "png", "README.md": "# Textbook\n\nRead me.",
	})
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}
	app, err := lib.App(ctx, "dev.john.textbook")
	if err != nil || app.Icon != "assets/icon.png" || app.Readme != "README.md" {
		t.Fatalf("App() = %+v, %v; want its icon and README", app, err)
	}

	readme, err := lib.Readme(ctx, "dev.john.textbook")
	if err != nil || readme != "# Textbook\n\nRead me." {
		t.Errorf("Readme() = %q, %v", readme, err)
	}
	if path, err := lib.AppFile(ctx, "dev.john.textbook", "assets/icon.png"); err != nil || readFile(t, path) != "png" {
		t.Errorf("AppFile(icon) = %q, %v", path, err)
	}
	for _, bad := range []string{"../../cubby.db", "/etc/hosts", "assets", "missing.png", "."} {
		if _, err := lib.AppFile(ctx, "dev.john.textbook", bad); !errors.Is(err, ErrNotAnAppFile) {
			t.Errorf("AppFile(%q) error = %v, want ErrNotAnAppFile", bad, err)
		}
	}
}

// The spec's target is a library of 100 apps rendering in under 300 ms;
// listing them is the part Cubby's core controls.
func TestListingAHundredAppsIsFast(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	for i := range 100 {
		manifest := strings.NewReplacer(`"dev.john.textbook"`, fmt.Sprintf(`"dev.john.app%d"`, i),
			`"Interactive Textbook"`, fmt.Sprintf(`"App %d"`, i)).Replace(textbookManifest)
		if _, err := lib.Import(ctx, newAppFolder(t, map[string]string{"cubby.toml": manifest, "site/index.html": "hi"})); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := lib.Apps(ctx); err != nil { // warm the manifest cache, as the first load after start does
		t.Fatal(err)
	}
	// The quickest of several, so that whatever else the machine is doing
	// doesn't count. It's normally about 1 ms, or 10 ms under -race.
	best := time.Hour
	for range 20 {
		start := time.Now()
		apps, err := lib.Apps(ctx)
		best = min(best, time.Since(start))
		if err != nil || len(apps) != 100 {
			t.Fatalf("Apps() = %d apps, %v", len(apps), err)
		}
	}
	t.Logf("listing 100 apps takes %s", best)
	if best > 50*time.Millisecond {
		t.Errorf("listing 100 apps took %s, want well under the 300 ms render budget", best)
	}
}

func assertCollections(t *testing.T, lib *Library, want []string) {
	t.Helper()
	app, err := lib.App(context.Background(), "dev.john.textbook")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(app.Collections, want) {
		t.Errorf("collections = %q, want %q", app.Collections, want)
	}
}
