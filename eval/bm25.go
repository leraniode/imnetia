package eval

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// Doc is one document for a BM25 baseline: a unit's ID and its text.
type Doc struct {
	ID   string
	Text string
}

// BM25 is a lexical baseline Subject: Okapi BM25 over Docs, with no
// stemming, stop words or synonyms. It answers with the single best
// document and abstains when no document shares a word with the input or
// the best score is below Threshold.
//
// It exists so that Imnetia's numbers can be compared with a method that is
// not Imnetia's own. Ties go to the smaller ID, so answers are
// deterministic.
type BM25 struct {
	// Threshold is the least score the best document needs.
	Threshold float64
	// K1 and B are the usual BM25 parameters (1.2 and 0.75 by default).
	K1, B float64

	ids    []string
	tf     []map[string]int
	length []float64
	df     map[string]int
	avg    float64
}

// NewBM25 indexes docs. The documents are not kept.
func NewBM25(docs []Doc, threshold float64) *BM25 {
	b := &BM25{Threshold: threshold, K1: 1.2, B: 0.75, df: map[string]int{}}
	total := 0.0
	for _, d := range docs {
		tf := map[string]int{}
		words := Tokens(d.Text)
		for _, w := range words {
			tf[w]++
		}
		for w := range tf {
			b.df[w]++
		}
		b.ids = append(b.ids, d.ID)
		b.tf = append(b.tf, tf)
		b.length = append(b.length, float64(len(words)))
		total += float64(len(words))
	}
	if len(docs) > 0 {
		b.avg = total / float64(len(docs))
	}
	return b
}

// Tokens lowercases s and splits it on every rune that is not a letter or
// digit.
func Tokens(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// Score is the BM25 score of document i for query. Each distinct query word
// counts once, in sorted order, so the sum is the same however the query
// is worded.
func (b *BM25) Score(query string, i int) float64 {
	n := float64(len(b.ids))
	seen := map[string]bool{}
	var words []string
	for _, w := range Tokens(query) {
		if !seen[w] {
			seen[w] = true
			words = append(words, w)
		}
	}
	sort.Strings(words)
	score := 0.0
	for _, w := range words {
		f := float64(b.tf[i][w])
		if f == 0 {
			continue
		}
		df := float64(b.df[w])
		idf := math.Log(1 + (n-df+0.5)/(df+0.5))
		norm := f + b.K1*(1-b.B+b.B*b.length[i]/b.avg)
		score += idf * (f * (b.K1 + 1)) / norm
	}
	return score
}

// Answer returns the best document, or abstains.
func (b *BM25) Answer(input string) (Outcome, error) {
	best, bestScore := -1, 0.0
	for i := range b.ids {
		s := b.Score(input, i)
		if s <= 0 {
			continue
		}
		if best < 0 || s > bestScore || (s == bestScore && b.ids[i] < b.ids[best]) {
			best, bestScore = i, s
		}
	}
	if best < 0 || bestScore < b.Threshold {
		return Outcome{Unknown: true}, nil
	}
	return Outcome{Match: b.ids[best], Fragments: []string{b.ids[best]}}, nil
}
