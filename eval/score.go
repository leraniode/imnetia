package eval

import (
	"fmt"
	"strings"
)

// Outcome is what a Subject did with one input: the observable result the
// scorer compares against a case. Fields a runtime cannot produce stay zero.
type Outcome struct {
	// Match is the ID of the best-matching prototype, "" if none.
	Match string

	// Fragments are the IDs of the fragments in the response, best first.
	Fragments []string

	// Route is the name of the flow that produced the response.
	Route string

	// Unknown reports that the subject abstained. Match and Fragments may
	// still be set, for diagnosis, but an abstaining outcome never passes a
	// match or contains expectation.
	Unknown bool
}

// Kind names one kind of expectation.
type Kind string

const (
	KindMatch    Kind = "match"
	KindContains Kind = "contains"
	KindRoute    Kind = "route"
	KindUnknown  Kind = "unknown"
)

// Check is the result of one expectation.
type Check struct {
	Kind Kind
	Pass bool
	Want string
	Got  string
}

// Score compares an outcome with what c expects. It returns one Check per
// expectation, in the fixed order match, contains, route, unknown.
func Score(c Case, o Outcome) []Check {
	e := c.Expect
	var checks []Check

	if e.Match != "" {
		checks = append(checks, Check{
			Kind: KindMatch,
			Pass: !o.Unknown && o.Match == e.Match,
			Want: e.Match,
			Got:  describeMatch(o),
		})
	}

	if len(e.Contains) > 0 {
		have := make(map[string]bool, len(o.Fragments))
		for _, id := range o.Fragments {
			have[id] = true
		}
		var missing []string
		for _, id := range e.Contains {
			if !have[id] {
				missing = append(missing, id)
			}
		}
		got := "[" + strings.Join(o.Fragments, ", ") + "]"
		if len(missing) > 0 {
			got += " missing [" + strings.Join(missing, ", ") + "]"
		}
		if o.Unknown {
			got += " (abstained)"
		}
		checks = append(checks, Check{
			Kind: KindContains,
			Pass: !o.Unknown && len(missing) == 0,
			Want: "[" + strings.Join(e.Contains, ", ") + "]",
			Got:  got,
		})
	}

	if e.Route != "" {
		checks = append(checks, Check{
			Kind: KindRoute,
			Pass: o.Route == e.Route,
			Want: e.Route,
			Got:  orNone(o.Route),
		})
	}

	if e.Unknown {
		checks = append(checks, Check{
			Kind: KindUnknown,
			Pass: o.Unknown,
			Want: "abstain",
			Got:  describeMatch(o),
		})
	}

	return checks
}

// Fraction is the share of checks that pass, in [0, 1]. No checks scores 0.
func Fraction(checks []Check) float64 {
	if len(checks) == 0 {
		return 0
	}
	met := 0
	for _, ch := range checks {
		if ch.Pass {
			met++
		}
	}
	return float64(met) / float64(len(checks))
}

func describeMatch(o Outcome) string {
	if o.Unknown {
		if o.Match != "" {
			return fmt.Sprintf("abstained (best %s)", o.Match)
		}
		return "abstained"
	}
	return orNone(o.Match)
}

func orNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}
