package main

import (
	"fmt"
	"math"
)

// minCell is the fewest repos a rate is shown for. Below it an interval is so
// wide that the rate only invites overreading.
const minCell = 20

// estimate is a proportion, hits of n.
type estimate struct {
	Hits int `json:"hits"`
	N    int `json:"n"`
}

func (e *estimate) add(hit bool) {
	e.N++
	if hit {
		e.Hits++
	}
}

// interval is the 95% Wilson score interval. Unlike a bootstrap, it stays
// sensible at 0%, at 100%, and for small n.
func (e estimate) interval() (low, high float64) {
	if e.N == 0 {
		return 0, 1
	}
	const z = 1.959963984540054
	n, p := float64(e.N), float64(e.Hits)/float64(e.N)
	mid := (p + z*z/(2*n)) / (1 + z*z/n)
	half := z / (1 + z*z/n) * math.Sqrt(p*(1-p)/n+z*z/(4*n*n))
	return math.Max(0, mid-half), math.Min(1, mid+half)
}

func (e estimate) String() string {
	if e.N < minCell {
		return fmt.Sprintf("n=%d", e.N)
	}
	low, high := e.interval()
	return fmt.Sprintf("%d/%d, %.1f%% [%.1f, %.1f]", e.Hits, e.N, 100*float64(e.Hits)/float64(e.N), 100*low, 100*high)
}

// outcome is one labeled field of one repo, scored.
type outcome struct {
	Covered bool // a value was predicted and not flagged as a guess
	Correct bool // equals the primary label, flagged or not
	Lenient bool // equals any label some source gave
	Trivial bool // the framework's most common label would be right
}

// score summarizes one field.
type score struct {
	// Accuracy counts every labeled repo; predicting nothing is wrong.
	Accuracy estimate `json:"accuracy"`
	// Coverage is how often there was a prediction not flagged as a guess.
	Coverage estimate `json:"coverage"`
	// Selective is the accuracy over covered repos only.
	Selective estimate `json:"selective_accuracy"`
	// Lenient accepts any value a label source gave, not just the primary.
	Lenient estimate `json:"lenient_accuracy"`
	// Trivial always answers the framework's most common label in train.
	Trivial estimate `json:"trivial_accuracy"`
}

func (s *score) add(o outcome) {
	s.Accuracy.add(o.Correct)
	s.Coverage.add(o.Covered)
	if o.Covered {
		s.Selective.add(o.Correct)
	}
	s.Lenient.add(o.Lenient)
	s.Trivial.add(o.Trivial)
}
