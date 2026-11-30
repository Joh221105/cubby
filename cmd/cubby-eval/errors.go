package main

import (
	"path"
	"sort"
	"strings"
)

// category names why a predicted command missed its label, most basic cause
// first. "" means it was right.
func category(e example, p prediction) string {
	l, ok := e.Labels["command"]
	if !ok || l.value() == p.Fields["command"].Value {
		return ""
	}
	launcher, rest, _ := strings.Cut(l.value(), " ")
	entry := rest[:max(0, strings.LastIndex(rest, " "))] // the mode comes last, and paths may hold spaces
	labelKind := e.Labels["runtime_kind"].value()
	kind := p.Fields["runtime_kind"]
	predicted := p.Canon
	packages := path.Base(entry) == "package.json" || path.Base(predicted.Entry) == "package.json"
	switch {
	case kind.Flagged:
		return "gave up: didn't recognize the project"
	case kind.Value != labelKind && kind.Value == "node":
		return "root package.json hides a " + labelKind + " app"
	case kind.Value != labelKind:
		return "wrong runtime: " + kind.Value + " for " + labelKind
	case p.GaveUp:
		return "gave up: right runtime, no file to start"
	case !p.HasCommand:
		return "other"
	case predicted.Launcher == "python" && launcher == "django":
		return "didn't see it's django"
	case predicted.Launcher == "python" && launcher != "python":
		return "dependency list doesn't name the framework it uses (" + launcher + ")"
	case predicted.Entry == entry && predicted.Launcher == launcher:
		return "dev or prod: same package, the other script"
	case predicted.Entry == entry:
		return "right file, different launcher"
	case launcher == "npm" || predicted.Launcher == "npm" || (packages && path.Dir(entry) == path.Dir(predicted.Entry)):
		return "node: no start script, or a script that isn't a plain command"
	case path.Dir(entry) != path.Dir(predicted.Entry):
		return "wrong entry: the app is in another folder"
	case p.TargetExists:
		return "wrong entry: same folder, and the guess exists too"
	}
	return "wrong entry: same folder, and the guess doesn't exist"
}

type categoryCount struct {
	Group     string         `json:"group"`
	Category  string         `json:"category"`
	Count     int            `json:"count"`
	ByStratum map[string]int `json:"by_stratum"`
}

// countCategories tallies command errors, most common first, each group over
// the view it's scored on.
func countCategories(es []example, views map[string][]prediction) []categoryCount {
	byName := make(map[[2]string]*categoryCount)
	for i, e := range es {
		l, ok := e.Labels["command"]
		if !ok || l.Group == groupLeaky || e.Stratum == staticStratum {
			continue
		}
		view := "asis"
		if l.Group == groupDirect {
			view = "withheld"
		}
		name := category(e, views[view][i])
		if name == "" {
			continue
		}
		key := [2]string{l.Group, name}
		c := byName[key]
		if c == nil {
			c = &categoryCount{Group: l.Group, Category: name, ByStratum: make(map[string]int)}
			byName[key] = c
		}
		c.Count++
		c.ByStratum[e.Stratum]++
	}
	out := make([]categoryCount, 0, len(byName))
	for _, c := range byName {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Group+out[i].Category < out[j].Group+out[j].Category
	})
	return out
}
