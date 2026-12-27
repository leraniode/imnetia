package eval

import (
	"github.com/leraniode/imnetia/decode"
	"github.com/leraniode/imnetia/engine"
	"github.com/leraniode/imnetia/graph"
)

// EngineSubject answers inputs with today's single-flow engine: it runs Flow
// with the input as the "query", then decode.Assemble over Domain.
//
// The outcome abstains when the final confidence is below
// ConfidenceThreshold, no prototype in Domain matches, or the best match
// scores below MatchThreshold, or when more than MaxFragments fragments come
// back. Fragments are the
// IDs of entries whose score reaches ScoreThreshold. Route is always Route:
// there is one flow until routing exists (D5).
type EngineSubject struct {
	Engine *engine.Engine
	Flow   *graph.Flow
	Domain string

	// Route names Flow in outcomes, for cases that expect a route.
	Route string

	// ConfidenceThreshold gates certainty; zero means decode.DefaultThreshold.
	ConfidenceThreshold float64
	// MatchThreshold is the least score (cosine × weight) the best match
	// needs; below it the outcome abstains. Zero accepts any positive match.
	MatchThreshold float64
	// ScoreThreshold is the least score (cosine × weight) for a fragment.
	ScoreThreshold float64

	// MaxFragments is the most fragments an answer may have; with more, the
	// outcome abstains. Many fragments tying at the top usually means the
	// input shared one common concept with all of them (only "error", say)
	// and the match is a guess. Zero means no limit.
	MaxFragments int
}

// Answer runs one input. Each call gets a fresh Context, so answers do not
// depend on earlier inputs.
func (s EngineSubject) Answer(input string) (Outcome, error) {
	ctx := engine.NewContext(s.Engine.Store(), s.Engine.Registry())
	ctx.Set("query", input)
	sig, err := s.Engine.Run(s.Flow, ctx)
	if err != nil {
		return Outcome{}, err
	}

	threshold := s.ConfidenceThreshold
	if threshold == 0 {
		threshold = decode.DefaultThreshold
	}
	resp, err := decode.Assemble(sig, s.Engine.Store(), s.Domain, threshold, s.ScoreThreshold)
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{
		Match:     resp.Result.Match,
		Fragments: resp.IDs,
		Route:     s.Route,
		Unknown: !resp.Result.Certain || resp.Result.Match == "" ||
			resp.Result.Score < s.MatchThreshold ||
			(s.MaxFragments > 0 && len(resp.IDs) > s.MaxFragments),
	}, nil
}
