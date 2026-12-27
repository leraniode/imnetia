package eval_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/leraniode/imnetia/engine"
	"github.com/leraniode/imnetia/eval"
	"github.com/leraniode/imnetia/graph"
	"github.com/leraniode/imnetia/knowledge"
	"github.com/leraniode/imnetia/types"
	"github.com/leraniode/x/centrix/core"
	"github.com/leraniode/x/centrix/registry"
)

// goErrors builds a small Go-help system: namespaced concepts with aliases,
// two prototypes with surface text, and a one-node pass-through flow.
func goErrors(t *testing.T) eval.EngineSubject {
	t.Helper()
	reg := registry.New()
	concepts := []string{"lang.go", "concept.error", "concept.handle", "concept.file", "concept.read"}
	for _, c := range concepts {
		reg.ID(c)
	}
	if err := reg.AliasLastSegments(concepts...); err != nil {
		t.Fatal(err)
	}
	vec := func(names ...string) core.SparseVector {
		v := core.SparseVector{}
		for _, n := range names {
			v[reg.ID(n)] = 1
		}
		return v
	}
	ks := knowledge.New()
	if err := ks.Load("go", knowledge.Foundation, []knowledge.Entry{
		{
			ID:        "go.errors.check",
			Prototype: core.NewPrototype(vec("lang.go", "concept.error", "concept.handle"), 0.9),
			Surface:   "check errors with: if err != nil { return err }",
		},
		{
			ID:        "go.files.read",
			Prototype: core.NewPrototype(vec("lang.go", "concept.file", "concept.read"), 0.9),
			Surface:   "read a file with os.ReadFile",
		},
	}); err != nil {
		t.Fatal(err)
	}

	pass := func(_ types.Context, in core.Signal) (core.Signal, types.NodeResult) {
		return in, types.NodeResult{}
	}
	f := graph.NewFlow()
	n, err := graph.NewNode("understand", types.NodeHandler(pass))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Add(n); err != nil {
		t.Fatal(err)
	}
	if err := f.Entry("understand"); err != nil {
		t.Fatal(err)
	}

	return eval.EngineSubject{
		Engine:         engine.New(ks, reg),
		Flow:           f,
		Domain:         "go",
		Route:          "main",
		ScoreThreshold: 0.3,
	}
}

const goCases = `{"name":"handle-errors","input":"how do I handle errors in go","expect":{"match":"go.errors.check","contains":["go.errors.check"],"route":"main"},"split":"verify"}
{"name":"read-file","input":"how do I read a file in go","expect":{"match":"go.files.read"},"split":"verify"}
{"name":"nonsense","input":"xyzzy florp quux","expect":{"unknown":true},"split":"verify"}
`

func TestEngineSubjectEndToEnd(t *testing.T) {
	cases, err := eval.LoadJSONL(strings.NewReader(goCases))
	if err != nil {
		t.Fatal(err)
	}
	rep := eval.Run(goErrors(t), cases)
	if !rep.AllPassed() {
		var sb strings.Builder
		_ = rep.WriteText(&sb)
		t.Fatalf("cases failed:\n%s", sb.String())
	}
}

func TestEngineSubjectReportsWrongMatch(t *testing.T) {
	c := eval.Case{
		Name: "wrong", Input: "how do I handle errors in go",
		Expect: eval.Expect{Match: "go.files.read"}, Split: eval.Verify,
	}
	rep := eval.Run(goErrors(t), []eval.Case{c})
	r := rep.Results[0]
	if r.Pass() || r.Checks[0].Got != "go.errors.check" {
		t.Fatalf("want a failing match that names go.errors.check, got %+v", r.Checks)
	}
}

func TestEngineSubjectIsDeterministic(t *testing.T) {
	s := goErrors(t)
	first, err := s.Answer("how do I handle errors in go")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		got, err := s.Answer("how do I handle errors in go")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, first) {
			t.Fatalf("answer %d = %+v, want %+v", i, got, first)
		}
	}
}

func TestEngineSubjectAbstainsBelowConfidenceThreshold(t *testing.T) {
	s := goErrors(t)
	// The pass-through flow keeps confidence at 1, so a threshold above 1
	// must make every answer abstain, while Match stays visible.
	s.ConfidenceThreshold = 1.01
	o, err := s.Answer("how do I handle errors in go")
	if err != nil {
		t.Fatal(err)
	}
	if !o.Unknown || o.Match != "go.errors.check" {
		t.Fatalf("outcome %+v: want abstained with best match go.errors.check", o)
	}
}

func TestEngineSubjectAbstainsBelowMatchThreshold(t *testing.T) {
	s := goErrors(t)
	// "how do I handle errors in go" matches go.errors.check with a score
	// well below 1; a threshold above that score must make it abstain.
	o, err := s.Answer("how do I handle errors in go")
	if err != nil {
		t.Fatal(err)
	}
	if o.Unknown {
		t.Fatalf("without a match threshold the answer must not abstain: %+v", o)
	}
	s.MatchThreshold = 0.95
	o, err = s.Answer("how do I handle errors in go")
	if err != nil {
		t.Fatal(err)
	}
	if !o.Unknown || o.Match != "go.errors.check" {
		t.Fatalf("outcome %+v: want abstained with best match go.errors.check", o)
	}
}

func TestEngineSubjectAbstainsAboveMaxFragments(t *testing.T) {
	s := goErrors(t)
	s.ScoreThreshold = 0 // every positive-scoring entry is a fragment
	o, err := s.Answer("how do I handle errors in go")
	if err != nil {
		t.Fatal(err)
	}
	n := len(o.Fragments)
	if o.Unknown || n < 2 {
		t.Fatalf("setup: want an answer with at least 2 fragments, got %+v", o)
	}
	s.MaxFragments = n
	if o, _ = s.Answer("how do I handle errors in go"); o.Unknown {
		t.Fatalf("exactly MaxFragments fragments must still answer: %+v", o)
	}
	s.MaxFragments = n - 1
	o, err = s.Answer("how do I handle errors in go")
	if err != nil {
		t.Fatal(err)
	}
	if !o.Unknown || o.Match != "go.errors.check" || len(o.Fragments) != n {
		t.Fatalf("outcome %+v: want abstained, keeping match and %d fragments for tracing", o, n)
	}
}
