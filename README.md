<p align="center">
  <img src="https://raw.githubusercontent.com/leraniode/metabox/main/imnetia/png/imnetia-readme-header-3200x1280.png" width="1024" alt="Imnetia, by Leraniode">
</p>

# Imnetia

[![written in Go](https://raw.githubusercontent.com/leraniode/metabox/main/badges/go.svg)](./go.mod)
[![license MIT](https://raw.githubusercontent.com/leraniode/metabox/main/badges/license-mit.svg)](./LICENSE)
[![read the honest limits](https://raw.githubusercontent.com/leraniode/metabox/main/badges/honest-limits.svg)](#honest-limits)

[![tests](https://raw.githubusercontent.com/leraniode/imnetia/live/tests.svg)](https://github.com/leraniode/imnetia/actions/workflows/ci.yml)
[![version](https://raw.githubusercontent.com/leraniode/imnetia/live/version.svg)](https://github.com/leraniode/imnetia/releases)
[![Go reference](https://raw.githubusercontent.com/leraniode/metabox/main/badges/go-reference.svg)](https://pkg.go.dev/github.com/leraniode/imnetia)

> Build deterministic, traceable intelligence for small hardware, in Go.

Imnetia is what you build with. What you build is called an **ingence**: a
small intelligence that answers within a bounded domain, from knowledge you
write. It works with sparse concept vectors, prototype matching and explicit
flows instead of a large model. The same input gives the same answer on every
machine, and every answer names the knowledge that produced it, so you can see
why it answered.

Built on [Centrix](https://pkg.go.dev/github.com/leraniode/x/centrix), sparse
signal mathematics.

**Status: experimental, v0.1.** APIs will change.

---

## Install

Requires Go 1.22 or later.

```sh
go get github.com/leraniode/imnetia
```

## Quickstart

The repository includes a small ingence that answers questions about error
handling in Go. Clone it and run its test cases:

```sh
git clone https://github.com/leraniode/imnetia
cd imnetia
go run ./examples/go_errors
```

Each case prints `PASS` or `FAIL`, then a summary. Ask it a question:

```console
$ go run ./examples/go_errors how do I recover from a panic
Panic only for programmer errors. To stop a panic, call recover() inside a deferred function.
  (go.errors.panic)

$ go run ./examples/go_errors tell me about golang
I don't know.
```

Everything in it is plain Go: concepts and aliases, knowledge units with their
text, a two-node flow, and test cases in
[`cases.jsonl`](./examples/go_errors/cases.jsonl). Start reading at
[`examples/go_errors/main.go`](./examples/go_errors/main.go).

### In your own code

```go
// Vocabulary: namespaced concepts, and the words people type for them.
reg := registry.New()
for _, c := range []string{"concept.error", "concept.wrap"} {
	reg.ID(c)
}
_ = reg.AliasLastSegments("concept.error", "concept.wrap") // "error", "wrap"

// Knowledge: a prototype over those concepts, with the text to answer.
store := knowledge.New()
_ = store.Load("go.errors", knowledge.Foundation, []knowledge.Entry{{
	ID: "go.errors.wrap",
	Prototype: core.NewPrototype(core.SparseVector{
		reg.ID("concept.error"): 1, reg.ID("concept.wrap"): 1,
	}, 0.9),
	Surface: `Add context with fmt.Errorf("read config: %w", err).`,
}})

// A flow with one node that passes the signal on.
pass := func(_ engine.Context, in core.Signal) (core.Signal, engine.NodeResult) {
	return in, engine.NodeResult{}
}
flow := graph.NewFlow()
node, _ := graph.NewNode("answer", engine.NodeHandler(pass))
_ = flow.Add(node)
_ = flow.Entry("answer")

// Run a question, then decode the final signal into a response.
ctx := engine.NewContext(store, reg)
ctx.Set("query", "how do I wrap an error")
sig, _ := engine.New(store, reg).Run(flow, ctx)

resp, _ := decode.Assemble(sig, store, "go.errors", decode.DefaultThreshold, 0.47)
fmt.Println(resp.Result.Match) // go.errors.wrap
fmt.Println(resp.Fragments[0]) // Add context with fmt.Errorf("read config: %w", err).
```

Imports: `github.com/leraniode/imnetia/{decode,engine,graph,knowledge}` and
`github.com/leraniode/x/centrix/{core,registry}`. Errors are ignored here for
brevity; check them in real code.

## How it works

1. **Encode.** Text is tokenised and resolved through the registry (concept
   names, aliases, simple suffix stripping) into a sparse vector. Unknown words
   are dropped.
2. **Run a flow.** Nodes run in order; each handler transforms the signal and
   can choose the next node, otherwise the highest-weight edge is followed.
3. **Decode.** The final signal is matched against the prototypes of a domain
   (cosine × weight). The best match and the surface text of every prototype
   above a threshold make the response. Low confidence or no match is
   reported, so the caller can answer "I don't know".
4. **Evaluate.** [`eval`](./eval) scores an ingence against cases: each expects a
   match, fragments, a route, or "I don't know". The same scorer is meant for
   verification, learning and CI.

## Structure

```
engine/      public entry point: Engine.Run, Context, NodeHandler
graph/       Node, Edge, Flow
encoding/    text → sparse vector through the registry
knowledge/   the prototype store, by domain
decode/      classify, gate and assemble a response from the final signal
eval/        evaluation harness: cases, the scorer, reports
learning/    delta-rule updates of edge and prototype weights
session/     in-memory conversational continuity
model/       saving a flow, knowledge and learned state
types/       types shared by engine and the internal runtime
internal/    the executor (not public API)
examples/    go_errors, the runnable example
```

## Honest limits

Imnetia is early. Today an ingence built with it cannot:

- **Reliably tell when it doesn't know.** It can say "I don't know", but it
  matches words, not meaning. Measured on the example with questions it never
  saw (`examples/go_errors/testdata`): it refuses 142 of 167 real
  out-of-scope GitHub issue titles, and on 116 questions written after
  reading the code it answers 36 of 71 right and refuses 29 of 45. A known
  word used in another sense ("recover from the flu") still gets an answer.
- **Understand negation by default.** Without a lexicon, "not", "no", "how",
  "what" and "why" are stop words, so "how do I not wrap an error" reads as
  "wrap error". `engine.WithLexicon(encoding.EnglishCore())` turns on
  negation scopes (a negated concept becomes its own feature) and question
  markers that handlers read with `Context.Markers`. The example turns it on:
  measured once, it loses no right answers and refuses one more out-of-scope
  question. A unit about a negated idea must list it (the nil unit lists
  `!nil`, for "the error is not nil"). It does not handle negation after the
  fact ("deleting is not needed") or verbs such as "avoid".
- **Write sentences.** A response is stored fragments, best first; there is no
  grammar or generation.
- **Route between flows.** One flow runs per call; routing and calling other
  flows are designed but not built.
- **Learn new words.** The vocabulary is fixed when you build the registry;
  unknown words are ignored.
- **Use confidence on its own.** The encoder starts every signal at confidence
  1, so unless your handlers change it, the confidence gate never triggers and
  only the match score decides whether to answer.
- **Stem every inflection.** Doubled consonants are not undone ("wrapped"
  does not reach "wrap"); add such forms as aliases.
- **Survive a panicking handler.** Handlers run without `recover`, so a panic
  in one ends the program.

The `model`, `learning` and `session` formats will be replaced by a sealed
ingence file and a separate learned overlay.

## Documentation

- API reference: [pkg.go.dev/github.com/leraniode/imnetia](https://pkg.go.dev/github.com/leraniode/imnetia)
- Centrix, the mathematics underneath: [pkg.go.dev/github.com/leraniode/x/centrix](https://pkg.go.dev/github.com/leraniode/x/centrix)
- The example: [`examples/go_errors`](./examples/go_errors)

## License

MIT — Leraniode

---

[![part of leraniode](https://raw.githubusercontent.com/leraniode/metabox/main/badges/part-of-leraniode.svg)](https://github.com/leraniode)
