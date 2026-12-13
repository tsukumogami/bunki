---
schema: design/v1
status: Proposed
problem: |
  bunki's page is one stylesheet of system fonts and default colours over a
  flat list, and bunki-core hands it a session list with no notion of who
  dispatched whom. Adopting the visual design means the page needs a single
  source of colour tokens a CI check can read, typefaces served from its own
  origin under a strict content policy, and dispatch lineage read through one
  more niwa command without slowing the list or loosening the guards that
  hold bunki-core to read-only commands.
decision: |
  bunki-core runs `niwa lineage list --json` on request, per workspace,
  joins it to the listed sessions and serves parent links as a document of
  its own, which the page polls beside the session list and combines only
  when it draws. Tokens live in one CSS file switched by a media query and
  read by a contrast check and a CSS lint; seven subset font files are
  committed and emitted by the existing build; marks are inline SVG with
  their word. The work lands in seven additive steps that keep wire, file
  and class names.
rationale: |
  Keeping lineage out of the session list means the list never waits on
  it, a failure costs one workspace, and the core still holds nothing
  between requests, so there is no tree to go stale. The session-list
  document stays untouched, which also keeps this clear of the
  permission-requests work on the same page. Plain CSS tokens make the
  file the browser loads the file the check reads, and committed fonts
  with hand-written readers keep the build one esbuild call with no new
  dependency.
upstream: docs/prds/PRD-bunki-visual-design-adoption.md
decision_provenance: inline-resolved
---

# DESIGN: bunki visual design adoption

## Status

Proposed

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

### Decision 1: How lineage reaches the page

Resolved inline. The page needs, for every listed session, the id of its
parent among the listed sessions, or nothing. niwa holds that in a second
command that answers one workspace at a time, from that workspace's folder,
keyed by session ids the page never sees: the page knows sessions by the id
bunki-core gives them, which is the dispatch id when there is one. Something
has to run the command per workspace, match its entries to the listed
sessions, and get the result to the rail, and the list must not wait on any
of it (D1), no link may outlive a failed read of its workspace (D2), and
bunki-core must keep nothing between requests (D3).

The workspace folders to read come from the session list itself, so a
lineage read can only start once a list read has answered. That ordering is
what makes the obvious shape, lineage inside the list read, expensive.

#### Chosen: a lineage document per workspace, read on request and joined in the core

bunki-core gains one route, `GET /api/lineage?root=<workspace root>`, which
answers a new document, `bunki.lineage/v1`: the workspace root, a status of
`ok` or `unreadable`, and a list of links, each a session's id and its
parent's id, both in the ids the session list uses. To answer, the core
takes the current session list through the same shared read the list route
uses, so a lineage request that arrives while a list read is running joins
it and starts no second one. It refuses with 404 a root that isn't the
workspace root of a listed session, then runs `niwa lineage list --json`
with that root as its working directory and a 10 second limit. Requests for
the same root that arrive while a read is running share its answer; nothing
is kept once it is given. At most 8 lineage reads run at once across all
roots; a read past that waits for a slot, and its 10 seconds include the
wait.

The join happens in the core, in a package of its own with Go fixtures. For
each session id it keeps the entry with the latest `written_at`, the first
listed on a tie. Both `session_id` and `parent_session.id` are niwa session
ids, never dispatch ids, and the join matches each against the session id
the core already holds for every listed session (`Session.SessionID` in
`core/internal/tasks`), then writes the link in the list's own ids. It
drops a link whose child or parent isn't listed, and
drops every link of a session that sits on a loop, a session naming itself
included. What leaves the core is therefore a forest over listed sessions
with at most one parent each. Any non-zero exit, a timeout, output that
doesn't parse or a document under another schema name gives `unreadable`
with no links. A niwa without the command exits non-zero, so the older
niwa needs no case of its own (D10).

The page asks for each listed workspace root from the same 5 second timer
tick as the list, on an in-flight slot per root that is separate from the
list's, so a hanging lineage read holds back only that root's next lineage
request. For each root the page keeps only the latest answer. `unreadable`,
a refused or failed request, or no answer within 25 seconds replaces the
root's links with none and marks the workspace unreadable. The 25 seconds
guard only against a core that doesn't answer at all: they are longer than
the list read's 10 seconds followed by the lineage read's 10, so the page
never gives up on an answer the core would still have given. Until a root's
first answer arrives its sessions show at the top level with no failure
line. When the page draws, it ignores a link whose child or parent isn't in
the list it currently holds, which keeps a link between two answers of
different ages from drawing a row for a session that has left.

The cost is one more niwa run per workspace per tick, and a link that shows
up to one tick after its session does.

#### Alternatives Considered

**A parent field on each session-list entry.** The list read would run the
lineage command for each workspace after `niwa sessions` answers and put
`parent` on each entry. Rejected because the list then waits on every
lineage read: a hanging one holds the list for 10 seconds against a 5
second promptness limit (D1), and a shorter budget for lineage alone makes
trees flicker under load. It also changes the session-list schema, which
the permission-requests work is changing too (D8).

**A background refresher with a cache in the core.** The core would read
lineage on its own timer and serve the last result with the list. Rejected
because it gives bunki-core state between requests and niwa runs with no
page open (D3), and because a cached answer is exactly the stale tree D2
forbids unless every entry carries its age and the page reasons about it.

**One lineage document for all workspaces.** A single route would read every
workspace and answer once. Rejected because the answer waits for the
slowest workspace, so one hanging read delays every tree to 10 seconds and
a failure is no longer one workspace's (D2).

**Pass niwa's lineage through and join on the page.** The core would return
niwa's entries and add session ids to the list so the page can match them.
Rejected because it puts session ids and niwa's other lineage fields on the
wire for no use, and moves the loop and tie rules into TypeScript, away
from the Go fixtures that the end-to-end tests already share.

### Decision 2: Where the tokens live and how they are checked

Resolved inline. The same 41 colour values per mode are needed by the
stylesheet, by the contrast check and by a test that compares them with the
design (D5). The page must switch modes with the system setting and no
control (and under a content policy with no inline script, D6), and it
needs lints over CSS that nothing in `ui/` can parse today (D7 rules out
adding a build stage or a dependency tree to do it).

#### Chosen: one CSS file of custom properties, a media query, and strict readers

`ui/src/tokens.css` holds every token and nothing else: the light colours,
the spacing steps, radii, type sizes and font stacks in a `:root` block,
and the dark colours in a `:root` block inside `@media
(prefers-color-scheme: dark)`. `styles.css` imports it and takes every
colour, spacing length and radius from `var()`. The rail has its own tokens
in each block, so it is indigo in both without a rule of its own.

Two scripts read the source files directly. `ui/scripts/contrast.mjs`
parses `tokens.css` with a reader that accepts only what the file may
hold: the two blocks, declarations whose value is a six-digit hex colour, a
`var()` of another token, a pixel length or a font stack. Anything else is
an error, so the reader can't silently skip a value it doesn't understand.
It resolves aliases, then computes the WCAG ratio of each pair in
`ui/contrast.json` in both modes. That file lists pairs as foreground,
background and kind (`text` at 4.5:1, `mark` at 3:1) and a second list of
decorative tokens; a colour token in neither fails the check. Its
`--self-test` runs the same code over a planted token file with one failing
text pair and one failing mark pair and fails unless both are reported.

`ui/scripts/lint-css.mjs` reads `styles.css` and `fonts.css` with a reader
for the subset the page writes (flat rules, `@media`, `@keyframes`,
`@font-face`, `@import`) and fails on a colour value of any form, on a gold
token used under a selector outside a short list in the script (the Your
turn mark, the band, the permission request's edge), on a danger token
outside error and refusal selectors, and on a margin, padding, gap or
radius length that isn't a token or zero, with a committed list of
exceptions. It has a planted self-test like the existing TypeScript lint,
and joins `npm run lint`. The contrast check gets its own `npm run
contrast` and its own CI step, so a failure names itself.

The comparison with the design is a page test: it reads the two token
blocks from `docs/wireframes/visual-design/index.html` with the same reader
and fails on a missing name or a differing value.

The focus outline uses tokens the design already has, `--accent` on the
main surfaces and `--rail-ink` on the rail, listed as mark pairs. If either
falls under 3:1 on a surface when the check first runs, the implementation
picks another existing token for that surface; the design adds no colour.

#### Alternatives Considered

**Tokens as a TypeScript or JSON module that generates the CSS.** Rejected
because the generated stylesheet is either a committed second copy, which
D5 exists to prevent, or a new stage that must run before esbuild, the
tests and the lints.

**A `.dark` class toggled by script, as the wireframe does.** Rejected
because no inline script is allowed, so the page would paint light until
the bundle runs, and following a change needs a listener that the media
query makes unnecessary.

**Check the built stylesheet in `dist/`.** Rejected because lint would need
a build first and would read minified output, and the requirement names
the page's source.

**A CSS parser dependency for the lints.** Rejected because it brings a
dependency tree into `ui/` to parse a stylesheet this repository owns and
can hold to a small subset; the strict reader fails loudly when the subset
is left.

### Decision 3: How the typefaces are produced, bundled and served

Resolved inline. Three families at seven weights must come from
bunki-core's own origin, fit in 1 MB, and cover Latin and bunki's own
words, 分岐 included. The upstream files are several megabytes each because
they cover Japanese. The build is one esbuild call that fetches nothing
(D7), and fonts may not be inlined as `data:` URLs (D6).

#### Chosen: seven committed subset files, emitted by esbuild's file loader

Seven WOFF2 files are committed under `ui/src/fonts/`, one per family and
weight, each subset once by a contributor to Basic Latin, Latin-1
Supplement, the punctuation bunki's words use (the middle dot of the home
view's counts line among them) and, in the two Shippori Mincho files, the
wordmark's two characters. Beside them sit each family's licence text and a
`README.md` giving, for each file, the upstream address, version and
SHA-256 of the file it was cut from, the subsetting tool's version and
command, the character list, and the subset's own SHA-256. The three families are
published under the SIL Open Font License, which permits a subset to be
redistributed with its licence; the implementation confirms from each
licence file whether the family reserves its name and, if one does, records
how the subset is named.

`ui/src/fonts.css` declares the seven `@font-face` rules with `font-display:
swap` and relative `url()`s. The build gains `loader: { ".woff2": "file" }`
and hashed asset names, so the files land in `dist/assets/` beside the
script and stylesheet, are embedded with them, and are served by the
existing assets route under `default-src 'self'`. That route sets
`Content-Type: font/woff2` for the extension itself, since Go's built-in
type table doesn't know it and the system's table varies by machine.

A page test reads the built files: it checks each against the README's
hash, sums their sizes against 1 MB, and decodes each file's character map
to confirm it holds every character found in the string literals of
`ui/src` and in the sentences bunki-core sends, so a new word with an
uncovered character fails a test instead of drawing in a fallback face. It
also fails a file whose character map holds a character outside the
README's list, so a file can't carry more than it says.
WOFF2 stores the character map untransformed inside its Brotli stream,
which Node can decompress, so the reader is small; if it proves fragile in
implementation, the fallback is to carry coverage in the installed-app
test by measuring each character's rendered width against the fallback
face.

#### Alternatives Considered

**Font packages from npm.** Rejected because their Latin slices leave out
the wordmark's characters, whose Japanese slices are spread over many
numbered files, and because it adds three dependencies whose install-time
contents the build would have to trust.

**Subset at build time from committed full fonts.** Rejected because it
commits tens of megabytes and puts a font subsetter in every build (D7).

**Inline the fonts in the stylesheet as `data:` URLs.** Rejected because the
content policy blocks them, and allowing `data:` for fonts loosens it (D6).

### Decision 4: One pass or steps, and what keeps its name

Resolved inline. The feature touches every component of the page and
several files of the core, while the permission-requests work edits the
same components, stylesheet, types and fixtures (D8). The requirements
leave open whether to restyle in one pass or in steps, and they keep wire
names as "task" while every word a person reads becomes "session".

#### Chosen: additive steps over unchanged names

The work lands in seven steps, each leaving CI green and each about one
concern: the core's lineage read; tokens, typefaces and their checks over
the existing markup; the words; the marks; the rail's band and tree; the
home view, the form's move and the wordmark; then the guides and what is
left of the installed-app assertions. Each step that changes what the real
window shows adds its own assertions to the installed-app test, so a wrong
computed colour or an unresolved font is caught in the step that caused
it. New behaviour goes in new files (`Mark.tsx`,
`Band.tsx`, `SessionTree.tsx`, `Home.tsx`, `lineage.ts`, `tokens.css`,
`fonts.css`), and existing files change where they must: `App.tsx` for the
layout and view state, `TaskList.tsx` to hand its rows to the new
components, `styles.css` throughout. File names, component names, API
paths, schema and field names, and the class names tests select on
(`.task-list`, `button.task`, `.task-name`) keep "task"; none is a word a
person reads or hears. The new-session form stays mounted and is hidden
when it isn't the main area's view, so `NewTask.tsx` keeps its polling and
its tests and changes only its words and classes.

Each step carries the documentation and CI changes its own code needs, so
`CLAUDE.md` and the workflow never disagree with the tree between steps.

#### Alternatives Considered

**One pass.** A single change restyles and restructures everything.
Rejected because it conflicts with the parallel work in every shared file
at once, and one failing criterion holds the whole feature.

**Rename files, classes and routes to "session".** Rejected because it moves
every line the other change touches and every selector in the installed-app
test for nothing a person can see, and the requirements already keep wire
names.

**A second stylesheet behind a switch until the last step.** Rejected
because two looks would have to keep working and nothing needs the old one
once a step has landed.

### Decision 5: How the marks are drawn

Resolved inline. Five states each need a shape that differs from the others
without colour, followed by a visible word, on the dark rail and on the
light or dark main area. The Working arc turns, and must be drawn but still
under reduced motion. No inline style is allowed (D6), and the difference
between shapes has to be testable under Node (D9).

#### Chosen: one component rendering inline SVG and the word

`Mark.tsx` takes a session entry and renders a 14 pixel inline SVG with
`aria-hidden="true"` and `focusable="false"`, then the word in a `span`.
Each state has its own elements: a ring and an arc, a filled diamond, a
hollow circle, a dotted circle, a dashed circle with a slash. Strokes and
fills use `currentColor`, and a class per state sets the colour from the
tokens, with the rail's variants applied by the rail's own selector. The
arc sits in a group with a class that a CSS `@keyframes` rule rotates; a
`@media (prefers-reduced-motion: reduce)` rule sets `animation: none` on
that class, so the arc stays drawn. The refused state's word still comes
from today's reason table. A page test renders the five marks, strips class
and colour attributes and compares the remaining markup pairwise.

#### Alternatives Considered

**CSS-only shapes on empty elements.** Rejected because dotted and dashed
borders differ across engines and zoom levels, and geometry that lives in
a stylesheet can't be compared in the Node tests.

**An SVG sprite file referenced with `use`.** Rejected because an external
sprite's parts can't take a class from the page, so the arc couldn't turn
alone, and it adds a request.

**An icon font.** Rejected because it is an eighth font file to produce and
a glyph can't animate one part of itself.

## Decision Outcome

**Chosen: a per-workspace lineage document joined in the core, one token
file with strict readers, seven committed subset fonts, additive steps, and
inline SVG marks**

### Summary

bunki-core learns one read-only niwa shape, `lineage list --json`, run from
a listed workspace's folder with a 10 second limit, and serves it through
`GET /api/lineage?root=` as `bunki.lineage/v1`: a status and a list of
child and parent ids over the sessions the list holds. The core does the
matching by session id, keeps the latest entry per session, drops links to
sessions it doesn't list and frees every session on a loop, so the page
receives a forest or the word `unreadable` and never niwa's own fields.
`readonlycheck`, the strace allow-list, the scripted fixture, the fake
niwa and `CLAUDE.md` all move from six shapes to seven in the same step,
with planted `lineage show` and bare `lineage list` calls that each guard
must refuse.

The page polls that route per workspace beside its list poll, keeps only
each workspace's latest answer, and builds the rail from the list and
those answers with one pure function: the band (parentless sessions at
their turn that can take messages), workspace groups with nested rows, or
the flat run. A workspace with no answer yet has no links; one whose
latest answer is unreadable, refused or missing after 25 seconds has no
links and shows the line. The Tree or Flat choice is one `localStorage`
value read behind a guard. The main area holds a view state of home, a
session or the new-session form, with Esc, the selected row and the
wordmark all returning home.

Every colour, spacing step and radius comes from `ui/src/tokens.css`,
which a media query switches between light and dark. The contrast check
and the CSS lint read source files with readers that fail on anything
outside the subset they know. Seven subset WOFF2 files are committed with
their licences and hashes and emitted by esbuild's file loader into the
embedded assets. Marks are inline SVG with their word. What needs a real
browser (computed colours per mode, resolved fonts, the still arc, focus
outlines, no foreign request) is asserted in the installed-app test over
the DevTools protocol.

### Rationale

The lineage route and the page's per-workspace state are two halves of one
rule: the only place a parent link lives is the latest answer for its
workspace, so there is nothing to go stale in the core and one thing to
clear on the page. Keeping the session-list document untouched is what lets
this land beside the permission-requests work, and it is also what keeps
the list fast. Holding the tokens in plain CSS means the file the browser
loads is the file the check reads, and the media query removes the only
script the mode switch would have needed. Committed subset fonts and
hand-written readers trade some one-time care for a build that stays one
esbuild call with no new dependency. The steps are ordered so each adds
files more than it rewrites them, and the names tests and the other change
rely on never move.

## Solution Architecture

### Overview

Two read paths run side by side. The list path is today's, unchanged: the
page asks `GET /api/tasks`, the core runs `niwa sessions --json`, the page
draws. The lineage path is new: for each workspace root in the list the
page asks `GET /api/lineage`, the core runs `niwa lineage list --json` in
that folder, joins it to the listed sessions and answers links. The page
combines the two only when it draws, in a pure function, so either can be
late or missing without the other noticing.

The look is three source files, `tokens.css`, `fonts.css` and
`styles.css`, bundled by the existing esbuild call, with two scripts that
read them in CI.

### Components

In the core:

- **`core/internal/niwarun`** gains `Lineage(ctx, dir)`. It refuses a `dir`
  that isn't absolute, runs niwa with the constant arguments `lineage`,
  `list`, `--json`, the read timeout of 10 seconds and the existing output
  limit, and returns standard output. Standard error is discarded as for
  every other run.
- **`core/internal/lineage`** (new) parses `niwa.lineage.list/v1`, reading
  only `session_id`, `written_at` and `parent_session.id` from each entry
  and refusing any other schema name, and exposes `Join(entries, tasks)`,
  which returns the links described in Decision 1, sorted by child id. It
  opens no file and runs nothing.
- **`core/internal/pagedata`** gains the `Lineage` and `LineageLink` types,
  and `core/tools/schemagen` writes `schema/bunki.lineage.v1.json` from
  them.
- **`core/internal/api`** gains the route and a small per-root in-flight
  table, the same pattern as the list's shared read: the first request for
  a root starts the read, later ones wait on it, and the entry is removed
  when the read ends. A counting limit of 8 holds the reads running at
  once across roots. The read runs under the server's context, not the
  first requester's, so one page closing doesn't fail another's answer;
  shutdown cancels it. The assets route sets `font/woff2` for `.woff2`.
- **`core/tools/readonlycheck`** adds `{"lineage", "list", "--json"}` to
  its allowed shapes and two planted violations to its self-test. The
  end-to-end test's strace allow-list and `TestStraceAllowList` gain the
  same shape and the same two refusals.
- **`core/tools/fakeniwa`** answers `lineage list --json` from fixture
  files chosen by its working directory, with the exit status and delay
  the fixture gives, and exits 2 for any other `lineage` form.
  **`core/tools/fixture`** adds a lineage read to the scripted session.
- **`core/tools/wordcheck`** (new, tests only) parses the core's packages
  with `go/parser` and fails on the word "task" in a string literal, with
  a committed list of wire names that keep it.

In the page:

- **`tokens.css`, `fonts.css`, `fonts/`** as Decisions 2 and 3 describe.
- **`lineage.ts`** holds `useLineage(fetchFn, roots, tick)`, the
  per-root state, and `arrange(entries, lineage, names)`, the pure function
  that returns the band's entries and either workspace groups of nested
  rows or the flat run.
- **`Mark.tsx`** draws a state. **`Band.tsx`** draws the band.
  **`SessionTree.tsx`** draws groups and nested rows. **`Home.tsx`** draws
  the home view. `TaskList.tsx` keeps the `nav.task-list`, the loading,
  empty and problem lines, the held-elsewhere section and the row button,
  and delegates the rest.
- **`App.tsx`** holds the view state (`home`, a session id, or `new`), the
  top bar with the wordmark button, the document-level Esc handler, and
  the remembered Tree or Flat choice.
- **`scripts/contrast.mjs`, `scripts/lint-css.mjs`, `contrast.json`** as
  Decision 2 describes.

### Key Interfaces

The lineage document:

```json
{
  "schema": "bunki.lineage/v1",
  "workspace_root": "/home/dev/work/alpha",
  "status": "ok",
  "links": [
    { "id": "d-4f2a", "parent": "d-19c0" }
  ]
}
```

`status` is `ok` or `unreadable`; `links` is empty when unreadable. Both
ids are ids from the current `bunki.task-list/v1`, both sessions have
`workspace_root` equal to the document's, no id appears twice as `id`, and
following `parent` from any link ends. The route needs the per-start
credential like every other `/api/` read, answers 400 to a missing or
relative `root`, 404 to a root no listed session has, and the list
route's own error when the session list can't be read. The page treats
every answer but a 200 with `status: ok` as unreadable.

The page's state per workspace root is one of `pending` (no answer yet),
`ok` with links, or `unreadable`. `arrange` has these rules:

- A link counts only when its child and parent are both in the entries it
  was given and share a workspace root.
- The band holds entries whose mark is `your_turn`, whose `can_message`
  isn't false, and which have no counted link, newest first.
- In Tree, each workspace is a group headed by its name; a `pending` or
  `unreadable` workspace has every session at the top level, and
  `unreadable` adds the line. In Flat there are no groups and no line.
- Every entry appears exactly once below the band.

A group's name comes from the workspaces document the new-session form
already reads, matched by root, and falls back to the root's last path
element.

The rows keep their markup, `li > button.task`, inside nested `ul`s. Each
`li` carries `aria-level`, and each group is a `section` with the
workspace's name as its `aria-label`. Lists nest to 100 levels; a row
deeper than that keeps its true `aria-level` and its place under its
parent but is drawn at the hundredth level's indent, so a chain as long
as the list can't build a document deep enough to stall the window. The tree doesn't take the `tree`
role: rows are reached by Tab and worked by Enter and Space as the
requirements ask, and the `tree` role would promise arrow-key movement the
page doesn't have.

The remembered choice is the `localStorage` key `bunki.rail.view`, holding
`tree` or `flat`. The read is wrapped so a missing store, a thrown error or
any other value gives `tree`; a failed write is ignored.

`contrast.json`:

```json
{
  "pairs": [
    { "fg": "--ink", "bg": "--canvas", "kind": "text" },
    { "fg": "--rail-waiting", "bg": "--rail-selected", "kind": "mark" }
  ],
  "decorative": ["--line", "--rail-line"]
}
```

### Data Flow

On each 5 second tick the page starts a list read unless one is running,
and for each root in the list it last drew, a lineage read unless that
root has one running. Fired together, they reach the core while the
session read is in flight and share it, so a tick usually costs one
`niwa sessions` run and one `niwa lineage list` run per workspace.

When a list answer arrives the page redraws with the lineage it holds.
When a lineage answer arrives it replaces that root's state and the page
redraws. A session that is new in the list sits at the top level until
the next lineage answer for its workspace, at most one tick and one read
later. A root that leaves the list has its state dropped.

On a failure the core answers `unreadable` at once (non-zero exit, bad
output) or 10 seconds after the lineage read started (no answer). The page replaces the root's links
with none and shows the line under that workspace's heading. The next
tick asks again, and the tree returns with the first `ok`.

### Where each requirement is checked

| What | Where |
|------|-------|
| Join rules: latest entry, missing parent, loops, depth, sources | Go tests of `core/internal/lineage` |
| The seven shapes and the refused forms | `readonlycheck` self-test, `TestStraceAllowList`, end-to-end under strace |
| Unreadable in each form, per workspace; no stale link; a hanging read doesn't hold the list; links within 10 seconds; 4 by 200 entries | end-to-end and promptness tests with the fake niwa |
| Band, tree, flat, counts, ages, words, home, the three ways home, form order, accessible names and levels, mark geometry | page tests on the stand-in DOM |
| Token names and values against the design; font size, hashes and coverage | page tests reading source and built files |
| Contrast floors, unlisted tokens | `npm run contrast` with its self-test |
| Colours outside tokens, gold and danger uses, spacing lengths | `npm run lint` |
| Computed colours in each mode and on change, resolved fonts, type sizes, the still arc, focus outlines, gold only where allowed, no request to another origin, the remembered choice across a reload | installed-app test over the DevTools protocol, with media features emulated and name resolution mapped to nothing |
| No "task" in the core's sentences | `core/tools/wordcheck` test |

## Implementation Approach

Each phase is one pull request's worth of work that leaves every CI job
green, and each updates `CLAUDE.md`, the workflow and the `skeleton` job's
file list for what it adds.

### Phase 1: The lineage read

Deliverables: `niwarun.Lineage`; `core/internal/lineage` with its fixtures;
the `pagedata` types and generated schema; the route with its in-flight
table; the seventh shape in `readonlycheck`, the strace allow-list, the
fake niwa and the scripted session, with the planted refusals; end-to-end
cases for each unreadable form and for a hanging read; the promptness
cases. `CLAUDE.md` names seven shapes. The page doesn't change. This phase
also reads niwa's source to confirm the two things Security Considerations
asks about the command and the listed roots.

### Phase 2: Tokens, typefaces and their checks

Deliverables: `tokens.css`, `fonts.css`, the seven font files with
licences and README; the build's file loader and the `font/woff2` content
type; `contrast.mjs`, `contrast.json`, `lint-css.mjs`, their self-tests,
the `contrast` script and CI step; `styles.css` rewritten onto tokens over
today's markup; the token comparison and font tests. In the installed-app
test: computed colours in each mode and on a change of mode, resolved
fonts, and no request to another origin.

### Phase 3: Words

Deliverables: every visible word and accessible name changed to "session"
in the page and in the core's sentences; the page's word test and
`wordcheck`; the installed-app test's expected words.

### Phase 4: Marks

Deliverables: `Mark.tsx` with the five shapes, used wherever the mark
shows today (rows and the conversation's header); the animation and its
reduced-motion rule; the geometry and accessible-text tests; the still
arc asserted in the installed-app test.

### Phase 5: The rail

Deliverables: `lineage.ts` with `useLineage` and `arrange`; `Band.tsx` and
`SessionTree.tsx`; the Tree and Flat control and its remembered value;
workspace names; ages; selection drawn in both places; page tests for the
band, tree, flat, unreadable and pending cases; in the installed-app
test, the remembered choice across a reload and gold only where allowed.

### Phase 6: Home, the form and the wordmark

Deliverables: the view state in `App.tsx`; `Home.tsx`; the top bar and
wordmark button; the new-session form shown in the main area and the
rail's New session button; Esc and the selected row returning home; focus
outlines, asserted in the installed-app test; the empty third column
collapsed in CSS; page tests for each.

### Phase 7: The guides

Deliverables: the README and install guides saying "session" where they
quote the page; type sizes and any assertion from the table above not yet
in the installed-app test; a last read of `CLAUDE.md` against the
workflow.

Phases 1, 2 and 3 don't depend on one another. Phase 4 needs 2, phase 5
needs 1, 3 and 4, phase 6 needs 5, and phase 7 needs 6.

## Security Considerations

The design adds one process shape, one read route, seven binary files and
one stored value. It adds no dependency, no write and no outside request.

**Lineage output is untrusted input.** niwa writes lineage from what
agents' sessions report, so its content can be wrong or hostile. The
existing 32 MiB output limit and the 10 second timeout bound the read. The
parser reads three fields per entry and refuses any other schema name. No
string from lineage reaches the page: the answer holds only ids the session
list already carries, so there is nothing new to escape or render. The
join is iterative and linear in entries plus listed sessions, and frees
every session on a loop, so a parent graph built to make it spin can't.
The page's `arrange` is iterative as well and draws only links between
sessions it lists, so no answer can add a row.

**The `root` parameter chooses niwa's working directory.** A folder holding
a planted workspace configuration could change what niwa does there. The
route therefore starts a process only for a root that equals, as a string,
the workspace root of a session niwa has just listed, and answers 404
otherwise, before anything runs. The check sits in the route and
`niwarun.Lineage` separately refuses a relative path. The argument list is
three constants, and tests cover a `root` that is percent-encoded, holds
`..` or differs from a listed root only by a trailing slash: none starts a
process. Two things about niwa are assumed and not yet checked: that
`lineage list` only reads its record store and starts no program named by
anything in the working directory, and that the workspace roots `niwa
sessions` reports come from niwa's own registry of workspaces, not from a
field a session can write. The first phase confirms both in niwa's source.
If either doesn't hold, the route also requires the root to be one that
`niwa workspace list --json` reports, which bunki-core already runs for
the workspaces document.

**The guards match the whole shape.** `readonlycheck` and the strace
allow-list compare the full argument list, and each plants `lineage show`
and `lineage list` without `--json` in its self-test, so a guard loosened
to a prefix fails CI. The sentinel still fails on any changed file.

**Process count is bounded.** One lineage read runs per listed workspace at
a time, at most 8 run at once however many workspaces are listed, and
requests for a root in flight wait on it, so neither a caller with the
credential nor a long list of workspaces can multiply niwa processes.
Each read's output is held to the existing limit and released when the
answer is given. A read
outlives its requester by at most the timeout and ends at shutdown with
the others. The route needs the per-start credential like every `/api/`
read.

**Font files are pinned, not fetched.** The wireframe loads its typefaces
from a font service; the page doesn't, and the installed-app test asserts
no request leaves bunki-core's origin. Each committed file records the
address, version and SHA-256 of the upstream file it was cut from, the
subsetting tool's version and command, and its own SHA-256. The hash of
the subset sits in the same change as the file, so it catches a later
swap and nothing more; what a reviewer of the first change can check is
the upstream hash and, from the test, that each file's character map
holds exactly the recorded characters. Subsetting isn't promised to
reproduce byte for byte. The browser sanitizes fonts before use and the
window's renderer is sandboxed. The content policy stays `default-src
'self'` with no inline style and no `data:` font, and font responses carry
`X-Content-Type-Options: nosniff` like every other.

**Depth is bounded.** A legal chain can be as long as the session list. The
join and `arrange` don't recurse, and the rail nests lists to 100 levels
and no further.

**What the new document exposes.** Parent links between sessions the
caller can already list, and a workspace root the list already holds.
niwa's session ids, link sources and timestamps aren't forwarded, and
nothing from lineage is logged. Workspace names newly shown in headings
and accessible names are rendered as text, as session names are.

**The stored choice is validated.** `localStorage` on a local port can be
written by whatever served that port before; only the two literal values
are accepted and anything else reads as Tree.

**Residual risk.** Three things remain. A reviewer can't read a binary
font, so trust in the seven files rests on the upstream hash and the
character-map test, and a parser bug in the browser's font code would be
reachable by a hostile file that got past both. A session whose lineage
entry names a listed parent leaves the band, as the requirements define
it; if an agent can cause niwa to record a false parent, it can keep a
session at its turn off the top of the rail, though the session keeps its
gold mark in its place and nothing is hidden from the list. That follows
from the requirement, not from this design, and is recorded here for the
requirement's owner. Last, until the first phase has checked niwa's
source, the folder niwa's lineage read runs in is trusted on the strength
of `niwa sessions` alone; the fallback above closes that if the check
fails.

## Consequences

### Positive

- The session list's read path, document and schema don't change, so the
  list is exactly as prompt as today and the permission-requests work
  meets no conflict there.
- A parent link has one home, the latest answer for its workspace. There
  is no cache to invalidate in the core and one value to clear on the
  page.
- The file the browser loads is the file the contrast check reads.
- The build stays one esbuild call with no new dependency and no fetch.
- An older niwa needs no special case: its refusal reads as unreadable.

### Negative

- niwa runs more often: one `lineage list` per listed workspace every 5
  seconds while a page is open, where today there is one `sessions` run.
  With a niwa that lacks the command, each of those is a run that fails.
- A new session can sit at the top level, and in the band if it is at its
  turn, for up to one tick before its link arrives.
- A workspace whose lineage read hangs keeps the links of its last good
  answer for up to 10 seconds, until the read is counted as failed, and
  for up to 25 if bunki-core itself stops answering.
- A session at its turn that lineage places under a listed parent isn't
  in the band, so a wrong link can keep a session off the top of the
  rail; it still shows its gold mark in its place.
- The CSS readers accept a subset. A contributor who writes CSS outside
  it (nesting, a new at-rule, an `rgb()` token value) gets a lint or check
  failure and must widen the reader on purpose.
- The font files are binary and produced by hand. Adding a character to
  bunki's words that they don't cover means subsetting again.
- Class and file names say "task" while the page says "session".

### Mitigations

- The lineage read is bounded: one in flight per workspace, 10 seconds,
  the existing output limit, and none at all when no page is polling.
  niwa's refusal on an older version is immediate.
- The brief top-level placement is at most one tick and matches what the
  requirements allow: a link must show within 10 seconds, and it does.
- The reader's errors name the line and the construct, and each script's
  self-test keeps it from passing by reading nothing.
- The fonts' README records the command and character list, and the
  coverage test names the missing character and the file, so subsetting
  again is a known, small task.
- `CLAUDE.md` says once that wire, file and class names keep "task".
