package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/manifest"
)

// Each project is a folder layout modeled on a real kind of app. Whatever
// Detect guesses, the rendered manifest must be valid as written.
var projects = map[string]struct {
	files map[string]string
	check func(t *testing.T, d Draft)
}{
	"node server": { // like backprop
		files: map[string]string{
			"README.md":           "# Backprop\n\nA study app.",
			"package.json":        `{"version": "0.1.0", "description": "A local study app", "engines": {"node": ">=24"}, "scripts": {"start": "npm run build && node src/server/main.ts", "serve": "node src/server/main.ts", "build": "vite build"}}`,
			"package-lock.json":   "{}",
			"data/progress.db":    "",
			"dist/web/index.html": "",
		},
		check: func(t *testing.T, d Draft) {
			want := Draft{Name: "Backprop", Version: "0.1.0", Summary: "A local study app", Kind: manifest.RuntimeNode,
				RuntimeVersion: "24", SetupRun: "npm ci && npm run build", LaunchType: manifest.LaunchWebServer, Run: "npm run serve"}
			assertDraft(t, d, want)
			if len(d.Env) != 1 || d.Env[0] != (EnvVar{"PORT", "$CUBBY_PORT"}) {
				t.Errorf("Env = %v, want PORT mapped to $CUBBY_PORT", d.Env)
			}
			if strings.Join(d.Exclude, ",") != "dist,data" {
				t.Errorf("Exclude = %v, want dist and data", d.Exclude)
			}
		},
	},
	"python api with a node frontend": { // like BigO
		files: map[string]string{
			"README.md":                  "Intro\n# BigO\n",
			"backend/requirements.txt":   "fastapi>=0.115\nuvicorn[standard]>=0.30\n",
			"backend/app/main.py":        "",
			"frontend/package.json":      `{"scripts": {"build": "vite build"}}`,
			"frontend/package-lock.json": "{}",
		},
		check: func(t *testing.T, d Draft) {
			want := Draft{Name: "BigO", Kind: manifest.RuntimePython, RuntimeVersion: defaultPython, NodeTool: defaultNode,
				Requirements: "backend/requirements.txt", SetupRun: "cd frontend && npm ci && npm run build",
				LaunchType: manifest.LaunchWebServer, Run: "cd backend && python -m uvicorn app.main:app --port $CUBBY_PORT"}
			assertDraft(t, d, want)
		},
	},
	"streamlit": {
		files: map[string]string{"requirements.txt": "streamlit\npandas\n", "app.py": "import streamlit as st\n"},
		check: func(t *testing.T, d Draft) {
			if !strings.HasPrefix(d.Run, "streamlit run app.py --server.port $CUBBY_PORT") {
				t.Errorf("Run = %q, want a streamlit command", d.Run)
			}
		},
	},
	"plain html": {
		files: map[string]string{"site/index.html": "<h1>hi</h1>"},
		check: func(t *testing.T, d Draft) {
			assertDraft(t, d, Draft{Kind: manifest.RuntimeStatic, LaunchType: manifest.LaunchStaticSite, Root: "site"})
		},
	},
	"native exports": {
		files: map[string]string{"Serve.app/Contents/Info.plist": "", "Serve.exe": ""},
		check: func(t *testing.T, d Draft) {
			if d.Kind != manifest.RuntimeNative || d.MacOSRun != "Serve.app" || d.WindowsRun != "Serve.exe" {
				t.Errorf("draft = %+v, want native with Serve.app and Serve.exe", d)
			}
		},
	},
	"unknown": {
		files: map[string]string{"notes.txt": ""},
		check: func(t *testing.T, d Draft) {
			if len(d.Notes) == 0 {
				t.Error("no notes for a project Detect couldn't identify")
			}
			if strings.Join(d.Missing, " ") != "runtime.kind launch.type launch.run" {
				t.Errorf("Missing = %v, want everything it couldn't tell", d.Missing)
			}
		},
	},
}

func TestDetectAndRender(t *testing.T) {
	for name, p := range projects {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "my-project")
			for path, content := range p.files {
				write(t, filepath.Join(dir, filepath.FromSlash(path)), content)
			}
			d := Detect(dir, "John")
			if d.ID != "dev.john.my-project" {
				t.Errorf("ID = %q, want dev.john.my-project", d.ID)
			}
			p.check(t, d)

			assertSound(t, d)
		})
	}
}

func TestSlugAndTitle(t *testing.T) {
	for in, want := range map[string]string{"My App!": "my-app", "BigO": "bigo", "2048": "app2048", "---": "app", "habit_tracker": "habit-tracker"} {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
	if got := title("habit-tracker"); got != "Habit Tracker" {
		t.Errorf("title = %q", got)
	}
}

// assertDraft compares the fields want sets (non-zero) with got.
func assertDraft(t *testing.T, got, want Draft) {
	t.Helper()
	check := func(field, g, w string) {
		if w != "" && g != w {
			t.Errorf("%s = %q, want %q", field, g, w)
		}
	}
	check("Name", got.Name, want.Name)
	check("Version", got.Version, want.Version)
	check("Summary", got.Summary, want.Summary)
	check("Kind", string(got.Kind), string(want.Kind))
	check("RuntimeVersion", got.RuntimeVersion, want.RuntimeVersion)
	check("NodeTool", got.NodeTool, want.NodeTool)
	check("Requirements", got.Requirements, want.Requirements)
	check("SetupRun", got.SetupRun, want.SetupRun)
	check("LaunchType", string(got.LaunchType), string(want.LaunchType))
	check("Run", got.Run, want.Run)
	check("Root", got.Root, want.Root)
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
