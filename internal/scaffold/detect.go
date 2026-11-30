// Package scaffold drafts a cubby.toml for an existing project by looking at
// what's in its folder, so adding an app to Cubby starts from a filled-in,
// commented manifest rather than a blank page.
package scaffold

import (
	"cmp"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Joh221105/cubby/internal/manifest"
)

// Draft is a guessed manifest plus notes on what the author should check.
type Draft struct {
	ID             string
	Name           string
	Version        string
	Summary        string
	Kind           manifest.RuntimeKind
	RuntimeVersion string
	NodeTool       string // Node major version for a Python app's frontend
	Requirements   string
	SetupRun       string
	LaunchType     manifest.LaunchType
	Run            string
	Root           string
	MacOSRun       string // native apps: per-platform executables
	WindowsRun     string
	Env            []EnvVar
	Port           string // set when the app always listens on one port
	Exclude        []string
	// Missing lists the settings Detect had no answer for. They're left out
	// of the rendered manifest, so it doesn't validate until they're added.
	Missing []string
	// VersionGuessed and RunGuessed mark values that are only a default, and
	// NotOneApp says why the project may not be a single app to launch.
	VersionGuessed bool
	RunGuessed     bool
	NotOneApp      string
	RunFrom        string // the file the launch command follows, if a run file
	// Notes are guesses worth checking, shown to the author after writing.
	Notes []string
}

// EnvVar is one [launch].env entry.
type EnvVar struct {
	Name, Value string
}

// Defaults when a project doesn't say which version it needs.
const (
	defaultNode   = "24"
	defaultPython = "3.12"
)

// Detect drafts a manifest for the project in dir. author becomes part of the
// app's ID, as in "dev.<author>.<folder>". It only reads files, and only a
// bounded number of them.
func Detect(dir, author string) Draft {
	return DetectWith(dir, author, AllRules)
}

// DetectWith is Detect with only some of its rules, for measuring them.
func DetectWith(dir, author string, rules Rules) Draft {
	p := openProject(dir, rules)
	defer p.close()
	return p.draft(filepath.Base(dir), author)
}

func (p *project) draft(folder, author string) Draft {
	d := Draft{
		ID:      "dev." + slug(author) + "." + slug(folder),
		Name:    p.readmeTitle(),
		Version: "1.0.0",
	}
	if d.Name == "" {
		d.Name = cmp.Or(title(folder), "My App")
	}
	p.detectApp(&d)
	if p.rules.has(RuleNotOneApp) {
		p.flagNotOneApp(&d)
	}

	for _, dir := range []string{"dist", "build", "data", "frontend/dist"} {
		if p.exists(dir) && dir != d.Root {
			d.Exclude = append(d.Exclude, dir)
		}
	}
	if p.exists("data") {
		d.Notes = append(d.Notes, "data/ is excluded, so your local data isn't copied; apps should keep data in $CUBBY_DATA_DIR (see [launch].env).")
	}
	return d
}

func (p *project) detectApp(d *Draft) {
	if p.rules.has(RuleRunFilesFirst) && p.followRunFile(d) {
		return
	}
	before := *d
	p.guessApp(d)
	// Run files are often out of date or about something else, so they're
	// only followed when the code doesn't say.
	if len(d.Missing) > 0 || d.RunGuessed {
		guess := *d
		if *d = before; !p.followRunFile(d) {
			*d = guess
		}
	}
}

func (p *project) followRunFile(d *Draft) bool {
	h, from, ok := p.runFileHint()
	if !ok || !p.launchHint(d, h) || d.Run == "" || d.RunGuessed {
		return false
	}
	d.RunFrom = from
	d.Notes = append(d.Notes, "The launch command follows "+from+", changed to use Cubby's port.")
	return true
}

func (p *project) guessApp(d *Draft) {
	entry, hasEntry := pyEntry{}, false
	if p.rules.has(RuleImports) {
		entry, hasEntry = p.pythonEntry()
	}
	req := p.pythonRequirements()
	nodeDir, hasNode := p.nodeDir()
	if hasNode && hasEntry && p.rules.has(RuleHiddenPython) {
		hasNode = p.nodeFirst(nodeDir, entry)
	}
	switch {
	case hasNode:
		p.detectNode(d, nodeDir)
	case req != "" || hasEntry:
		p.detectPython(d, entry, hasEntry)
	case p.nativeExecutables(d):
		d.Kind, d.LaunchType = manifest.RuntimeNative, manifest.LaunchWindow
	case p.staticRoot() != "":
		d.Kind, d.LaunchType, d.Root = manifest.RuntimeStatic, manifest.LaunchStaticSite, p.staticRoot()
	default:
		d.Notes = append(d.Notes, "Couldn't tell what kind of app this is; fill in [runtime] and [launch].")
		if p.rules.has(RuleNoPlaceholder) {
			d.Missing = []string{"runtime.kind", "launch.type", "launch.run"}
			return
		}
		d.Kind, d.LaunchType, d.Run = manifest.RuntimeNative, manifest.LaunchWindow, "MyApp"
		d.Missing = []string{"launch.run"}
	}
}

// nodeFirst decides between a Node package and a Python app in one project. A
// package in a subfolder is usually the Python app's frontend, and one with no
// server or site of its own only holds tools, such as a formatter.
func (p *project) nodeFirst(dir string, entry pyEntry) bool {
	return dir == "." && p.packageJSON(dir).isWeb() && entry.file.depth > 0
}

// launchHint drafts the launch a run file describes.
func (p *project) launchHint(d *Draft, h startHint) bool {
	if h.launcher == "npm" {
		if !safePath(h.dir) && h.dir != "." {
			return false
		}
		p.detectNode(d, h.dir)
		return d.Run != ""
	}
	if !safePath(h.file) {
		return false
	}
	if h.launcher == "node" {
		dir := p.packageDir(h.file)
		pkg := p.packageJSON(dir)
		d.Kind, d.RuntimeVersion = manifest.RuntimeNode, majorVersion(pkg.Engines["node"], defaultNode)
		sub := dir
		if dir == "." {
			sub = ""
		}
		d.Summary, d.SetupRun = pkg.Description, npmSetup(p, sub, pkg.Scripts["build"] != "")
		p.launchNodeFile(d, dir, pkg, h.file)
		if sub != "" {
			d.Run = "cd " + shellPath(sub) + " && " + d.Run
		}
		return true
	}
	f := parsePython(h.file, p.read(h.file))
	e := pyEntry{file: f}
	switch h.launcher {
	case "streamlit", "gradio", "django":
		e.framework = h.launcher
	case "asgi", "wsgi":
		e.framework = map[string]string{"asgi": "fastapi", "wsgi": "flask"}[h.launcher]
		if h.attr != "" {
			e.file.app[e.framework] = appObject{name: h.attr, factory: h.factory}
		}
		e.base, e.module = h.dir, h.module
	case "python":
		// Started as a script, it may still be an app Cubby can give a port.
		for _, fw := range frameworks {
			e.framework = fw
			if (f.imports[fw] || f.app[fw].name != "") && fw != "django" && (fw == "streamlit" || e.starts()) {
				break
			}
			e.framework = ""
		}
	}
	p.pythonBase(d, h.file)
	return p.launchPython(d, e)
}

// packageDir is the nearest folder at or above file with a package.json.
func (p *project) packageDir(file string) string {
	dir := path.Dir(file)
	for dir != "." && !p.set[path.Join(dir, "package.json")] {
		dir = path.Dir(dir)
	}
	return dir
}

// pythonBase fills in what any Python app needs, for the app in file, or for
// the whole project when file is "".
func (p *project) pythonBase(d *Draft, file string) {
	d.Kind, d.Requirements = manifest.RuntimePython, p.pythonRequirements()
	if file != "" {
		d.Requirements = p.requirementsFor(file)
	}
	version, sure := p.pythonVersion(d.Requirements)
	d.RuntimeVersion = version
	if !sure {
		d.VersionGuessed = true
		d.Notes = append(d.Notes, "Python version "+version+" is a guess; check [runtime].version.")
	}
	// A Node frontend next to the Python code needs Node to build.
	fronts := []string{"frontend", "web", "ui", "client"}
	if p.rules.has(RuleHiddenPython) && p.packageJSON(".").Scripts["build"] != "" {
		fronts = []string{""}
	}
	for _, front := range fronts {
		if p.set[path.Join(front, "package.json")] {
			d.NodeTool = defaultNode
			d.SetupRun = npmSetup(p, front, true)
			break
		}
	}
}

func (p *project) detectPython(d *Draft, entry pyEntry, hasEntry bool) {
	if hasEntry {
		p.pythonBase(d, entry.file.path)
		if p.launchPython(d, entry) {
			return
		}
		p.missingRun(d)
		return
	}
	p.pythonBase(d, "")
	deps := strings.ToLower(string(p.read(d.Requirements)))
	codeDir := path.Dir(d.Requirements) // where the app's code probably lives
	cd := ""
	if codeDir != "." {
		cd = "cd " + shellPath(codeDir) + " && "
	}

	switch {
	case strings.Contains(deps, "streamlit"):
		d.LaunchType, d.Run = manifest.LaunchWebServer, cd+"streamlit run app.py --server.port $CUBBY_PORT --server.headless true"
		p.requireTarget(d, path.Join(codeDir, "app.py"))
	case strings.Contains(deps, "uvicorn") || strings.Contains(deps, "fastapi"):
		module := p.asgiModule(codeDir)
		d.LaunchType, d.Run = manifest.LaunchWebServer, cd+"python -m uvicorn "+module+":app --port $CUBBY_PORT"
		p.requireTarget(d, path.Join(codeDir, strings.ReplaceAll(module, ".", "/")+".py"))
	case strings.Contains(deps, "flask"):
		d.LaunchType, d.Run = manifest.LaunchWebServer, cd+"flask run --port $CUBBY_PORT"
		p.requireTarget(d, path.Join(codeDir, "app.py"), path.Join(codeDir, "wsgi.py"))
	case p.rules.has(RuleDjango) && p.set[path.Join(codeDir, "manage.py")]:
		p.launchPython(d, pyEntry{framework: "django", file: pyFile{path: path.Join(codeDir, "manage.py")}})
	case p.rules.has(RuleGradio) && strings.Contains(deps, "gradio"):
		p.launchPython(d, pyEntry{framework: "gradio", file: pyFile{path: path.Join(codeDir, "app.py")}})
		p.requireTarget(d, path.Join(codeDir, "app.py"))
	default:
		d.LaunchType, d.Run = manifest.LaunchCLI, cd+"python main.py"
		d.RunGuessed = true
		d.Notes = append(d.Notes, "Couldn't find a web framework; check [launch].run.")
		p.requireTarget(d, path.Join(codeDir, "main.py"))
	}
}

// requireTarget leaves the launch command out of the draft when none of the
// files it would start is in the project.
func (p *project) requireTarget(d *Draft, files ...string) {
	if p.rules.has(RuleNoPlaceholder) && !slices.ContainsFunc(files, func(f string) bool { return p.set[f] }) {
		p.missingRun(d)
	}
}

// missingRun marks the launch as the author's to fill in.
func (p *project) missingRun(d *Draft) {
	if !p.rules.has(RuleNoPlaceholder) {
		return
	}
	d.LaunchType, d.Run, d.Env, d.Port, d.RunGuessed = "", "", nil, "", false
	d.Missing = []string{"launch.type", "launch.run"}
	d.Notes = append(d.Notes, "Couldn't tell which file starts the app; fill in [launch].")
}

// nativeExecutables fills in per-platform targets for a .app bundle or .exe
// at the project's root, and reports whether it found any.
func (p *project) nativeExecutables(d *Draft) bool {
	for _, name := range p.top {
		switch strings.ToLower(path.Ext(name)) {
		case ".app":
			d.MacOSRun = name
		case ".exe":
			d.WindowsRun = name
		}
	}
	return d.MacOSRun != "" || d.WindowsRun != ""
}

// staticRoot is the folder holding index.html, for plain HTML projects.
func (p *project) staticRoot() string {
	for _, root := range []string{".", "public", "site", "docs", "www"} {
		if p.exists(path.Join(root, "index.html")) {
			return root
		}
	}
	if p.rules.has(RuleSubfolders) && !slices.ContainsFunc(p.files, otherSource.MatchString) {
		for _, f := range p.files {
			dir := path.Dir(f)
			if path.Base(f) == "index.html" && strings.Count(f, "/") <= 2 && safePath(dir) {
				return dir
			}
		}
	}
	return ""
}

// otherSource is code in a language Cubby has no runtime for. A page in such a
// project is probably served by it.
var otherSource = regexp.MustCompile(`(?i)\.(go|rs|java|kt|cs|php|rb|swift|dart|c|cc|cpp|ex|exs|scala|lua|gd)$`)

// codeDirs are where a backend usually lives.
var codeDirs = []string{"backend", "server", "api", "app"}

// pythonRequirements finds the project's dependency file: at the root, in a
// folder a backend usually lives in, or else the shallowest there is.
func (p *project) pythonRequirements() string {
	for _, dir := range slices.Concat([]string{"."}, codeDirs) {
		for _, name := range []string{"requirements.txt", "pyproject.toml"} {
			if f := path.Join(dir, name); p.set[f] {
				return f
			}
		}
	}
	if p.rules.has(RuleSubfolders) {
		for _, f := range p.files {
			if base := path.Base(f); (base == "requirements.txt" || base == "pyproject.toml") && strings.Count(f, "/") <= 2 && safePath(f) && !notAppPy.MatchString(f) {
				return f
			}
		}
	}
	return ""
}

// asgiModule guesses the module holding the ASGI app ("app.main" or "main").
func (p *project) asgiModule(codeDir string) string {
	if p.exists(path.Join(codeDir, "app", "main.py")) {
		return "app.main"
	}
	return "main"
}

var heading = regexp.MustCompile(`^#\s+(.+?)\s*$`)

// readmeTitle is the README's first heading, which usually names the app.
func (p *project) readmeTitle() string {
	if name := p.readmeName(); strings.EqualFold(name, "README.md") {
		for line := range strings.Lines(string(p.read(name))) {
			if m := heading.FindStringSubmatch(strings.TrimRight(line, "\r\n")); m != nil {
				return plainText(m[1])
			}
		}
	}
	return ""
}

// readmeName is the README at the project's root.
func (p *project) readmeName() string {
	for _, want := range []string{"README.md", "README.markdown", "README.rst", "README.txt", "README"} {
		for _, name := range p.top {
			if strings.EqualFold(name, want) && p.set[name] {
				return name
			}
		}
	}
	return ""
}

// plainText drops what can't be in a TOML string or comment.
func plainText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if r == utf8.RuneError || unicode.IsControl(r) {
			return -1
		}
		return r
	}, s))
}

var versionDigits = regexp.MustCompile(`\d+`)

// majorVersion pulls the major version out of a range such as ">=24" or
// "^20.11", falling back to def.
func majorVersion(spec, def string) string {
	if m := versionDigits.FindString(spec); m != "" && m[0] != '0' && len(m) < 4 {
		return m
	}
	return def
}

var semverPattern = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

func isSemver(v string) bool {
	return semverPattern.MatchString(v)
}

// slug turns a name into a reverse-DNS segment: "My App!" becomes "my-app".
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			if b.Len() == 0 && unicode.IsDigit(r) {
				b.WriteString("app")
			}
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.TrimSuffix(b.String(), "-")
	if out == "" {
		return "app"
	}
	return out
}

// title turns a folder name into a display name: "habit-tracker" becomes
// "Habit Tracker".
func title(s string) string {
	words := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
	for i, w := range words {
		first, n := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(first)) + w[n:]
	}
	return plainText(strings.Join(words, " "))
}
