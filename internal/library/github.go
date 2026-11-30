package library

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/store"
)

// Errors from installing and updating apps from GitHub.
var (
	// ErrNeedsSignIn means GitHub said the repository doesn't exist while no
	// one was signed in, so it may be private.
	ErrNeedsSignIn = errors.New("this repository isn't public. If it's private, sign in to GitHub to install it")
	// ErrNoAccess means GitHub said the repository doesn't exist for the
	// signed-in user.
	ErrNoAccess = errors.New("your GitHub account can't see this repository. If it's private, ask the owner " +
		"to invite you as a collaborator and to install the Cubby GitHub App on it")
	// ErrUpToDate means the app already has the latest commit.
	ErrUpToDate = errors.New("already up to date")
	// ErrUpdating means the update asked for is already being set up.
	ErrUpdating = errors.New("that update is already being set up; wait for it to finish")
	// ErrNoReview means the review expired or was already used.
	ErrNoReview = errors.New("that install was canceled or already done; start again")
)

// UseGitHub lets the library install apps from GitHub. signedIn reports
// whether a GitHub account is signed in, to explain "not found" errors.
func (lib *Library) UseGitHub(client *github.Client, signedIn func() bool) {
	lib.mu.Lock()
	defer lib.mu.Unlock()
	lib.gh, lib.signedIn = client, signedIn
}

// Review is what the user sees before an app from GitHub or a .cubby file
// runs: where it comes from and exactly what it will run.
type Review struct {
	ID string `json:"id"`
	// Source is "github" or "file". For files, File is the file's name;
	// files are unsigned, so there's no publisher.
	Source    string `json:"source"`
	File      string `json:"file,omitempty"`
	AppID     string `json:"appId"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Summary   string `json:"summary"`
	Publisher string `json:"publisher"` // the repository owner, verified by GitHub
	Repo      string `json:"repo"`      // owner/repo
	URL       string `json:"url"`
	Ref       string `json:"ref"` // the tag or branch resolved
	Commit    string `json:"commit"`
	Private   bool   `json:"private"`
	Runtime   string `json:"runtime"`
	Network   string `json:"network"`
	// Setup and Launch describe what will run, in order, on this platform.
	Setup  []string `json:"setup"`
	Launch string   `json:"launch"`
	Env    []string `json:"env"` // NAME=value
	// For updates: the version being replaced and what changed.
	Update      bool     `json:"update"`
	FromVersion string   `json:"fromVersion,omitempty"`
	Changes     []string `json:"changes"`
	// Diagnostics are the manifest's warnings (errors stop the review).
	Diagnostics manifest.Diagnostics `json:"diagnostics"`
}

// pendingInstall is a downloaded, validated app waiting for the user's OK.
type pendingInstall struct {
	dir    string // staging folder to remove afterwards
	src    string // the app's files inside it
	m      *manifest.Manifest
	origin store.Version
}

// PrepareGitHub downloads an app from GitHub into a staging folder and
// returns its review. Nothing in it runs until Install is called with the
// review's ID.
func (lib *Library) PrepareGitHub(ctx context.Context, refText string) (Review, ImportResult, error) {
	ref, err := github.ParseRef(refText)
	if err != nil {
		return Review{}, ImportResult{}, err
	}
	return lib.prepare(ctx, ref)
}

// PrepareUpdate is PrepareGitHub for the newest commit an installed app
// tracks. It returns ErrUpToDate if there's nothing new, and ErrUpdating if
// that commit is already being set up. One whose setup failed is reviewed
// again: installing it tries the setup again, which is how the CLI retries.
func (lib *Library) PrepareUpdate(ctx context.Context, appID string) (Review, ImportResult, error) {
	a, err := lib.store.App(ctx, appID)
	if err != nil {
		return Review{}, ImportResult{}, err
	}
	ref, ok := trackedRef(a.Current)
	if !ok {
		return Review{}, ImportResult{}, fmt.Errorf("%s wasn't installed from GitHub", a.Name)
	}
	gh, err := lib.client()
	if err != nil {
		return Review{}, ImportResult{}, err
	}
	resolved, err := gh.Resolve(ctx, ref)
	if err != nil {
		return Review{}, ImportResult{}, lib.explain(err)
	}
	if resolved.SHA == a.Current.CommitSHA {
		return Review{}, ImportResult{}, ErrUpToDate
	}
	incoming, err := lib.store.IncomingVersions(ctx)
	if err != nil {
		return Review{}, ImportResult{}, err
	}
	if v := incoming[appID]; unfinished(v) && isCommit(v, ref, resolved.SHA) {
		return Review{}, ImportResult{}, fmt.Errorf("%s %s: %w", a.Name, v.Version, ErrUpdating)
	}
	return lib.prepare(ctx, ref)
}

func (lib *Library) prepare(ctx context.Context, ref github.Ref) (Review, ImportResult, error) {
	gh, err := lib.client()
	if err != nil {
		return Review{}, ImportResult{}, err
	}
	resolved, err := gh.Resolve(ctx, ref)
	if err != nil {
		return Review{}, ImportResult{}, lib.explain(err)
	}

	id, err := newID()
	if err != nil {
		return Review{}, ImportResult{}, err
	}
	dir := filepath.Join(lib.layout.Staging(), id)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return Review{}, ImportResult{}, err
	}
	src, err := gh.Download(ctx, ref, resolved.SHA, dir)
	if err != nil {
		return Review{}, ImportResult{}, errors.Join(lib.explain(err), os.RemoveAll(dir))
	}

	m, result, err := loadStaged(src, ref.FullName())
	if err != nil {
		return Review{}, result, errors.Join(err, os.RemoveAll(dir))
	}

	origin := store.Version{Source: store.SourceGitHub, Repo: ref.FullName(), CommitSHA: resolved.SHA,
		SourceRef: ref.Ref, Private: resolved.Repository.Private}
	review := lib.review(ctx, m, Review{
		Source:    string(store.SourceGitHub),
		Publisher: resolved.Repository.Owner.Login,
		Repo:      ref.FullName(),
		URL:       ref.URL(),
		Ref:       resolved.Ref,
		Commit:    resolved.SHA,
		Private:   resolved.Repository.Private,
	})
	return lib.hold(review, result, &pendingInstall{dir: dir, src: src, m: m, origin: origin})
}

// loadStaged loads and checks the manifest of a downloaded app. what names
// the download for errors.
func loadStaged(src, what string) (*manifest.Manifest, ImportResult, error) {
	m, diags, err := manifest.Load(src)
	result := ImportResult{Diagnostics: diags}
	if result.Diagnostics == nil {
		result.Diagnostics = manifest.Diagnostics{}
	}
	switch {
	case errors.Is(err, os.ErrNotExist):
		err = fmt.Errorf("%s has no %s at its root, so it isn't a Cubby app", what, manifest.FileName)
	case err == nil && m == nil:
		err = ErrInvalidManifest
	case err == nil:
		err = supported(m)
	}
	return m, result, err
}

// hold keeps a prepared install until the user answers its review.
func (lib *Library) hold(review Review, result ImportResult, p *pendingInstall) (Review, ImportResult, error) {
	review.ID, review.Diagnostics = filepath.Base(p.dir), result.Diagnostics
	lib.mu.Lock()
	lib.pending[review.ID] = p
	lib.mu.Unlock()
	return review, result, nil
}

// Install installs a reviewed app.
func (lib *Library) Install(ctx context.Context, reviewID string) (ImportResult, error) {
	lib.mu.Lock()
	p, ok := lib.pending[reviewID]
	delete(lib.pending, reviewID)
	lib.mu.Unlock()
	if !ok {
		return ImportResult{}, ErrNoReview
	}
	defer os.RemoveAll(p.dir) //nolint:errcheck // a leftover staging folder is removed on the next start
	result, err := lib.importFrom(ctx, p.src, p.m, p.origin, ImportResult{Diagnostics: manifest.Diagnostics{}})
	if err == nil {
		lib.mu.Lock()
		delete(lib.updates, p.m.App.ID)
		lib.mu.Unlock()
		lib.notify()
	}
	return result, err
}

// Discard drops a review the user declined, deleting its download.
func (lib *Library) Discard(reviewID string) error {
	lib.mu.Lock()
	p, ok := lib.pending[reviewID]
	delete(lib.pending, reviewID)
	lib.mu.Unlock()
	if !ok {
		return nil
	}
	return os.RemoveAll(p.dir)
}

// review describes what installing m will run, on top of r's source fields.
func (lib *Library) review(ctx context.Context, m *manifest.Manifest, r Review) Review {
	r.AppID = m.App.ID
	r.Name = m.App.Name
	r.Version = m.App.Version
	r.Summary = m.App.Summary
	r.Runtime = describeRuntime(m.Runtime)
	r.Network = string(m.App.Network)
	r.Setup = setupSteps(m)
	r.Changes = []string{}
	if target, ok := m.LaunchFor(manifest.CurrentPlatform()); ok {
		r.Launch = describeLaunch(target)
		for _, name := range slices.Sorted(maps.Keys(target.Env)) {
			r.Env = append(r.Env, name+"="+target.Env[name])
		}
	}
	if a, err := lib.store.App(ctx, m.App.ID); err == nil {
		r.Update, r.FromVersion = true, a.Current.Version
		// Another publisher can't quietly take over an app by reusing its ID.
		if from := reviewOrigin(r); a.Current.Source != store.SourceKind(r.Source) || a.Current.Repo != r.Repo {
			r.Changes = append(r.Changes, fmt.Sprintf("Replaces %s from %s with the copy from %s",
				a.Name, sourceLabel(a.Current), from))
		}
		if old := lib.installedManifest(a.Current); old != nil {
			r.Changes = append(r.Changes, changes(old, m)...)
		}
	}
	return r
}

// reviewOrigin names where a review's app comes from.
func reviewOrigin(r Review) string {
	if r.Source == string(store.SourceFile) {
		return r.File
	}
	return "github.com/" + r.Repo
}

// trackedRef is the reference an installed version follows for updates.
func trackedRef(v store.Version) (github.Ref, bool) {
	owner, repo, ok := strings.Cut(v.Repo, "/")
	if v.Source != store.SourceGitHub || !ok {
		return github.Ref{}, false
	}
	return github.Ref{Owner: owner, Repo: repo, Ref: v.SourceRef}, true
}

// isCommit reports whether v was installed from the commit sha of ref's
// repository.
func isCommit(v store.Version, ref github.Ref, sha string) bool {
	return v.Source == store.SourceGitHub && strings.EqualFold(v.Repo, ref.FullName()) && v.CommitSHA == sha
}

func (lib *Library) client() (*github.Client, error) {
	lib.mu.Lock()
	defer lib.mu.Unlock()
	if lib.gh == nil {
		return nil, errors.New("installing from GitHub isn't available here")
	}
	return lib.gh, nil
}

// explain turns GitHub's "not found" into what the user can do about it.
func (lib *Library) explain(err error) error {
	if !errors.Is(err, github.ErrNotFound) {
		return err
	}
	if lib.isSignedIn() {
		return fmt.Errorf("%w (%w)", ErrNoAccess, err)
	}
	return fmt.Errorf("%w (%w)", ErrNeedsSignIn, err)
}

// isSignedIn reports whether a GitHub account is signed in. It asks the OS
// keychain, which can wait on the user, so the lock isn't held meanwhile.
func (lib *Library) isSignedIn() bool {
	lib.mu.Lock()
	signedIn := lib.signedIn
	lib.mu.Unlock()
	return signedIn != nil && signedIn()
}

func newID() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// stagingMaxAge is how old an unreviewed download must be before Open deletes
// it. Another Cubby process (the CLI next to the desktop app) may still be
// showing a younger one.
const stagingMaxAge = 24 * time.Hour

// cleanStaging deletes downloads that were never reviewed.
func (lib *Library) cleanStaging() {
	staging, err := lib.openTop(topStaging)
	if err != nil || staging == nil {
		return // retried on the next start
	}
	defer staging.Close()                       //nolint:errcheck // only a handle to the folder
	entries, _ := fs.ReadDir(staging.FS(), ".") // unreadable means nothing to clean
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > stagingMaxAge {
			_ = removeAll(staging, e.Name()) // retried on the next start
		}
	}
}

// Update is a newer commit of an installed GitHub app.
type Update struct {
	Ref    string `json:"ref"`
	Commit string `json:"commit"`
}

// updateState is what the last check learned about one app.
type updateState struct {
	update     *Update
	accessLost bool
}

// CheckUpdates asks GitHub whether each app installed from it has a newer
// commit, not counting one that's already the app's incoming version, and
// whether the user can still reach it. Apps that can't be
// checked right now (offline, rate limited, or private while signed out)
// keep their last result.
func (lib *Library) CheckUpdates(ctx context.Context) error {
	gh, err := lib.client()
	if err != nil {
		return err
	}
	// Read before the apps: an update that takes over in between is then seen
	// in both rather than in neither.
	incoming, err := lib.store.IncomingVersions(ctx)
	if err != nil {
		return err
	}
	apps, err := lib.store.Apps(ctx)
	if err != nil {
		return err
	}
	var errs []error
	changed := false
	for _, a := range apps {
		ref, ok := trackedRef(a.Current)
		if !ok {
			continue
		}
		var state updateState
		resolved, err := gh.Resolve(ctx, ref)
		switch {
		case errors.Is(err, github.ErrNotFound) && a.Current.Private && !lib.isSignedIn():
			// GitHub hides private repositories from anyone signed out, so
			// this says nothing about the user's access.
			errs = append(errs, fmt.Errorf("checking %s for updates: %w", a.Name, lib.explain(err)))
			continue
		case errors.Is(err, github.ErrNotFound):
			state.accessLost = true
		case err != nil:
			errs = append(errs, fmt.Errorf("checking %s for updates: %w", a.Name, err))
			continue
		case resolved.SHA != a.Current.CommitSHA && !isCommit(incoming[a.ID], ref, resolved.SHA):
			state.update = &Update{Ref: resolved.Ref, Commit: resolved.SHA}
		}
		lib.mu.Lock()
		if old := lib.updates[a.ID]; old.accessLost != state.accessLost || !sameUpdate(old.update, state.update) {
			lib.updates[a.ID] = state
			changed = true
		}
		lib.mu.Unlock()
	}
	if changed {
		lib.notify()
	}
	return errors.Join(errs...)
}

func sameUpdate(a, b *Update) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

// updateFor returns the last update check for an app.
func (lib *Library) updateFor(appID string) updateState {
	lib.mu.Lock()
	defer lib.mu.Unlock()
	return lib.updates[appID]
}

// source describes where an installed version came from.
func source(v store.Version) Source {
	s := Source{Kind: string(v.Source), Label: sourceLabel(v)}
	if ref, ok := trackedRef(v); ok {
		s.Repo, s.Ref, s.Commit, s.Private = v.Repo, v.SourceRef, v.CommitSHA, v.Private
		s.ShareLink, s.URL = ref.InstallLink(), ref.URL()
	}
	return s
}

// sourceLabel names a version's source for people: a folder or a repository.
func sourceLabel(v store.Version) string {
	if ref, ok := trackedRef(v); ok {
		return ref.String()
	}
	return displayPath(v.SourcePath)
}
