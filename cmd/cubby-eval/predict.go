package main

import (
	"strings"

	"github.com/Joh221105/cubby/internal/manifest"
	"github.com/Joh221105/cubby/internal/scaffold"
)

// guess is one predicted field. An empty Value means nothing was predicted.
// Flagged means the prediction came with a note telling the author to check
// it, or is the "couldn't tell" default; those count as abstaining.
type guess struct {
	Value   string
	Flagged bool
}

// prediction is what a predictor says about one repo.
type prediction struct {
	Fields       map[string]guess
	Canon        canon
	HasCommand   bool // the command could be put in canonical form
	TargetExists bool // and the file, or package script, it starts is in the repo
	SchemaValid  bool // the manifest validates on its own, as "cubby init" checks it
	GaveUp       bool // the draft is the "couldn't tell" placeholder
}

// predictBaseline runs the rule-based detector on dir. full is the complete
// tree, used only to interpret the predicted command, never to make it.
func predictBaseline(dir string, full *repoTree) prediction {
	d := scaffold.Detect(dir, "eval")
	p := prediction{Fields: make(map[string]guess)}

	_, diags := manifest.Parse(scaffold.Render(d), manifest.Options{})
	p.SchemaValid = !diags.HasErrors()

	noted := func(text string) bool {
		for _, n := range d.Notes {
			if strings.Contains(n, text) {
				return true
			}
		}
		return false
	}
	unknown := noted("Couldn't tell what kind of app")
	p.GaveUp = unknown
	noCommand := unknown || noted("Couldn't find a web framework") || noted("No start script found")

	put := func(field, value string, flagged bool) {
		if value != "" {
			p.Fields[field] = guess{value, flagged}
		}
	}
	put("runtime_kind", string(d.Kind), unknown)
	if d.RuntimeVersion != "" {
		put("runtime_version", string(d.Kind)+" "+d.RuntimeVersion, noted("Python version "+d.RuntimeVersion+" is a guess"))
	}
	put("launch_type", string(d.LaunchType), noCommand)

	if d.LaunchType == manifest.LaunchStaticSite {
		p.Canon, p.HasCommand, p.TargetExists = canon{Launcher: "static-server", Entry: d.Root, Kind: "static"}, true, true
	} else {
		p.Canon, p.HasCommand = canonical(d.Run, ".", full, false)
		_, p.TargetExists = canonical(d.Run, ".", full, true)
	}
	if p.HasCommand {
		put("launcher", p.Canon.Launcher, noCommand)
		put("command", p.Canon.key(), noCommand)
		if p.Canon.Launcher != "static-server" {
			put("entrypoint", p.Canon.Entry, noCommand)
		}
	}
	if d.LaunchType == manifest.LaunchWebServer {
		mode := ""
		if strings.Contains(d.Run, "$CUBBY_PORT") {
			mode = "flag"
		}
		for _, v := range d.Env {
			if v.Value == "$CUBBY_PORT" && mode == "" {
				mode = "env:" + v.Name
			}
		}
		put("port_handling", mode, noted("Guessed the server reads its port"))
	}
	return p
}
