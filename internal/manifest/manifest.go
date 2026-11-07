// Package manifest parses and validates cubby.toml, the file every app
// carries at its root to tell Cubby how to install and launch it.
//
// The format is versioned by the top-level `schema` key. Parse reports every
// problem it finds as a Diagnostic with a line, column, and suggested fix, and
// returns a Manifest only when there are no errors.
package manifest

import (
	"runtime"
	"time"
)

// FileName is the manifest's name at the root of every app folder.
const FileName = "cubby.toml"

// SchemaVersion is the newest manifest schema this build of Cubby understands.
const SchemaVersion = 1

// Manifest is a validated cubby.toml.
type Manifest struct {
	Schema  int
	App     App
	Runtime Runtime
	Setup   Setup
	// Launch holds the launch target for each platform the app supports, with
	// [launch.macos] and [launch.windows] already merged over [launch].
	Launch  map[Platform]Launch
	Package Package
}

// LaunchFor returns the launch target for p, if the app supports p.
func (m *Manifest) LaunchFor(p Platform) (Launch, bool) {
	l, ok := m.Launch[p]
	return l, ok
}

// App is the [app] table: identity and library metadata.
type App struct {
	ID          string // reverse-DNS, stable for the app's whole life
	Name        string
	Version     string // semver
	Summary     string
	Icon        string // relative to the app folder, like all paths below
	Screenshots []string
	Readme      string
	Repo        string
	Tags        []string
	Network     Network
}

// Network declares whether an app talks to the internet. In schema v1 it is
// shown on the review screen but not enforced.
type Network string

// Network declarations.
const (
	NetworkUndeclared Network = "" // shown as "Not declared"
	NetworkNone       Network = "none"
	NetworkOptional   Network = "optional"
	NetworkRequired   Network = "required"
)

// RuntimeKind selects the toolchain Cubby provisions for an app.
type RuntimeKind string

// Runtime kinds.
const (
	RuntimeNative RuntimeKind = "native"
	RuntimeStatic RuntimeKind = "static"
	RuntimePython RuntimeKind = "python"
	RuntimeNode   RuntimeKind = "node"
)

// Runtime is the [runtime] table.
type Runtime struct {
	Kind RuntimeKind
	// Version is a Python version such as "3.12" or a Node major version such
	// as "20". It is empty for native and static apps.
	Version string
	// Tools are extra toolchains the app needs next to its main runtime, by
	// version, such as Node to build a Python app's frontend. Kind still
	// decides how the app's own environment is built.
	Tools map[RuntimeKind]string
}

// Setup is the optional [setup] table, run once per installed version.
type Setup struct {
	// Run is a command run after dependencies are installed, e.g. "npm ci".
	Run string
	// Requirements is a requirements.txt or pyproject.toml for Python apps.
	Requirements string
}

// LaunchType says how Cubby starts and presents an app.
type LaunchType string

// Launch types.
const (
	LaunchWindow     LaunchType = "window"      // a native or Electron window
	LaunchWebServer  LaunchType = "web-server"  // a local server opened in the browser
	LaunchStaticSite LaunchType = "static-site" // a folder Cubby serves itself
	LaunchCLI        LaunchType = "cli"         // a terminal program
)

// IsWeb reports whether apps of this type are opened in the browser.
func (t LaunchType) IsWeb() bool {
	return t == LaunchWebServer || t == LaunchStaticSite
}

// OpenMode says what Cubby does once a web app is ready.
type OpenMode string

// Open modes.
const (
	OpenWindow  OpenMode = "window"  // in a window of its own, like a desktop app
	OpenBrowser OpenMode = "browser" // in the default browser
	OpenNone    OpenMode = "none"
)

// Launch is one platform's resolved launch target.
type Launch struct {
	Type LaunchType
	// Run is a shell command, or for native apps a relative path to the
	// executable or .app bundle. Empty for static-site apps.
	Run string
	// Root is the folder a static-site app serves.
	Root string
	// Ready is how Cubby knows a web app is up. Nil for non-web apps.
	Ready *Ready
	// Open is set for web apps only.
	Open OpenMode
	// Port is a fixed port for apps that ignore CUBBY_PORT; 0 means Cubby
	// picks a free one.
	Port int
	// Env sets extra environment variables for setup and launch, so apps can
	// read Cubby's values under their own names. Values may use Variables.
	Env map[string]string
}

// Ready is an HTTP readiness check.
type Ready struct {
	HTTP    string // path polled on localhost, e.g. "/"
	Timeout time.Duration
}

// Defaults for web apps that leave out `ready`.
const (
	DefaultReadyHTTP    = "/"
	DefaultReadyTimeout = 30 * time.Second
)

// Package is the optional [package] table.
type Package struct {
	// Exclude lists glob patterns that are never copied on import or export.
	Exclude []string
}

// Platform is an operating system Cubby supports.
type Platform string

// Supported platforms.
const (
	MacOS   Platform = "macos"
	Windows Platform = "windows"
)

// Platforms lists every supported platform in display order.
var Platforms = []Platform{MacOS, Windows}

// Label is the platform's display name.
func (p Platform) Label() string {
	switch p {
	case MacOS:
		return "macOS"
	case Windows:
		return "Windows"
	}
	return string(p)
}

// CurrentPlatform returns the platform Cubby is running on, or "" when the
// host OS isn't supported.
func CurrentPlatform() Platform {
	switch runtime.GOOS {
	case "darwin":
		return MacOS
	case "windows":
		return Windows
	}
	return ""
}
