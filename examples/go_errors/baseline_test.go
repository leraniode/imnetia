package main

import (
	"math"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/leraniode/imnetia/eval"
)

// bm25Docs gives BM25 the same knowledge the engine has: each unit's text
// plus every alias of its concepts, so the comparison is between methods,
// not between word lists.
func bm25Docs() []eval.Doc {
	docs := make([]eval.Doc, 0, len(units))
	for _, u := range units {
		words := []string{u.text}
		for _, c := range u.concepts {
			words = append(words, c)
			words = append(words, concepts["concept."+c]...)
		}
		docs = append(docs, eval.Doc{ID: u.id, Text: strings.Join(words, " ")})
	}
	return docs
}

// calibrateBM25 picks BM25's threshold the way the engine's was picked: the
// midpoint of the widest gap that gets the most own cases right.
func calibrateBM25(cases []eval.Case) float64 {
	b := eval.NewBM25(bm25Docs(), 0)
	type point struct {
		score  float64
		answer bool // the case expects an answer
	}
	var pts []point
	for _, c := range cases {
		best := 0.0
		for i := range units {
			best = math.Max(best, b.Score(c.Input, i))
		}
		pts = append(pts, point{best, !c.Expect.Unknown})
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].score < pts[j].score })
	bestT, bestOK, bestGap := 0.0, -1, -1.0
	for i := 0; i <= len(pts); i++ {
		lo, hi := 0.0, pts[len(pts)-1].score+1
		if i > 0 {
			lo = pts[i-1].score
		}
		if i < len(pts) {
			hi = pts[i].score
		}
		ok := 0
		for j, p := range pts {
			if (j >= i) == p.answer {
				ok++
			}
		}
		if gap := hi - lo; ok > bestOK || (ok == bestOK && gap > bestGap) {
			bestT, bestOK, bestGap = (lo+hi)/2, ok, gap
		}
	}
	return bestT
}

// TestBaseline compares the engine with BM25 on the shipped cases and on the
// question sets in testdata (see testdata/README.md). It logs both summaries;
// run with -v to see them. Only the shipped cases are asserted: the other
// sets are reported, never tuned on.
func TestBaseline(t *testing.T) {
	own, err := eval.LoadJSONL(strings.NewReader(casesJSONL))
	if err != nil {
		t.Fatal(err)
	}
	engine, err := newSubject()
	if err != nil {
		t.Fatal(err)
	}
	threshold := calibrateBM25(own)
	bm25 := eval.NewBM25(bm25Docs(), threshold)
	t.Logf("BM25 threshold, calibrated on own cases: %.3f", threshold)

	sets := map[string][]eval.Case{"own": own}
	for name, path := range map[string]string{
		"dev":  "testdata/dev-claude.jsonl",
		"test": "testdata/github-titles.jsonl",
	} {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		cs, err := eval.LoadJSONL(f)
		f.Close()
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		sets[name] = cs
	}
	for _, name := range []string{"own", "dev", "test"} {
		cs, ok := sets[name]
		if !ok {
			continue
		}
		e := eval.Summarize(eval.Run(engine, cs))
		b := eval.Summarize(eval.Run(bm25, cs))
		t.Logf("%-4s engine: %s", name, e)
		t.Logf("%-4s bm25:   %s", name, b)
		if name == "own" && (e.Right != e.Answerable || e.Refused != e.Unanswerable) {
			t.Errorf("engine on its own cases: %s, want all right and all refused", e)
		}
	}
}
