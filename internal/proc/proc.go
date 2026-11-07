// Package proc runs a program in its own process group (a Job Object on
// Windows) so that stopping it ends the program and every process it started.
// Most apps are trees of processes (npm starts vite, which starts esbuild), so
// killing one PID isn't enough.
package proc

import (
	"os/exec"
	"sync"
	"syscall"
)

// Group is a running program and the processes it started.
type Group struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error // the program's exit error, set before done closes

	mu  sync.Mutex // guards sys, which wait and Stop both use
	sys sysGroup
}

// Start starts cmd, which must not have been started, in a new group.
func Start(cmd *exec.Cmd) (*Group, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	prepare(cmd.SysProcAttr)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	g := &Group{cmd: cmd, done: make(chan struct{})}
	if err := g.sys.attach(cmd.Process); err != nil {
		_ = cmd.Process.Kill() // already failing; Wait reaps it either way
		_ = cmd.Wait()         // the attach error is the one to report
		return nil, err
	}
	go g.wait()
	return g, nil
}

// Pid is the program's process ID.
func (g *Group) Pid() int {
	return g.cmd.Process.Pid
}

// Done is closed once the program and its group have exited.
func (g *Group) Done() <-chan struct{} {
	return g.done
}

// Err is the program's exit error once Done is closed: nil for a clean exit,
// an *exec.ExitError otherwise (including after Stop).
func (g *Group) Err() error {
	<-g.done
	return g.err
}

// Stop kills every process in the group and waits for the program to exit.
func (g *Group) Stop() error {
	g.mu.Lock()
	err := g.sys.kill(g.Pid())
	g.mu.Unlock()
	if err != nil {
		return err
	}
	<-g.done
	return nil
}

func (g *Group) wait() {
	err := g.cmd.Wait()

	// The program has exited; end anything it left behind so nothing it
	// started outlives it.
	g.mu.Lock()
	_ = g.sys.kill(g.Pid()) // best effort; the group is usually already empty
	g.sys.release()
	g.mu.Unlock()

	g.err = err
	close(g.done)
}
