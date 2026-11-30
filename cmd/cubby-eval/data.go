package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// label is one weakly labeled field of an example.
type label struct {
	Value      any      `json:"value"`
	Acceptable []any    `json:"acceptable"` // every value some source gave
	Source     string   `json:"source"`
	Sources    []string `json:"sources"`
	Conflict   bool     `json:"conflict"`
	Group      string   `json:"group"`
}

// Label groups, by how independent a label is of what the baseline reads.
// ml/manifestml/labels.py defines them.
const (
	groupDirect = "direct"
	groupScript = "script"
	groupLeaky  = "leaky"
)

func (l label) value() string { return fmt.Sprint(l.Value) }

func (l label) accepts(v string) bool {
	for _, a := range l.Acceptable {
		if fmt.Sprint(a) == v {
			return true
		}
	}
	return false
}

// example is one repository of the dataset.
type example struct {
	Repo       string           `json:"repo"`
	Stratum    string           `json:"stratum"`
	Split      string           `json:"split"`
	TreeSHA256 string           `json:"tree_sha256"`
	Labels     map[string]label `json:"labels"`
	Library    bool             `json:"library"`
	Multi      bool             `json:"multi_service"`
	Commands   []command        `json:"commands"`
}

// command is one launch command the labeler found, in canonical form.
type command struct {
	Source    string `json:"source"`
	Canonical string `json:"canonical"`
}

// answerFrom is what one kind of file says about field, going by the first
// command it gives. Only repos with a direct command label count.
func (e example) answerFrom(source, field string) (string, bool) {
	if e.Labels["command"].Group != groupDirect {
		return "", false
	}
	for _, c := range e.Commands {
		if c.Source != source && (source != "readme" || c.Source != "readme_frontmatter") {
			continue
		}
		if field == "command" {
			return c.Canonical, true
		}
		_, rest, _ := strings.Cut(c.Canonical, " ")
		return rest[:max(0, strings.LastIndex(rest, " "))], true
	}
	return "", false
}

// loadExamples reads examples.jsonl, sorted by repo.
func loadExamples(file string) ([]example, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	var out []example
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 8<<20)
	for scanner.Scan() {
		var e example
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Repo < out[j].Repo })
	return out, scanner.Err()
}

// dir is where a view of the example's files lives in the cache.
func (e example) dir(cache, view string) string {
	id := strings.ReplaceAll(strings.ToLower(e.Repo), "/", "__")
	return filepath.Join(cache, "repos", id, view, path.Base(e.Repo))
}

// repoTree is a repository's files on disk. Only regular files count; links
// are never followed, and nothing in it is ever run.
type repoTree struct {
	root  string
	files []string
	set   map[string]bool
	pkgs  map[string]packageJSON
}

type packageJSON struct {
	Scripts map[string]any `json:"scripts"`
	Main    any            `json:"main"`
}

func openTree(root string) (*repoTree, error) {
	t := &repoTree{root: root, set: make(map[string]bool), pkgs: make(map[string]packageJSON)}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		t.files = append(t.files, rel)
		t.set[rel] = true
		return nil
	})
	sort.Strings(t.files)
	return t, err
}

func (t *repoTree) has(rel string) bool { return t.set[rel] }

func (t *repoTree) pkg(dir string) packageJSON {
	if p, ok := t.pkgs[dir]; ok {
		return p
	}
	var p packageJSON
	if rel := path.Join(dir, "package.json"); t.set[rel] {
		data, _ := os.ReadFile(filepath.Join(t.root, filepath.FromSlash(rel))) // unreadable means no scripts
		data = []byte(strings.TrimPrefix(string(data), "\ufeff"))
		_ = json.Unmarshal(data, &p) // likewise for malformed
	}
	t.pkgs[dir] = p
	return p
}

func (t *repoTree) script(dir, name string) (string, bool) {
	s, ok := t.pkg(dir).Scripts[name].(string)
	return s, ok
}

func (t *repoTree) mainFile(dir string) string {
	s, _ := t.pkg(dir).Main.(string)
	return s
}

// hash must match extract.tree_hash, which pinned the dataset's contents.
func (t *repoTree) hash() (string, error) {
	h := sha256.New()
	for _, rel := range t.files {
		data, err := os.ReadFile(filepath.Join(t.root, filepath.FromSlash(rel)))
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(data)
		_, _ = fmt.Fprintf(h, "%s\x00%s\n", rel, hex.EncodeToString(sum[:])) // hashes don't fail
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
