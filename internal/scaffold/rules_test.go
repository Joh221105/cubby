package scaffold

import (
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Joh221105/cubby/internal/manifest"
)

// ruleCases are project folders, one or more per rule. Without its rule, a
// case must draft something else, and every draft must hold up either way.
var ruleCases = []struct {
	name  string
	rule  Rules
	files map[string]string
	want  Draft
}{
	{
		name: "streamlit file by its import, not its name", rule: RuleImports,
		files: map[string]string{"requirements.txt": "streamlit", "helpers.py": "import os", "dashboard.py": "import streamlit as st\n", "pages/1_a.py": "import streamlit as st\n"},
		want:  Draft{Run: "streamlit run dashboard.py --server.port $CUBBY_PORT --server.address localhost --server.headless true"},
	},
	{
		name: "the framework is imported but not listed", rule: RuleImports,
		files: map[string]string{"pyproject.toml": "[project]\nname = 'x'\n", "api.py": "from fastapi import FastAPI\nservice: FastAPI = FastAPI(title='x')\n"},
		want:  Draft{Run: "python -m uvicorn api:service --port $CUBBY_PORT"},
	},
	{
		name: "the file that makes the app, not a router", rule: RuleImports,
		files: map[string]string{"requirements.txt": "fastapi", "routes.py": "from fastapi import APIRouter\n", "src/shop/main.py": "from fastapi import FastAPI\nfrom shop.db import x\napp = FastAPI(\n)\n", "src/shop/db.py": ""},
		want:  Draft{Run: "cd src && python -m uvicorn shop.main:app --port $CUBBY_PORT"},
	},
	{
		name: "relative imports start above the package", rule: RuleImports,
		files: map[string]string{"requirements.txt": "fastapi", "shop/main.py": "from fastapi import FastAPI\nfrom .db import x\napp = FastAPI()\n"},
		want:  Draft{Run: "python -m uvicorn shop.main:app --port $CUBBY_PORT"},
	},
	{
		name: "an app factory", rule: RuleImports,
		files: map[string]string{"requirements.txt": "fastapi", "server.py": "from fastapi import FastAPI\ndef create_app(x: int = 1):\n    '''Doc'''\n    app = FastAPI()\n    return app\n"},
		want:  Draft{Run: "python -m uvicorn server:create_app --factory --port $CUBBY_PORT"},
	},
	{
		name: "a flask factory called by wsgi.py", rule: RuleImports,
		files: map[string]string{"requirements.txt": "flask", "web/__init__.py": "from flask import Flask\ndef create_app():\n    return Flask(__name__)\n", "wsgi.py": "from web import create_app\napplication = create_app()\n"},
		want:  Draft{Run: "flask --app wsgi run --port $CUBBY_PORT"},
	},
	{
		name: "a flask app under another name", rule: RuleImports,
		files: map[string]string{"requirements.txt": "flask", "site.py": "import flask\nweb = flask.Flask(__name__)\n"},
		want:  Draft{Run: "flask --app site:web run --port $CUBBY_PORT"},
	},
	{
		name: "comments and docstrings aren't code", rule: RuleImports,
		files: map[string]string{"requirements.txt": "", "a.py": "# import streamlit\n'''\nimport streamlit\n'''\n", "z.py": "import gradio as gr\ngr.Interface().launch()\n"},
		want:  Draft{Run: "python z.py"},
	},
	{
		name: "django", rule: RuleDjango,
		files: map[string]string{"requirements.txt": "django", "manage.py": "from django.core.management import execute_from_command_line\n", "main.py": ""},
		want:  Draft{Kind: manifest.RuntimePython, LaunchType: manifest.LaunchWebServer, Run: "python manage.py runserver localhost:$CUBBY_PORT --noreload"},
	},
	{
		name: "django in a folder", rule: RuleDjango,
		files: map[string]string{"backend/requirements.txt": "django", "backend/manage.py": "import django\n"},
		want:  Draft{Run: "cd backend && python manage.py runserver localhost:$CUBBY_PORT --noreload", Requirements: "backend/requirements.txt"},
	},
	{
		name: "gradio takes its port from its own variable", rule: RuleGradio,
		files: map[string]string{"requirements.txt": "gradio", "main.py": "", "ui.py": "import gradio\n", "demo.py": "import gradio as gr\ngr.Blocks().launch()\n"},
		want:  Draft{LaunchType: manifest.LaunchWebServer, Run: "python demo.py", Env: []EnvVar{{"GRADIO_SERVER_PORT", "$CUBBY_PORT"}, {"GRADIO_SERVER_NAME", "127.0.0.1"}}},
	},
	{
		name: "gradio with a port in the code", rule: RuleGradio,
		files: map[string]string{"requirements.txt": "gradio", "main.py": "", "demo.py": "import gradio as gr\ngr.Blocks().launch(server_port=7861)\n"},
		want:  Draft{Run: "python demo.py", Port: "7861"},
	},
	{
		name: "python in an unusual folder", rule: RuleSubfolders,
		files: map[string]string{"code/svc/requirements.txt": "streamlit", "code/svc/home.py": "import streamlit\n"},
		want:  Draft{Run: "cd code/svc && streamlit run home.py --server.port $CUBBY_PORT --server.address localhost --server.headless true", Requirements: "code/svc/requirements.txt"},
	},
	{
		name: "a node server beside its site", rule: RuleSubfolders,
		files: map[string]string{"client/package.json": `{"scripts": {"dev": "vite"}, "devDependencies": {"vite": "5"}}`, "srv/package.json": `{"scripts": {"start": "node x.js"}, "dependencies": {"express": "4"}}`},
		want:  Draft{Run: "cd srv && npm start", SetupRun: "cd srv && npm install"},
	},
	{
		name: "a page in a folder", rule: RuleSubfolders,
		files: map[string]string{"game/index.html": "<h1>"},
		want:  Draft{Kind: manifest.RuntimeStatic, LaunchType: manifest.LaunchStaticSite, Root: "game"},
	},
	{
		name: "tools in package.json beside a python app", rule: RuleHiddenPython,
		files: map[string]string{"package.json": `{"devDependencies": {"prettier": "3"}}`, "requirements.txt": "flask", "app.py": "from flask import Flask\napp = Flask(__name__)\n"},
		want:  Draft{Kind: manifest.RuntimePython, Run: "flask --app app run --port $CUBBY_PORT"},
	},
	{
		name: "no start script", rule: RuleNpmDev,
		files: map[string]string{"package.json": `{"scripts": {"dev": "next dev"}, "dependencies": {"next": "15"}}`},
		want:  Draft{LaunchType: manifest.LaunchWebServer, Run: "npm run dev", Env: []EnvVar{{"PORT", "$CUBBY_PORT"}}},
	},
	{
		name: "vite ignores PORT, so its start script gets a flag", rule: RuleNpmDev,
		files: map[string]string{"package.json": `{"scripts": {"start": "tsc && vite --host"}, "devDependencies": {"vite": "5"}}`},
		want:  Draft{Run: "npm start -- --port $CUBBY_PORT --strictPort"},
	},
	{
		name: "vite without a preview script", rule: RuleNpmDev,
		files: map[string]string{"package.json": `{"devDependencies": {"vite": "5"}}`},
		want:  Draft{Run: "npx vite preview --port $CUBBY_PORT --strictPort"},
	},
	{
		name: "no scripts at all", rule: RuleNodeEntry,
		files: map[string]string{"package.json": `{"dependencies": {"express": "4"}}`, "src/server.js": "app.listen(process.env.PORT)", "src/routes.js": "", "tests/server.js": "app.listen(1)"},
		want:  Draft{LaunchType: manifest.LaunchWebServer, Run: "node src/server.js", Env: []EnvVar{{"PORT", "$CUBBY_PORT"}}},
	},
	{
		name: "requires-python rules the default out", rule: RulePythonVersion,
		files: map[string]string{"pyproject.toml": "[project]\nrequires-python = '>=3.9,<3.12'\n", "main.py": ""},
		want:  Draft{RuntimeVersion: "3.11"},
	},
	{
		name: ".nvmrc", rule: RuleVersionFiles,
		files: map[string]string{"package.json": `{"scripts": {"start": "node x.js"}, "engines": {"node": ">=18"}}`, ".nvmrc": "v22.1.0\n"},
		want:  Draft{RuntimeVersion: "22"},
	},
	{
		name: ".tool-versions", rule: RuleVersionFiles,
		files: map[string]string{"requirements.txt": "", "main.py": "", ".tool-versions": "nodejs 22.1.0\npython 3.13.1\n"},
		want:  Draft{RuntimeVersion: "3.13"},
	},
	{
		name: ".python-version", rule: RuleVersionFiles,
		files: map[string]string{"requirements.txt": "", "main.py": "", ".python-version": "3.10.4\n"},
		want:  Draft{RuntimeVersion: "3.10"},
	},
}

func TestRules(t *testing.T) {
	for _, c := range ruleCases {
		t.Run(c.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "app")
			for file, content := range c.files {
				write(t, filepath.Join(dir, filepath.FromSlash(file)), content)
			}
			d := Detect(dir, "john")
			assertDraft(t, d, c.want)
			if c.want.Env != nil && fmt.Sprint(d.Env) != fmt.Sprint(c.want.Env) {
				t.Errorf("Env = %v, want %v", d.Env, c.want.Env)
			}
			if d.Port != c.want.Port {
				t.Errorf("Port = %q, want %q", d.Port, c.want.Port)
			}
			assertSound(t, d)

			without := DetectWith(dir, "john", AllRules&^c.rule)
			if without.Run == d.Run && without.RuntimeVersion == d.RuntimeVersion && without.Root == d.Root {
				t.Errorf("the draft is the same without the rule: run %q", d.Run)
			}
			assertSound(t, without)
			assertSound(t, DetectWith(dir, "john", 0))
		})
	}
}

// assertSound checks that a draft validates, or would once the settings it
// says are missing are added.
func assertSound(t *testing.T, d Draft) {
	t.Helper()
	_, diags := manifest.Parse(Render(d), manifest.Options{})
	if len(d.Missing) > 0 && d.Run == "" {
		if !diags.HasErrors() {
			t.Errorf("a draft without %v validates:\n%s", d.Missing, Render(d))
		}
		for _, key := range d.Missing {
			switch key {
			case "runtime.kind":
				d.Kind = manifest.RuntimeNative
			case "launch.type":
				d.LaunchType = manifest.LaunchCLI
			case "launch.run":
				d.Run = "app"
			}
		}
		_, diags = manifest.Parse(Render(d), manifest.Options{})
	}
	if diags.HasErrors() {
		t.Errorf("invalid draft: %v\n%s", diags, Render(d))
	}
}

func TestMissingIsSaidNotInvented(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"nothing recognized":     {"notes.txt": ""},
		"another language":       {"main.go": "package main", "web/index.html": "<h1>"},
		"python without an app":  {"requirements.txt": "numpy", "lib/x.py": ""},
		"node without an app":    {"package.json": `{"dependencies": {"left-pad": "1"}}`},
		"framework without code": {"requirements.txt": "streamlit"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, content := range files {
				write(t, filepath.Join(dir, filepath.FromSlash(file)), content)
			}
			d := Detect(dir, "john")
			if d.Run != "" || len(d.Missing) == 0 {
				t.Errorf("Run = %q, Missing = %v; want no command, said to be missing", d.Run, d.Missing)
			}
			out := string(Render(d))
			if strings.Contains(out, "MyApp") || !strings.Contains(out, "# Missing: how the app starts.") {
				t.Errorf("draft doesn't say what's missing:\n%s", out)
			}
			assertSound(t, d)
		})
	}
}

func TestNotOneApp(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"python library":     {map[string]string{"pyproject.toml": "[build-system]\n", "src/lib/__init__.py": "import flask\n"}, "library"},
		"packaged app":       {map[string]string{"pyproject.toml": "[build-system]\n", "app.py": "import streamlit\n"}, ""},
		"node library":       {map[string]string{"package.json": `{"exports": "./x.js", "scripts": {"dev": "vite"}}`}, "library"},
		"private package":    {map[string]string{"package.json": `{"private": true, "exports": "./x.js", "scripts": {"dev": "vite"}}`}, ""},
		"api and site":       {map[string]string{"api/package.json": `{"dependencies": {"express": "4"}}`, "web/package.json": `{"dependencies": {"next": "1"}}`}, "more than one service"},
		"app and its sample": {map[string]string{"package.json": `{"dependencies": {"next": "1"}, "scripts": {"start": "next start"}}`, "examples/a/package.json": `{"dependencies": {"next": "1"}}`}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, content := range c.files {
				write(t, filepath.Join(dir, filepath.FromSlash(file)), content)
			}
			d := Detect(dir, "john")
			if (c.want == "") != (d.NotOneApp == "") || !strings.Contains(d.NotOneApp, c.want) {
				t.Errorf("NotOneApp = %q, want %q in it", d.NotOneApp, c.want)
			}
			if d.NotOneApp != "" && !strings.Contains(string(Render(d)), d.NotOneApp) {
				t.Error("the manifest doesn't say so")
			}
			assertSound(t, d)
		})
	}
}

func TestPickPython(t *testing.T) {
	for spec, want := range map[string]string{
		">=3.8": "3.12", ">=3.13": "3.13", "<3.11": "3.10", ">=3.9,<3.12": "3.11", "==3.10.*": "3.10", "~=3.11.2": "3.11", "~=3.11": "3.12",
		"^3.13": "3.13", "3.9": "3.9", ">3.12": "3.13", "!=3.12": "", "": "", ">=3": "", ">=3.14,<3.11": "", "nonsense": "", ">=2.7": "", ">=3.8, !=3.9.*": "3.12",
	} {
		if got, _ := pickPython(spec); got != want {
			t.Errorf("pickPython(%q) = %q, want %q", spec, got, want)
		}
	}
}

func TestPyCode(t *testing.T) {
	for src, want := range map[string]string{
		"a = 1 # x\nb":            "a = 1 \nb",
		"a = '# not' # yes":       "a = '# not' ",
		"'''doc\nimport x'''\ny":  "\"\"\n\ny",
		`s = "a\"#" # c`:          `s = "a\"#" `,
		"'unclosed\nimport flask": "'unclosed\nimport flask",
		"'''never closed\nx":      "\"\"\n",
		`'''\`:                    `""`,
	} {
		if got := pyCode(src); got != want {
			t.Errorf("pyCode(%q) = %q, want %q", src, got, want)
		}
	}
}

// Links could point anywhere, and commands are built from file names.
func TestHostileFolders(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	write(t, filepath.Join(outside, "app.py"), "import streamlit\n")
	write(t, filepath.Join(outside, "package.json"), `{"scripts": {"start": "x"}}`)
	for name, target := range map[string]string{"app.py": "app.py", "package.json": "package.json", "backend": ".", "loop": "."} {
		at := filepath.Join(outside, target)
		if name == "loop" {
			at = dir
		}
		if err := os.Symlink(at, filepath.Join(dir, name)); err != nil {
			t.Skip("can't make links here: ", err)
		}
	}
	if d := Detect(dir, "john"); d.Run != "" || d.Kind != "" {
		t.Errorf("draft follows a link: %+v", d)
	}
	if d := Detect(filepath.Join(dir, "missing"), "john"); d.Run != "" {
		t.Errorf("draft of a missing folder: %+v", d)
	}
}

func TestUnusualNamesStayOutOfCommands(t *testing.T) {
	names := []string{"a$(touch x).py", "a;b.py", "a'b.py", "-rf.py", "a&b.py", "a`b`.py", "a%PATH%.py", "a!b.py", "a^b.py"}
	if runtime.GOOS != "windows" {
		names = append(names, "a\nb.py", `a"b.py`, "a|b.py", "a\x1bb.py")
	}
	for _, name := range names {
		for _, content := range []string{"import streamlit\n", "import gradio\nx.launch()\n", "from fastapi import FastAPI\napp = FastAPI()\n", "from flask import Flask\napp = Flask(__name__)\n"} {
			dir := t.TempDir()
			write(t, filepath.Join(dir, "requirements.txt"), "x")
			write(t, filepath.Join(dir, name), content)
			d := Detect(dir, "john")
			if d.Run != "" {
				t.Errorf("%q became part of a command: %q", name, d.Run)
			}
			assertSound(t, d)
		}
	}
	dir := t.TempDir()
	write(t, filepath.Join(dir, "requirements.txt"), "x")
	write(t, filepath.Join(dir, "my app.py"), "import streamlit\n")
	if d := Detect(dir, "john"); !strings.Contains(d.Run, `"my app.py"`) {
		t.Errorf("Run = %q, want a quoted name", d.Run)
	}
}

func TestOddTextStaysValid(t *testing.T) {
	for _, readme := range []string{"# a\x00b\x1b[31m", "# \xff\xfe", "# \u200d", "# \"quoted\" \\ back\tslash", "# \x7f", "#   "} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, "README.md"), readme)
		write(t, filepath.Join(dir, "package.json"), `{"version": "01.2.3", "description": "a\u0000b\nc", "engines": {"node": ">=0.10"}, "scripts": {"start": "x"}}`)
		assertSound(t, Detect(dir, "john"))
	}
	for _, name := range []string{"été", "-", "日本"} {
		dir := filepath.Join(t.TempDir(), name)
		write(t, filepath.Join(dir, "index.html"), "")
		assertSound(t, Detect(dir, "john"))
	}
}

func TestLargeTreeIsBounded(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "requirements.txt"), "streamlit")
	write(t, filepath.Join(dir, "home.py"), "import streamlit\n")
	big := strings.Repeat("x = 1  # import streamlit\n", 1<<14) // three times the limit
	for i := range 60 {
		write(t, filepath.Join(dir, fmt.Sprintf("big%02d.py", i)), big)
	}
	for i := range maxDirEntries + 50 {
		write(t, filepath.Join(dir, "many", fmt.Sprintf("f%04d.py", i)), "import flask\n")
	}
	deep := strings.Repeat("n/", maxDepth+10)
	write(t, filepath.Join(dir, filepath.FromSlash(deep), "app.py"), "import streamlit\n")
	p := openProject(dir, AllRules)
	defer p.close()
	if want := 62 + maxDirEntries; len(p.files) != want || p.set[deep+"app.py"] {
		t.Errorf("%d files listed, want %d; deep one listed: %v", len(p.files), want, p.set[deep+"app.py"])
	}
	if got := len(p.read("big00.py")); got != maxFileBytes {
		t.Errorf("read %d bytes of a big file, want %d", got, maxFileBytes)
	}
	few := &project{root: p.root, set: make(map[string]bool), dirs: make(map[string]bool)}
	if few.scan(70); len(few.files)+len(few.dirs) != 70 {
		t.Errorf("listed %d entries, want 70", len(few.files)+len(few.dirs))
	}
	start := time.Now()
	d := Detect(dir, "john")
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("took %v", took)
	}
	if !strings.Contains(d.Run, "home.py") {
		t.Errorf("Run = %q, want home.py", d.Run)
	}
	p.left = 10
	if got := len(p.read("big01.py")); got != 10 || p.read("big02.py") != nil {
		t.Errorf("read %d bytes past the budget", got)
	}
}

func FuzzDetect(f *testing.F) {
	f.Add("import flask\napp = flask.Flask(__name__)\n", `{"scripts": {"dev": "vite"}}`, "[project]\nrequires-python = '>=3.9'\n", "# Title")
	f.Add("def create_app(\n) -> x:\n  return FastAPI(\n", `{"dependencies": {"express": ""}}`, "[tool.poetry.dependencies]\npython = '^3.10'", "")
	f.Add("'''", "{", "requires-python = \"~=3.", "# \x00")
	f.Fuzz(func(t *testing.T, py, pkg, project, readme string) {
		files := map[string]string{"src/app.py": py, "package.json": pkg, "pyproject.toml": project, "README.md": readme}
		for _, rules := range []Rules{AllRules, AllRules &^ RuleHiddenPython, 0} {
			assertSound(t, memProject(files, rules).draft("app", "john"))
		}
	})
}

// memProject is a project with no folder behind it, as fuzzing needs to be
// fast. Empty files are left out.
func memProject(files map[string]string, rules Rules) *project {
	p := &project{set: make(map[string]bool), dirs: map[string]bool{".": true}, left: maxReadBytes, cache: make(map[string][]byte), rules: rules}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if files[name] == "" {
			continue
		}
		p.files = append(p.files, name)
		p.set[name] = true
		p.cache[name] = []byte(files[name][:min(len(files[name]), maxFileBytes)])
		top, _, _ := strings.Cut(name, "/")
		if !slices.Contains(p.top, top) {
			p.top = append(p.top, top)
		}
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			p.dirs[dir] = true
		}
	}
	return p
}

// Notes name the project's files and are printed to a terminal, so a folder
// name can't carry escape sequences or line breaks into it.
func TestNotesArePlainText(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows doesn't allow these characters in names")
	}
	dir := t.TempDir()
	odd := "a\x1b[31mRED\nschema = 2"
	write(t, filepath.Join(dir, odd, "package.json"), `{"dependencies": {"express": "4"}}`)
	write(t, filepath.Join(dir, "web", "package.json"), `{"dependencies": {"next": "1"}}`)
	d := Detect(dir, "john")
	if d.NotOneApp == "" {
		t.Fatal("two services weren't noticed")
	}
	for _, note := range append(d.Notes, d.NotOneApp) {
		if strings.ContainsAny(note, "\x1b\n\r") {
			t.Errorf("note %q has control characters", note)
		}
	}
}

// Megabytes of source code can't use up what's left for reading the files
// that say what the project is.
func TestManifestsOutliveTheSourceBudget(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "requirements.txt"), "fastapi\nuvicorn\n")
	write(t, filepath.Join(dir, "main.py"), "from fastapi import FastAPI\napp = FastAPI()\n")
	big := strings.Repeat("x = 1  # generated\n", maxFileBytes/19+1)
	for i := range maxReadBytes/maxFileBytes + 10 {
		write(t, filepath.Join(dir, fmt.Sprintf("g%03d.py", i)), big)
	}
	d := Detect(dir, "john")
	if !strings.Contains(d.Run, "uvicorn") {
		t.Errorf("Run = %q, want uvicorn: requirements.txt went unread; notes %q", d.Run, d.Notes)
	}
}

func TestPoetryPythonAfterExtras(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "pyproject.toml"), "[tool.poetry.dependencies]\nfoo = {version = \"1\", extras = [\"a\"]}\npython = \"~3.10\"\n\n[tool.poetry.group.dev.dependencies]\npython = \"~3.9\"\n")
	write(t, filepath.Join(dir, "app.py"), "import streamlit as st\n")
	if d := Detect(dir, "john"); d.RuntimeVersion != "3.10" {
		t.Errorf("RuntimeVersion = %q, want 3.10", d.RuntimeVersion)
	}
}

// A port in the code is only used if a manifest can take it.
func TestOutOfRangePortsAreIgnored(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "app.py"), "import gradio as gr\ngr.Interface(fn=f).launch(server_port=99999)\n")
	d := Detect(dir, "john")
	if d.Port == "99999" {
		t.Errorf("Port = %q", d.Port)
	}
	assertSound(t, d)
}
