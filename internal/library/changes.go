package library

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Joh221105/cubby/internal/manifest"
)

// describeRuntime is how a review names a runtime, e.g. "Python 3.12 with
// Node 24".
func describeRuntime(r manifest.Runtime) string {
	name := map[manifest.RuntimeKind]string{
		manifest.RuntimeNative: "Native",
		manifest.RuntimeStatic: "None (a static site)",
		manifest.RuntimePython: "Python",
		manifest.RuntimeNode:   "Node",
	}[r.Kind]
	if r.Version != "" {
		name += " " + r.Version
	}
	var tools []string
	for _, kind := range slices.Sorted(maps.Keys(r.Tools)) {
		tools = append(tools, describeRuntime(manifest.Runtime{Kind: kind, Version: r.Tools[kind]}))
	}
	if len(tools) > 0 {
		name += " with " + strings.Join(tools, " and ")
	}
	return name
}

// setupSteps lists what setup will do, in order.
func setupSteps(m *manifest.Manifest) []string {
	var steps []string
	if m.Runtime.Kind == manifest.RuntimePython {
		step := "Create a Python " + m.Runtime.Version + " environment"
		if m.Setup.Requirements != "" {
			step += " and install " + m.Setup.Requirements
		}
		steps = append(steps, step)
	}
	if m.Setup.Run != "" {
		steps = append(steps, m.Setup.Run)
	}
	return steps
}

// describeLaunch says what launching runs.
func describeLaunch(l manifest.Launch) string {
	switch {
	case l.Type == manifest.LaunchStaticSite:
		return fmt.Sprintf("Cubby serves the %s folder", l.Root)
	case l.Port != 0:
		return fmt.Sprintf("%s (on port %d)", l.Run, l.Port)
	}
	return l.Run
}

// changes lists what an update changes that the user should approve before
// it installs: commands that run, network use, and runtimes.
func changes(old, upd *manifest.Manifest) []string {
	var out []string
	changed := func(what, before, after string) {
		switch {
		case before == after:
		case before == "":
			out = append(out, fmt.Sprintf("New %s: %s", what, after))
		case after == "":
			out = append(out, fmt.Sprintf("No more %s (was %s)", what, before))
		default:
			out = append(out, fmt.Sprintf("%s changes from %s to %s", capitalize(what), before, after))
		}
	}

	changed("runtime", describeRuntime(old.Runtime), describeRuntime(upd.Runtime))
	changed("network use", networkLabel(old.App.Network), networkLabel(upd.App.Network))
	changed("setup step", strings.Join(setupSteps(old), " then "), strings.Join(setupSteps(upd), " then "))

	platform := manifest.CurrentPlatform()
	before, _ := old.LaunchFor(platform)
	after, _ := upd.LaunchFor(platform)
	changed("launch command", describeLaunch(before), describeLaunch(after))
	for _, name := range slices.Sorted(maps.Keys(after.Env)) {
		changed("environment variable "+name, before.Env[name], after.Env[name])
	}
	for _, name := range slices.Sorted(maps.Keys(before.Env)) {
		if _, kept := after.Env[name]; !kept {
			changed("environment variable "+name, before.Env[name], "")
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

func networkLabel(n manifest.Network) string {
	if n == manifest.NetworkUndeclared {
		return "not declared"
	}
	return string(n)
}

func capitalize(s string) string {
	return strings.ToUpper(s[:1]) + s[1:]
}
