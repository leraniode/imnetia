# Question sets for the Wondertone ingence

Frozen before any unit was written. Nothing in this folder is used to choose
units, aliases or thresholds; it is only reported on.

## sections.txt (69 sections)

What the ingence will cover, taken from Wondertone's docs at commit
`176381f` (2026-12-30): every lowest-level section of `docs/*.md`, plus
"What is Wondertone?" and "Install" from the README. **Each section becomes
exactly one unit, and the unit's id is the section's id.** The docs decide
what is covered, not the questions: no unit is added, dropped or reworded
because of a question below.

## github-titles.jsonl (246 questions, frozen test set)

Real issue titles written by people who never saw this code. Frozen on
2026-12-30. `github-titles.sources` gives each title's issue URL.

How they were picked, written down before any issue was fetched:

- **A.** The newest 40 issues (after filters), created on or before
  2026-12-29, from each of these Go colour libraries: lucasb-eyer/go-colorful,
  muesli/gamut, mazznoer/colorgrad, mazznoer/csscolorparser, gookit/color,
  fatih/color, charmbracelet/lipgloss and muesli/termenv. Some have fewer
  than 40; colorgrad gave none.
- **B.** GitHub issue searches `in:title "how to" color` and
  `in:title "how to" colour`, repository language Go, created on or before
  2026-12-29, newest first: the first 60 after filters that A had not
  already taken.
- **Filters:** a leading `[tag]` or `word:` prefix removed; ASCII only; 4 to
  20 words; duplicates dropped (ignoring case).

Wondertone itself has no issues or discussions from users yet, so none of
the questions come from Wondertone.

How they were labelled: a title expects a section only if that section of
Wondertone's docs, as written, correctly and sufficiently answers what the
title asks of a colour library. A bug report about another library expects
"I don't know", even when Wondertone does the thing right. Each answerable
title expects exactly one section.

10 titles expect a section; 236 expect "I don't know":

| Case | Section |
|---|---|
| wt013 | mix/blend |
| wt028 | tone/from-hex |
| wt083, wt095, wt099, wt172, wt185 | render/profile-detection |
| wt089 | tone/from-the-vocabulary |
| wt111 | render/fg-bg |
| wt239 | tone/colour-output |

So this set mostly measures refusing. Its 10 answerable titles are too few to
say much about answering, and half are about terminal output, because half
the sources are terminal colour libraries.

## Who labelled them

Claude labelled them and will also draft the units; ideally two different
people would do these. Two things limit the damage: each unit is fixed to
one doc section, and the labels are to be checked by someone else before any
unit is written.
