// Package toolchain downloads and caches the Node and Python versions apps
// ask for. Cubby never uses whatever is installed on the machine, so an app
// runs the same everywhere, and once a toolchain is cached it works offline.
//
// Node comes from nodejs.org, checked against its published SHA-256 sums.
// Python is installed by uv (https://docs.astral.sh/uv), which Cubby also
// downloads, pinned to one version and its SHA-256 sums; uv is told to use
// only the Pythons it manages.
package toolchain

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/Joh221105/cubby/internal/github/httpclient"
	"github.com/Joh221105/cubby/internal/proc"
)

// UVVersion is the uv release Cubby uses to install Python and build venvs.
const UVVersion = "0.13.7"

// uvSums are the SHA-256 sums of UVVersion's release files. When changing
// the version, copy them from the .sha256 file next to each archive at
// https://github.com/astral-sh/uv/releases/tag/<version>, and check that the
// archives match. Together with the version they make up Cubby's pin: a
// release replaced later is refused, whatever checksums come with it.
var uvSums = map[string]string{
	"uv-aarch64-apple-darwin.tar.gz": "81b811b57e4624df7ed3aac148e0359100d9962f3d9dce00aec533dc2e086731",
	"uv-x86_64-apple-darwin.tar.gz":  "20c47e4c1f630b8abaff8c291fa9b9aa300fef92c4fbff95adf198b55287cda7",
	"uv-aarch64-pc-windows-msvc.zip": "505d9e65e7692bac3ddf98c66754aa26c5050c409c184af30a881a0a72cc85e3",
	"uv-x86_64-pc-windows-msvc.zip":  "0cdc5b38fe5a8168ed6a25814f5ba43c21d313dd3187314fccb37b7cec46e021",
}

// maxDownload bounds a toolchain download, in bytes. Node's and uv's are
// well under a fifth of it.
const maxDownload = 512 << 20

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

	uvSums      map[string]string // by release file
	maxDownload int64

	mu sync.Mutex // one install at a time, so two setups never fetch the same thing
}

// New returns a Manager that keeps toolchains in dir.
func New(dir string) *Manager {
	return &Manager{
		dir:         dir,
		client:      httpclient.New(),
		NodeDist:    "https://nodejs.org/dist",
		UVReleases:  "https://github.com/astral-sh/uv/releases/download",
		uvSums:      uvSums,
		maxDownload: maxDownload,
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
// their caches inside Cubby, and uv only ever uses the Pythons it manages,
// without adding them to the user's PATH or the Windows registry.
func (m *Manager) Env() []string {
	return []string{
		"npm_config_cache=" + filepath.Join(m.dir, "cache", "npm"),
		"UV_CACHE_DIR=" + filepath.Join(m.dir, "cache", "uv"),
		"UV_PYTHON_INSTALL_DIR=" + filepath.Join(m.dir, "python"),
		"UV_PYTHON_INSTALL_BIN=0",
		"UV_PYTHON_INSTALL_REGISTRY=0",
		"UV_PYTHON_PREFERENCE=only-managed",
		"UV_NO_CONFIG=1", // ignore the user's own uv settings
	}
}

// command builds a toolchain command with Cubby's tool environment. Like an
// app, it doesn't see Cubby's GitHub token: installing dependencies can run
// their build scripts.
func (m *Manager) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(proc.Environ(), m.Env()...)
	proc.NoConsole(cmd)
	return cmd
}

// run runs a toolchain command, writing its output to log.
func (m *Manager) run(ctx context.Context, log io.Writer, name string, args ...string) error {
	cmd := m.command(ctx, name, args...)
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
