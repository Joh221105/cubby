// Package proc runs a program in its own process group (a Job Object on
// Windows) so that stopping it ends the program and every process it started.
// Most apps are trees of processes (npm starts vite, which starts esbuild), so
// killing one PID isn't enough.
package proc

import (
	"errors"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// DefaultGrace is how long Stop waits for a program to exit on its own before
// killing its group.
const DefaultGrace = 5 * time.Second

// outputDelay is how long to keep reading a program's output after it exits.
// Children still writing get to finish, but one that left the group, such as
// a daemon, could hold the output open forever. It matches DefaultGrace so
// that during Stop a child gets its whole grace period to clean up, even if
// the program itself quits at once.
const outputDelay = DefaultGrace

// errNoGracefulStop means the platform has no polite way to ask this group to
// quit, so Stop kills it straight away.
var errNoGracefulStop = errors.New("no graceful stop available")

// Group is a running program and the processes it started.
type Group struct {
	cmd     *exec.Cmd
	started time.Time // the program's start time as the OS records it
	done    chan struct{}
	err     error // the program's exit error, set before done closes

	// Grace is how long Stop waits after asking the program to quit.
	Grace time.Duration

	mu  sync.Mutex // guards sys, which wait and Stop both use
	sys sysGroup
}

// Start starts cmd, which must not have been started, in a new group.
func Start(cmd *exec.Cmd) (*Group, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	prepare(cmd.SysProcAttr)
	cmd.WaitDelay = outputDelay
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	g := &Group{cmd: cmd, done: make(chan struct{}), Grace: DefaultGrace}
	if err := g.sys.attach(cmd.Process); err != nil {
		_ = cmd.Process.Kill() // already failing; Wait reaps it either way
		_ = cmd.Wait()         // the attach error is the one to report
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

// Done is closed once the program and its group have exited and its output
// has been read. Output from a process that left the group is read only until
// outputDelay after the program exits.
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
// the group.
func (g *Group) Stop() error {
	g.mu.Lock()
	err := g.sys.terminate(g.Pid())
	g.mu.Unlock()

	if err == nil {
		timer := time.NewTimer(g.Grace)
		defer timer.Stop()
		select {
		case <-g.done:
			return nil
		case <-timer.C:
		}
	} else if !errors.Is(err, errNoGracefulStop) {
		return err
	}

	g.mu.Lock()
	err = g.sys.kill(g.Pid())
	g.mu.Unlock()
	if err != nil {
		// Killing can also fail because the group is already exiting.
		select {
		case <-g.done:
			return nil
		case <-time.After(outputDelay + time.Second):
			return err
		}
	}
	<-g.done
	return nil
}

func (g *Group) wait() {
	err := g.cmd.Wait()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil // the program itself exited cleanly
	}

	// The program has exited; end anything it left behind so nothing it
	// started outlives it.
	g.mu.Lock()
	_ = g.sys.kill(g.Pid()) // best effort; the group is usually already empty
	g.sys.release()
	g.mu.Unlock()

	g.err = err
	close(g.done)
}
