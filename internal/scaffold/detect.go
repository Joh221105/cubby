// Package scaffold drafts a cubby.toml for an existing project by looking at
// what's in its folder, so adding an app to Cubby starts from a filled-in,
// commented manifest rather than a blank page.
package scaffold

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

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
	Exclude        []string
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
// app's ID, as in "dev.<author>.<folder>".
func Detect(dir, author string) Draft {
	p := project{dir: dir}
	d := Draft{
		ID:      "dev." + slug(author) + "." + slug(filepath.Base(dir)),
		Name:    p.readmeTitle(),
		Version: "1.0.0",
	}
	if d.Name == "" {
		d.Name = title(filepath.Base(dir))
	}

	switch {
	case p.exists("package.json"):
		p.detectNode(&d)
	case p.pythonRequirements() != "":
		p.detectPython(&d)
	case p.nativeExecutables(&d):
		d.Kind, d.LaunchType = manifest.RuntimeNative, manifest.LaunchWindow
	case p.staticRoot() != "":
		d.Kind, d.LaunchType, d.Root = manifest.RuntimeStatic, manifest.LaunchStaticSite, p.staticRoot()
	default:
		d.Kind, d.LaunchType, d.Run = manifest.RuntimeNative, manifest.LaunchWindow, "MyApp"
		d.Notes = append(d.Notes, "Couldn't tell what kind of app this is; fill in [runtime] and [launch].")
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

func (p project) detectNode(d *Draft) {
	var pkg struct {
		Version         string            `json:"version"`
		Description     string            `json:"description"`
		Scripts         map[string]string `json:"scripts"`
		Engines         map[string]string `json:"engines"`
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	_ = json.Unmarshal(p.read("package.json"), &pkg) // a broken package.json just means fewer guesses
	has := func(dep string) bool { return pkg.Dependencies[dep] != "" || pkg.DevDependencies[dep] != "" }

	d.Kind, d.RuntimeVersion = manifest.RuntimeNode, majorVersion(pkg.Engines["node"], defaultNode)
	if isSemver(pkg.Version) {
		d.Version = pkg.Version
	}
	d.Summary = pkg.Description
	d.SetupRun = npmSetup(p, "", pkg.Scripts["build"] != "")

	switch {
	case has("electron"):
		d.LaunchType, d.Run = manifest.LaunchWindow, "npx electron ."
	case pkg.Scripts["start"] != "":
		d.LaunchType, d.Run = manifest.LaunchWebServer, "npm start"
		// Setup already builds; don't rebuild on every launch.
		if strings.Contains(pkg.Scripts["start"], "build") && pkg.Scripts["serve"] != "" {
			d.Run = "npm run serve"
		}
		d.Env = []EnvVar{{"PORT", "$CUBBY_PORT"}}
		d.Notes = append(d.Notes, "Guessed the server reads its port from PORT; check [launch].env.")
	case has("vite"):
		d.LaunchType, d.Run = manifest.LaunchWebServer, "npm run preview -- --port $CUBBY_PORT --strictPort"
	default:
		d.LaunchType, d.Run = manifest.LaunchCLI, "node index.js"
		d.Notes = append(d.Notes, "No start script found; check [launch].run.")
	}
}

func (p project) detectPython(d *Draft) {
	req := p.pythonRequirements()
	d.Kind, d.RuntimeVersion, d.Requirements = manifest.RuntimePython, defaultPython, req
	d.Notes = append(d.Notes, "Python version "+defaultPython+" is a guess; check [runtime].version.")
	deps := strings.ToLower(string(p.read(req)))
	codeDir := filepath.ToSlash(filepath.Dir(req)) // where the app's code probably lives
	cd := ""
	if codeDir != "." {
		cd = "cd " + codeDir + " && "
	}

	switch {
	case strings.Contains(deps, "streamlit"):
		d.LaunchType, d.Run = manifest.LaunchWebServer, cd+"streamlit run app.py --server.port $CUBBY_PORT --server.headless true"
	case strings.Contains(deps, "uvicorn") || strings.Contains(deps, "fastapi"):
		d.LaunchType, d.Run = manifest.LaunchWebServer, cd+"python -m uvicorn "+p.asgiModule(codeDir)+":app --port $CUBBY_PORT"
	case strings.Contains(deps, "flask"):
		d.LaunchType, d.Run = manifest.LaunchWebServer, cd+"flask run --port $CUBBY_PORT"
	default:
		d.LaunchType, d.Run = manifest.LaunchCLI, cd+"python main.py"
		d.Notes = append(d.Notes, "Couldn't find a web framework; check [launch].run.")
	}

	// A Node frontend next to the Python code needs Node to build.
	for _, front := range []string{"frontend", "web", "ui", "client"} {
		if p.exists(front + "/package.json") {
			d.NodeTool = defaultNode
			d.SetupRun = npmSetup(p, front, true)
			break
		}
	}
}

// npmSetup is the setup command for the npm project in sub ("" for the root).
func npmSetup(p project, sub string, build bool) string {
	cmd := "npm install"
	if p.exists(filepath.Join(sub, "package-lock.json")) {
		cmd = "npm ci"
	}
	if build {
		cmd += " && npm run build"
	}
	if sub != "" {
		cmd = "cd " + sub + " && " + cmd
	}
	return cmd
}

// nativeExecutables fills in per-platform targets for a .app bundle or .exe
// at the project's root, and reports whether it found any.
func (p project) nativeExecutables(d *Draft) bool {
	entries, _ := os.ReadDir(p.dir) // unreadable means nothing found
	for _, e := range entries {
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".app":
			d.MacOSRun = e.Name()
		case ".exe":
			d.WindowsRun = e.Name()
		}
	}
	return d.MacOSRun != "" || d.WindowsRun != ""
}

// staticRoot is the folder holding index.html, for plain HTML projects.
func (p project) staticRoot() string {
	for _, root := range []string{".", "public", "site", "docs", "www"} {
		if p.exists(filepath.Join(root, "index.html")) {
			return root
		}
	}
	return ""
}

// pythonRequirements finds the dependency file, at the root or one level down.
func (p project) pythonRequirements() string {
	for _, dir := range []string{".", "backend", "server", "api", "app"} {
		for _, name := range []string{"requirements.txt", "pyproject.toml"} {
			if path := filepath.ToSlash(filepath.Join(dir, name)); p.exists(path) {
				return path
			}
		}
	}
	return ""
}

// asgiModule guesses the module holding the ASGI app ("app.main" or "main").
func (p project) asgiModule(codeDir string) string {
	if p.exists(filepath.Join(codeDir, "app", "main.py")) {
		return "app.main"
	}
	return "main"
}

var heading = regexp.MustCompile(`^#\s+(.+?)\s*$`)

// readmeTitle is the README's first heading, which usually names the app.
func (p project) readmeTitle() string {
	scanner := bufio.NewScanner(strings.NewReader(string(p.read("README.md"))))
	for scanner.Scan() {
		if m := heading.FindStringSubmatch(scanner.Text()); m != nil {
			return m[1]
		}
	}
	return ""
}

type project struct {
	dir string
}

func (p project) exists(rel string) bool {
	_, err := os.Stat(filepath.Join(p.dir, filepath.FromSlash(rel)))
	return err == nil
}

func (p project) read(rel string) []byte {
	data, _ := os.ReadFile(filepath.Join(p.dir, filepath.FromSlash(rel))) // missing files read as empty
	return data
}

var versionDigits = regexp.MustCompile(`\d+`)

// majorVersion pulls the major version out of a range such as ">=24" or
// "^20.11", falling back to def.
func majorVersion(spec, def string) string {
	if m := versionDigits.FindString(spec); m != "" {
		return m
	}
	return def
}

var semverPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$`)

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
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}
