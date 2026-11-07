package manifest

import (
	"cmp"
	"fmt"
	"slices"
)

// Severity says whether a diagnostic blocks the manifest from being used.
type Severity string

// Severities. Errors stop an app from being installed; warnings don't.
const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Diagnostic is one problem found in a manifest.
type Diagnostic struct {
	File string `json:"file"`
	// Line and Column are 1-based. Line 0 means the problem applies to the
	// whole file, such as a missing table.
	Line     int      `json:"line"`
	Column   int      `json:"column"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
	Fix      string   `json:"fix,omitempty"`
}

// String formats d the way compilers do, so editors can jump to the line:
//
//	cubby.toml:4:1: error: `app.id` must be reverse-DNS, got "Serve"
//	    fix: use lowercase dot-separated names, e.g. "dev.yourname.serve"
func (d Diagnostic) String() string {
	loc := d.File
	if d.Line > 0 {
		loc = fmt.Sprintf("%s:%d:%d", d.File, d.Line, d.Column)
	}
	s := fmt.Sprintf("%s: %s: %s", loc, d.Severity, d.Message)
	if d.Fix != "" {
		s += "\n    fix: " + d.Fix
	}
	return s
}

// Diagnostics is every problem found in one manifest, in source order.
type Diagnostics []Diagnostic

// HasErrors reports whether any diagnostic is an error.
func (ds Diagnostics) HasErrors() bool {
	return ds.Count(SeverityError) > 0
}

// Count returns how many diagnostics have severity s.
func (ds Diagnostics) Count(s Severity) int {
	n := 0
	for _, d := range ds {
		if d.Severity == s {
			n++
		}
	}
	return n
}

// normalize sorts diagnostics into source order and drops exact duplicates,
// which happen when a shared [launch] field is checked once per platform.
func (ds Diagnostics) normalize() Diagnostics {
	slices.SortFunc(ds, func(a, b Diagnostic) int {
		return cmp.Or(
			cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Column, b.Column),
			cmp.Compare(a.Severity, b.Severity),
			cmp.Compare(a.Message, b.Message),
		)
	})
	return slices.Compact(ds)
}
