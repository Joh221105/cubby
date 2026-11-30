package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// labelSet chooses which labels a table scores, by how they were come by.
type labelSet struct {
	Name  string
	View  string // which file tree the predictor saw
	Group string
	About string
}

// The full view is never scored on direct labels: the detector reads the
// Dockerfiles, Procfiles, and READMEs those labels come from.
var labelSets = []labelSet{
	{"Headline: direct labels, withheld view", "withheld", groupDirect, "A Dockerfile, Procfile, or README spells out what is started (\"uvicorn app.main:app\"). Those files, and every other that says how to run the project, are removed before the detector looks, and its rules for them are off. How much still leaks is in withheld_leaks.json."},
	{"Script-mediated labels", "asis", groupScript, "A README or Dockerfile says \"npm start\" or \"npm run dev\", and package.json says what that means. The detector reads package.json too, so this partly measures agreement with itself. Its rules for run files are off."},
	{"Leaky labels", "asis", groupLeaky, "package.json is the only source. Not evidence of anything but consistency."},
}

// headlineFields need real inference. diagnosticFields can mostly be answered
// from the framework alone, so they're shown only next to that trivial answer.
var (
	headlineFields   = []string{"entrypoint", "command", "command_any_mode"}
	diagnosticFields = []string{"runtime_kind", "launch_type", "launcher", "port_handling", "runtime_version"}
)

// static repos have no launch command, and whether one is static is labeled
// from nearly the same check the detector makes. They aren't scored on fields.
const staticStratum = "static"

var pythonStrata = []string{"django", "fastapi", "flask", "gradio", "streamlit"}

type setReport struct {
	Set       string                      `json:"set"`
	Fields    map[string]score            `json:"fields"`
	ByStratum map[string]map[string]score `json:"by_stratum"`
	Python    map[string]score            `json:"python"`
}

type viewReport struct {
	View        string   `json:"view"`
	SchemaValid estimate `json:"schema_valid"`
	Sound       estimate `json:"schema_valid_once_filled_in"`
	GaveUp      estimate `json:"gave_up"`
	// The rest is over non-static repos.
	TargetExists    estimate `json:"launch_target_exists"`
	TargetLabeled   estimate `json:"launch_target_exists_command_labeled"`
	TargetUnlabeled estimate `json:"launch_target_exists_command_unlabeled"`
	// Static counts repos the detector called static, where the target (the
	// folder holding index.html) exists by construction.
	Static estimate `json:"static_stratum_called_static"`
}

type report struct {
	Predictor string          `json:"predictor"`
	Splits    []string        `json:"splits"`
	Repos     map[string]int  `json:"repos_by_stratum"`
	Views     []viewReport    `json:"views"`
	Sets      []setReport     `json:"sets"`
	Errors    []categoryCount `json:"command_errors,omitempty"`
}

// labelOf is a field's label. command_any_mode is the command without dev or
// prod, which is a choice, not a mistake: READMEs say "npm run dev" where
// Cubby builds once and serves the build.
func labelOf(e example, field string) (label, bool) {
	if field != "command_any_mode" {
		l, ok := e.Labels[field]
		return l, ok
	}
	l, ok := e.Labels["command"]
	if ok {
		l = l.withoutMode()
	}
	return l, ok
}

func guessOf(p prediction, field string) guess {
	if field != "command_any_mode" {
		return p.Fields[field]
	}
	g := p.Fields["command"]
	g.Value = withoutMode(g.Value)
	return g
}

// withoutMode drops a canonical command's mode, its last word.
func withoutMode(key string) string {
	return key[:strings.LastIndex(key, " ")+1]
}

func (l label) withoutMode() label {
	l.Value = withoutMode(l.value())
	accept := make([]any, len(l.Acceptable))
	for i, a := range l.Acceptable {
		accept[i] = withoutMode(fmt.Sprint(a))
	}
	l.Acceptable = accept
	return l
}

// trivial is the most common label of each framework and field in train,
// among one group of labels: what a lookup table would answer.
type trivial map[[2]string]string

func fitTrivial(train []example, group string) trivial {
	counts := make(map[[2]string]map[string]int)
	for _, e := range train {
		for _, field := range slices.Concat(headlineFields, diagnosticFields) {
			l, ok := labelOf(e, field)
			if !ok || l.Group != group {
				continue
			}
			key := [2]string{e.Stratum, field}
			if counts[key] == nil {
				counts[key] = make(map[string]int)
			}
			counts[key][l.value()]++
		}
	}
	out := make(trivial)
	for key, values := range counts {
		best := ""
		for _, v := range slices.Sorted(maps.Keys(values)) {
			if best == "" || values[v] > values[best] {
				best = v
			}
		}
		out[key] = best
	}
	return out
}

// outcomeOf scores one field, if it's labeled in the group.
func outcomeOf(e example, p prediction, field, group string, lookup trivial) (outcome, bool) {
	l, ok := labelOf(e, field)
	if !ok || l.Group != group || e.Stratum == staticStratum {
		return outcome{}, false
	}
	right := func(v string) bool {
		if field == "port_handling" {
			return l.accepts(v) // any way the launcher takes its port is right
		}
		return v != "" && v == l.value()
	}
	g := guessOf(p, field)
	o := outcome{
		Covered: g.Value != "" && !g.Flagged,
		Correct: g.Value != "" && right(g.Value),
		Trivial: right(lookup[[2]string{e.Stratum, field}]),
	}
	o.Lenient = o.Correct || (g.Value != "" && l.accepts(g.Value))
	return o, true
}

func scoreSet(s labelSet, es []example, ps []prediction, lookup trivial) setReport {
	r := setReport{Set: s.Name, Fields: make(map[string]score), ByStratum: make(map[string]map[string]score), Python: make(map[string]score)}
	for _, field := range slices.Concat(headlineFields, diagnosticFields) {
		for i, e := range es {
			o, ok := outcomeOf(e, ps[i], field, s.Group, lookup)
			if !ok {
				continue
			}
			addTo(r.Fields, field, o)
			if r.ByStratum[e.Stratum] == nil {
				r.ByStratum[e.Stratum] = make(map[string]score)
			}
			addTo(r.ByStratum[e.Stratum], field, o)
			if slices.Contains(pythonStrata, e.Stratum) {
				addTo(r.Python, field, o)
			}
		}
	}
	return r
}

func addTo(scores map[string]score, field string, o outcome) {
	s := scores[field]
	s.add(o)
	scores[field] = s
}

func scoreView(view string, es []example, ps []prediction) viewReport {
	r := viewReport{View: view}
	for i, e := range es {
		p := ps[i]
		r.SchemaValid.add(p.SchemaValid)
		r.Sound.add(p.Sound)
		r.GaveUp.add(p.GaveUp)
		if e.Stratum == staticStratum {
			r.Static.add(p.Fields["runtime_kind"].Value == "static")
			continue
		}
		r.TargetExists.add(p.TargetExists)
		if l, ok := e.Labels["command"]; ok && l.Group != groupLeaky {
			r.TargetLabeled.add(p.TargetExists)
		} else {
			r.TargetUnlabeled.add(p.TargetExists)
		}
	}
	return r
}

// markdown renders the report as tables.
func (r report) markdown() string {
	var b strings.Builder
	total := 0
	for _, n := range r.Repos {
		total += n
	}
	fmt.Fprintf(&b, "# %s on %s\n\n", r.Predictor, strings.Join(r.Splits, " + "))
	fmt.Fprintf(&b, "%d repos. Rates are hits/n with 95%% Wilson intervals; cells under %d repos show only n. ", total, minCell)
	b.WriteString("Frameworks have equal quotas, so overall numbers describe this mix, not GitHub. ")
	b.WriteString("*Trivial* always answers the framework's most common train label of the same group")
	if slices.Contains(r.Splits, "train") {
		b.WriteString(", so it is in-sample here")
	}
	b.WriteString(". Nothing was installed, built, or started.\n")
	for i, s := range r.Sets {
		fmt.Fprintf(&b, "\n## %s\n\n%s Static repos aren't scored.\n\n", labelSets[i].Name, labelSets[i].About)
		writeFields(&b, s.Fields, headlineFields)
	}
	b.WriteString("\n## Diagnostics (direct labels, withheld view)\n\nThese follow almost entirely from the framework. Read them only against the trivial answer.\n\n")
	writeFields(&b, r.Sets[0].Fields, diagnosticFields)

	b.WriteString("\n## Every repo\n\n")
	b.WriteString("*Gave up* is the share drafted without a launch command, saying what's missing (before these rules, with the placeholder `MyApp`). ")
	b.WriteString("*Launch target exists* is over non-static repos: the file the drafted command starts is in the repo, or the package script is in package.json. ")
	b.WriteString("It says nothing about whether the app runs. *as shipped* also reads run files; nothing on that row is compared with a label. For the withheld view the draft is made from the withheld files but checked against the whole repo. ")
	b.WriteString("A static draft's target exists by construction, so static repos are left out.\n\n")
	b.WriteString("| View | Valid as written | Valid once filled in | Gave up | Launch target exists | ...where a command is labeled | ...where none is | Static repos called static |\n|---|---|---|---|---|---|---|---|\n")
	for _, v := range r.Views {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n", v.View, v.SchemaValid, v.Sound, v.GaveUp, v.TargetExists, v.TargetLabeled, v.TargetUnlabeled, v.Static)
	}

	b.WriteString("\n## By framework (direct labels, withheld view)\n\n| Framework | Repos |")
	for _, f := range headlineFields {
		fmt.Fprintf(&b, " %s |", f)
	}
	b.WriteString("\n|---|---:|" + strings.Repeat("---|", len(headlineFields)) + "\n")
	row := func(name string, n int, scores map[string]score) {
		fmt.Fprintf(&b, "| %s | %d |", name, n)
		for _, f := range headlineFields {
			fmt.Fprintf(&b, " %s |", scores[f].Accuracy)
		}
		b.WriteString("\n")
	}
	python := 0
	for _, name := range slices.Sorted(maps.Keys(r.Repos)) {
		if name != staticStratum {
			row(name, r.Repos[name], r.Sets[0].ByStratum[name])
		}
		if slices.Contains(pythonStrata, name) {
			python += r.Repos[name]
		}
	}
	row("all Python", python, r.Sets[0].Python)

	for _, c := range []struct{ group, title string }{{groupDirect, "direct"}, {groupScript, "script-mediated"}} {
		var rows []categoryCount
		for _, e := range r.Errors {
			if e.Group == c.group {
				rows = append(rows, e)
			}
		}
		if len(rows) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## Why commands missed (%s labels)\n\n| Category | Count | Frameworks |\n|---|---:|---|\n", c.title)
		for _, c := range rows {
			var parts []string
			for _, name := range slices.Sorted(maps.Keys(c.ByStratum)) {
				parts = append(parts, fmt.Sprintf("%s %d", name, c.ByStratum[name]))
			}
			fmt.Fprintf(&b, "| %s | %d | %s |\n", c.Category, c.Count, strings.Join(parts, ", "))
		}
	}
	return b.String()
}

func writeFields(b *strings.Builder, scores map[string]score, names []string) {
	b.WriteString("| Field | Accuracy | Trivial | Coverage | Accuracy when covered | Lenient accuracy |\n|---|---|---|---|---|---|\n")
	for _, f := range names {
		if s, ok := scores[f]; ok {
			fmt.Fprintf(b, "| %s | %s | %s | %s | %s | %s |\n", f, s.Accuracy, s.Trivial, s.Coverage, s.Selective, s.Lenient)
		}
	}
}
