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
	splits := fs.String("split", "test", "comma-separated splits to score")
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
	if (*showErrors || *perRepo != "") && slices.Contains(want, "test") {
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
	r, predictions, err := evaluate(es, train, *cache)
	if err != nil {
		return err
	}
	r.Splits = want
	if *showErrors {
		r.Errors = countCategories(es, predictions)
	}
	if *perRepo != "" {
		if err := writePerRepo(*perRepo, es, predictions); err != nil {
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

// evaluate predicts every view of every example and scores the results. train
// is only for the trivial baseline. It also returns the as-is predictions.
func evaluate(es, train []example, cache string) (report, []prediction, error) {
	r := report{Predictor: "scaffold.Detect (rules)", Repos: make(map[string]int)}
	views := map[string][]prediction{}
	for _, e := range es {
		r.Repos[e.Stratum]++
		full, err := openTree(e.dir(cache, "asis"))
		if err != nil {
			return r, nil, err
		}
		got, err := full.hash()
		if err != nil {
			return r, nil, err
		}
		if got != e.TreeSHA256 {
			return r, nil, fmt.Errorf("%s: files don't match the dataset; fetch it again", e.Repo)
		}
		for _, view := range []string{"asis", "withheld"} {
			dir := e.dir(cache, view)
			if _, err := os.Stat(dir); err != nil {
				return r, nil, err
			}
			views[view] = append(views[view], predictBaseline(dir, full))
		}
	}
	for _, view := range []string{"asis", "withheld"} {
		r.Views = append(r.Views, scoreView(view, es, views[view]))
	}
	for _, s := range labelSets {
		r.Sets = append(r.Sets, scoreSet(s, es, views[s.View], fitTrivial(train, s.Group)))
	}
	return r, views["asis"], nil
}

func writePerRepo(file string, es []example, ps []prediction) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	for i, e := range es {
		row := map[string]any{"repo": e.Repo, "stratum": e.Stratum, "predicted": ps[i].Fields, "labels": e.Labels,
			"target_exists": ps[i].TargetExists, "category": category(e, ps[i])}
		if err := enc.Encode(row); err != nil {
			_ = f.Close() // the encode error matters more
			return err
		}
	}
	return f.Close()
}
