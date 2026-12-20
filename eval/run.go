package eval

import (
	"fmt"
	"io"
)

// Subject answers inputs. Answer must be deterministic: the same input gives
// the same Outcome.
type Subject interface {
	Answer(input string) (Outcome, error)
}

// SubjectFunc adapts a function to Subject.
type SubjectFunc func(input string) (Outcome, error)

// Answer calls f.
func (f SubjectFunc) Answer(input string) (Outcome, error) { return f(input) }

// Result is one case after it ran.
type Result struct {
	Case    Case
	Outcome Outcome
	// Err is set if the subject failed; every expectation then fails.
	Err    error
	Checks []Check
	// Score is the share of expectations met, in [0, 1].
	Score float64
}

// Pass reports whether every expectation was met.
func (r Result) Pass() bool {
	return r.Err == nil && r.Score == 1
}

// Report is the result of running a set of cases, in case order.
type Report struct {
	Results []Result
}

// Run answers every case with s, in order, and scores it.
func Run(s Subject, cases []Case) Report {
	rep := Report{Results: make([]Result, 0, len(cases))}
	for _, c := range cases {
		r := Result{Case: c}
		o, err := s.Answer(c.Input)
		if err != nil {
			r.Err = err
			r.Checks = Score(c, Outcome{})
			for i := range r.Checks {
				r.Checks[i].Pass = false
				r.Checks[i].Got = "error: " + err.Error()
			}
		} else {
			r.Outcome = o
			r.Checks = Score(c, o)
		}
		if r.Err == nil {
			r.Score = Fraction(r.Checks)
		}
		rep.Results = append(rep.Results, r)
	}
	return rep
}

// Passed counts the cases that met every expectation.
func (rep Report) Passed() int {
	n := 0
	for _, r := range rep.Results {
		if r.Pass() {
			n++
		}
	}
	return n
}

// AllPassed reports whether every case passed. An empty report has not passed.
func (rep Report) AllPassed() bool {
	return len(rep.Results) > 0 && rep.Passed() == len(rep.Results)
}

// Score is the mean case score, in [0, 1]. An empty report scores 0.
func (rep Report) Score() float64 {
	if len(rep.Results) == 0 {
		return 0
	}
	sum := 0.0
	for _, r := range rep.Results {
		sum += r.Score
	}
	return sum / float64(len(rep.Results))
}

// Failed returns the results that did not pass, in case order.
func (rep Report) Failed() []Result {
	var out []Result
	for _, r := range rep.Results {
		if !r.Pass() {
			out = append(out, r)
		}
	}
	return out
}

// WriteText writes one line per case, the failing expectations under it,
// and a summary line:
//
//	PASS handle-errors
//	FAIL read-file
//	     match: want go.files.read, got go.errors.check
//	1/2 cases passed, score 0.500
func (rep Report) WriteText(w io.Writer) error {
	for _, r := range rep.Results {
		status := "PASS"
		if !r.Pass() {
			status = "FAIL"
		}
		if _, err := fmt.Fprintf(w, "%s %s\n", status, r.Case.Name); err != nil {
			return err
		}
		for _, ch := range r.Checks {
			if ch.Pass {
				continue
			}
			if _, err := fmt.Fprintf(w, "     %s: want %s, got %s\n", ch.Kind, ch.Want, ch.Got); err != nil {
				return err
			}
		}
	}
	_, err := fmt.Fprintf(w, "%d/%d cases passed, score %.3f\n",
		rep.Passed(), len(rep.Results), rep.Score())
	return err
}
