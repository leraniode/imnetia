// Package encoding converts raw text into SparseVectors using the Registry.
//
// This is the runtime encoding path — what happens when a user types a query
// and the ContextEngine needs to turn it into a Signal before the flow runs.
//
// The approach: Registry-based tokenisation.
//   - The Registry is the vocabulary — every concept the system understands
//     has a Registry entry mapped to a stable FeatureIndex.
//   - Concepts keep namespaced names ("lang.python"); the words people type
//     ("python", "py") are surface forms registered as aliases. The encoder
//     looks tokens up with Registry.Resolve, which finds either one and never
//     registers anything, so input text cannot grow the feature space.
//   - Words that resolve to nothing are unknown — they contribute nothing.
//     This is honest: the system doesn't know that word, so it has no features.
//   - Multi-word concepts (bigrams, trigrams) are tried before single words.
//   - Basic suffix stripping handles common inflections.
//   - Synonyms are deferred to v2.
//   - With a Lexicon (WithLexicon), negators open a negation scope that moves
//     the following concepts to their own negated features, and question
//     words become markers outside the vector. Without one, the encoder
//     behaves exactly as before.
//
// The Encoder does not produce embeddings. It does not use statistical models.
// It is a deterministic lookup — same input always produces the same Vector.
package encoding

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/leraniode/x/centrix/core"
	"github.com/leraniode/x/centrix/registry"
)

// ─── Weights ──────────────────────────────────────────────────────────────────

const (
	// weightDirect is the feature weight for a direct Registry match.
	weightDirect = 1.0

	// weightStemmed is the feature weight when a match required suffix stripping.
	// Lower than direct — the stem is an approximation of the original token.
	weightStemmed = 0.8
)

// ─── Stop words ───────────────────────────────────────────────────────────────

// stopWords are tokens that carry no semantic meaning and are dropped.
// Keep this minimal — dropping too many words loses signal.
var stopWords = map[string]bool{
	"a": true, "an": true, "the": true,
	"is": true, "are": true, "was": true, "were": true,
	"be": true, "been": true, "being": true,
	"have": true, "has": true, "had": true,
	"do": true, "does": true, "did": true,
	"will": true, "would": true, "could": true, "should": true,
	"may": true, "might": true, "must": true, "shall": true,
	"i": true, "me": true, "my": true, "we": true, "us": true, "our": true,
	"you": true, "your": true, "it": true, "its": true,
	"this": true, "that": true, "these": true, "those": true,
	"in": true, "on": true, "at": true, "to": true, "for": true,
	"of": true, "with": true, "by": true, "from": true, "into": true,
	"and": true, "or": true, "but": true, "not": true, "no": true,
	"if": true, "then": true, "else": true, "when": true, "where": true,
	"what": true, "which": true, "who": true, "whom": true, "whose": true,
	"how": true, "why": true, "there": true, "here": true,
}

// ─── Suffixes ─────────────────────────────────────────────────────────────────

// suffixRules lists suffix → replacement, tried in order; the first rule whose
// result resolves wins. Only strip if the resulting stem is at least 3 runes.
// After each rule the stem is tried as-is, then with "e" restored.
var suffixRules = []struct {
	suffix  string
	replace string
}{
	{"ies", "y"}, // queries → query
	{"tion", ""}, // generation → generat (approximate; "generate" via e-restore)
	{"ing", ""},  // reversing → revers → reverse after e-restore
	{"ness", ""}, // quickness → quick
	{"ly", ""},   // quickly → quick
	{"ed", ""},   // reversed → revers → reverse
	{"er", ""},   // handler → handl → handle
	{"est", ""},  // fastest → fast
	{"es", ""},   // classes → class, files → fil → file
	{"s", ""},    // strings → string (last, most aggressive)
}

// ─── Encoder ──────────────────────────────────────────────────────────────────

// Encoder converts raw text into SparseVectors using the Registry.
// It is safe for concurrent use — the underlying Registry is read-only
// during encoding.
type Encoder struct {
	reg *registry.Registry
	// size is the registry size when the encoder was made: negated concepts
	// live at size + index.
	size core.FeatureIndex
	lex  *lexicon
}

// Option configures an Encoder.
type Option func(*Encoder)

// WithLexicon turns on negation scopes and question markers
// with the given lexicon. Without it the encoder is v1: negators and
// question words are stop words, and EncodeText reports no markers.
func WithLexicon(l Lexicon) Option {
	return func(e *Encoder) { e.lex = compileLexicon(l) }
}

// New creates an Encoder backed by the given Registry.
// The Registry must contain all concept entries for the system's feature
// space, and must not grow afterwards: negated features are placed after the
// registry's last index as it is now.
func New(reg *registry.Registry, opts ...Option) *Encoder {
	e := &Encoder{reg: reg, size: core.FeatureIndex(reg.Len())}
	for _, o := range opts {
		o(e)
	}
	return e
}

// Negated returns the feature index of concept idx inside a negation scope:
// the registry size plus idx. Use it to author units that hold a negated
// concept ("keeping files without deleting them").
func (e *Encoder) Negated(idx core.FeatureIndex) core.FeatureIndex {
	return e.size + idx
}

// Alias registers surface forms — words or phrases as they appear in input
// text — for a concept that is already in the Registry:
//
//	enc.Alias("lang.python", "python", "py")
//
// Each surface is normalised with the same tokeniser Encode uses (lower-case,
// punctuation stripped, single spaces), so "Python 3!" is stored as "python 3"
// and will match what Encode actually sees. A surface with no tokens, or a
// single stop word (which Encode would skip), is rejected. Surfaces are applied
// in order and stop at the first error; earlier ones stay registered.
//
// Errors from the Registry (registry.ErrUnknownConcept, registry.ErrAliasConflict)
// are returned unchanged and can be tested with errors.Is.
func (e *Encoder) Alias(concept string, surfaces ...string) error {
	norm := make([]string, len(surfaces))
	for i, s := range surfaces {
		tokens := tokenise(s)
		if len(tokens) == 0 {
			return fmt.Errorf("encoding: surface %q has no tokens", s)
		}
		if len(tokens) == 1 && stopWords[tokens[0]] {
			return fmt.Errorf("encoding: surface %q is a stop word and would never match", s)
		}
		norm[i] = strings.Join(tokens, " ")
	}
	for _, s := range norm {
		if err := e.reg.Alias(s, concept); err != nil {
			return err
		}
	}
	return nil
}

// Encode converts raw text into a SparseVector: EncodeText(text).Vector.
func (e *Encoder) Encode(text string) core.SparseVector {
	return e.EncodeText(text).Vector
}

// Fate says what the encoder did with one token.
type Fate string

const (
	FateAlias      Fate = "alias"      // a concept name or alias, alone or in a phrase
	FateSuffix     Fate = "suffix"     // a concept after suffix stripping
	FateNegator    Fate = "negator"    // opened a negation scope
	FateTerminator Fate = "terminator" // closed negation scopes
	FateMarker     Fate = "marker"     // added a marker
	FateStop       Fate = "stop"       // a stop word
	FateUnknown    Fate = "unknown"    // nothing resolved
)

// Token is one input token and its fate, for the trace.
type Token struct {
	Text string
	Fate Fate
	// Concept is the concept name for alias and suffix tokens, the marker
	// name for marker tokens.
	Concept string
	// Negated is set when the token's concept was inside an odd number of
	// negation scopes.
	Negated bool
}

// Result is everything EncodeText found.
type Result struct {
	Vector core.SparseVector
	// Markers are the marker names found, sorted and
	// without repeats. They are not features: matching never sees them.
	Markers []string
	// Tokens lists every token in input order with its fate.
	Tokens []Token
}

// EncodeText converts raw text into a SparseVector, markers and a token
// trace.
//
// Pipeline:
//  1. Normalise: lowercase, strip punctuation; . , ; : ! ? and line breaks
//     are boundaries
//  2. With a lexicon: negators and markers, longest first, up to 3 tokens
//  3. Concepts: trigrams → bigrams → unigrams, then suffix stripping
//  4. With a lexicon: negation scopes move concepts to their
//     negated index
//  5. Build the SparseVector
//
// Unknown tokens (no Registry entry after all attempts) are dropped.
// Same input always produces the same Result — fully deterministic.
func (e *Encoder) EncodeText(text string) Result {
	tokens, boundary := tokeniseBounded(text)
	res := Result{Vector: core.SparseVector{}, Tokens: make([]Token, len(tokens))}
	if len(tokens) == 0 {
		return res
	}
	for i, t := range tokens {
		res.Tokens[i] = Token{Text: t, Fate: FateUnknown}
	}
	consumed := make([]bool, len(tokens))
	spanStart := make([]bool, len(tokens)) // first token of a lexicon match

	// Pass 0: negators, terminators and markers, longest first.
	if e.lex != nil {
		for n := e.lex.longest; n >= 1; n-- {
			for i := 0; i+n <= len(tokens); i++ {
				if anyTrue(consumed[i : i+n]) {
					continue
				}
				phrase := strings.Join(tokens[i:i+n], " ")
				fate, name := e.lex.lookup(phrase)
				if fate == "" {
					continue
				}
				spanStart[i] = true
				for k := i; k < i+n; k++ {
					consumed[k] = true
					res.Tokens[k].Fate = fate
					res.Tokens[k].Concept = name
				}
			}
		}
	}

	// concept found at a token position, for scoping.
	type hit struct {
		pos    int
		idx    core.FeatureIndex
		weight float64
		span   int
	}
	var hits []hit
	resolve := func(i, n int, idx core.FeatureIndex, w float64, fate Fate) {
		name, _ := e.reg.Name(idx)
		for k := i; k < i+n; k++ {
			consumed[k] = true
			res.Tokens[k].Fate = fate
			res.Tokens[k].Concept = name
		}
		hits = append(hits, hit{pos: i, idx: idx, weight: w, span: n})
	}

	// Passes 1–2: trigrams, then bigrams.
	for n := 3; n >= 2; n-- {
		for i := 0; i+n <= len(tokens); i++ {
			if anyTrue(consumed[i : i+n]) {
				continue
			}
			if idx, ok := e.reg.Resolve(strings.Join(tokens[i:i+n], " ")); ok {
				resolve(i, n, idx, weightDirect, FateAlias)
			}
		}
	}

	// Pass 3: unigrams — unconsumed tokens.
	for i, token := range tokens {
		if consumed[i] {
			continue
		}
		if stopWords[token] {
			res.Tokens[i].Fate = FateStop
			continue
		}
		// Direct lookup — a concept name or an alias. Resolve never registers.
		if idx, ok := e.reg.Resolve(token); ok {
			resolve(i, 1, idx, weightDirect, FateAlias)
			continue
		}
		// Suffix stripping fallback.
		if idx, ok := e.tryStem(token); ok {
			resolve(i, 1, idx, weightStemmed, FateSuffix)
		}
		// No hit: dropped. Honest about unknown tokens.
	}

	slices.SortFunc(hits, func(a, b hit) int { return a.pos - b.pos })

	// Negation scopes: forward only; each scope closes at a
	// boundary, a terminator, or after maxScope resolved concepts.
	var scopes []int // resolved concepts left in each open scope
	next := 0        // next hit to place
	place := func(h hit) {
		idx := h.idx
		if len(scopes)%2 == 1 {
			idx = e.Negated(idx)
			for k := h.pos; k < h.pos+h.span; k++ {
				res.Tokens[k].Negated = true
			}
		}
		accumulate(res.Vector, idx, h.weight)
		kept := scopes[:0]
		for _, left := range scopes {
			if left > 1 {
				kept = append(kept, left-1)
			}
		}
		scopes = kept
	}
	for i := range tokens {
		if boundary[i] {
			scopes = scopes[:0]
		}
		switch res.Tokens[i].Fate {
		case FateNegator:
			if spanStart[i] {
				scopes = append(scopes, maxScope)
			}
		case FateTerminator:
			if spanStart[i] {
				scopes = scopes[:0]
			}
		}
		for next < len(hits) && hits[next].pos == i {
			place(hits[next])
			next++
		}
	}

	if e.lex != nil {
		seen := map[string]bool{}
		for _, t := range res.Tokens {
			if t.Fate == FateMarker && !seen[t.Concept] {
				seen[t.Concept] = true
				res.Markers = append(res.Markers, t.Concept)
			}
		}
		slices.Sort(res.Markers)
	}
	return res
}

func anyTrue(b []bool) bool {
	for _, v := range b {
		if v {
			return true
		}
	}
	return false
}

// Decode converts a SparseVector back into a list of concept names.
// Uses the Registry to map FeatureIndexes → human-readable names.
// Names come back in ascending FeatureIndex order, so the result is the same on
// every call. Features with no Registry entry appear as "?<index>".
// Useful for debugging and trace readability.
func (e *Encoder) Decode(vec core.SparseVector) []string {
	idxs := make([]core.FeatureIndex, 0, len(vec))
	for idx := range vec {
		idxs = append(idxs, idx)
	}
	slices.Sort(idxs)

	names := make([]string, 0, len(idxs))
	for _, idx := range idxs {
		name, ok := e.reg.Name(idx)
		if !ok && idx > e.size && idx <= 2*e.size {
			if n, ok2 := e.reg.Name(idx - e.size); ok2 {
				name, ok = "!"+n, true
			}
		}
		if !ok {
			name = fmt.Sprintf("?%d", idx)
		}
		names = append(names, name)
	}
	return names
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

// tokenise normalises text and splits into lowercase tokens.
// Strips punctuation, collapses whitespace.
// tokeniseBounded tokenises like tokenise and also reports, for each token,
// whether a boundary (. , ; : ! ? or a line break) came right before it.
func tokeniseBounded(text string) ([]string, []bool) {
	var tokens []string
	var boundary []bool
	pending := false
	for _, part := range strings.FieldsFunc(text, func(r rune) bool {
		return r == '.' || r == ',' || r == ';' || r == ':' || r == '!' || r == '?' || r == '\n' || r == '\r'
	}) {
		for j, t := range tokenise(part) {
			tokens = append(tokens, t)
			boundary = append(boundary, j == 0 && pending)
		}
		pending = true
	}
	return tokens, boundary
}

func tokenise(text string) []string {
	// Lowercase.
	text = strings.ToLower(text)

	// Replace punctuation with spaces (preserve apostrophes in contractions).
	var b strings.Builder
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '\'' {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}

	// Split and filter empty strings.
	raw := strings.Fields(b.String())
	out := make([]string, 0, len(raw))
	for _, t := range raw {
		// Strip leading/trailing apostrophes.
		t = strings.Trim(t, "'")
		if len(t) > 0 {
			out = append(out, t)
		}
	}
	return out
}

// tryStem applies suffix stripping rules and returns the FeatureIndex of the
// first candidate stem that resolves. Returns 0, false if no rule applies,
// the stem is too short, or nothing resolves.
func (e *Encoder) tryStem(token string) (core.FeatureIndex, bool) {
	for _, rule := range suffixRules {
		if !strings.HasSuffix(token, rule.suffix) {
			continue
		}
		stem := token[:len(token)-len(rule.suffix)]

		// Minimum stem length, in runes.
		if utf8.RuneCountInString(stem) < 3 {
			continue
		}
		candidate := stem + rule.replace

		// Try the candidate as-is.
		if idx, ok := e.reg.Resolve(candidate); ok {
			return idx, true
		}

		// Try candidate + "e" restoration (reversing → reverse).
		if idx, ok := e.reg.Resolve(candidate + "e"); ok {
			return idx, true
		}
	}
	return 0, false
}

// accumulate adds weight to a feature in the vector.
// If the feature already exists, takes the max (don't double-count).
func accumulate(vec core.SparseVector, idx core.FeatureIndex, weight float64) {
	if existing, ok := vec[idx]; !ok || weight > existing {
		vec[idx] = weight
	}
}
