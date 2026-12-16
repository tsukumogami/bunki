---
schema: design/v1
status: Current
problem: |
  bunki-core starts no program but niwa, and the page has no way to say which
  koto workflow step a task is on. Showing that step means running a second
  program, koto, once per poll for the selected task, admitting exactly one
  koto argument shape through every read-only guard, passing koto the
  environment its session backend needs while keeping it from niwa, and
  carrying a never-stale step document to a page whose other reads must not
  slow down or fail because of it.
decision: |
  A new package, core/internal/kotorun, is the only place koto starts, in
  one exact shape, `koto session list --execution-dir <folder>`, run from
  that folder with niwa's environment plus KOTO_SESSION_BACKEND=local
  (amended for koto 0.51.0; see Context). Every guard
  learns a table of runners, each with its own program and shapes, and the
  cmd.Path gap closes for both. The step travels on its own route and
  document, GET /api/tasks/{id}/steps and bunki.steps/v1, with the core
  doing all filtering and turning every failure into `unreadable`. The page
  fetches it for the selected task only, apart from its other reads, and
  shows it directly under the conversation header. `--steps` waits for a
  koto release that carries it.
rationale: |
  Separate runner packages map onto guards that already work per package,
  where a two-program niwarun would let a shape run as the wrong program
  unseen. A separate route keeps a slow or missing koto away from the task
  list and conversation, which the page treats as its connection. Waiting
  for --steps avoids building against an unreleased output, doubling every
  read on koto 0.48, and reading an ambiguous exit 2 as "no history".
upstream: docs/prds/PRD-bunki-workflow-step-line.md
decision_provenance: inline-resolved
---

# DESIGN: bunki workflow step line

## Status

Current

## Context and Problem Statement

A developer reading a task in bunki can see its conversation and its mark,
but not where the koto workflow behind it stands. koto knows: `koto session
list --execution-dir <folder>`, run in a task's instance folder, lists every
koto session started there, with each row's `id`, `state`, `status`, `kind`,
`parent_workflow` and `finished_at`. The PRD asks bunki to show, under the
selected task's conversation header, each running root workflow's `id`, raw
state name and `last activity` time, to say "The workflow step can't be
read." whenever it can't, and never to show a step that isn't from the
latest read.

The technical problem has four parts.

**A second program.** bunki-core today starts exactly one program, niwa,
through one package, `core/internal/niwarun`, and four guards hold it there:
the lint rules in `.golangci.yml` (only `niwarun` may import `os/exec` or
start a process), `core/tools/readonlycheck` (the program literal must be
`"niwa"` and the arguments must match one of six fixed shapes), the
sentinel (no file under the fixture's home changes while the built binary
serves the page), and the end-to-end test, which on Linux runs the binary
under `strace` and fails on any started program but bunki-core and niwa,
or any niwa argument list outside the six shapes. The PRD requires koto to
be admitted the same way, with one shape only: `koto session list
--execution-dir <folder>`, run with `<folder>` as its working folder, where
`<folder>` is the task's instance path from niwa's current listing. The
guards know only one program today, and readonlycheck has a gap: it checks
the literal passed to `exec.CommandContext` but not `cmd.Path`, which is
what actually runs.

**The person's koto, not a sanitised one.** niwa gets a cut-down environment
(`PATH` set to bunki-core's search path, plus `HOME`, `LANG`,
`CLAUDE_CONFIG_DIR`, `LC_*` and `XDG_*`). koto's session backend is
configured by `KOTO_SESSION_*` variables; under the cloud backend, a listing
run outside the task's folder left out a session it could see only remotely
(`excluded_remote_only` 1), while run from the folder it left out none. So
the design first gave koto niwa's environment plus `KOTO_SESSION_*`, run from
the instance folder, and niwa must never get those variables; the amendment
below replaces the first half.

Amended 2026-12-15 for koto 0.51.0: under the cloud backend koto lists the
whole bucket before a listing it hasn't made lately, measured at 34 to 50
seconds, far past the 3-second bound, so every read was cut off and the
page said the step couldn't be read. koto's cloud listing is the local
store's rows plus placeholders for rows only the bucket holds, and
`--execution-dir` leaves those placeholders out (`excluded_remote_only`
counts them), so a folder's rows come from this host's store whichever
backend runs. bunki-core now runs koto on the local backend:
niwa's environment plus `KOTO_SESSION_BACKEND=local`, and no other
`KOTO_SESSION_` variable. A workflow started under the cloud backend on
this host still shows its step, and the read answers in well under a
second. koto is found the way niwa
is: the first regular executable named `koto` in the absolute directories of
the search path, never in the working folder, which for koto is a folder
the task's agent can write to.

**A read that can't hurt the rest of the page.** The page polls every 5
seconds and gives every read 4 seconds. The task list and the conversation
are the reads that matter most; if the koto read rode on either, a slow or
missing koto would turn the list into "Lost connection to bunki." or the
conversation into "bunki isn't responding." The PRD forbids both, bounds a
koto run at 3 seconds (ended with its process group), allows one run in
flight per instance folder however many pages are open, and requires the
step's document to be generated by `core/tools/schemagen` and checked in CI
like the other two.

**Two parts, one now.** koto 0.48 has no step history; it refuses
`--steps` with exit status 2 and a usage message. koto's issue
tsukumogami/koto#943 will add `koto session list --execution-dir <DIR>
--steps`, which adds each run's entered states with their `entered_at`
times. The PRD's later requirements show passed steps from that read and
leave to this design whether bunki sends `--steps` now and falls back on
exit 2, or adds it once koto ships it.

Measured on 2026-12-13 with koto 0.48.0: the listing answered in 0.3 to 0.5
seconds per instance under the cloud backend, `excluded_remote_only` was
always 0 when run from the instance folder, the listing added nothing to
koto's run journal, and `finished_at` is the time of a run's last event of
any kind, not of its last state change. Only raw state names are available.

## Decision Drivers

- **Read-only, provably.** bunki-core writes only under its data directory
  and starts only niwa and, now, koto in exactly one shape. Each guard
  must hold koto as tightly as niwa, with planted violations that fail it
  (PRD R13). A design that relies on a code reviewer noticing a new shape
  doesn't meet this.
- **No harm to the page's main reads.** A slow, missing or failing koto
  never delays or fails the task list or the conversation, and never makes
  the page show it lost its connection (R10).
- **Never stale.** A step is shown only from the latest read for the
  selected task; failures show the sentence; switching tasks clears at
  once (R7, R8).
- **Cost bounded by selection, not by the list.** One koto run per poll
  for the selected task, at most one in flight per folder, 3 seconds at
  most, process group ended (R17).
- **The person's koto setup works.** Environment and working folder chosen
  so the cloud backend sees what the developer sees from that folder
  (R1, R14), and koto found like niwa (R15).
- **Released dependencies only.** The brief puts depending on unreleased
  koto or niwa versions out of scope; the desktop app's koto minimum stays
  0.48.0 (R19).
- **Testable with fakes.** Every behaviour must be checkable with a fake
  koto in the existing fixture, as niwa's are with the fake niwa.
- **Small surface for the later part.** When koto ships `--steps`, adding
  passed steps should be a contained change: one more shape, one more
  field, no new route.

## Considered Options

### Decision 1: How bunki-core runs koto and how the guards admit it

Resolved inline.

bunki-core has to start koto, in one argument shape, from one place, and
every guard has to know that place and that shape. Today the guards work per
package: the lint rules let only `core/internal/niwarun` import `os/exec`
and start a process, and readonlycheck's rules about the program literal and
the argument shapes apply to that one runner package. The PRD requires the
same tightness for koto (R13), the environment rule (R14: niwa's
environment plus `KOTO_SESSION_*`, and niwa never gets those; the koto
0.51.0 amendment in Context narrows that to `KOTO_SESSION_BACKEND=local`), and the
lookup rule (R15: the first regular executable named `koto` in the
absolute directories of the search path, never the working folder).

Key assumptions:

- koto's listing writes nothing. koto documents it as a read, and a measured
  run added nothing to koto's run journal. bunki's guards can't prove what
  the real koto does, only what bunki-core does.
- One argument shape is enough for this release (Decision 3).
- The instance path niwa reports is the folder the task's agent started its
  koto sessions in, since niwa starts the agent there.

#### Chosen: A second runner package, `core/internal/kotorun`

A new package, `core/internal/kotorun`, is the only place koto starts. It
mirrors `niwarun`'s `run`: a `Runner{SearchPath []string}`, a `find` that
returns the first regular executable named `koto` in the absolute
directories of the search path (through `fsread.Stat`, as niwa's does), a
new process group ended with SIGKILL on timeout, a capped stdout buffer and
discarded stderr. It exposes one function:

```go
func (r Runner) List(ctx context.Context, dir Dir) (Result, error)
```

which runs `koto session list --execution-dir <dir>` with `cmd.Dir` set to
the same `<dir>`. `Dir` is a validated value in the existing pattern
(unexported field, constructor, `Arg()` method): `NewDir(p)` accepts only a
clean absolute path (starts with `/`, isn't `/`, equals
`filepath.Clean(p)`, no control characters), which is the PRD's definition.
The invocation literal is
`invocation{args: []string{subSession, subList, flagExecutionDir, dir.Arg()}, dir: dir.Arg()}`,
so the argument and the working folder come from one value and can't
disagree.

`kotorun.Env(environ, searchPath)` returns `niwarun.Env(environ,
searchPath)` plus `KOTO_SESSION_BACKEND=local` (before the koto 0.51.0
amendment in Context, every variable whose name started with
`KOTO_SESSION_`); readonlycheck reports any other `KOTO_SESSION_` literal.
`niwarun.Env` doesn't change and keeps its test, so niwa still never gets a
`KOTO_SESSION_` variable.

The guards learn a table of runners instead of one runner:

- **readonlycheck** replaces `runnerPkg` and the flat `allowedShapes` with
  `runners = []runner{{pkg: niwarun, program: "niwa", shapes: niwaShapes},
  {pkg: kotorun, program: "koto", shapes: kotoShapes, exact: true}}`. The
  program literal in an exec call must be the program of the package it's
  in; args are checked against that package's shapes only; `kotoShapes` is
  `{{"session", "list", "--execution-dir"}}`, and `exact` means the shape
  must be followed by exactly one `x.Arg()` and nothing else. In `kotorun`,
  an invocation's `dir:` field must be the same `x.Arg()` call as the one
  ending its `args:`. The `cmd.Path` gap closes in both packages: `cmd.Path`
  may be assigned only from the package's `find`, and `find` must build its
  path from a literal equal to the package's program. The `exec-import` and
  `syscall-import` rules allow `kotorun`. The `cmd.Path` rule follows a
  local variable: the value assigned to `cmd.Path` must be a variable whose
  only assignment in that function is the result of the package's `find()`,
  as `path, err := r.find()` is in niwarun today. New planted violations: koto
  started from `niwarun`, niwa started from `kotorun`, `koto session
  delete` and `koto next` built from constants, an extra argument after the
  folder, `--execution-dir` given a plain string, a `dir:` from a different
  value, and `cmd.Path` set from a variable; controls for the real call.
- **`.golangci.yml`**: the `exec` depguard rule and the `syscall` rule allow
  `core/internal/kotorun/**`; the forbidigo message becomes
  `runner-only: only core/internal/niwarun starts niwa and only
  core/internal/kotorun starts koto`, excluded in those two packages; the
  header comment says bunki-core starts niwa and koto. The lint fixture
  keeps its plant outside both runners.
- **End-to-end test**: the fixture gains a fake koto, built from a new
  `core/tools/fakekoto`, in a directory on the search path, logging to its
  own `koto-calls.log`. A new "koto calls" subtest checks every call's
  argument list is exactly `session list --execution-dir <instance>` with
  the working folder equal to that instance, and that its environment is
  exactly niwa's plus `KOTO_SESSION_BACKEND=local`, with bunki-core itself
  run under `KOTO_SESSION_BACKEND=cloud`: `KOTO_SESSION_E2E_CANARY` and
  `BUNKI_E2E_CANARY` must reach neither program. Under strace,
  `traceProblems` gains `kotoShapes` (one shape: `session list
  --execution-dir <any>`), adds koto to the programs that must start, and
  reports a koto argument list under niwa's path or the reverse.
  `TestStraceAllowList` gets accepted and refused koto argument lists, a
  clean trace with six niwa shapes and one koto shape, and plants for
  `koto next` and for koto's shape run under niwa's name.
- **Sentinel**: the fixture's fake koto answers with one kept row, and the
  scripted session reads the selected task's steps, so the sentinel covers
  the koto path with no file changed.

#### Alternatives Considered

- **Generalise `niwarun` to two programs** with a `program` field on its
  invocation. Rejected: readonlycheck checks shapes per package, and a
  `program` field set at run time can't be tied to a shape statically, so
  a koto shape could be built and run as niwa or the reverse without any
  guard noticing.
- **Read koto's session files directly** through `fsread`. Rejected: it
  bypasses the cloud backend, which is where the developer's sessions may
  live, and ties bunki to koto's private store layout.
- **Ask niwa for the step.** Rejected: niwa has no such command, and adding
  one is out of this feature's scope.

### Decision 2: How the step reaches the page, and where it shows

Resolved inline.

The step must not delay or fail the task list or the conversation (R10),
must never be stale (R8), must be read only for the selected task at most
once per poll plus once per selection, with one run in flight per folder
(R17), must travel in a generated, CI-checked document (R18), and must sit
under the selected task's conversation header, above its items (R5).

Key assumptions:

- The page keeps its 5-second poll and 4-second read limit (the
  start-and-talk design kept both).
- One koto run per poll costs little: 0.3 to 0.5 seconds measured.
- niwa gives each dispatched task its own instance folder, so a folder's
  workflows are that task's.

#### Chosen: A separate route and document, fetched on its own

bunki-core serves `GET /api/tasks/{id}/steps`, credential-checked like every
other `/api/` read, answering a new document `bunki.steps/v1`:

```json
{
  "schema": "bunki.steps/v1",
  "task_id": "…",
  "status": "running",
  "runs": [
    {"id": "scope-x", "state": "hop_prd", "last_activity": "2026-12-13T14:27:37.960Z"}
  ]
}
```

`status` is `none` (no running workflow, or no folder to read: show
nothing), `running` (show `runs`), or `unreadable` (show the sentence).
`runs` is present and non-empty only with `running`, already filtered and
ordered by the core, so the page never sees a row it must not show. The
core does the whole PRD rule set: R6's no-folder cases, R7's failures, R2's
filter, R4's order.

The page fetches it for the selected task beside, not inside, the list and
conversation reads, with its own in-flight guard, so a slow step read never
holds up the next poll of the other two. It renders a `StepLine` component
inside `Conversation`, between the `<header>` (the task's name and its mark,
or the reason it can't take messages) and the first conversation item.

#### Alternatives Considered

- **A field on the task list.** Rejected: one koto run per listed task per
  poll, and a slow koto would push `/api/tasks` past the page's 4-second
  limit, which shows "Lost connection to bunki." for the whole page.
- **A field on the conversation document.** Rejected: a koto failure or a
  3-second koto run would fail or delay the conversation inside its
  two-request guard, and the conversation deliberately keeps showing old
  content on failure, the opposite of the step's rule.
- **A line in each list row.** Rejected: one run per listed task per poll,
  and rows are narrow.
- **The right-hand context panel.** It's empty and reserved for the
  selected task's context. Rejected for now: it puts the step a column away
  from the name and mark it qualifies. A later, larger context view may
  move the step there; the document doesn't depend on where it's shown.

### Decision 3: `--steps` now with a fallback, or later

Resolved inline.

koto's tsukumogami/koto#943 will add `--steps` to the listing (restated
under Solution Architecture). koto 0.48 refuses it with exit status 2. The
owner's direction leaves to this design whether bunki sends it now and
falls back, or adds it once koto ships it.

Key assumptions:

- koto#943 ships the read as restated here, or close to it.
- The later change gets its own plan once a koto release carries the flag.

#### Chosen: Add `--steps` later, when a koto release carries it

This release sends only `koto session list --execution-dir <folder>`. An exit
status of 2 is one more unreadable case, as the PRD's R7 says. Four reasons:

- The brief puts depending on unreleased koto versions out of scope. The
  `--steps` output is a specification under review, not a released
  contract; rendering built and tested only against bunki's own fake could
  mismatch the real koto, and nothing would catch it before a person did.
- Sending it now doubles every read on koto 0.48: a refused run, then the
  listing, both inside the 3-second limit.
- Exit 2 is koto's code for any usage error. Reading it as "no history"
  would hide a real misuse behind a quieter display.
- Each guard admits one koto shape instead of two.

The later change is small and named here: a second `kotoShapes` entry
(`session list --steps --execution-dir <dir>`), an optional `began` and
`passed` on each run in `bunki.steps/v1` (an additive field, as the
start-and-talk work added fields under v1), a retry without `--steps` on
exit 2 within one read, and the page's passed-step list.

#### Alternatives Considered

- **Send `--steps` now, fall back on exit 2 each read.** Rejected for the
  reasons above: double runs on today's koto, an ambiguous exit 2, and
  rendering tested only against a fake of an unreleased output.
- **Probe once at start and remember.** Rejected: it needs either a version
  parse (koto 0.48 has no `--version`; `version --json` would be another
  shape) or a test run of `--steps`, and the answer goes stale when koto is
  upgraded while bunki runs.

## Decision Outcome

bunki-core gets a second, separate runner, `core/internal/kotorun`, that
starts koto in exactly one shape, `koto session list --execution-dir
<folder>`, from the task's instance folder, with niwa's environment plus
`KOTO_SESSION_BACKEND=local`. Every guard learns a table of runners, each with its own
program and shapes, so koto is held exactly as tightly as niwa, and the
`cmd.Path` gap closes for both. The step travels on its own route and
document, `GET /api/tasks/{id}/steps` and `bunki.steps/v1`, which the page
fetches for the selected task only, apart from its other reads, and renders
directly under the conversation header. The core does all the filtering and
every failure becomes `unreadable`, so the page draws what it's given: a
line per run, the sentence, or nothing.

The pieces depend on each other in one direction. The runner admits one
shape because Decision 3 waits for koto's `--steps`; the separate route
exists because Decision 1's 3-second koto run must not sit inside the
page's main reads; and the later `--steps` change touches each piece in one
named place: a shape, an optional field, a fallback, a list.

## Solution Architecture

### Overview

When a task is selected, the page asks bunki-core for that task's steps on
selection and on every 5-second poll. bunki-core finds the task in niwa's
current listing, takes its instance folder, validates it, and runs koto's
folder listing there. It keeps the running root workflows, orders them, and
answers `running` with their `id`, `state` and `finished_at`, `none` when
there's nothing to show, or `unreadable` when anything went wrong. The page
shows a line per run under the conversation header, the sentence, or
nothing.

### Components

```
page (ui/src)                          bunki-core (core/)
-------------                          ------------------
App.tsx  -- loadSteps(id, gen) ----->  api: GET /api/tasks/{id}/steps
  |  own in-flight guard                 |  guard.Read (credential)
  |  generation check                    |  listTasks (shared niwa read)
  v                                      |  steps.Read(task) ---------------+
Conversation.tsx                         |                                  |
  <header> name + mark                   |  per-folder single flight        |
  <StepLine state={...}/>  <-- json ---  |  pagedata.Steps (bunki.steps/v1) |
  items ...                              v                                  v
  footer (MessageBox)               core/internal/steps            core/internal/kotorun
                                     filter, order, status          List(ctx, Dir): koto session list
                                                                     --execution-dir <dir>, cwd <dir>
```

- **`core/internal/kotorun`** (new): `Runner`, `Dir`, `NewDir`, `List`,
  `Env`, `ErrNotFound`, `Timeout = 3 * time.Second`, `MaxAnswer = 1 << 20`.
  Its `run` reads `syscall.Environ()` and passes it through `Env`, as
  niwarun's does, and gives koto an empty stdin.
  `List` returns stdout and the exit code, or an error for not found,
  timeout, start failure or an answer over the cap. Package comment: the
  only package that starts koto, and only in this shape.
- **`core/internal/steps`** (new, no process or file access of its own):
  `Read(ctx, runner, instancePath string) pagedata.Steps`. It applies the
  rules in order: empty instance path gives `none`; `kotorun.NewDir` refusing
  the path gives `unreadable`; `fsread.Stat` showing no directory gives
  `none` without running koto; otherwise it runs `List` and parses the
  answer. Any error, nonzero exit, answer that isn't an object with a
  `sessions` array, or kept row missing `id`, `state` or `finished_at`
  gives `unreadable`; so does a row with `status: unreadable`, no
  `parent_workflow` and a `kind` other than `anchor`. Otherwise it keeps
  rows with `status: running`, `parent_workflow` null, `kind` not `anchor`
  and `state` not `open`, orders them by `finished_at` descending then `id`,
  and answers `running`, or `none` if none was kept. Each run's
  `last_activity` is the row's `finished_at`, unchanged. `id` and `state`
  longer than 200 characters, or holding a control or bidirectional-format
  character, make the answer `unreadable`, since koto never writes such
  names. The filter's reliance
  on shirabe naming its store rows' state `open` is written in the code's
  comment and in this design's Consequences.
- **`core/internal/api`**: a `steps` handler for the route. It runs
  `listTasks` (the shared niwa read), answers 404 for an unknown task as the
  conversation route does, and calls `steps.Read` through a per-folder
  single flight: a request for a folder whose read is in flight waits for
  that read's answer instead of starting koto again, so several pages never
  overlap runs for one folder. The shared read runs under the server's life
  context bounded by `kotorun.Timeout`, so one waiter giving up doesn't end
  it for the others, and each waiter's answer carries its own `task_id`. A
  slot limit (`StepSlots = 2`) counts reads that start koto, not waiters;
  a third read that would start koto is answered 503, which the page shows
  as unreadable until the next poll.
- **`core/internal/pagedata`**: `Steps`, `StepRun`, `StepStatuses`
  (`none`, `running`, `unreadable`), and the schema name `bunki.steps/v1`.
- **`core/tools/schemagen`**: a third entry in `Documents`, generating
  `schema/bunki.steps.v1.json`; `-check` covers it in CI.
- **`ui/src`**: `types.ts` gains `Steps`; `api.ts` reads it with the same
  4-second limit; `App.tsx` gains `loadSteps` and step state; a new
  `StepLine.tsx` renders it; `Conversation.tsx` takes a `steps` prop and
  places `StepLine` after `<header>`.
- **`core/tools/fakekoto`** (new) and **`core/tools/fixture`**: a fake koto
  built into its own directory on the fixture's search path, logging argv,
  working folder and environment to `koto-calls.log`, answering
  `version --json` with `{"version":"0.48.0"}`, exiting 2 with a usage
  message on any `--steps`, and answering `session list` from files with
  optional exit, sleep and ignore-term controls, as the fake niwa does.
  `fixture.Layout` gains `KotoDir()` and `KotoLog()`. bunki-core never
  asks koto for its version, so the fake needs no version answer.

### Key Interfaces

**The koto read bunki consumes now.** `koto session list --execution-dir
<folder>` run with `<folder>` as the working folder prints
`{"sessions": [...], "excluded_remote_only": N}`. bunki reads, per row,
`id`, `state`, `status` (`running`, `unreadable`, and others it ignores),
`kind` (`anchor` is ignored), `parent_workflow` (only null is kept) and
`finished_at` (RFC 3339 UTC with milliseconds, the time of the run's last
event of any kind). It ignores `excluded_remote_only`, which was 0 in every
measured run from the instance folder. It never runs `koto session
workflows` or any other koto command.

**The koto read bunki will consume later**, restated from koto#943's
specification. `koto session list --execution-dir <DIR> --steps` is the same
read with one added field on every row that isn't an anchor:

```json
"steps": {
  "complete": true,
  "entries": [
    {"state": "brief_run", "entered_at": "2026-12-13T14:00:01.123Z"},
    {"state": "hop_prd",   "entered_at": "2026-12-13T14:00:40.456Z"}
  ]
}
```

`entries` holds every state the run entered, oldest first, the initial one
included; a state entered twice appears twice; the last entry is the row's
current `state`. `entered_at` is the time of the event that moved the run
into that state, never changed by evidence, context writes or gate checks.
`complete` is false, with a short `reason`, when part of the log couldn't
be read, and `entries` then holds what was read and may be empty. Anchor
rows carry no `steps`. An unreadable row keeps `status: unreadable` and
carries `{"complete": false, "reason": "unreadable", "entries": []}`.
`--steps` is accepted only with `--execution-dir`; misuse exits 2; a store
that can't be read exits 3; every refusal prints nothing on stdout and one
JSON object on stderr. It reads the same store, writes nothing, and should
answer within 1 second for about ten runs of up to 500 events each.

**What bunki does with `--steps` today.** Nothing: it doesn't send it. koto
0.48.x refuses `--steps` with exit status 2 and the usage message
`error: unexpected argument '--steps' found` on stderr (measured on
2026-12-13), so this release has nothing to fall back from. The current step
shows with its last-activity time. When the later change sends `--steps`,
an exit 2 makes it read again without the flag within the same read and
show the current step with its last-activity time; the PRD leaves that
change to its follow-up.

**`bunki.steps/v1`.** `schema` (const), `task_id` (string), `status`
(`none` | `running` | `unreadable`), `runs` (array of `{id, state,
last_activity}`, all strings, omitted unless `running`). Generated by
schemagen with `additionalProperties: false`.

**The page's rendering.** Each run is one line: the `id`, the `state`, and
`last activity ` followed by `last_activity` as text, unconverted, as the
conversation shows its times. `unreadable` renders the sentence "The
workflow step can't be read." `none`, a pending first read, and a task that
showed nothing when the page lost its connection render no element. No
count, fraction, percentage, `progress` or `meter` appears.

**The page's state rules.** `App` keeps `steps` per selection generation.
Selecting a task clears it at once (no element) and starts a read; an answer
for an older generation is dropped. A failed step read (timeout, non-2xx,
schema mismatch) sets the state to `unreadable`. When the list read fails
(the page's lost-connection state), a step line that showed runs or the
sentence shows the sentence, and one that showed nothing stays empty. A 404
(task gone) sets it to nothing. The next successful read replaces whatever
is shown.

### Data Flow

1. The page selects task T (generation g), clears its step state, and
   calls `GET /api/tasks/T/steps`, separately from the list and conversation
   reads. Each poll repeats the call unless one is still in flight.
2. bunki-core checks the credential, reads niwa's listing through the shared
   read, finds T, and takes `session.instance_path`.
3. `steps.Read` decides: no path gives `none`; an unclean path gives
   `unreadable`; a path that isn't a directory gives `none`. Otherwise it
   joins or starts the folder's single-flight read.
4. `kotorun.List` finds koto on the search path, starts it in a new process
   group with `cmd.Dir` and `--execution-dir` both the folder and with
   niwa's environment plus `KOTO_SESSION_BACKEND=local`, and waits up to
   3 seconds. On
   timeout it kills the group.
5. The answer is parsed, filtered and ordered into `bunki.steps/v1`, which
   the handler writes.
6. The page checks the schema and the generation, then renders. Under the
   cloud backend, koto reads both its local and remote stores itself; bunki
   gives it only the folder and the variables.

bunki-core keeps nothing between reads except the in-flight entry for a
folder, removed when the read ends.

**Time budget.** The route first reads niwa's listing, through the shared
read the task list also uses, which normally answers well under a second
but may take up to 10. koto then gets at most 3 seconds. The page gives the
whole request 4 seconds. When niwa is slow enough that the total passes 4
seconds, the page shows the sentence; at that point the task list is about
to show that it lost its connection too, so the sentence agrees with the
rest of the page rather than hiding a healthy koto.

## Implementation Approach

### Phase 1: The runner and its guards

`core/internal/kotorun` with `Dir`, `List`, `Env` and unit tests (clean-path
rules, environment, lookup never in the working folder or a relative
entry, timeout kills the group, output cap). readonlycheck's runner table,
exact koto shape, `dir:` rule and `cmd.Path` rule, with plants and controls;
`.golangci.yml` rules and messages; lint fixture still reporting a plant
outside both runners. Nothing calls `List` yet, so the binary's behaviour
doesn't change.

Deliverables:
- `core/internal/kotorun/`
- `core/tools/readonlycheck/` (check, self-test, doc comment)
- `.golangci.yml`

### Phase 2: The step read and its document

`core/internal/steps`, `pagedata.Steps`, the schema, the route and its
single flight and slot limit; the fake koto and the fixture; fixture tests
for every status and filter case, and a speed test. The end-to-end koto
calls check, strace `kotoShapes`, `TestStraceAllowList`'s koto cases, and
the sentinel's koto read.

Deliverables:
- `core/internal/steps/`, `core/internal/pagedata/`, `core/internal/api/`
- `core/tools/schemagen/`, `schema/bunki.steps.v1.json`
- `core/tools/fakekoto/`, `core/tools/fixture/`, `core/tools/sentinel/`
- `core/cmd/bunki-core/` tests

### Phase 3: The page

`StepLine` under the conversation header, the separate fetch with its own
in-flight guard and generation check, and the state rules for selection,
failure, lost connection and 404, with tests for each PRD acceptance
criterion the page owns.

Deliverables:
- `ui/src/StepLine.tsx`, `ui/src/App.tsx`, `ui/src/Conversation.tsx`,
  `ui/src/api.ts`, `ui/src/types.ts`
- `ui/test/steps.test.tsx`

### Phase 4: The words that say "only niwa"

This phase lands in the same pull request as the first three, so no merged
commit says "only niwa" while koto runs, and the CI `skeleton` job lists the
new schema file in the commit that adds it.

Every statement that bunki-core starts no program but niwa now names koto
and its one shape: `CLAUDE.md`, `README.md`, the `.golangci.yml` header, the
`main.go` and `niwarun` package comments, readonlycheck's doc, the
end-to-end test's comments, and short notes in the current start-and-talk,
read-only-page and unsigned-desktop-package designs saying their program
lists grew by koto in this shape and nothing else. The desktop app's koto
minimum stays 0.48.0. CI's `skeleton` job lists the new schema file.

Deliverables:
- `CLAUDE.md`, `README.md`, `.github/workflows/ci.yml`
- `docs/designs/current/DESIGN-bunki-start-and-talk-to-task.md`,
  `docs/designs/current/DESIGN-bunki-read-only-page.md`,
  `docs/designs/current/DESIGN-bunki-unsigned-desktop-package.md`

### Later: passed steps

Once a koto release carries `--steps`: a second koto shape in each guard,
the retry without `--steps` on exit 2 within one read, `began` and `passed`
on each run in `bunki.steps/v1`, and the page's passed-step list. That
change gets its own plan.

That change is designed in `docs/designs/current/DESIGN-bunki-passed-steps.md`.

## Security Considerations

**Inputs bunki-core acts on.** Two values come from outside bunki-core: the
instance path in niwa's listing and koto's output.

- The instance path becomes both an argument and a working folder. A path
  like `-x` could read as a flag, and `/a/../b` could point somewhere other
  than it says. `kotorun.NewDir` accepts only clean absolute paths: they
  start with `/`, so they can't read as a flag, and they contain no `..`
  and no control characters. readonlycheck requires the argument and
  `cmd.Dir` to come from the same validated `Arg()` call.
- koto's output is capped at 1 MiB and parsed into typed fields. Only the
  `id`, `state` and `finished_at` strings reach the page, which renders
  them as text, never as markup. The schema refuses extra fields. koto's
  stderr is discarded, so backend error text never reaches the page or a
  log.
- A hanging koto is ended after 3 seconds with its whole process group.
  The per-folder single flight and the route's slot limit keep many pages
  from starting many processes.

**Files in the instance folder.** The agent can write there, so the folder
mustn't change what koto does. koto keeps its configuration in its home
directory (`~/.koto`), not the working folder, and the listing uses the
working folder only to name the folder it lists. A symlinked instance path
is accepted as niwa reports it: koto resolves it to name the folder, and
bunki-core reads nothing through it.

**A binary planted in the instance folder.** koto runs with the task's
instance folder as its working folder, and the task's agent can write
there. bunki-core looks koto up only in the absolute directories of its
search path, through `fsread.Stat`, never in the working folder or a
relative entry. A test puts a `koto` only in the instance folder and checks
it never runs.

**Permission scope.** bunki-core can now start two programs, so the new
runner mustn't become a general way to start processes. Only
`core/internal/kotorun` may start koto, through one function, in one exact
shape. The lint rules, readonlycheck's per-runner table, the strace
allow-list and the sentinel all hold it there, each with planted
violations that must fail: koto started from `niwarun`, niwa started from
`kotorun`, other koto verbs, an extra argument, and `cmd.Path` set from
anything but `find`. koto runs with the person's own privileges, as niwa
does. bunki-core opens no network connection, and since the koto 0.51.0
amendment neither does koto's read: it runs on the local backend.

**Credentials in the environment.** `KOTO_SESSION_*` variables may carry
cloud-backend credentials. Since the koto 0.51.0 amendment none of them
reaches either program: koto gets only `KOTO_SESSION_BACKEND=local`, and a
canary checks that neither program gets the others. bunki-core never logs any environment
variable. The test canaries are dummy values, and only the fake koto
records its environment, only in tests.

**What the page sees.** The step document holds workflow ids, raw state
names and times. It's served on 127.0.0.1 behind the same per-start
credential as every other `/api/` read. The same person can already see
all of it by running koto.

**Residual risk.** bunki trusts the first `koto` on its search path, as it
trusts niwa. The desktop app checks its version at start. bunki's guards
run a fake koto, so they can't prove the real koto's listing writes
nothing. koto documents the listing as a read, and a measured run added
nothing to its run journal. If a later koto writes on a listing, that's
reported to koto.

## Consequences

### Positive

- The step line shows where a task's workflow stands without leaving
  bunki, from the same listing the developer would run by hand in that
  folder.
- koto is held by every guard as tightly as niwa, and the `cmd.Path` gap
  that applied to niwa closes too.
- A slow or missing koto can't affect the task list, the conversation, the
  marks or the lost-connection notice.
- Passed steps are a small, named follow-up rather than a redesign.

### Negative

- The time shown is the run's last activity, which context writes and
  evidence move as well as step changes, so it can't say when the step
  began until the later part.
- The row filter depends on shirabe naming its skill-session stores' state
  `open`; a renamed store would show up as a workflow.
- Raw state names (`hop_prd`) are shown as koto gives them.
- One more request per poll while a task is selected, and a koto process
  every 5 seconds.
- bunki's guards run a fake koto, so they can't prove the real koto's
  listing writes nothing.
- One unreadable root row hides every step in that folder.
- The step is per instance folder; two tasks sharing a folder would show
  the same workflows.

### Mitigations

- The words `last activity` label the time, so nobody reads it as a start
  time; the later part replaces it with `began`.
- The `open` rule is in one function with a comment naming the convention,
  and a fixture test pins it, so a shirabe change shows up as one failing
  test.
- The listing costs 0.3 to 0.5 seconds measured, under a 3-second limit, at
  most once per poll per folder.
- koto documents the listing as a read and a run added nothing to koto's
  run journal; if a later koto writes on a listing, that's reported to
  koto.
- niwa gives each dispatched task its own instance today.
