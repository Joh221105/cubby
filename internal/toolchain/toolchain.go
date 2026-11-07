// Package toolchain downloads and caches the Node and Python versions apps
// ask for. Cubby never uses whatever is installed on the machine, so an app
// runs the same everywhere, and once a toolchain is cached it works offline.
//
// Node comes from nodejs.org, checked against its published SHA-256 sums.
// Python is installed by uv (https://docs.astral.sh/uv), which Cubby also
// downloads and pins; uv is told to use only the Pythons it manages.
package toolchain

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
)

// UVVersion is the uv release Cubby uses to install Python and build venvs.
const UVVersion = "0.13.7"

// Manager provisions toolchains under one folder:
//
//	node/<version>/   Node installs, e.g. node/24.22.2
//	python/           Pythons installed by uv
//	uv/<version>/     the uv binary
//	cache/            npm and uv download caches
type Manager struct {
	dir    string
	client *http.Client
	// Where downloads come from; tests point these at a local server.
	NodeDist   string
	UVReleases string

	mu sync.Mutex // one install at a time, so two setups never fetch the same thing
}

// New returns a Manager that keeps toolchains in dir.
func New(dir string) *Manager {
	return &Manager{
		dir:        dir,
		client:     http.DefaultClient,
		NodeDist:   "https://nodejs.org/dist",
		UVReleases: "https://github.com/astral-sh/uv/releases/download",
	}
}

// Toolchain is an installed Node or Python.
type Toolchain struct {
	Kind    string // "node" or "python"
	Version string // full version, e.g. "24.22.2"
	// BinDir holds the executables; setup and launch put it first on PATH.
	BinDir string
}

// Env is the environment Cubby's tools need on top of PATH: npm and uv keep
// their caches inside Cubby, and uv only ever uses the Pythons it manages.
func (m *Manager) Env() []string {
	return []string{
		"npm_config_cache=" + filepath.Join(m.dir, "cache", "npm"),
		"UV_CACHE_DIR=" + filepath.Join(m.dir, "cache", "uv"),
		"UV_PYTHON_INSTALL_DIR=" + filepath.Join(m.dir, "python"),
		"UV_PYTHON_PREFERENCE=only-managed",
		"UV_NO_CONFIG=1", // ignore the user's own uv settings
	}
}

// run runs a toolchain command with Cubby's tool environment, writing its
// output to log.
func (m *Manager) run(ctx context.Context, log io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), m.Env()...)
	cmd.Stdout = log
	cmd.Stderr = log
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", filepath.Base(name), args[0], err)
	}
	return nil
}

// progress writes one line of progress to an install log. Losing a progress
// line isn't worth failing an install over.
func progress(log io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(log, format+"\n", args...)
}

// exe adds the platform's executable extension.
func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
