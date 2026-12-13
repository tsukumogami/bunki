---
schema: design/v1
status: Draft
problem: |
  bunki's page is one stylesheet of system fonts and default colours over a
  flat list, and bunki-core hands it a session list with no notion of who
  dispatched whom. Adopting the visual design means the page needs a single
  source of colour tokens a CI check can read, typefaces served from its own
  origin under a strict content policy, and dispatch lineage read through one
  more niwa command without slowing the list or loosening the guards that
  hold bunki-core to read-only commands.
upstream: docs/prds/PRD-bunki-visual-design-adoption.md
---

# DESIGN: bunki visual design adoption

## Status

Draft

## Context and Problem Statement

The page bunki-core serves is a React app in `ui/`, bundled by one esbuild
call (`ui/scripts/build.mjs`) into `dist/assets/` and embedded in the binary.
Its look is 264 lines of `ui/src/styles.css` with no colour tokens, no
typefaces of its own and marks drawn as words. bunki-core serves it under
`default-src 'self'` with no inline style or script allowed, and every test
of the page runs under Node against a stand-in DOM that computes no styles.
The visual design in `docs/wireframes/visual-design/` defines 41 colour
tokens per mode, three typefaces it fetches from a font service, five mark
shapes, and a rail that draws sessions as a tree of who dispatched whom.

Four technical gaps sit between the two.

**Lineage isn't in anything bunki-core reads.** The session list comes from
one `niwa sessions --json` run per request, shared by every request that
arrives while it runs, and bunki-core keeps nothing between requests. Who
dispatched whom lives in a different niwa command, `niwa lineage list
--json`, which answers for one workspace at a time and must run from that
workspace's folder. The requirements fix the command's exact words and ask
for three things that pull against each other: the session list must never
wait on a lineage read (a started session still shows within 5 seconds and a
mark change within 10, even when a lineage read hangs), a new parent link
must show within 10 seconds, and a link from an earlier read must never be
drawn after a later read of that workspace failed. A failure degrades one
workspace, not the list. Meanwhile bunki-core may run niwa only in shapes
that `readonlycheck`, the strace check, the scripted fixture and the fake
niwa all agree on, so a seventh shape has to be added to each of them
together, with self-tests that still refuse `lineage show` and `lineage
list` without `--json`.

**Colours have no single source.** The requirements ask that every colour
the page draws come from tokens holding the design's values, that the page
follow the system's light or dark setting without a reload and without a
control of its own, and that a CI check compute the contrast of every listed
pair from the page's own token source, failing text under 4.5:1 and marks
under 3:1, and failing a token that is in no pair. They also ask for lints
the page doesn't have: no colour value outside the token definitions, gold
tokens only on the Your turn mark, the band and the permission request's
edge, danger tokens only on errors and refusals, and spacing and radii taken
from tokens. The page's lint today reads TypeScript only.

**Typefaces must ship inside the page.** The three families, at seven
weights between them, must be served from bunki-core's origin, total no more
than 1 MB in the built page, cover Latin and every character of bunki's own
words (the wordmark's 分岐 included), and carry their licences. The build
has no loader for font files, the upstream families run to several megabytes
a weight because they cover Japanese, and nothing in the toolchain subsets a
font.

**The page's structure changes while another change is in flight.** The
rail gains a band of sessions waiting on the person, a tree or flat list
below it, and a control between them whose choice is remembered. The main
area gains a home view, takes the new-session form out of the rail, and
gains three ways back home. Every word a person reads says "session". The
permission-requests work is being built on the same components, stylesheet,
types and fixtures at the same time, and the requirements ask that this
feature keep to the page's styling, words and list so the two merge cleanly.

The requirements also name what must be shown in a real browser: computed
colours in each mode, resolved typefaces, the Working arc under reduced
motion, focus outlines, and that the page makes no request to another
origin. The stand-in DOM can't show any of these, so the design has to say
which test carries them.

## Decision Drivers

- **D1. The list never waits on lineage.** Whatever reads lineage runs
  apart from the session-list read, so a slow or hanging `niwa lineage
  list` costs the tree and nothing else.
- **D2. No stale tree, per workspace.** A workspace's parent links come
  only from its latest read. A failed, late or unparseable read removes
  them and says so; other workspaces are unaffected.
- **D3. bunki-core stays stateless and read-only.** It keeps nothing
  between requests today and writes only under its data directory. The
  lineage read adds one fixed niwa shape, no background work, no cache and
  no file.
- **D4. Every guard learns the shape together.** `readonlycheck`, the
  strace allow-list, the scripted session, the fake niwa and `CLAUDE.md`
  name the same seven shapes, each with a planted violation it must catch.
- **D5. One source for token values.** The stylesheet, the contrast check
  and the comparison against the design all read the same file, so a value
  changed there and nowhere else changes all three.
- **D6. The page's content policy doesn't loosen.** `default-src 'self'`,
  no inline style, no script or font from another origin, and no `data:`
  font.
- **D7. No new work at build or install time.** `npm ci --ignore-scripts`
  followed by the existing build stays the whole recipe; the build fetches
  nothing and runs no font tooling.
- **D8. Merge cleanly with the permission-requests work.** Prefer new files
  over rewriting shared ones, keep wire names, file names and class names
  that tests and the other change depend on, and keep each step's diff to
  one concern.
- **D9. Each requirement is checked where it can be seen.** Structure and
  words under Node; computed style, fonts, motion and network in the
  installed-app test, which drives the real window.
- **D10. The older niwa keeps working.** bunki's minimum niwa predates the
  lineage command. On it, every workspace reads as "tree can't be read"
  and everything else behaves as before.

## Considered Options

Not written yet: a later /design phase replaces this line.

## Decision Outcome

Not written yet: a later /design phase replaces this line.

## Solution Architecture

Not written yet: a later /design phase replaces this line.

## Implementation Approach

Not written yet: a later /design phase replaces this line.

## Security Considerations

Not written yet: a later /design phase replaces this line.

## Consequences

Not written yet: a later /design phase replaces this line.
