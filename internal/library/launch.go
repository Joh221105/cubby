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
	"strconv"
	"strings"
	"sync"
	"time"

	"howett.net/plist"

	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/proc"
	"github.com/Joh221105/cubby/internal/staticserve"
	"github.com/Joh221105/cubby/internal/store"
	"github.com/Joh221105/cubby/internal/toolchain"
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

// instance is one launch of an app. It's registered as running before it's
// prepared, so that preparing it (which can wait on a toolchain) doesn't need
// Library.mu. Other goroutines may read its fields once prepared closes, or
// as noted.
type instance struct {
	runner   // nil if preparing it failed
	prepared chan struct{}
	watched  sync.Once     // its place in Library.watchers is given up
	cancel   func()        // abandons preparing it
	gone     chan struct{} // closed once it's no longer registered
	url      string
	open     manifest.OpenMode
	logPath  string
	cleanup  func() // runs after the app exits, e.g. closing its log file

	// For the session row.
	versionID      int64
	sessionID      int64
	pid            int
	processStarted time.Time
	stderr         *tailLines

	// Web servers start out starting, until they answer at readyURL.
	readyURL     string
	readyTimeout time.Duration

	// Set with Library.mu held while being prepared; see claimPort.
	name string // the app's, for saying which app has a port
	port int

	// Guarded by Library.mu.
	starting bool // being prepared, or not yet answering
	stopping bool // Stop was pressed
	failed   bool // never got ready
}

// newInstance is an instance about to be prepared. cancel abandons that.
func newInstance(cancel func()) *instance {
	return &instance{prepared: make(chan struct{}), gone: make(chan struct{}), cancel: cancel, starting: true}
}

// ending reports whether the app, which has been prepared, has exited or is
// being ended. The caller holds Library.mu.
func (i *instance) ending() bool {
	select {
	case <-i.Done():
		return true
	default:
		return i.stopping || i.failed
	}
}

// Stop stops the app, waiting for it to be prepared or to give up first.
func (i *instance) Stop() error {
	i.cancel()
	<-i.prepared
	if i.runner == nil {
		return nil // it never started
	}
	return i.runner.Stop()
}

// alive reports whether the app is still running after Stop.
func (i *instance) alive() bool {
	if i.runner == nil {
		return false // it never started
	}
	select {
	case <-i.Done():
		return false
	default:
		return true
	}
}

// endReason classifies how the launch ended, given its exit error. The
// caller holds Library.mu.
func (i *instance) endReason(exitErr error) store.EndReason {
	switch {
	case i.failed:
		return store.EndCrashed
	case i.stopping:
		return store.EndStopped
	case i.starting: // a web app that never answered
		return store.EndCrashed
	case exitErr != nil:
		return store.EndCrashed
	default:
		return store.EndExited
	}
}

// ErrStopped means Stop was pressed before the app was ready.
var ErrStopped = errors.New("it was stopped before it was ready")

// ErrStillEnding means the app was asked to end, or has failed to start, but
// is still there.
var ErrStillEnding = errors.New("the last launch is still ending; if it doesn't end, stop it again, or quit it yourself")

// endingWait is how long a launch waits for the one before it to end: longer
// than stopping an app takes, including its grace period.
var endingWait = proc.DefaultGrace + proc.DefaultKillWait + 5*time.Second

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
		switch {
		case inst.stopping: // Stop is what ended it
			err = ErrStopped
		case ctx.Err() != nil && errors.Is(err, ctx.Err()): // the caller gave up on it
			inst.stopping = true
		default:
			inst.failed = true
		}
		lib.mu.Unlock()
		return Launched{}, errors.Join(fmt.Errorf("launching %s: %w", id, err), lib.gaveUpIf(inst, inst.Stop()))
	}
	lib.mu.Lock()
	inst.starting = false
	lib.mu.Unlock()
	lib.notify()
	return launched, nil
}

// start starts the app and registers it as running. Library.mu is held only
// to look at and change what's registered, never while preparing the app.
func (lib *Library) start(ctx context.Context, id string) (*instance, Launched, error) {
	prepareCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	inst := newInstance(cancel)
	other, err := lib.claim(ctx, id, inst)
	if err != nil {
		return nil, Launched{}, err
	}
	if other != nil {
		return other, Launched{URL: other.url, Open: other.open, AlreadyRunning: true}, nil
	}
	lib.notify() // shows Starting while the app is prepared

	err = lib.prepareLaunch(prepareCtx, id, inst)
	if err == nil {
		err = lib.startSession(ctx, id, inst)
	}

	lib.mu.Lock()
	// An app that started but couldn't be recorded, and then couldn't be
	// stopped either, is kept and watched: it's running, so it shows as
	// running, rather than going on unseen until the next start finds it.
	// Only once stopping it was tried and gave up: an app that's merely not
	// stopped yet, such as one whose Stop is waiting for this, isn't kept.
	stillRunning := errors.Is(err, proc.ErrStillRunning) && inst.alive()
	if err == nil || stillRunning {
		inst.starting = err == nil && inst.readyURL != ""
		if stillRunning {
			inst.stopping = false
		}
		lib.watchers.Add(1) // before anyone waiting for prepared can stop it
	} else {
		if inst.stopping {
			err = fmt.Errorf("launching %s: %w", id, ErrStopped)
		}
		lib.unregister(id, inst)
	}
	close(inst.prepared)
	lib.mu.Unlock()
	if stillRunning {
		go lib.watch(id, inst)
	}
	if err != nil {
		lib.notify()
		return nil, Launched{}, err
	}
	go lib.watch(id, inst)
	return inst, Launched{URL: inst.url, Open: inst.open}, nil
}

// claim registers inst as the app's running instance. If the app is already
// running, claim returns that instance instead, waiting while it's being
// prepared. If that fails, or the instance is ending, inst takes its place
// once it's gone, or claim gives up with ErrStillEnding if that takes too long,
// as it does if it couldn't be stopped.
func (lib *Library) claim(ctx context.Context, id string, inst *instance) (*instance, error) {
	for {
		lib.mu.Lock()
		if lib.bg.Err() != nil {
			lib.mu.Unlock()
			return nil, fmt.Errorf("launching %s: Cubby is closing", id)
		}
		other, ok := lib.running[id]
		if !ok {
			lib.running[id] = inst
			lib.mu.Unlock()
			return nil, nil
		}
		wait := other.prepared
		var giveUp <-chan time.Time // never, while it's being prepared
		select {
		case <-other.prepared:
			if !other.ending() {
				lib.mu.Unlock()
				return other, nil
			}
			wait, giveUp = other.gone, time.After(endingWait)
		default:
		}
		lib.mu.Unlock()

		select {
		case <-wait:
		case <-giveUp:
			return nil, fmt.Errorf("launching %s: %w", id, ErrStillEnding)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// unregister removes inst from the running apps. The caller holds mu.
func (lib *Library) unregister(id string, inst *instance) {
	if lib.running[id] == inst {
		delete(lib.running, id)
	}
	close(inst.gone)
}

// prepareLaunch starts the app's current version as inst.
func (lib *Library) prepareLaunch(ctx context.Context, id string, inst *instance) error {
	a, err := lib.store.App(ctx, id)
	if err != nil {
		return err
	}
	switch a.Current.SetupStatus {
	case store.SetupReady:
	case store.SetupFailed:
		return fmt.Errorf("%s's setup failed; retry it, or check its setup log in %s", a.Name, lib.layout.Logs(id))
	default:
		return fmt.Errorf("%s is still being set up", a.Name)
	}

	dir := lib.versionDir(a.Current)
	m, _, err := manifest.Load(dir)
	if err != nil {
		return err
	}
	if m == nil {
		return fmt.Errorf("the installed copy of %s has an invalid cubby.toml; import it again", a.Name)
	}
	platform := manifest.CurrentPlatform()
	target, ok := m.LaunchFor(platform)
	if !ok {
		return fmt.Errorf("%s doesn't run on %s", m.App.Name, platform.Label())
	}

	inst.versionID = a.Current.ID
	if err := lib.startTarget(ctx, inst, dir, m, target); err != nil {
		return fmt.Errorf("launching %s: %w", m.App.Name, err)
	}
	if inst.url != "" {
		inst.open = target.Open
	}
	return nil
}

// startSession records the launch of inst, which has started. If it can't be
// recorded, inst is stopped. The caller giving up on the launch doesn't
// matter by now: abandoning the insert partway could leave a session that
// never ends.
func (lib *Library) startSession(ctx context.Context, id string, inst *instance) error {
	var err error
	inst.sessionID, err = lib.store.StartSession(context.WithoutCancel(ctx), store.Session{
		AppID: id, VersionID: inst.versionID, PID: inst.pid, Port: inst.port, StartedAt: time.Now(),
		ProcessStartedAt: inst.processStarted, LogPath: inst.logPath,
	})
	if err != nil {
		stopErr := inst.runner.Stop()
		err = errors.Join(err, stopErr)
		if !errors.Is(stopErr, proc.ErrStillRunning) {
			inst.cleanup()
			inst.runner = nil
		} // else start keeps watching it, since it's still running
	}
	return err
}

func (lib *Library) startTarget(ctx context.Context, inst *instance, dir string, m *manifest.Manifest, target manifest.Launch) error {
	switch target.Type {
	case manifest.LaunchStaticSite:
		root := filepath.Join(dir, filepath.FromSlash(target.Root))
		srv, err := staticserve.Start(root, preferredPort(m.App.ID))
		if err != nil {
			srv, err = staticserve.Start(root, 0) // the preferred port is taken
		}
		if err != nil {
			return err
		}
		inst.runner, inst.url = srv, srv.URL()
		inst.cleanup = func() {}
		inst.stderr = newTailLines(stderrTailLines)
		return nil
	case manifest.LaunchWindow, manifest.LaunchWebServer:
		return lib.startProcess(ctx, inst, dir, m, target)
	}
	return fmt.Errorf("%s apps can't be launched yet", target.Type)
}

// startProcess runs the app's command in its own process group, with its
// toolchains and Cubby's variables in its environment and its output going
// to a new log file.
func (lib *Library) startProcess(ctx context.Context, inst *instance, dir string, m *manifest.Manifest, target manifest.Launch) error {
	tools, err := lib.launchToolchains(ctx, m)
	if err != nil {
		return err
	}
	if err := lib.claimPort(inst, m.App.ID, m.App.Name, target.Port); err != nil {
		return err
	}
	env, values, err := lib.environment(m, dir, target, tools, inst.port)
	if err != nil {
		return err
	}
	cmd, err := adapterFor(m.Runtime.Kind).command(dir, target.Run, values)
	if err != nil {
		return err
	}
	log, err := lib.newLog(m.App.ID, "launch")
	if err != nil {
		return err
	}
	stderr := newTailLines(stderrTailLines)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout = log
	cmd.Stderr = io.MultiWriter(log, stderr)
	if err := ctx.Err(); err != nil { // stopped while being prepared
		return errors.Join(err, log.Close())
	}
	group, err := proc.Start(cmd)
	if err != nil {
		return errors.Join(err, log.Close())
	}

	inst.runner = group
	inst.logPath = log.Name()
	inst.cleanup = func() { _ = log.Close() } // the app has exited; nothing else writes to it
	inst.pid = group.Pid()
	inst.processStarted = group.StartedAt()
	inst.stderr = stderr
	if target.Type == manifest.LaunchWebServer {
		// localhost rather than 127.0.0.1: some servers only listen on ::1.
		inst.url = fmt.Sprintf("http://localhost:%d/", inst.port)
		inst.readyURL = fmt.Sprintf("http://localhost:%d%s", inst.port, target.Ready.HTTP)
		inst.readyTimeout = target.Ready.Timeout
	}
	return nil
}

// launchToolchains finds the app's toolchains, which setup installed, so
// nothing is normally downloaded. Another app's download can hold up looking,
// so it gives up when ctx is done.
func (lib *Library) launchToolchains(ctx context.Context, m *manifest.Manifest) ([]toolchain.Toolchain, error) {
	type result struct {
		tools []toolchain.Toolchain
		err   error
	}
	found := make(chan result, 1)
	go func() {
		tools, err := lib.toolchains(ctx, m, io.Discard)
		found <- result{tools, err}
	}()
	select {
	case r := <-found:
		return r.tools, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// waitReady polls a web server until it answers at all (any HTTP status
// means it's up), it exits, or its ready timeout passes. An answer once it has
// exited is another program's. While it's running, though, waitReady can't
// tell: a program that takes the port after claimPort found it free passes for
// an app that doesn't notice. Which process is listening wouldn't tell either,
// since an app's server can rightly run outside its group, such as in Docker.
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
		answered := false
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close() // only whether it answers matters
			answered = true
		}
		select {
		case <-inst.Done():
			return fmt.Errorf("it exited before it was ready; its log is at %s", inst.logPath)
		default:
		}
		if answered {
			return nil
		}
		select {
		case <-inst.Done(): // reported above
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
	defer lib.unwatch(inst)
	<-inst.Done()
	inst.cleanup()
	exitErr := inst.Err()
	lib.mu.Lock()
	reason := inst.endReason(exitErr)
	lib.unregister(id, inst)
	lib.mu.Unlock()
	lib.recordEnd(inst, reason, exitErr)
	lib.notify()
}

// unwatch gives up inst's place in watchers, once.
func (lib *Library) unwatch(inst *instance) {
	inst.watched.Do(lib.watchers.Done)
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
	return lib.gaveUpIf(inst, inst.Stop())
}

// gaveUpIf takes back Stopping and Starting from an app that stopErr says
// couldn't be stopped: it's still running, so it shows as running, and Stop
// can be tried again. It returns stopErr.
func (lib *Library) gaveUpIf(inst *instance, stopErr error) error {
	if !errors.Is(stopErr, proc.ErrStillRunning) || !inst.alive() {
		return stopErr
	}
	lib.mu.Lock()
	inst.stopping, inst.starting, inst.failed = false, false, false
	lib.mu.Unlock()
	lib.notify()
	return stopErr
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
// out for outgoing connections (49152 and up). They change only in tests, which
// several processes can run at once.
var (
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
	return preferredPortBase + int(h.Sum32()%uint32(preferredPortRange))
}

// claimPort picks the port inst's app gets and records it on inst, so that
// another app being launched doesn't get it too. That's fixed if it isn't 0,
// then the app's preferred port, then any free one. A port something already
// answers on is never used: the answer would pass for the app's own.
func (lib *Library) claimPort(inst *instance, appID, name string, fixed int) error {
	if fixed != 0 {
		if holder := lib.reservePort(inst, name, fixed); holder != nil {
			return fmt.Errorf("port %d is already in use by %s; stop it first", fixed, holder.name)
		}
		if portAnswers(fixed) {
			return fmt.Errorf("port %d is already in use by another program. "+
				"Quit that program, or change `port` in the app's cubby.toml, then try again", fixed)
		}
		return nil
	}

	if port := preferredPort(appID); portFree(port) && lib.reservePort(inst, name, port) == nil {
		return nil
	}
	for range 10 {
		port, err := freePort()
		if err != nil {
			return err
		}
		if !portAnswers(port) && lib.reservePort(inst, name, port) == nil {
			return nil
		}
	}
	return errors.New("couldn't find a free port")
}

// reservePort records port on inst, unless another running app has it, in
// which case reservePort returns that app's instance.
func (lib *Library) reservePort(inst *instance, name string, port int) *instance {
	lib.mu.Lock()
	defer lib.mu.Unlock()
	for _, other := range lib.running {
		if other != inst && other.port == port {
			return other
		}
	}
	inst.name, inst.port = name, port
	return nil
}

// portFree reports whether an app could listen on port and be the only one
// answering.
func portFree(port int) bool {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	return err == nil && l.Close() == nil && !portAnswers(port)
}

// portAnswers reports whether something accepts connections on port at either
// of localhost's addresses. Being able to listen isn't enough to tell: on
// macOS, a program listening on every address doesn't stop another from
// listening on 127.0.0.1.
func portAnswers(port int) bool {
	for _, host := range []string{"127.0.0.1", "::1"} {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 250*time.Millisecond)
		if err == nil {
			_ = conn.Close() // nothing was sent
			return true
		}
	}
	return false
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
