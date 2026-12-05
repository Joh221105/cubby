package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/library"
)

// helperEnv makes this test binary act as an app that never gets ready.
const helperEnv = "DESKTOP_TEST_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) != "" {
		time.Sleep(time.Minute)
		return
	}
	os.Exit(m.Run())
}

const serverManifest = `schema = 1
[app]
id = "dev.john.site"
name = "Site"
version = "1.0.0"
[runtime]
kind = "native"
[launch]
type = "web-server"
run = "site.exe"
`

// Stop during Starting is what the user asked for, so Launch, which is still
// waiting for the app, doesn't report it as something that went wrong.
func TestStoppingAnAppThatsStartingIsNoError(t *testing.T) {
	ctx := t.Context()
	s, _ := startService(t)
	t.Setenv(helperEnv, "1") // for the app, which is this binary
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	writeFiles(t, src, map[string]string{"cubby.toml": serverManifest})
	if err := os.WriteFile(filepath.Join(src, "site.exe"), binary, 0o700); err != nil {
		t.Fatal(err)
	}
	if result := s.importFolder(ctx, src); result.Error != "" {
		t.Fatalf("%s: %+v", result.Error, result.Import.Diagnostics)
	}

	launched := make(chan error, 1)
	go func() { launched <- s.Launch(ctx, siteID) }()
	waitFor(t, func() bool {
		app, err := s.lib.App(ctx, siteID)
		return err == nil && app.Status == library.StatusStarting && app.LastLaunchedAt != nil
	})
	if err := s.Stop(siteID); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-launched:
		if err != nil {
			t.Errorf("Launch() = %v, want no error", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Launch() didn't return")
	}
	waitFor(t, func() bool {
		app, err := s.lib.App(ctx, siteID)
		return err == nil && app.Status == library.StatusReady && app.LastExit != nil && app.LastExit.Reason == "stopped"
	})

	// Anything else still is an error.
	if err := s.Launch(ctx, "dev.john.other"); err == nil || errors.Is(err, library.ErrStopped) {
		t.Errorf("Launch() of an app that isn't installed = %v", err)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
