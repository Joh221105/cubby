package library

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"howett.net/plist"

	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/proc"
	"github.com/Joh221105/cubby/internal/staticserve"
	"github.com/Joh221105/cubby/internal/store"
)

// Launched describes an app after Launch.
type Launched struct {
	// URL is where a web app is served, to open in the browser. It is empty
	// for window apps.
	URL string `json:"url"`
	// AlreadyRunning is true when the app was running before Launch; apps
	// run one instance at a time.
	AlreadyRunning bool `json:"alreadyRunning"`
	// Open says how to show a web app: in a window of its own, in the
	// browser, or not at all. Empty for window apps.
	Open manifest.OpenMode `json:"open,omitempty"`
}

// runner is a running app: a process group or Cubby's static file server.
type runner interface {
	Stop() error
	Done() <-chan struct{}
	Err() error
}

// instance is one launch of an app.
type instance struct {
	runner
	url     string
	open    manifest.OpenMode
	logPath string
	cleanup func() // runs after the app exits, e.g. closing its log file

	// For the session row.
	sessionID      int64
	pid            int
	port           int
	processStarted time.Time
	stderr         *tailLines

	// Web servers start out starting, until they answer at readyURL.
	readyURL     string
	readyTimeout time.Duration

	// Guarded by Library.mu.
	starting bool // launched, not yet answering
	stopping bool // Stop was pressed
	failed   bool // never got ready
}

// endReason classifies how the launch ended, given its exit error. The
// caller holds Library.mu.
func (i *instance) endReason(exitErr error) store.EndReason {
	switch {
	case i.failed:
		return store.EndCrashed
	case i.stopping:
		return store.EndStopped
	case exitErr != nil:
		return store.EndCrashed
	default:
		return store.EndExited
	}
}

// ErrStopped means Stop was pressed before the app was ready.
var ErrStopped = errors.New("it was stopped before it was ready")

// Launch starts the app's current version and, for a web server, waits until
// it answers. If the app is already running, Launch returns its URL instead
// of starting a second copy.
func (lib *Library) Launch(ctx context.Context, id string) (Launched, error) {
	inst, launched, err := lib.start(ctx, id)
	if err != nil || launched.AlreadyRunning {
		return launched, err
	}
	lib.notify()
	if inst.readyURL == "" {
		return launched, nil
	}

	if err := waitReady(ctx, inst); err != nil {
		lib.mu.Lock()
		// Stopping an app that's still starting is what ended it.
		if inst.stopping {
			err = ErrStopped
		} else {
			inst.failed = true
		}
		lib.mu.Unlock()
		return Launched{}, errors.Join(fmt.Errorf("launching %s: %w", id, err), inst.Stop())
	}
	lib.mu.Lock()
	inst.starting = false
	lib.mu.Unlock()
	lib.notify()
	return launched, nil
}

// start starts the app and registers it as running.
func (lib *Library) start(ctx context.Context, id string) (*instance, Launched, error) {
	lib.mu.Lock()
	defer lib.mu.Unlock()
	if inst, ok := lib.running[id]; ok {
		return inst, Launched{URL: inst.url, Open: inst.open, AlreadyRunning: true}, nil
	}

	a, err := lib.store.App(ctx, id)
	if err != nil {
		return nil, Launched{}, err
	}
	switch a.Current.SetupStatus {
	case store.SetupReady:
	case store.SetupFailed:
		return nil, Launched{}, fmt.Errorf("%s's setup failed; retry it, or check its setup log in %s", a.Name, lib.layout.Logs(id))
	default:
		return nil, Launched{}, fmt.Errorf("%s is still being set up", a.Name)
	}

	dir := lib.versionDir(a.Current)
	m, _, err := manifest.Load(dir)
	if err != nil {
		return nil, Launched{}, err
	}
	if m == nil {
		return nil, Launched{}, fmt.Errorf("the installed copy of %s has an invalid cubby.toml; import it again", a.Name)
	}
	platform := manifest.CurrentPlatform()
	target, ok := m.LaunchFor(platform)
	if !ok {
		return nil, Launched{}, fmt.Errorf("%s doesn't run on %s", m.App.Name, platform.Label())
	}

	inst, err := lib.startTarget(ctx, dir, m, target)
	if err != nil {
		return nil, Launched{}, fmt.Errorf("launching %s: %w", m.App.Name, err)
	}
	if inst.url != "" {
		inst.open = target.Open
	}
	inst.sessionID, err = lib.store.StartSession(ctx, store.Session{
		AppID: id, VersionID: a.Current.ID, PID: inst.pid, Port: inst.port, StartedAt: time.Now(),
		ProcessStartedAt: inst.processStarted, LogPath: inst.logPath,
	})
	if err != nil {
		return nil, Launched{}, errors.Join(err, inst.Stop())
	}
	lib.running[id] = inst
	lib.watchers.Add(1)
	go lib.watch(id, inst)
	return inst, Launched{URL: inst.url, Open: inst.open}, nil
}

func (lib *Library) startTarget(ctx context.Context, dir string, m *manifest.Manifest, target manifest.Launch) (*instance, error) {
	switch target.Type {
	case manifest.LaunchStaticSite:
		root := filepath.Join(dir, filepath.FromSlash(target.Root))
		srv, err := staticserve.Start(root, preferredPort(m.App.ID))
		if err != nil {
			srv, err = staticserve.Start(root, 0) // the preferred port is taken
		}
		if err != nil {
			return nil, err
		}
		return &instance{runner: srv, url: srv.URL(), cleanup: func() {}, stderr: newTailLines(stderrTailLines)}, nil
	case manifest.LaunchWindow, manifest.LaunchWebServer:
		return lib.startProcess(ctx, dir, m, target)
	}
	return nil, fmt.Errorf("%s apps can't be launched yet", target.Type)
}

// startProcess runs the app's command in its own process group, with its
// toolchains and Cubby's variables in its environment and its output going
// to a new log file.
func (lib *Library) startProcess(ctx context.Context, dir string, m *manifest.Manifest, target manifest.Launch) (*instance, error) {
	port := target.Port
	if port == 0 {
		var err error
		if port, err = portFor(m.App.ID); err != nil {
			return nil, err
		}
	}
	tools, err := lib.toolchains(ctx, m, io.Discard) // installed during setup, so no downloads here
	if err != nil {
		return nil, err
	}
	env, values, err := lib.environment(m, dir, target, tools, port)
	if err != nil {
		return nil, err
	}
	cmd, err := adapterFor(m.Runtime.Kind).command(dir, target.Run, values)
	if err != nil {
		return nil, err
	}
	log, err := lib.newLog(m.App.ID, "launch")
	if err != nil {
		return nil, err
	}
	stderr := newTailLines(stderrTailLines)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = log
	cmd.Stderr = io.MultiWriter(log, stderr)
	group, err := proc.Start(cmd)
	if err != nil {
		return nil, errors.Join(err, log.Close())
	}

	inst := &instance{
		runner:         group,
		logPath:        log.Name(),
		cleanup:        func() { _ = log.Close() }, // the app has exited; nothing else writes to it
		pid:            group.Pid(),
		port:           port,
		processStarted: group.StartedAt(),
		stderr:         stderr,
	}
	if target.Type == manifest.LaunchWebServer {
		// localhost rather than 127.0.0.1: some servers only listen on ::1.
		inst.url = fmt.Sprintf("http://localhost:%d/", port)
		inst.readyURL = fmt.Sprintf("http://localhost:%d%s", port, target.Ready.HTTP)
		inst.readyTimeout = target.Ready.Timeout
		inst.starting = true
	}
	return inst, nil
}

// waitReady polls a web server until it answers at all (any HTTP status
// means it's up), it exits, or its ready timeout passes.
func waitReady(ctx context.Context, inst *instance) error {
	client := &http.Client{Timeout: 2 * time.Second}
	deadline := time.NewTimer(inst.readyTimeout)
	defer deadline.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, inst.readyURL, nil)
		if err != nil {
			return err
		}
		if resp, err := client.Do(req); err == nil {
			return resp.Body.Close()
		}
		select {
		case <-inst.Done():
			return fmt.Errorf("it exited before it was ready; its log is at %s", inst.logPath)
		case <-deadline.C:
			return fmt.Errorf("it didn't answer at %s within %s. If it ignores $CUBBY_PORT, pass the port with "+
				"[launch].env or set a fixed `port`. Its log is at %s", inst.readyURL, inst.readyTimeout, inst.logPath)
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// watch waits for an app to exit, however it exits, and updates the library.
func (lib *Library) watch(id string, inst *instance) {
	defer lib.watchers.Done()
	<-inst.Done()
	inst.cleanup()
	exitErr := inst.Err()
	lib.mu.Lock()
	reason := inst.endReason(exitErr)
	if lib.running[id] == inst {
		delete(lib.running, id)
	}
	lib.mu.Unlock()
	lib.recordEnd(inst, reason, exitErr)
	lib.notify()
}

// IsRunning reports whether the app is running, starting, or stopping.
func (lib *Library) IsRunning(id string) bool {
	lib.mu.Lock()
	defer lib.mu.Unlock()
	_, ok := lib.running[id]
	return ok
}

// RunningCount is how many apps are running, including any starting or
// stopping.
func (lib *Library) RunningCount() int {
	lib.mu.Lock()
	defer lib.mu.Unlock()
	return len(lib.running)
}

// Stop stops a running app and everything it started. Stopping an app that
// isn't running does nothing.
func (lib *Library) Stop(id string) error {
	lib.mu.Lock()
	inst, ok := lib.running[id]
	if ok {
		inst.stopping = true
	}
	lib.mu.Unlock()
	if !ok {
		return nil
	}
	lib.notify() // shows Stopping while the app gets its grace period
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

// Preferred ports fall in 41000-48999, below the range macOS and Windows hand
// out for outgoing connections (49152 and up).
const (
	preferredPortBase  = 41000
	preferredPortRange = 8000
)

// preferredPort is the port an app gets whenever it's free: derived from its
// ID, so it's the same on every launch. Browser storage (localStorage,
// IndexedDB) belongs to an origin, which includes the port, so a stable port
// is what lets a web app keep its saved state between launches.
func preferredPort(appID string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(appID)) // writing to a hash never fails
	return preferredPortBase + int(h.Sum32()%preferredPortRange)
}

// portFor returns the app's preferred port if it's free, or any free port.
func portFor(appID string) (int, error) {
	port := preferredPort(appID)
	if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
		return port, l.Close()
	}
	return freePort()
}

// freePort asks the OS for an unused localhost port. Another program could
// take it before the app does, in which case the app's readiness check fails
// with a message saying so.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close() //nolint:errcheck // only used to pick a number
	return l.Addr().(*net.TCPAddr).Port, nil
}
