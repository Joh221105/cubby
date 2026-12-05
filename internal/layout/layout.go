// Package layout knows where Cubby keeps its files on disk:
//
//	Cubby/
//	  cubby.db                 library database
//	  cubby.lock               held by the process that owns the library
//	  signin.lock              held while the GitHub sign-in is changed
//	  apps/<app id>/<version>/ immutable installed versions
//	  data/<app id>/           each app's CUBBY_DATA_DIR, kept across updates
//	  logs/<app id>/           one log file per setup and launch
//	  toolchains/              Node, Python, and uv, shared by all apps
//	  staging/                 GitHub downloads waiting for review
package layout

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// HomeEnv overrides the data folder, for tests and portable installs.
const HomeEnv = "CUBBY_HOME"

// Layout is Cubby's data folder.
type Layout struct {
	Root string
}

// Default returns the per-user data folder:
//
//	macOS:   ~/Library/Application Support/Cubby
//	Windows: %LOCALAPPDATA%\Cubby
//
// Windows uses Local rather than Roaming AppData because toolchains and app
// environments are large and machine-specific.
func Default() (Layout, error) {
	if dir := os.Getenv(HomeEnv); dir != "" {
		return Layout{Root: dir}, nil
	}
	var base string
	var err error
	if runtime.GOOS == "windows" {
		base, err = os.UserCacheDir() // %LOCALAPPDATA%
	} else {
		base, err = os.UserConfigDir() // ~/Library/Application Support on macOS
	}
	if err != nil {
		return Layout{}, fmt.Errorf("finding the Cubby data folder: %w", err)
	}
	return Layout{Root: filepath.Join(base, "Cubby")}, nil
}

// Database is the library database file.
func (l Layout) Database() string {
	return filepath.Join(l.Root, "cubby.db")
}

// Lock is the file locked by the one process that may change the library.
func (l Layout) Lock() string {
	return filepath.Join(l.Root, "cubby.lock")
}

// SignInLock is the file locked while the GitHub sign-in is changed. It's
// apart from Lock because that one is held for as long as Cubby is open.
func (l Layout) SignInLock() string {
	return filepath.Join(l.Root, "signin.lock")
}

// Toolchains holds the Node, Python, and uv installs that apps share.
func (l Layout) Toolchains() string {
	return filepath.Join(l.Root, "toolchains")
}

// Staging holds apps downloaded from GitHub that are waiting for the user's
// review.
func (l Layout) Staging() string {
	return filepath.Join(l.Root, "staging")
}

// App holds every installed version of one app.
func (l Layout) App(appID string) string {
	return filepath.Join(l.Root, "apps", appID)
}

// Version is one installed version's folder, named like "0.4.0+a1b2c3d".
func (l Layout) Version(appID, folder string) string {
	return filepath.Join(l.App(appID), folder)
}

// Data is the app's CUBBY_DATA_DIR, which survives updates.
func (l Layout) Data(appID string) string {
	return filepath.Join(l.Root, "data", appID)
}

// Logs holds the app's per-launch log files.
func (l Layout) Logs(appID string) string {
	return filepath.Join(l.Root, "logs", appID)
}
