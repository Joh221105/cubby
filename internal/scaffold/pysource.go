package scaffold

import (
	"path"
	"regexp"
	"strings"
)

// pyFile is what Detect takes from one Python source file. It is read as
// text: never imported, parsed by Python, or run.
type pyFile struct {
	path       string
	depth      int
	imports    map[string]bool // top-level modules, lower case
	modules    []string        // absolute dotted imports, as written
	relative   int             // the most leading dots in a relative import
	app        map[string]appObject
	launches   bool // calls .launch(), as Gradio apps do
	runsServer bool // calls uvicorn.run(), app.run(), or the like
	mainGuard  bool
	fixedPort  string // a port written into the code, e.g. server_port=7860
}

// appObject is where a file puts its FastAPI or Flask app.
type appObject struct {
	name    string
	factory bool // name is a function that makes the app
	local   bool // made by calling a function, such as create_app()
}

var (
	pyImport   = regexp.MustCompile(`(?m)^[ \t]*(?:from[ \t]+(\.*)([\w.]*)[ \t]+import\b|import[ \t]+([^\n]+))`)
	pyApp      = regexp.MustCompile(`(?m)^(\w+)[ \t]*(?::[^=\n]+)?=[ \t]*(?:\w+\.)?(FastAPI|Flask)\(`)
	pyMadeApp  = regexp.MustCompile(`(?m)^(\w+)[ \t]*(?::[^=\n]+)?=[ \t]*(?:\w+\.)?((?:create|make|get|build|init)_(?:\w+_)?app(?:lication)?)\(`)
	pyFactory  = regexp.MustCompile(`(?m)^def[ \t]+((?:create|make|get|build|init)_(?:\w+_)?app(?:lication)?)\([^\n]*\n(?:(?:[ \t][^\n]*|[ \t]*|\)[^\n]*)\n)*?[ \t]+(?:return[ \t]+)?(?:\w+[ \t]*(?::[^=\n]+)?=[ \t]*)?(?:\w+\.)?(FastAPI|Flask)\(`)
	pyLaunch   = regexp.MustCompile(`\.launch\(`)
	pyRun      = regexp.MustCompile(`\b(?:uvicorn|hypercorn)\.run\(|\b(?:app|application|socketio|server)\.run\(|\bserve\(|\brun_simple\(`)
	pyMain     = regexp.MustCompile(`(?m)^if[ \t]+__name__[ \t]*==`)
	pyPort     = regexp.MustCompile(`\bserver_port[ \t]*=[ \t]*(\d{4,5})\b`)
	pyIdent    = regexp.MustCompile(`^[A-Za-z_]\w*$`)
	frameworks = []string{"streamlit", "gradio", "django", "fastapi", "flask"}
)

// parsePython reads one file's imports and the shape of its app.
func parsePython(rel string, src []byte) pyFile {
	code := pyCode(string(src))
	f := pyFile{path: rel, depth: strings.Count(rel, "/"), imports: make(map[string]bool), app: make(map[string]appObject)}
	for _, m := range pyImport.FindAllStringSubmatch(code, -1) {
		switch {
		case m[1] != "":
			f.relative = max(f.relative, len(m[1]))
		case m[2] != "":
			f.addModule(m[2])
		default:
			for item := range strings.SplitSeq(m[3], ",") {
				if fields := strings.Fields(item); len(fields) > 0 {
					f.addModule(strings.Trim(fields[0], "();"))
				}
			}
		}
	}
	if strings.Contains(code, "FastAPI(") || strings.Contains(code, "Flask(") {
		for _, m := range pyFactory.FindAllStringSubmatch(code, -1) {
			f.app[strings.ToLower(m[2])] = appObject{name: m[1], factory: true}
		}
	}
	if m := pyMadeApp.FindStringSubmatch(code); m != nil {
		made := appObject{name: m[1], local: true}
		for _, fw := range []string{"fastapi", "flask"} {
			if f.app[fw].name == m[2] {
				f.app[fw] = made
			}
		}
		f.app[""] = made
	}
	for _, m := range pyApp.FindAllStringSubmatch(code, -1) {
		if fw := strings.ToLower(m[2]); f.app[fw].name == "" || f.app[fw].factory {
			f.app[fw] = appObject{name: m[1]}
		}
	}
	f.launches = pyLaunch.MatchString(code)
	f.runsServer = pyRun.MatchString(code)
	f.mainGuard = pyMain.MatchString(code)
	if m := pyPort.FindStringSubmatch(code); m != nil {
		f.fixedPort = m[1]
	}
	return f
}

func (f *pyFile) addModule(dotted string) {
	if !moduleName.MatchString(dotted) {
		return
	}
	f.modules = append(f.modules, dotted)
	top, _, _ := strings.Cut(dotted, ".")
	f.imports[strings.ToLower(top)] = true
}

// pyCode blanks out comments and triple-quoted strings, so neither can pass
// for code. What's written in them is ignored.
func pyCode(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	for i := 0; i < len(src); {
		switch c := src[i]; c {
		case '#':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case '"', '\'':
			triple := strings.Repeat(string(c), 3)
			if strings.HasPrefix(src[i:], triple) {
				end := closeTriple(src, i+3, triple)
				b.WriteString(`""`)
				b.WriteString(strings.Repeat("\n", strings.Count(src[i:end], "\n")))
				i = end
				continue
			}
			start := i
			for i++; i < len(src) && src[i] != c && src[i] != '\n'; i++ {
				if src[i] == '\\' && i+1 < len(src) && src[i+1] != '\n' {
					i++
				}
			}
			if i < len(src) && src[i] == c {
				i++
			}
			b.WriteString(src[start:i])
		case '\r':
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

func closeTriple(src string, i int, quote string) int {
	for i < len(src) {
		if src[i] == '\\' {
			i += 2
			continue
		}
		if strings.HasPrefix(src[i:], quote) {
			return i + 3
		}
		i++
	}
	return len(src)
}

var moduleName = regexp.MustCompile(`^[A-Za-z_]\w*(\.[A-Za-z_]\w*)*$`)

// importBase is the folder f's own imports are found from, which is where it
// has to be started. "from app.db import x" in backend/app/main.py means
// backend.
func (p *project) importBase(f pyFile) string {
	dir := path.Dir(f.path)
	// Files in a package start from above it, and relative imports need that.
	base := dir
	for range f.relative {
		base = path.Dir(base)
	}
	for base != "." && p.set[path.Join(base, "__init__.py")] {
		base = path.Dir(base)
	}
	best, most := base, p.resolves(f, base)
	for at := dir; ; at = path.Dir(at) {
		if n := p.resolves(f, at); n > most {
			best, most = at, n
		}
		if at == "." {
			return best
		}
	}
}

// resolves counts the modules f imports that are in folder dir.
func (p *project) resolves(f pyFile, dir string) int {
	n := 0
	for _, m := range f.modules {
		rel := path.Join(dir, strings.ReplaceAll(m, ".", "/"))
		top, _, _ := strings.Cut(m, ".")
		first := path.Join(dir, top)
		if p.set[rel+".py"] || p.set[first+".py"] || p.set[first+"/__init__.py"] || (top != m && p.dirs[rel]) {
			n++
		}
	}
	return n
}

// dotted is f's module name when started from base.
func dotted(file, base string) (string, bool) {
	rel := file
	if base != "." {
		rel = strings.TrimPrefix(file, base+"/")
	}
	rel = strings.TrimSuffix(strings.TrimSuffix(rel, ".py"), "/__init__")
	mod := strings.ReplaceAll(rel, "/", ".")
	return mod, moduleName.MatchString(mod)
}
