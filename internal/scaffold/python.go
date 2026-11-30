package scaffold

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Joh221105/cubby/internal/manifest"
)

// pyEntry is a Python app Detect could launch: a file and the framework it's
// launched with. framework is "" for a plain script.
type pyEntry struct {
	framework string
	file      pyFile
	// Where to start it from and as what module, when a run file says so.
	base, module string
}

var (
	// Folders and files that hold tests, samples, or tooling, not the app.
	notAppPy   = regexp.MustCompile(`(^|/)(tests?|testing|docs?|examples?|samples?|migrations|notebooks|scripts|tools|benchmarks?)/|(^|/)(test_[^/]*|[^/]*_test|conftest|setup|noxfile|fabfile)\.py$`)
	entryNames = []string{"app", "main", "streamlit_app", "server", "run", "wsgi", "asgi", "home", "demo", "webui", "index", "api"}
)

const (
	maxPyDepth = 4
	maxPyFiles = 400 // shallowest first
)

// pythonFiles reads the files that could be the app's entry, shallowest first.
func (p *project) pythonFiles() []pyFile {
	if p.py != nil {
		return p.py
	}
	p.py = []pyFile{}
	for _, f := range p.files {
		if !strings.HasSuffix(f, ".py") || f == "__init__.py" || strings.Count(f, "/") > maxPyDepth || notAppPy.MatchString(f) || !p.inScope(f) {
			continue
		}
		if len(p.py) == maxPyFiles {
			break
		}
		p.py = append(p.py, parsePython(f, p.read(f)))
	}
	return p.py
}

// inScope leaves out subfolders the original detector didn't look in, unless
// RuleSubfolders is on.
func (p *project) inScope(f string) bool {
	top, _, nested := strings.Cut(f, "/")
	return !nested || p.rules.has(RuleSubfolders) || slices.Contains(codeDirs, top) || path.Dir(p.pythonRequirements()) == top
}

// pythonEntry is the file to launch, going by what the source imports.
func (p *project) pythonEntry() (pyEntry, bool) {
	var all []pyEntry
	for _, fw := range frameworks {
		if e, ok := p.frameworkEntry(fw); ok {
			all = append(all, e)
		}
	}
	if len(all) == 0 {
		return pyEntry{}, false
	}
	// The shallowest file that clearly starts something, then the usual order.
	return slices.MinFunc(all, func(a, b pyEntry) int {
		return cmp.Or(cmp.Compare(bool2int(!a.starts()), bool2int(!b.starts())), cmp.Compare(a.file.depth, b.file.depth))
	}), true
}

// starts reports whether the file does what its framework's entry does,
// rather than only importing from it.
func (e pyEntry) starts() bool {
	switch e.framework {
	case "fastapi", "flask":
		app := e.file.app[e.framework]
		return app.name != "" && !app.factory
	case "gradio":
		return e.file.launches
	}
	return true
}

func (p *project) frameworkEntry(fw string) (pyEntry, bool) {
	if (fw == "django" && !p.rules.has(RuleDjango)) || (fw == "gradio" && !p.rules.has(RuleGradio)) {
		return pyEntry{}, false
	}
	var pool []pyEntry
	hasFactory := slices.ContainsFunc(p.pythonFiles(), func(f pyFile) bool { return f.app[fw].factory })
	for _, f := range p.pythonFiles() {
		if fw == "django" {
			if path.Base(f.path) == "manage.py" && f.imports["django"] {
				pool = append(pool, pyEntry{framework: fw, file: f})
			}
			continue
		}
		// A file such as wsgi.py that calls another's create_app().
		if made := f.app[""]; hasFactory && made.name != "" && f.app[fw].name == "" {
			f.app = map[string]appObject{fw: made}
		}
		if f.imports[fw] || f.app[fw].name != "" {
			pool = append(pool, pyEntry{framework: fw, file: f})
		}
	}
	if len(pool) == 0 {
		return pyEntry{}, false
	}
	return slices.MinFunc(pool, func(a, b pyEntry) int {
		return cmp.Or(
			cmp.Compare(bool2int(!a.starts()), bool2int(!b.starts())),
			cmp.Compare(bool2int(inPages(a.file.path)), bool2int(inPages(b.file.path))),
			cmp.Compare(a.file.depth, b.file.depth),
			cmp.Compare(nameRank(a.file.path), nameRank(b.file.path)),
			strings.Compare(a.file.path, b.file.path),
		)
	}), true
}

// inPages reports whether a file is one page of a multipage Streamlit app.
func inPages(f string) bool { return strings.Contains("/"+f, "/pages/") }

func nameRank(f string) int {
	name := strings.ToLower(strings.TrimSuffix(path.Base(f), ".py"))
	if i := slices.Index(entryNames, name); i >= 0 {
		return i
	}
	return len(entryNames)
}

func bool2int(b bool) int {
	if b {
		return 1
	}
	return 0
}

// launchPython fills in the launch command for e.
func (p *project) launchPython(d *Draft, e pyEntry) bool {
	file := e.file.path
	if !safePath(file) {
		d.Notes = append(d.Notes, "The app's file has an unusual name, so its launch command wasn't drafted.")
		return false
	}
	// Run from the folder with the dependencies, where relative paths to data
	// files usually start.
	dir := "."
	if req := p.requirementsFor(file); req != "" && path.Dir(req) != "." && strings.HasPrefix(file, path.Dir(req)+"/") {
		dir = path.Dir(req)
	}
	run := func(dir, command string) {
		if dir != "." {
			command = "cd " + shellPath(dir) + " && " + command
		}
		d.Run = command
	}
	d.LaunchType = manifest.LaunchWebServer
	switch e.framework {
	case "streamlit":
		run(dir, "streamlit run "+shellPath(within(file, dir))+" --server.port $CUBBY_PORT --server.address localhost --server.headless true")
	case "gradio":
		run(dir, "python "+shellPath(within(file, dir)))
		if e.file.fixedPort != "" {
			d.Port = e.file.fixedPort
			d.Notes = append(d.Notes, file+" always listens on port "+d.Port+"; check [launch].port.")
		} else {
			d.Env = []EnvVar{{"GRADIO_SERVER_PORT", "$CUBBY_PORT"}, {"GRADIO_SERVER_NAME", "127.0.0.1"}}
		}
	case "django":
		run(path.Dir(file), "python manage.py runserver localhost:$CUBBY_PORT --noreload")
		d.Notes = append(d.Notes, "Django may need its database first: check whether setup should run `python manage.py migrate`, and keep the database in $CUBBY_DATA_DIR.")
	case "fastapi", "flask":
		app := e.file.app[e.framework]
		if app.name == "" {
			app = e.file.app[""]
		}
		base, mod, ok := e.base, e.module, e.module != ""
		if !ok {
			base = p.importBase(e.file)
			mod, ok = dotted(file, base)
		}
		if !ok {
			base = path.Dir(file)
			if mod, ok = dotted(file, base); !ok {
				d.Notes = append(d.Notes, "The app's file isn't a Python module name, so its launch command wasn't drafted.")
				return false
			}
		}
		if e.framework == "flask" {
			target := mod
			if app.name != "" && app.name != "app" && app.name != "application" && !app.factory {
				target += ":" + app.name
			}
			run(base, "flask --app "+target+" run --port $CUBBY_PORT")
			break
		}
		command := "python -m uvicorn " + mod + ":" + cmp.Or(app.name, "app")
		if app.factory {
			command += " --factory"
		}
		run(base, command+" --port $CUBBY_PORT")
		if app.name == "" {
			d.Notes = append(d.Notes, "Couldn't see what "+file+" calls its app; check the name after the colon in [launch].run.")
		}
	default:
		d.LaunchType = manifest.LaunchCLI
		run(dir, "python "+shellPath(within(file, dir)))
		d.RunGuessed = true
		d.Notes = append(d.Notes, "Couldn't find a web framework; check [launch].run.")
	}
	return true
}

// within is file as seen from dir, one of its ancestors.
func within(file, dir string) string {
	if dir == "." {
		return file
	}
	return strings.TrimPrefix(file, dir+"/")
}

// requirementsFor is the dependency list that covers file: the nearest one at
// or above its folder, or the one the project keeps elsewhere.
func (p *project) requirementsFor(file string) string {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if req := p.requirementsIn(dir); req != "" {
			return req
		}
		if dir == "." {
			return p.pythonRequirements()
		}
	}
}

func (p *project) requirementsIn(dir string) string {
	for _, name := range []string{"requirements.txt", "pyproject.toml"} {
		if f := path.Join(dir, name); p.set[f] && safePath(f) {
			return f
		}
	}
	return ""
}

// Only plain paths go into a command. Anything else in a file name could mean
// something to a shell.
var plainPath = regexp.MustCompile(`^[\pL\pN_][\pL\pN_.+-]*( [\pL\pN_][\pL\pN_.+-]*)*(/[\pL\pN_.][\pL\pN_.+-]*( [\pL\pN_][\pL\pN_.+-]*)*)*$`)

func safePath(rel string) bool { return plainPath.MatchString(rel) }

func shellPath(rel string) string {
	if strings.Contains(rel, " ") {
		return `"` + rel + `"`
	}
	return rel
}
