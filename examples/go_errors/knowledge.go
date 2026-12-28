package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/leraniode/imnetia/encoding"
	"github.com/leraniode/imnetia/knowledge"
	"github.com/leraniode/x/centrix/core"
	"github.com/leraniode/x/centrix/registry"
)

// domain is the knowledge domain every unit belongs to.
const domain = "go.errors"

// langGo is recognised in input but says nothing about the topic: every unit
// is about Go, so no unit lists it.
const langGo = "lang.go"

// concepts maps each concept name to the words people type for it. The last
// segment of the name is always an alias too (concept.wrap → "wrap"); the
// encoder's stemmer handles most plurals and inflections (errors, handling).
// It does not undo a doubled final consonant (wrapped → "wrapp"), so those
// forms are listed as aliases.
var concepts = map[string][]string{
	langGo:              {"golang"},
	"concept.error":     {"err", "failure", "exception"},
	"concept.handle":    {"deal"},
	"concept.check":     {"verify"},
	"concept.wrap":      {"context", "annotate", "wrapped", "wrapping"},
	"concept.compare":   {"equal", "match", "same"},
	"concept.sentinel":  {"predefined"},
	"concept.type":      {"struct", "custom"},
	"concept.extract":   {"unwrap", "inspect"},
	"concept.define":    {"declare", "create", "new"},
	"concept.panic":     {"crash"},
	"concept.recover":   {"catch"},
	"concept.defer":     {"cleanup", "deferred", "deferring"},
	"concept.close":     {},
	"concept.join":      {"combine", "multiple", "several"},
	"concept.nil":       {"null"},
	"concept.interface": {},
	"concept.ignore":    {"discard", "skip", "underscore"},
	"concept.log":       {"print", "report", "logged", "logging"},
}

// unit is one piece of knowledge: what it is about and what it says.
type unit struct {
	id string
	// concepts are short names, without the "concept." prefix. A leading
	// "!" is the concept inside a negation ("not nil"); it only matches when
	// the engine encodes with a lexicon (engine.WithLexicon).
	concepts []string
	text     string
}

var units = []unit{
	{"go.errors.check", []string{"error", "handle", "check"},
		"Check errors where they happen: if err != nil { return err }."},
	{"go.errors.wrap", []string{"error", "wrap"},
		`Add context when you return an error: fmt.Errorf("read config: %w", err). %w keeps the original error inspectable.`},
	{"go.errors.is", []string{"error", "compare", "sentinel"},
		"Compare against a sentinel error with errors.Is(err, fs.ErrNotExist), not ==, so wrapped errors still match."},
	{"go.errors.as", []string{"error", "type", "extract"},
		"Get a custom error type out of a chain with errors.As(err, &target)."},
	{"go.errors.sentinel", []string{"error", "sentinel", "define"},
		`Declare sentinel errors as package variables: var ErrNotFound = errors.New("not found").`},
	{"go.errors.custom", []string{"error", "type", "define"},
		"Define a custom error type by giving it an Error() string method."},
	{"go.errors.panic", []string{"panic", "recover"},
		"Panic only for programmer errors. To stop a panic, call recover() inside a deferred function."},
	{"go.errors.close", []string{"error", "defer", "close"},
		"Check the error from Close on files you write: a deferred f.Close() can lose the last write's error."},
	{"go.errors.join", []string{"error", "join"},
		"Combine several errors with errors.Join(err1, err2); errors.Is and errors.As check each of them."},
	{"go.errors.nil", []string{"error", "nil", "!nil", "interface"},
		"A nil *MyErr stored in an error interface is not nil. Return a literal nil when there is no error."},
	{"go.errors.ignore", []string{"error", "ignore"},
		"Do not discard errors with _. Handle them, return them, or log them."},
	{"go.errors.log", []string{"error", "log"},
		"Log an error or return it, not both, so each error is reported once."},
}

// build returns the registry (concepts and aliases) and the knowledge store.
// Concepts are registered in sorted order so feature indexes are the same on
// every run.
func build() (*registry.Registry, *knowledge.KnowledgeStore, error) {
	reg := registry.New()
	names := sortedKeys(concepts)
	for _, name := range names {
		reg.ID(name)
	}
	if err := reg.AliasLastSegments(names...); err != nil {
		return nil, nil, err
	}
	enc := encoding.New(reg)
	for _, name := range names {
		if err := enc.Alias(name, concepts[name]...); err != nil {
			return nil, nil, fmt.Errorf("aliases of %s: %w", name, err)
		}
	}

	entries := make([]knowledge.Entry, 0, len(units))
	for _, u := range units {
		vec := core.SparseVector{}
		for _, c := range u.concepts {
			name, negated := strings.CutPrefix(c, "!")
			idx, ok := reg.Resolve("concept." + name)
			if !ok {
				return nil, nil, fmt.Errorf("unit %s: unknown concept %q", u.id, c)
			}
			if negated {
				idx = enc.Negated(idx)
			}
			vec[idx] = 1
		}
		entries = append(entries, knowledge.Entry{
			ID:        u.id,
			Prototype: core.NewPrototype(vec, 0.9),
			Surface:   u.text,
		})
	}
	store := knowledge.New()
	if err := store.Load(domain, knowledge.Foundation, entries); err != nil {
		return nil, nil, err
	}
	return reg, store, nil
}

func sortedKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
