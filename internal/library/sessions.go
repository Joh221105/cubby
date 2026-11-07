package library

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/Joh221105/cubby/internal/proc"
	"github.com/Joh221105/cubby/internal/store"
)

// Exit describes how an app's last launch ended.
type Exit struct {
	Reason store.EndReason `json:"reason"`
	// ExitCode is the process's exit code, if it exited normally.
	ExitCode *int `json:"exitCode,omitempty"`
	// EndedAt is Unix milliseconds.
	EndedAt int64 `json:"endedAt"`
	// StderrTail is the last lines the app wrote to stderr.
	StderrTail string `json:"stderrTail"`
}

// recordEnd writes how a launch ended. It uses a fresh context because it
// also runs while Cubby is closing; Close waits for it before closing the
// store.
func (lib *Library) recordEnd(inst *instance, reason store.EndReason, exitErr error) {
	var code *int
	var exitError *exec.ExitError
	switch {
	case exitErr == nil:
		zero := 0
		code = &zero
	case errors.As(exitErr, &exitError) && exitError.ExitCode() >= 0:
		c := exitError.ExitCode()
		code = &c
	}
	tail := ""
	if reason == store.EndCrashed {
		tail = inst.stderr.String()
	}
	_ = lib.store.EndSession(context.Background(), inst.sessionID, time.Now(), code, reason, tail) // a lost row shows as "lost" on the next start
}

// reconcile closes the sessions an earlier Cubby left open by quitting
// without stopping its apps, such as after a crash. Any of those apps still
// running are stopped: Cubby no longer controls them, and they'd hold their
// ports.
func (lib *Library) reconcile(ctx context.Context) error {
	open, err := lib.store.OpenSessions(ctx)
	if err != nil {
		return err
	}
	for _, sess := range open {
		// Without an end time, a lost launch counts as no play time, unless
		// it was still running until now.
		ended := sess.StartedAt
		if sess.PID != 0 && !sess.ProcessStartedAt.IsZero() {
			if killed, _ := proc.KillLeftover(sess.PID, sess.ProcessStartedAt); killed { // can't do more than try
				ended = time.Now()
			}
		}
		if err := lib.store.EndSession(ctx, sess.ID, ended, nil, store.EndLost, ""); err != nil {
			return err
		}
	}
	return nil
}

// tailLines keeps the last lines written to it, for showing why an app
// crashed without keeping all its output in memory.
type tailLines struct {
	mu      sync.Mutex
	max     int
	lines   []string
	partial bytes.Buffer
}

const (
	stderrTailLines = 50
	maxLineLength   = 1000 // longer lines are cut, so one huge line can't use unbounded memory
)

func newTailLines(lines int) *tailLines {
	return &tailLines{max: lines}
}

func (t *tailLines) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, b := range p {
		if b == '\n' {
			t.push(t.partial.String())
			t.partial.Reset()
			continue
		}
		if t.partial.Len() < maxLineLength {
			t.partial.WriteByte(b)
		}
	}
	return len(p), nil
}

func (t *tailLines) push(line string) {
	t.lines = append(t.lines, strings.TrimRight(line, "\r"))
	if len(t.lines) > t.max {
		t.lines = t.lines[len(t.lines)-t.max:]
	}
}

// String returns the kept lines, including an unfinished last line.
func (t *tailLines) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := t.lines
	if t.partial.Len() > 0 {
		lines = append(append([]string{}, lines...), t.partial.String())
		if len(lines) > t.max {
			lines = lines[len(lines)-t.max:]
		}
	}
	return strings.Join(lines, "\n")
}
