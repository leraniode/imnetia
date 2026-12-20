package eval_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/leraniode/imnetia/eval"
)

func verifyCase(name string, e eval.Expect) eval.Case {
	return eval.Case{Name: name, Input: "some input", Expect: e, Split: eval.Verify}
}

// ─── Validate ────────────────────────────────────────────────────────────────

func TestValidate(t *testing.T) {
	ok := verifyCase("ok", eval.Expect{Match: "a"})
	for _, tc := range []struct {
		name   string
		mutate func(*eval.Case)
		want   string // "" means valid
	}{
		{"valid match", func(c *eval.Case) {}, ""},
		{"valid route and unknown", func(c *eval.Case) { c.Expect = eval.Expect{Route: "r", Unknown: true} }, ""},
		{"empty name", func(c *eval.Case) { c.Name = "" }, "name is empty"},
		{"empty input", func(c *eval.Case) { c.Input = "" }, "input is empty"},
		{"missing split", func(c *eval.Case) { c.Split = "" }, "split"},
		{"bad split", func(c *eval.Case) { c.Split = "test" }, "split"},
		{"empty expect", func(c *eval.Case) { c.Expect = eval.Expect{} }, "expect is empty"},
		{"unknown and match", func(c *eval.Case) { c.Expect.Unknown = true }, "contradicts"},
		{"unknown and contains", func(c *eval.Case) {
			c.Expect = eval.Expect{Unknown: true, Contains: []string{"f"}}
		}, "contradicts"},
		{"empty fragment id", func(c *eval.Case) { c.Expect.Contains = []string{""} }, "empty fragment"},
		{"duplicate fragment id", func(c *eval.Case) { c.Expect.Contains = []string{"f", "f"} }, "twice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := ok
			tc.mutate(&c)
			err := c.Validate()
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if !errors.Is(err, eval.ErrInvalidCase) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want ErrInvalidCase mentioning %q", err, tc.want)
			}
		})
	}
}

func TestValidateAllRejectsDuplicateNames(t *testing.T) {
	c := verifyCase("same", eval.Expect{Match: "a"})
	if err := eval.ValidateAll([]eval.Case{c, c}); !errors.Is(err, eval.ErrInvalidCase) {
		t.Fatalf("err = %v, want ErrInvalidCase", err)
	}
}

func TestFilterKeepsOrder(t *testing.T) {
	cases := []eval.Case{
		{Name: "a", Split: eval.Verify},
		{Name: "b", Split: eval.Train},
		{Name: "c", Split: eval.Verify},
	}
	var names []string
	for _, c := range eval.Filter(cases, eval.Verify) {
		names = append(names, c.Name)
	}
	if want := []string{"a", "c"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("Filter = %v, want %v", names, want)
	}
}

// ─── LoadJSONL ───────────────────────────────────────────────────────────────

func TestLoadJSONL(t *testing.T) {
	in := `{"name":"handle","input":"how do I handle errors in go","expect":{"match":"go.errors.check"},"split":"verify"}

{"name":"read","input":"read a file","expect":{"contains":["go.files.read"],"route":"main"},"split":"train"}
{"name":"nonsense","input":"xyzzy","expect":{"unknown":true},"split":"heldout"}
`
	cases, err := eval.LoadJSONL(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := []eval.Case{
		{Name: "handle", Input: "how do I handle errors in go", Expect: eval.Expect{Match: "go.errors.check"}, Split: eval.Verify},
		{Name: "read", Input: "read a file", Expect: eval.Expect{Contains: []string{"go.files.read"}, Route: "main"}, Split: eval.Train},
		{Name: "nonsense", Input: "xyzzy", Expect: eval.Expect{Unknown: true}, Split: eval.Heldout},
	}
	if !reflect.DeepEqual(cases, want) {
		t.Fatalf("got  %+v\nwant %+v", cases, want)
	}
}

func TestLoadJSONLErrors(t *testing.T) {
	good := `{"name":"a","input":"x","expect":{"match":"m"},"split":"verify"}`
	for _, tc := range []struct {
		name, in, want string
	}{
		{"unknown field", `{"name":"a","input":"x","expect":{"match":"m"},"split":"verify","extra":1}`, "line 1"},
		{"unknown expect field", `{"name":"a","input":"x","expect":{"matches":"m"},"split":"verify"}`, "line 1"},
		{"two values on a line", good + " {}", "line 1: more than one"},
		{"not json", good + "\nnot json", "line 2"},
		{"invalid case names its line", good + "\n" + `{"name":"b","input":"","expect":{"match":"m"},"split":"verify"}`, "line 2"},
		{"duplicate names", good + "\n" + good, "used twice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := eval.LoadJSONL(strings.NewReader(tc.in))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestLoadJSONLEmpty(t *testing.T) {
	cases, err := eval.LoadJSONL(strings.NewReader("\n\n"))
	if err != nil || len(cases) != 0 {
		t.Fatalf("got %v, %v; want no cases and no error", cases, err)
	}
}

// ─── Score ───────────────────────────────────────────────────────────────────

func passes(checks []eval.Check) []bool {
	out := make([]bool, len(checks))
	for i, ch := range checks {
		out[i] = ch.Pass
	}
	return out
}

func TestScore(t *testing.T) {
	for _, tc := range []struct {
		name   string
		expect eval.Expect
		got    eval.Outcome
		want   []bool
	}{
		{"match pass", eval.Expect{Match: "a"}, eval.Outcome{Match: "a"}, []bool{true}},
		{"match wrong", eval.Expect{Match: "a"}, eval.Outcome{Match: "b"}, []bool{false}},
		{"match but abstained", eval.Expect{Match: "a"}, eval.Outcome{Match: "a", Unknown: true}, []bool{false}},
		{"contains all, any order", eval.Expect{Contains: []string{"x", "y"}},
			eval.Outcome{Fragments: []string{"y", "z", "x"}}, []bool{true}},
		{"contains missing one", eval.Expect{Contains: []string{"x", "y"}},
			eval.Outcome{Fragments: []string{"x"}}, []bool{false}},
		{"contains but abstained", eval.Expect{Contains: []string{"x"}},
			eval.Outcome{Fragments: []string{"x"}, Unknown: true}, []bool{false}},
		{"route pass", eval.Expect{Route: "main"}, eval.Outcome{Route: "main"}, []bool{true}},
		{"route wrong", eval.Expect{Route: "main"}, eval.Outcome{Route: "other"}, []bool{false}},
		{"unknown pass", eval.Expect{Unknown: true}, eval.Outcome{Unknown: true}, []bool{true}},
		{"unknown but answered", eval.Expect{Unknown: true}, eval.Outcome{Match: "a"}, []bool{false}},
		{"route still scored when abstaining", eval.Expect{Route: "main", Unknown: true},
			eval.Outcome{Route: "main", Unknown: true}, []bool{true, true}},
		{"fixed order", eval.Expect{Match: "a", Contains: []string{"x"}, Route: "main"},
			eval.Outcome{Match: "a", Route: "other"}, []bool{true, false, false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks := eval.Score(verifyCase("c", tc.expect), tc.got)
			if got := passes(checks); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("passes = %v, want %v (checks %+v)", got, tc.want, checks)
			}
		})
	}
}

func TestScoreKindsInOrder(t *testing.T) {
	c := verifyCase("c", eval.Expect{Match: "a", Contains: []string{"x"}, Route: "r"})
	var kinds []eval.Kind
	for _, ch := range eval.Score(c, eval.Outcome{}) {
		kinds = append(kinds, ch.Kind)
	}
	want := []eval.Kind{eval.KindMatch, eval.KindContains, eval.KindRoute}
	if !reflect.DeepEqual(kinds, want) {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}
}

func TestScoreNamesMissingFragments(t *testing.T) {
	c := verifyCase("c", eval.Expect{Contains: []string{"x", "y"}})
	ch := eval.Score(c, eval.Outcome{Fragments: []string{"x"}})[0]
	if !strings.Contains(ch.Got, "missing [y]") {
		t.Fatalf("Got = %q, want it to name the missing fragment", ch.Got)
	}
}

func TestFraction(t *testing.T) {
	for _, tc := range []struct {
		checks []eval.Check
		want   float64
	}{
		{nil, 0},
		{[]eval.Check{{Pass: true}}, 1},
		{[]eval.Check{{Pass: true}, {Pass: false}, {Pass: true}, {Pass: false}}, 0.5},
	} {
		if got := eval.Fraction(tc.checks); got != tc.want {
			t.Errorf("Fraction(%v) = %v, want %v", tc.checks, got, tc.want)
		}
	}
}

// ─── Run and Report ──────────────────────────────────────────────────────────

func TestRunAndReport(t *testing.T) {
	answers := map[string]eval.Outcome{
		"greet": {Match: "intent.greet"},
		"bye":   {Match: "intent.greet"},
		"blah":  {Unknown: true},
	}
	subject := eval.SubjectFunc(func(input string) (eval.Outcome, error) {
		if input == "boom" {
			return eval.Outcome{}, errors.New("engine exploded")
		}
		return answers[input], nil
	})
	cases := []eval.Case{
		{Name: "greet", Input: "greet", Expect: eval.Expect{Match: "intent.greet"}, Split: eval.Verify},
		{Name: "bye", Input: "bye", Expect: eval.Expect{Match: "intent.bye", Route: ""}, Split: eval.Verify},
		{Name: "blah", Input: "blah", Expect: eval.Expect{Unknown: true}, Split: eval.Verify},
		{Name: "boom", Input: "boom", Expect: eval.Expect{Match: "x", Route: "main"}, Split: eval.Verify},
	}

	rep := eval.Run(subject, cases)

	if got := rep.Passed(); got != 2 {
		t.Fatalf("Passed = %d, want 2", got)
	}
	if rep.AllPassed() {
		t.Fatal("AllPassed = true with failures")
	}
	if got := rep.Score(); got != 0.5 {
		t.Fatalf("Score = %v, want 0.5", got)
	}
	var failed []string
	for _, r := range rep.Failed() {
		failed = append(failed, r.Case.Name)
	}
	if want := []string{"bye", "boom"}; !reflect.DeepEqual(failed, want) {
		t.Fatalf("Failed = %v, want %v", failed, want)
	}

	boom := rep.Results[3]
	if boom.Err == nil || boom.Score != 0 || boom.Pass() {
		t.Fatalf("an erroring case must fail with score 0: %+v", boom)
	}
	if len(boom.Checks) != 2 || boom.Checks[0].Pass || boom.Checks[1].Pass {
		t.Fatalf("an erroring case must fail every expectation: %+v", boom.Checks)
	}

	var sb strings.Builder
	if err := rep.WriteText(&sb); err != nil {
		t.Fatal(err)
	}
	want := `PASS greet
FAIL bye
     match: want intent.bye, got intent.greet
PASS blah
FAIL boom
     match: want x, got error: engine exploded
     route: want main, got error: engine exploded
2/4 cases passed, score 0.500
`
	if sb.String() != want {
		t.Fatalf("WriteText:\n%s\nwant:\n%s", sb.String(), want)
	}
}

func TestEmptyReport(t *testing.T) {
	rep := eval.Run(eval.SubjectFunc(func(string) (eval.Outcome, error) {
		return eval.Outcome{}, nil
	}), nil)
	if rep.AllPassed() || rep.Score() != 0 || rep.Passed() != 0 {
		t.Fatalf("empty report: AllPassed=%v Score=%v Passed=%d", rep.AllPassed(), rep.Score(), rep.Passed())
	}
}
