package eval

import (
	"errors"
	"strings"
	"testing"
)

var errTest = errors.New("test")

func TestSummarize(t *testing.T) {
	cases := []Case{
		{Name: "a", Input: "a", Expect: Expect{Match: "x"}, Split: Verify},
		{Name: "b", Input: "b", Expect: Expect{Match: "y"}, Split: Verify},
		{Name: "c", Input: "c", Expect: Expect{Match: "z"}, Split: Verify},
		{Name: "d", Input: "d", Expect: Expect{Unknown: true}, Split: Verify},
		{Name: "e", Input: "e", Expect: Expect{Unknown: true}, Split: Verify},
	}
	answers := map[string]Outcome{
		"a": {Match: "x", Fragments: []string{"x", "q"}},      // right, 2 units
		"b": {Match: "x", Fragments: []string{"x"}},           // wrong, 1 unit
		"c": {Unknown: true},                                  // refused an answerable one
		"d": {Unknown: true},                                  // correctly refused
		"e": {Match: "x", Fragments: []string{"x", "q", "r"}}, // answered an unanswerable one, 3 units
	}
	rep := Run(SubjectFunc(func(in string) (Outcome, error) { return answers[in], nil }), cases)
	s := Summarize(rep)

	want := Summary{Answerable: 3, Right: 1, WronglyRefused: 1, Unanswerable: 2, Refused: 1, Answers: 3, Units: 6}
	if s != want {
		t.Fatalf("Summarize = %+v, want %+v", s, want)
	}
	if got := s.UnitsPerAnswer(); got != 2 {
		t.Errorf("UnitsPerAnswer = %v, want 2", got)
	}
	if got, want := s.String(), "right 1/3, refused 1/2, 2.0 units per answer"; got != want {
		t.Errorf("String = %q, want %q", got, want)
	}
}

func TestSummarizeErrorIsNeitherRightNorRefused(t *testing.T) {
	cases := []Case{
		{Name: "a", Input: "a", Expect: Expect{Match: "x"}, Split: Verify},
		{Name: "d", Input: "d", Expect: Expect{Unknown: true}, Split: Verify},
	}
	rep := Run(SubjectFunc(func(string) (Outcome, error) { return Outcome{Unknown: true}, errTest }), cases)
	s := Summarize(rep)
	if s.Right != 0 || s.Refused != 0 || s.Answers != 0 {
		t.Fatalf("errors must not count: %+v", s)
	}
}

func TestSummarizeEmpty(t *testing.T) {
	s := Summarize(Report{})
	if s.UnitsPerAnswer() != 0 || !strings.Contains(s.String(), "right 0/0") {
		t.Fatalf("empty summary: %+v %q", s, s.String())
	}
}
