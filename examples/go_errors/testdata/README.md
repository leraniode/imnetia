# Question sets

Questions the example never saw while it was built. Neither set is used to
choose thresholds, aliases or units; `baseline_test.go` only reports on them.

## dev-claude.jsonl (116 questions, tuning set)

Written by Claude on 2026-12-25 after reading the code, in two batches frozen
before any run: 71 the example has a unit for, 45 it has not. Because the
author knew the vocabulary, these flatter the example. Tune on these, if
anything.

## github-titles.jsonl (170 questions, frozen test set)

Real issue titles from public Go repositories, written by people who never
saw this code. Frozen on 2026-12-26, before the example was run on them.
`github-titles.sources` gives each title's issue URL.

How they were picked, decided before looking at any result:

- Three GitHub issue searches, newest first, created 2019-01-01 to
  2025-12-31, repository language Go:
  1. `in:title "how to" error`: the first 100 results, all kept after filtering
  2. `in:title "how do i"`: the first 40 kept after filtering
  3. `in:title "how to"`: the first 40 kept after filtering
- Filters: a leading `[tag]` or `pkg:` prefix removed; ASCII only; 4 to 20
  words; duplicates dropped.

How they were labelled: a title expects a unit only if that unit's text, as
written, would be a correct and sufficient answer to it on its own.
Everything else expects "I don't know", including bug reports that merely
contain the word "error". 3 titles expect a unit (gh003 and gh082: errors.Is;
gh033: wrap); 167 expect "I don't know".

So this set measures refusing on real traffic. With 3 answerable titles it
says almost nothing about answering.
