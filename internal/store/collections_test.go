package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCollections(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	for _, id := range []string{"dev.john.serve", "dev.john.notes"} {
		if _, _, err := s.RecordImport(ctx, id, Version{AppID: id, Version: "1.0.0", ContentHash: "h",
			Source: SourceFolder, SourcePath: "/src", ImportedAt: time.Now(), SetupStatus: SetupReady}); err != nil {
			t.Fatal(err)
		}
	}

	games, err := s.AddToCollection(ctx, "dev.john.serve", "Games")
	if err != nil {
		t.Fatal(err)
	}
	// Names match without regard to case, and adding twice is harmless.
	if again, err := s.AddToCollection(ctx, "dev.john.serve", " games "); err != nil || again.ID != games.ID {
		t.Errorf("adding to \"games\" = %+v, %v; want the existing Games collection", again, err)
	}
	tools, err := s.AddToCollection(ctx, "dev.john.notes", "Tools")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddToCollection(ctx, "dev.john.notes", "Games"); err != nil {
		t.Fatal(err)
	}

	members, err := s.Memberships(ctx)
	if err != nil || len(members["dev.john.serve"]) != 1 || len(members["dev.john.notes"]) != 2 {
		t.Fatalf("Memberships() = %v, %v", members, err)
	}

	if err := s.RenameCollection(ctx, tools.ID, "games"); !errors.Is(err, ErrDuplicateName) {
		t.Errorf("renaming to an existing name = %v, want ErrDuplicateName", err)
	}
	if err := s.RenameCollection(ctx, tools.ID, "Utilities"); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveFromCollection(ctx, "dev.john.notes", games.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCollection(ctx, tools.ID); err != nil {
		t.Fatal(err)
	}

	collections, err := s.Collections(ctx)
	if err != nil || len(collections) != 1 || collections[0].Name != "Games" {
		t.Errorf("Collections() = %+v, %v; want only Games", collections, err)
	}
	if members, _ := s.Memberships(ctx); len(members["dev.john.notes"]) != 0 {
		t.Errorf("notes is still in %v after removal and deletion", members["dev.john.notes"])
	}
}

func TestSetFavorite(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	if _, _, err := s.RecordImport(ctx, "Serve", Version{AppID: "dev.john.serve", Version: "1.0.0", ContentHash: "h",
		Source: SourceFolder, SourcePath: "/src", ImportedAt: time.Now(), SetupStatus: SetupReady}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFavorite(ctx, "dev.john.serve", true); err != nil {
		t.Fatal(err)
	}
	if app, _ := s.App(ctx, "dev.john.serve"); !app.Favorite {
		t.Error("app isn't a favorite after SetFavorite(true)")
	}
	if err := s.SetFavorite(ctx, "dev.john.missing", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetFavorite(missing app) = %v, want ErrNotFound", err)
	}
}
