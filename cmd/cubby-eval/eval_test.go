package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/scaffold"
)

type fakeRepo struct {
	files   map[string]bool
	scripts map[string]map[string]string
	main    map[string]string
}

func (r fakeRepo) has(rel string) bool { return r.files[rel] }
func (r fakeRepo) script(dir, name string) (string, bool) {
	s, ok := r.scripts[dir][name]
	return s, ok
}
func (r fakeRepo) mainFile(dir string) string { return r.main[dir] }

// The same cases test the labeler's implementation in ml/tests.
func TestCanonicalSharedCases(t *testing.T) {
	data, err := os.ReadFile("../../ml/testdata/commands.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Line    string
		Files   []string
		Scripts map[string]map[string]string
		Main    map[string]string
		Strict  *bool
		Want    *string
		Port    *struct {
			Var, Host *string
			Number    *int
		}
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		repo := fakeRepo{set(c.Files...), c.Scripts, c.Main}
		got, ok := canonical(c.Line, ".", repo, c.Strict == nil || *c.Strict)
		switch {
		case ok != (c.Want != nil):
			t.Errorf("canonical(%q) = %+v, %v, want %v", c.Line, got, ok, c.Want)
		case ok && got.key() != *c.Want:
			t.Errorf("canonical(%q) = %q, want %q", c.Line, got.key(), *c.Want)
		}
		if c.Port != nil {
			want := portUse{Number: deref(c.Port.Number), Var: deref(c.Port.Var), Host: deref(c.Port.Host)}
			if got.Port != want {
				t.Errorf("port of %q = %+v, want %+v", c.Line, got.Port, want)
			}
		}
	}
}

func deref[T any](p *T) (v T) {
	if p != nil {
		v = *p
	}
	return v
}

func TestScore(t *testing.T) {
	var s score
	for _, o := range []outcome{
		{Covered: true, Correct: true, Lenient: true, Trivial: true},
		{Covered: true, Lenient: true},
		{Correct: true, Lenient: true}, // a flagged guess that was right
		{},
	} {
		s.add(o)
	}
	want := score{Accuracy: estimate{2, 4}, Coverage: estimate{2, 4}, Selective: estimate{1, 2}, Lenient: estimate{3, 4}, Trivial: estimate{1, 4}}
	if s != want {
		t.Errorf("score = %+v, want %+v", s, want)
	}
}

func TestWilsonInterval(t *testing.T) {
	for _, c := range []struct {
		e         estimate
		low, high float64
	}{
		{estimate{10, 20}, 0.2993, 0.7007},
		{estimate{0, 20}, 0, 0.1611},
		{estimate{20, 20}, 0.8389, 1},
		{estimate{81, 263}, 0.2553, 0.3662}, // Newcombe 1998, table I
		{estimate{0, 0}, 0, 1},
	} {
		low, high := c.e.interval()
		if math.Abs(low-c.low) > 1e-4 || math.Abs(high-c.high) > 1e-4 {
			t.Errorf("interval of %+v = %.4f, %.4f, want %.4f, %.4f", c.e, low, high, c.low, c.high)
		}
	}
	if got := (estimate{19, 19}).String(); got != "n=19" {
		t.Errorf("small cell = %q, want it suppressed", got)
	}
	if got := (estimate{10, 20}).String(); got != "10/20, 50.0% [29.9, 70.1]" {
		t.Errorf("cell = %q", got)
	}
}

func TestOutcomeOf(t *testing.T) {
	e := example{Stratum: "vite", Labels: map[string]label{
		"command":         {Value: "vite package.json dev", Acceptable: []any{"vite package.json dev", "vite package.json prod"}, Group: groupScript},
		"runtime_version": {Value: "node 20", Group: groupLeaky},
		"port_handling":   {Value: "flag", Acceptable: []any{"flag", "env:PORT"}, Group: groupScript},
	}}
	p := prediction{Fields: map[string]guess{
		"command":         {"vite package.json prod", false},
		"runtime_version": {"node 20", true},
		"port_handling":   {"env:PORT", true},
	}}
	lookup := fitTrivial([]example{e}, groupScript)
	for field, want := range map[string]outcome{
		"command":          {Covered: true, Lenient: true, Trivial: true},
		"command_any_mode": {Covered: true, Correct: true, Lenient: true, Trivial: true},
		"port_handling":    {Correct: true, Lenient: true, Trivial: true},
	} {
		if got, ok := outcomeOf(e, p, field, groupScript, lookup); !ok || got != want {
			t.Errorf("%s = %+v, %v, want %+v", field, got, ok, want)
		}
	}
	if _, ok := outcomeOf(e, p, "runtime_version", groupDirect, lookup); ok {
		t.Error("a leaky label was scored with the direct ones")
	}
	if got, ok := outcomeOf(e, p, "runtime_version", groupLeaky, lookup); !ok || !got.Correct || got.Covered || got.Trivial {
		t.Errorf("leaky runtime_version = %+v, %v", got, ok)
	}
	e.Stratum = staticStratum
	if _, ok := outcomeOf(e, p, "command", groupScript, lookup); ok {
		t.Error("a static repo was scored")
	}
}

func TestFitTrivial(t *testing.T) {
	var train []example
	for _, v := range []string{"app.py", "main.py", "main.py"} {
		train = append(train, example{Stratum: "flask", Labels: map[string]label{"entrypoint": {Value: v, Group: groupDirect}}})
	}
	train = append(train, example{Stratum: "flask", Labels: map[string]label{"entrypoint": {Value: "x.py", Group: groupScript}}})
	if got := fitTrivial(train, groupDirect)[[2]string{"flask", "entrypoint"}]; got != "main.py" {
		t.Errorf("trivial answer = %q, want main.py", got)
	}
}

// TestRun scores a small dataset from disk, twice, and checks that changed
// files are noticed.
func TestRun(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	e := example{Repo: "Some/Repo", Stratum: "streamlit", Split: "dev", Labels: map[string]label{
		"runtime_kind": {Value: "python", Group: groupDirect},
		"command":      {Value: "streamlit home.py ", Group: groupDirect},
		"entrypoint":   {Value: "home.py", Group: groupDirect},
	}}
	for _, view := range []string{"asis", "withheld"} {
		root := e.dir(cache, view)
		for name, content := range map[string]string{"requirements.txt": "streamlit\n", "home.py": "import streamlit\n"} {
			write(t, filepath.Join(root, name), content)
		}
	}
	tree, err := openTree(e.dir(cache, "asis"))
	if err != nil {
		t.Fatal(err)
	}
	if e.TreeSHA256, err = tree.hash(); err != nil {
		t.Fatal(err)
	}
	row, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "examples.jsonl"), string(row)+"\n")

	var first string
	for i, name := range []string{"a", "b"} {
		out := filepath.Join(dir, name)
		if err := run([]string{"-data", dir, "-cache", cache, "-split", "dev", "-rules", "none", "-errors", "-json", "-out", out}, os.Stdout); err != nil {
			t.Fatal(err)
		}
		js, err := os.ReadFile(out + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = string(js)
		} else if first != string(js) {
			t.Error("two runs gave different output")
		}
	}
	var r report
	if err := json.Unmarshal([]byte(first), &r); err != nil {
		t.Fatal(err)
	}
	got := r.Sets[0].Fields
	if got["runtime_kind"].Accuracy != (estimate{1, 1}) || got["command"].Accuracy != (estimate{0, 1}) || r.Views[0].GaveUp != (estimate{0, 1}) || r.Views[0].TargetExists != (estimate{0, 1}) {
		t.Errorf("unexpected scores: %s", first)
	}
	if len(r.Errors) != 1 || !strings.Contains(r.Errors[0].Category, "wrong entry") {
		t.Errorf("errors = %+v", r.Errors)
	}

	for _, mode := range []string{"-ablation", "-compare"} {
		out := filepath.Join(dir, "rules")
		if err := run([]string{"-data", dir, "-cache", cache, "-split", "dev", mode, "-out", out}, os.Stdout); err != nil {
			t.Fatal(err)
		}
		text, err := os.ReadFile(out + ".md")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(text), "## entry file\n\n| Rules | Rate | Against before | Against all rules |\n|---|---|---|---|\n| before (no new rules) | 0/1 | +0 −0, p=1 | +0 −1, p=1 |\n| all rules | 1/1 | +1 −0, p=1 |") {
			t.Errorf("%s: unexpected report:\n%s", mode, text)
		}
	}

	for _, flag := range []string{"-errors", "-ablation", "-cross", "-per-repo=x"} {
		if err := run([]string{"-data", dir, "-cache", cache, "-split", "dev,test", flag}, os.Stdout); err == nil {
			t.Errorf("%s on the test split wasn't refused", flag)
		}
	}
	write(t, filepath.Join(e.dir(cache, "asis"), "home.py"), "changed\n")
	if err := run([]string{"-data", dir, "-cache", cache, "-split", "dev"}, os.Stdout); err == nil {
		t.Error("changed files weren't noticed")
	}
}

func TestParseRules(t *testing.T) {
	for in, want := range map[string]scaffold.Rules{
		"all": scaffold.AllRules, "none": 0, "imports+gradio": scaffold.RuleImports | scaffold.RuleGradio,
		"all-imports,django": scaffold.AllRules &^ (scaffold.RuleImports | scaffold.RuleDjango),
	} {
		if got, err := parseRules(in); err != nil || got != want {
			t.Errorf("parseRules(%q) = %b, %v, want %b", in, got, err, want)
		}
	}
	for _, in := range []string{"", "nope", "all-nope"} {
		if _, err := parseRules(in); err == nil {
			t.Errorf("parseRules(%q) succeeded", in)
		}
	}
	if scaffold.Rules(1)<<len(scaffold.RuleNames) != scaffold.AllRules+1 {
		t.Error("RuleNames doesn't name every rule")
	}
}

func TestPaired(t *testing.T) {
	for p, want := range map[paired]float64{{0, 0}: 1, {1, 0}: 1, {5, 0}: 0.0625, {6, 0}: 0.03125, {3, 3}: 1, {8, 1}: 0.0390625} {
		if got := p.pValue(); math.Abs(got-want) > 1e-9 {
			t.Errorf("p-value of %v = %v, want %v", p, got, want)
		}
	}
	var p paired
	p.add(true, true)
	p.add(false, true)
	p.add(true, false)
	p.add(false, true)
	if p != (paired{2, 1}) {
		t.Errorf("paired = %+v", p)
	}
}

func TestAnswerFrom(t *testing.T) {
	e := example{Labels: map[string]label{"command": {Group: groupDirect}}, Commands: []command{
		{"dockerfile", "asgi a b.py "}, {"readme_frontmatter", "python c.py "}, {"readme", "python d.py "},
	}}
	if got, ok := e.answerFrom("dockerfile", "entrypoint"); !ok || got != "a b.py" {
		t.Errorf("entry from the Dockerfile = %q, %v", got, ok)
	}
	if got, ok := e.answerFrom("readme", "command"); !ok || got != "python c.py " {
		t.Errorf("command from the README = %q, %v", got, ok)
	}
	if _, ok := e.answerFrom("procfile", "command"); ok {
		t.Error("there is no Procfile")
	}
	e.Labels["command"] = label{Group: groupScript}
	if _, ok := e.answerFrom("dockerfile", "command"); ok {
		t.Error("a script-mediated label was used")
	}
}

func write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
