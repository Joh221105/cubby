package library

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/github/githubtest"
)

// textbookFiles is the textbook app as a repository's files.
func textbookFiles(manifest string) map[string]string {
	return map[string]string{"cubby.toml": manifest, "site/index.html": "<h1>Chapter 1</h1>"}
}

// withGitHub connects lib to a fake GitHub, signed in or not.
func withGitHub(lib *Library, gh *githubtest.Server, signedIn bool) {
	c := &github.Client{HTTP: http.DefaultClient, API: gh.URL}
	if signedIn {
		c.Auth = staticToken(githubtest.Token)
	}
	lib.UseGitHub(c, func() bool { return signedIn })
}

type staticToken string

func (s staticToken) Token(context.Context) (string, error) { return string(s), nil }

func TestNothingFromGitHubInstallsBeforeTheReview(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	gh.Push("john/textbook", false, "main", "aaaaaaa1", textbookFiles(textbookManifest))
	gh.Push("john/textbook", false, "v1.0.0", "bbbbbbb2", textbookFiles(textbookManifest))
	gh.Release("john/textbook", "v1.0.0")
	lib, _ := openLibrary(t)
	withGitHub(lib, gh, false)

	review, _, err := lib.PrepareGitHub(ctx, "github:john/textbook")
	if err != nil {
		t.Fatal(err)
	}
	if review.Publisher != "john" || review.Ref != "v1.0.0" || review.Commit != "bbbbbbb2" || review.Private ||
		review.Network != "none" || review.Runtime != "None (a static site)" || review.Update {
		t.Errorf("review = %+v", review)
	}
	if apps, _ := lib.Apps(ctx); len(apps) != 0 {
		t.Fatalf("an app was installed before the review was accepted: %+v", apps)
	}

	result, err := lib.Install(ctx, review.ID)
	if err != nil {
		t.Fatal(err)
	}
	src := result.App.Source
	if src.Kind != "github" || src.Repo != "john/textbook" || src.Commit != "bbbbbbb2" || src.Label != "john/textbook" ||
		src.ShareLink != "cubby://install?repo=john%2Ftextbook" || src.URL != "https://github.com/john/textbook" {
		t.Errorf("source = %+v", src)
	}
	if entries, _ := os.ReadDir(lib.layout.Staging()); len(entries) != 0 {
		t.Errorf("the download was left in staging: %v", entries)
	}
	if _, err := lib.Install(ctx, review.ID); !errors.Is(err, ErrNoReview) {
		t.Errorf("installing the same review twice = %v, want ErrNoReview", err)
	}
}

func TestDiscardingAReviewDeletesTheDownload(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	gh.Push("john/textbook", false, "main", "aaaaaaa1", textbookFiles(textbookManifest))
	lib, _ := openLibrary(t)
	withGitHub(lib, gh, false)

	review, _, err := lib.PrepareGitHub(ctx, "john/textbook")
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Discard(review.ID); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(lib.layout.Staging()); len(entries) != 0 {
		t.Errorf("staging still holds %v", entries)
	}
	if _, err := lib.Install(ctx, review.ID); !errors.Is(err, ErrNoReview) {
		t.Errorf("installing a discarded review = %v, want ErrNoReview", err)
	}
}

func TestGitHubRepositoriesThatArentCubbyApps(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	gh.Push("john/notes", false, "main", "aaaaaaa1", map[string]string{"README.md": "# Notes"})
	gh.Push("john/broken", false, "main", "bbbbbbb2", map[string]string{"cubby.toml": "schema = 1\n[app]\n"})
	lib, _ := openLibrary(t)
	withGitHub(lib, gh, false)

	if _, _, err := lib.PrepareGitHub(ctx, "john/notes"); err == nil || !strings.Contains(err.Error(), "isn't a Cubby app") {
		t.Errorf("a repository without cubby.toml = %v", err)
	}
	if _, result, err := lib.PrepareGitHub(ctx, "john/broken"); !errors.Is(err, ErrInvalidManifest) || len(result.Diagnostics) == 0 {
		t.Errorf("a broken cubby.toml = %v with %v", err, result.Diagnostics)
	}
	if entries, _ := os.ReadDir(lib.layout.Staging()); len(entries) != 0 {
		t.Errorf("rejected downloads were kept: %v", entries)
	}
}

func TestPrivateRepositoriesExplainWhatToDo(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	gh.Push("john/textbook", true, "main", "aaaaaaa1", textbookFiles(textbookManifest))
	lib, _ := openLibrary(t)

	withGitHub(lib, gh, false)
	if _, _, err := lib.PrepareGitHub(ctx, "john/textbook"); !errors.Is(err, ErrNeedsSignIn) {
		t.Errorf("signed out = %v, want ErrNeedsSignIn", err)
	}

	withGitHub(lib, gh, true)
	review, _, err := lib.PrepareGitHub(ctx, "john/textbook")
	if err != nil || !review.Private {
		t.Fatalf("signed in = %+v, %v", review, err)
	}
	result, err := lib.Install(ctx, review.ID)
	if err != nil || !result.App.Source.Private {
		t.Fatalf("Install() = %+v, %v", result.App, err)
	}

	// The owner removes the collaborator.
	gh.Revoke("john/textbook")
	if _, _, err := lib.PrepareGitHub(ctx, "john/textbook"); !errors.Is(err, ErrNoAccess) {
		t.Errorf("without access = %v, want ErrNoAccess", err)
	}
	if err := lib.CheckUpdates(ctx); err != nil {
		t.Fatal(err)
	}
	if app, _ := lib.App(ctx, "dev.john.textbook"); !app.AccessLost {
		t.Error("the app doesn't show that access was lost")
	}
	// The installed copy still works.
	assertStatus(t, lib, "dev.john.textbook", StatusReady)
}

func TestUpdatesAreReviewedToo(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	gh.Push("john/textbook", false, "main", "aaaaaaa1", textbookFiles(textbookManifest))
	lib, changes := openLibrary(t)
	withGitHub(lib, gh, false)

	review, _, err := lib.PrepareGitHub(ctx, "john/textbook")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Install(ctx, review.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.PrepareUpdate(ctx, "dev.john.textbook"); !errors.Is(err, ErrUpToDate) {
		t.Errorf("PrepareUpdate() with nothing new = %v, want ErrUpToDate", err)
	}

	// A new commit starts using the network.
	updated := strings.Replace(textbookManifest, `network = "none"`, `network = "required"`, 1)
	updated = strings.Replace(updated, `version = "1.0.0"`, `version = "1.1.0"`, 1)
	gh.Push("john/textbook", false, "main", "ccccccc3", textbookFiles(updated))
	before := changes.Load()
	if err := lib.CheckUpdates(ctx); err != nil {
		t.Fatal(err)
	}
	app, _ := lib.App(ctx, "dev.john.textbook")
	if app.Update == nil || app.Update.Commit != "ccccccc3" || changes.Load() == before {
		t.Fatalf("after a new commit: update = %+v, notified = %v", app.Update, changes.Load() != before)
	}

	review, _, err = lib.PrepareUpdate(ctx, "dev.john.textbook")
	if err != nil {
		t.Fatal(err)
	}
	if !review.Update || review.FromVersion != "1.0.0" || review.Version != "1.1.0" ||
		!slices.Contains(review.Changes, "Network use changes from none to required") {
		t.Errorf("update review = %+v", review)
	}
	if _, err := lib.Install(ctx, review.ID); err != nil {
		t.Fatal(err)
	}
	if app, _ := lib.App(ctx, "dev.john.textbook"); app.Update != nil || app.Version != "1.1.0" || app.Source.Commit != "ccccccc3" {
		t.Errorf("after updating: version %s, commit %s, update %+v", app.Version, app.Source.Commit, app.Update)
	}
}

// filesWithSetup is the textbook as an app that runs setup, as a repository's
// files.
func filesWithSetup(version, setup string) map[string]string {
	return map[string]string{"run": "", "cubby.toml": `schema = 1
[app]
id = "dev.john.textbook"
name = "Interactive Textbook"
version = "` + version + `"
[runtime]
kind = "native"
[setup]
run = "` + setup + `"
[launch]
type = "window"
run = "run"
`}
}

// installFromGitHub installs what prepare returns the review of.
func installFromGitHub(t *testing.T, lib *Library, prepare func() (Review, ImportResult, error)) {
	t.Helper()
	review, _, err := prepare()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Install(context.Background(), review.ID); err != nil {
		t.Fatal(err)
	}
}

// offeredUpdate checks for updates and returns the commit offered, or "".
func offeredUpdate(t *testing.T, lib *Library) string {
	t.Helper()
	if err := lib.CheckUpdates(context.Background()); err != nil {
		t.Fatal(err)
	}
	app, err := lib.App(context.Background(), textbookID)
	if err != nil {
		t.Fatal(err)
	}
	if app.Update == nil {
		return ""
	}
	return app.Update.Commit
}

// An update already in the library, being set up or failed, isn't offered
// again: the app page shows it, with Retry if it failed.
func TestAnIncomingUpdateIsntOfferedAgain(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	gh.Push("john/textbook", false, "main", "aaaaaaa1", textbookFiles(textbookManifest))
	lib, _ := openLibrary(t)
	withGitHub(lib, gh, false)
	installFromGitHub(t, lib, func() (Review, ImportResult, error) { return lib.PrepareGitHub(ctx, "john/textbook") })

	gh.Push("john/textbook", false, "main", "bbbbbbb2", filesWithSetup("1.1.0", "exit 3"))
	prepareUpdate := func() (Review, ImportResult, error) { return lib.PrepareUpdate(ctx, textbookID) }
	installFromGitHub(t, lib, prepareUpdate)
	waitForSetup(t, lib, textbookID)
	if got := offeredUpdate(t, lib); got != "" {
		t.Errorf("a failed update is offered again: %s", got)
	}
	// Asked for by name, it can be tried again, such as with cubby update.
	review, _, err := prepareUpdate()
	if err != nil || review.Version != "1.1.0" {
		t.Errorf("PrepareUpdate() of a failed update = %+v, %v; want its review", review, err)
	}

	// A newer commit is an update of its own.
	gh.Push("john/textbook", false, "main", "ccccccc3", filesWithSetup("1.2.0", slowSetup))
	if got := offeredUpdate(t, lib); got != "ccccccc3" {
		t.Errorf("with a newer commit, the update offered is %q", got)
	}
	installFromGitHub(t, lib, prepareUpdate)
	if got := offeredUpdate(t, lib); got != "" {
		t.Errorf("an update being set up is offered again: %s", got)
	}
	if _, _, err := prepareUpdate(); !errors.Is(err, ErrUpdating) {
		t.Errorf("PrepareUpdate() while it's being set up = %v, want ErrUpdating", err)
	}
	if entries, _ := os.ReadDir(lib.layout.Staging()); len(entries) != 1 { // the review above
		t.Errorf("staging holds %v", entries)
	}
}

// Choosing a failed update again stops offering it, but not a newer one.
func TestChoosingAFailedUpdateAgainStopsOfferingIt(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	gh.Push("john/textbook", false, "main", "aaaaaaa1", textbookFiles(textbookManifest))
	lib, _ := openLibrary(t)
	withGitHub(lib, gh, false)
	installFromGitHub(t, lib, func() (Review, ImportResult, error) { return lib.PrepareGitHub(ctx, "john/textbook") })
	gh.Push("john/textbook", false, "main", "bbbbbbb2", filesWithSetup("1.1.0", "exit 3"))
	installFromGitHub(t, lib, func() (Review, ImportResult, error) { return lib.PrepareUpdate(ctx, textbookID) })
	waitForSetup(t, lib, textbookID)
	versions, err := lib.Versions(ctx, textbookID)
	if err != nil || len(versions) != 2 {
		t.Fatalf("Versions() = %+v, %v", versions, err)
	}
	failed, working := versions[0].ID, versions[1].ID
	choose := func(id int64) *Update {
		t.Helper()
		if err := lib.UseVersion(ctx, textbookID, id); err != nil {
			t.Fatal(err)
		}
		waitForSetup(t, lib, textbookID)
		app, err := lib.App(ctx, textbookID)
		if err != nil {
			t.Fatal(err)
		}
		return app.Update
	}

	choose(working) // which drops the failed update, so it's offered again
	if got := offeredUpdate(t, lib); got != "bbbbbbb2" {
		t.Fatalf("after dropping it, the update offered is %q", got)
	}
	if got := choose(failed); got != nil {
		t.Errorf("update offered = %+v, though it's the one chosen", got)
	}

	gh.Push("john/textbook", false, "main", "ccccccc3", textbookFiles(strings.Replace(textbookManifest, "1.0.0", "1.2.0", 1)))
	choose(working)
	if got := offeredUpdate(t, lib); got != "ccccccc3" {
		t.Fatalf("with a newer commit, the update offered is %q", got)
	}
	if got := choose(failed); got == nil || got.Commit != "ccccccc3" {
		t.Errorf("update offered = %+v, want ccccccc3 still", got)
	}
}

// The same commit in someone else's repository is another app's.
func TestAnIncomingVersionFromElsewhereDoesntHideAnUpdate(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	gh.Push("john/textbook", false, "main", "aaaaaaa1", textbookFiles(textbookManifest))
	lib, _ := openLibrary(t)
	withGitHub(lib, gh, false)
	installFromGitHub(t, lib, func() (Review, ImportResult, error) { return lib.PrepareGitHub(ctx, "john/textbook") })

	gh.Push("mallory/textbook", false, "main", "bbbbbbb2", filesWithSetup("1.1.0", "exit 3"))
	installFromGitHub(t, lib, func() (Review, ImportResult, error) { return lib.PrepareGitHub(ctx, "mallory/textbook") })
	waitForSetup(t, lib, textbookID)
	gh.Push("john/textbook", false, "main", "bbbbbbb2", textbookFiles(textbookManifest))
	if got := offeredUpdate(t, lib); got != "bbbbbbb2" {
		t.Errorf("update offered = %q, want john's bbbbbbb2", got)
	}
}

// A new commit that changes nothing Cubby installs, such as to a file it
// excludes, is done with once it's installed.
func TestAnUpdateWithTheSameFilesIsOfferedOnce(t *testing.T) {
	ctx := context.Background()
	gh := githubtest.New(t)
	gh.Push("john/textbook", false, "main", "aaaaaaa1", textbookFiles(textbookManifest))
	lib, _ := openLibrary(t)
	withGitHub(lib, gh, false)
	installFromGitHub(t, lib, func() (Review, ImportResult, error) { return lib.PrepareGitHub(ctx, "john/textbook") })

	gh.Push("john/textbook", false, "main", "bbbbbbb2", textbookFiles(textbookManifest))
	if got := offeredUpdate(t, lib); got != "bbbbbbb2" {
		t.Fatalf("update offered = %q", got)
	}
	installFromGitHub(t, lib, func() (Review, ImportResult, error) { return lib.PrepareUpdate(ctx, textbookID) })
	if got := offeredUpdate(t, lib); got != "" {
		t.Errorf("the installed update is offered again: %s", got)
	}
	if _, _, err := lib.PrepareUpdate(ctx, textbookID); !errors.Is(err, ErrUpToDate) {
		t.Errorf("PrepareUpdate() = %v, want ErrUpToDate", err)
	}
	if versions, _ := lib.Versions(ctx, textbookID); len(versions) != 1 || versions[0].Source.Commit != "bbbbbbb2" {
		t.Errorf("versions = %+v, want the one, at bbbbbbb2", versions)
	}
}

func TestAnotherPublisherCantQuietlyReplaceAnApp(t *testing.T) {
	ctx := context.Background()
	lib, _ := openLibrary(t)
	if _, err := lib.Import(ctx, newAppFolder(t, textbookFiles(textbookManifest))); err != nil {
		t.Fatal(err)
	}
	gh := githubtest.New(t)
	gh.Push("mallory/textbook", false, "main", "aaaaaaa1", textbookFiles(textbookManifest))
	withGitHub(lib, gh, false)

	review, _, err := lib.PrepareGitHub(ctx, "mallory/textbook")
	if err != nil {
		t.Fatal(err)
	}
	if !review.Update || len(review.Changes) == 0 || !strings.Contains(review.Changes[0], "github.com/mallory/textbook") {
		t.Errorf("review = %+v; want it to say the app is being replaced", review)
	}
}
