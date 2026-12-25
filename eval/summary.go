package eval

import "fmt"

// Summary is a report reduced to the two numbers that matter for an
// ingence that may abstain, plus how much it says when it answers.
//
// Right answers and correct refusals are counted separately and must be
// reported together: a subject can raise either one by giving up the other.
type Summary struct {
	// Answerable counts cases that expect a match (and not Unknown).
	Answerable int
	// Right counts answerable cases whose outcome did not abstain and whose
	// match was the expected one.
	Right int
	// WronglyRefused counts answerable cases where the subject abstained.
	WronglyRefused int

	// Unanswerable counts cases that expect Unknown.
	Unanswerable int
	// Refused counts unanswerable cases where the subject abstained.
	Refused int

	// Answers counts outcomes that did not abstain, over every case.
	Answers int
	// Units is the total number of fragments over those answers.
	Units int
}

// Summarize counts rep. A case whose subject returned an error counts in
// its denominator only: an error is neither a right answer nor a refusal.
func Summarize(rep Report) Summary {
	var s Summary
	for _, r := range rep.Results {
		e := r.Case.Expect
		switch {
		case e.Unknown:
			s.Unanswerable++
		case e.Match != "":
			s.Answerable++
		}
		if r.Err != nil {
			continue
		}
		o := r.Outcome
		if o.Unknown {
			switch {
			case e.Unknown:
				s.Refused++
			case e.Match != "":
				s.WronglyRefused++
			}
			continue
		}
		s.Answers++
		s.Units += len(o.Fragments)
		if !e.Unknown && e.Match != "" && o.Match == e.Match {
			s.Right++
		}
	}
	return s
}

// UnitsPerAnswer is the mean number of fragments per answer; 0 with no
// answers.
func (s Summary) UnitsPerAnswer() float64 {
	if s.Answers == 0 {
		return 0
	}
	return float64(s.Units) / float64(s.Answers)
}

// String gives the summary on one line:
//
//	right 36/71, refused 22/45, 3.1 units per answer
func (s Summary) String() string {
	return fmt.Sprintf("right %d/%d, refused %d/%d, %.1f units per answer",
		s.Right, s.Answerable, s.Refused, s.Unanswerable, s.UnitsPerAnswer())
}
