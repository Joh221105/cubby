package library

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"

	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/proc"
	"github.com/Joh221105/cubby/internal/toolchain"
)

// runtimeAdapter is everything Cubby needs to know about one runtime kind to
// set up and launch its apps. Toolchains (Node, Python) are provisioned the
// same way for every kind; an adapter covers what differs. Adding a runtime
// such as Go or Deno means adding one adapter.
type runtimeAdapter interface {
	// prepare builds an installed version's own environment during setup,
	// such as a Python venv with the app's dependencies.
	prepare(ctx context.Context, tools *toolchain.Manager, m *manifest.Manifest, dir string, log io.Writer) error
	// env is what the version's environment adds for setup and launch:
	// folders to put first on PATH, and extra variables.
	env(dir string) (path []string, vars []string)
	// command builds the command that starts a launch target.
	command(dir, run string, values map[string]string) (*exec.Cmd, error)
}

func adapterFor(kind manifest.RuntimeKind) runtimeAdapter {
	switch kind {
	case manifest.RuntimePython:
		return pythonRuntime{}
	case manifest.RuntimeNode:
		return shellRuntime{}
	case manifest.RuntimeStatic:
		return staticRuntime{}
	default:
		return nativeRuntime{}
	}
}

// shellRuntime runs commands through the system shell with nothing to
// prepare beyond the toolchains. Node apps use it: Node itself is a
// toolchain, and node_modules is built by the app's own setup command.
type shellRuntime struct{}

func (shellRuntime) prepare(context.Context, *toolchain.Manager, *manifest.Manifest, string, io.Writer) error {
	return nil
}

func (shellRuntime) env(string) ([]string, []string) {
	return nil, nil
}

func (shellRuntime) command(_, run string, values map[string]string) (*exec.Cmd, error) {
	return proc.Shell(manifest.Expand(run, values)), nil
}

// pythonRuntime gives each installed version its own venv, built from the
// app's requirements, and puts it first on PATH.
type pythonRuntime struct {
	shellRuntime
}

func venvDir(dir string) string {
	return filepath.Join(dir, ".venv")
}

func (pythonRuntime) prepare(ctx context.Context, tools *toolchain.Manager, m *manifest.Manifest, dir string, log io.Writer) error {
	venv := venvDir(dir)
	if err := tools.CreateVenv(ctx, m.Runtime.Version, venv, log); err != nil {
		return err
	}
	if m.Setup.Requirements == "" {
		return nil
	}
	return tools.InstallRequirements(ctx, venv, filepath.Join(dir, filepath.FromSlash(m.Setup.Requirements)), log)
}

func (pythonRuntime) env(dir string) ([]string, []string) {
	venv := venvDir(dir)
	return []string{toolchain.VenvBin(venv)}, []string{"VIRTUAL_ENV=" + venv}
}

// nativeRuntime runs an executable from the app folder directly, without a
// shell, so Cubby holds the app's own process.
type nativeRuntime struct {
	shellRuntime // setup commands still go through the shell
}

func (nativeRuntime) command(dir, run string, _ map[string]string) (*exec.Cmd, error) {
	exe, err := executable(dir, run)
	if err != nil {
		return nil, err
	}
	return exec.Command(exe), nil
}

// staticRuntime apps are served by Cubby itself, so there's nothing to run.
type staticRuntime struct {
	shellRuntime
}

func (staticRuntime) command(string, string, map[string]string) (*exec.Cmd, error) {
	return nil, fmt.Errorf("static apps are served by Cubby, not run")
}
