package engine_test

import (
	"reflect"
	"testing"

	"github.com/leraniode/imnetia/encoding"
	"github.com/leraniode/imnetia/engine"
	"github.com/leraniode/imnetia/graph"
	"github.com/leraniode/imnetia/knowledge"
	"github.com/leraniode/imnetia/types"
	"github.com/leraniode/x/centrix/core"
	"github.com/leraniode/x/centrix/registry"
)

// lexiconSystem has one unit about deleting files and one about keeping them
// without deleting, authored with a negated concept.
func lexiconSystem(t *testing.T, opts ...engine.Option) (*engine.Engine, *graph.Flow, *[]string) {
	t.Helper()
	reg := registry.New()
	for _, c := range []string{"concept.delete", "concept.file", "concept.keep"} {
		reg.ID(c)
	}
	if err := reg.AliasLastSegments("concept.delete", "concept.file", "concept.keep"); err != nil {
		t.Fatal(err)
	}
	enc := encoding.New(reg)
	del, file, keep := reg.ID("concept.delete"), reg.ID("concept.file"), reg.ID("concept.keep")
	ks := knowledge.New()
	if err := ks.Load("files", knowledge.Foundation, []knowledge.Entry{
		{ID: "delete", Prototype: core.NewPrototype(core.SparseVector{del: 1, file: 1}, 0.9), Surface: "os.Remove(path)"},
		{ID: "keep", Prototype: core.NewPrototype(core.SparseVector{enc.Negated(del): 1, file: 1, keep: 1}, 0.9), Surface: "move it to an archive"},
	}); err != nil {
		t.Fatal(err)
	}
	var seen []string
	h := func(ctx types.Context, in core.Signal) (core.Signal, types.NodeResult) {
		seen = ctx.Markers()
		return in, types.NodeResult{}
	}
	f := graph.NewFlow()
	n, _ := graph.NewNode("understand", types.NodeHandler(h))
	_ = f.Add(n)
	_ = f.Entry("understand")
	return engine.New(ks, reg, opts...), f, &seen
}

func best(t *testing.T, e *engine.Engine, f *graph.Flow, q string) string {
	t.Helper()
	ctx := engine.NewContext(e.Store(), e.Registry())
	ctx.Set("query", q)
	sig, err := e.Run(f, ctx)
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := e.Store().Domain("files")
	bestID, bestScore := "", 0.0
	for _, en := range entries {
		if s := core.Cosine(sig.Vector, en.Prototype.Vector) * en.Prototype.Weight; s > bestScore {
			bestID, bestScore = en.ID, s
		}
	}
	return bestID
}

func TestWithLexiconNegationChangesTheMatch(t *testing.T) {
	e, f, _ := lexiconSystem(t, engine.WithLexicon(encoding.EnglishCore()))
	if got := best(t, e, f, "delete the file"); got != "delete" {
		t.Errorf("plain: best %q, want delete", got)
	}
	if got := best(t, e, f, "do not delete the file"); got != "keep" {
		t.Errorf("negated: best %q, want keep", got)
	}
}

func TestWithoutLexiconNegationIsIgnored(t *testing.T) {
	e, f, _ := lexiconSystem(t)
	if got := best(t, e, f, "do not delete the file"); got != "delete" {
		t.Errorf("v1: best %q, want delete", got)
	}
}

func TestMarkersReachHandlers(t *testing.T) {
	e, f, seen := lexiconSystem(t, engine.WithLexicon(encoding.EnglishCore()))
	best(t, e, f, "why should I delete the file")
	if want := []string{"q.modal", "q.why"}; !reflect.DeepEqual(*seen, want) {
		t.Errorf("handler saw markers %v, want %v", *seen, want)
	}
	e, f, seen = lexiconSystem(t)
	best(t, e, f, "why should I delete the file")
	if len(*seen) != 0 {
		t.Errorf("v1 engine gave markers %v", *seen)
	}
}
