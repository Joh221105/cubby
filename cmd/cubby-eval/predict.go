package main

import (
	"slices"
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
	SchemaValid  bool // the manifest validates as written
	Sound        bool // or it would once the settings it says are missing are added
	GaveUp       bool // the draft leaves the launch for the author to fill in
	// Unfinished is a draft that says what's missing. It isn't valid until
	// that's added; anything else invalid is a bug.
	Unfinished bool
	NotOneApp  string
	// FromRunFile means a Dockerfile, Procfile, or README gave the command.
	FromRunFile bool
}

// predict runs the detector on dir with some of its rules. full is the
// complete tree, used only to interpret the predicted command, never to make
// it.
func predict(dir string, full *repoTree, rules scaffold.Rules) prediction {
	d := scaffold.DetectWith(dir, "eval", rules)
	p := prediction{Fields: make(map[string]guess)}

	valid := func(d scaffold.Draft) bool {
		_, diags := manifest.Parse(scaffold.Render(d), manifest.Options{})
		return !diags.HasErrors()
	}
	p.SchemaValid = valid(d)
	p.Sound = p.SchemaValid || (len(d.Missing) > 0 && valid(filledIn(d)))

	p.Unfinished = len(d.Missing) > 0 && d.Run == ""
	p.GaveUp = len(d.Missing) > 0
	p.NotOneApp, p.FromRunFile = d.NotOneApp, d.RunFrom != ""
	unknown := len(d.Missing) > 0 && (d.Kind == "" || d.Run != "")
	noCommand := p.GaveUp || d.RunGuessed || d.NotOneApp != ""
	portGuess := slices.ContainsFunc(d.Notes, func(n string) bool { return strings.Contains(n, "Guessed the server reads its port") })

	put := func(field, value string, flagged bool) {
		if value != "" {
			p.Fields[field] = guess{value, flagged}
		}
	}
	put("runtime_kind", string(d.Kind), unknown)
	if d.RuntimeVersion != "" {
		put("runtime_version", string(d.Kind)+" "+d.RuntimeVersion, d.VersionGuessed)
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
		put("port_handling", mode, portGuess)
	}
	return p
}

// filledIn is d with the settings it says are missing.
func filledIn(d scaffold.Draft) scaffold.Draft {
	for _, key := range d.Missing {
		switch key {
		case "runtime.kind":
			d.Kind = manifest.RuntimeNative
		case "launch.type":
			d.LaunchType = manifest.LaunchCLI
		case "launch.run":
			d.Run = "app"
		}
	}
	return d
}
