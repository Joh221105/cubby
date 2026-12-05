package store

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestRecordImport(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	at := time.UnixMilli(1_700_000_000_000)
	v1 := Version{AppID: "dev.john.serve", Version: "0.4.0", ContentHash: "aaa", Source: SourceFolder,
		SourcePath: "/src/serve", ImportedAt: at, SetupStatus: SetupReady}

	first, created, err := s.RecordImport(ctx, "Serve", v1)
	if err != nil || !created || first.ID == 0 {
		t.Fatalf("first import = %+v, %v, %v; want a new version", first, created, err)
	}

	// The same content again reuses the version.
	again, created, err := s.RecordImport(ctx, "Serve", v1)
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("re-import = %+v, %v, %v; want version %d reused", again, created, err, first.ID)
	}

	// Changed content is a new version, even with the same version number.
	v2 := v1
	v2.ContentHash = "bbb"
	second, created, err := s.RecordImport(ctx, "Serve Deluxe", v2)
	if err != nil || !created || second.ID == first.ID {
		t.Fatalf("changed import = %+v, %v, %v; want another new version", second, created, err)
	}

	app, err := s.App(ctx, "dev.john.serve")
	if err != nil {
		t.Fatal(err)
	}
	if app.Name != "Serve Deluxe" || app.Current.ID != second.ID || app.Current.ContentHash != "bbb" || !app.AddedAt.Equal(at) {
		t.Errorf("App() = %+v, want the renamed app on its newest version", app)
	}
	if app.Current.SourcePath != "/src/serve" || app.Current.SetupStatus != SetupReady {
		t.Errorf("current version = %+v, want its source path and setup status kept", app.Current)
	}
}

func TestAppsListsAppsByName(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	for _, name := range []string{"serve", "Atlas", "notes"} {
		v := Version{AppID: "dev.john." + name, Version: "1.0.0", ContentHash: "h", Source: SourceFolder,
			SourcePath: "/src", ImportedAt: time.Now(), SetupStatus: SetupReady}
		if _, _, err := s.RecordImport(ctx, name, v); err != nil {
			t.Fatal(err)
		}
	}
	apps, err := s.Apps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range apps {
		names = append(names, a.Name)
	}
	if want := []string{"Atlas", "notes", "serve"}; !slices.Equal(names, want) {
		t.Errorf("Apps() names = %v, want %v", names, want)
	}
}

func TestAppNotFound(t *testing.T) {
	if _, err := openStore(t).App(context.Background(), "dev.john.missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("App() error = %v, want ErrNotFound", err)
	}
}

func openStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "cubby.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeOrFail(t, s.db) })
	return s
}

func TestSetupStatus(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	v, _, err := s.RecordImport(ctx, "Serve", Version{AppID: "dev.john.serve", Version: "1.0.0", ContentHash: "h",
		Source: SourceFolder, SourcePath: "/src", ImportedAt: time.Now(), SetupStatus: SetupPending})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetupStatus(ctx, v.ID, SetupInstalling); err != nil {
		t.Fatal(err)
	}
	if err := s.FailInterruptedSetups(ctx); err != nil {
		t.Fatal(err)
	}
	if app, err := s.App(ctx, "dev.john.serve"); err != nil || app.Current.SetupStatus != SetupFailed {
		t.Errorf("status after an interrupted setup = %q, %v; want failed", app.Current.SetupStatus, err)
	}
}

func TestGitHubVersionsKeepTheirSource(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	v := Version{AppID: "dev.john.textbook", Version: "1.0.0", ContentHash: "h", Source: SourceGitHub,
		Repo: "john/textbook", CommitSHA: "abc1234", SourceRef: "main", Private: true,
		ImportedAt: time.Now(), SetupStatus: SetupReady}
	if _, _, err := s.RecordImport(ctx, "Textbook", v); err != nil {
		t.Fatal(err)
	}
	app, err := s.App(ctx, "dev.john.textbook")
	got := app.Current
	if err != nil || got.Repo != "john/textbook" || got.CommitSHA != "abc1234" || got.SourceRef != "main" || !got.Private || got.SourcePath != "" {
		t.Errorf("current version = %+v, %v; want its GitHub source kept", got, err)
	}

	// The schema refuses a GitHub version without its commit.
	v.CommitSHA, v.ContentHash = "", "other"
	if _, _, err := s.RecordImport(ctx, "Textbook", v); err == nil {
		t.Error("recorded a GitHub version with no commit")
	}
}

// A version imported again is recorded as it was imported last, so that its
// commit isn't offered as an update for good. Only another import from the
// same repository counts.
func TestReimportingFromANewCommit(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	old := Version{AppID: "dev.john.textbook", Version: "1.0.0", ContentHash: "h", Source: SourceGitHub,
		Repo: "john/textbook", CommitSHA: "aaaaaaa1", ImportedAt: time.UnixMilli(1_700_000_000_000), SetupStatus: SetupReady}
	first, _, err := s.RecordImport(ctx, "Textbook", old)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		change func(v *Version)
		taken  bool
	}{
		"same repository":    {func(v *Version) { v.SourceRef, v.Private = "main", true }, true},
		"same, in capitals":  {func(v *Version) { v.Repo = "John/Textbook" }, true},
		"another repository": {func(v *Version) { v.Repo = "mallory/textbook" }, false},
		"a folder":           {func(v *Version) { v.Source, v.SourcePath, v.Repo, v.CommitSHA = SourceFolder, "/src", "", "" }, false},
	} {
		// Back to where it started.
		if _, _, err := s.RecordImport(ctx, "Textbook", old); err != nil {
			t.Fatal(err)
		}
		again := old
		again.CommitSHA, again.ImportedAt = "bbbbbbb2", old.ImportedAt.Add(time.Hour)
		c.change(&again)
		got, created, err := s.RecordImport(ctx, "Textbook", again)
		if err != nil || created {
			t.Errorf("%s: RecordImport() = created %v, %v", name, created, err)
		}
		want := first
		if c.taken {
			want.CommitSHA, want.SourceRef, want.Private = again.CommitSHA, again.SourceRef, again.Private
		}
		if got != want {
			t.Errorf("%s: RecordImport() = %+v, want %+v", name, got, want)
		}
		if app, err := s.App(ctx, old.AppID); err != nil || app.Current != got {
			t.Errorf("%s: recorded %+v, %v; want %+v", name, app.Current, err, got)
		}
	}
}

func TestSwitchingVersions(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	at := time.UnixMilli(1_700_000_000_000)
	old, _, err := s.RecordImport(ctx, "Serve", Version{AppID: "dev.john.serve", Version: "0.4.0", ContentHash: "aaa",
		Source: SourceFolder, SourcePath: "/src/serve", ImportedAt: at, SetupStatus: SetupReady})
	if err != nil {
		t.Fatal(err)
	}
	newer, _, err := s.RecordImport(ctx, "Serve Deluxe", Version{AppID: "dev.john.serve", Version: "0.5.0", ContentHash: "bbb",
		Source: SourceFolder, SourcePath: "/src/serve", ImportedAt: at.Add(time.Hour), SetupStatus: SetupReady})
	if err != nil {
		t.Fatal(err)
	}

	versions, err := s.Versions(ctx, "dev.john.serve")
	if err != nil || len(versions) != 2 || versions[0].ID != newer.ID || versions[1].ID != old.ID {
		t.Fatalf("Versions() = %+v, %v; want newest first", versions, err)
	}

	if previous, err := s.PreviousVersions(ctx); err != nil || previous["dev.john.serve"].ID != old.ID {
		t.Errorf("PreviousVersions() = %+v, %v; want 0.4.0", previous, err)
	}

	if err := s.SetCurrent(ctx, "dev.john.serve", old.ID, "Serve"); err != nil {
		t.Fatal(err)
	}
	if app, _ := s.App(ctx, "dev.john.serve"); app.Current.ID != old.ID || app.Name != "Serve" {
		t.Errorf("after switching back: %+v", app)
	}
	if previous, _ := s.PreviousVersions(ctx); len(previous) != 0 {
		t.Errorf("PreviousVersions() on the oldest version = %+v, want none", previous)
	}

	// Another app's version can't be made current.
	other, _, err := s.RecordImport(ctx, "Notes", Version{AppID: "dev.john.notes", Version: "1.0.0", ContentHash: "ccc",
		Source: SourceFolder, SourcePath: "/src/notes", ImportedAt: at, SetupStatus: SetupReady})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetCurrent(ctx, "dev.john.serve", other.ID, "Serve"); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetCurrent(another app's version) = %v, want ErrNotFound", err)
	}
}
