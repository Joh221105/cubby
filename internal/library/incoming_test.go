package library

import (
	"context"
	"errors"
	"testing"

	"github.com/Joh221105/cubby/internal/store"
)

func failedUpdate(t *testing.T, lib *Library) store.Version {
	t.Helper()
	ctx := context.Background()
	if _, err := lib.Import(ctx, nativeApp(t)); err != nil {
		t.Fatal(err)
	}
	update := helperApp(t, "native", "", "exit 3")
	renameVersion(t, update, "1.1.0")
	if _, err := lib.Import(ctx, update); err != nil {
		t.Fatal(err)
	}
	waitForSetup(t, lib, gameID)
	incoming, err := lib.store.IncomingVersions(ctx)
	if err != nil || incoming[gameID].Version != "1.1.0" || incoming[gameID].SetupStatus != store.SetupFailed {
		t.Fatalf("incoming = %+v, %v; want 1.1.0 failed", incoming, err)
	}
	return incoming[gameID]
}

func TestClearIncomingGivesUpOnAFailedUpdate(t *testing.T) {
	ctx := context.Background()
	lib, changes := openLibrary(t)
	failed := failedUpdate(t, lib)

	// The current version isn't touched, so it can go on running.
	if _, err := lib.Launch(ctx, gameID); err != nil {
		t.Fatal(err)
	}
	before := changes.Load()
	if err := lib.ClearIncoming(ctx, gameID); err != nil {
		t.Fatal(err)
	}
	if changes.Load() == before {
		t.Error("ClearIncoming didn't report a change")
	}
	assertStatus(t, lib, gameID, StatusRunning)
	stopGame(t, lib)
	app, err := lib.App(ctx, gameID)
	if err != nil || app.Version != "1.0.0" || app.Name != "Game" || app.Incoming != nil {
		t.Errorf("App() = %+v, %v; want 1.0.0 with nothing incoming", app, err)
	}
	assertVersions(t, lib, "1.1.0 failed", "1.0.0 ready current")

	// Nothing more to clear, and the version can still be used.
	if err := lib.ClearIncoming(ctx, gameID); err != nil {
		t.Errorf("clearing nothing = %v", err)
	}
	if err := lib.UseVersion(ctx, gameID, failed.ID); err != nil {
		t.Error(err)
	}
	waitForSetup(t, lib, gameID)
	if err := lib.ClearIncoming(ctx, "dev.john.other"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("clearing for an app that isn't installed = %v", err)
	}
}

// One being set up is left to finish: it could become current at any moment.
func TestClearIncomingLeavesOneBeingSetUp(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	failed := failedUpdate(t, lib)

	// A retry that has been started, but hasn't got as far as the database.
	lib.mu.Lock()
	lib.settingUp[failed.ID] = true
	lib.mu.Unlock()
	if err := lib.ClearIncoming(ctx, gameID); !errors.Is(err, ErrBusy) {
		t.Errorf("ClearIncoming() during a retry = %v, want ErrBusy", err)
	}
	lib.mu.Lock()
	delete(lib.settingUp, failed.ID)
	lib.mu.Unlock()

	if err := lib.store.SetSetupStatus(ctx, failed.ID, store.SetupInstalling); err != nil {
		t.Fatal(err)
	}
	if err := lib.ClearIncoming(ctx, gameID); !errors.Is(err, ErrBusy) {
		t.Errorf("ClearIncoming() during setup = %v, want ErrBusy", err)
	}
	if app, err := lib.App(ctx, gameID); err != nil || app.Incoming == nil || app.Version != "1.0.0" {
		t.Errorf("App() = %+v, %v; want 1.1.0 still incoming", app, err)
	}
}

// If the update got there first, dismissing it must not roll it back.
func TestClearIncomingDoesntRollBackAnUpdateThatWorked(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	failed := failedUpdate(t, lib)
	if promoted, err := lib.store.FinishSetup(ctx, failed.ID, store.SetupReady, "Game"); err != nil || !promoted {
		t.Fatalf("FinishSetup() = %v, %v", promoted, err)
	}
	if err := lib.ClearIncoming(ctx, gameID); err != nil {
		t.Error(err)
	}
	assertVersions(t, lib, "1.1.0 ready current", "1.0.0 ready")
}
