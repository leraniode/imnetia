package main

import (
	"math"
	"strings"
	"testing"

	"github.com/leraniode/imnetia/decode"
	"github.com/leraniode/imnetia/engine"
	"github.com/leraniode/imnetia/eval"
	"github.com/leraniode/x/centrix/core"
)

// scored is everything decode sees for one question, with no thresholds
// applied: the best match and every fragment with a positive score.
type scored struct {
	query      core.SparseVector
	confidence float64
	match      string
	matchScore float64
	ids        []string
	scores     []float64
}

func scoreAll(t *testing.T, s eval.EngineSubject, input string) scored {
	t.Helper()
	ctx := engine.NewContext(s.Engine.Store(), s.Engine.Registry())
	ctx.Set("query", input)
	sig, err := s.Engine.Run(s.Flow, ctx)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := decode.Assemble(sig, s.Engine.Store(), domain, 0, math.SmallestNonzeroFloat64)
	if err != nil {
		t.Fatal(err)
	}
	return scored{sig.Vector, sig.Confidence, resp.Result.Match, resp.Result.Score, resp.IDs, resp.Scores}
}

// shared counts the concepts a unit has in common with the question.
func shared(t *testing.T, s eval.EngineSubject, query core.SparseVector, id string) int {
	t.Helper()
	e, err := s.Engine.Store().Get(domain, id)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for idx := range e.Prototype.Vector {
		if _, ok := query[idx]; ok {
			n++
		}
	}
	return n
}

// gap is an open interval (lo, hi) that a threshold must fall in, with the
// cases that set each end.
type gap struct {
	lo, hi       float64
	loBy, hiBy   string
	loSet, hiSet bool
}

func (g *gap) below(v float64, by string) {
	if !g.loSet || v > g.lo {
		g.lo, g.loBy, g.loSet = v, by, true
	}
}

func (g *gap) above(v float64, by string) {
	if !g.hiSet || v < g.hi {
		g.hi, g.hiBy, g.hiSet = v, by, true
	}
}

func (g gap) check(t *testing.T, name string, threshold float64) {
	t.Helper()
	t.Logf("%s = %.3f in (%.3f %s, %.3f %s), midpoint %.3f",
		name, threshold, g.lo, g.loBy, g.hi, g.hiBy, (g.lo+g.hi)/2)
	if !g.loSet || !g.hiSet {
		t.Fatalf("%s: the cases do not bound the gap on both sides", name)
	}
	if g.lo >= g.hi {
		t.Fatalf("%s: no gap: %.3f (%s) >= %.3f (%s)", name, g.lo, g.loBy, g.hi, g.hiBy)
	}
	if threshold <= g.lo || threshold > g.hi {
		t.Fatalf("%s = %.3f is outside (%.3f, %.3f]", name, threshold, g.lo, g.hi)
	}
}

// TestCalibration recomputes, from cases.jsonl, the gaps the thresholds in
// main.go were chosen from, and fails if a threshold has left its gap. Run
// with -v to see the measured values.
func TestCalibration(t *testing.T) {
	s, err := newSubject()
	if err != nil {
		t.Fatal(err)
	}
	cases, err := eval.LoadJSONL(strings.NewReader(casesJSONL))
	if err != nil {
		t.Fatal(err)
	}

	var match, fragment, related gap
	confidences := map[float64]bool{}
	for _, c := range eval.Filter(cases, eval.Verify) {
		sc := scoreAll(t, s, c.Input)
		confidences[sc.confidence] = true

		// Match gap: questions with an answer above, questions without one
		// (that still match something) below.
		switch {
		case c.Expect.Match != "":
			match.above(sc.matchScore, c.Name)
		case c.Expect.Unknown && sc.match != "":
			match.below(sc.matchScore, c.Name)
		}

		if c.Expect.Unknown {
			continue
		}
		wanted := map[string]bool{c.Expect.Match: true}
		for _, id := range c.Expect.Contains {
			wanted[id] = true
		}
		for i, id := range sc.ids {
			switch n := shared(t, s, sc.query, id); {
			case wanted[id]:
				fragment.above(sc.scores[i], c.Name+"/"+id)
			case n <= 1:
				fragment.below(sc.scores[i], c.Name+"/"+id)
			default:
				related.above(sc.scores[i], c.Name+"/"+id)
			}
		}
	}

	// Confidence: only 0 and 1 occur, so no threshold in (0, 1] can change
	// an outcome. If this fails, confidence has started to carry information
	// and confidenceThreshold must be calibrated.
	for v := range confidences {
		if v != 0 && v != 1 {
			t.Fatalf("confidence %v occurs: calibrate confidenceThreshold", v)
		}
	}

	match.check(t, "matchThreshold", matchThreshold)

	// Fragments: keep everything wanted and everything sharing two or more
	// concepts; drop what shares one. The tighter upper bound is the lower of
	// the two kept groups.
	if related.hiSet && related.hi < fragment.hi {
		fragment.hi, fragment.hiBy = related.hi, related.hiBy+" (two concepts)"
	}
	fragment.check(t, "scoreThreshold", scoreThreshold)

	if scoreThreshold > matchThreshold {
		t.Fatalf("scoreThreshold %.3f > matchThreshold %.3f: an accepted match could be missing from the fragments",
			scoreThreshold, matchThreshold)
	}
}
