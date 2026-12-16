---
schema: design/v1
status: Accepted
problem: |
  The step line shows each running koto workflow's current state with its
  last-activity time, but not the steps the workflow already passed or when
  it entered each one, so a person who wants a task's history still opens a
  terminal and asks koto. koto 0.53.0 now prints that history with `koto
  session list --execution-dir <dir> --steps`; bunki-core admits only the
  listing without `--steps`, its steps document has nowhere to carry the
  history, and the page has nowhere to show it.
decision: |
  bunki-core runs `koto session list --steps --execution-dir <folder>`
  first and, only on exit 2 or an answer over the 1 MiB cap, today's plain
  listing inside the same 3-second read, always on koto's local backend.
  Each run in bunki.steps/v1 gains an optional `history`, written
  only when koto's history for the row is complete, at most 1,000 entries,
  well formed and ending at the row's state. The page keeps each run's
  current-step line as on main and adds an open, scrolling "Step history"
  under it listing every state entered with koto's time, or "The step
  history can't be read." The guards admit exactly that one more shape.
rationale: |
  Trying the flag and falling back keeps the current-step line on koto
  0.51.0 and older while costing one run, as today, on a koto that has it;
  a version probe would add a third shape and go stale, and running both
  shapes would double every read. Carrying the history inside each run
  reuses every never-stale rule the step line already has, and one
  sentence for any history bunki can't vouch for avoids showing a partial
  list. Bucket-only sessions stay out of reach, as they are for the step
  line, because the cloud listing takes 34 to 50 seconds.
---

# DESIGN: bunki passed steps

## Status

Accepted

## Context and Problem Statement

The step line (`docs/designs/current/DESIGN-bunki-workflow-step-line.md`)
answers one question about a selected task: which step each of its running
koto workflows is on. bunki-core runs `koto session list --execution-dir
<folder>` from the task's instance folder through `core/internal/kotorun`,
keeps the running root workflows (`core/internal/steps`), and serves them as
`bunki.steps/v1` on `GET /api/tasks/{id}/steps`. The page draws one line per
run under the conversation header (`ui/src/StepLine.tsx`): the run's id, its
state and `last activity` with the time of its last event of any kind. A read
that fails in any way shows "The workflow step can't be read."

That design left the steps a run has passed for later, because koto had no
released read for them. koto 0.53.0 ships one (tsukumogami/koto#943, built in
tsukumogami/koto#969). `--steps` adds a `steps` object to every non-anchor row
of the same listing:

```json
"steps": {
  "complete": true,
  "reason": null,
  "entries": [
    {"state": "entry",             "entered_at": "2026-12-16T22:46:48.956Z"},
    {"state": "context_injection", "entered_at": "2026-12-16T22:46:58.968Z"},
    {"state": "analysis",          "entered_at": "2026-12-16T22:51:18.253Z"}
  ]
}
```

Measured on koto 0.53.0 (2026-12-16), from a niwa instance folder holding one
running work-on session, with `KOTO_SESSION_BACKEND=local`:

- The listing with `--steps` answered in 33 ms, exit 0, and carried seven
  entries for that session, oldest first, the last one equal to the row's
  `state`. `reason` is present as `null` when `complete` is true.
- `--steps` without `--execution-dir` exits 2 and prints
  `{"command":"session list","error":"--steps is valid only with
  --execution-dir"}` on stderr.
- A folder with no sessions answers `{"excluded_remote_only": 0, "sessions":
  []}`, exit 0, as the plain listing does.

koto's own contract for the field, from tsukumogami/koto#969: `entries` holds
one `{state, entered_at}` per `transitioned`, `directed_transition` or
`rewound` event, oldest first, the initial state included and every loop or
rewind repeated. `entered_at` is the event's timestamp as the log records it,
the same form `finished_at` uses. A log cut short at its last line gives
`complete: false` with reason `truncated_tail`, and the row is still read. A
malformed line or a sequence gap gives the entries before it, `complete:
false` with `malformed_event` or `sequence_gap`, and the row reads
`unreadable`. A session whose log has no readable header gives `unreadable`
and no entries. Anchor rows carry no `steps`. koto 0.52.0 already accepts
`--steps` and printed the same answer as 0.53.0; koto 0.51.0 and older refuse
it, in either flag order, with exit 2, a usage text on stderr and nothing on
stdout (measured 2026-12-16). So the floor is a behaviour, not a version
bunki can name.

Three parts of bunki stand in the way. `kotorun` builds one argument list,
and every guard that holds the core read-only (`core/tools/readonlycheck`, the
strace allow-list `kotoShapes` in the end-to-end test, and the scripted
session in `core/tools/fixture/script.go` that the end-to-end test and the
sentinel share) admits that one shape exactly. `bunki.steps/v1` carries `{id, state,
last_activity}` per run, with `additionalProperties: false`. The page has one
line per run and nothing to put a history in.

The cloud backend matters because koto can keep its sessions in a bucket. The
step line already runs koto with `KOTO_SESSION_BACKEND=local`: under
`--execution-dir` koto leaves out every row only the bucket holds, so a
folder's rows come from this host's store whichever backend the person uses,
and the cloud listing of the whole bucket takes far longer than the 3-second
limit. The steps read has to say what it shows for a session whose state is
in the bucket.

## Decision Drivers

- **koto's record, unchanged.** Each step shown is a state koto recorded
  entering, with the `entered_at` koto printed for it, so the page agrees with
  `koto session list --steps` run from the same folder. bunki doesn't
  reformat, merge or drop entries; a history it can't vouch for is replaced
  whole by a sentence, never shown in part.
- **Never stale.** The step line's rule carries over: a passed step is shown
  only from the latest read for the selected task, and a read that fails shows
  a sentence, never an earlier list.
- **The current-step line keeps working.** The line for each run stays as it
  is on main, including with a koto that refuses `--steps`, which some people
  will still run when this ships.
- **The guards widen by one named shape.** bunki-core still starts koto only
  through `kotorun`, and the read-only guards admit exactly the shapes this
  design names, each with planted violations.
- **Same cost bound.** The read still runs only for the selected task, at
  most once per poll, inside the 3-second limit and the two read slots.
- **No counts.** The step line's no-count rule holds: no number of steps,
  fraction, percentage, `progress` or `meter`.
- **The word rules.** Core strings never say "task"; page text says
  "session" (`core/tools/wordcheck`, `ui/test/words.test.tsx`).

## Considered Options

### Decision 1: How bunki-core reads the passed steps from koto

The step line runs one koto shape, `session list --execution-dir <folder>`,
with `KOTO_SESSION_BACKEND=local`. `--steps` adds the history to that same
listing, but a koto that refuses the flag (0.51.0 and older) answers exit 2
with nothing on stdout. The read has to get the history from a koto that has
it, keep the current-step line on a koto that doesn't, and say what it shows
for a session whose state lives in koto's cloud bucket.

Key assumptions:

- A session started on this host keeps its full log in this host's store
  under the cloud backend. Measured on one live session, whose seven entries
  all came back from the local read on a host configured for the cloud
  backend.
- Exit 2 from the steps shape means this koto doesn't accept `--steps`.
  koto's other exit-2 case for the flag, `--steps` without `--execution-dir`,
  can't come from bunki's shape.
- The instance folders bunki reads are on this host and their agents run
  here, so their sessions are in the local store.
- `--steps` marks the same rows `unreadable` as the plain listing. That's
  koto's stated contract in tsukumogami/koto#969 ("the row stays
  `unreadable` as it is today"), so a row that would fail the read on main
  fails it here too, and no row that reads on main fails here.

#### Chosen: Try `--steps` first, read again without it on exit 2, inside one read, on the local backend

`steps.List` runs `koto session list --steps --execution-dir <folder>`
first, `--steps` before the folder so the folder still ends the argument list
as the guards require. On exit 0 one answer gives both the current step and
the history. On exit 2, or when the steps answer is larger than `kotorun`'s
1 MiB cap, it runs today's plain shape under the same deadline and the same
read slot, shows each run's current step as main does, and marks every run's
history as not readable. The cap case matters because `--steps` adds a
history to every non-anchor row, finished sessions included, so a folder
whose plain listing fits could outgrow the cap with histories; falling back
keeps its current-step line as main shows it. Any other failure of either
run is the whole line's "can't be read", as today. koto's stderr is never
read for the decision, only the exit status and the cap. Nothing is
remembered between polls, so upgrading or downgrading koto while bunki runs
takes effect on the next read.

On a koto that has `--steps` the read is one run of about 34 ms, the same as
today. On one that refuses it, the refused run took 3 to 14 ms before the
plain one. The guards admit exactly one more shape.

The read stays on the local backend. The cloud backend's listing of the whole
bucket took 34 to 50 seconds, far past the 3-second limit, and under
`--execution-dir` koto leaves out rows only the bucket holds under either
backend. A session whose log is only in the bucket (started on another host)
has no row, so the page shows no line and no history for it, as the step line
does today. `excluded_remote_only` stays ignored.

#### Alternatives Considered

- **Replace the one shape with the `--steps` shape.** Rejected: on koto 0.51.0
  and older every read exits 2 and the whole step line reads "can't be read",
  which breaks the current-step line for those people.
- **Probe koto's version or the flag once and choose.** Rejected: `koto
  version --json` is a third shape, so the guards would widen by two; a cached
  answer goes stale when koto changes while bunki runs, since `kotorun` looks
  koto up on every run; and the floor isn't a version (0.52.0 already accepts
  `--steps`). Re-probing often enough to stay fresh is the per-read try again.
- **Run both shapes on every poll.** Rejected: it doubles every read on every
  koto and holds a read slot twice as long, and the two answers come from two
  moments, so a run can move between them and show a current step that isn't
  the end of its history.
- **Let the person's backend through for this read.** Rejected: the bucket
  listing takes 34 to 50 seconds, and `--execution-dir` drops bucket-only rows
  under either backend, so it would cost the limit and gain no row.

### Decision 2: How the history reaches the page and where it shows

`bunki.steps/v1` carries `{id, state, last_activity}` per run with
`additionalProperties: false`, and the page draws one item per run under the
conversation header. The page keeps one step state per selection and
replaces it whole on every answer, on a switch to another session, on a 404,
on a failed read and when it loses its connection. Rows koto marks
`unreadable` (`malformed_event`, `sequence_gap`, no header) already make the
whole read unreadable, so the per-run cases left are a row with no `steps`
and one with `complete: false` for `truncated_tail`.

Key assumptions:

- Decision 1 gives rows without `steps` when koto refuses the flag and rows
  with `steps` otherwise. If that's wrong the rule still holds: any run
  without a complete history shows the history sentence.
- Ten runs of 500 entries come to about 350 KB, under `kotorun`'s 1 MiB cap.

#### Chosen: one `history` on each run, a "Step history" under each run's line, and one sentence for any history that isn't complete

The document gains one optional field on each run, additive under v1:

```json
{"id": "work-on-125", "state": "analysis", "last_activity": "2026-12-16T22:52:03.101Z",
 "history": [
   {"state": "entry",             "entered_at": "2026-12-16T22:46:48.956Z"},
   {"state": "context_injection", "entered_at": "2026-12-16T22:46:58.968Z"},
   {"state": "analysis",          "entered_at": "2026-12-16T22:51:18.253Z"}
 ]}
```

`history` is koto's entries one for one, in koto's order with every repeat
kept; the last is the run's current state and when it entered it. A run
still on its first state has one entry. The step-line design reserved two
names for this, `began` and `passed`, and said the later part would replace
the line's `last activity` time with `began`. This design does neither. The
line keeps `last activity` as main shows it, so the current-step line stays
exactly as it is on every koto, and nothing reads the current state's entry
apart from the rest, so splitting it off would only make the page join the
two again and add a both-or-neither rule the schema can't state. The core
writes `history` only when the row's
`steps` is present, `complete` is true, `entries` holds from 1 to
`maxHistory` (1,000) entries, every entry's `state` passes the name check ids
and states already pass, every `entered_at` is at most 40 bytes and parses as
RFC 3339, and the last entry's `state` equals the row's `state`. Otherwise it
leaves `history` out, and that absence means the run's history can't be read: a
koto that refuses `--steps`, `truncated_tail`, a history longer than the cap,
or an answer that doesn't hold together. A history that fails these checks
costs only that run's history; its current-step line and the other runs
show as they would. A row koto itself marks `unreadable` still fails the
whole read, as on main (the rows `Runs` keeps: root rows that aren't
anchors). koto's `reason` isn't carried. The cap is far above
a real run (tens of entries; koto tests 500) and keeps a hostile log from
putting tens of thousands of items on the page; past it the run shows the
sentence rather than a cut list with a count, which the no-count rule
forbids.

On the page, each run's item keeps its line's text, unchanged, in its own
element, followed by a `<details>` whose summary reads "Step history". It
starts open. Its body is an `<ol>`, oldest first as koto prints them, one item
per entry, `<state> entered <time>`, so the list reads as koto's entries do.
A run without `history` shows the sentence "The step history can't be read."
in the body and no list. The list has a capped height and scrolls, and it's
focusable (`tabIndex={0}`, named "Step history of <id>") so a keyboard can
scroll it; nothing is cut and no count, fraction, "more" link or meter
appears. The person can fold a run's history, and the fold holds across polls
while the run stays on the page, because the item is keyed by run id; a
switch to another session or a read that removes the runs reopens it.

The history lives inside its run in the one step state the page already
keeps, so every existing rule removes it with its run: a switch to another
session, a failed read, a 404 and a lost connection each leave no list on
the page.

#### Alternatives Considered

- **`began` and `passed`, the names the step-line design reserved.** The
  current state's entry as `began` beside the rest as `passed`. Rejected:
  nothing reads `began` alone once the line keeps `last activity`, the page
  would join the two back into one list, and two fields that must come
  together need a rule the schema can't state and a pointer type to tell an
  empty `passed` from a missing one.
- **Closed by default.** The list one click away under a folded "Step
  history". Rejected: the feature is that the page shows each step a run
  passed, and a closed disclosure hides exactly that until the person finds
  it. The capped height already keeps a long history from pushing the
  conversation far down.
- **A partial list for `truncated_tail`.** The entries koto read, with a
  sentence that later steps may be missing. Rejected: it adds a second
  sentence and a second page rule for a state that usually lasts one poll
  (koto reading while a line is written), and it shows a history the page
  can't vouch for.
- **koto's `steps` object carried as is.** `steps: {complete, reason,
  entries}` per run, the page deciding the rest. Rejected: it moves the
  checks into the page, against the step-line design's rule that the core
  decides everything the page shows, and it carries a `reason` nothing shows.
- **A separate history block after the step line, or in the context
  panel.** Rejected: it separates a history from its run, repeats ids when
  several runs show, and puts a block between the step line and the first
  conversation item or a column away from the header.

## Decision Outcome

bunki-core tries koto's listing with `--steps` first and falls back to the
plain listing only when koto refuses the flag with exit 2 or the answer is
over the 1 MiB cap, all inside the one
read the step line already makes, on the local backend. When the history
comes back whole and consistent, each run in `bunki.steps/v1` carries
`history`; when it doesn't, the run leaves it out. The page shows each
run's line exactly as main does and, under it, an open "Step history" listing
every state the run entered with koto's time, or the sentence "The step
history can't be read."

The two decisions meet at one contract: a run without `history` is a run whose history can't be read, whatever the reason. The read decides
it, the document carries it as absence, and the page turns it into one
sentence. That keeps the current-step line independent of the history: an
old koto or an oversized answer costs every run's history and keeps the
lines, and a log koto is still writing or a history bunki's checks refuse
costs that run's history and nothing else. A row koto itself marks
`unreadable` fails the whole read, exactly as on main. The guards widen by
exactly one shape, and the
cost on a koto that has `--steps` is the same single run as today.

## Solution Architecture

### Overview

The change extends the step line's read, document and page in place. One
more argument list in `kotorun`, the same `steps` package reading one more
field, one optional field in the document, and a nested list in the
existing component. No new route, poll, program, environment variable or
page state.

### Components

- **`core/internal/kotorun`.** A second method, `ListSteps(ctx, dir)`, builds
  `session list --steps --execution-dir <dir>` from constants and the same
  validated `Dir`, run with `dir` as its working folder, niwa's environment
  plus `KOTO_SESSION_BACKEND=local`, the same `Timeout`, output cap and
  process group. `List` is unchanged.
- **`core/internal/steps`.** The `Lister` interface gains `ListSteps`
  beside `List`. The package function `steps.List` calls `ListSteps` first.
  On exit 0 it reads the answer with `Runs(answer, true)`. On exit 2 or
  `kotorun.ErrAnswerTooLarge` it calls the plain `Lister.List` under the
  same context and reads that answer with `Runs(answer, false)`. Anything
  else answers `unreadable`. `Runs` keeps every rule it has; with its
  history argument true it also reads each kept row's `steps` and fills
  `History` only when the checks above hold. A history that fails
  them never fails the read.
- **`core/internal/api/steps.go`.** No change. `sharedSteps` already wraps
  `steps.List` in one `context.WithTimeout(ctx, kotorun.Timeout)`, and
  `kotorun` derives each run's limit from that context, so the fallback run
  gets only what is left of the 3 seconds; no second wrapper is added. The
  per-folder single flight and `StepSlots` are unchanged, so a fallback holds
  the slot it already has and takes no second one.
- **`core/internal/pagedata`.** `StepRun` gains `History []StepEntry
  json:"history,omitempty"`; `StepEntry{State, EnteredAt}`, tagged `state`
  and `entered_at`. `schema/bunki.steps.v1.json` is regenerated by
  `core/tools/schemagen`, with `"StepEntry.entered_at"` added to its
  date-time override map beside `"StepRun.last_activity"` and
  `additionalProperties: false` on the item. An override replaces a field's
  whole schema, so `minItems: 1` and `maxItems: 1000` on `history` need a
  small extension: a second map of extra keywords, keyed the same way and
  merged into the generated schema after generation. The test validator
  `validateSchema` learns `minItems` and `maxItems`, so the fixtures check
  the bounds.
- **The guards.** Each guard that names koto's shape admits the second one,
  `session list --steps --execution-dir <folder>`, and nothing else:
  - `core/tools/readonlycheck`'s koto runner gains
    `{"session", "list", "--steps", "--execution-dir"}` beside today's
    shape, both exact, with self-test plants for the flag after the folder,
    a `--steps=` value and any other added flag.
  - `kotoShapes` in `core/cmd/bunki-core/e2e_test.go`, the strace
    allow-list, gains the second shape. Its self-test,
    `TestStraceAllowList` in `send_test.go`, keeps refusing `--steps` after
    the folder and adds `session list --steps --execution-dir /w/inst-1` to
    its allowed cases. Its clean trace gains a `--steps` execve line, and
    the shape count on the clean, split and network traces goes from nine
    to ten.
    `TestEndToEnd` requires the run to use every shape in the list, which
    the fake koto's default refusal below gives it.
  - `core/tools/fixture/script.go`, the scripted session the end-to-end test
    and the sentinel share: `checkKotoCalls` admits each call as either
    shape, and requires every plain call to follow, immediately in the
    log, a steps call from the same folder; `readSteps` expects the
    document the fake koto's answers give. The end-to-end test's own call
    check (`e2e_test.go`) applies the same rule, and its count of koto
    calls goes from two to four.
  `.golangci.yml`'s rules need no change: no new package starts a program or
  writes.
- **The fake koto.** `core/tools/fakeniwa`, built as `koto`, picks its answer
  files by argument words today, and both shapes would resolve to the same
  `session.list.` files. Only when it runs as koto (its log is
  `koto-calls.log`; the fake niwa's free-text prompts are never read this
  way) and its arguments hold `--steps` does it look first
  for `steps.stdout.txt` in its directory. With that file it answers the
  steps shape from `steps.`-prefixed files only (`steps.stdout.txt`,
  `steps.exit.txt`, `steps.sleep.txt`, `steps.ignore-term.txt`), with the
  same meanings the plain files have. Without it, it refuses at once, as
  koto 0.51.0 does: exit 2, a usage text on stderr, nothing on stdout, after
  logging the call and before any wait, `cloud.sleep.txt` included, and
  before reading any sleep, exit or ignore-term file.
  So the scripted session, which has no `steps.` files, drives the refusal
  and the plain listing in every steps read, and the end-to-end and sentinel
  runs see both shapes.
- **The route tests.** `stepsEnv.koto` in `stepsfixtures_test.go` writes
  each answer twice, as the plain files and as their `steps.` copies, and
  its cleanup removes both, so the fixture's default refusal comes back
  after each case. A read whose steps answer succeeds or fails other than
  by exit 2 or the cap is then one koto call with `--steps`: for those
  cases the call counts, the timing bounds, `noOverlapPerFolder` and the
  SIGTERM case's process check keep their meaning, and only the expected
  arguments change. These cases change more, and each says what it asserts
  after:
  - "unreadable for exit 2" and "unreadable for 2 MiB" in
    `TestStepsFixtures`'s table: the steps answer refuses or overflows, so
    the read falls back and the plain answer fails the same way. Each
    asserts two calls, the steps shape then the plain one, from the
    instance, and the read unreadable. The table's "exit 3" case stays one
    call and keeps the plain meaning, koto failing makes the read
    unreadable.
  - The two "koto 0.51.0 under the cloud backend" cases are written without
    `steps.` copies, so they model a koto that refuses `--steps`: two calls,
    steps then plain, with the `KOTO_SESSION_` environment checked on both.
  - `TestStepsRoute` in `steps_test.go` reads the fixture's default answer,
    which has no `steps.` files: two calls, steps then plain.
  The refusal path also gets tests of its own: a refusal followed by a
  plain listing that sleeps past the deadline, and a steps answer over the
  cap whose plain listing fits. In `core/internal/api/steps_test.go`,
  `heldKoto`'s and `panickingKoto`'s `ListSteps` take over what their
  `List` does today (the hold, the count, the overlap tracking and the
  panic), so `callsFor` and the panicking-lister test still count one run
  per read. In `core/internal/steps/steps_test.go`, `fakeLister` gains
  `ListSteps`, and its `Runs` calls take the new argument.
- **`ui/src/StepLine.tsx` and `ui/src/types.ts`.** `StepRun` gains an
  optional `history`. Each run's `li` holds its line in a `span` (text
  unchanged) and a `<details open>` with the summary "Step history" and either
  the `<ol>` or the sentence `UNREADABLE_HISTORY`, "The step history can't be
  read." The `<details>` is left uncontrolled on purpose: React leaves `open`
  alone while the prop stays the same, which is what keeps a fold across
  polls, and a comment says so. The capped height (a spacing token, or an entry in
  `ui/css-exceptions.json` if no token fits) and the scrolling live in the
  step line's styles, so `npm run lint`'s CSS check holds them. The scroll
  box sits inside the main region, so `ui/test/scrollend.test.tsx` gains a
  conversation with a long history.
- **`CLAUDE.md`.** The State section names both koto shapes, the retry on
  exit 2, the `history` field and the history sentence; Build and test's
  strace paragraph, which names koto's one allowed shape, names both.
  `README.md` and the package comment in `core/cmd/bunki-core/main.go`,
  which say koto runs in one shape, say two. The step-line design's "Later:
  passed steps" section gets one line pointing here, so its reserved
  `began` and `passed` aren't taken as the plan. The other designs under
  `docs/designs/current/` that say koto runs in one shape record what was
  built then and aren't edited.

### Key Interfaces

**The koto reads.** Two shapes, both run from the instance folder with
`KOTO_SESSION_BACKEND=local` and no other `KOTO_SESSION_` variable:

```
koto session list --steps --execution-dir <folder>   (first)
koto session list --execution-dir <folder>           (only after exit 2 or an oversized answer)
```

**`bunki.steps/v1`, per run.** `id`, `state`, `last_activity` as today;
`history` (1 to 1,000 `{state, entered_at}`, both strings, `entered_at`
date-time), present only when the history checks out. `status`,
`runs` and every other rule of the document are unchanged.

**The page.** Per run: `<id> <state> last activity <time>` as on main; then
"Step history", open, with `<state> entered <time>` per entry, oldest first,
the last item the current state; or "The step history can't be
read." Times are koto's strings, shown as text in `<time>` elements, as the
line shows `last_activity`.

### Data Flow

The page asks for the selected task's steps every 5 seconds, as it does now.
bunki-core takes the folder's single flight and a read slot, runs the steps
shape, and on exit 2 or an oversized answer the plain shape, both inside one
3-second deadline. It
keeps the running root rows by the existing rules, attaches each row's
history when it checks out, and answers `bunki.steps/v1`. The page replaces
its step state with the answer; the history is part of each run, so it
appears, changes and goes with the run.

## Implementation Approach

One pull request, in this order, each phase its own commit, and each commit
passes CI on its own. The order follows the dependencies: the read can't run
a shape the guards refuse, and the page can't show a field the document
doesn't carry yet. The checks that require both shapes to run land in the
same phase as the read that runs them.

### Phase 1: The second shape and its guards

`kotorun.ListSteps` with its test and its package comment, the second exact
shape in `readonlycheck` with its plants, and the fake koto's `steps.` answer
files and default refusal. Nothing calls `ListSteps` yet, so no other check changes, and the
fake's new rules are idle until Phase 2.

Deliverables:
- `core/internal/kotorun/kotorun.go` and its test
- `core/tools/readonlycheck/check.go` and its self-test
- `core/tools/fakeniwa/main.go`

### Phase 2: The read, the document and the checks that need both shapes

`steps.List`'s try-then-fall-back, `Runs` reading the history with its
checks, `StepRun`'s `history`, the regenerated schema, the guards that
require the second shape to run (the strace allow-list and its self-test,
the end-to-end koto call check, the scripted session's `checkKotoCalls` and
`readSteps`), the route tests' `steps.` copies, and the comments that say
koto runs in one shape (`readonlycheck`'s `runners` and `main.go`, the
`steps` package and `Lister`, `core/cmd/bunki-core/main.go`, `README.md`,
and the core half of `CLAUDE.md`: the State section's koto read and guard
paragraphs, Build and test's strace paragraph and its fake koto paragraph),
so each commit's record matches its code. Fixture and route tests: a whole history, a first-state run,
no `steps`, `truncated_tail`, empty entries, a history over the entry
cap, a last entry that isn't the row's state, a bad or overlong time, a bad
name, a koto that refuses `--steps`, a steps answer over the output cap
whose plain listing fits, and a koto that fails after the refusal.

Deliverables:
- `core/internal/steps/steps.go` and its tests
- `core/internal/pagedata`, `core/tools/schemagen`,
  `schema/bunki.steps.v1.json`
- `core/internal/api/steps_test.go`, `core/cmd/bunki-core/steps_test.go`,
  `stepsfixtures_test.go`
- `core/cmd/bunki-core/e2e_test.go` (`kotoShapes`, the end-to-end koto call
  check) and `send_test.go` (`TestStraceAllowList`)
- `core/tools/fixture/script.go` (`checkKotoCalls`, `readSteps`)
- `core/tools/readonlycheck/main.go` and `check.go` comments,
  `core/cmd/bunki-core/main.go`, `README.md`, `CLAUDE.md`

### Phase 3: The page and the record

The nested history in `StepLine`, its styles, and page tests: the list's
items and times in koto's order with repeats; the sentence and no list for a
run without history; an answer that loses a run's history swaps its list for
the sentence; a switch, a failed read and a lost connection leave no list;
no count; the existing line text unchanged, its assertion moving from the
whole `.step-line` to the line's `span` and item counts scoped to the outer
list; a fold that holds across a poll and a switch to another session
that reopens it; the new words in the words test; and a long history in
`scrollend.test.tsx`. `CLAUDE.md`'s State section then describes the
page, and the step-line design gets its pointer.

Deliverables:
- `ui/src/StepLine.tsx`, `ui/src/types.ts`, the step line's styles
- `ui/test/steps.test.tsx`, `ui/test/words.test.tsx`,
  `ui/test/scrollend.test.tsx`
- `CLAUDE.md`, `docs/designs/current/DESIGN-bunki-workflow-step-line.md`

## Security Considerations

**External input.** The history is koto's output, read from the task's own
session store, which the task's agent can write to. So the history is
display data the agent can forge: it can write plausible entries, times or
`complete: true`, and bunki's only cross-check is that the last entry names
the row's state. The page presents it as what koto recorded, not as an audit
record, and nothing in bunki acts on it. Every state name goes through the
check ids and states already pass (valid UTF-8, at most 200 characters, no
control or bidirectional-format character), every time is at most 40 bytes
and must parse as RFC 3339, a run holds at most 1,000 entries, and a history
that fails any check is dropped for that run. The page renders names and
times as text children, which React escapes, so the worst a hostile log can
do is put up to 1,000 short items in one run's scrolled list.

**Bounds.** The 1 MiB output cap and the 3-second deadline still bound what
koto can send and how long it can take. The fallback run is bounded by the
same deadline, the same per-folder single flight and the read slot already
held, so a koto that always refuses costs at most two runs inside the one
3-second read. koto's stderr isn't parsed: only the exit status and the cap
decide. A steps answer over the cap falls back to the plain listing, and a
plain listing over the cap reads as "can't be read", as on main.

**Permissions and processes.** No new program, environment variable, file
or connection. koto's second argument list is built from constants and the
same validated folder, a clean absolute path that starts with `/` and so
can't be read as a flag, and `readonlycheck` holds it exactly, so a change
that adds a flag or moves the folder fails CI. The local backend stays
forced, so the read never reaches the bucket.

**Supply chain.** None: no new dependency, and koto is the one already found
on the search path's absolute directories.

**Data exposure.** The page shows state names and times from the selected
task's own workflows, which the person can already read with koto from that
folder. Nothing leaves the host.

No residual risk needs escalation.

## Consequences

### Positive

- A person sees every step a task's workflow passed, with koto's own time,
  without leaving the page, and for the first time when the run entered its
  current step.
- The current-step line is unchanged on every koto, including ones that
  refuse `--steps`.
- On a koto with `--steps` the read costs one run, as today.
- The guards widen by one exact, named shape.

### Negative

- On a koto that refuses `--steps`, every read runs koto twice, and every
  run shows "The step history can't be read."
- A read that lands while koto is writing a line shows the history sentence
  for one poll.
- A long history takes vertical room under its run, even with the capped
  height.
- A koto that accepts `--steps` but takes longer than 3 seconds to read
  every history in a busy folder makes the whole step line unreadable,
  where main would have shown it; there's no fallback on a timeout.
- A session whose log is only in the cloud bucket shows no history, as it
  shows no line today.

### Mitigations

- The refused run takes a few milliseconds and both runs share one deadline;
  upgrading koto removes the second run on the next read.
- The next poll, 5 seconds later, replaces the sentence.
- The list scrolls inside its capped height, and the person can fold it; the
  fold holds across polls.
- The one measured read took 33 milliseconds; a fallback on a timeout would
  need a second 3-second read and is left out until a slow folder is seen.
- bunki's tasks run on this host, whose store holds their logs; a session
  moved to another host is out of the step line's reach by design.
