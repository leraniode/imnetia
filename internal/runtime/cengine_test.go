package runtime

import (
	"reflect"
	"testing"

	"github.com/leraniode/imnetia/encoding"
	"github.com/leraniode/imnetia/knowledge"
	"github.com/leraniode/imnetia/types"
	"github.com/leraniode/x/centrix/core"
	"github.com/leraniode/x/centrix/registry"
)

func testRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	reg := registry.New()
	for _, c := range []string{"lang.go", "topic.errors"} {
		reg.ID(c)
	}
	if err := reg.AliasLastSegments("lang.go", "topic.errors"); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestProjectPrefersInputVector(t *testing.T) {
	reg := testRegistry(t)
	ctx := types.NewContext(knowledge.New(), reg)
	in := core.SparseVector{42: 0.5}
	ctx.Set(inputKey, in)
	ctx.Set(queryKey, "go errors")

	sig := newContextEngine(reg).Project(ctx)
	if !reflect.DeepEqual(sig.Vector, in) {
		t.Fatalf("vector %v, want the input vector %v", sig.Vector, in)
	}
	if sig.Confidence != 1 {
		t.Fatalf("confidence %v, want 1", sig.Confidence)
	}
}

func TestProjectEncodesQuery(t *testing.T) {
	reg := testRegistry(t)
	ctx := types.NewContext(knowledge.New(), reg)
	ctx.Set(queryKey, "go errors")

	sig := newContextEngine(reg).Project(ctx)
	want := encoding.New(reg).Encode("go errors")
	if len(want) == 0 {
		t.Fatal("test setup: the encoder found no concepts")
	}
	if !reflect.DeepEqual(sig.Vector, want) {
		t.Fatalf("vector %v, want the encoder's %v", sig.Vector, want)
	}
	if sig.Confidence != 1 {
		t.Fatalf("confidence %v, want 1", sig.Confidence)
	}
}

func TestProjectUnknownWordsGiveEmptySignal(t *testing.T) {
	reg := testRegistry(t)
	ctx := types.NewContext(knowledge.New(), reg)
	ctx.Set(queryKey, "zebra quokka")

	sig := newContextEngine(reg).Project(ctx)
	if len(sig.Vector) != 0 || sig.Confidence != 0 {
		t.Fatalf("got %v (confidence %v), want an empty signal with confidence 0",
			sig.Vector, sig.Confidence)
	}
}

func TestProjectNoInputGivesEmptySignal(t *testing.T) {
	reg := testRegistry(t)
	sig := newContextEngine(reg).Project(types.NewContext(knowledge.New(), reg))
	if len(sig.Vector) != 0 || sig.Confidence != 0 {
		t.Fatalf("got %v (confidence %v), want an empty signal with confidence 0",
			sig.Vector, sig.Confidence)
	}
}

func TestProjectNeverRegistersQueryWords(t *testing.T) {
	reg := testRegistry(t)
	before := reg.Len()
	ctx := types.NewContext(knowledge.New(), reg)
	ctx.Set(queryKey, "go errors zebra quokka")
	newContextEngine(reg).Project(ctx)
	if reg.Len() != before {
		t.Fatalf("registry grew from %d to %d concepts", before, reg.Len())
	}
}
