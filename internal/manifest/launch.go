package manifest

import (
	"fmt"
	"maps"
	"regexp"
	"strings"
	"time"
)

// field is a launch value plus the key it came from. After [launch.macos] is
// merged over [launch], errors still point at the line that set the value.
type field[T any] struct {
	value T
	key   string // dotted key path; empty when the key is absent
}

func (f field[T]) isSet() bool { return f.key != "" }

func (f *field[T]) mergeFrom(o field[T]) {
	if o.isSet() {
		*f = o
	}
}

// launchSpec is a [launch] table, or a platform override, as written.
type launchSpec struct {
	typ   field[LaunchType] // value is "" when present but invalid
	run   field[string]
	root  field[string]
	ready field[Ready]
	open  field[OpenMode]
	port  field[int]
	env   field[map[string]string]
}

func (s launchSpec) isEmpty() bool {
	return !s.typ.isSet() && !s.run.isSet() && !s.root.isSet() &&
		!s.ready.isSet() && !s.open.isSet() && !s.port.isSet() && !s.env.isSet()
}

// mergeFrom applies a platform override field by field.
func (s *launchSpec) mergeFrom(o launchSpec) {
	s.typ.mergeFrom(o.typ)
	s.run.mergeFrom(o.run)
	s.root.mergeFrom(o.root)
	s.ready.mergeFrom(o.ready)
	s.open.mergeFrom(o.open)
	s.port.mergeFrom(o.port)
	// env merges by variable, so a platform can add or change one variable.
	if o.env.isSet() {
		merged := maps.Clone(s.env.value)
		if merged == nil {
			merged = make(map[string]string, len(o.env.value))
		}
		maps.Copy(merged, o.env.value)
		s.env = field[map[string]string]{merged, o.env.key}
	}
}

// launch resolves [launch] and its platform overrides into one launch target
// per supported platform.
func (v *validator) launch(t *table, rt Runtime, setup Setup) map[Platform]Launch {
	if t == nil {
		return nil
	}
	base := v.readLaunch(t, rt)
	overrides := make(map[Platform]launchSpec)
	for _, p := range Platforms {
		if sub := t.sub(string(p)); sub != nil {
			overrides[p] = v.readLaunch(sub, rt)
			sub.finish()
		}
	}
	if _, ok := t.get("linux"); ok {
		v.fail("launch.linux", "Linux isn't supported yet", "remove [launch.linux]")
	}
	t.finish()

	if base.isEmpty() && len(overrides) == 0 {
		v.fail("launch", "[launch] has no launch target", `add type and run, e.g. type = "window" and run = "MyApp.exe"`)
		return nil
	}

	launches := make(map[Platform]Launch, len(Platforms))
	for _, p := range Platforms {
		override, hasOverride := overrides[p]
		if base.isEmpty() && !hasOverride {
			v.warn("launch", fmt.Sprintf("no launch target for %s, so the app won't run there", p.Label()),
				fmt.Sprintf("add [launch.%s], or move shared fields into [launch]", p))
			continue
		}
		spec := base
		spec.mergeFrom(override)
		at := launchAt{key: "launch"}
		if hasOverride {
			at.key = "launch." + string(p)
		}
		// Only name the platform when the platforms can differ.
		if len(overrides) > 0 {
			at.where = " on " + p.Label()
		}
		launches[p] = v.resolveLaunch(spec, rt, setup, at)
	}
	return launches
}

// readLaunch reads one launch table and checks each value on its own. Rules
// that depend on the launch type are checked later, per platform.
func (v *validator) readLaunch(t *table, rt Runtime) launchSpec {
	var s launchSpec
	if typ, ok := t.str("type"); ok {
		key := t.keyPath("type")
		s.typ = field[LaunchType]{enum(v, key, typ, LaunchWindow, LaunchWebServer, LaunchStaticSite, LaunchCLI), key}
	}
	if run, ok := t.str("run"); ok {
		key := t.keyPath("run")
		if strings.TrimSpace(run) == "" {
			v.fail(key, fmt.Sprintf("`%s` must not be empty", key), "set the command that starts the app")
		}
		if rt.Kind != RuntimeNative {
			v.checkCommand(key, run)
		}
		s.run = field[string]{run, key}
	}
	if root, ok := t.str("root"); ok {
		key := t.keyPath("root")
		v.checkRelPath(key, root)
		s.root = field[string]{root, key}
	}
	if ready := t.sub("ready"); ready != nil {
		s.ready = field[Ready]{v.readReady(ready), ready.path}
	}
	if open, ok := t.str("open"); ok {
		key := t.keyPath("open")
		s.open = field[OpenMode]{enum(v, key, open, OpenWindow, OpenBrowser, OpenNone), key}
	}
	if port, ok := t.int("port"); ok {
		key := t.keyPath("port")
		if port < 1024 || port > 65535 {
			v.fail(key, fmt.Sprintf("`%s` must be between 1024 and 65535, got %d", key, port),
				"use the port the app always listens on")
		}
		s.port = field[int]{port, key}
	}
	if env := t.sub("env"); env != nil {
		s.env = field[map[string]string]{v.readEnv(env), env.path}
	}
	return s
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// readEnv reads an env table. Cubby owns CUBBY_* and PATH, so apps can't set
// them.
func (v *validator) readEnv(t *table) map[string]string {
	env := make(map[string]string, len(t.values))
	for name := range t.values {
		key := t.keyPath(name)
		value, ok := t.str(name)
		switch {
		case !ok:
			// Wrong type, already reported.
		case !envName.MatchString(name):
			v.fail(key, fmt.Sprintf("%q isn't a valid environment variable name", name),
				"use letters, digits, and underscores, starting with a letter or underscore")
		case strings.HasPrefix(strings.ToUpper(name), "CUBBY_"), strings.EqualFold(name, "PATH"):
			v.fail(key, fmt.Sprintf("Cubby sets %s itself, so `%s` can't change it", name, t.path),
				"remove it; refer to it in other values as $"+name)
		default:
			v.checkVars(key, value)
			env[name] = value
		}
	}
	return env
}

func (v *validator) readReady(t *table) Ready {
	r := Ready{HTTP: DefaultReadyHTTP, Timeout: DefaultReadyTimeout}
	if http, ok := t.str("http"); ok {
		if strings.HasPrefix(http, "/") {
			r.HTTP = http
		} else {
			v.fail(t.keyPath("http"), fmt.Sprintf("`%s` must be a URL path starting with /, got %q", t.keyPath("http"), http),
				`use a path on the app's own server, e.g. http = "/"`)
		}
	}
	if secs, ok := t.int("timeout_secs"); ok {
		if secs >= 1 && secs <= 600 {
			r.Timeout = time.Duration(secs) * time.Second
		} else {
			v.fail(t.keyPath("timeout_secs"), fmt.Sprintf("`%s` must be between 1 and 600, got %d", t.keyPath("timeout_secs"), secs),
				"use the number of seconds the app needs to start")
		}
	}
	t.finish()
	return r
}

// launchAt says where to report a missing launch field: key is the most
// specific launch table for the platform, and where names the platform in the
// message when platforms can differ.
type launchAt struct {
	key   string
	where string
}

// resolveLaunch checks a merged launch spec against its type and runtime and
// fills in defaults.
func (v *validator) resolveLaunch(s launchSpec, rt Runtime, setup Setup, at launchAt) Launch {
	l := Launch{
		Type: s.typ.value,
		Run:  s.run.value,
		Root: s.root.value,
		Open: s.open.value,
		Port: s.port.value,
		Env:  s.env.value,
	}
	if !s.typ.isSet() {
		v.fail(at.key, "missing `launch.type`"+at.where, `add type = "window", "web-server", "static-site", or "cli"`)
		return l
	}
	if l.Type == "" {
		return l // invalid type, already reported
	}
	if rt.Kind == RuntimeStatic && l.Type != LaunchStaticSite {
		v.fail(s.typ.key, fmt.Sprintf("static apps must use type = %q", LaunchStaticSite),
			`use type = "static-site", or pick another runtime kind`)
	}

	if l.Type == LaunchStaticSite {
		if !s.root.isSet() {
			v.fail(at.key, "static-site apps need `root`, the folder Cubby serves"+at.where, `add root = "public"`)
		} else if rt.Kind == RuntimeStatic {
			// Other runtimes may build root during setup, so it can't be checked yet.
			v.checkExists(s.root.key, l.Root, dirEntry)
		}
		forbid(v, s.run, "Cubby serves static-site apps itself, so `run` isn't used", "remove it")
		forbid(v, s.port, "Cubby serves static-site apps itself on CUBBY_PORT, so `port` isn't used", "remove it")
		forbid(v, s.env, "Cubby serves static-site apps itself, so `env` isn't used", "remove it")
	} else {
		if !s.run.isSet() {
			v.fail(at.key, fmt.Sprintf("%s apps need `run`%s", l.Type, at.where), `add the command that starts the app, e.g. run = "python main.py"`)
		} else if rt.Kind == RuntimeNative && v.checkRelPath(s.run.key, l.Run) && setup.Run == "" {
			// Native apps launch a file directly. One built by setup won't exist yet.
			v.checkExists(s.run.key, l.Run, anyEntry)
		}
		forbid(v, s.root, "`root` only applies to static-site apps", "remove it, or use type = \"static-site\"")
	}

	if l.Type.IsWeb() {
		l.Ready = &Ready{HTTP: DefaultReadyHTTP, Timeout: DefaultReadyTimeout}
		if s.ready.isSet() {
			l.Ready = &s.ready.value
		}
		if !s.open.isSet() {
			l.Open = OpenWindow
		}
	} else {
		const fix = "remove it; it only applies to web-server and static-site apps"
		forbid(v, s.ready, fmt.Sprintf("%s apps don't use `ready`", l.Type), fix)
		forbid(v, s.open, fmt.Sprintf("%s apps don't use `open`", l.Type), fix)
		forbid(v, s.port, fmt.Sprintf("%s apps don't use `port`", l.Type), fix)
	}
	return l
}

// forbid reports f if it is set.
func forbid[T any](v *validator, f field[T], message, fix string) {
	if f.isSet() {
		v.fail(f.key, message, fix)
	}
}
