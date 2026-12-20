package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/leraniode/imnetia/eval"
)

// TestCases runs the verify cases through the harness, as `go run` does.
func TestCases(t *testing.T) {
	var out strings.Builder
	if err := run(nil, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}

func TestCasesFileIsValid(t *testing.T) {
	cases, err := eval.LoadJSONL(strings.NewReader(casesJSONL))
	if err != nil {
		t.Fatal(err)
	}
	if len(eval.Filter(cases, eval.Verify)) == 0 {
		t.Fatal("no verify cases")
	}
}

func TestAnswer(t *testing.T) {
	for _, tc := range []struct {
		question string
		want     string
	}{
		{"how do I recover from a panic", "(go.errors.panic)"},
		{"tell me about golang", "I don't know."},
	} {
		var out strings.Builder
		if err := run(strings.Fields(tc.question), &out); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), tc.want) {
			t.Errorf("%q answered\n%s\nwant it to contain %q", tc.question, out.String(), tc.want)
		}
	}
}

// Naming the language changes nothing: understand removes it.
func TestLanguageWordDoesNotChangeTheAnswer(t *testing.T) {
	s, err := newSubject()
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"how do I wrap an error",
		"how do I handle errors",
		"combine multiple errors into one",
	} {
		plain, err := s.Answer(q)
		if err != nil {
			t.Fatal(err)
		}
		for _, suffix := range []string{" in go", " in golang"} {
			withLang, err := s.Answer(q + suffix)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(plain, withLang) {
				t.Errorf("%q: %+v\n%q: %+v", q, plain, q+suffix, withLang)
			}
		}
	}
}

// Every unit is reachable: its own concepts, typed as words, match it.
func TestEveryUnitIsReachable(t *testing.T) {
	s, err := newSubject()
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range units {
		q := strings.Join(u.concepts, " ")
		o, err := s.Answer(q)
		if err != nil {
			t.Fatal(err)
		}
		if o.Unknown || o.Match != u.id {
			t.Errorf("%q: got %+v, want a match on %s", q, o, u.id)
		}
	}
}

// Building twice gives the same registry: concepts are registered in sorted
// order, never in map order.
func TestBuildIsDeterministic(t *testing.T) {
	reg1, _, err := build()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		reg2, _, err := build()
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range sortedKeys(concepts) {
			a, _ := reg1.Resolve(name)
			b, _ := reg2.Resolve(name)
			if a != b {
				t.Fatalf("build %d: %s has index %d, first build %d", i, name, b, a)
			}
		}
	}
}
