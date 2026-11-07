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

	"github.com/Joh221105/cubby/internal/layout"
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

	// Background setups run under bg, which Close cancels before waiting
	// for them through setups.
	bg     context.Context
	cancel context.CancelFunc
	setups sync.WaitGroup

	mu        sync.Mutex
	running   map[string]*instance // by app ID
	settingUp map[int64]bool       // version IDs whose setup is running
}

// Open opens the library in l, creating it if needed. onChange, if not nil,
// is called whenever the set of apps or their running state changes,
// including when an app exits on its own.
func Open(ctx context.Context, l layout.Layout, onChange func()) (*Library, error) {
	db, err := store.Open(ctx, l.Database())
	if err != nil {
		return nil, err
	}
	if err := db.FailInterruptedSetups(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}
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
	}, nil
}

// Close stops every running app and any setup in progress, and closes the
// library.
func (lib *Library) Close() error {
	lib.cancel()
	lib.mu.Lock()
	running := make([]*instance, 0, len(lib.running))
	for _, inst := range lib.running {
		running = append(running, inst)
	}
	lib.mu.Unlock()

	var errs []error
	for _, inst := range running {
		errs = append(errs, inst.Stop())
	}
	lib.setups.Wait()
	return errors.Join(append(errs, lib.store.Close())...)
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
	// LastLaunchedAt and PlayTimeMs come from launch sessions (milestone M3).
	LastLaunchedAt *int64 `json:"lastLaunchedAt,omitempty"`
	PlayTimeMs     int64  `json:"playTimeMs"`
}

// Status is what an app's Play button can do.
type Status string

// App states.
const (
	StatusReady       Status = "ready"
	StatusStarting    Status = "starting" // launched, waiting for it to answer
	StatusRunning     Status = "running"
	StatusInstalling  Status = "installing"
	StatusSetupFailed Status = "setup-failed"
)

// Source is where an app's current version came from.
type Source struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

// Apps lists every app in the library, by name.
func (lib *Library) Apps(ctx context.Context) ([]App, error) {
	stored, err := lib.store.Apps(ctx)
	if err != nil {
		return nil, err
	}
	apps := make([]App, 0, len(stored))
	for _, a := range stored {
		apps = append(apps, lib.summarize(a))
	}
	return apps, nil
}

func (lib *Library) app(ctx context.Context, id string) (App, error) {
	a, err := lib.store.App(ctx, id)
	if err != nil {
		return App{}, err
	}
	return lib.summarize(a), nil
}

// summarize combines an app's database row with its installed manifest.
func (lib *Library) summarize(a store.App) App {
	app := App{
		ID:          a.ID,
		Name:        a.Name,
		Version:     a.Current.Version,
		Status:      lib.status(a),
		Favorite:    a.Favorite,
		Collections: []string{},
		Source:      Source{Kind: string(a.Current.Source), Label: displayPath(a.Current.SourcePath)},
		AddedAt:     a.AddedAt.UnixMilli(),
	}
	if m, _, _ := manifest.Load(lib.versionDir(a.Current)); m != nil {
		app.Summary = m.App.Summary
		app.Runtime = string(m.Runtime.Kind)
		app.Network = string(m.App.Network)
		app.Collections = append(app.Collections, m.App.Tags...)
	}
	return app
}

func (lib *Library) status(a store.App) Status {
	lib.mu.Lock()
	inst, running := lib.running[a.ID]
	starting := running && inst.starting
	lib.mu.Unlock()
	switch {
	case starting:
		return StatusStarting
	case running:
		return StatusRunning
	case a.Current.SetupStatus == store.SetupFailed:
		return StatusSetupFailed
	case a.Current.SetupStatus == store.SetupReady:
		return StatusReady
	default:
		return StatusInstalling
	}
}

// versionDir is the folder an installed version lives in, named after its
// version number and the start of its content hash, e.g. "0.4.0+a1b2c3d".
func (lib *Library) versionDir(v store.Version) string {
	return lib.layout.Version(v.AppID, v.Version+"+"+v.ContentHash[:7])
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
