package proc

import (
	"io"
	"os"
	"os/exec"
	"reflect"
	"sync"
)

// output copies a program's output to its writers through pipes. exec.Cmd
// would do the same, but its Wait doesn't return until every process holding
// a pipe is gone, with no way to tell ones still in the group from ones that
// left it.
type output struct {
	ours, theirs []*os.File // the reading and writing ends
	copied       chan struct{}
}

// pipeOutput points cmd's stdout and stderr at pipes, where they aren't files
// the program can write to itself. Afterwards, call started and then close.
func pipeOutput(cmd *exec.Cmd) (*output, error) {
	out := &output{copied: make(chan struct{})}
	var writers sync.WaitGroup
	pipe := func(w io.Writer) (io.Writer, error) {
		if _, isFile := w.(*os.File); w == nil || isFile {
			return w, nil
		}
		ours, theirs, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		out.ours, out.theirs = append(out.ours, ours), append(out.theirs, theirs)
		writers.Go(func() { _, _ = io.Copy(w, ours) }) // lost output isn't worth failing over
		return theirs, nil
	}

	shared := sameWriter(cmd.Stdout, cmd.Stderr)
	var err error
	if cmd.Stdout, err = pipe(cmd.Stdout); err == nil {
		if shared {
			cmd.Stderr = cmd.Stdout
		} else {
			cmd.Stderr, err = pipe(cmd.Stderr)
		}
	}
	go func() {
		writers.Wait()
		close(out.copied)
	}()
	if err != nil {
		out.started()
		out.close()
		return nil, err
	}
	return out, nil
}

func sameWriter(a, b io.Writer) bool {
	return a != nil && b != nil && reflect.TypeOf(a).Comparable() && reflect.TypeOf(b).Comparable() && a == b
}

// started closes Cubby's copies of the writing ends, once the program has its
// own, so that copying ends when the last process using them is gone.
func (o *output) started() {
	for _, f := range o.theirs {
		_ = f.Close() // nothing was written to it
	}
}

// close stops copying, even if a process still holds the pipes, and waits
// until nothing more is written to the program's writers.
func (o *output) close() {
	for _, f := range o.ours {
		_ = f.Close() // only read from
	}
	<-o.copied
}
