---
schema: plan/v1
status: Active
execution_mode: coordinated
split_mode_source: intent
split_rationale: |
  Incremental Value. Each of the six pull requests changes something a person
  sees in the window on its own: nesting under the dispatching session, the
  design's colours and typefaces, the word "session", marks as shapes, the
  band with a tree or flat list, and the home view. The design chose additive
  steps so each lands beside the permission-requests work on the same page.
tracking_level: none
upstream: docs/designs/DESIGN-bunki-visual-design-adoption.md
milestone: "bunki visual design adoption"
issue_count: 6
---

# PLAN: bunki visual design adoption

## Status

Active

## Scope Summary

bunki's page adopts the visual design in `docs/wireframes/visual-design/`:
colour tokens in light and dark, three bundled typefaces, marks drawn as a
shape with a word, "session" wording, a rail with a band and a tree or flat
list, and a home view. bunki-core gains one read-only niwa shape,
`lineage list --json`, served per workspace as `bunki.lineage/v1`.

## Decomposition Strategy

**Walking skeleton.** The design adds one integration that crosses niwa, the
core and the page: the lineage read. Everything else is the page drawing what
it already holds in a new way. So Issue 1 runs that integration end to end on
one parent and one child (niwa's `lineage list --json`, the core's
`GET /api/lineage?root=`, a child row drawn one level under its parent in
today's list), and Issues 2 to 6 build on it: the look, the words, the marks,
the rail and the home view.

Issue 1 is wider than the design's first phase, which stops at the core. The
design's phase 1 leaves the page untouched, so its only checks would be the
route's answers. A thin page slice (a polling hook and one level of nesting)
makes the first pull request something a person can watch work, and gives the
rail in Issue 5 a hook that is already polling and already tested.

Where the shape of an issue follows from a decision the design made:

- **Lineage is its own document, read per workspace (Decision 1).** The
  session list's read path and its schema stay as they are, and a hanging
  lineage read can't hold the list. That's why Issue 1 adds a route and a
  schema file and doesn't touch `GET /api/tasks`, and why its criteria hold
  the list to its existing promptness limits while lineage hangs. A link
  lives only in the latest answer for its workspace, so a failed read shows
  no stale tree: Issue 1 proves that at the route and with one level of
  nesting, Issue 5 for the whole rail.
- **Tokens in one file, checked from that file (Decisions 2 and 3).** The
  contrast check and the CSS lint read `ui/src/tokens.css` itself, so they
  land with the tokens in Issue 2, not afterwards. Issue 2 also defines the
  mark colours and their pairs, although nothing draws a mark shape until
  Issue 4, so Issue 4 adds no token and can't lower a contrast floor by
  accident.
- **Wire names keep "task" (Decision 4).** File names, component names, API
  paths, schema and field names, and the class names tests select on don't
  change. That keeps Issue 3 to words alone, and lets it run beside Issue 2:
  one edits strings, the other edits the stylesheet.
- **Marks are inline SVG coloured by a class (Decision 5).** The page's
  content policy forbids inline styles, so a mark's colour comes from its
  state class and a token. Issue 4 therefore needs Issue 2's tokens, and the
  rail in Issue 5 needs Issue 4's one `Mark` component.
- **Additive steps (Decision 4).** The design chose to restyle in steps that
  each leave every CI job green, because the permission-requests work
  (tsukumogami/bunki#46) is being built on the same page at the same time.
  Six small pull requests merge beside it more easily than one large one.

The design's seventh phase (the guides and the remaining installed-app
assertions) has no pull request of its own: the guides' words go with Issue
3, and the remaining assertions with Issue 6, which is the last to land and
so the first place every view exists to assert on.

No docs-coverage item is added: the design declares no user-visible surface
field and names no guides folder, and the install guides' wording is in
Issue 3.

### Working beside the permission-requests work

tsukumogami/bunki#46 edits these files while this plan runs: `CLAUDE.md`,
`.github/workflows/ci.yml`, `core/cmd/bunki-core/e2e_test.go`,
`core/internal/api/api.go`, `core/internal/niwarun/niwarun.go`,
`core/internal/pagedata/pagedata.go`, `core/tools/fixture/script.go`,
`core/tools/fakeniwa/main.go`, `core/tools/readonlycheck`,
`core/tools/schemagen`, the files under `schema/`, `ui/src/App.tsx`,
`ui/src/Conversation.tsx`, `ui/src/MessageBox.tsx`, `ui/src/TaskList.tsx`,
`ui/src/api.ts`, `ui/src/styles.css`, `ui/src/types.ts`,
`ui/scripts/lint.mjs`, `ui/package.json`, the fixtures under `ui/test/` and
`desktop/test/installed.test.mjs`.

Every issue keeps its edits to those files small and additive, and puts new
behaviour in new files:

- Issue 1: new code in `core/internal/lineage` and `ui/src/lineage.ts`; the
  shared core and page files gain lines and lose none.
- Issue 2: styling only. `lint.mjs` stays as it is and the CSS lint goes
  beside it in `ui/scripts/lint-css.mjs`.
- Issue 3: words only in the shared components. No moved lines, no renamed
  identifiers or classes, no restructured markup.
- Issue 4: the drawing lives in `ui/src/Mark.tsx`; only the call sites
  change in `TaskList.tsx` and `Conversation.tsx`; `types.ts` is left alone;
  the mark rules are appended to `styles.css` as one block.
- Issue 5: `ui/src/Band.tsx` and `ui/src/SessionTree.tsx` are new;
  `TaskList.tsx` keeps `nav.task-list`, its loading, empty and problem lines,
  the held-elsewhere section and the row button, and hands the rest over.
- Issue 6: `ui/src/Home.tsx` is new; the change to `App.tsx` is the view
  state, the top bar and the Esc handler; new rules are appended to
  `styles.css` as one block; the permission card's behaviour is untouched.

Every issue keeps the class names existing tests select on (`.task-list`,
`button.task`, `.task-name`, `.mark`).

Criteria cite the PRD's requirements (R) and acceptance criteria (AC) in
`docs/prds/PRD-bunki-visual-design-adoption.md` by number.

## Issue Outlines

### Issue 1: feat(lineage): show a dispatched session under the session that dispatched it

**Repo**: tsukumogami/bunki

**Group**: lineage

**Goal**: bunki-core reads `niwa lineage list --json` per workspace and serves parent links at `GET /api/lineage?root=`, and the page draws a dispatched session's row one level under the session that dispatched it, in today's list and today's look.

**Acceptance Criteria**:
- [ ] Go tests of the join fail unless: of two entries for one session the one with the later `written_at` gives the parent, and on a tie the one listed first; a link whose child or parent isn't a listed session is dropped; every session on a loop of one, two or three has no link; a chain 50 sessions deep gives 49 links; links with the sources `observed`, `handed`, `keyed` and `unverified` all count; and each link's `id` and `parent` are the session list's ids (the dispatch id where there is one), matched from niwa's session ids (R16, AC20, AC21, AC54).
- [ ] `GET /api/lineage?root=<a listed workspace root>` answers 200 with `schema` `bunki.lineage/v1`, that `workspace_root`, `status` `ok` and `links` sorted by child id, no id twice as `id`, and nothing else from niwa's record (no niwa session id, source or timestamp); the answer validates against the generated `schema/bunki.lineage.v1.json`, and `go run ./core/tools/schemagen -check` exits non-zero when the Go types and that file differ.
- [ ] The route answers 400 to a missing `root` and to a relative one, 404 to a root no listed session has, the same refusal as `GET /api/tasks` without the per-start credential, and the list route's own error when the session list can't be read; a test shows that a `root` that is percent-encoded, holds `..` or differs from a listed root only by a trailing slash starts no niwa process.
- [ ] In the end-to-end test, with two workspaces and a fake niwa whose `lineage list` in one of them exits 1, exits 2 (as a niwa without the command does), prints something that isn't a lineage document, prints a document under another schema name, or doesn't answer within 10 seconds, that root's answer is 200 with `status` `unreadable` and an empty `links`, and the other root's answer is still `ok` with its links (R18, AC25, AC26).
- [ ] A root that answered `ok` with a link answers `unreadable` with no links on the next request once its read fails, and `ok` with the link again once a read succeeds; a root whose `lineage list` answers with no entries gives `ok` with no links, not `unreadable` (R18, AC27, AC29).
- [ ] A test shows that requests for one root arriving while its read runs cause one `niwa lineage list` run, that no more than 8 lineage reads run at once however many roots are asked for, that a read still waiting for a slot 10 seconds after it was asked answers `unreadable`, that a read whose first requester has gone still answers a second requester, and that bunki-core with a hanging lineage read still exits within `ShutdownLimit` when interrupted.
- [ ] With a fake niwa whose `lineage list` never answers, `GET /api/tasks` lists the sessions within 5 seconds of the page opening, and `TestPromptness` still passes its existing limits (a started session within 5 seconds, a mark change within 10) while lineage is read from four workspaces of 200 entries each (R20, AC31).
- [ ] `TestPromptness` fails unless a session that appears in the fake niwa's session list and lineage is reported under its parent by `/api/lineage` within 10 seconds (R19, AC30).
- [ ] `go run ./core/tools/readonlycheck` passes on the source with `lineage list --json` as the seventh allowed shape, and `-self-test` plants a `lineage show` call and a `lineage list` call without `--json` and fails unless each is reported (R27, R28, AC40).
- [ ] With `BUNKI_E2E_STRACE=1`, `TestEndToEnd` passes, records that the scripted session ran `niwa lineage list --json` from a workspace's folder, and fails a run that uses `lineage show` or `lineage list` without `--json`; `TestStraceAllowList` rejects both forms; the fake niwa exits 2 for any other `lineage` form; and the sentinel passes on the built binary after the scripted session, which now includes a lineage read, with no file changed under the home, the harness home or the workspace (R28, AC39, AC41).
- [ ] End to end: with bunki-core run against the fake niwa's lineage fixture in which session B names session A as its parent, `/api/lineage` for their workspace returns the link, and the page, given that answer, draws B's `button.task` row in a list nested one level inside A's item within the existing `nav.task-list`, while a session with no link, and every session of a root with no answer yet, sits at the top level (R15, R16, AC18 for one level).
- [ ] Page tests show that on each 5 second tick the page asks `/api/lineage` once per listed workspace root, never with two requests for one root in flight, and that a lineage request that never answers doesn't delay the next list poll; that after an answer of `unreadable`, a 400, 404 or 500, a failed request, or no answer within 25 seconds, B is drawn at the top level on the next draw and returns under A with the next `ok`; that a link whose child or parent isn't in the list the page holds isn't drawn; and that the number of rows always equals the number of listed sessions (R16, R18, AC22, AC27).
- [ ] The niwa minimum in `desktop/src/main/toolkit.ts` and the install guides is unchanged, and with a fake niwa whose `lineage list` exits 2 for every workspace the list shows every session at the top level and starting a session and sending a message work as before (R29, AC42, AC58).
- [ ] `CLAUDE.md` names `lineage list --json` among the shapes bunki-core may run and gives the count as seven, every command it lists for the page and the core appears as a CI step and the reverse, and the `skeleton` job fails when `schema/bunki.lineage.v1.json` is missing or empty (R33, AC47).
- [ ] The pull request's description records, with the niwa version and source files read, whether `niwa lineage list` only reads its record store and starts no program named by anything in the working directory, and whether the workspace roots `niwa sessions --json` reports come from niwa's own registry and not from a field a session can write; if either doesn't hold, a test shows the route answers 404 to a root that `niwa workspace list --json` doesn't report.
- [ ] Every CI job (`skeleton`, `ui`, `core` on Linux and macOS, `desktop`, `desktop-macos`, `snapshot`) is green on the pull request, with `npm test` in `ui/`, `go test -race ./...`, the end-to-end test, the sentinel and the installed-app test passing (R34, AC49).
- [ ] Must deliver: the `GET /api/lineage?root=` route and the `bunki.lineage/v1` document as specified above, a polling hook exported from `ui/src/lineage.ts` that gives each root's state as pending, ok with links, or unreadable, and fake niwa lineage fixtures selectable per working directory with a chosen exit status and delay (required by Issue 5).
- [ ] Must deliver: a page whose existing tests pass unchanged, with the class names `.task-list`, `button.task` and `.task-name` kept, no colour value added to `ui/src/styles.css`, no new word a person reads, and each row's mark still rendered where it is today, so the restyle, the rewording, the marks and the home view start from today's markup (required by Issues 2, 3, 4 and 6).

**Dependencies**: None

### Issue 2: feat(ui): draw the page in the design's colours and typefaces

**Repo**: tsukumogami/bunki

**Group**: look

**Goal**: Draw today's page in the design's colour tokens and three typefaces, in light and dark, with CI checks that keep the tokens, their contrast and the bundled font files honest.

**Acceptance Criteria**:
- [ ] A page test reads the light and dark token blocks of `docs/wireframes/visual-design/index.html` and the page's token file with the same reader and fails on a missing name or a differing value; changing one hex value in `ui/src/tokens.css` and nowhere else makes it fail (R1, AC1).
- [ ] `npm run lint` in `ui/` exits non-zero, naming the file and line, when a hex, `rgb(`, `hsl(` or named colour is added to `styles.css` or `fonts.css`, and when a margin, padding, gap or border-radius length is added that is not a token, zero or on the committed exception list; it exits 0 on the committed source (R1, R3, AC2, AC50).
- [ ] The CSS lint fails when a gold token is used under a selector outside its allowed list (the Your turn mark, the band, the permission request's edge) and when a danger token is used outside error and refusal selectors (R10, R11, AC11).
- [ ] The CSS lint's self-test runs as part of `npm run lint`, plants one violation of each rule above, and exits non-zero unless every one is reported; a construct outside the subset the reader knows is an error naming the line, not a skipped rule.
- [ ] `npm run contrast` exits 0 on the committed tokens and exits non-zero, naming the pair, the mode and the ratio, when a text token is changed so a pair falls to 4.4:1 or a mark token so a pair falls to 2.9:1, in light or in dark (R30, AC43).
- [ ] The contrast check reads `ui/src/tokens.css` itself: a value changed there and nowhere else changes the ratio it reports, and a token value that is not a six-digit hex colour, a `var()` of another token, a pixel length or a font stack is an error (R30, AC44).
- [ ] Adding a colour token that is in no pair of `ui/contrast.json` and not on its decorative list fails `npm run contrast`, naming the token (R31, AC45).
- [ ] `ui/contrast.json` holds every pair in the design's contrast table, each rail mark colour on `--rail-selected`, and the focus outline colour on the rail and on each main surface; removing any one of them is caught by a test or by the unlisted-token rule (R31, AC45).
- [ ] `node scripts/contrast.mjs --self-test` plants a failing text pair and a failing mark pair and exits non-zero unless both are reported; CI runs it, and the contrast check is its own CI step in the `ui` job so a failure names itself (R32, AC46).
- [ ] Must deliver: the mark colour tokens `--working`, `--waiting-mark`, `--idle`, `--off` and their rail variants `--rail-working`, `--rail-waiting`, `--rail-idle`, `--rail-off`, each listed in `contrast.json` as a `mark` pair on the surfaces it shows on, `--rail-selected` included, so a mark colour can be used without adding a token or a pair (required by Issue 4).
- [ ] In the installed-app test, with the colour scheme emulated light the page's canvas computes to `#F1F3F7` and the rail's background to `#17274D`; emulated dark, to `#0C1222` and `#101831`; switching the emulated setting changes both without a reload, and the page shows no control for it (R2, AC3).
- [ ] In the installed-app test, the computed font family of interface text resolves to Zen Kaku Gothic New and of a machine value to M PLUS 1 Code, and `document.fonts.check` is true for Zen Kaku Gothic New at 400, 500 and 700, M PLUS 1 Code at 400 and 500, and Shippori Mincho B1 at 600 and 700 (R3, R4, AC4).
- [ ] In the installed-app test, with name resolution mapped to nothing, loading the page and opening a session and the new-session form records no request to an origin other than bunki-core's, and no font is loaded from a `data:` address (R4, AC5).
- [ ] A request for a built `.woff2` file under `/assets/` answers 200 with `Content-Type: font/woff2` and `X-Content-Type-Options: nosniff`, on Linux and macOS alike, and a Go test fails if the type is anything else.
- [ ] A page test over the built page fails when the seven font files total more than 1 MB, when a built file's SHA-256 differs from the one recorded in `ui/src/fonts/README.md`, when a family has no licence file beside its files, and when a file's README entry lacks its upstream address, version and SHA-256, the subsetting tool's version and command, or its character list (R5, AC6).
- [ ] The same test decodes each file's character map and fails, naming the character and the file, when a character in a string literal of `ui/src` or in a sentence bunki-core sends is not covered (分岐 in the two Shippori Mincho B1 files included), and when a file holds a character outside the list its README entry gives (R4).
- [ ] The lineage work left one rule in `ui/src/styles.css`, `.task-list .task-children`, which indents a nested list. Its length becomes a spacing token or goes on the committed exception list, the nested `ul.task-children` markup in `TaskList.tsx` is untouched, and the page tests in `ui/test/lineage.test.tsx` pass unchanged.
- [ ] Every CI job stays green with `npm ci --ignore-scripts` then `npm run build` still the whole build of the page (no fetch, no new dependency in `ui/package.json`): `CLAUDE.md` lists `npm run contrast` among the page's commands and the workflow runs it as a step, the `skeleton` job's required-file list names the files this issue makes required, and `npm test` in `ui/`, `go test -race ./...`, the end-to-end test, the sentinel and the installed-app test pass (R33, AC47, AC49).
- [ ] E2E flow still works (do not break the skeleton)

**Dependencies**: Blocked by <<ISSUE:1>>

### Issue 3: feat(ui): say "session" wherever a person reads "task"

**Repo**: tsukumogami/bunki

**Group**: words

**Goal**: Every word a person reads on the page or hears from a screen reader, and every sentence bunki-core sends for the page to show, says "session" where it said "task", while wire names stay as they are and two tests keep it that way.

**Acceptance Criteria**:
- [ ] The page shows "New session", "The session is working" and "Select a session to read its conversation" where it showed "New task", "The task is working" and "Select a task to read its conversation." (AC14, R12).
- [ ] Every other visible line keeps today's sentence with "session" in place of "task": the list's loading and empty lines ("No sessions yet."), the heading for held messages of sessions no longer listed, the conversation's "no longer listed" and unreadable-record lines, the held-message sentences in the message box, and the line saying a session can't start in a workspace until its repositories clone. Mark words (Working, Your turn, Not running, Unknown, and the refusal words) are unchanged (R12).
- [ ] A screen reader hears "session" in every accessible name: the list's navigation landmark reads "Sessions", and no `aria-label`, legend, label or placeholder holds "task" (R12).
- [ ] A new page test renders every view (the list loading, empty and filled, a conversation in each status, the message box in each state, the new-session form and its workspace-making states, each error line) from fixtures whose session names, requests and conversation text hold no "task", and finds no "task" in visible text or accessible names in any letter case. Planting "task" in one visible string or one `aria-label` makes `npm test` in `ui/` fail (AC12).
- [ ] Every sentence bunki-core sends that the page can show says "session": the refusal reasons for a start and for a message, the unreadable-answer sentence, the already-starting sentence, the name rule, the held-message errors and the "no session with that id is listed" bodies (AC13, R12).
- [ ] `core/tools/wordcheck` parses the core's packages and its test fails on "task" in any string literal, in any letter case, outside a committed list of wire names (`/api/tasks` routes, `bunki.task-list/v1`, the `tasks` and `task` field names, `retask`, `niwa.retask/v1`, `<task-notification`, import paths). The test runs under `go test -race ./...`.
- [ ] `wordcheck` parses the packages the lineage work added (`core/internal/lineage`, and `lineage.go` in `core/internal/api` and `core/internal/niwarun`) with the rest, so the lineage route's refusal bodies fall under it. Comments and identifiers there that say "task" (`tasks.Task`, `listTasksRead`, `SourceResult.Unread`) are not string literals and stay; in the page, `ui/src/lineage.ts` keeps its type and function names and holds no word a person reads.
- [ ] `wordcheck` has a self-test with planted violations: a planted "This task is busy." in a core sentence fails it, and a wire name removed from the committed list fails it, so a check that stops catching things fails CI.
- [ ] Wire names are unchanged: `GET /api/tasks`, `GET /api/tasks/{id}/conversation`, `POST /api/tasks/{id}/messages`, `DELETE /api/tasks/{id}/held` and `POST /api/tasks` answer as before, the documents still carry `bunki.task-list/v1` with its `tasks` field, `go run ./core/tools/schemagen -check` passes with no change to the files under `schema/`, and the task-list and conversation fixture tests pass unedited in what they assert about the wire.
- [ ] The installed-app test expects the new words (the empty list reads "No sessions yet.") and still selects on `.task-list`, `button.task` and `.task-name`; the end-to-end test and the sentinel pass against the core's new sentences (R34, AC49).
- [ ] `README.md`, `docs/install/macos.md` and `docs/install/ubuntu.md` say "session" wherever they quote or describe the page ("The session list in bunki's own window", "the new-session box"); a search of the three for "task" finds no sentence that quotes or describes the page's words, and `niwa retask` and other command names are left alone (AC48, R33).
- [ ] `CLAUDE.md` says once that file names, component names, API paths, schema and field names and the class names tests select on keep "task" while every word a person reads says "session"; it describes `wordcheck` beside the other guards, its commands match the CI steps, and the `skeleton` job's file list holds the files this issue makes required.
- [ ] Must deliver: the settled wording ("session" in every visible string and accessible name, "New session" for the form) and a page word test that new components fall under, so the rail's new components and its New session button are written against words that no longer move (required by Issue 5).
- [ ] Every CI job stays green on the pull request: `skeleton`, `ui`, `core` on Linux and macOS, `desktop`, `desktop-macos` and `snapshot`.
- [ ] E2E flow still works (do not break the skeleton)

**Dependencies**: Blocked by <<ISSUE:1>>

### Issue 4: feat(ui): draw each state as a shape with its word

**Repo**: tsukumogami/bunki

**Group**: marks

**Goal**: Show every session's state as its own shape followed by its word, in the rail's rows and the conversation's header, so that a person tells the five states apart without colour and a screen reader still hears each word once.

**Acceptance Criteria**:
- [ ] For a list holding one session in each of `working`, `your_turn`, `not_running`, `unknown` and a refused session, each rail row shows a shape followed by the visible word Working, Your turn, Not running, Unknown or the refusal's word, and the conversation's header shows the same shape and word for each when it is selected (R7, AC8).
- [ ] The shapes are the design's: a ring with an arc, a filled diamond, a hollow circle, a dotted circle, and a dashed circle with a slash. A page test renders the five marks, strips class and colour attributes and compares the remaining markup pairwise; it fails if any two are equal, and it fails when one state's drawing is copied onto another (R8, AC9).
- [ ] Each shape is an SVG 14 pixels wide and high carrying `aria-hidden="true"` and `focusable="false"`, and each row's and the header's accessible text holds the state's word exactly once: not zero times, not twice (R8, AC9).
- [ ] A session refused with `instance-gone`, `job-entry-gone`, `transcript-gone` and `unknown-target` shows the dashed circle with a slash and the words Instance gone, Session gone, Record gone and Unknown to niwa; one refused with a reason the table has no word for shows Can't take messages. A refused session whose mark is `your_turn` shows the refused shape and word, not the diamond (R7, AC52).
- [ ] A mark value the page doesn't know draws the Unknown shape and word, and while the connection is lost every row draws the Unknown shape and word, a refused session's row included, as today's words do.
- [ ] In the installed app's window without reduced motion emulated, the Working mark's arc has a running animation whose computed `animation-name` is not `none`, and the ring around it does not turn with it (R9, AC10).
- [ ] In the installed app's window with `prefers-reduced-motion: reduce` emulated, the arc element is still present in the Working mark and visible, and its computed animation is `none`; the installed-app test asserts both, and fails an implementation that hides or removes the arc (R9, AC10).
- [ ] No mark element carries a `style` attribute, and the window records no content-policy violation while marks are drawn; the mark's colour in a rail row computes to the rail's variant of its state token and in the conversation's header to the main area's token.
- [ ] `ui/contrast.json` lists every mark colour as a `mark` pair against each surface it is drawn on: the rail's variants on the rail's background and on the selected-row colour, and the main-area variants on the main area's surfaces. `npm run contrast` passes with each at 3:1 or more in light and in dark, and lowering one mark token below 3:1 fails it naming the pair and the mode (R30, R31, AC45).
- [ ] The CSS lint passes: gold tokens colour the Your turn mark and nothing else this issue adds, no danger token colours any mark, the refused state included, and the mark rules hold no colour value outside the tokens (R10, R11, AC11).
- [ ] The words in `ui/test/marks.test.tsx` and the page's other existing tests still hold: every assertion about a mark's word, the refusal words and the lost-connection case passes unchanged or with the shape added beside it.
- [ ] The look work left `MarkLabel` in `ui/src/TaskList.tsx`, a `span.mark` holding the word alone with `mark-your-turn` added for Your turn, used by the rail's rows and by `Conversation.tsx`, and four rules in `ui/src/styles.css` (`.mark`, `.tasks .mark`, `.mark-your-turn`, `.tasks .mark-your-turn`). The `Mark` component takes its place in both callers, the `mark-your-turn` class stays the Your turn mark's, since it is the one mark class on the CSS lint's gold list, and nothing is added to `GOLD_CLASSES` or `DANGER_CLASSES` in `ui/scripts/css.mjs`. Any spacing or radius a mark rule sets is a token or zero.
- [ ] `ui/contrast.json` already holds the mark pairs the look work listed: `--working`, `--idle`, `--off` and `--waiting-mark` on `--surface` and `--canvas`, and `--rail-working`, `--rail-waiting`, `--rail-idle` and `--rail-off` on `--rail` and `--rail-selected`. This issue adds only the pairs a mark is drawn with that the file lacks, and adds no colour token the design page doesn't have, since `ui/test/tokens.test.ts` compares the two.
- [ ] The wording work's tests hold: no string this issue adds under `ui/src` says "task", so `ui/test/words.test.tsx` passes, and the refusal words are the ones on the default branch.
- [ ] The permission request work (tsukumogami/bunki#46) adds a fifth mark value, `waiting`, shown as "Waiting on you" under a `.mark-waiting` class with an icon of its own. It was not on the default branch when this issue was detailed. The component is written so that a session waiting on the person's answer to a permission request takes the design's gold "waiting on you" treatment, and no sixth colour: if `waiting` is on the default branch when the work is done, it draws the Your turn diamond in gold with the word the design gives a session waiting on the person, the `.mark-waiting` rules and the separate icon go, and the pairwise test above counts it with the state it shares a shape with; if it is not, the component's lookup from mark value to shape, word and class is one table, so that adding `waiting` later is one row. The pull request's description says which of the two happened.
- [ ] Must deliver: one `Mark` component that takes a session entry and draws the state's shape and word, usable in any row on the rail and in the main area, with the gold Your turn diamond coloured through its state class (required by Issue 5).
- [ ] Every CI job stays green: `skeleton`, `ui`, `core`, `desktop`, `desktop-macos` and `snapshot`, with any new required file added to the `skeleton` job's list and `CLAUDE.md` kept in step with the workflow (AC49).
- [ ] E2E flow still works (do not break the skeleton)

**Dependencies**: Blocked by <<ISSUE:1>>, <<ISSUE:2>>

### Issue 5: feat(ui): open the rail with what waits on the person, then a tree or a flat list

**Repo**: tsukumogami/bunki

**Group**: rail

**Goal**: The rail opens with a "Waiting on you" band of the sessions that wait on the person, and below it shows every listed session exactly once, either grouped by workspace under the session that dispatched it or in one flat run, with the choice remembered across launches.

**Acceptance Criteria**:
- [ ] The landed work this builds on: `ui/src/lineage.ts` holds `useLineage`, `RootLineage`, `rootLineage` and `lineageRoots`, which keep each root's state (pending, ok with its links, unreadable) and already treat a refusal, a failed request and no answer in 25 seconds as unreadable, and `nest`, which draws one level only. This issue replaces `nest` and its one-level rows with the full tree and leaves the reading of lineage as it is; `ui/src/TaskList.tsx` draws the rail's list inside `nav.task-list` and its rows as `button.task` with `Mark` from `ui/src/Mark.tsx`, which stays the one thing that draws a state. A session's age comes from the entry's `created`, which may be null, and its workspace from `workspace_root`.
- [ ] The rail has no workspace names today: only the new-session form reads the workspaces document (`getWorkspaces` in `ui/src/NewTask.tsx`). The rail reads workspace names from that same document without a second kind of request to bunki-core, and a root the document doesn't name, or a document that can't be read, falls back to the last element of the root's path as the criterion below says.
- [ ] The Tree or Flat choice is kept in the window's `localStorage` under a key of its own, apart from the credential `storedCredentials` keeps there, and is passed in the way the credential store is, so the page's tests can give a store that throws.
- [ ] The band's classes are `.band` and names starting `.band-`, which are already on `GOLD_CLASSES` in `ui/scripts/css.mjs`, and its heading takes the `--t-band` and `--lh-band` tokens; no class is added to the gold or danger lists, every margin, padding, gap and radius the rail's new rules set is a spacing or radius token or zero, and no colour token is added that the design page doesn't have. Selectors and identifiers may keep "task"; no string a person reads says it, so `ui/test/words.test.tsx` passes.
- [ ] `TaskListHeader` in `ui/src/TaskList.tsx` renders nothing and is where the Tree and Flat control and the place for the "New session" button go. The permission request work (tsukumogami/bunki#46), not on the default branch when this issue was detailed, gives that header a count of sessions waiting on an answer ("N waiting on you") and adds a `waiting` mark value. If it is on the default branch when the work is done: a session whose mark is `waiting` is waiting on the person, so it is in the band and its count whatever its parent, the band's count is the one count of what waits on the person, and the header's separate count goes. If it is not, the function that decides band membership is the one place such a rule would be added. The pull request's description says which happened.
- [ ] With three parentless sessions at their turn in two workspaces, the rail's list opens with a band headed "Waiting on you" and the count 3, holding the three entries newest first, each with the Your turn mark and its word, the session's name, its workspace's name and its age; clicking an entry selects that session. With no session at its turn the band shows "Nothing is waiting on you." and the count and entries are gone (R13, AC15, AC16).
- [ ] A session at its turn whose parent is listed in the same workspace is not in the band or its count and shows once, below, with the Your turn mark; a parentless session at its turn shows twice, once in the band and once below; a parentless session whose mark is `your_turn` but whose `can_message` is false shows its refused state in its row and is not in the band or its count (R13, R14, AC17, AC53).
- [ ] In Tree, under the heading "Sessions", two workspaces' sessions show in two groups, each headed by the workspace's name from the workspaces document, or by the last element of the root's path when that document has no entry for the root or can't be read. Given A, B naming A as parent and C naming B, B's row sits one list inside A's and C's one inside B's, with the design's branch lines; siblings and top-level sessions are newest first, and a session with no creation time sorts last (R15, AC18, AC19).
- [ ] For every fixture (links to a session not in the list the page holds, a link between sessions of two different workspace roots, a link the lineage answer still carries for a session that has just left the list), the number of rows below the band equals the number of listed sessions, each session has one row, and no row is drawn for a session that isn't listed; the child of an uncounted link sits at its group's top level, and is in the band if it is at its turn (R16, AC20, AC22).
- [ ] After an `ok` answer that drew B under A, an `unreadable` answer, a 400, 404 or 500, a failed request, or no answer within 25 seconds for that workspace puts every one of its rows at the top level, newest first, under its heading with the line "The session tree can't be read for this workspace."; B, if at its turn, is now in the band; the other workspace's tree is unchanged; and no draw after the failure shows B under A until an `ok` answer carries the link again, at which point the line goes (R18, AC25, AC27, AC28).
- [ ] A workspace with no answer yet shows its sessions at the top level with no line, as does one whose `ok` answer has no links; a workspace whose root leaves the list and later returns starts again with no links and no line until its next answer (R18, AC29).
- [ ] The rail shows a two-part control labelled "Tree" and "Flat" above the band, and assistive technology is told which of the two is chosen. Flat shows every session of every workspace in one run, newest first, each row also showing its workspace's name, with no group headings, no nested lists, no branch lines and no "can't be read" line even for a workspace whose latest answer is unreadable; the band is the same in both, and choosing Tree restores the groups (R17, AC23).
- [ ] A first launch opens on Tree. After choosing Flat and reloading, the rail shows Flat. With the stored value removed, set to anything other than `tree` or `flat` (for example `FLAT` or an empty string), or with a store that throws when read, the rail shows Tree; with a store that throws when written, choosing Flat still switches the rail and nothing breaks (R17, AC24).
- [ ] Each workspace group is exposed to assistive technology with the workspace's name as its accessible name, and each row exposes its depth: a top-level row level 1, a row one and two generations under it levels 2 and 3. The rows don't take the `tree` role, and each row's accessible text holds its state's word once (R16a, AC55).
- [ ] A chain of 150 sessions in one workspace draws all 150 rows with no list nested more than 100 deep; the rows past the hundredth level stay after their parent in order, drawn at the hundredth level's indent, and each still reports its true level, 101 to 150. A chain 50 deep draws 50 levels (R15, AC21).
- [ ] Sessions created 30 seconds, 9 minutes, 3 hours and 2 days ago show the ages `now`, `9m`, `3h` and `2d` in band entries and rows alike; a session with no creation time shows no age (AC59).
- [ ] The selected session's band entry and its row both show the selected look and are both marked as current; when the selected session is no longer listed, no entry or row is marked. Band entries, rows and both parts of the control are reached by Tab and worked by Enter and by Space (R21, R26, AC32, AC56).
- [ ] The rail keeps what it does today: the loading and empty lines, a workspace's problem line, the notice shown when niwa's records are read directly, the held-elsewhere section and the Refresh control, with their current words. While the connection to bunki-core is lost every row reads Unknown and the band holds no entry (R21, AC32).
- [ ] In the installed-app test, the window opens on Tree, shows Flat after Flat is chosen and the window reloaded, and shows Tree again after the stored value is set to something else and the window reloaded (R17, AC24).
- [ ] In the installed-app test, with a populated band the only elements in the window whose colour, background or border computes to a gold token are Your turn marks and the band's heading and count, and with an empty band no element inside it computes to a gold token; `npm run lint` still passes with the band's selectors on the gold list and no colour value outside `ui/src/tokens.css` (R10, AC11, AC16, AC60).
- [ ] Must deliver: a place at the top of the rail, above the Tree and Flat control, where a "New session" button can go without moving the band; the selected row and the selected band entry each findable as the current element, with a click on either reported to the caller so a second click can be told from a first; and the band's entries and count, together with the number of sessions showing Working, available from one function outside the rail's components (required by Issue 6).
- [ ] Every CI job (`skeleton`, `ui`, `core` on Linux and macOS, `desktop`, `desktop-macos`, `snapshot`) is green on the pull request, the `skeleton` job's file list names the files this issue makes required, and `CLAUDE.md` matches the workflow (R33, R34, AC49).
- [ ] E2E flow still works (do not break the skeleton)

**Dependencies**: Blocked by <<ISSUE:1>>, <<ISSUE:3>>, <<ISSUE:4>>

### Issue 6: feat(ui): show the home view when no session is selected

**Repo**: tsukumogami/bunki

**Group**: home

**Goal**: Show the home view in the main area whenever no session is selected and the new-session form is closed, with the wordmark, Esc and the selected row all returning there, so that a person always has an overview to rest on and a way back to it.

**Acceptance Criteria**:
- [ ] The landed work this builds on, all in `ui/src`: `App.tsx` draws three columns, the rail (`aside.column.tasks`, whose header holds an `h1` reading "bunki" and the Refresh control, then the new-session form `NewTask`, then `TaskList`), the main area (a one-sentence notice when nothing is selected, else `Conversation`), and an empty third column (`ContextPanel`). Its `select` ignores a click on the session already selected. `TaskList` takes a `top` slot drawn above the Tree and Flat control, empty today, which is where the rail's "New session" button goes. `arrange` and `waitsOnPerson` in `lineage.ts` give the band's entries and count and place every session; `Band.tsx` draws a band entry; `workspaceName` and `age` give an entry's workspace and age; `Mark` draws a state. The home view takes its entries, its "waiting on you" count and its "working" count from those same functions, with no second rule for who waits on the person.
- [ ] The form stays mounted while hidden, so its fields, its make progress and the workspaces document it reads (which `App.tsx` also turns into the rail's workspace names through `onWorkspaces`) keep working when it isn't shown; the rail still gets its workspace names on a first load where the form has never been opened.
- [ ] The permission request work is on the default branch. A session with a permission request open has the mark `waiting`, drawn as the gold diamond with its own word under the class `mark-asks`; `waitsOnPerson` puts it in the band whatever dispatched it, so it is in the home view's list and its count too, with that mark and word. Wherever a criterion below says the only gold is on Your turn marks, read it as Your turn marks and that mark. The permission card and the hand-off notice (`PermissionCard.tsx`, `HandOffNotice.tsx`) show inside the selected session's conversation and are not changed here; they don't show on the home view or beside the form, a card's own controls keep working, and Esc pressed with focus on one of the card's buttons goes home like Esc anywhere outside a field.
- [ ] Three places still say gold is drawn only on Your turn marks and the band, written before the permission request work landed: the comment on the installed-app test's gold case in `desktop/test/installed.test.mjs`, the sentence about that case in `CLAUDE.md`, and the header comment of `ui/scripts/lint-css.mjs`. Each is corrected to name the permission request's mark and the permission card's edge as well, and the installed-app gold case's assertion is checked against a fixture state that has a `waiting` session if the fixture can make one.
- [ ] The same rules as the earlier issues hold: no string a person reads says "task" (`ui/test/words.test.tsx`, `core/tools/wordcheck`); no colour value outside `ui/src/tokens.css`; gold and danger tokens only under classes on the lint's lists, with none added; spacing and radius from tokens, zero, or a length the wireframe itself uses listed in `ui/css-exceptions.json`; any new token pair in `ui/contrast.json`.
- [ ] On opening, and whenever no session is selected and the form is closed, the main area shows the home view and not an empty conversation or the old one-sentence notice: the line "N working · M waiting on you", the heading "Waiting on you", one entry per band session with its mark and word, name, workspace name and age, and a "New session" button with the line "or pick a session on the left to read its conversation". Clicking an entry shows that session's conversation and marks its row selected (R22, AC33).
- [ ] With two sessions working, two parentless sessions at their turn and one at its turn under a listed parent, the home view reads "2 working · 2 waiting on you" and lists exactly the two the band lists; a parentless session at its turn that niwa refused a message to is in neither the list nor the count (R22, AC57, AC53).
- [ ] With sessions listed and none at its turn the home view shows "Nothing is waiting on you."; with no sessions listed it shows "No sessions yet." in place of the counts line. On the home view the only elements whose colour, background or border computes to a gold token are Your turn marks (R22, R10, AC34, AC60).
- [ ] With a session selected, pressing Esc with focus outside any field shows the home view with no row marked selected, in the band and in the list below both. Pressing Esc with focus in the message box leaves the session selected and its conversation showing (R23, AC35).
- [ ] Clicking the selected session's row again, from the band entry or from its row below, shows the home view and clears the selected look in both places; clicking a different row still selects that session (R23, R21, AC35).
- [ ] The wordmark reads "分岐 bunki" in the top bar, is a button with the accessible name "bunki, home", is reached by Tab and activated by Enter and by Space, and from a conversation or the open form shows the home view. In the installed app's window its computed font resolves to Shippori Mincho B1 for the two characters as well as the Latin, and its colour is not a gold token (R24, R4, R10, AC36, AC4, AC11).
- [ ] With text typed and not sent in a session's message box, going home by any of the three ways and selecting that session again shows an empty message box (R23, AC35a).
- [ ] The rail's "New session" button and the home view's each show the form in the main area, with Workspace, Name, Run as and Request in that order. At no time are the conversation and the form shown together, and the form is no longer drawn in the rail. The main area fills the width the rail leaves: the empty third column takes no space, and in the installed app's window the main area's right edge meets the window's (R6, R25, AC7, AC37).
- [ ] Esc with focus outside a field, or the wordmark, closes the form and shows the home view; Esc with focus in one of the form's fields or its workspace `select` leaves the form open. Starting a session closes the form and shows the new session's conversation with its row selected (R23, R25, AC35, AC37).
- [ ] Text typed into the form's Name and Request fields, and the chosen workspace and Run as value, are still there after going home or selecting a session and opening the form again. While hidden, the form is out of the tab order and hidden from assistive technology (R25).
- [ ] A workspace make started from the form keeps reporting progress while the form is hidden: after going home during a make and coming back, the form shows the make's current state, not the state it had when it was left, and a repository that failed can still be retried. Every assertion the page's existing tests make about the form, its validation messages, what a start sends and each make and retry state still holds (R25, AC37).
- [ ] Tabbing from the top of the page reaches the wordmark, the rail's New session button, the Tree and Flat control, each band entry and each row, then the main area's controls; Enter and Space on a row each select it. In the installed app's window each of those controls, and the home view's entries and button, shows when focused by keyboard a computed outline at least 2 pixels wide whose colour is `--accent` on the main surfaces and `--rail-ink` on the rail, and `ui/contrast.json` holds each outline token as a `mark` pair at 3:1 or more against every surface it shows on, in light and in dark (R26, R31, AC38, AC45).
- [ ] In the installed app's window the computed font size and line height of body text, a rail row's name, a mark's word, a band heading and the selected session's title are 14 on 22, 13.5 on 20, 12.5 on 16, 12 on 16 and 22 on 30, and opening the home view and the new-session form records no request to an origin other than bunki-core's (R3, R4, AC50, AC5).
- [ ] Each acceptance criterion of the PRD that an earlier issue did not check is checked by a test this issue adds or extends, among them AC7, AC33 to AC38, AC35a, AC50 and AC57, the home view and the form in the "task" word test of AC12, and every row of the design's "Where each requirement is checked" table that names the installed-app test and has no assertion there yet. The pull request lists each PRD criterion with the test that carries it.
- [ ] Every CI job stays green: `skeleton`, `ui`, `core`, `desktop`, `desktop-macos` and `snapshot`, with any new required file added to the `skeleton` job's list, and `CLAUDE.md` read against the workflow so each command it lists is a CI step and the reverse (R33, R34, AC47, AC49).
- [ ] E2E flow still works (do not break the skeleton)

**Dependencies**: Blocked by <<ISSUE:1>>, <<ISSUE:5>>

## Dependency Graph

```mermaid
graph TD
    I1["I1: lineage read and one level of nesting"]
    I2["I2: colours and typefaces"]
    I3["I3: session wording"]
    I4["I4: marks as shapes"]
    I5["I5: band, tree and flat list"]
    I6["I6: home view"]

    I1 --> I2
    I1 --> I3
    I1 --> I4
    I2 --> I4
    I1 --> I5
    I3 --> I5
    I4 --> I5
    I1 --> I6
    I5 --> I6

    classDef done fill:#c8e6c9
    classDef ready fill:#bbdefb
    classDef blocked fill:#fff9c4
    classDef needsDesign fill:#e1bee7
    classDef needsPrd fill:#b3e5fc
    classDef needsSpike fill:#ffcdd2
    classDef needsDecision fill:#d1c4e9
    classDef tracksDesign fill:#FFE0B2,stroke:#F57C00,color:#000
    classDef tracksPlan fill:#FFE0B2,stroke:#F57C00,color:#000

    class I1 ready
    class I2,I3,I4,I5,I6 blocked
```

**Legend**: Green = done, Blue = ready, Yellow = blocked, Purple = needsDesign, Cyan = needsPrd, Red = needsSpike, Lavender = needsDecision, Orange = tracksDesign/tracksPlan

## Implementation Sequence

**Critical path**: Issue 1, Issue 2, Issue 4, Issue 5, Issue 6. Five of the
six issues sit on it.

**In parallel**: after Issue 1 lands, Issues 2 and 3 can run side by side
(one edits the stylesheet, the other edits strings). Issue 4 starts once
Issue 2 lands and can run beside Issue 3 if that is still open.

**Merge order**: each issue is its own pull request in tsukumogami/bunki, so
the order of pull requests is the order of issues: lineage, look, words,
marks, rail, home. Words may land before or after marks; both must land
before the rail.

**What each merge leaves**: every pull request leaves all six CI jobs green
and updates `CLAUDE.md`, the workflow and the `skeleton` job's file list for
what it adds, so the plan can stop after any issue with the page in a
shippable state.
