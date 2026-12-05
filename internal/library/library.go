// Package library is Cubby's core: it imports apps into the library, lists
// them, and launches and stops them. The desktop app and the CLI are thin
// front ends over it.
package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Joh221105/cubby/internal/github"
	"github.com/Joh221105/cubby/internal/layout"
	"github.com/Joh221105/cubby/internal/lock"
	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/store"
	"github.com/Joh221105/cubby/internal/toolchain"
)

// Library is an open library. It is safe for concurrent use.
type Library struct {
	layout   layout.Layout
	store    *store.Store
	tools    *toolchain.Manager
	onChange func()
	// owner is the lock that makes this process the only one changing the
	// library; nil if it was opened read-only.
	owner *lock.Lock

	// changing is held while versions are installed, switched, or removed, so
	// that those never overlap. It's always taken before mu.
	changing sync.Mutex

	// Background setups run under bg, which Close cancels before waiting
	// for them through setups.
	bg     context.Context
	cancel context.CancelFunc
	setups sync.WaitGroup
	// watchers records each launch's end; Close waits for them so every
	// session is closed before the store is.
	watchers sync.WaitGroup

	mu        sync.Mutex
	running   map[string]*instance // by app ID
	settingUp map[int64]bool       // version IDs whose setup is running

	// manifests caches each installed version's manifest by folder. Versions
	// never change once installed, so a cached manifest never goes stale.
	manifests sync.Map

	// GitHub installs (see github.go), guarded by mu.
	gh       *github.Client
	signedIn func() bool
	pending  map[string]*pendingInstall // reviews waiting for an answer, by ID
	updates  map[string]updateState     // the last update check, by app ID
}

// Errors from sharing a library between processes.
var (
	// ErrInUse means another process owns the library.
	ErrInUse = errors.New("another Cubby process is using this library")
	// ErrReadOnly means the library was opened with ReadOnly.
	ErrReadOnly = errors.New("the library is open for reading only")
)

// openWait is how long Open waits for another process, such as a cubby
// command that's about to finish, to let go of the library.
const openWait = 5 * time.Second

// Options are how to open a library.
type Options struct {
	// OnChange, if not nil, is called whenever the set of apps or their
	// running state changes, including when an app exits on its own. It must
	// not change the library itself, nor call Reclaimable: either would wait
	// for the change that's being reported to finish.
	OnChange func()
	// ReadOnly opens the library beside the process that owns it, without
	// changing anything. Changes return ErrReadOnly.
	ReadOnly bool
	// Wait is how long to wait for another process that owns the library
	// before returning ErrInUse. Ignored with ReadOnly.
	Wait time.Duration
}

// Open opens the library in l for changes, creating it if needed, as the only
// process that may do so until Close. If another process owns it and doesn't
// finish within a few seconds, Open returns ErrInUse. onChange is as in
// Options.
func Open(ctx context.Context, l layout.Layout, onChange func()) (*Library, error) {
	return OpenWith(ctx, l, Options{OnChange: onChange, Wait: openWait})
}

// OpenWith is Open with options.
func OpenWith(ctx context.Context, l layout.Layout, opts Options) (*Library, error) {
	if opts.ReadOnly {
		db, err := openReadOnly(ctx, l)
		if err != nil {
			return nil, err
		}
		return newLibrary(l, db, opts.OnChange), nil
	}

	owner, err := takeOwnership(ctx, l, opts.Wait)
	if err != nil {
		return nil, err
	}
	db, err := store.Open(ctx, l.Database())
	if err != nil {
		return nil, errors.Join(err, owner.Release())
	}
	lib := newLibrary(l, db, opts.OnChange)
	lib.owner = owner
	if err := lib.recover(ctx); err != nil {
		lib.cancel()
		return nil, errors.Join(err, db.Close(), owner.Release())
	}
	return lib, nil
}

// acquireLock is replaced in tests of disks without locks.
var acquireLock = lock.AcquireWithin

func takeOwnership(ctx context.Context, l layout.Layout, wait time.Duration) (*lock.Lock, error) {
	owner, err := acquireLock(ctx, l.Lock(), wait)
	if errors.Is(err, lock.ErrHeld) {
		return nil, ErrInUse
	}
	return owner, err
}

// openReadOnly opens the database for reading. One that's missing or from an
// older Cubby is first created or migrated, which only the owner may do.
// Where locks aren't supported (some network disks), no other process can be
// the owner, and migrating is safe without one: each step is a transaction.
// Any other trouble with the lock doesn't rule out an owner.
func openReadOnly(ctx context.Context, l layout.Layout) (*store.Store, error) {
	db, err := store.OpenReadOnly(ctx, l.Database())
	if !errors.Is(err, store.ErrOldSchema) {
		return db, err
	}
	owner, lockErr := takeOwnership(ctx, l, 0)
	if lockErr != nil && !errors.Is(lockErr, errors.ErrUnsupported) {
		return nil, lockErr
	}
	migrated, err := store.Open(ctx, l.Database())
	if err == nil {
		err = migrated.Close()
	}
	if owner != nil {
		err = errors.Join(err, owner.Release())
	}
	if err != nil {
		return nil, err
	}
	return store.OpenReadOnly(ctx, l.Database())
}

func newLibrary(l layout.Layout, db *store.Store, onChange func()) *Library {
	bg, cancel := context.WithCancel(context.Background())
	return &Library{
		layout:    l,
		store:     db,
		tools:     toolchain.New(l.Toolchains()),
		onChange:  onChange,
		bg:        bg,
		cancel:    cancel,
		running:   make(map[string]*instance),
		settingUp: make(map[int64]bool),
		pending:   make(map[string]*pendingInstall),
		updates:   make(map[string]updateState),
	}
}

// recover cleans up what an earlier Cubby left behind by quitting in the
// middle of something, such as in a crash. Only the owner may: to anyone
// else, a running app or setup looks just like a leftover one.
func (lib *Library) recover(ctx context.Context) error {
	if err := lib.store.FailInterruptedSetups(ctx); err != nil {
		return err
	}
	lib.cleanStaging()
	if err := lib.reconcile(ctx); err != nil {
		return err
	}
	return lib.resumeUninstalls(ctx)
}

// writable returns ErrReadOnly if the library was opened for reading only.
func (lib *Library) writable() error {
	if lib.owner == nil {
		return ErrReadOnly
	}
	return nil
}

// Close stops every running app and any setup in progress, and closes the
// library. Apps that can't be stopped are left for the next start.
func (lib *Library) Close() error {
	lib.cancel()
	lib.mu.Lock()
	running := make([]*instance, 0, len(lib.running))
	for _, inst := range lib.running {
		inst.stopping = true
		running = append(running, inst)
	}
	lib.mu.Unlock()

	errs := make([]error, len(running))
	var stops sync.WaitGroup
	for i, inst := range running {
		stops.Go(func() {
			if errs[i] = inst.Stop(); inst.alive() {
				// Not waited for. Its session stays open, so the next start
				// ends the app, or finds that it's gone.
				lib.unwatch(inst)
			}
		})
	}
	stops.Wait()
	lib.setups.Wait()
	lib.watchers.Wait()
	errs = append(errs, lib.store.Close())
	if lib.owner != nil {
		errs = append(errs, lib.owner.Release())
	}
	return errors.Join(errs...)
}

// Location is the folder the library lives in.
func (lib *Library) Location() string {
	return lib.layout.Root
}

// SchemaVersion is the library database's schema version.
func (lib *Library) SchemaVersion(ctx context.Context) (int, error) {
	return lib.store.SchemaVersion(ctx)
}

// App is an app as the library shows it.
type App struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Summary     string   `json:"summary"`
	Runtime     string   `json:"runtime"`
	Status      Status   `json:"status"`
	Favorite    bool     `json:"favorite"`
	Collections []string `json:"collections"`
	Network     string   `json:"network"`
	Source      Source   `json:"source"`
	// AddedAt is Unix milliseconds.
	AddedAt int64 `json:"addedAt"`
	// LastLaunchedAt is Unix milliseconds; nil if it has never run.
	LastLaunchedAt *int64 `json:"lastLaunchedAt,omitempty"`
	PlayTimeMs     int64  `json:"playTimeMs"`
	// LastExit is how the last launch ended; nil while running or if it has
	// never run.
	LastExit *Exit `json:"lastExit,omitempty"`
	// LogPath is the last launch's log file.
	LogPath string `json:"logPath,omitempty"`
	// SetupLogPath is the latest setup log, if the app has a setup step.
	SetupLogPath string `json:"setupLogPath,omitempty"`

	// Files from the installed version, as paths relative to its folder;
	// AppFile resolves them.
	Icon        string   `json:"icon,omitempty"`
	Screenshots []string `json:"screenshots"`
	Readme      string   `json:"readme,omitempty"`
	Repo        string   `json:"repo,omitempty"`

	// For GitHub apps, from the last update check: a newer commit, or that
	// the user can no longer reach the repository.
	Update     *Update `json:"update,omitempty"`
	AccessLost bool    `json:"accessLost"`

	// Previous is the working version installed before the current one, which
	// a rollback returns to; nil if there isn't one.
	Previous *VersionRef `json:"previous,omitempty"`
	// Incoming is the update being set up, or whose setup failed; nil if
	// there isn't one. Until it's ready, everything else here describes the
	// current version, which stays playable.
	Incoming *Incoming `json:"incoming,omitempty"`
}

// Incoming is a version being set up to replace an app's current one.
type Incoming struct {
	ID      int64  `json:"id"`
	Version string `json:"version"`
	// Status is StatusInstalling or StatusSetupFailed; RetrySetup retries a
	// failed one.
	Status Status `json:"status"`
}

// VersionRef names one installed version.
type VersionRef struct {
	ID      int64  `json:"id"`
	Version string `json:"version"`
}

// Status is what an app's Play button can do.
type Status string

// App states.
const (
	StatusReady       Status = "ready"
	StatusStarting    Status = "starting" // launched, waiting for it to answer
	StatusRunning     Status = "running"
	StatusStopping    Status = "stopping" // Stop pressed, waiting for it to exit
	StatusCrashed     Status = "crashed"  // the last launch crashed; Play is allowed
	StatusInstalling  Status = "installing"
	StatusSetupFailed Status = "setup-failed"
)

// Source is where an app's current version came from.
type Source struct {
	Kind  string `json:"kind"` // "folder" or "github"
	Label string `json:"label"`
	// For GitHub apps: the repository, the ref it follows (empty for the
	// latest release or default branch), the commit installed, and whether
	// the repository is private.
	Repo    string `json:"repo,omitempty"`
	Ref     string `json:"ref,omitempty"`
	Commit  string `json:"commit,omitempty"`
	Private bool   `json:"private"`
	// ShareLink installs the app in Cubby; URL is its GitHub page.
	ShareLink string `json:"shareLink,omitempty"`
	URL       string `json:"url,omitempty"`
}

// Apps lists every app in the library, by name.
func (lib *Library) Apps(ctx context.Context) ([]App, error) {
	stored, err := lib.store.Apps(ctx)
	if err != nil {
		return nil, err
	}
	history, err := lib.history(ctx)
	if err != nil {
		return nil, err
	}
	apps := make([]App, 0, len(stored))
	for _, a := range stored {
		apps = append(apps, lib.summarize(a, history))
	}
	return apps, nil
}

// App returns one app as the library shows it.
func (lib *Library) App(ctx context.Context, id string) (App, error) {
	// The app's row and its history are two reads. A setup that finishes
	// between them makes its version current after the first and takes it
	// out of the history before the second, which reads as the old version
	// with nothing incoming. So read the row again, and start over if its
	// current version moved; setups finishing back to back are rare enough
	// that a few tries settle it.
	for try := 0; ; try++ {
		a, err := lib.store.App(ctx, id)
		if err != nil {
			return App{}, err
		}
		history, err := lib.history(ctx)
		if err != nil {
			return App{}, err
		}
		again, err := lib.store.App(ctx, id)
		if err != nil {
			return App{}, err
		}
		if again.Current.ID == a.Current.ID || try == 4 {
			return lib.summarize(again, history), nil
		}
	}
}

// launchHistory is what the library knows about every app beyond its own
// row: its last launch, total play time, and collections.
type launchHistory struct {
	last        map[string]store.Session
	playTimes   map[string]time.Duration
	memberships map[string][]int64
	collections map[int64]string
	previous    map[string]store.Version
	incoming    map[string]store.Version
}

func (lib *Library) history(ctx context.Context) (launchHistory, error) {
	var h launchHistory
	var err error
	if h.last, err = lib.store.LastSessions(ctx); err != nil {
		return h, err
	}
	if h.playTimes, err = lib.store.PlayTimes(ctx, time.Now()); err != nil {
		return h, err
	}
	if h.memberships, err = lib.store.Memberships(ctx); err != nil {
		return h, err
	}
	if h.previous, err = lib.store.PreviousVersions(ctx); err != nil {
		return h, err
	}
	if h.incoming, err = lib.store.IncomingVersions(ctx); err != nil {
		return h, err
	}
	collections, err := lib.store.Collections(ctx)
	h.collections = make(map[int64]string, len(collections))
	for _, c := range collections {
		h.collections[c.ID] = c.Name
	}
	return h, err
}

// summarize combines an app's database row, its launch history, and its
// installed manifest.
func (lib *Library) summarize(a store.App, h launchHistory) App {
	last, launched := h.last[a.ID]
	app := App{
		ID:          a.ID,
		Name:        a.Name,
		Version:     a.Current.Version,
		Status:      lib.status(a, last),
		PlayTimeMs:  h.playTimes[a.ID].Milliseconds(),
		LogPath:     last.LogPath,
		Favorite:    a.Favorite,
		Collections: []string{},
		Screenshots: []string{},
		Source:      source(a.Current),
		AddedAt:     a.AddedAt.UnixMilli(),
	}
	if p, ok := h.previous[a.ID]; ok {
		app.Previous = &VersionRef{ID: p.ID, Version: p.Version}
	}
	incoming, updating := h.incoming[a.ID]
	if updating {
		app.Incoming = &Incoming{ID: incoming.ID, Version: incoming.Version, Status: StatusInstalling}
		if incoming.SetupStatus == store.SetupFailed {
			app.Incoming.Status = StatusSetupFailed
		}
	}
	state := lib.updateFor(a.ID)
	app.Update, app.AccessLost = state.update, state.accessLost
	if launched {
		startedAt := last.StartedAt.UnixMilli()
		app.LastLaunchedAt = &startedAt
		if !last.EndedAt.IsZero() {
			app.LastExit = &Exit{Reason: last.EndReason, ExitCode: last.ExitCode,
				EndedAt: last.EndedAt.UnixMilli(), StderrTail: last.StderrTail}
		}
	}
	for _, id := range h.memberships[a.ID] {
		app.Collections = append(app.Collections, h.collections[id])
	}
	if m := lib.installedManifest(a.Current); m != nil {
		app.Summary = m.App.Summary
		app.Runtime = string(m.Runtime.Kind)
		app.Network = string(m.App.Network)
		app.Icon = m.App.Icon
		app.Screenshots = append(app.Screenshots, m.App.Screenshots...)
		app.Readme = m.App.Readme
		app.Repo = m.App.Repo
		if needsSetup(m) || updating {
			app.SetupLogPath = lib.latestLog(a.ID, "setup")
		}
	}
	return app
}

// installedManifest returns an installed version's manifest, or nil if it
// can't be read.
func (lib *Library) installedManifest(v store.Version) *manifest.Manifest {
	dir := lib.versionDir(v)
	if m, ok := lib.manifests.Load(dir); ok {
		return m.(*manifest.Manifest)
	}
	m, _, _ := manifest.Load(dir)
	if m != nil {
		lib.manifests.Store(dir, m)
	}
	return m
}

// latestLog is the newest log of the given kind ("setup" or "launch") for an
// app. Log names start with their UTC start time, so they sort by age.
func (lib *Library) latestLog(appID, kind string) string {
	logs, _ := filepath.Glob(filepath.Join(lib.layout.Logs(appID), "*-"+kind+".log")) // no logs is fine
	if len(logs) == 0 {
		return ""
	}
	return logs[len(logs)-1]
}

func (lib *Library) status(a store.App, last store.Session) Status {
	lib.mu.Lock()
	inst, running := lib.running[a.ID]
	starting := running && inst.starting
	stopping := running && inst.stopping
	lib.mu.Unlock()
	switch {
	case stopping:
		return StatusStopping
	case starting:
		return StatusStarting
	case running:
		return StatusRunning
	case a.Current.SetupStatus == store.SetupFailed:
		return StatusSetupFailed
	// A crash counts against the version that crashed, so rolling back
	// clears it.
	case a.Current.SetupStatus == store.SetupReady && last.EndReason == store.EndCrashed && last.VersionID == a.Current.ID:
		return StatusCrashed
	case a.Current.SetupStatus == store.SetupReady:
		return StatusReady
	default:
		return StatusInstalling
	}
}

// versionDir is the folder an installed version lives in. If the library's
// record of it is damaged, that's a folder that doesn't exist.
func (lib *Library) versionDir(v store.Version) string {
	folder, ok := versionFolder(v)
	if !ok {
		return filepath.Join(lib.layout.Root, topApps, ".damaged")
	}
	return lib.layout.Version(v.AppID, folder)
}

// shortHash is how much of the content hash is in a version folder's name,
// unless another version already has that name.
const shortHash = 7

// folderName is a version folder's name: its version number and the start of
// its content hash, e.g. "0.4.0+a1b2c3d".
func folderName(v store.Version, hashLength int) string {
	return v.Version + "+" + v.ContentHash[:min(hashLength, len(v.ContentHash))]
}

func (lib *Library) notify() {
	if lib.onChange != nil {
		lib.onChange()
	}
}

// displayPath shortens the home folder to ~ for display.
func displayPath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if rel, err := filepath.Rel(home, p); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.Join("~", rel)
	}
	return p
}
