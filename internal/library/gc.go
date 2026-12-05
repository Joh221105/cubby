package library

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/store"
	"github.com/Joh221105/cubby/internal/toolchain"
)

// logMaxAge is how old a log must be before freeing up space deletes it. The
// newest setup and launch logs of each app always stay.
const logMaxAge = 30 * 24 * time.Hour

// Reclaimable kinds.
const (
	ReclaimVersion   = "version"   // an installed version older than the current and previous ones
	ReclaimToolchain = "toolchain" // a Node, Python, or uv no installed version uses
	ReclaimLog       = "log"       // an old log
	ReclaimLeftover  = "leftover"  // what an interrupted install or removal left behind
)

// Reclaimable is one thing freeing up space removes.
type Reclaimable struct {
	// ID tells Reclaim what to remove. It means nothing else.
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Label describes it, such as "Serve 0.3.0" or "Node 20.18.1".
	Label string `json:"label"`
	Path  string `json:"path"`
	// Bytes is the disk space it takes.
	Bytes int64 `json:"bytes"`
	// AppID is the app a version, log, or leftover belongs to.
	AppID string `json:"appId,omitempty"`

	target    target
	versionID int64
}

// Cleanup is what freeing up space would remove, or has removed.
type Cleanup struct {
	Items []Reclaimable `json:"items"`
	Bytes int64         `json:"bytes"`
}

// Reclaimed is what Reclaim did.
type Reclaimed struct {
	Removed Cleanup `json:"removed"`
	// Skipped are the IDs of what it left: what's in use again, or already
	// gone, since the preview.
	Skipped []string `json:"skipped"`
}

func (c *Cleanup) add(item Reclaimable) {
	c.Items = append(c.Items, item)
	c.Bytes += item.Bytes
}

// id is a Reclaimable's ID for the target.
func (t target) id(kind string) string {
	return kind + "/" + t.top + "/" + t.owner + "/" + t.leaf
}

// Reclaimable lists what FreeUpSpace would remove now, without removing it.
func (lib *Library) Reclaimable(ctx context.Context) (Cleanup, error) {
	lib.changing.Lock()
	defer lib.changing.Unlock()
	return lib.planCleanup(ctx)
}

// FreeUpSpace removes what no app needs: versions older than each app's
// current and previous ones, toolchains no remaining version uses, and old
// logs. It never touches apps' data, or
// anything of an app that's running or setting up. It only ever runs when the
// user asks for it. Whatever can't be removed is left out of the result and
// reported in the error; the rest is still removed.
func (lib *Library) FreeUpSpace(ctx context.Context) (Cleanup, error) {
	done, err := lib.reclaimPlanned(ctx, func(Reclaimable) bool { return true })
	return done.Removed, err
}

// Reclaim is FreeUpSpace for only what the user was shown: the items with the
// given IDs, as Reclaimable listed them. What can be removed is worked out
// afresh, and the IDs only pick from that, so nothing that has come into use
// since is removed, nor anything that wasn't shown.
func (lib *Library) Reclaim(ctx context.Context, previewed []string) (Reclaimed, error) {
	wanted := make(map[string]bool, len(previewed))
	for _, id := range previewed {
		wanted[id] = true
	}
	done, err := lib.reclaimPlanned(ctx, func(item Reclaimable) bool {
		pick := wanted[item.ID]
		delete(wanted, item.ID)
		return pick
	})
	for _, id := range previewed { // in the order they were shown
		if wanted[id] {
			done.Skipped = append(done.Skipped, id)
			delete(wanted, id)
		}
	}
	return done, err
}

// reclaimPlanned removes what's picked from what can be removed now.
func (lib *Library) reclaimPlanned(ctx context.Context, pick func(Reclaimable) bool) (Reclaimed, error) {
	done := Reclaimed{Removed: Cleanup{Items: []Reclaimable{}}, Skipped: []string{}}
	if err := lib.writable(); err != nil {
		return done, err
	}
	lib.changing.Lock()
	defer lib.changing.Unlock()
	plan, err := lib.planCleanup(ctx)
	if err != nil {
		return done, err
	}
	var errs []error
	versionStayed := false
	for _, item := range plan.Items { // toolchains come last
		picked := pick(item)
		if !picked {
			versionStayed = versionStayed || item.Kind == ReclaimVersion
			continue
		}
		if item.Kind == ReclaimToolchain && versionStayed {
			done.Skipped = append(done.Skipped, item.ID) // the version that stayed may use it
			continue
		}
		if err := lib.reclaim(ctx, item); err != nil {
			errs = append(errs, fmt.Errorf("removing %s: %w", item.Label, err))
			versionStayed = versionStayed || item.Kind == ReclaimVersion
			continue
		}
		done.Removed.add(item)
	}
	if len(done.Removed.Items) > 0 {
		lib.notify()
	}
	return done, errors.Join(errs...)
}

// reclaim removes one item.
func (lib *Library) reclaim(ctx context.Context, item Reclaimable) error {
	if item.Kind != ReclaimVersion {
		return lib.remove(item.target)
	}
	forget := func() error { return lib.store.RemoveVersion(ctx, item.versionID) }
	if item.target == (target{}) {
		return forget() // its folder belongs to another version too
	}
	err := lib.removeVersionFolder(item.target, forget)
	lib.manifests.Delete(item.Path)
	return err
}

// planCleanup works out what can be removed. The caller holds changing, so
// nothing is installed or set up meanwhile.
func (lib *Library) planCleanup(ctx context.Context) (Cleanup, error) {
	plan := Cleanup{Items: []Reclaimable{}}
	apps, err := lib.store.Apps(ctx)
	if err != nil {
		return plan, err
	}
	open, err := lib.store.OpenSessions(ctx)
	if err != nil {
		return plan, err
	}
	previous, err := lib.store.PreviousVersions(ctx)
	if err != nil {
		return plan, err
	}
	incoming, err := lib.store.IncomingVersions(ctx)
	if err != nil {
		return plan, err
	}

	var kept []store.Version // by every app, once the plan is carried out
	settingUp := false
	for _, a := range apps {
		versions, err := lib.store.Versions(ctx, a.ID)
		if err != nil {
			return plan, err
		}
		// The database is asked too, for a library opened read-only beside
		// the process that runs the apps.
		setup := slices.ContainsFunc(versions, unfinished)
		settingUp = settingUp || setup
		launched := slices.ContainsFunc(open, func(s store.Session) bool { return s.AppID == a.ID })
		if !appIDs.MatchString(a.ID) || setup || launched || lib.busy(a.ID, versions) {
			kept = append(kept, versions...)
			continue
		}

		keep, drop := split(a, versions, previous[a.ID].ID, incoming[a.ID].ID)
		kept = append(kept, keep...)
		lib.planVersions(&plan, a, keep, drop)
		lib.planLeftovers(&plan, a, versions)
		lib.planLogs(&plan, a)
	}
	if !settingUp {
		lib.planToolchains(&plan, kept)
	}
	return plan, nil
}

func unfinished(v store.Version) bool {
	return v.SetupStatus == store.SetupPending || v.SetupStatus == store.SetupInstalling
}

// split sorts an app's versions, newest first, into those to keep and those
// to drop. It keeps the current version, the one a rollback goes to, one
// being updated to, and working ones newer than the current: the app was
// rolled back from those, and may go forward to them again. A version whose
// record is damaged stays too, since there's no telling what it's about.
func split(a store.App, versions []store.Version, previous, incoming int64) (keep, drop []store.Version) {
	newer := true
	for _, v := range versions {
		if v.ID == a.Current.ID {
			newer = false
		}
		_, sound := versionFolder(v)
		switch {
		case v.ID == a.Current.ID, v.ID == previous, v.ID == incoming, !sound,
			newer && v.SetupStatus == store.SetupReady:
			keep = append(keep, v)
		default:
			drop = append(drop, v)
		}
	}
	return keep, drop
}

func (lib *Library) planVersions(plan *Cleanup, a store.App, keep, drop []store.Version) {
	taken := make(map[string]bool)
	for _, v := range keep {
		taken[strings.ToLower(lib.versionDir(v))] = true
	}
	for _, v := range drop {
		item := Reclaimable{Kind: ReclaimVersion, Label: a.Name + " " + v.Version, AppID: a.ID, versionID: v.ID}
		folder, _ := versionFolder(v) // sound, or split would have kept it
		item.ID = fmt.Sprintf("version/%d/%s/%s", v.ID, a.ID, folder)
		t := target{topApps, a.ID, folder}
		if key := strings.ToLower(lib.path(t)); !taken[key] {
			taken[key] = true
			item.target, item.Path, item.Bytes = t, lib.path(t), diskUse(lib.path(t))
		}
		plan.add(item)
	}
}

// planLeftovers adds the folders among an app's versions that no version
// claims: half-finished imports, and versions whose removal was cut off. If a
// version's record is damaged, any of them could be its folder, so they all
// stay.
func (lib *Library) planLeftovers(plan *Cleanup, a store.App, versions []store.Version) {
	if slices.ContainsFunc(versions, func(v store.Version) bool { _, sound := versionFolder(v); return !sound }) {
		return
	}
	dir := lib.layout.App(a.ID)
	entries, _ := os.ReadDir(dir) // unreadable means nothing to clean
	for _, e := range entries {
		t := target{topApps, a.ID, e.Name()}
		path := lib.path(t)
		claimed := slices.ContainsFunc(versions, func(v store.Version) bool { return sameFolder(lib.versionDir(v), path) })
		if claimed || !e.IsDir() || !t.valid() {
			continue // not a version's, or not one Cubby knows the name of
		}
		plan.add(Reclaimable{ID: t.id(ReclaimLeftover), Kind: ReclaimLeftover, Label: "leftovers of " + a.Name, AppID: a.ID, target: t, Path: path, Bytes: diskUse(path)})
	}
}

// planLogs adds an app's old logs, except the newest of each kind, which the
// app page links to.
func (lib *Library) planLogs(plan *Cleanup, a store.App) {
	for _, kind := range []string{"setup", "launch"} {
		newest := lib.latestLog(a.ID, kind)
		logs, _ := filepath.Glob(filepath.Join(lib.layout.Logs(a.ID), "*-"+kind+".log")) // no logs is fine
		for _, path := range logs {
			info, err := os.Lstat(path)
			if err != nil || path == newest || !info.Mode().IsRegular() || time.Since(info.ModTime()) < logMaxAge {
				continue
			}
			t := target{topLogs, a.ID, filepath.Base(path)}
			plan.add(Reclaimable{ID: t.id(ReclaimLog), Kind: ReclaimLog, Label: a.Name + "'s " + kind + " log from " + info.ModTime().Format(time.DateOnly),
				AppID: a.ID, target: t, Path: path, Bytes: info.Size()})
		}
	}
}

// uvPython matches the folders uv installs Pythons in, such as
// "cpython-3.12.9-macos-aarch64-none". Its first group is the minor version.
var uvPython = regexp.MustCompile(`^[a-z]+-(\d+\.\d+)(?:\D|$)`)

// planToolchains adds the toolchains none of the kept versions uses. If a
// kept version's manifest can't be read, there's no telling what it uses, so
// every toolchain stays.
func (lib *Library) planToolchains(plan *Cleanup, kept []store.Version) {
	node, python := make(map[string]bool), make(map[string]bool) // Node majors, Python minors
	use := func(kind manifest.RuntimeKind, version string) {
		parts := strings.Split(version, ".")
		switch kind {
		case manifest.RuntimeNode:
			node[parts[0]] = true
		case manifest.RuntimePython:
			python[strings.Join(parts[:min(2, len(parts))], ".")] = true
		}
	}
	for _, v := range kept {
		m := lib.installedManifest(v)
		if m == nil {
			return
		}
		use(m.Runtime.Kind, m.Runtime.Version)
		for kind, version := range m.Runtime.Tools {
			use(kind, version)
		}
	}

	lib.planTools(plan, "node", "Node", func(name string) bool {
		major, _, _ := strings.Cut(name, ".")
		return node[major]
	})
	lib.planTools(plan, "python", "Python", func(name string) bool {
		m := uvPython.FindStringSubmatch(name)
		return m == nil || python[m[1]] // folders Cubby doesn't recognize stay
	})
	lib.planTools(plan, "uv", "uv", func(name string) bool {
		return name == toolchain.UVVersion && len(python) > 0
	})
}

// planTools adds the toolchains in one folder that aren't used. Hidden
// entries are uv's own bookkeeping, or a download in progress.
func (lib *Library) planTools(plan *Cleanup, folder, name string, used func(entry string) bool) {
	dir := filepath.Join(lib.layout.Toolchains(), folder)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return // none installed
	}
	for _, e := range entries {
		if used(e.Name()) || strings.HasPrefix(e.Name(), ".") || (!e.IsDir() && e.Type()&(fs.ModeSymlink|fs.ModeIrregular) == 0) {
			continue
		}
		t := target{topToolchains, folder, e.Name()}
		plan.add(Reclaimable{ID: t.id(ReclaimToolchain), Kind: ReclaimToolchain, Label: name + " " + e.Name(), target: t, Path: lib.path(t), Bytes: diskUse(lib.path(t))})
	}
}
