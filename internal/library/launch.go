package library

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"howett.net/plist"

	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/proc"
	"github.com/Joh221105/cubby/internal/staticserve"
)

// Launched describes an app after Launch.
type Launched struct {
	// URL is where a web app is served, to open in the browser. It is empty
	// for window apps.
	URL string `json:"url"`
	// AlreadyRunning is true when the app was running before Launch; apps
	// run one instance at a time.
	AlreadyRunning bool `json:"alreadyRunning"`
}

// runner is a running app: a process group or Cubby's static file server.
type runner interface {
	Stop() error
	Done() <-chan struct{}
}

// instance is one launch of an app.
type instance struct {
	runner
	url     string
	cleanup func() // runs after the app exits, e.g. closing its log file
}

// Launch starts the app's current version. If it's already running, Launch
// returns its URL instead of starting a second copy.
func (lib *Library) Launch(ctx context.Context, id string) (Launched, error) {
	launched, err := lib.launch(ctx, id)
	if err == nil && !launched.AlreadyRunning {
		lib.notify()
	}
	return launched, err
}

func (lib *Library) launch(ctx context.Context, id string) (Launched, error) {
	lib.mu.Lock()
	defer lib.mu.Unlock()
	if inst, ok := lib.running[id]; ok {
		return Launched{URL: inst.url, AlreadyRunning: true}, nil
	}

	a, err := lib.store.App(ctx, id)
	if err != nil {
		return Launched{}, err
	}
	dir := lib.versionDir(a.Current)
	m, _, err := manifest.Load(dir)
	if err != nil {
		return Launched{}, err
	}
	if m == nil {
		return Launched{}, fmt.Errorf("the installed copy of %s has an invalid cubby.toml; import it again", a.Name)
	}
	platform := manifest.CurrentPlatform()
	target, ok := m.LaunchFor(platform)
	if !ok {
		return Launched{}, fmt.Errorf("%s doesn't run on %s", m.App.Name, platform.Label())
	}

	inst, err := lib.start(dir, m, target)
	if err != nil {
		return Launched{}, fmt.Errorf("launching %s: %w", m.App.Name, err)
	}
	lib.running[id] = inst
	go lib.watch(id, inst)
	return Launched{URL: inst.url}, nil
}

func (lib *Library) start(dir string, m *manifest.Manifest, target manifest.Launch) (*instance, error) {
	switch target.Type {
	case manifest.LaunchStaticSite:
		srv, err := staticserve.Start(filepath.Join(dir, filepath.FromSlash(target.Root)), 0)
		if err != nil {
			return nil, err
		}
		return &instance{runner: srv, url: srv.URL(), cleanup: func() {}}, nil
	case manifest.LaunchWindow:
		if m.Runtime.Kind == manifest.RuntimeNative {
			return lib.startNative(dir, m, target)
		}
	}
	return nil, fmt.Errorf("%s %s apps can't be launched yet", m.Runtime.Kind, target.Type)
}

// startNative runs a native app's executable in its own process group, with
// its output going to a new log file.
func (lib *Library) startNative(dir string, m *manifest.Manifest, target manifest.Launch) (*instance, error) {
	exe, err := executable(dir, target.Run)
	if err != nil {
		return nil, err
	}
	env, err := lib.launchEnv(m.App.ID)
	if err != nil {
		return nil, err
	}
	logFile, err := lib.newLog(m.App.ID)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(exe)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	group, err := proc.Start(cmd)
	if err != nil {
		return nil, errors.Join(err, logFile.Close())
	}
	return &instance{runner: group, cleanup: func() { _ = logFile.Close() }}, nil // the app has exited; nothing else will write to it
}

// launchEnv is the environment Cubby gives every app on top of its own:
// its ID, a data folder that survives updates, and a free port.
func (lib *Library) launchEnv(appID string) ([]string, error) {
	dataDir := lib.layout.Data(appID)
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	return []string{
		"CUBBY_APP_ID=" + appID,
		"CUBBY_DATA_DIR=" + dataDir,
		"CUBBY_PORT=" + strconv.Itoa(port),
	}, nil
}

// newLog creates the log file for one launch, named by its start time.
func (lib *Library) newLog(appID string) (*os.File, error) {
	dir := lib.layout.Logs(appID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	name := time.Now().UTC().Format("20060102T150405.000Z") + "-launch.log"
	return os.Create(filepath.Join(dir, name))
}

// watch waits for an app to exit, however it exits, and updates the library.
func (lib *Library) watch(id string, inst *instance) {
	<-inst.Done()
	inst.cleanup()
	lib.mu.Lock()
	if lib.running[id] == inst {
		delete(lib.running, id)
	}
	lib.mu.Unlock()
	lib.notify()
}

// Stop stops a running app and everything it started. Stopping an app that
// isn't running does nothing.
func (lib *Library) Stop(id string) error {
	lib.mu.Lock()
	inst, ok := lib.running[id]
	lib.mu.Unlock()
	if !ok {
		return nil
	}
	return inst.Stop()
}

// executable resolves a native app's run path to the file to start. For a
// macOS .app bundle that's the executable its Info.plist names, so Cubby
// holds the app's real process rather than one belonging to `open`.
func executable(dir, run string) (string, error) {
	path := filepath.Join(dir, filepath.FromSlash(run))
	if !strings.HasSuffix(run, ".app") {
		return path, nil
	}
	data, err := os.ReadFile(filepath.Join(path, "Contents", "Info.plist"))
	if err != nil {
		return "", fmt.Errorf("reading the app bundle's Info.plist: %w", err)
	}
	var info struct {
		Executable string `plist:"CFBundleExecutable"`
	}
	if _, err := plist.Unmarshal(data, &info); err != nil {
		return "", fmt.Errorf("reading the app bundle's Info.plist: %w", err)
	}
	if info.Executable == "" {
		return "", fmt.Errorf("%s's Info.plist doesn't name an executable (CFBundleExecutable)", run)
	}
	return filepath.Join(path, "Contents", "MacOS", info.Executable), nil
}

// freePort asks the OS for an unused localhost port. Another program could
// take it before the app does; reserving ports properly is part of M3.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close() //nolint:errcheck // only used to pick a number
	return l.Addr().(*net.TCPAddr).Port, nil
}
