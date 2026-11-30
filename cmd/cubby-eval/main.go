// Command cubby-eval scores `cubby init`'s project detection against the
// labeled dataset in ml/data. It only reads files: nothing from a downloaded
// repository is ever run.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Joh221105/cubby/internal/scaffold"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "cubby-eval:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("cubby-eval", flag.ContinueOnError)
	data := fs.String("data", "ml/data", "dataset folder")
	cache := fs.String("cache", "", "folder holding the fetched repositories (required)")
	splits := fs.String("split", "train,dev", "comma-separated splits to score")
	rulesFlag := fs.String("rules", "all", "detection rules to score: all, none, all-<name>..., or names joined by +")
	ablation := fs.Bool("ablation", false, "measure each rule instead (refused on the test split)")
	compare := fs.Bool("compare", false, "compare no new rules with all of them instead, and nothing finer")
	cross := fs.Bool("cross", false, "score run-file rules on labels from another source instead")
	out := fs.String("out", "", "write <out>.md")
	asJSON := fs.Bool("json", false, "with -out, write <out>.json too")
	showErrors := fs.Bool("errors", false, "categorize command errors (refused on the test split)")
	perRepo := fs.String("per-repo", "", "write each repo's predictions to this JSONL file, to debug")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *cache == "" {
		return fmt.Errorf("-cache is required")
	}
	want := strings.Split(*splits, ",")
	if (*showErrors || *perRepo != "" || *ablation || *cross) && slices.Contains(want, "test") {
		return fmt.Errorf("the test split is only scored, never inspected; use -split train,dev")
	}
	all, err := loadExamples(filepath.Join(*data, "examples.jsonl"))
	if err != nil {
		return err
	}
	var es, train []example
	for _, e := range all {
		if e.Split == "train" {
			train = append(train, e)
		}
		if slices.Contains(want, e.Split) {
			es = append(es, e)
		}
	}
	if len(es) == 0 {
		return fmt.Errorf("no examples in %q", *splits)
	}
	rules, err := parseRules(*rulesFlag)
	if err != nil {
		return err
	}
	if *ablation || *compare || *cross {
		text, err := measureRules(es, *cache, want, *ablation, *compare, *cross)
		if err != nil {
			return err
		}
		if *out != "" {
			return os.WriteFile(*out+".md", []byte(text), 0o644)
		}
		_, err = io.WriteString(stdout, text)
		return err
	}
	r, views, err := evaluate(es, train, *cache, rules)
	if err != nil {
		return err
	}
	r.Splits = want
	if *showErrors {
		r.Errors = countCategories(es, views)
	}
	if *perRepo != "" {
		if err := writePerRepo(*perRepo, es, views); err != nil {
			return err
		}
	}
	if *out != "" {
		if *asJSON {
			js, err := json.MarshalIndent(r, "", " ")
			if err != nil {
				return err
			}
			if err := os.WriteFile(*out+".json", append(js, '\n'), 0o644); err != nil {
				return err
			}
		}
		return os.WriteFile(*out+".md", []byte(r.markdown()), 0o644)
	}
	_, err = io.WriteString(stdout, r.markdown())
	return err
}

// openVerified opens a repo's full tree, refusing one that isn't what the
// dataset pinned.
func openVerified(e example, cache string) (*repoTree, error) {
	full, err := openTree(e.dir(cache, "asis"))
	if err != nil {
		return nil, err
	}
	got, err := full.hash()
	if err != nil {
		return nil, err
	}
	if got != e.TreeSHA256 {
		return nil, fmt.Errorf("%s: files don't match the dataset; fetch it again", e.Repo)
	}
	if _, err := os.Stat(e.dir(cache, "withheld")); err != nil {
		return nil, err
	}
	return full, nil
}

// evaluate predicts every view of every example and scores the results. Run
// files' rules are off wherever labels are involved: the labels come from run
// files. train is only for the trivial baseline.
func evaluate(es, train []example, cache string, rules scaffold.Rules) (report, map[string][]prediction, error) {
	r := report{Predictor: "cubby init (" + rulesName(rules) + ")", Repos: make(map[string]int)}
	views := map[string][]prediction{}
	for _, e := range es {
		r.Repos[e.Stratum]++
		full, err := openVerified(e, cache)
		if err != nil {
			return r, nil, err
		}
		for _, view := range []string{"asis", "withheld"} {
			views[view] = append(views[view], predict(e.dir(cache, view), full, rules&^scaffold.RunFileRules))
		}
		views[shipped] = append(views[shipped], predict(e.dir(cache, "asis"), full, rules))
	}
	for _, view := range []string{"asis", "withheld", shipped} {
		r.Views = append(r.Views, scoreView(view, es, views[view]))
	}
	for _, s := range labelSets {
		r.Sets = append(r.Sets, scoreSet(s, es, views[s.View], fitTrivial(train, s.Group)))
	}
	return r, views, nil
}

// shipped is the full view with every rule on. It is never compared with
// labels.
const shipped = "as shipped"

func writePerRepo(file string, es []example, views map[string][]prediction) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	for i, e := range es {
		p := views["withheld"][i]
		row := map[string]any{"repo": e.Repo, "stratum": e.Stratum, "predicted": p.Fields, "labels": e.Labels,
			"target_exists": p.TargetExists, "category": category(e, p), "predicted_asis": views["asis"][i].Fields,
			"category_asis": category(e, views["asis"][i]), "not_one_app": views["asis"][i].NotOneApp}
		if err := enc.Encode(row); err != nil {
			_ = f.Close() // the encode error matters more
			return err
		}
	}
	return f.Close()
}
