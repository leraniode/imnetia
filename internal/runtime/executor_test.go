package runtime

import (
	"errors"
	"reflect"
	"testing"

	"github.com/leraniode/imnetia/graph"
	"github.com/leraniode/imnetia/knowledge"
	"github.com/leraniode/imnetia/types"
	"github.com/leraniode/x/centrix/core"
	"github.com/leraniode/x/centrix/registry"
)

// recorder returns a handler that appends id to *log, adds one to feature
// idx of the Signal, and asks for next ("" means follow the edges).
func recorder(log *[]string, id string, idx core.FeatureIndex, next string) types.NodeHandler {
	return func(_ types.Context, in core.Signal) (core.Signal, types.NodeResult) {
		*log = append(*log, id)
		out := core.NewSignalFromVector(core.SparseVector{}, in.Confidence)
		for k, v := range in.Vector {
			out.Vector[k] = v
		}
		out.Vector[idx]++
		return out, types.NodeResult{Next: next}
	}
}

type edge struct {
	from, to string
	weight   float64
}

// buildFlow adds nodes in the order given, links edges in the order given,
// and sets the first node as the entry.
func buildFlow(t *testing.T, handlers map[string]any, order []string, edges []edge) *graph.Flow {
	t.Helper()
	f := graph.NewFlow()
	for _, id := range order {
		n, err := graph.NewNode(id, handlers[id])
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Add(n); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range edges {
		if err := f.Link(e.from, e.to, e.weight, 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Entry(order[0]); err != nil {
		t.Fatal(err)
	}
	return f
}

func newTestExecutor() *Executor {
	return NewExecutor(knowledge.New(), registry.New())
}

func emptyContext() types.Context {
	return types.NewContext(knowledge.New(), registry.New())
}

func TestExecuteRejectsInvalidFlow(t *testing.T) {
	_, err := newTestExecutor().Execute(graph.NewFlow(), emptyContext())
	if !errors.Is(err, graph.ErrEmptyFlow) {
		t.Fatalf("err = %v, want ErrEmptyFlow", err)
	}
}

func TestExecuteRejectsWrongHandlerType(t *testing.T) {
	f := buildFlow(t, map[string]any{"a": func() {}}, []string{"a"}, nil)
	_, err := newTestExecutor().Execute(f, emptyContext())
	if err == nil {
		t.Fatal("expected an error for a handler that is not types.NodeHandler")
	}
}

func TestExecuteFollowsEdgesToTheEnd(t *testing.T) {
	var log []string
	f := buildFlow(t,
		map[string]any{
			"a": recorder(&log, "a", 1, ""),
			"b": recorder(&log, "b", 2, ""),
			"c": recorder(&log, "c", 3, ""),
		},
		[]string{"a", "b", "c"},
		[]edge{{"a", "b", 1}, {"b", "c", 1}},
	)
	sig, err := newTestExecutor().Execute(f, emptyContext())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b", "c"}; !reflect.DeepEqual(log, want) {
		t.Fatalf("visited %v, want %v", log, want)
	}
	// Each node sees the previous node's output.
	if want := (core.SparseVector{1: 1, 2: 1, 3: 1}); !reflect.DeepEqual(sig.Vector, want) {
		t.Fatalf("final vector %v, want %v", sig.Vector, want)
	}
}

func TestExecuteChoosesHighestWeightEdge(t *testing.T) {
	var log []string
	f := buildFlow(t,
		map[string]any{
			"a":    recorder(&log, "a", 1, ""),
			"low":  recorder(&log, "low", 2, ""),
			"high": recorder(&log, "high", 3, ""),
		},
		[]string{"a", "low", "high"},
		[]edge{{"a", "low", 0.2}, {"a", "high", 0.9}},
	)
	if _, err := newTestExecutor().Execute(f, emptyContext()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "high"}; !reflect.DeepEqual(log, want) {
		t.Fatalf("visited %v, want %v", log, want)
	}
}

func TestExecuteEdgeTieGoesToFirstLinked(t *testing.T) {
	for _, tc := range []struct {
		name  string
		edges []edge
		want  string
	}{
		{"x first", []edge{{"a", "x", 0.5}, {"a", "y", 0.5}}, "x"},
		{"y first", []edge{{"a", "y", 0.5}, {"a", "x", 0.5}}, "y"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var log []string
			f := buildFlow(t,
				map[string]any{
					"a": recorder(&log, "a", 1, ""),
					"x": recorder(&log, "x", 2, ""),
					"y": recorder(&log, "y", 3, ""),
				},
				[]string{"a", "x", "y"},
				tc.edges,
			)
			if _, err := newTestExecutor().Execute(f, emptyContext()); err != nil {
				t.Fatal(err)
			}
			if want := []string{"a", tc.want}; !reflect.DeepEqual(log, want) {
				t.Fatalf("visited %v, want %v", log, want)
			}
		})
	}
}

func TestExecuteNextOverridesEdges(t *testing.T) {
	var log []string
	f := buildFlow(t,
		map[string]any{
			"a":    recorder(&log, "a", 1, "jump"),
			"edge": recorder(&log, "edge", 2, ""),
			"jump": recorder(&log, "jump", 3, ""),
		},
		[]string{"a", "edge", "jump"},
		[]edge{{"a", "edge", 1}},
	)
	if _, err := newTestExecutor().Execute(f, emptyContext()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "jump"}; !reflect.DeepEqual(log, want) {
		t.Fatalf("visited %v, want %v", log, want)
	}
}

func TestExecuteUnknownNextFallsBackToEdges(t *testing.T) {
	var log []string
	f := buildFlow(t,
		map[string]any{
			"a":    recorder(&log, "a", 1, "missing"),
			"edge": recorder(&log, "edge", 2, ""),
		},
		[]string{"a", "edge"},
		[]edge{{"a", "edge", 1}},
	)
	if _, err := newTestExecutor().Execute(f, emptyContext()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "edge"}; !reflect.DeepEqual(log, want) {
		t.Fatalf("visited %v, want %v", log, want)
	}
}

func TestExecuteStopsCycles(t *testing.T) {
	var log []string
	f := buildFlow(t,
		map[string]any{
			"a": recorder(&log, "a", 1, ""),
			"b": recorder(&log, "b", 2, ""),
		},
		[]string{"a", "b"},
		[]edge{{"a", "b", 1}, {"b", "a", 1}},
	)
	_, err := newTestExecutor().Execute(f, emptyContext())
	if !errors.Is(err, ErrCycleDetected) {
		t.Fatalf("err = %v, want ErrCycleDetected", err)
	}
	// "a" runs maxVisits times and is refused on its next visit;
	// "b" runs after each run of "a".
	if got, want := len(log), 2*maxVisits; got != want {
		t.Fatalf("ran %d handlers, want %d", got, want)
	}
}

func TestExecuteIsDeterministic(t *testing.T) {
	reg := registry.New()
	for _, c := range []string{"lang.go", "topic.errors", "topic.wrap"} {
		reg.ID(c)
	}
	mk := func() (*graph.Flow, *[]string) {
		var log []string
		return buildFlow(t,
			map[string]any{
				"a": recorder(&log, "a", 7, ""),
				"b": recorder(&log, "b", 8, ""),
				"c": recorder(&log, "c", 9, ""),
			},
			[]string{"a", "b", "c"},
			[]edge{{"a", "b", 0.5}, {"a", "c", 0.5}},
		), &log
	}
	run := func() (core.Signal, []string) {
		f, log := mk()
		ctx := types.NewContext(knowledge.New(), reg)
		ctx.Set(queryKey, "go errors wrap")
		sig, err := NewExecutor(knowledge.New(), reg).Execute(f, ctx)
		if err != nil {
			t.Fatal(err)
		}
		return sig, *log
	}
	sig1, log1 := run()
	for i := 0; i < 20; i++ {
		sig2, log2 := run()
		if !reflect.DeepEqual(log1, log2) || !reflect.DeepEqual(sig1.Vector, sig2.Vector) ||
			sig1.Confidence != sig2.Confidence {
			t.Fatalf("run %d differs: %v %v vs %v %v", i, log1, sig1.Vector, log2, sig2.Vector)
		}
	}
}
