// Package proc runs a program in its own process group (a Job Object on
// Windows) so that stopping it ends the program and every process it started.
// Most apps are trees of processes (npm starts vite, which starts esbuild), so
// killing one PID isn't enough.
package proc

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// DefaultGrace is how long Stop waits for a program to exit on its own before
// killing its group.
const DefaultGrace = 5 * time.Second

// DefaultKillWait is how long Stop waits for a group it has killed to be gone.
// That takes a moment, or forever if the OS won't end one of its processes.
const DefaultKillWait = 5 * time.Second

// ErrStillRunning means a program is still there after being killed.
var ErrStillRunning = errors.New("it's still running, though it was told to end; quit it yourself, or restart your computer")

// outputDelay is how long to keep reading a program's output once its group
// is empty. A process that left the group, such as a daemon, could hold the
// output open forever.
const outputDelay = time.Second

// emptyCheck is how often to check whether the group is empty, once the
// program has exited and something still holds its output.
const emptyCheck = 100 * time.Millisecond

// errNoGracefulStop means the platform has no polite way to ask this group to
// quit, so Stop kills it straight away.
var errNoGracefulStop = errors.New("no graceful stop available")

// Group is a running program and the processes it started.
type Group struct {
	cmd     *exec.Cmd
	out     *output
	started time.Time     // the program's start time as the OS records it
	killed  chan struct{} // closed once Stop has killed the group
	done    chan struct{}
	err     error // the program's exit error, set before done closes

	// Grace is how long Stop waits after asking the program to quit, and
	// KillWait after killing it.
	Grace, KillWait time.Duration

	mu      sync.Mutex // guards sys, which wait and Stop both use
	sys     system
	killing sync.Once // closes killed
}

// system is what Group needs of the OS: a sysGroup, except in tests. pid is
// the program's.
type system interface {
	attach(p *os.Process) error
	terminate(pid int) error
	kill(pid int) error
	release()
	empty(pid int) bool
	pids(pid int) ([]int, error)
}

// Start starts cmd, which must not have been started, in a new group.
func Start(cmd *exec.Cmd) (*Group, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	prepare(cmd.SysProcAttr)
	out, err := pipeOutput(cmd)
	if err != nil {
		return nil, err
	}
	err = cmd.Start()
	out.started()
	if err != nil {
		out.close()
		return nil, err
	}
	g := &Group{cmd: cmd, out: out, killed: make(chan struct{}), done: make(chan struct{}),
		Grace: DefaultGrace, KillWait: DefaultKillWait, sys: &sysGroup{}}
	if err := g.sys.attach(cmd.Process); err != nil {
		_ = cmd.Process.Kill() // already failing; Wait reaps it either way
		_ = cmd.Wait()         // the attach error is the one to report
		out.close()
		return nil, err
	}
	g.started, _ = StartTime(cmd.Process.Pid) // zero if unknown; only used to recognize leftovers
	go g.wait()
	return g, nil
}

// sameStart reports whether two process start times are the same. Times are
// compared to the microsecond, the precision Cubby stores them at; Windows
// reports them more finely.
func sameStart(a, b time.Time) bool {
	return a.UnixMicro() == b.UnixMicro()
}

// Pid is the program's process ID.
func (g *Group) Pid() int {
	return g.cmd.Process.Pid
}

// StartedAt is when the OS started the program, as StartTime reports it.
// It is zero if the OS couldn't say.
func (g *Group) StartedAt() time.Time {
	return g.started
}

// Pids lists the processes currently in the group.
func (g *Group) Pids() ([]int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.sys.pids(g.Pid())
}

// Done is closed once the program and its group have exited. A process the
// program left in its group counts as running while it holds the program's
// output; see wait.
func (g *Group) Done() <-chan struct{} {
	return g.done
}

// Err is the program's exit error once Done is closed: nil for a clean exit,
// an *exec.ExitError otherwise (including after Stop).
func (g *Group) Err() error {
	<-g.done
	return g.err
}

// Stop asks the program to quit (SIGTERM on macOS; closing its windows on
// Windows), waits up to Grace for it to exit, and then kills every process in
// the group. If it still hasn't exited KillWait later, Stop gives up with
// ErrStillRunning.
func (g *Group) Stop() error {
	g.mu.Lock()
	askErr := g.sys.terminate(g.Pid())
	g.mu.Unlock()
	if askErr == nil && g.endsWithin(g.Grace) {
		return nil
	}

	g.mu.Lock()
	killErr := g.sys.kill(g.Pid()) // which can fail just because the group is exiting
	g.mu.Unlock()
	g.killing.Do(func() { close(g.killed) })
	if g.endsWithin(g.KillWait) {
		return nil
	}
	if errors.Is(askErr, errNoGracefulStop) {
		askErr = nil
	}
	return errors.Join(ErrStillRunning, askErr, killErr)
}

func (g *Group) endsWithin(wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-g.done:
		return true
	case <-timer.C:
		return false
	}
}

// wait waits for the program to exit, and then ends anything it left in its
// group, so that nothing it started outlives it. The exception is what still
// holds the program's output: a launcher can start the real app and exit, so
// that runs until it exits too or is stopped.
func (g *Group) wait() {
	err := g.cmd.Wait()
	g.waitForOutput()
	g.out.close()

	g.mu.Lock()
	_ = g.sys.kill(g.Pid()) // best effort; the group is usually already empty
	g.sys.release()
	g.mu.Unlock()

	g.err = err
	close(g.done)
}

// waitForOutput waits until nothing in the group can write any more output,
// and what it wrote has been read.
func (g *Group) waitForOutput() {
	tick := time.NewTicker(emptyCheck)
	defer tick.Stop()
	for killed := false; !killed && !g.releaseIfEmpty(); {
		select {
		case <-g.out.copied:
			return
		case <-g.killed:
			killed = true
		case <-tick.C:
		}
	}
	select {
	case <-g.out.copied:
	case <-time.After(outputDelay):
	}
}

// releaseIfEmpty reports whether the group is empty, and if so makes sure its
// ID, which the OS can now reuse, is never signaled again.
func (g *Group) releaseIfEmpty() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.sys.empty(g.Pid()) {
		return false
	}
	g.sys.release()
	return true
}
