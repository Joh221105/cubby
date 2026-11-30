package toolchain

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Python returns an installed Python for the requested version ("3.12"),
// installing it with uv if needed.
func (m *Manager) Python(ctx context.Context, version string, log io.Writer) (Toolchain, error) {
	interpreter, err := m.python(ctx, version, log)
	if err != nil {
		return Toolchain{}, err
	}
	return Toolchain{Kind: "python", Version: version, BinDir: filepath.Dir(interpreter)}, nil
}

// CreateVenv creates a virtual environment at dir using the requested Python
// version, installing that Python first if needed. It replaces whatever an
// earlier setup left at dir, which uv would refuse to build over.
func (m *Manager) CreateVenv(ctx context.Context, version, dir string, log io.Writer) error {
	interpreter, err := m.python(ctx, version, log)
	if err != nil {
		return err
	}
	uv, err := m.uv(ctx, log)
	if err != nil {
		return err
	}
	progress(log, "Creating a virtual environment with Python %s", version)
	// Not "uv venv --clear", which won't replace a half-made environment.
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("removing the previous virtual environment: %w", err)
	}
	return m.run(ctx, log, uv, "venv", "--python", interpreter, dir)
}

// InstallRequirements installs a requirements.txt or pyproject.toml's
// dependencies into the virtual environment at venv.
func (m *Manager) InstallRequirements(ctx context.Context, venv, requirements string, log io.Writer) error {
	uv, err := m.uv(ctx, log)
	if err != nil {
		return err
	}
	progress(log, "Installing dependencies from %s", filepath.Base(requirements))
	return m.run(ctx, log, uv, "pip", "install", "--python", VenvPython(venv), "-r", requirements)
}

// VenvBin is the folder holding a virtual environment's executables.
func VenvBin(venv string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(venv, "Scripts")
	}
	return filepath.Join(venv, "bin")
}

// VenvPython is a virtual environment's Python interpreter.
func VenvPython(venv string) string {
	return filepath.Join(VenvBin(venv), exe("python"))
}

// python installs the requested version with uv if needed and returns its
// interpreter's path.
func (m *Manager) python(ctx context.Context, version string, log io.Writer) (string, error) {
	uv, err := m.uv(ctx, log)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	progress(log, "Making sure Python %s is installed", version)
	if err := m.run(ctx, log, uv, "python", "install", version); err != nil {
		return "", err
	}

	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, uv, "python", "find", version)
	cmd.Env = append(os.Environ(), m.Env()...)
	cmd.Stdout = &out
	cmd.Stderr = log
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("finding Python %s: %w", version, err)
	}
	return strings.TrimSpace(out.String()), nil
}

// uv returns the path to Cubby's pinned uv, downloading it if needed.
func (m *Manager) uv(ctx context.Context, log io.Writer) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	dir := filepath.Join(m.dir, "uv", UVVersion)
	path := filepath.Join(dir, exe("uv"))
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	file, err := uvArchive()
	if err != nil {
		return "", err
	}
	sum, ok := m.uvSums[file]
	if !ok {
		return "", fmt.Errorf("no pinned checksum for %s", file)
	}
	progress(log, "Downloading uv %s", UVVersion)
	base := fmt.Sprintf("%s/%s/", m.UVReleases, UVVersion)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", err
	}
	archive, err := m.fetch(ctx, base+file, sum, filepath.Dir(dir))
	if err != nil {
		return "", err
	}
	defer os.Remove(archive) //nolint:errcheck // a leftover download is only wasted space
	if err := installArchive(archive, file, dir); err != nil {
		return "", fmt.Errorf("installing uv: %w", err)
	}
	return path, nil
}

// uvArchive is uv's release file for this platform.
func uvArchive() (string, error) {
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	switch {
	case arch == "":
	case runtime.GOOS == "darwin":
		return "uv-" + arch + "-apple-darwin.tar.gz", nil
	case runtime.GOOS == "windows":
		return "uv-" + arch + "-pc-windows-msvc.zip", nil
	}
	return "", fmt.Errorf("no uv builds for %s/%s", runtime.GOOS, runtime.GOARCH)
}
