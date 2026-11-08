package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A broken update rolls back in one step, and the app's data survives.
func TestRollingBackABrokenUpdate(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	const id = "dev.john.game"

	if _, err := lib.Import(ctx, nativeApp(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Launch(ctx, id); err != nil {
		t.Fatal(err)
	}
	envFile := filepath.Join(lib.layout.Data(id), "env.txt")
	eventually(t, func() bool { _, err := os.Stat(envFile); return err == nil }, "the app to start")
	if err := lib.Stop(id); err != nil {
		t.Fatal(err)
	}
	saved := filepath.Join(lib.layout.Data(id), "save.json")
	write(t, saved, `{"level": 7}`)

	// The update crashes on launch.
	if _, err := lib.Import(ctx, helperApp(t, "native", `env = { GAME_MODE = "crash" }`, "")); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Launch(ctx, id); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return statusOf(t, lib, id) == StatusCrashed }, "the update to crash")

	app, err := lib.App(ctx, id)
	if err != nil || app.Previous == nil {
		t.Fatalf("after the update: previous = %+v, %v; want the first version", app.Previous, err)
	}
	if err := lib.UseVersion(ctx, id, app.Previous.ID); err != nil {
		t.Fatal(err)
	}

	assertStatus(t, lib, id, StatusReady)
	if err := os.Remove(envFile); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Launch(ctx, id); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { _, err := os.Stat(envFile); return err == nil }, "the old version to start")
	if got := readFile(t, saved); got != `{"level": 7}` {
		t.Errorf("save data after rolling back = %q", got)
	}

	// Versions can't change under a running app.
	versions, err := lib.Versions(ctx, id)
	if err != nil || len(versions) != 2 || versions[0].Current || !versions[1].Current {
		t.Fatalf("Versions() = %+v, %v; want the older one current", versions, err)
	}
	if err := lib.UseVersion(ctx, id, versions[0].ID); !errors.Is(err, ErrBusy) {
		t.Errorf("UseVersion() while running = %v, want ErrBusy", err)
	}
}

func TestUpdateFromSource(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	src := newAppFolder(t, map[string]string{"cubby.toml": textbookManifest, "site/index.html": "<h1>v1</h1>"})
	if _, err := lib.Import(ctx, src); err != nil {
		t.Fatal(err)
	}

	if result, err := lib.UpdateFromSource(ctx, "dev.john.textbook"); err != nil || !result.Unchanged {
		t.Errorf("UpdateFromSource() with no changes = %+v, %v; want unchanged", result, err)
	}
	write(t, filepath.Join(src, "site", "index.html"), "<h1>v2</h1>")
	if result, err := lib.UpdateFromSource(ctx, "dev.john.textbook"); err != nil || result.Unchanged {
		t.Errorf("UpdateFromSource() after a change = %+v, %v; want a new version", result, err)
	}

	if err := os.RemoveAll(src); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.UpdateFromSource(ctx, "dev.john.textbook"); err == nil {
		t.Error("UpdateFromSource() with the folder gone succeeded")
	}
}
