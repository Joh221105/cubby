// Package layout knows where Cubby keeps its files on disk.
package layout

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// HomeEnv overrides the data folder, for tests and portable installs.
const HomeEnv = "CUBBY_HOME"

// DatabaseFile is the library database's name inside the data folder.
const DatabaseFile = "cubby.db"

// Root returns Cubby's per-user data folder:
//
//	macOS:   ~/Library/Application Support/Cubby
//	Windows: %LOCALAPPDATA%\Cubby
//
// Windows uses Local rather than Roaming AppData because toolchains and app
// environments are large and machine-specific.
func Root() (string, error) {
	if dir := os.Getenv(HomeEnv); dir != "" {
		return dir, nil
	}
	var base string
	var err error
	if runtime.GOOS == "windows" {
		base, err = os.UserCacheDir() // %LOCALAPPDATA%
	} else {
		base, err = os.UserConfigDir() // ~/Library/Application Support on macOS
	}
	if err != nil {
		return "", fmt.Errorf("finding the Cubby data folder: %w", err)
	}
	return filepath.Join(base, "Cubby"), nil
}

// DatabasePath returns the path of the library database under root.
func DatabasePath(root string) string {
	return filepath.Join(root, DatabaseFile)
}
