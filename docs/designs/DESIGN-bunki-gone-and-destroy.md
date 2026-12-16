---
schema: design/v1
status: Draft
problem: |
  bunki-core reads niwa's `exists` answer for each session but uses it only
  to tell that niwa answered, so a session whose Claude Code job is gone
  gets the same mark, the same message box and the same held-message
  retries as one that's only stopped. And bunki-core can't remove a session
  at all: its fixed list of niwa command shapes has no removal, and the
  guards that hold that list (readonlycheck, the strace allow-list, the
  scripted session's call check) have no way to admit one exactly.
upstream: docs/prds/PRD-bunki-gone-and-destroy.md
---

# DESIGN: bunki gone and removed sessions

## Status

Draft

## Context and Problem Statement

This design covers two pieces of work that share one list: telling a gone
session apart from a stopped one, and removing a session from bunki. The
requirements are in the PRD this document is written from; what each one
asks for is restated here where a decision answers it.

**What a gone session is today.** niwa's session listing gives each row an
`exists` field: `yes` when Claude Code still holds the session's job entry,
`no` only when niwa positively finds that entry gone (after `claude rm` or a
reap), and `unknown` when it can't tell. bunki-core copies the field into
`tasks.Session.Exists` (`core/internal/tasks/listing/listing.go`) and reads
it only through `Session.Answered()`, so in `core/internal/marks` a session
with no live process record reads `not_running` whether `exists` is `yes` or
`no`; `marks_test.go` pins that today with its `gone-no` case. A process
record, when there is one, wins over `exists` entirely.

Four places downstream of the mark treat that gone session as a stopped one.
The page draws Not running and offers a message box. The messages route,
`POST /api/tasks/{id}/messages`, runs `niwa retask` for it and only learns
from niwa's refusal (`job-entry-gone`) that the session is gone; even then it
records that in a memory-only map (`api.gone`) that sets `can_message:
false` until restart, and the route itself never refuses a send to a
`can_message: false` session. The held-message loop (`core/internal/held`)
treats `not_running` as due at once and retries a mark it doesn't know every
10 seconds. And `marks.Read` tells the permission-request table which
readings mean the session is out of a wait, by listing the marks.

The PRD asks that a session with `exists` `no` and no live process record
read a mark of its own, `gone`, on every read from niwa's current listing
(R1); that the page draw it as "Session gone" in the Not running colours
wherever a mark is drawn (R2); that it never appear in, or be counted by,
the band or the home view (R3); that the rail list it after the sessions
that aren't gone, at every tree level and in the flat list, with a gone
parent of live children still shown (R4); that its page show no message
box, send controls or held message, but the sentence "This session was
removed from Claude Code, so it can't be resumed or messaged." (R5); that
bunki-core refuse a message or held message to it with reason
`session-gone`, without running niwa (R6); and that a held message waiting
for it be handed back on the held loop's next pass (R7).

**What removing a session takes.** bunki-core runs niwa only through typed
functions in `core/internal/niwarun`, each building one of seven fixed
argument shapes from constants and validated values. Three guards hold that
list. readonlycheck, the dependency-graph check in `core/tools/readonlycheck`,
reads every call into a runner and checks its words against the runner's
shape list; for niwa the shapes are prefixes only, and the rule that a shape
be followed by exactly one validated value, and that the working folder be
a validated value too, exists only for koto's runner, as a per-runner flag.
The strace allow-list in `core/cmd/bunki-core/e2e_test.go` matches every
niwa start the end-to-end run makes against `niwaShapes`, where a `<...>`
placeholder matches any one argument, a flag included. The scripted
session's call check (`checkScriptCalls` in `core/tools/fixture/script.go`)
holds each call in the fake niwa's call log to exact arguments and folder.

niwa offers two ways to remove one session's leftovers, and only one of
them ships in a release bunki can rely on. `niwa destroy <instance>` with
`--json` is in niwa's source but in no release up to 0.56.0; every niwa
0.49.0 through 0.56.0 prints help without `--json`. It also takes an
instance name rather than a session, must run from the workspace root, and
reports almost every refusal under one reason word, `failed`. `niwa cleanup
<target>` ships, with `--json`, in niwa 0.48.2 and 0.49.0, bunki's current
minimum. It names one session exactly (by session id, among others), removes
its Claude Code entry, its instance folder and niwa's session record under
niwa's own checks, keeps the launch record, lineage entry and transcript,
and refuses with typed reason words (`session-running`, `unpushed-work`,
`instance-shared`, `concurrency` and others), printing `niwa.cleanup/v1` on
success and `niwa.refusal/v1` on a refusal.

The PRD asks that a session's page offer the removal for every listed
session, gone included, except while the connection is lost (R8), behind an
in-page confirmation that names the session by its rail name and says that
its instance folder and Claude Code entry go, that sessions it started stay,
and that niwa refuses rather than lose unpushed work (R9). Once confirmed
the page shows the removal under way and offers no second one (R10). On
success the window that asked moves to the workspace's home view, and its
next list read is a fresh read of niwa's listing started after the removal
answered (R11). On a refusal the page shows bunki's sentence for niwa's
reason word, a sentence for every reason word the chosen command documents
plus a general one, followed by niwa's `detail` verbatim, and leaves the
session as it was (R12). When niwa's answer can't be read, the run outlasts
a time limit this design sets, or bunki-core stops mid-run, the page says it
can't tell whether the session was removed and offers the removal again if
the session is still listed (R13). Other windows learn of the removal on
their next poll (R14); started sessions stay (R15); a held message for the
removed session is shown with held messages for sessions no longer listed
(R16). A second removal of a session while one runs is refused with
`removal-running` (R17). bunki never asks niwa to force, discard or keep
anything, and refuses any request body other than empty or `{}` with 400
(R18). The session is named from bunki-core's current listing, never from
the request (R19).

The non-functional requirements set the guard work. bunki-core's list of
niwa shapes grows by exactly one, with fixed words and validated values
only, and the seven existing shapes don't change (R20). readonlycheck, the
strace allow-list and the scripted call check each admit the new shape
exactly and carry planted violations that fail it: a force, discard or
keep-session flag, no value or two values, no JSON output, an unvalidated
value, an appended list, and (for readonlycheck and the call check) another
working folder; the strace list also refuses a value starting with `-`. The
existing planted `workspace destroy` still fails both static and run-time
checks, and the lint rules don't change (R21). bunki-core still writes only
under its data directory, and the sentinel's scripted session removes a
session through the fake niwa with nothing changed outside it and the data
directory holding exactly `held`, `hook-path`, `lock`, `makes` and `plugin`
(R22). The removal works with niwa 0.49.0 and the desktop app's minimum
stays (R23). The route is an acting route under `/api/`, needing the
credential, the exact Origin and same-origin fetch metadata (R24). A removal
in flight when bunki-core stops ends within `ShutdownLimit`, 3 seconds
(R25). New page words say "session" and the word checks pass (R26). The
task list document's mark enum gains `gone`, CLAUDE.md is updated, and each
pull request passes the pr-body check (R27).

## Decision Drivers

- **One authority for removal.** niwa decides whether a session can go and
  does the removing; bunki asks once and shows the answer. Nothing in bunki
  guesses at niwa's checks or deletes anything itself (R18, R22).
- **Released niwa only.** The command and every option it uses must be in
  niwa 0.49.0's help (R23).
- **Enforced, not stated.** The one new shape is admitted by every guard
  exactly, with planted violations proving each guard still tells it from
  anything wider; the seven existing shapes are checked exactly as before
  (R20, R21). This is the same rule the make-workspace design followed when
  it widened the list.
- **Typed answers over free text.** bunki maps niwa's reason words to its
  own sentences and treats `detail` as text to show, never to parse (R12).
- **Gone is derived, not remembered.** The gone mark comes from the listing
  on every read, so it survives a restart and needs no store (R1).
- **Reuse the existing plumbing.** Marks already reach the task list
  document, the band rules, the held loop and the permission table; acting
  routes already go through the guard, `findTask`, `runs.begin` and
  `ActResult`; the page already has an in-page confirmation
  (`MakeView.tsx`). New mechanisms only where the old ones can't express
  the rule.
- **Bounded shutdown.** Every niwa run in flight ends within bunki-core's
  3-second shutdown limit, and the page reads a cut-off run as unknown
  (R13, R25).
- **No change outside bunki.** No change to niwa, Claude Code or koto.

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
