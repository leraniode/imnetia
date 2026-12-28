package types_test

import (
	"reflect"
	"testing"

	"github.com/leraniode/imnetia/knowledge"
	"github.com/leraniode/imnetia/types"
	"github.com/leraniode/x/centrix/core"
	"github.com/leraniode/x/centrix/registry"
)

func TestContextValues(t *testing.T) {
	ctx := types.NewContext(nil, nil)
	if ctx.Has("k") {
		t.Fatal("new Context has a value")
	}
	if v, ok := ctx.Get("k"); ok || v != nil {
		t.Fatalf("Get on empty Context = %v, %v", v, ok)
	}
	ctx.Set("k", 3)
	if v, ok := ctx.Get("k"); !ok || v != 3 {
		t.Fatalf("Get = %v, %v; want 3, true", v, ok)
	}
	if !ctx.Has("k") {
		t.Fatal("Has = false after Set")
	}
	ctx.Set("k", "replaced")
	if got := ctx.String("k"); got != "replaced" {
		t.Fatalf("String = %q after overwrite", got)
	}
}

func TestContextCopiesShareValues(t *testing.T) {
	// The runtime passes Context by value to each handler; a value set by
	// one handler must be visible to the next.
	ctx := types.NewContext(nil, nil)
	cp := ctx
	cp.Set("seen", true)
	if !ctx.Bool("seen") {
		t.Fatal("a value set on a copy is not visible on the original")
	}
}

func TestContextTypedGetters(t *testing.T) {
	ctx := types.NewContext(nil, nil)
	vec := core.SparseVector{1: 0.5}
	ctx.Set("s", "text")
	ctx.Set("i", 7)
	ctx.Set("f", 2.5)
	ctx.Set("b", true)
	ctx.Set("v", vec)

	if got := ctx.String("s"); got != "text" {
		t.Errorf("String = %q", got)
	}
	if got := ctx.Int("i"); got != 7 {
		t.Errorf("Int = %d", got)
	}
	if got := ctx.Float("f"); got != 2.5 {
		t.Errorf("Float = %v", got)
	}
	if got := ctx.Bool("b"); !got {
		t.Errorf("Bool = %v", got)
	}
	if got := ctx.Vector("v"); !reflect.DeepEqual(got, vec) {
		t.Errorf("Vector = %v", got)
	}
}

func TestContextTypedGettersZeroOnMissingOrWrongType(t *testing.T) {
	ctx := types.NewContext(nil, nil)
	ctx.Set("wrong", struct{}{})
	ctx.Set("float-not-int", 1.0) // no numeric conversion
	for _, key := range []string{"missing", "wrong"} {
		if got := ctx.String(key); got != "" {
			t.Errorf("String(%q) = %q", key, got)
		}
		if got := ctx.Int(key); got != 0 {
			t.Errorf("Int(%q) = %d", key, got)
		}
		if got := ctx.Float(key); got != 0 {
			t.Errorf("Float(%q) = %v", key, got)
		}
		if got := ctx.Bool(key); got {
			t.Errorf("Bool(%q) = %v", key, got)
		}
		if got := ctx.Vector(key); got != nil {
			t.Errorf("Vector(%q) = %v", key, got)
		}
	}
	if got := ctx.Int("float-not-int"); got != 0 {
		t.Errorf("Int of a float64 = %d, want 0", got)
	}
}

func TestContextKnowledge(t *testing.T) {
	if _, err := types.NewContext(nil, nil).Knowledge("intent"); err == nil {
		t.Fatal("Knowledge without a store: want an error")
	}

	store := knowledge.New()
	entries := []knowledge.Entry{
		{ID: "low", Prototype: core.NewPrototype(core.SparseVector{1: 1}, 0.2)},
		{ID: "high", Prototype: core.NewPrototype(core.SparseVector{2: 1}, 0.9)},
	}
	if err := store.Load("intent", knowledge.Foundation, entries); err != nil {
		t.Fatal(err)
	}
	ctx := types.NewContext(store, nil)
	if ctx.Store() != store {
		t.Fatal("Store does not return the store given to NewContext")
	}

	got, err := ctx.Knowledge("intent")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range got {
		ids = append(ids, e.ID)
	}
	if want := []string{"high", "low"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("Knowledge order %v, want %v (weight descending)", ids, want)
	}

	if _, err := ctx.Knowledge("missing"); err == nil {
		t.Fatal("Knowledge of an unknown domain: want an error")
	}
}

func TestContextFeatureName(t *testing.T) {
	if got := types.NewContext(nil, nil).FeatureName(0); got != "?" {
		t.Fatalf("FeatureName without a registry = %q, want ?", got)
	}

	reg := registry.New()
	id := reg.ID("lang.go")
	ctx := types.NewContext(nil, reg)
	if ctx.Reg() != reg {
		t.Fatal("Reg does not return the registry given to NewContext")
	}
	if got := ctx.FeatureName(id); got != "lang.go" {
		t.Fatalf("FeatureName(%d) = %q, want lang.go", id, got)
	}
	if got := ctx.FeatureName(id + 100); got != "?" {
		t.Fatalf("FeatureName of an unregistered index = %q, want ?", got)
	}
}

func TestContextMarkers(t *testing.T) {
	c := types.NewContext(nil, nil)
	if c.Markers() != nil || c.HasMarker("q.how") {
		t.Fatal("new context has markers")
	}
	in := []string{"q.how", "q.why"}
	c.SetMarkers(in)
	in[0] = "changed"
	if got := c.Markers(); len(got) != 2 || got[0] != "q.how" || got[1] != "q.why" {
		t.Fatalf("Markers = %v; SetMarkers must copy", got)
	}
	got := c.Markers()
	got[0] = "changed"
	if !c.HasMarker("q.how") || c.HasMarker("changed") || c.HasMarker("q.what") {
		t.Fatal("Markers must return a copy; HasMarker must match exactly")
	}
}
