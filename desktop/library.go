package main

import (
	"context"
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/store"
)

// LibraryService gives the UI access to Cubby's library. Its exported methods
// are callable from TypeScript through generated bindings.
type LibraryService struct {
	root  string
	store *store.Store
}

// Status summarizes the library's storage for the UI.
type Status struct {
	DataDir       string `json:"dataDir"`
	SchemaVersion int    `json:"schemaVersion"`
}

// ServiceStartup opens the library database, migrating it if needed, before
// the window loads. An error here stops the app from starting.
func (s *LibraryService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	root, err := layout.Root()
	if err != nil {
		return err
	}
	db, err := store.Open(ctx, layout.DatabasePath(root))
	if err != nil {
		return err
	}
	s.root, s.store = root, db
	return nil
}

// ServiceShutdown closes the library database.
func (s *LibraryService) ServiceShutdown() error {
	if s.store == nil {
		return nil
	}
	return s.store.Close()
}

// Status returns where the library lives and its database schema version.
func (s *LibraryService) Status(ctx context.Context) (Status, error) {
	if s.store == nil {
		return Status{}, errors.New("the library isn't open")
	}
	version, err := s.store.SchemaVersion(ctx)
	if err != nil {
		return Status{}, err
	}
	return Status{DataDir: s.root, SchemaVersion: version}, nil
}
