//go:build !darwin && !windows

package proc

import (
	"errors"
	"time"
)

// Cubby supports macOS and Windows; these keep the package building
// elsewhere, such as in a Linux editor or container.

// StartTime is not supported on this OS.
func StartTime(int) (time.Time, error) {
	return time.Time{}, errors.ErrUnsupported
}

// KillLeftover is not supported on this OS.
func KillLeftover(int, time.Time) (bool, error) {
	return false, errors.ErrUnsupported
}
