package main

import (
	"context"
	"fmt"

	"github.com/Joh221105/cubby/internal/library"
)

// UninstallResult reports an uninstall that removed the app from the library.
type UninstallResult struct {
	App library.Uninstalled `json:"app"`
	// Warning says which of the app's files couldn't be removed yet; empty if
	// all of them were.
	Warning string `json:"warning"`
}

// Uninstall removes an app, and its saved data too if deleteData is set. It
// returns an error if the app is still in the library.
func (s *LibraryService) Uninstall(ctx context.Context, appID string, deleteData bool) (UninstallResult, error) {
	removed, err := s.lib.Uninstall(ctx, appID, deleteData)
	if err != nil && removed.ID == "" {
		return UninstallResult{}, err
	}
	result := UninstallResult{App: removed}
	if err != nil {
		result.Warning = err.Error()
	}
	return result, nil
}

// CleanupResult reports what freeing up space removed. Like AddAppResult,
// failures come back as Error: what was removed is reported either way.
type CleanupResult struct {
	Removed library.Cleanup `json:"removed"`
	Error   string          `json:"error"`
}

// Reclaimable lists what FreeUpSpace would remove, without removing it.
func (s *LibraryService) Reclaimable(ctx context.Context) (library.Cleanup, error) {
	return s.lib.Reclaimable(ctx)
}

// FreeUpSpace removes what no app needs.
func (s *LibraryService) FreeUpSpace(ctx context.Context) CleanupResult {
	removed, err := s.lib.FreeUpSpace(ctx)
	result := CleanupResult{Removed: removed}
	if err != nil {
		result.Error = err.Error()
	}
	return result
}

// DismissIncoming gives up on an update whose setup failed. The app stays on
// its current version, and the failed one stays in its versions list.
func (s *LibraryService) DismissIncoming(ctx context.Context, appID string) error {
	versions, err := s.lib.Versions(ctx, appID)
	if err != nil {
		return err
	}
	for _, v := range versions {
		if v.Current {
			return s.lib.UseVersion(ctx, appID, v.ID)
		}
	}
	return fmt.Errorf("%s has no current version", appID)
}
