// Command go_errors is a small Imnetia system that answers questions about
// error handling in Go, and the example the evaluation harness runs in CI.
//
// Run its cases:
//
//	go run ./examples/go_errors
//
// Ask it something:
//
//	go run ./examples/go_errors how do I wrap an error
//
// Everything is built in Go code: concepts and aliases, knowledge units with
// their text (knowledge.go), and a two-node flow (this file). The cases in
// cases.jsonl are scored by imnetia/eval.
package main

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/leraniode/imnetia/decode"
	"github.com/leraniode/imnetia/encoding"
	"github.com/leraniode/imnetia/engine"
	"github.com/leraniode/imnetia/eval"
	"github.com/leraniode/imnetia/graph"
	"github.com/leraniode/imnetia/types"
	"github.com/leraniode/x/centrix/core"
)

//go:embed cases.jsonl
var casesJSONL string

// Thresholds, calibrated on cases.jsonl (I8). All scores are cosine ×
// prototype weight (0.9 here). calibrate_test.go recomputes the gaps below
// on every test run and fails if a value leaves its gap.
const (
	// confidenceThreshold is not calibrated: confidence is 1 for every input
	// with a known word and 0 otherwise (nothing in the flow changes it), so
	// any value in (0, 1] gives the same results. It stays at the default.
	confidenceThreshold = decode.DefaultThreshold

	// matchThreshold separates questions this system knows from questions
	// that only share a word with it ("how do I compare two strings").
	// Measured on cases.jsonl only: questions with an answer score 0.730 or
	// more; questions without one score 0.520 or less. 0.625 is the midpoint.
	// Outside those cases the gap does not hold: a question whose only known
	// word is "error" scores 0.9/√2 ≈ 0.636 against every two-concept unit,
	// just above the threshold. maxFragments catches that case.
	matchThreshold = 0.625

	// scoreThreshold keeps fragments that share at least two concepts with
	// the question and drops those that share only one, usually "error".
	// Measured: one shared concept scores 0.450 or less; two shared concepts
	// score 0.490 or more, and the fragments the cases ask for 0.600 or more.
	// 0.470 is the midpoint of 0.450 and 0.490.
	scoreThreshold = 0.470

	// maxFragments makes the system abstain when more than this many
	// fragments come back. Many fragments tying at the top means the question
	// shared one common concept with all of them and the match is a guess.
	// Fixed before measuring, then measured once on testdata: on the 167
	// out-of-scope GitHub titles, refusals went from 83 to 141; on the
	// 116-question dev set, right answers went from 40/71 to 36/71 and
	// refusals from 22/45 to 29/45. No shipped case returns more than 2.
	maxFragments = 4
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "go_errors:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	subject, err := newSubject()
	if err != nil {
		return err
	}
	if len(args) > 0 {
		return answer(subject, strings.Join(args, " "), out)
	}

	cases, err := eval.LoadJSONL(strings.NewReader(casesJSONL))
	if err != nil {
		return err
	}
	rep := eval.Run(subject, eval.Filter(cases, eval.Verify))
	if err := rep.WriteText(out); err != nil {
		return err
	}
	if !rep.AllPassed() {
		return fmt.Errorf("%d of %d cases failed", len(rep.Failed()), len(rep.Results))
	}
	return nil
}

// answer prints the response to one question, best fragment first.
func answer(s eval.EngineSubject, question string, out io.Writer) error {
	o, err := s.Answer(question)
	if err != nil {
		return err
	}
	if o.Unknown {
		_, err := fmt.Fprintln(out, "I don't know.")
		return err
	}
	for _, id := range o.Fragments {
		e, err := s.Engine.Store().Get(domain, id)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(out, "%s\n  (%s)\n", e.Surface, id); err != nil {
			return err
		}
	}
	return nil
}

func newSubject() (eval.EngineSubject, error) {
	reg, store, err := build()
	if err != nil {
		return eval.EngineSubject{}, err
	}
	langIdx, _ := reg.Resolve(langGo)
	flow, err := newFlow(langIdx)
	if err != nil {
		return eval.EngineSubject{}, err
	}
	return eval.EngineSubject{
		Engine:              engine.New(store, reg, engine.WithLexicon(encoding.EnglishCore())),
		Flow:                flow,
		Domain:              domain,
		Route:               "main",
		ConfidenceThreshold: confidenceThreshold,
		MatchThreshold:      matchThreshold,
		ScoreThreshold:      scoreThreshold,
		MaxFragments:        maxFragments,
	}, nil
}

// newFlow builds understand → answer.
//
// understand removes the language concept. Every unit is about Go, so "go"
// in a question says nothing about the topic; left in, it would only lower
// every score, and "how do I wrap an error in go" would get a different
// answer from "how do I wrap an error". A question that names nothing but
// Go becomes empty, and decode abstains.
// answer passes the signal on; decode picks the match and the fragments.
func newFlow(langIdx core.FeatureIndex) (*graph.Flow, error) {
	understand := func(_ types.Context, in core.Signal) (core.Signal, types.NodeResult) {
		if _, ok := in.Vector[langIdx]; !ok {
			return in, types.NodeResult{}
		}
		out := core.NewSignalFromVector(core.SparseVector{}, in.Confidence)
		for idx, w := range in.Vector {
			if idx != langIdx {
				out.Vector[idx] = w
			}
		}
		out.Trace = in.Trace
		out.Trace.Add(core.Step{
			Node:             "understand",
			Action:           core.Filtered,
			Value:            "removed " + langGo,
			ConfidenceBefore: in.Confidence,
			ConfidenceAfter:  in.Confidence,
		})
		return out, types.NodeResult{}
	}
	pass := func(_ types.Context, in core.Signal) (core.Signal, types.NodeResult) {
		return in, types.NodeResult{}
	}

	f := graph.NewFlow()
	for _, n := range []struct {
		id string
		h  types.NodeHandler
	}{{"understand", understand}, {"answer", pass}} {
		node, err := graph.NewNode(n.id, n.h)
		if err != nil {
			return nil, err
		}
		if err := f.Add(node); err != nil {
			return nil, err
		}
	}
	if err := f.Link("understand", "answer", 1, 1); err != nil {
		return nil, err
	}
	if err := f.Entry("understand"); err != nil {
		return nil, err
	}
	return f, nil
}
