package manifest

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestValidFixturesHaveNoDiagnostics(t *testing.T) {
	for _, file := range fixtures(t, "valid") {
		t.Run(filepath.Base(file), func(t *testing.T) {
			m, diags := Parse(readFile(t, file), Options{})
			for _, d := range diags {
				t.Errorf("unexpected diagnostic:\n%s", d)
			}
			if m == nil {
				t.Fatal("Parse returned no manifest")
			}
		})
	}
}

// Each invalid fixture marks the diagnostics it expects with trailing comments:
//
//	id = "Serve"  # want error: must be a reverse-DNS id
//	# want error@file: missing the [launch] table
//
// A diagnostic must appear on the comment's line (line 0 for @file), with that
// severity and a message containing the text. Every diagnostic must be
// expected, and every expectation met.
func TestInvalidFixturesReportEveryErrorAtTheRightLine(t *testing.T) {
	for _, file := range fixtures(t, "invalid") {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data := readFile(t, file)
			wants := parseWants(t, data)
			m, diags := Parse(data, Options{})
			if m != nil {
				t.Error("Parse returned a manifest for an invalid fixture")
			}
			for _, d := range diags {
				if d.Fix == "" {
					t.Errorf("diagnostic has no suggested fix:\n%s", d)
				}
				if w := findWant(wants, d); w != nil {
					w.matched = true
				} else {
					t.Errorf("unexpected diagnostic:\n%s", d)
				}
			}
			for _, w := range wants {
				if !w.matched {
					t.Errorf("line %d: no %s containing %q", w.line, w.severity, w.text)
				}
			}
		})
	}
}

func TestParseResolvesLaunchAndDefaults(t *testing.T) {
	m, _ := Parse(readFile(t, "testdata/valid/serve.toml"), Options{})
	want := &Manifest{
		Schema: 1,
		App: App{
			ID:          "dev.john.serve",
			Name:        "Serve",
			Version:     "0.4.0",
			Summary:     "Cooking roguelike with a match-3 core",
			Icon:        "assets/icon.png",
			Screenshots: []string{"assets/shot-1.png", "assets/shot-2.png"},
			Readme:      "README.md",
			Repo:        "https://github.com/john/serve",
			Tags:        []string{"games"},
			Network:     NetworkUndeclared,
		},
		Runtime: Runtime{Kind: RuntimeNode, Version: "20"},
		Setup:   Setup{Run: "npm ci && npm run build"},
		Launch: map[Platform]Launch{
			MacOS:   serveLaunch(),
			Windows: serveLaunch(),
		},
		Package: Package{Exclude: []string{"node_modules", ".git", "dist"}},
	}
	if !reflect.DeepEqual(m, want) {
		t.Errorf("Parse(serve.toml) =\n%+v\nwant\n%+v", m, want)
	}
}

func serveLaunch() Launch {
	return Launch{
		Type:  LaunchWebServer,
		Run:   "npm run preview -- --port $CUBBY_PORT",
		Ready: &Ready{HTTP: "/", Timeout: 30 * time.Second},
		Open:  OpenBrowser,
	}
}

func TestParseFillsWebDefaults(t *testing.T) {
	m, _ := Parse(readFile(t, "testdata/valid/streamlit.toml"), Options{})
	l, ok := m.LaunchFor(MacOS)
	if !ok {
		t.Fatal("no macOS launch target")
	}
	if l.Ready == nil || *l.Ready != (Ready{HTTP: DefaultReadyHTTP, Timeout: DefaultReadyTimeout}) {
		t.Errorf("Ready = %+v, want the defaults", l.Ready)
	}
	if l.Open != OpenBrowser {
		t.Errorf("Open = %q, want %q", l.Open, OpenBrowser)
	}
}

func TestParseMergesPlatformOverridesFieldByField(t *testing.T) {
	m, _ := Parse(readFile(t, "testdata/valid/shared-launch.toml"), Options{})
	for platform, want := range map[Platform]Launch{
		MacOS:   {Type: LaunchCLI, Run: "python -m notes"},
		Windows: {Type: LaunchCLI, Run: "python -m notes --no-color"},
	} {
		if got := m.Launch[platform]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s launch = %+v, want %+v", platform, got, want)
		}
	}
}

func TestParseChecksReferencedFilesWhenGivenAFolder(t *testing.T) {
	textbook := readFile(t, "testdata/valid/textbook.toml")
	godot := readFile(t, "testdata/valid/godot.toml")
	tests := []struct {
		name     string
		manifest []byte
		files    fstest.MapFS
		want     []string // substrings of the expected errors, in order
	}{
		{
			name:     "all files present",
			manifest: textbook,
			files:    fstest.MapFS{"assets/icon.png": file(), "site/index.html": file()},
		},
		{
			name:     "missing icon and root",
			manifest: textbook,
			files:    fstest.MapFS{},
			want:     []string{`"assets/icon.png", which doesn't exist`, `"site", which doesn't exist`},
		},
		{
			name:     "root is a file",
			manifest: textbook,
			files:    fstest.MapFS{"assets/icon.png": file(), "site": file()},
			want:     []string{"is a file, not a folder"},
		},
		{
			name:     "native executables present",
			manifest: godot,
			files:    fstest.MapFS{"Serve.app/Contents/Info.plist": file(), "Serve.exe": file()},
		},
		{
			name:     "native executable missing",
			manifest: godot,
			files:    fstest.MapFS{"Serve.app/Contents/Info.plist": file()},
			want:     []string{`"Serve.exe", which doesn't exist`},
		},
		{
			name:     "native executable built by setup",
			manifest: append(godot, "\n[setup]\nrun = \"./build.sh\"\n"...),
			files:    fstest.MapFS{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, diags := Parse(tt.manifest, Options{Files: tt.files})
			if len(diags) != len(tt.want) {
				t.Fatalf("got %d diagnostics, want %d:\n%v", len(diags), len(tt.want), diags)
			}
			for i, d := range diags {
				if !strings.Contains(d.Message, tt.want[i]) {
					t.Errorf("diagnostic %d = %q, want it to contain %q", i, d.Message, tt.want[i])
				}
			}
		})
	}
}

func TestLoadReadsManifestFromFolder(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, FileName), readFile(t, "testdata/valid/textbook.toml"))
	writeFile(t, filepath.Join(dir, "assets", "icon.png"), nil)
	writeFile(t, filepath.Join(dir, "site", "index.html"), nil)

	m, diags, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(diags) > 0 || m == nil {
		t.Fatalf("Load = %v, %v; want a manifest and no diagnostics", m, diags)
	}
	if _, _, err := Load(t.TempDir()); !os.IsNotExist(err) {
		t.Errorf("Load(empty dir) error = %v, want a not-exist error", err)
	}
}

func TestUnknownKeysSuggestTheClosestKnownKey(t *testing.T) {
	_, diags := Parse([]byte("schema = 1\n[app]\nnme = \"x\"\nVersion = \"1.0.0\"\n"), Options{})
	fixes := map[string]string{}
	for _, d := range diags {
		fixes[d.Message] = d.Fix
	}
	for message, fix := range map[string]string{
		"unknown key `app.nme`":     "did you mean `name`?",
		"unknown key `app.Version`": "did you mean `version`?",
	} {
		if fixes[message] != fix {
			t.Errorf("fix for %q = %q, want %q", message, fixes[message], fix)
		}
	}
}

func TestDiagnosticString(t *testing.T) {
	d := Diagnostic{File: "cubby.toml", Line: 4, Column: 1, Severity: SeverityError, Message: "bad id", Fix: "fix it"}
	if got, want := d.String(), "cubby.toml:4:1: error: bad id\n    fix: fix it"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
	d.Line, d.Fix = 0, ""
	if got, want := d.String(), "cubby.toml: error: bad id"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestClosest(t *testing.T) {
	keys := []string{"type", "run", "root", "ready", "open", "port"}
	for word, want := range map[string]string{"tpye": "type", "RUN": "run", "redy": "ready", "prot": "port", "opener": "open"} {
		if got, ok := closest(word, keys); !ok || got != want {
			t.Errorf("closest(%q) = %q, %v; want %q", word, got, ok, want)
		}
	}
	if got, ok := closest("command", keys); ok {
		t.Errorf("closest(\"command\") = %q, want no suggestion", got)
	}
}

// want is one expected diagnostic in an invalid fixture.
type want struct {
	line     int
	severity Severity
	text     string
	matched  bool
}

var wantComment = regexp.MustCompile(`# want (error|warning)(@file)?: ([^#]+)`)

func parseWants(t *testing.T, data []byte) []*want {
	t.Helper()
	var wants []*want
	for i, line := range strings.Split(string(data), "\n") {
		for _, m := range wantComment.FindAllStringSubmatch(line, -1) {
			w := &want{line: i + 1, severity: Severity(m[1]), text: strings.TrimSpace(m[3])}
			if m[2] != "" {
				w.line = 0
			}
			wants = append(wants, w)
		}
	}
	if len(wants) == 0 {
		t.Fatal("fixture has no `# want` comments")
	}
	return wants
}

func findWant(wants []*want, d Diagnostic) *want {
	for _, w := range wants {
		if !w.matched && w.line == d.Line && w.severity == d.Severity && strings.Contains(d.Message, w.text) {
			return w
		}
	}
	return nil
}

func fixtures(t *testing.T, kind string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("testdata", kind, "*.toml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no %s fixtures found (err: %v)", kind, err)
	}
	return files
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeFile(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func file() *fstest.MapFile { return &fstest.MapFile{} }

func TestEnvMergesByVariablePerPlatform(t *testing.T) {
	m, diags := Parse(readFile(t, "testdata/valid/node-server.toml"), Options{})
	if m == nil {
		t.Fatalf("Parse failed: %v", diags)
	}
	shared := map[string]string{"PORT": "$CUBBY_PORT", "BACKPROP_DATA_DIR": "${CUBBY_DATA_DIR}"}
	if got := m.Launch[MacOS].Env; !reflect.DeepEqual(got, shared) {
		t.Errorf("macOS env = %v, want %v", got, shared)
	}
	windows := map[string]string{"PORT": "$CUBBY_PORT", "BACKPROP_DATA_DIR": "${CUBBY_DATA_DIR}", "NODE_OPTIONS": "--no-warnings"}
	if got := m.Launch[Windows].Env; !reflect.DeepEqual(got, windows) {
		t.Errorf("Windows env = %v, want %v", got, windows)
	}
	if m.Launch[Windows].Run != "node src/server/main.ts" {
		t.Errorf("Windows run = %q, want the shared command", m.Launch[Windows].Run)
	}
}

func TestToolsAreParsed(t *testing.T) {
	m, diags := Parse(readFile(t, "testdata/valid/python-with-node.toml"), Options{})
	if m == nil {
		t.Fatalf("Parse failed: %v", diags)
	}
	if want := map[RuntimeKind]string{RuntimeNode: "20"}; !reflect.DeepEqual(m.Runtime.Tools, want) {
		t.Errorf("Tools = %v, want %v", m.Runtime.Tools, want)
	}
}

func TestExpand(t *testing.T) {
	values := map[string]string{"CUBBY_PORT": "5173", "CUBBY_DATA_DIR": `C:\Users\j\Cubby\data\app`}
	for in, want := range map[string]string{
		"--port $CUBBY_PORT":           "--port 5173",
		"--port=${CUBBY_PORT}":         "--port=5173",
		"$CUBBY_DATA_DIR/course.db":    `C:\Users\j\Cubby\data\app/course.db`,
		"$HOME and $CUBBY_APP_ID stay": "$HOME and $CUBBY_APP_ID stay",
		"no variables":                 "no variables",
	} {
		if got := Expand(in, values); got != want {
			t.Errorf("Expand(%q) = %q, want %q", in, got, want)
		}
	}
}
