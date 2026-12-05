package main

import (
	"context"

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

// CleanupResult reports what freeing up space did. Like AddAppResult,
// failures come back as Error: what was removed is reported either way.
type CleanupResult struct {
	Cleanup library.Reclaimed `json:"cleanup"`
	Error   string            `json:"error"`
}

// Reclaimable lists what can be removed to free up space.
func (s *LibraryService) Reclaimable(ctx context.Context) (library.Cleanup, error) {
	return s.lib.Reclaimable(ctx)
}

// FreeUpSpace removes what the user was shown: the items Reclaimable listed
// with the given IDs, if they still can be.
func (s *LibraryService) FreeUpSpace(ctx context.Context, previewed []string) CleanupResult {
	cleanup, err := s.lib.Reclaim(ctx, previewed)
	result := CleanupResult{Cleanup: cleanup}
	if err != nil {
		result.Error = err.Error()
	}
	return result
}

// DismissIncoming gives up on an update whose setup failed. The app stays on
// its current version, and the failed one stays in its versions list.
func (s *LibraryService) DismissIncoming(ctx context.Context, appID string) error {
	return s.lib.ClearIncoming(ctx, appID)
}
