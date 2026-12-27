package encoding

import (
	"sort"
	"strings"
)

// maxScope is how many resolved concepts a negation scope covers at most.
const maxScope = 5

// Lexicon is the language data behind negation and markers.
// Surfaces may be several words; they are normalised like aliases.
type Lexicon struct {
	// Negators open a negation scope: "not", "never", "do not".
	Negators []string
	// Terminators close every open scope: "but", "however".
	Terminators []string
	// Markers map a surface to a marker name: "how" → "q.how".
	Markers map[string]string
}

// EnglishCore returns the default English lexicon. Each call returns a new
// copy, so callers may change it.
func EnglishCore() Lexicon {
	return Lexicon{
		Negators: []string{
			"not", "no", "never", "without", "cannot",
			"don't", "dont", "do not", "does not", "doesn't", "did not", "didn't",
			"can't", "can not", "isn't", "aren't", "wasn't", "weren't",
			"won't", "wouldn't", "shouldn't", "couldn't",
		},
		Terminators: []string{"but", "however", "except", "although", "though", "yet", "instead"},
		Markers: map[string]string{
			"how": "q.how", "what": "q.what", "why": "q.why", "who": "q.who",
			"when": "q.when", "where": "q.where", "which": "q.which",
			"can": "q.modal", "should": "q.modal",
		},
	}
}

type lexicon struct {
	entries map[string]lexEntry
	longest int // most tokens in one surface
}

type lexEntry struct {
	fate Fate
	name string
}

// compileLexicon normalises every surface. When one surface is listed under
// several kinds, negator wins over terminator, and terminator over marker.
func compileLexicon(l Lexicon) *lexicon {
	c := &lexicon{entries: map[string]lexEntry{}}
	add := func(surface string, e lexEntry) {
		toks := tokenise(surface)
		if len(toks) == 0 {
			return
		}
		key := strings.Join(toks, " ")
		if _, ok := c.entries[key]; ok {
			return
		}
		c.entries[key] = e
		if len(toks) > c.longest {
			c.longest = len(toks)
		}
	}
	for _, s := range l.Negators {
		add(s, lexEntry{FateNegator, strings.Join(tokenise(s), " ")})
	}
	for _, s := range l.Terminators {
		add(s, lexEntry{FateTerminator, strings.Join(tokenise(s), " ")})
	}
	for _, s := range sortedMarkerKeys(l.Markers) {
		add(s, lexEntry{FateMarker, l.Markers[s]})
	}
	return c
}

func (c *lexicon) lookup(phrase string) (Fate, string) {
	e, ok := c.entries[phrase]
	if !ok {
		return "", ""
	}
	return e.fate, e.name
}

func sortedMarkerKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
