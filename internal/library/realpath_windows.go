package library

import (
	"os"

	"golang.org/x/sys/windows"
)

// realPath is path without any links in it. Windows is asked rather than
// filepath.EvalSymlinks, which doesn't follow junctions: they're what people
// make to move a folder to another disk, since links need extra privileges.
func realPath(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close() //nolint:errcheck // nothing is written through it
	for size := uint32(windows.MAX_PATH); ; {
		buf := make([]uint16, size)
		n, err := windows.GetFinalPathNameByHandle(windows.Handle(f.Fd()), &buf[0], size, 0)
		if err != nil {
			return "", &os.PathError{Op: "GetFinalPathNameByHandle", Path: path, Err: err}
		}
		if n < size {
			return windows.UTF16ToString(buf[:n]), nil
		}
		size = n + 1 // n is how much it needs
	}
}
