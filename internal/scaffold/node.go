package scaffold

import (
	"bytes"
	"cmp"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Joh221105/cubby/internal/manifest"
)

type packageJSON struct {
	Version         string            `json:"version"`
	Description     string            `json:"description"`
	Main            string            `json:"main"`
	Module          string            `json:"module"`
	Types           string            `json:"types"`
	Exports         json.RawMessage   `json:"exports"`
	Private         bool              `json:"private"`
	Scripts         map[string]string `json:"scripts"`
	Engines         map[string]string `json:"engines"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

func (p *project) packageJSON(dir string) packageJSON {
	var pkg packageJSON
	data := bytes.TrimPrefix(p.read(path.Join(dir, "package.json")), []byte("\xef\xbb\xbf"))
	_ = json.Unmarshal(data, &pkg) // a broken package.json just means fewer guesses
	return pkg
}

func (pkg packageJSON) has(dep string) bool {
	return pkg.Dependencies[dep] != "" || pkg.DevDependencies[dep] != ""
}

func (pkg packageJSON) hasAny(deps []string) bool { return slices.ContainsFunc(deps, pkg.has) }

var (
	jsServers = []string{"express", "fastify", "koa", "hono", "@nestjs/core", "@hapi/hapi", "polka", "restify"}
	jsSites   = []string{"next", "vite", "react-scripts", "astro", "nuxt", "@sveltejs/kit", "@remix-run/node", "gatsby", "parcel", "@angular/core", "@vue/cli-service"}
)

// isWeb reports whether the package says it serves something.
func (pkg packageJSON) isWeb() bool {
	return pkg.has("electron") || pkg.hasAny(jsServers) || pkg.hasAny(jsSites)
}

func (pkg packageJSON) starts() bool {
	return pkg.isWeb() || pkg.Scripts["start"] != "" || pkg.Scripts["dev"] != ""
}

// nodeDir is the folder of the package to launch: the root's, or the best one
// in a subfolder when the root's does nothing itself.
func (p *project) nodeDir() (string, bool) {
	root := p.set["package.json"]
	if !p.rules.has(RuleSubfolders) || (root && p.packageJSON(".").starts()) {
		return ".", root
	}
	best, bestKey := "", 0
	for _, f := range p.files {
		dir := path.Dir(f)
		if path.Base(f) != "package.json" || dir == "." || strings.Count(dir, "/") > 1 || !safePath(dir) {
			continue
		}
		pkg := p.packageJSON(dir)
		if !pkg.starts() {
			continue
		}
		// Shallowest first; of equals, a server before the page it serves.
		key := 2*strings.Count(dir, "/") + bool2int(!pkg.hasAny(jsServers))
		if best == "" || key < bestKey {
			best, bestKey = dir, key
		}
	}
	if best == "" {
		return ".", root
	}
	return best, true
}

func (p *project) detectNode(d *Draft, dir string) {
	pkg := p.packageJSON(dir)
	d.Kind, d.RuntimeVersion = manifest.RuntimeNode, majorVersion(pkg.Engines["node"], defaultNode)
	if isSemver(pkg.Version) {
		d.Version = pkg.Version
	}
	d.Summary = pkg.Description
	sub := dir
	if dir == "." {
		sub = ""
	}
	d.SetupRun = npmSetup(p, sub, pkg.Scripts["build"] != "")
	p.launchNode(d, dir, pkg)
	if sub != "" && d.Run != "" {
		d.Run = "cd " + shellPath(sub) + " && " + d.Run
	}
}

// vitePort is how Vite's own commands are told the port; they ignore PORT.
const vitePort = " -- --port $CUBBY_PORT --strictPort"

var viteLast = regexp.MustCompile(`(^|&&)\s*(npx\s+)?vite(\s+(dev|serve|preview))?(\s+--?[\w-]+(=\S+)?)*\s*$`)

func (p *project) launchNode(d *Draft, dir string, pkg packageJSON) {
	scripts, guessedPort := pkg.Scripts, "Guessed the server reads its port from PORT; check [launch].env."
	script := func(name string) {
		d.LaunchType, d.Run = manifest.LaunchWebServer, "npm run "+name
		if name == "start" {
			d.Run = "npm start"
		}
		if p.rules.has(RuleNpmDev) && viteLast.MatchString(scripts[name]) {
			d.Run += vitePort
			return
		}
		d.Env = []EnvVar{{"PORT", "$CUBBY_PORT"}}
		d.Notes = append(d.Notes, guessedPort)
	}
	switch {
	case pkg.has("electron"):
		d.LaunchType, d.Run = manifest.LaunchWindow, "npx electron ."
	case scripts["start"] != "":
		// Setup already builds; don't rebuild on every launch.
		if strings.Contains(scripts["start"], "build") && scripts["serve"] != "" {
			script("serve")
		} else {
			script("start")
		}
	case pkg.has("vite") && (scripts["preview"] != "" || !p.rules.has(RuleNpmDev)):
		d.LaunchType, d.Run = manifest.LaunchWebServer, "npm run preview"+vitePort
	case p.rules.has(RuleNpmDev) && scripts["dev"] != "":
		script("dev")
		d.Notes = append(d.Notes, "There's no start script, so this runs the development server.")
	case pkg.has("vite") && !pkg.hasAny(jsServers):
		d.LaunchType, d.Run = manifest.LaunchWebServer, "npx vite preview --port $CUBBY_PORT --strictPort"
	default:
		if p.rules.has(RuleNodeEntry) {
			if file := p.nodeEntry(dir, pkg); file != "" {
				p.launchNodeFile(d, dir, pkg, file)
				d.Notes = append(d.Notes, guessedPort)
				return
			}
		}
		d.LaunchType, d.Run = manifest.LaunchCLI, "node index.js"
		d.RunGuessed = true
		d.Notes = append(d.Notes, "No start script found; check [launch].run.")
		p.requireTarget(d, path.Join(dir, "index.js"))
	}
}

func (p *project) launchNodeFile(d *Draft, dir string, pkg packageJSON, file string) {
	d.LaunchType, d.Run = manifest.LaunchWebServer, "node "+shellPath(within(file, dir))
	if strings.HasSuffix(file, ".ts") && pkg.has("tsx") {
		d.Run = "npx tsx " + shellPath(within(file, dir))
	}
	d.Env = []EnvVar{{"PORT", "$CUBBY_PORT"}}
}

var (
	jsSource   = regexp.MustCompile(`\.([cm]?js|ts)$`)
	notAppJS   = regexp.MustCompile(`(^|/)(tests?|__tests__|docs?|examples?|public|static|scripts|tools)/|\.(config|test|spec|d)\.`)
	jsListens  = regexp.MustCompile(`\.listen\(`)
	jsEntries  = []string{"index", "server", "app", "main"}
	maxJSFiles = 400
)

// nodeEntry is the shallowest file that starts a server.
func (p *project) nodeEntry(dir string, pkg packageJSON) string {
	if !pkg.hasAny(jsServers) {
		return ""
	}
	if main := path.Join(dir, pkg.Main); pkg.Main != "" && jsSource.MatchString(main) && p.set[main] && safePath(main) && jsListens.Match(p.read(main)) {
		return main
	}
	var pool []string
	seen := 0
	for _, f := range p.files {
		if !jsSource.MatchString(f) || notAppJS.MatchString(f) || (dir != "." && !strings.HasPrefix(f, dir+"/")) || strings.Count(within(f, dir), "/") > 2 {
			continue
		}
		if seen++; seen > maxJSFiles {
			break
		}
		if safePath(f) && jsListens.Match(p.read(f)) {
			pool = append(pool, f)
		}
	}
	rank := func(f string) int {
		name, _, _ := strings.Cut(path.Base(f), ".")
		if i := slices.Index(jsEntries, name); i >= 0 {
			return i
		}
		return len(jsEntries)
	}
	if len(pool) == 0 {
		return ""
	}
	return slices.MinFunc(pool, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")), cmp.Compare(rank(a), rank(b)), strings.Compare(a, b))
	})
}

// npmSetup is the setup command for the npm project in sub ("" for the root).
func npmSetup(p *project, sub string, build bool) string {
	cmd := "npm install"
	if p.exists(path.Join(sub, "package-lock.json")) {
		cmd = "npm ci"
	}
	if build {
		cmd += " && npm run build"
	}
	if sub != "" {
		cmd = "cd " + shellPath(sub) + " && " + cmd
	}
	return cmd
}
