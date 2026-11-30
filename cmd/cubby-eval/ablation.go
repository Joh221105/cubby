package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/Joh221105/cubby/internal/scaffold"
)

// parseRules reads "all", "none", "all-<name>-<name>", or "<name>+<name>".
func parseRules(s string) (scaffold.Rules, error) {
	one := func(name string) (scaffold.Rules, error) {
		if i := slices.Index(scaffold.RuleNames, name); i >= 0 {
			return 1 << i, nil
		}
		return 0, fmt.Errorf("unknown rule %q; there are %s", name, strings.Join(scaffold.RuleNames, ", "))
	}
	switch {
	case s == "all":
		return scaffold.AllRules, nil
	case s == "none":
		return 0, nil
	case strings.HasPrefix(s, "all-"):
		rules := scaffold.AllRules
		for _, name := range strings.Split(s[len("all-"):], ",") {
			r, err := one(name)
			if err != nil {
				return 0, err
			}
			rules &^= r
		}
		return rules, nil
	}
	var rules scaffold.Rules
	for _, name := range strings.Split(s, "+") {
		r, err := one(name)
		if err != nil {
			return 0, err
		}
		rules |= r
	}
	return rules, nil
}

func rulesName(r scaffold.Rules) string {
	switch r {
	case scaffold.AllRules:
		return "all rules"
	case 0:
		return "no new rules"
	}
	var names []string
	for i, name := range scaffold.RuleNames {
		if r&(1<<i) != 0 {
			names = append(names, name)
		}
	}
	return strings.Join(names, "+")
}

// paired counts repos two predictors disagree on.
type paired struct{ Gained, Lost int }

func (p *paired) add(before, after bool) {
	switch {
	case after && !before:
		p.Gained++
	case before && !after:
		p.Lost++
	}
}

// pValue is the two-sided exact sign test on the discordant repos (McNemar's
// exact test).
func (p paired) pValue() float64 {
	n, k := p.Gained+p.Lost, min(p.Gained, p.Lost)
	if n == 0 {
		return 1
	}
	sum, c := 0.0, 1.0
	for i := 0; i <= k; i++ {
		if i > 0 {
			c = c * float64(n-i+1) / float64(i)
		}
		sum += c
	}
	return math.Min(1, 2*sum*math.Pow(0.5, float64(n)))
}

func (p paired) String() string {
	return fmt.Sprintf("+%d −%d, p=%.2g", p.Gained, p.Lost, p.pValue())
}

// metric is one yes-or-no question about a repo's prediction.
type metric struct {
	name string
	view string
	hit  func(e example, p prediction) (hit, counted bool)
	// unpaired means rules change which repos are counted.
	unpaired bool
}

func fieldMetric(name, view, field, group string) metric {
	return metric{name: name, view: view, hit: func(e example, p prediction) (bool, bool) {
		o, ok := outcomeOf(e, p, field, group, nil)
		return o.Correct, ok
	}}
}

// flagMetric asks whether the draft is flagged as not one app, for the reason
// that holds word, among the repos the dataset marks, or doesn't.
func flagMetric(word string, among func(example) bool) func(example, prediction) (bool, bool) {
	return func(e example, p prediction) (bool, bool) {
		return strings.Contains(p.NotOneApp, word), nonStatic(e) && among(e)
	}
}

func nonStatic(e example) bool { return e.Stratum != staticStratum }

var ruleMetrics = []metric{
	fieldMetric("entry file", "withheld", "entrypoint", groupDirect),
	fieldMetric("command", "withheld", "command", groupDirect),
	fieldMetric("runtime version", "withheld", "runtime_version", groupDirect),
	fieldMetric("script: entry file", "asis", "entrypoint", groupScript),
	fieldMetric("script: command, any mode", "asis", "command_any_mode", groupScript),
	{name: "static called static", view: "asis", hit: func(e example, p prediction) (bool, bool) {
		return p.Fields["runtime_kind"].Value == "static", !nonStatic(e)
	}},
	{name: "target exists", view: "asis", hit: func(e example, p prediction) (bool, bool) { return p.TargetExists, nonStatic(e) }},
	{name: "target is missing", view: "asis", hit: func(e example, p prediction) (bool, bool) { return !p.TargetExists && !p.GaveUp, nonStatic(e) }},
	{name: "library: flagged", view: "asis", hit: flagMetric("library", func(e example) bool { return e.Library })},
	{name: "library: flagged, of the rest", view: "asis", hit: flagMetric("library", func(e example) bool { return !e.Library })},
	{name: "several services: flagged", view: "asis", hit: flagMetric("service", func(e example) bool { return e.Multi })},
	{name: "several services: flagged, of the rest", view: "asis", hit: flagMetric("service", func(e example) bool { return !e.Multi })},
	{name: "entry file, where not flagged", view: "withheld", hit: func(e example, p prediction) (bool, bool) {
		o, ok := outcomeOf(e, p, "entrypoint", groupDirect, nil)
		return o.Correct, ok && o.Covered
	}, unpaired: true},
	{name: "gave up", view: "asis", hit: func(_ example, p prediction) (bool, bool) { return p.GaveUp, true }},
}

// results is one metric of one variant.
type results struct {
	est  estimate
	hits []bool // by example; false where not counted
}

// variant is a set of rules and what it predicts on each view.
type variant struct {
	name    string
	rules   scaffold.Rules
	metrics []results
}

func (v *variant) score(es []example, views map[string][]prediction) {
	for _, m := range ruleMetrics {
		var r results
		for i, e := range es {
			hit, counted := m.hit(e, views[m.view][i])
			if counted {
				r.est.add(hit)
			}
			r.hits = append(r.hits, hit && counted)
		}
		v.metrics = append(v.metrics, r)
	}
}

func (v *variant) against(base *variant, m int) paired {
	var p paired
	for i := range v.metrics[m].hits {
		p.add(base.metrics[m].hits[i], v.metrics[m].hits[i])
	}
	return p
}

// measureRules compares rule sets with each other. Run files' rules are off
// except in the cross-source section.
func measureRules(es []example, cache string, splits []string, ablation, compare, cross bool) (string, error) {
	trees := make([]*repoTree, len(es))
	for i, e := range es {
		t, err := openVerified(e, cache)
		if err != nil {
			return "", err
		}
		trees[i] = t
	}
	fair := scaffold.AllRules &^ scaffold.RunFileRules
	score := func(name string, rules scaffold.Rules) *variant {
		v := &variant{name: name, rules: rules}
		views := make(map[string][]prediction)
		for _, view := range []string{"asis", "withheld"} {
			views[view] = make([]prediction, len(es))
		}
		var wg sync.WaitGroup
		for i, e := range es { // each repo's tree belongs to one goroutine
			wg.Go(func() {
				for view, ps := range views {
					ps[i] = predict(e.dir(cache, view), trees[i], rules)
				}
			})
		}
		wg.Wait()
		v.score(es, views)
		return v
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# What each rule is worth, on %s\n\n", strings.Join(splits, " + "))
	fmt.Fprintf(&b, "%d repos. Rates are hits/n with 95%% Wilson intervals (cells under %d repos show hits/n only). ", len(es), minCell)
	b.WriteString("*Paired* counts repos gained and lost against the row it's compared with, and the two-sided exact sign test on them. ")
	b.WriteString("Many rows are compared, with no correction. Run-file rules are off here. Entry file, command, and runtime version are direct labels on the withheld view; the rest are the full view.\n")
	if ablation || compare {
		none, all := score("before (no new rules)", 0), score("all rules", fair)
		variants := []*variant{none, all}
		if ablation {
			for i, name := range scaffold.RuleNames {
				if rule := scaffold.Rules(1 << i); rule&fair != 0 {
					variants = append(variants, score("all but "+name, fair&^rule))
				}
			}
			for i, name := range scaffold.RuleNames {
				if rule := scaffold.Rules(1 << i); rule&fair != 0 {
					variants = append(variants, score("only "+name, rule))
				}
			}
		}
		for m, metric := range ruleMetrics {
			fmt.Fprintf(&b, "\n## %s\n\n| Rules | Rate | Against before | Against all rules |\n|---|---|---|---|\n", metric.name)
			for _, v := range variants {
				before, full := v.against(none, m).String(), v.against(all, m).String()
				if metric.unpaired {
					before, full = "", "" // over different repos
				}
				fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", v.name, v.metrics[m].est.plain(), before, full)
			}
		}
	}
	if cross {
		b.WriteString(crossSource(es, trees, cache, fair))
	}
	return b.String(), nil
}

// plain shows hits even for small cells, without an interval there.
func (e estimate) plain() string {
	if e.N < minCell {
		return fmt.Sprintf("%d/%d", e.Hits, e.N)
	}
	return e.String()
}

// crossSource scores each run-file rule only on labels read from a different
// kind of file, so a rule can't score by reading its own answer.
func crossSource(es []example, trees []*repoTree, cache string, fair scaffold.Rules) string {
	var b strings.Builder
	b.WriteString("\n## Run-file rules, across sources\n\n")
	b.WriteString("One rule reads one kind of file in the full tree, and is scored only where another kind also gives a direct answer. *Without* is all rules but the run-file ones, on the same tree. The same people wrote both files, so this says the files agree and the rule reads its own correctly, not that either is right.\n\n")
	b.WriteString("| Reads | Scored on | Field | Repos | Rule had an answer | Without | With | Paired |\n|---|---|---|---:|---:|---:|---:|---|\n")
	sources := []struct {
		name string
		rule scaffold.Rules
	}{{"dockerfile", scaffold.RuleDockerfile | scaffold.RuleRunFilesFirst}, {"procfile", scaffold.RuleProcfile | scaffold.RuleRunFilesFirst}, {"readme", scaffold.RuleREADME | scaffold.RuleRunFilesFirst}}
	for _, from := range sources {
		for _, to := range sources {
			if from.name == to.name {
				continue
			}
			for _, field := range []string{"entrypoint", "command"} {
				n, answered, without, with := 0, 0, 0, 0
				var pair paired
				for i, e := range es {
					want, ok := e.answerFrom(to.name, field)
					if _, both := e.answerFrom(from.name, field); !ok || !both || e.Stratum == staticStratum {
						continue
					}
					n++
					dir := e.dir(cache, "asis")
					before := predict(dir, trees[i], fair)
					after := predict(dir, trees[i], fair|from.rule)
					answered += count(after.FromRunFile)
					was, is := before.Fields[field].Value == want, after.Fields[field].Value == want
					without += count(was)
					with += count(is)
					pair.add(was, is)
				}
				fmt.Fprintf(&b, "| %s | %s | %s | %d | %d | %d | %d | %s |\n", from.name, to.name, field, n, answered, without, with, pair)
			}
		}
	}
	b.WriteString(crossVersions(es, trees, cache, fair))
	b.WriteString(fallback(es, trees, cache, fair))
	return b.String()
}

// crossVersions scores version files only on versions a Dockerfile gives.
func crossVersions(es []example, trees []*repoTree, cache string, fair scaffold.Rules) string {
	n, without, with := 0, 0, 0
	var pair paired
	for i, e := range es {
		l, ok := e.Labels["runtime_version"]
		if !ok || l.Source != "dockerfile" || !slices.Contains(l.Sources, "version_file") || e.Stratum == staticStratum {
			continue
		}
		n++
		dir := e.dir(cache, "asis")
		was := predict(dir, trees[i], fair).Fields["runtime_version"].Value == l.value()
		is := predict(dir, trees[i], fair|scaffold.RuleVersionFiles).Fields["runtime_version"].Value == l.value()
		without += count(was)
		with += count(is)
		pair.add(was, is)
	}
	return fmt.Sprintf("| version files | dockerfile | runtime version | %d | %d | %d | %d | %s |\n", n, n, without, with, pair)
}

// fallback counts what the run-file rules add, and changes nothing else: with
// them on, they are only asked when the code gives no answer.
func fallback(es []example, trees []*repoTree, cache string, fair scaffold.Rules) string {
	none, used, unlabeled := 0, 0, 0
	for i, e := range es {
		if e.Stratum == staticStratum {
			continue
		}
		dir := e.dir(cache, "asis")
		before := predict(dir, trees[i], fair)
		if !before.GaveUp {
			continue
		}
		none++
		if predict(dir, trees[i], fair|scaffold.RunFileRules&^scaffold.RuleRunFilesFirst).FromRunFile {
			used++
			if _, ok := e.Labels["command"]; !ok {
				unlabeled++
			}
		}
	}
	return fmt.Sprintf("\nAsked only when the code gives no answer (%d repos), run files give one for %d, %d of them without a command label.\n", none, used, unlabeled)
}

func count(b bool) int {
	if b {
		return 1
	}
	return 0
}
