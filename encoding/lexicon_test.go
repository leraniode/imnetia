package encoding

import (
	"reflect"
	"testing"

	"github.com/leraniode/x/centrix/core"
)

func v2() (*Encoder, func(string) core.FeatureIndex) {
	reg := buildRegistry()
	enc := New(reg, WithLexicon(EnglishCore()))
	idx := func(name string) core.FeatureIndex {
		i, ok := reg.Resolve(name)
		if !ok {
			panic(name)
		}
		return i
	}
	return enc, idx
}

func TestNegatedConceptMovesToItsRegion(t *testing.T) {
	enc, idx := v2()
	r := enc.EncodeText("do not write the file")
	want := core.SparseVector{enc.Negated(idx("concept.write")): 1, enc.Negated(idx("concept.file")): 1}
	if !reflect.DeepEqual(r.Vector, want) {
		t.Fatalf("vector %v, want %v", r.Vector, want)
	}
	if got := enc.Negated(idx("concept.write")); got != idx("concept.write")+12 {
		t.Errorf("Negated = %d, want index + registry size (12)", got)
	}
}

func TestNegationAndPlainEncodeDifferently(t *testing.T) {
	enc, _ := v2()
	a := enc.Encode("write the file")
	b := enc.Encode("do not write the file")
	if reflect.DeepEqual(a, b) {
		t.Fatalf("negated and plain inputs encode the same: %v", a)
	}
}

func TestNegationScopeEnds(t *testing.T) {
	enc, idx := v2()
	for _, tc := range []struct {
		in      string
		negated []string
		plain   []string
	}{
		// a boundary closes the scope
		{"not python. write the file", []string{"lang.python"}, []string{"concept.write", "concept.file"}},
		// a terminator closes the scope
		{"not python but go", []string{"lang.python"}, []string{"lang.go"}},
		// at most 5 resolved content tokens
		{"not python go string reverse file write", []string{"lang.python", "lang.go", "concept.string", "concept.reverse", "concept.file"}, []string{"concept.write"}},
		// unknown words do not use up the window
		{"never xyzzy florp quux zork plugh write", []string{"concept.write"}, nil},
		// an even number of open scopes is plain
		{"not without error", nil, []string{"concept.error"}},
		// scope runs forward only
		{"write the file, not", nil, []string{"concept.write", "concept.file"}},
	} {
		v := enc.Encode(tc.in)
		want := core.SparseVector{}
		for _, n := range tc.negated {
			want[enc.Negated(idx(n))] = 1
		}
		for _, n := range tc.plain {
			want[idx(n)] = 1
		}
		if !reflect.DeepEqual(v, want) {
			t.Errorf("%q: %v, want %v", tc.in, enc.Decode(v), enc.Decode(want))
		}
	}
}

func TestMultiWordNegator(t *testing.T) {
	enc, idx := v2()
	v := enc.Encode("does not handle")
	if v[enc.Negated(idx("concept.handle"))] != 1 || len(v) != 1 {
		t.Fatalf("got %v", enc.Decode(v))
	}
}

func TestMarkersAreNotInTheVector(t *testing.T) {
	enc, idx := v2()
	r := enc.EncodeText("Why, and how, can I reverse a string?")
	if want := []string{"q.how", "q.modal", "q.why"}; !reflect.DeepEqual(r.Markers, want) {
		t.Errorf("markers %v, want %v", r.Markers, want)
	}
	want := core.SparseVector{idx("concept.reverse"): 1, idx("concept.string"): 1}
	if !reflect.DeepEqual(r.Vector, want) {
		t.Errorf("vector %v, want %v", enc.Decode(r.Vector), enc.Decode(want))
	}
}

func TestTokenFates(t *testing.T) {
	enc, _ := v2()
	r := enc.EncodeText("how not to read files, xyzzy")
	var got []string
	for _, tok := range r.Tokens {
		s := tok.Text + ":" + string(tok.Fate)
		if tok.Negated {
			s += "!"
		}
		got = append(got, s)
	}
	want := []string{"how:marker", "not:negator", "to:stop", "read:alias!", "files:suffix!", "xyzzy:unknown"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fates %v\nwant  %v", got, want)
	}
}

func TestWithoutLexiconEncodingIsV1(t *testing.T) {
	reg := buildRegistry()
	v1, lex := New(reg), New(reg, WithLexicon(Lexicon{}))
	for _, in := range []string{"do not write the file", "how do I reverse a string in python", "nil pointer error handling"} {
		r := v1.EncodeText(in)
		if len(r.Markers) != 0 {
			t.Errorf("%q: v1 has markers %v", in, r.Markers)
		}
		if !reflect.DeepEqual(r.Vector, lex.Encode(in)) {
			t.Errorf("%q: empty lexicon differs from v1", in)
		}
	}
	if got := v1.Encode("do not write the file"); len(got) != 2 {
		t.Errorf("v1 must ignore negation: %v", v1.Decode(got))
	}
}

func TestDecodeNamesNegatedFeatures(t *testing.T) {
	enc, idx := v2()
	names := enc.Decode(core.SparseVector{enc.Negated(idx("concept.write")): 1, idx("concept.file"): 1})
	if want := []string{"concept.file", "!concept.write"}; !reflect.DeepEqual(names, want) {
		t.Errorf("Decode = %v, want %v", names, want)
	}
}

func TestEnglishCoreIsACopy(t *testing.T) {
	a := EnglishCore()
	a.Negators[0] = "changed"
	a.Markers["how"] = "changed"
	if b := EnglishCore(); b.Negators[0] == "changed" || b.Markers["how"] == "changed" {
		t.Error("EnglishCore returned shared state")
	}
}
