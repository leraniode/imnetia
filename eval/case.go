// Package eval is Imnetia's evaluation harness: cases, the one scorer, and
// reports.
//
// A Case gives an input and what the ingence is expected to do with it
// (decision D6): match a prototype, surface certain fragments, take a route,
// or abstain. A Subject answers inputs with an Outcome. Score compares a Case
// with an Outcome and is the single definition of success: verify, learning
// and CI all use it.
//
// Score never sees the engine, only an Outcome, so it does not change when
// the runtime does. Adapters such as EngineSubject turn a runtime into a
// Subject.
package eval

import (
	"errors"
	"fmt"
)

// Split says what a case is for (decision D7). Only verify cases ship inside
// an ingence; train and heldout cases stay with the packs.
type Split string

const (
	Train   Split = "train"
	Heldout Split = "heldout"
	Verify  Split = "verify"
)

func (s Split) valid() bool {
	return s == Train || s == Heldout || s == Verify
}

// Expect is what a case expects. Each field that is set is one expectation;
// a case needs at least one.
type Expect struct {
	// Match is the ID of the prototype the input should match.
	Match string `json:"match,omitempty"`

	// Contains lists fragment IDs the response must include, in any order.
	Contains []string `json:"contains,omitempty"`

	// Route is the name of the flow the input should be routed to.
	Route string `json:"route,omitempty"`

	// Unknown means the ingence should abstain ("I don't know").
	Unknown bool `json:"unknown,omitempty"`
}

// Case is one input and what is expected of it.
type Case struct {
	Name   string `json:"name"`
	Input  string `json:"input"`
	Expect Expect `json:"expect"`
	Split  Split  `json:"split"`
}

// ErrInvalidCase is wrapped by every error Validate returns.
var ErrInvalidCase = errors.New("imnetia/eval: invalid case")

// Validate reports the first problem with c, or nil.
func (c Case) Validate() error {
	fail := func(format string, args ...any) error {
		name := c.Name
		if name == "" {
			name = "(unnamed)"
		}
		return fmt.Errorf("%w %s: %s", ErrInvalidCase, name, fmt.Sprintf(format, args...))
	}
	e := c.Expect
	switch {
	case c.Name == "":
		return fail("name is empty")
	case c.Input == "":
		return fail("input is empty")
	case !c.Split.valid():
		return fail("split %q is not train, heldout or verify", c.Split)
	case e.Match == "" && len(e.Contains) == 0 && e.Route == "" && !e.Unknown:
		return fail("expect is empty")
	case e.Unknown && (e.Match != "" || len(e.Contains) > 0):
		return fail("expect unknown contradicts match and contains")
	}
	seen := make(map[string]bool, len(e.Contains))
	for _, id := range e.Contains {
		if id == "" {
			return fail("contains has an empty fragment ID")
		}
		if seen[id] {
			return fail("contains lists %q twice", id)
		}
		seen[id] = true
	}
	return nil
}

// ValidateAll checks every case and that names are unique.
func ValidateAll(cases []Case) error {
	names := make(map[string]bool, len(cases))
	for _, c := range cases {
		if err := c.Validate(); err != nil {
			return err
		}
		if names[c.Name] {
			return fmt.Errorf("%w %s: name is used twice", ErrInvalidCase, c.Name)
		}
		names[c.Name] = true
	}
	return nil
}

// Filter returns the cases in split, in their original order.
func Filter(cases []Case, split Split) []Case {
	var out []Case
	for _, c := range cases {
		if c.Split == split {
			out = append(out, c)
		}
	}
	return out
}
