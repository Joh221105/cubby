// Package lock is an exclusive lock between processes, held on a file. The
// OS releases it when the process ends, however it ends, so a crash never
// leaves it behind.
package lock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ErrHeld means another process, or another Lock in this one, holds the lock.
var ErrHeld = errors.New("the lock is held by another process")

// retryEvery is how often AcquireWithin tries again.
const retryEvery = 50 * time.Millisecond

// Lock is a held lock.
type Lock struct {
	file *os.File
}

// Acquire takes the lock on the file at path, creating the file and its
// folder if needed, or returns ErrHeld at once. On a disk that doesn't have
// locks, as some network disks don't, the error is errors.ErrUnsupported. The
// file holds no data and is
// never deleted: if it were, two processes could each lock a different file
// with the same name.
func Acquire(path string) (*Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	// Go opens files so that programs Cubby starts don't inherit them, so an
	// app that outlives Cubby doesn't keep the lock.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := tryLock(f); err != nil {
		if !errors.Is(err, ErrHeld) {
			err = fmt.Errorf("locking %s: %w", path, err)
		}
		return nil, errors.Join(err, f.Close())
	}
	return &Lock{file: f}, nil
}

// AcquireWithin is Acquire, but keeps trying for up to wait while the lock is
// held.
func AcquireWithin(ctx context.Context, path string, wait time.Duration) (*Lock, error) {
	deadline := time.Now().Add(wait)
	for {
		l, err := Acquire(path)
		if !errors.Is(err, ErrHeld) || !time.Now().Before(deadline) {
			return l, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(min(retryEvery, time.Until(deadline))):
		}
	}
}

// Release gives up the lock. Releasing it again does nothing.
func (l *Lock) Release() error {
	if l.file == nil {
		return nil
	}
	f := l.file
	l.file = nil
	return errors.Join(unlock(f), f.Close())
}
