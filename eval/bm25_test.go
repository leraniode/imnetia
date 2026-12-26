package eval

import (
	"math"
	"testing"
)

var bm25Docs = []Doc{
	{ID: "wrap", Text: "wrap an error with fmt.Errorf and %w"},
	{ID: "panic", Text: "panic only for programmer errors; recover in a deferred function"},
	{ID: "file", Text: "read a whole file with os.ReadFile"},
}

func TestBM25PicksTheBestDocument(t *testing.T) {
	b := NewBM25(bm25Docs, 0)
	for in, want := range map[string]string{
		"how do I wrap an error": "wrap",
		"recover from a panic":   "panic",
		"read the file":          "file",
		"WRAP, an Error!":        "wrap",
	} {
		o, err := b.Answer(in)
		if err != nil || o.Unknown || o.Match != want {
			t.Errorf("Answer(%q) = %+v, %v; want match %s", in, o, err, want)
		}
		if len(o.Fragments) != 1 || o.Fragments[0] != want {
			t.Errorf("Answer(%q) fragments = %v, want [%s]", in, o.Fragments, want)
		}
	}
}

func TestBM25AbstainsWithNoOverlapOrBelowThreshold(t *testing.T) {
	o, _ := NewBM25(bm25Docs, 0).Answer("bake bread")
	if !o.Unknown || o.Match != "" {
		t.Errorf("no overlap: %+v, want unknown", o)
	}
	o, _ = NewBM25(bm25Docs, 1e9).Answer("wrap an error")
	if !o.Unknown {
		t.Errorf("below threshold: %+v, want unknown", o)
	}
}

func TestBM25TiesGoToTheSmallerID(t *testing.T) {
	b := NewBM25([]Doc{{ID: "b", Text: "same words"}, {ID: "a", Text: "same words"}}, 0)
	o, _ := b.Answer("same")
	if o.Match != "a" {
		t.Errorf("tie went to %q, want a", o.Match)
	}
}

func TestBM25ScoreIsOkapi(t *testing.T) {
	// One query term in one of three docs: idf = ln(1 + (3-1+0.5)/(1+0.5)).
	b := NewBM25(bm25Docs, 0)
	got := b.Score("file", 2)
	// Tokens: wrap doc 8, panic doc 10, file doc 7.
	dl, avg := 7.0, (8.0+10.0+7.0)/3
	idf := math.Log(1 + 2.5/1.5)
	want := idf * (1 * 2.2) / (1 + 1.2*(1-0.75+0.75*dl/avg))
	if math.Abs(got-want) > 1e-12 {
		t.Errorf("Score = %v, want %v", got, want)
	}
}
