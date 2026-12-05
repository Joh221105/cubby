package manifest

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
)

var (
	// reverseDNS matches ids such as "dev.john.serve".
	reverseDNS = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+$`)
	// semver matches semver.org versions without build metadata, which Cubby
	// reserves for the content hash in version folders ("0.4.0+a1b2c3d").
	semver        = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)
	pythonVersion = regexp.MustCompile(`^3\.\d+(\.\d+)?$`)
	nodeVersion   = regexp.MustCompile(`^[1-9]\d*$`)
)

// manifest decodes and validates the whole document.
func (v *validator) manifest(root *table) *Manifest {
	m := &Manifest{Schema: v.schema(root)}
	if m.Schema > SchemaVersion {
		// A newer schema may add keys this build doesn't know; listing them
		// all as unknown would only bury the real fix.
		return m
	}
	m.App = v.app(root.requiredSub("app", "add an [app] table with `id`, `name`, and `version`"))
	m.Runtime = v.runtime(root.requiredSub("runtime", `add a [runtime] table, e.g. kind = "static"`))
	m.Setup = v.setup(root.sub("setup"), m.Runtime.Kind)
	m.Launch = v.launch(root.requiredSub("launch", `add a [launch] table, e.g. type = "window"`), m.Runtime, m.Setup)
	m.Package = v.pkg(root.sub("package"))
	root.finish()
	return m
}

func (v *validator) schema(root *table) int {
	n, ok := root.int("schema")
	switch {
	case !ok && !root.has("schema"):
		v.fail("", "missing `schema`", fmt.Sprintf("add `schema = %d` as the first line", SchemaVersion))
	case !ok:
		// Wrong type, already reported.
	case n < 1:
		v.fail("schema", fmt.Sprintf("`schema` must be %d, got %d", SchemaVersion, n), fmt.Sprintf("use `schema = %d`", SchemaVersion))
	case n > SchemaVersion:
		v.fail("schema", fmt.Sprintf("`schema = %d` needs a newer version of Cubby (this one reads up to %d)", n, SchemaVersion),
			"update Cubby to install this app")
	}
	return n
}

func (v *validator) app(t *table) App {
	if t == nil {
		return App{}
	}
	var a App
	if id, ok := t.requiredStr("id", `id = "dev.yourname.appname"`); ok {
		a.ID = id
		if !reverseDNS.MatchString(id) {
			v.fail("app.id", fmt.Sprintf("`app.id` must be a reverse-DNS id, got %q", id),
				`use lowercase dot-separated names that stay the same forever, e.g. "dev.yourname.appname"`)
		}
	}
	if name, ok := t.requiredStr("name", `name = "My App"`); ok {
		a.Name = name
		if strings.TrimSpace(name) == "" {
			v.fail("app.name", "`app.name` must not be empty", `name it, e.g. name = "My App"`)
		}
	}
	if version, ok := t.requiredStr("version", `version = "1.0.0"`); ok {
		a.Version = version
		v.checkVersion(version)
	}
	a.Summary, _ = t.str("summary")
	if icon, ok := t.str("icon"); ok {
		a.Icon = icon
		v.checkFile("app.icon", icon)
	}
	if shots, ok := t.strings("screenshots"); ok {
		a.Screenshots = shots
		for _, shot := range shots {
			v.checkFile("app.screenshots", shot)
		}
	}
	if readme, ok := t.str("readme"); ok {
		a.Readme = readme
		v.checkFile("app.readme", readme)
	}
	if repo, ok := t.str("repo"); ok {
		a.Repo = repo
		v.checkRepo(repo)
	}
	if tags, ok := t.strings("tags"); ok {
		a.Tags = tags
		v.checkTags(tags)
	}
	if network, ok := t.str("network"); ok {
		a.Network = enum(v, "app.network", network, NetworkNone, NetworkOptional, NetworkRequired)
	}
	t.finish()
	return a
}

func (v *validator) checkVersion(version string) {
	if semver.MatchString(version) {
		return
	}
	fix := `use semver, e.g. "1.0.0"`
	switch {
	case strings.HasPrefix(version, "v") && semver.MatchString(version[1:]):
		fix = fmt.Sprintf("drop the leading v: %q", version[1:])
	case strings.Contains(version, "+"):
		withoutBuild, _, _ := strings.Cut(version, "+")
		fix = fmt.Sprintf("remove the +build part (%q); Cubby adds its own", withoutBuild)
	}
	v.fail("app.version", fmt.Sprintf("`app.version` must be a semver version, got %q", version), fix)
}

func (v *validator) checkRepo(repo string) {
	u, err := url.Parse(repo)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		v.fail("app.repo", fmt.Sprintf("`app.repo` must be an https URL, got %q", repo),
			`use the full URL, e.g. "https://github.com/yourname/appname"`)
	}
}

func (v *validator) checkTags(tags []string) {
	seen := make(map[string]bool, len(tags))
	for _, tag := range tags {
		switch {
		case strings.TrimSpace(tag) == "":
			v.fail("app.tags", "`app.tags` must not contain empty tags", "remove the empty tag")
		case seen[tag]:
			v.warn("app.tags", fmt.Sprintf("`app.tags` lists %q twice", tag), "remove the duplicate")
		}
		seen[tag] = true
	}
}

func (v *validator) runtime(t *table) Runtime {
	if t == nil {
		return Runtime{}
	}
	var r Runtime
	if kind, ok := t.requiredStr("kind", `kind = "static"`); ok {
		r.Kind = enum(v, "runtime.kind", kind, RuntimeNative, RuntimeStatic, RuntimePython, RuntimeNode)
	}
	version, hasVersion := t.str("version")
	if tools := t.sub("tools"); tools != nil {
		r.Tools = v.tools(tools, r.Kind)
	}
	t.finish()

	switch r.Kind {
	case RuntimePython, RuntimeNode:
		switch {
		case !t.has("version"):
			v.fail("runtime", fmt.Sprintf("%s apps need `runtime.version`", r.Kind), versionExample(r.Kind))
		case hasVersion && !versionPattern(r.Kind).MatchString(version):
			v.fail("runtime.version", fmt.Sprintf("`runtime.version` %q isn't a valid %s version", version, r.Kind), versionExample(r.Kind))
		}
		r.Version = version
	case RuntimeNative, RuntimeStatic:
		if t.has("version") {
			v.fail("runtime.version", fmt.Sprintf("%s apps don't use `runtime.version`", r.Kind), "remove it")
		}
	}
	return r
}

// tools reads [runtime].tools: extra toolchains by version.
func (v *validator) tools(t *table, kind RuntimeKind) map[RuntimeKind]string {
	if kind == RuntimeStatic {
		v.fail(t.path, "static apps have no setup or launch command, so they can't use `runtime.tools`",
			`remove it, or use kind = "node" if the app needs a build step`)
	}
	tools := make(map[RuntimeKind]string, len(t.values))
	for name := range t.values {
		key := t.keyPath(name)
		version, ok := t.str(name)
		if !ok {
			continue // wrong type, already reported
		}
		tool := enum(v, key, name, RuntimePython, RuntimeNode)
		switch {
		case tool == "":
			// Unknown toolchain, already reported.
		case tool == kind:
			v.fail(key, fmt.Sprintf("%s is already the app's runtime", tool), "remove it; set the version with `runtime.version`")
		case !versionPattern(tool).MatchString(version):
			v.fail(key, fmt.Sprintf("`%s` %q isn't a valid %s version", key, version, tool), versionExample(tool))
		default:
			tools[tool] = version
		}
	}
	return tools
}

func versionPattern(kind RuntimeKind) *regexp.Regexp {
	if kind == RuntimePython {
		return pythonVersion
	}
	return nodeVersion
}

func versionExample(kind RuntimeKind) string {
	if kind == RuntimePython {
		return `use a Python 3 version, e.g. version = "3.12"`
	}
	return `use a Node major version, e.g. version = "22"`
}

func (v *validator) setup(t *table, kind RuntimeKind) Setup {
	if t == nil {
		if kind == RuntimeNode {
			v.warn("runtime.kind", "node apps usually need a setup step to install dependencies",
				`add [setup] with run = "npm ci" (plus your build command, if any)`)
		}
		return Setup{}
	}
	if kind == RuntimeStatic {
		v.fail("setup", "static apps have no setup step",
			`remove [setup], or use kind = "node" if the app needs a build step`)
	}
	var s Setup
	if run, ok := t.str("run"); ok {
		s.Run = run
		if strings.TrimSpace(run) == "" {
			v.fail("setup.run", "`setup.run` must not be empty", "remove it, or set the command to run")
		}
		v.checkCommand("setup.run", run)
	}
	if requirements, ok := t.str("requirements"); ok {
		s.Requirements = requirements
		v.checkRequirements(requirements, kind)
	}
	t.finish()
	return s
}

func (v *validator) checkRequirements(file string, kind RuntimeKind) {
	const key = "setup.requirements"
	if kind != RuntimePython {
		v.fail(key, "`setup.requirements` is only for python apps", "remove it, or install dependencies with `setup.run`")
		return
	}
	name := path.Base(file)
	if name != "pyproject.toml" && path.Ext(name) != ".txt" {
		v.fail(key, fmt.Sprintf("`setup.requirements` must be a requirements .txt file or pyproject.toml, got %q", file),
			`point it at requirements.txt or pyproject.toml`)
		return
	}
	v.checkFile(key, file)
}

func (v *validator) pkg(t *table) Package {
	if t == nil {
		return Package{}
	}
	var p Package
	p.Exclude, _ = t.strings("exclude")
	t.finish()

	for _, pattern := range p.Exclude {
		if _, err := path.Match(pattern, ""); err != nil {
			v.fail("package.exclude", fmt.Sprintf("`package.exclude` has an invalid pattern %q", pattern),
				"check its brackets and escapes; patterns use * and ? like a shell")
			continue
		}
		v.checkRelPath("package.exclude", pattern)
	}
	return p
}
