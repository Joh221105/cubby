package library

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/proc"
	"github.com/Joh221105/cubby/internal/toolchain"
)

// toolchains provisions, or finds already installed, every toolchain m
// needs on PATH: its Node runtime and any extra tools. A Python runtime
// lives in the app's venv instead.
func (lib *Library) toolchains(ctx context.Context, m *manifest.Manifest, log io.Writer) ([]toolchain.Toolchain, error) {
	want := maps.Clone(m.Runtime.Tools)
	if want == nil {
		want = make(map[manifest.RuntimeKind]string)
	}
	if m.Runtime.Kind == manifest.RuntimeNode {
		want[manifest.RuntimeNode] = m.Runtime.Version
	}

	var tools []toolchain.Toolchain
	for _, kind := range slices.Sorted(maps.Keys(want)) {
		var tc toolchain.Toolchain
		var err error
		switch kind {
		case manifest.RuntimeNode:
			tc, err = lib.tools.Node(ctx, want[kind], log)
		case manifest.RuntimePython:
			tc, err = lib.tools.Python(ctx, want[kind], log)
		}
		if err != nil {
			return nil, err
		}
		tools = append(tools, tc)
	}
	return tools, nil
}

// environment is the environment for an app's setup and launch commands:
// Cubby's own environment without its secrets, the version's runtime
// environment and toolchains first on PATH, Cubby's variables, and the app's
// [launch].env with those variables filled in. It also returns the variables'
// values, for filling in commands.
func (lib *Library) environment(m *manifest.Manifest, dir string, target manifest.Launch, tools []toolchain.Toolchain, port int) ([]string, map[string]string, error) {
	appID := m.App.ID
	dataDir := lib.layout.Data(appID)
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, nil, err
	}
	values := map[string]string{
		"CUBBY_APP_ID":   appID,
		"CUBBY_DATA_DIR": dataDir,
		"CUBBY_PORT":     strconv.Itoa(port),
	}

	path, runtimeVars := adapterFor(m.Runtime.Kind).env(dir)
	for _, tc := range tools {
		path = append(path, tc.BinDir)
	}
	path = append(path, os.Getenv("PATH"))

	// Later entries win, so the app's settings override Cubby's environment.
	env := append(proc.Environ(), lib.tools.Env()...)
	env = append(env, "PATH="+strings.Join(path, string(os.PathListSeparator)))
	env = append(env, runtimeVars...)
	for _, name := range slices.Sorted(maps.Keys(values)) {
		env = append(env, name+"="+values[name])
	}
	for _, name := range slices.Sorted(maps.Keys(target.Env)) {
		env = append(env, name+"="+manifest.Expand(target.Env[name], values))
	}
	return env, values, nil
}

// newLog creates a log file for one setup or launch, named by its start time
// and kind, e.g. "20261107T201500.000Z-setup.log".
func (lib *Library) newLog(appID, kind string) (*os.File, error) {
	dir := lib.layout.Logs(appID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	name := time.Now().UTC().Format("20060102T150405.000Z") + "-" + kind + ".log"
	return os.Create(filepath.Join(dir, name))
}

// logf writes to a setup or launch log. A lost log line isn't worth failing
// over.
func logf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}
