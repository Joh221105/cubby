package main

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/github/githubtest"
	"github.com/Joh221105/cubby/internal/library"
)

// Once a GitHub update's setup fails, the update isn't offered again, so
// Retry on the app's page has to be able to finish it.
func TestRetrySetupFinishesAFailedGitHubUpdate(t *testing.T) {
	ctx := t.Context()
	s, root := startService(t)
	gh := githubtest.New(t)
	s.lib.UseGitHub(&github.Client{HTTP: http.DefaultClient, API: gh.URL}, func() bool { return false })
	g := &GitHubService{library: s}
	const repo = "john/site"
	gh.Push(repo, false, "main", "aaaaaaa1", map[string]string{"cubby.toml": siteManifest, "icon.png": "", "index.html": ""})
	if result := s.Install(ctx, reviewed(t, g.Prepare(ctx, repo))); result.Error != "" {
		t.Fatal(result.Error)
	}

	// The update's setup fails until the app's data folder holds a file.
	gh.Push(repo, false, "main", "bbbbbbb2", map[string]string{"cubby.toml": brokenManifest("1.1.0", needsFile), "icon.png": "", "site.exe": ""})
	result := s.Install(ctx, reviewed(t, g.PrepareUpdate(ctx, siteID)))
	if result.Error != "" || result.Import.App.Version != "1.0.0" || result.Import.App.Incoming == nil {
		t.Fatalf("Install() = %+v, want 1.0.0 with an incoming version", result)
	}
	s.lib.WaitForSetups()
	app, err := s.lib.App(ctx, siteID)
	if err != nil || app.Version != "1.0.0" || app.Incoming == nil || app.Incoming.Status != library.StatusSetupFailed || app.SetupLogPath == "" {
		t.Fatalf("App() = %+v, %v; want 1.0.0 with 1.1.0 failed, and its log", app, err)
	}

	writeFiles(t, filepath.Join(root, "data", siteID), map[string]string{"needed": ""})
	if err := s.RetrySetup(ctx, siteID); err != nil {
		t.Fatal(err)
	}
	s.lib.WaitForSetups()
	app, err = s.lib.App(ctx, siteID)
	if err != nil || app.Version != "1.1.0" || app.Incoming != nil || !strings.HasPrefix(app.Source.Commit, "bbbbbbb2") {
		t.Errorf("App() after Retry = %+v, %v; want 1.1.0", app, err)
	}
}

func reviewed(t *testing.T, r ReviewResult) string {
	t.Helper()
	if r.Review == nil {
		t.Fatalf("no review: %+v", r)
	}
	return r.Review.ID
}
