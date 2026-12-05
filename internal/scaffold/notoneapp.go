package scaffold

import (
	"path"
	"regexp"
	"strings"

	"github.com/Joh221105/cubby/internal/manifest"
)

var (
	buildSystem = regexp.MustCompile(`(?m)^\[build-system\]`)
	notAppJSDir = regexp.MustCompile(`(^|/)(tests?|docs?|website|examples?|samples?|playground|demo|benchmarks?|templates?)(/|$)`)
)

// flagNotOneApp says so when the project looks like a package others install,
// or like several services, rather than one app to launch. The draft stays,
// as something to start from.
func (p *project) flagNotOneApp(d *Draft) {
	if p.library(d) {
		d.NotOneApp = "This looks like a library others install, not an app to launch."
	} else if parts := p.services(); len(parts) > 1 {
		d.NotOneApp = "This looks like more than one service (" + strings.Join(parts[:min(len(parts), 4)], ", ") + "). The draft starts only one, which is enough only if that one serves the rest."
	}
	if d.NotOneApp != "" {
		d.Notes = append([]string{d.NotOneApp}, d.Notes...)
	}
}

// library reports whether the project is packaged for others and has no file
// of its own that starts an app.
func (p *project) library(d *Draft) bool {
	if d.Kind == manifest.RuntimeNode {
		pkg := p.packageJSON(".")
		published := pkg.Module != "" || pkg.Types != "" || len(pkg.Exports) > 0
		return p.set["package.json"] && published && !pkg.Private && pkg.Scripts["start"] == "" && !pkg.has("electron")
	}
	packaged := p.set["setup.py"] || p.set["setup.cfg"] || buildSystem.Match(p.read("pyproject.toml"))
	if d.Kind != manifest.RuntimePython || !packaged {
		return false
	}
	e, ok := p.pythonEntry()
	return !ok || !e.starts() || path.Base(e.file.path) == "__init__.py" || e.framework == "django" && e.file.depth > 0
}

// services lists the separate servers and sites in the project.
func (p *project) services() []string {
	var parts []string
	seen := make(map[string]bool)
	add := func(part string) {
		if !seen[part] {
			seen[part] = true
			parts = append(parts, part)
		}
	}
	for _, fw := range frameworks {
		if e, ok := p.frameworkEntry(fw); ok && e.starts() {
			add(e.file.path)
		}
	}
	for _, f := range p.files {
		dir := path.Dir(f)
		if path.Base(f) != "package.json" || strings.Count(dir, "/") > 1 || notAppJSDir.MatchString(dir) {
			continue
		}
		if p.packageJSON(dir).isWeb() {
			add(f)
		}
	}
	return parts
}
