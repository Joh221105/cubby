package main

import (
	"context"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Joh221105/cubby/internal/layout"
)

func TestLibraryServiceOpensTheDatabaseOnStartup(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	t.Setenv(layout.HomeEnv, root)

	var s LibraryService
	if _, err := s.Status(ctx); err == nil {
		t.Error("Status() before startup succeeded, want an error")
	}
	if err := s.ServiceStartup(ctx, application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.ServiceShutdown(); err != nil {
			t.Error(err)
		}
	})

	status, err := s.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if status.DataDir != root || status.SchemaVersion < 1 {
		t.Errorf("Status() = %+v, want data dir %q and a migrated schema", status, root)
	}
}
