package library

import (
	"context"
	"errors"
	"fmt"
	"os/exec"

	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/proc"
	"github.com/Joh221105/cubby/internal/store"
)

// needsSetup reports whether a version must be prepared before it can run:
// its toolchains installed, its venv built, or its setup command run.
func needsSetup(m *manifest.Manifest) bool {
	return m.Runtime.Kind == manifest.RuntimePython || m.Runtime.Kind == manifest.RuntimeNode ||
		len(m.Runtime.Tools) > 0 || m.Setup.Run != ""
}

// RetrySetup runs the app's setup again after it failed: its update's, if
// it's being updated, or else its current version's.
func (lib *Library) RetrySetup(ctx context.Context, id string) error {
	if err := lib.writable(); err != nil {
		return err
	}
	lib.changing.Lock()
	defer lib.changing.Unlock()
	a, err := lib.store.App(ctx, id)
	if err != nil {
		return err
	}
	incoming, err := lib.store.IncomingVersions(ctx)
	if err != nil {
		return err
	}
	v := a.Current
	if update, ok := incoming[id]; ok {
		v = update
	}
	if v.SetupStatus != store.SetupFailed {
		return fmt.Errorf("%s's setup hasn't failed", a.Name)
	}
	lib.startSetup(v)
	return nil
}

// WaitForSetups blocks until every setup in progress has finished. The CLI
// uses it so that importing from a terminal sets the app up before exiting.
func (lib *Library) WaitForSetups() {
	lib.setups.Wait()
}

// Logs is the folder holding an app's setup and launch logs.
func (lib *Library) Logs(id string) string {
	return lib.layout.Logs(id)
}

// startSetup runs v's setup in the background, unless it's already running.
// It reports whether it started it. The caller holds changing.
func (lib *Library) startSetup(v store.Version) bool {
	lib.mu.Lock()
	if lib.settingUp[v.ID] {
		lib.mu.Unlock()
		return false
	}
	lib.settingUp[v.ID] = true
	lib.setups.Add(1)
	lib.mu.Unlock()

	go func() {
		defer lib.setups.Done()
		setupErr := lib.setup(lib.bg, v)
		// Not lib.bg: when Cubby is quitting, the failure should still be
		// recorded. Close waits for this goroutine before closing the store.
		_ = lib.finishSetup(context.Background(), v, setupErr) // a lost update shows as failed on next start

		lib.mu.Lock()
		delete(lib.settingUp, v.ID)
		lib.mu.Unlock()
		lib.notify()
	}()
	return true
}

// finishSetup records how v's setup ended. An update that's ready becomes
// the app's current version; one that failed changes nothing, so the version
// that worked stays.
func (lib *Library) finishSetup(ctx context.Context, v store.Version, setupErr error) error {
	status, name := store.SetupReady, ""
	m := lib.installedManifest(v)
	switch {
	case setupErr != nil:
		status = store.SetupFailed
	case m == nil: // deleted while it was being set up
		status = store.SetupFailed
	default:
		name = m.App.Name
	}
	promoted, err := lib.store.FinishSetup(ctx, v.ID, status, name)
	if err != nil {
		return err
	}
	if promoted {
		// The last update check compared against the old version.
		lib.mu.Lock()
		delete(lib.updates, v.AppID)
		lib.mu.Unlock()
	}
	if status == store.SetupFailed {
		return lib.replaceFailed(ctx, v)
	}
	return nil
}

// replaceFailed moves an app off v, whose setup failed, if v is its current
// version and an update is already on its way: the app has never worked, so
// there's nothing to keep.
func (lib *Library) replaceFailed(ctx context.Context, v store.Version) error {
	lib.changing.Lock()
	defer lib.changing.Unlock()
	a, err := lib.store.App(ctx, v.AppID)
	if err != nil || a.Current.ID != v.ID {
		return err
	}
	incoming, err := lib.store.IncomingVersions(ctx)
	if err != nil {
		return err
	}
	update, ok := incoming[a.ID]
	if !ok {
		return nil
	}
	name := a.Name
	if m := lib.installedManifest(update); m != nil {
		name = m.App.Name
	}
	return lib.store.SetCurrent(ctx, a.ID, update.ID, name)
}

// setup prepares an installed version to run. Everything it does is
// written to a setup log in the app's log folder.
func (lib *Library) setup(ctx context.Context, v store.Version) (err error) {
	if err := lib.store.SetSetupStatus(ctx, v.ID, store.SetupInstalling); err != nil {
		return err
	}
	lib.notify()

	log, err := lib.newLog(v.AppID, "setup")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			logf(log, "\nSetup failed: %v\n", err)
		} else {
			logf(log, "\nSetup finished.\n")
		}
		err = errors.Join(err, log.Close())
	}()

	dir := lib.versionDir(v)
	m, _, err := manifest.Load(dir)
	if err != nil {
		return err
	}
	if m == nil {
		return errors.New("the installed cubby.toml is invalid")
	}

	tools, err := lib.toolchains(ctx, m, log)
	if err != nil {
		return err
	}
	if err := adapterFor(m.Runtime.Kind).prepare(ctx, lib.tools, m, dir, log); err != nil {
		return err
	}
	if m.Setup.Run == "" {
		return nil
	}

	target, _ := m.LaunchFor(manifest.CurrentPlatform()) // its env applies to setup too
	port, err := freePort()
	if err != nil {
		return err
	}
	env, values, err := lib.environment(m, dir, target, tools, port)
	if err != nil {
		return err
	}
	logf(log, "\n$ %s\n", m.Setup.Run)
	cmd := proc.Shell(manifest.Expand(m.Setup.Run, values))
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = log
	cmd.Stderr = log
	return runToCompletion(ctx, cmd)
}

// runToCompletion runs cmd in its own process group and waits for it,
// stopping the whole group if ctx is canceled.
func runToCompletion(ctx context.Context, cmd *exec.Cmd) error {
	group, err := proc.Start(cmd)
	if err != nil {
		return err
	}
	select {
	case <-group.Done():
		return group.Err()
	case <-ctx.Done():
		return errors.Join(ctx.Err(), group.Stop())
	}
}
