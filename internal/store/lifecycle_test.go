package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// A library from schema 3 keeps its apps, versions, and launches.
func TestUpgradingALibraryFromSchema3(t *testing.T) {
	ctx := context.Background()
	migrations, err := embeddedMigrations()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "cubby.db")
	db := openRaw(t, path)
	if err := applyMigrations(ctx, db, migrations[:3]); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO apps (id, name, favorite, added_at) VALUES ('dev.john.serve', 'Serve', 1, 5)`)
	mustExec(t, db, `INSERT INTO versions (id, app_id, version, content_hash, source_kind, source_path, imported_at, setup_status)
		VALUES (7, 'dev.john.serve', '1.0.0', 'abcdef0123', 'folder', '/src', 5, 'ready')`)
	mustExec(t, db, `UPDATE apps SET current_version_id = 7`)
	mustExec(t, db, `INSERT INTO sessions (id, app_id, version_id, pid, port, started_at, ended_at, exit_code, end_reason,
			stderr_tail, log_path, process_started_at)
		VALUES (3, 'dev.john.serve', 7, 42, 41000, 1000, 5000, 2, 'crashed', 'oh no', '/log', 900)`)
	mustExec(t, db, `INSERT INTO sessions (id, app_id, version_id, started_at) VALUES (4, 'dev.john.serve', 7, 6000)`)

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeOrFail(t, s.db) })
	app, err := s.App(ctx, "dev.john.serve")
	if err != nil || !app.Favorite || app.Current.ID != 7 || app.Current.Folder != "" {
		t.Errorf("App() = %+v, %v", app, err)
	}
	sessions, err := s.sessions(ctx, `ORDER BY id`)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("sessions = %+v, %v; want both", sessions, err)
	}
	got := sessions[0]
	if got.ID != 3 || got.VersionID != 7 || got.PID != 42 || got.Port != 41000 || got.StartedAt.UnixMilli() != 1000 ||
		got.EndedAt.UnixMilli() != 5000 || got.ExitCode == nil || *got.ExitCode != 2 || got.EndReason != EndCrashed ||
		got.StderrTail != "oh no" || got.LogPath != "/log" || got.ProcessStartedAt.UnixMicro() != 900 {
		t.Errorf("session = %+v, want every column kept", got)
	}
	if open, err := s.OpenSessions(ctx); err != nil || len(open) != 1 || open[0].ID != 4 {
		t.Errorf("OpenSessions() = %+v, %v", open, err)
	}
	if rows, err := s.db.Query(`PRAGMA foreign_key_check`); err != nil || rows.Next() {
		t.Errorf("foreign_key_check found problems (%v)", err)
	} else if err := rows.Close(); err != nil {
		t.Error(err)
	}
}

func TestOpenReadOnly(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cubby.db")
	if _, err := OpenReadOnly(ctx, path); !errors.Is(err, ErrOldSchema) {
		t.Errorf("a missing database = %v, want ErrOldSchema", err)
	}
	migrations, err := embeddedMigrations()
	if err != nil {
		t.Fatal(err)
	}
	old := openRaw(t, path)
	if err := applyMigrations(ctx, old, migrations[:len(migrations)-1]); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReadOnly(ctx, path); !errors.Is(err, ErrOldSchema) {
		t.Errorf("an old database = %v, want ErrOldSchema", err)
	}

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeOrFail(t, s.db) })
	addVersion(t, s, "1.0.0", SetupReady)
	ro, err := OpenReadOnly(ctx, path) // beside the open, writable one
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeOrFail(t, ro.db) })
	if apps, err := ro.Apps(ctx); err != nil || len(apps) != 1 {
		t.Errorf("Apps() = %+v, %v", apps, err)
	}
	if err := ro.SetFavorite(ctx, "dev.john.serve", true); err == nil {
		t.Error("a read-only store wrote to the database")
	}

	mustExec(t, s.db, "PRAGMA user_version = 999")
	if _, err := OpenReadOnly(ctx, path); !errors.Is(err, ErrNewerSchema) {
		t.Errorf("a newer database = %v, want ErrNewerSchema", err)
	}
}

// addVersion records a version of dev.john.serve, newer than any before it.
func addVersion(t *testing.T, s *Store, version string, status SetupStatus) Version {
	t.Helper()
	nextImport = nextImport.Add(time.Minute)
	v, created, err := s.RecordImport(context.Background(), "Serve "+version, Version{AppID: "dev.john.serve", Version: version,
		ContentHash: "hash-" + version, Source: SourceFolder, SourcePath: "/src", ImportedAt: nextImport, SetupStatus: status})
	if err != nil || !created {
		t.Fatalf("RecordImport(%s) = %v, %v", version, created, err)
	}
	return v
}

var nextImport = time.UnixMilli(1_700_000_000_000)

// assertApp checks the app's name, current version, and incoming version.
func assertApp(t *testing.T, s *Store, name string, current, incoming int64) {
	t.Helper()
	ctx := context.Background()
	app, err := s.App(ctx, "dev.john.serve")
	if err != nil {
		t.Fatal(err)
	}
	in, err := s.IncomingVersions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if app.Name != name || app.Current.ID != current || in[app.ID].ID != incoming {
		t.Errorf("app = %q on version %d with %d incoming; want %q on %d with %d",
			app.Name, app.Current.ID, in[app.ID].ID, name, current, incoming)
	}
}

func TestUpdatesWaitForTheirSetup(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	finish := func(v Version, status SetupStatus, wantPromoted bool) {
		t.Helper()
		promoted, err := s.FinishSetup(ctx, v.ID, status, "Serve "+v.Version)
		if err != nil || promoted != wantPromoted {
			t.Errorf("FinishSetup(%s, %s) = %v, %v; want %v", v.Version, status, promoted, err, wantPromoted)
		}
	}

	// A first install is current from the start, even before its setup.
	first := addVersion(t, s, "1.0.0", SetupPending)
	assertApp(t, s, "Serve 1.0.0", first.ID, 0)
	finish(first, SetupFailed, false)
	assertApp(t, s, "Serve 1.0.0", first.ID, 0)

	// So is a fix for one that never worked.
	fixed := addVersion(t, s, "1.0.1", SetupPending)
	assertApp(t, s, "Serve 1.0.1", fixed.ID, 0)
	finish(fixed, SetupReady, false)

	// An update waits, and a failed one never takes over.
	broken := addVersion(t, s, "1.1.0", SetupPending)
	assertApp(t, s, "Serve 1.0.1", fixed.ID, broken.ID)
	finish(broken, SetupFailed, false)
	assertApp(t, s, "Serve 1.0.1", fixed.ID, broken.ID)

	// A newer update replaces it, and takes over once it's ready.
	good := addVersion(t, s, "1.2.0", SetupPending)
	assertApp(t, s, "Serve 1.0.1", fixed.ID, good.ID)
	finish(broken, SetupReady, false) // retried late; no longer what the user asked for
	assertApp(t, s, "Serve 1.0.1", fixed.ID, good.ID)
	finish(broken, SetupFailed, false)
	finish(good, SetupReady, true)
	assertApp(t, s, "Serve 1.2.0", good.ID, 0)

	// A rollback skips the version that never worked.
	if previous, err := s.PreviousVersions(ctx); err != nil || previous["dev.john.serve"].ID != fixed.ID {
		t.Errorf("PreviousVersions() = %+v, %v; want 1.0.1", previous, err)
	}

	// Choosing a version drops the incoming one.
	waiting := addVersion(t, s, "1.3.0", SetupPending)
	assertApp(t, s, "Serve 1.2.0", good.ID, waiting.ID)
	if err := s.SetCurrent(ctx, "dev.john.serve", fixed.ID, "Serve 1.0.1"); err != nil {
		t.Fatal(err)
	}
	finish(waiting, SetupReady, false)
	assertApp(t, s, "Serve 1.0.1", fixed.ID, 0)

	// A version without setup takes over at once.
	if err := s.SetIncoming(ctx, "dev.john.serve", broken.ID); err != nil {
		t.Fatal(err)
	}
	static := addVersion(t, s, "2.0.0", SetupReady)
	assertApp(t, s, "Serve 2.0.0", static.ID, 0)
	if err := s.SetIncoming(ctx, "dev.john.other", broken.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetIncoming() for another app = %v, want ErrNotFound", err)
	}
}

// Importing what an app is already on changes nothing about its update, which
// may be from elsewhere.
func TestImportingTheCurrentVersionKeepsTheIncomingOne(t *testing.T) {
	s := openStore(t)
	current := addVersion(t, s, "1.0.0", SetupReady)
	update := addVersion(t, s, "1.1.0", SetupPending)
	for _, status := range []SetupStatus{SetupInstalling, SetupFailed} {
		if err := s.SetSetupStatus(context.Background(), update.ID, status); err != nil {
			t.Fatal(err)
		}
		if _, created, err := s.RecordImport(context.Background(), "Serve 1.0.0", current); err != nil || created {
			t.Fatalf("RecordImport() = %v, %v", created, err)
		}
		assertApp(t, s, "Serve 1.0.0", current.ID, update.ID)
	}

	// Importing any other version that's ready is choosing it.
	other := addVersion(t, s, "1.2.0", SetupReady)
	assertApp(t, s, "Serve 1.2.0", other.ID, 0)
}

func TestRemovingAVersionKeepsItsLaunches(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	old := addVersion(t, s, "1.0.0", SetupReady)
	current := addVersion(t, s, "1.1.0", SetupReady)
	incoming := addVersion(t, s, "1.2.0", SetupPending)
	id, err := s.StartSession(ctx, Session{AppID: "dev.john.serve", VersionID: old.ID, StartedAt: time.UnixMilli(1000)})
	if err != nil {
		t.Fatal(err)
	}

	for what, v := range map[string]Version{"current": current, "incoming": incoming, "running": old} {
		if err := s.RemoveVersion(ctx, v.ID); !errors.Is(err, ErrVersionInUse) {
			t.Errorf("removing the %s version = %v, want ErrVersionInUse", what, err)
		}
	}
	if err := s.EndSession(ctx, id, time.UnixMilli(4000), nil, EndStopped, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveVersion(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	if versions, err := s.Versions(ctx, "dev.john.serve"); err != nil || len(versions) != 2 {
		t.Errorf("Versions() = %+v, %v; want the other two", versions, err)
	}
	if last, err := s.LastSessions(ctx); err != nil || last["dev.john.serve"].ID != id || last["dev.john.serve"].VersionID != 0 {
		t.Errorf("last session = %+v, %v; want it kept without its version", last["dev.john.serve"], err)
	}
	if times, _ := s.PlayTimes(ctx, time.Now()); times["dev.john.serve"] != 3*time.Second {
		t.Errorf("play time = %s, want 3s", times["dev.john.serve"])
	}
}

func TestUninstallLeavesARecordUntilItsFinished(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	v := addVersion(t, s, "1.0.0", SetupReady)
	addVersion(t, s, "1.1.0", SetupPending)
	if _, err := s.StartSession(ctx, Session{AppID: v.AppID, VersionID: v.ID, StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddToCollection(ctx, v.AppID, "Tools"); err != nil {
		t.Fatal(err)
	}

	if err := s.Uninstall(ctx, "dev.john.missing", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("uninstalling a missing app = %v, want ErrNotFound", err)
	}
	if unfinished, _ := s.UnfinishedUninstalls(ctx); len(unfinished) != 0 {
		t.Errorf("that left %+v", unfinished)
	}
	if err := s.Uninstall(ctx, v.AppID, true); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"apps", "versions", "sessions", "app_collections"} {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s still has %d rows (%v)", table, n, err)
		}
	}
	if unfinished, err := s.UnfinishedUninstalls(ctx); err != nil || len(unfinished) != 1 || unfinished[0] != (Uninstall{AppID: v.AppID, DeleteData: true}) {
		t.Errorf("UnfinishedUninstalls() = %+v, %v", unfinished, err)
	}
	if err := s.FinishUninstall(ctx, v.AppID); err != nil {
		t.Fatal(err)
	}
	if unfinished, _ := s.UnfinishedUninstalls(ctx); len(unfinished) != 0 {
		t.Errorf("after finishing: %+v", unfinished)
	}
}
