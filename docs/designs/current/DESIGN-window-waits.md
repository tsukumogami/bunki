---
schema: design/v1
status: Current
problem: |
  Every stopped session in the window reads "Your turn" whatever it waits
  for, the band can't say which open need holds a session up, and nothing
  reaches the person when the window is behind another one. koto now records
  what a stopped session waits for and in which mode it runs, but bunki-core
  runs neither read. Adding them means two new koto read shapes past the
  read-only guard, a third for the mode, enough read slots to cover 40
  stopped sessions inside the 10-second promptness bound, a page model that
  turns three reads into marks, lines and need marks without guessing, and
  the window's first desktop notification, raised once per stop across every
  window.
decision: |
  bunki-core runs three exact, read-only koto shapes from `/`: `wait show
  --harness-session <id> --format v1` for a listed stopped session, `wait
  show <name> --format v1` for a need's raiser named by bunki-core's own
  needs answer for that tree in the last 20 seconds, and `session mode get
  <id>` after a wait reads `armed: false`. Each sits behind its own route,
  in its own slots (4 wait, 2 mode), with the 3-second cut, and maps koto's
  answer to a closed status in which only `ok` carries koto's fields. The
  page asks for them on its 5-second cycle, and a pure module, `waits.ts`,
  turns the harness mark and the two answers into one mark and line per
  session and one stop mark per need, feeding `needsBand`, which keeps the
  count unchanged; four new marks join the mark table on existing colours.
  Each page forwards the stop marks it drew to the desktop app's main
  process through a five-function preload, where a pure state machine
  holds back stops already there at start, groups transitions, checks the
  system's focus and raises the one notification.
rationale: |
  Trees, the tree that owns a need, need text and the viewer's clock exist
  only on the page, so the page decides what each read means; bunki-core
  keeps to running pinned reads and bounding them, and the main process is
  the one place with app-wide memory and the system's focus. Keeping the
  stop-mark rule in one place means a notification never names a need the
  band doesn't show as stopped on. A tracker in bunki-core, a sweep that
  reads ahead of the page, sealed raiser handles and page-only HTML5
  notifications were weighed and rejected for duplicating that rule,
  missing the 10-second bound, weakening the guard on koto's arguments or
  missing the system's focus.
---

# DESIGN: the window shows what each stopped session waits for

## Status

Current

<!-- scope-status-block: abandonment-forced; triggering-child: brief; partial-phase-reached: finalize; chain-started: 2026-12-18T05:29:20Z -->

## Context and Problem Statement

The requirements this design answers live in a private tracker. They're
restated here as this design needs them, under the numbers that document
gives them (R1 to R28), so the design stands on its own. Its acceptance
criteria (AC*n*) are cited by number only; each one checks the requirement
the passage citing it restates. "window-needs R*n*"
cites `docs/prds/PRD-window-needs.md` in this repository.

### What the window does today

A listed session's mark comes from `core/internal/marks`: the harness's
per-process status record, niwa's `exists` answer and the kind of the
transcript's last turn-bearing line. A session whose turn ended reads
`your_turn` ("Your turn", gold diamond) whatever it's waiting for; a session
the harness holds on a permission prompt, a question or another dialog reads
`waiting` ("Waiting on you"). The band and the home view come from
`needsBand` in `ui/src/lineage.ts`: per session tree, harness waits first,
then koto needs oldest first, a "Turn ended" part for top sessions at their
turn with no item, and one count of items. Each top session's needs come from
`GET /api/tasks/{id}/needs`, which runs `koto decisions open --person owner
--at anchor-<id> --format v1` through `core/internal/kotorun` in one of two
needs slots. Nothing notifies outside the window: `ui/scripts/lint.mjs` and
`desktop/test/notifications.test.mjs` fail on any notification, sound or
badge.

### What koto now offers

koto's declared waits add `koto wait show`, a pure read of one session's
wait, in two forms:

```
koto wait show <name> --format v1
koto wait show --harness-session <id> --format v1
```

The answer is `{"v":1, "session", "armed", "reason", "wait", "needs"}`.
`reason` is one of eight: `koto`, `task`, `schedule`, `watcher`, `owner`
(armed) and `none-declared`, `no-signal`, `all-met` (not armed). `wait` is
null when the session never recorded one; otherwise it carries `id`,
`source`, `recorded_at`, `activity_hook` (`seen`, `unseen`, or `host`, which koto v0.56.1 writes for
a wait recorded with `--ended-by-host` and a reader trusts as it trusts
`seen`), `items`, and
`ended_at` and `ended_reason` once it's over. Each item has a `kind` (one of
`checks`, `session`, `need`, `event`, `time`, `task`, `next-instruction`, or
a kind a later koto adds), its target fields (`checks` and `ref`; `sessions`;
`needs`; `event`; `at`; `task`), an optional `signal`, and `met`: `true`,
`false` or `"unknown"`. `needs` lists every open typed need the session
raised, each with `identity`, `need_kind`, `blocking` and `dialog_tag`. Up to
koto 0.64.0 a need is `blocking` exactly while the wait in effect names it. A
koto with koto#1462 keeps it `blocking` from the first wait that names it
until it's answered or withdrawn, or the naming is taken back (the session's
own `koto wait set` without the need or `koto wait clear`, or its run leaving
the workflow state whose marker named it): so also after that wait has ended,
and beside a later one in effect that doesn't name it, such as one a workflow
state or a host program recorded. A read that
can't answer exits 1 (`unknown_session`, `no_anchor`) or 3
(`store_unreadable`) with `{"v":1,"error":{...}}`; a koto without the
command exits 2. koto's rule for readers: any error, any non-zero exit, any
unknown `v`, and any wait with `activity_hook: unseen` is "can't tell",
never "unarmed" and never "no blocking need".

koto's session mode read answers whether a session counts as interactive:

```
koto session mode get <runner-id>
```

It prints `{"v":1, "interactive", "because", ...}` with `because` one of
`hand`, `lease`, `activity`, `record` or `no-record`; a session koto holds no
mode for reads interactive (`no-record`). Without `--caller-*` flags it reads
and writes nothing; with them it writes. Errors print `{"error":{...}}` and
exit non-zero. koto v0.56.0 is the first with it.

### What the requirements ask

**A wait line and a mark per stopped session.** A stopped session is one
marked "Your turn" or "Waiting on you". Each gets one wait line in its rail
row and conversation header, and in its tree heading when it tops a tree in
the band (R1). Its lead item, the first unmet item in the order `need`,
`next-instruction`, `session`, `checks`, `task`, `time`, `event`, then any
later kind, names the line: "Waiting on you: Ask Pick a port", "Waiting for
your next instruction", "Waiting on fix-docs" or "Waiting on 3 sessions",
"Waiting on checks: build, lint", "Waiting on a background task", "Waiting
until 14:30" (with "18 Dec " before the time when it isn't today), "Waiting
on: <event>", or "Waiting on: <kind>". More unmet items add " +N more"; a line
past 120 characters is cut to 120 ending "...", never inside an escape; koto's
text is plain text with control, bidirectional and invisible characters
escaped (R2). A harness hold keeps its words and "Waiting on you"; a dialog
tagged with a need reads that need's line (R3). The end of a selected
session's conversation lists the items, unmet first, met ones with " (done)", at most eight with a
"+N more" line for the rest, then "Recorded 5 min" (R4). The mark follows the wait (R5): a `need` lead reads "Waiting on you",
a `next-instruction` lead or an owner's-turn stop reads "Your turn" (both
gold), any other armed wait reads a new "Waiting" mark, an unarmed stop reads
a new "Unarmed" mark in the fault colour, and can't tell keeps the harness
mark. Each mark has a shape no other mark uses and 3:1 contrast in light and
dark.

**The fault only where it is one.** A stop with nothing armed is a fault only
when the mode read says the session isn't interactive (R6). An interactive
one is the person's turn: "Turn ended", gold "Your turn", never "Unarmed". An
unarmed stop's line names koto's reason: "Stopped with nothing declared",
"<lead line>, but nothing will wake it", "Its wait is over, but nothing woke
it". bunki makes a mode read only for a stopped session without a harness
hold whose wait read can tell and reads `armed: false`. A collapsed rail node
shows "Unarmed" and a number for the unarmed stops it hides (R7). A wait read
that can't tell, or an `armed: false` with a mode read that can't tell, reads
"Can't tell what it waits for" (with " (its record can't be confirmed)" for
`activity_hook: unseen`), never "Unarmed" or "Waiting" (R8). A session marked
Working shows no wait line, whatever koto says; a wait that ended while the
session stayed stopped reads as `none-declared` (R9).

**Needs held up and moved past.** Each need in the band and the home view
carries "Holding up" when its raiser's wait read can tell and marks it
`blocking: true` and the raiser is stopped: a listed raiser by its harness
mark, one that isn't listed by a wait in effect; "Not holding up"
when the read can tell, it isn't stopped-on, and a listed raiser is Working
or stopped; and no mark, with " · can't tell if it's stopped on this" on its
raiser line, otherwise (R10). Both marks are gold, each a shape of its own.
Within a tree: harness waits, stopped-on needs, moved-past needs, unmarked
needs, each group oldest first (R11). The mark follows the raiser's wait and
harness mark (R12). A tagged dialog is its need, once, with the need's mark
(R13). A need's mark comes from its raiser's read in the tree it's shown
under, never from a read made for another tree (R14).

**One notification.** bunki sends a desktop notification when a need becomes
stopped-on while none of bunki's windows has the system's focus (R15). For a
notification, stopped-on asks more than the mark: the raiser's wait has to be
in effect and name the need. A need whose raiser went on to something else is
moved-past here even while it still reads "Holding up", so the end of each
later turn doesn't notify again. Two limits follow from the wait. A turn that
makes no tool call leaves its wait in effect, so its end can notify again. And
a wait that ends, or is replaced by one that doesn't name the need, before
bunki reads its stopped raiser notifies nothing; the page still shows the need.
"Becomes" means the last read of its raiser that could tell showed it
moved-past or didn't list it; a read that can't tell changes nothing bunki
remembers. Nothing else notifies: no other wait, no `next-instruction`, no
moved-past need, no unarmed or owner's-turn stop, no read that can't tell, no
untagged harness hold, and no need already stopped-on at bunki's first read
of a raiser listed in bunki's first cycle (R16). A need notifies at most once
while it stays stopped-on; again only after a read shows it moved-past and a
later one stopped-on; needs that become stopped-on in one cycle give one
notification naming the oldest, ending " and N more" (R17). Title: the
raiser's listed name, or koto's name. Body: kind word, space, need text, at
most 100 characters (cut to 97 plus "..."), with control, bidirectional and
invisible characters removed. Choosing it brings the window showing the
need's tree forward with the raiser selected, or the top session when the
raiser isn't listed (R18). When the system refuses the first notification,
bunki sends no more until it restarts, and the band's last line reads
"Notifications are off" (R19).

**The count and the band.** The count stays items only; waits, marks and
stops add nothing (R20). "Turn ended" lists only top sessions with no item
whose wait is a `next-instruction` wait, an owner's-turn stop, an unarmed
stop, or can't tell (R21). Waits are read only for listed stopped sessions
and the raisers of shown needs, modes only as R6 says, never across a
workspace or machine (R22).

**Guards and cost.** bunki-core stays read-only: the read-only check and the
strace sentinel admit the wait read as two exact shapes (by harness session
id, by koto name) and the mode read as one, each with one validated value, on
koto's local backend, and the mode read without `--window` or any
`--caller-*` flag (R23). A change shows within 10 seconds. Wait reads run at
most 4 at once, apart from the needs reads' 2; mode reads at most 2, apart
from both; each is cut at 3 seconds. With 20 trees, 40 stopped sessions and
10 of them unarmed, the 10 seconds hold and the task list and conversation
reads answer within their 4-second page timeout (R24). A koto with no wait
read shows "Can't tell what it waits for. Update koto to read it." on every
stopped session without a hold, no need marks and no notification; a koto
with the wait read and no mode read makes every `armed: false` can't tell
(R25). Every word says "session" except "background task"; gold only on what
waits on the person; the words test, core word check and gold lint cover the
new marks (R26). The notification lint admits exactly this notification
(R27). Wait lines and stop marks are in their row's, header's, heading's and
need's accessible name, reachable with Tab (R28).

This replaces three things in window-needs: the sentence of window-needs R22
that sends nothing outside the window, the order of needs in a tree
(window-needs R8), and the membership of "Turn ended" (window-needs R10).

### The technical problems

1. **Three new koto shapes past the guard.** `readonlycheck` admits koto in
   exact shapes only, each with one validated value whose `Arg()` can't read
   as a flag, and the strace sentinel fails on any shape not on its
   allow-list. The by-name wait read needs a new validated value type for a
   koto session name that came from koto's own answer, not from the page.
2. **Scoping reads a page asks for.** A raiser that isn't a listed session
   is known only by the name koto put in a needs answer. bunki-core has to
   read that raiser's wait without letting a page name an arbitrary session,
   since a page value must never reach koto's arguments.
3. **Slots and pacing.** 40 wait reads at 0.5 seconds over 4 slots is about
   5 seconds, and 10 mode reads over 2 slots another 2.5, on top of the needs
   reads. Each family needs its own slots, single-flight and a 503 at once
   when full, as the needs route has.
4. **Three reads into one view.** The harness mark, the wait read and the
   mode read combine into a mark, a line, a "Turn ended" membership and an
   unarmed count; the raiser's wait read and harness mark give each need its
   stop mark and place. Every combination has a defined result, and none
   guesses.
5. **The first notification.** The window has no notification path, no
   preload script and no channel from the page to the main process. The
   person's focus is known only to the desktop app; transitions are seen in
   reads that pages ask for, in any of several windows; the
   at-most-once and first-cycle rules are app-wide.

## Decision Drivers

- **Read-only, pinned shapes.** bunki-core runs only niwa and koto, each in
  shapes `readonlycheck` and the strace sentinel pin, each with one validated
  value. No page value reaches koto's arguments. koto runs on its local
  backend with no other `KOTO_SESSION_` variable.
- **koto stays apart.** bunki reads koto's wait and mode reads as they are;
  nothing in koto names bunki, and no koto change is part of this work.
- **Can't tell is said, never guessed.** A failed, refused, timed-out,
  out-of-shape, unknown-version or `unseen` read is can't tell for that
  session or need only. One exception keeps the header from changing height
  under the person reading: a session's own wait and mode read that fails
  right after an answer keeps that answer for one cycle, drawn as it was and
  marked stale (in italics, titled as the last read); a second failure in a
  row is can't tell. A raiser's stop mark and a notification never use it.
- **Per tree, never wider.** Reads follow what a window shows: listed stopped
  sessions and the raisers of needs it shows.
- **No crowding.** New reads take slots of their own and keep the task list,
  conversation, steps and needs reads inside their timeouts.
- **One notification, app-wide.** Focus, dedup, the first-cycle baseline and
  refusal span every window and last until bunki restarts.
- **Fit the existing pieces.** The mark table in `Mark.tsx`, `needsBand`,
  `needsPoll.ts`, `shown`, the fake koto, the guards and the lints exist;
  extend them rather than adding parallel ones.
- **Testable without a desktop.** The acceptance criteria run against a fake
  koto, a fake niwa and a test notifier that records notifications and
  reports focus, so the notification rule must be exercisable from a test
  build.

## Considered Options

### Decision 1: the koto read shapes and what each answer means

bunki-core starts koto only through `core/internal/kotorun`, in exact shapes
that `readonlycheck` pins in the source and the strace sentinel's
`kotoShapes` pins at run time. An exact shape is constant words, one value
(the `Arg()` of an unchanged parameter of a validated kotorun type), constant
words after it, and a pinned run folder. The window needs the wait read in
two forms and the mode read in one.

Three facts shape the answer. koto's `--harness-session` takes only ids
matching `^[A-Za-z0-9_-]{1,128}$` and refuses any other with `no_anchor`,
which is stricter than bunki's `niwarun.SessionID` (that one allows "."). The
guard's `exactShapeOf` takes the first shape whose words prefix a call, and
`wait show` is a prefix of `wait show --harness-session`. And the
requirements define "can tell" narrowly: any non-zero exit, error object,
unknown version or reason, time-out, or `activity_hook: unseen` on the wait
in effect is can't tell (R8), and so is any mode answer without `v: 1` and a
boolean `interactive`.

Key assumptions:

- koto's wait and mode reads find the local store from koto's home, not the
  working folder, as the needs read already does from `/`. If wrong, every
  read answers `unknown_session` or `no_anchor` and reads can't tell: safe
  but blank. An end-to-end run against a real koto checks it.
- No koto session name in a needs answer is over 256 bytes. If one is, that
  raiser's needs carry no stop mark, never a wrong one.

#### Chosen: three exact shapes over two new kotorun types, each answer mapped in bunki-core to a closed status

All three run from `RootDir` (`/`) on koto's local backend with the existing
environment rule, the 3-second `Timeout`, the process-group kill and the
answer capped at `MaxAnswer` (1 MiB):

| Runner method | Arguments | Value type |
|---|---|---|
| `WaitByHarness(ctx, h HarnessID)` | `wait show --harness-session <h> --format v1` | `HarnessID` |
| `WaitByName(ctx, n SessionName)` | `wait show <n> --format v1` | `SessionName` |
| `Mode(ctx, h HarnessID)` | `session mode get <h>` | `HarnessID` |

`--format v1` is passed though it's koto's default, so a later default can't
change what bunki parses. Nothing follows the mode read's id, so `--window`
and every `--caller-*` flag (which make the read write) break its shape
(R23). bunki never passes `--dialog-text`: the dialog's need tags already
come from the transcript as `dialog_needs`.

`HarnessID` is built only by `HarnessIDFor(id niwarun.SessionID)`, which
returns the zero value unless the id also passes koto's token rule and
starts with a letter or digit, so it can't read as a flag; the wait
and mode runners return `ErrNoHarness` for a zero value without starting
koto. One type serves both reads, since both take the id `anchor-<id>` is
named after. `SessionName` is built only by `NewSessionName`, which accepts
koto's session-name grammar `^[a-zA-Z][a-zA-Z0-9._~-]*$` up to 256 bytes, so
a name starts with a letter and can't read as a flag. Who may call it is
Decision 2's.

`readonlycheck` gains both types in its validated types, the three shapes
with `dirConst: "RootDir"`, and an `exactShapeOf` that picks the longest
matching shape rather than the first, so the name form never captures a
harness-form call whatever the list order. Its self-test plants an added
flag (`--caller-mode` and `--window` on the mode read, `--dialog-text` on a
wait read), a changed word, a plain string or a `Dir` or `Anchor` as the
value, a `HarnessID` or `SessionName` literal outside its constructor, a
folder other than `RootDir`, and an added `KOTO_SESSION_` variable. The
sentinel's `kotoShapes` gains the three shapes, with placeholders that check
the value's form, and its run exercises all three (AC25).

The wait read's status:

| koto's answer | Status |
|---|---|
| kotorun error (not found, killed at 3 s, over 1 MiB, start failure) or a zero `HarnessID` | `unreadable` |
| exit 2 (no `wait` command, or any usage refusal) | `update_koto` |
| exit 1, exit 3, any other non-zero exit | `unreadable` |
| exit 0 and not a JSON object, an `error` member, `v` not the number 1, `reason` not one of koto's eight, `armed` not a boolean, or `wait` or `needs` out of shape | `unreadable` |
| exit 0, in shape, a wait in effect (`ended_at` null) with `activity_hook: unseen` | `unconfirmed` |
| exit 0, in shape, otherwise (`wait: null`, an ended wait, `session: null` included) | `ok`, with `armed`, `reason`, the wait and the needs |

An item kind bunki doesn't know is in shape and reads "Waiting on: <kind>";
members bunki doesn't know are ignored. Only `ok` carries koto's fields, so
no page code can read `armed` or `blocking` off an answer that can't tell.
Unlike the needs read, exit 1 is never "nothing there": koto's reader rule
makes any non-zero exit can't tell.

The mode read's status: `interactive` on exit 0 with `v: 1` and
`interactive: true`, with the one exception below; `not_interactive` on exit 0
with `v: 1` and `interactive: false`; `unreadable` for everything else, an
older koto's exit 2 included. It has no `update_koto`, since R25 makes a
missing mode read the same can't tell as any other.

The exception is `because: "no-record"`. `niwa dispatch` doesn't tell koto a
session's mode, so most dispatched sessions read `no-record`, and a worker that
stopped with nothing armed would show as the person's turn. For that answer
alone, bunki-core uses the `mode` and `activity` in the session's row of `niwa
sessions --json`, which the route already reads. `auto` is `not_interactive`
when niwa can tell that no person was active in the session in the last 900
seconds, koto's default window: its `activity` is `none`, a time outside the
window, or `unknown` with `beyond-read`, which means no person's turn in the
transcript's last 8 MiB. A time up to 60 seconds ahead counts as recent; one
further ahead is outside the window. Any other activity can't tell, so the
session stays `interactive`: every other `unknown` reason (`ambiguous-claim`,
`no-transcript`, `agent-unsupported` or one bunki doesn't know), a time that
doesn't parse, and no `activity` at all. niwa's `interactive`, no mode and an
unreadable one stay `interactive` too. A mode set by hand, a lease, recent
activity and a launch record each give another `because`, so koto's answer
stands over niwa's.

The routes decode koto's strings through `core/internal/shown` before they
reach the page, as the needs route does, and the wait route marks each name
in a `session` item with the listed task it maps to (`kotorun.AnchorSessions`,
the needs read's raiser rule), so the page can name a listed session by its
listed name.

#### Alternatives Considered

- **Reuse `niwarun.SessionID` as the harness value.** The guard's parameter
  rule would have to accept qualified types, widening it for every runner,
  and an id holding "." would start koto only to be refused. Rejected.
- **Read listed sessions by name only, as `anchor-<id>`.** A session's wait
  may be recorded in a workflow session under its anchor, which only the
  harness form's pointer finds, and the requirements name the harness shape.
  Rejected.
- **Separate types and answer caps per read, ordered to dodge the prefix.**
  The two types would hold the same value under the same rule, the caps
  change nothing anyone can see, and an ordered list stays a trap for the
  next shape. Rejected.
- **Pass koto's answer through and let the page decide.** It breaks koto's
  reader rule (exit 1 would read as nothing declared, as the needs read
  treats it) and lets page code read `armed` off an `unseen` wait. Rejected.

### Decision 2: where the reads run, and how they're scoped, bounded and paced

The reads have to stay within 4 wait reads and 2 mode reads at once, apart
from the needs reads' 2, each cut at 3 seconds; with 20 trees, 40 stopped
sessions and 10 unarmed, a change shows within 10 seconds while the task list
and conversation reads answer within 4 (R24). A need's stop mark comes only
from its raiser's read in the tree it's shown under (R14), a need found in two
trees' needs answers costs one read of its raiser (AC15), and nothing is read
beyond listed stopped sessions and raisers of shown needs (R22). A raiser
that isn't listed is known only by the name koto put in a needs answer, and
no page value may reach koto's arguments.

bunki-core keeps no lineage: trees and the tree a need is shown under
(`needOwners`) are decided on the page. `findListed` joins one single-flight
`niwa sessions` read, and the harness form of the wait read follows koto's
pointer to whichever koto session last recorded a wait in that harness
session, so only a by-name read is always about a given raiser.

Key assumptions:

- One `niwa sessions --json` run takes well under a second. Every wait and
  mode request calls `findListed`; if that's wrong, they inherit its time.
- A listed task's harness session id is the id both koto reads take.
- `blocking` in a wait read covers only needs the reading session raised.
- The page keeps a needs answer at most about one cycle past its time, so a
  raiser named within the last 20 seconds covers every need a window shows.
  (It was 10 seconds until the needs cycle could reach 7; 20 is over twice the
  longest cycle, so one failed needs read doesn't end it. See Load.)

#### Chosen: page-driven routes per target; bunki-core bounds them and authorizes raiser reads from its own needs answers

Three routes, each for one koto target, each answering from one fresh koto
run and keeping no answer:

- `GET /api/tasks/{id}/wait`: `{id}` must be listed, and its mark must be
  stopped (Your turn or a harness hold). bunki-core runs the harness form
  with the listed task's id. A session that isn't stopped is answered
  without koto, as no wait line.
- `GET /api/tasks/{top}/raisers/{name}/wait`: the by-name read of a need's
  raiser for the tree topped by `{top}`. Each ok needs read of a top records,
  keyed by top task id, each raiser name it returned with the time it was
  last named. A failed needs read changes nothing, and a name expires 10
  seconds after it was last named. The route looks `{name}` up there by
  equality and hands koto the stored `SessionName`, parsed from koto's own
  `raised_by`, never the request's string. A name not recorded for that top
  is 404, and the page shows no stop mark. `NewSessionName` may be called
  only from the needs parse, which `readonlycheck` enforces.
- `GET /api/tasks/{id}/mode`: `{id}` must be listed and stopped with no
  harness hold. bunki-core runs the mode read. The page asks it only after
  that session's wait answer is `ok` with `armed: false` (R6).

bunki-core bounds them as it bounds the needs route: two more `sharedReads`,
`waitReads` with `WaitSlots = 4` and `modeReads` with `ModeSlots = 2`, each
answering 503 at once when every slot is taken, with the 3-second cut,
panic recovery and the shutdown stop. Single-flight keys are the session id
for the harness wait and mode reads, and top plus name for the by-name read.
These slots are shared by every window and never taken by needs, steps, list
or conversation reads.

On the page, `NeedsPoller` becomes a keyed poller: one class, a wait
instance with 4 in flight per window, shared by the harness and raiser
targets, and a mode instance with 2, on the same
5-second cycle, with one retry 1 second after a 503. A target's answer stands
while its next read is queued or in flight, but only until 10 seconds after it
arrived; a failed read is can't tell at once, but for a session's own wait
and mode, which keep the answer before it, marked stale, for one cycle
(`keepLast`). The targets, worked out beside
`needsBand`: every listed stopped session (harness form); and, for each need
shown, its raiser under the tree that owns the need (by name), except a listed
raiser marked Not running, Unknown or gone (its need has no stop mark whatever koto
says), and except when the owning tree holds the raiser's listed session and
that session's harness answer names the same koto session as `raised_by`
(that read then is the raiser's read). A listed raiser marked Working is still
read, since a moved-past need needs a read that can tell (AC13). New targets
and mode requests go to the front of their queue. Electron's background
throttling is turned off for bunki windows, so the pace holds while no window
has focus.

At 0.5 seconds a read, 40 harness reads over 4 slots take 5 seconds a pass,
the 10 mode reads land about 0.5 seconds after their `armed: false` answers
in their own 2 slots, and the needs reads are unchanged (20 over 2 slots, 5
seconds). A change shows in about 6.2 seconds at worst, a new stop in about
6.5, and a pass can grow by about 28 raiser reads before the 10 seconds are
at risk. The task list and conversation take no new slot.

#### Alternatives Considered

- **A sealed raiser handle.** The needs document carries a MAC-sealed
  handle (name, top, time) that the raiser route opens, so bunki-core keeps
  no state. The koto name would then travel through the page and meet "no
  page value reaches koto" only by argument, and `readonlycheck` can't check
  key, MAC and expiry code. The time-stamped map keyed by top gives the same
  benefits. Rejected.
- **The needs route reads its raisers.** Each needs request runs its
  raisers' by-name reads. That doubles a needs request to about a second, so
  20 trees take about 10 seconds on 2 slots and window-needs' own 10-second
  bound fails; a need shared by two trees costs two reads unless answers are
  cached. Rejected.
- **A sweep in bunki-core.** A loop reads waits and modes for the roots
  windows asked about and serves results on the task list and needs
  documents. It needs a new 2-second poll and a result store to land inside
  10 seconds, departs from window-needs' "nothing kept once answered", and
  guesses what a window shows. Rejected.

**Amended 2026-12-24 by DESIGN-bunki-window-store.** Until that design's steps
land, the page works as described here. Once they land, bunki-core reads waits,
modes and raisers itself and keeps the answers. Each reason against that has
then gone. No sweep is needed, since a wait is read when the session stops or
something its answer depends on moves, and not on a timer. The store of results
is the one the whole page is drawn from. A kept answer can't stand in for a
failed read, because the read's outcome is kept with it. And what a window
shows isn't guessed, since windows say it. The slots, the 3-second cut and the
rule that only a name from koto's own needs answer is read by name stay as
chosen here.

### Decision 3: how the page turns three reads into marks, lines and need marks

The page now holds, for each listed stopped session, its harness entry
(mark, hold kind, `dialog_needs`), a wait answer and, after an
`armed: false`, a mode answer; and, for each shown need, its raiser's answer
under the tree that owns it. From those it gives every stopped session one
mark and one line (R1 to R9), every need a stop mark and a place (R10 to
R14), decides "Turn ended" (R21), keeps the count (R20), counts unarmed stops
under a collapsed node (R7), lists a selected session's whole wait (R4), and
draws four new marks that pass the mark, contrast, gold and words checks and
the accessibility rules (R26 to R28).

Trees, the tree that owns a need and the needs text exist only on the page.
The line words need the viewer's clock and time zone. And `needsBand` makes
harness-wait items from `task.mark === "waiting"`, so a wait-derived "Waiting
on you" written into the task's mark would turn a need lead into a second
item and count the need twice. The wait read's `needs` carry identity and
`need_kind` but no text; the text is the needs read's, which the page holds.

Key assumptions:

- A session niwa refused a message to isn't stopped for wait lines and keeps
  its refusal word.
- A `need` item naming several needs reads its first open one; " +N more"
  counts other unmet items only.
- A `need` lead whose need is in no tree's ok needs answer reads "Waiting on
  you: " and the kind word, with no text. The mark is unaffected.
- Until a session's first wait answer (or a needed mode answer) arrives, it
  shows its harness mark and no line, and a top with no item stays under
  "Turn ended" as window-needs has it. That lasts at most one cycle.

#### Chosen: a pure module, `ui/src/waits.ts`, that `needsBand` and `Mark.tsx` read

`waits.ts` holds pure functions with no React and no fetch.

`sessionWait(task, wait, mode, needText, now)` gives `{kind, mark, line,
items?, recorded?}`, in this order:

1. Not stopped, connection lost, gone or refused: kind `none`, the harness
   mark, no line. R1 and R9 come first, so a Working session never shows a
   line whatever koto says. The routes' own `not_stopped` and `not_asked`
   answers, given when bunki-core's mark has moved on since the page's list,
   read the same way.
2. A harness hold: kind `hold`, "Waiting on you", the tagged need's line
   when `dialog_needs` names a need the needs answers hold, else
   "Permission prompt", "Question" or "Dialog" (R3). A hold needs no wait
   answer for its line.
3. Wait `update_koto`, `unreadable` or `unconfirmed`: kind `cant_tell`, the
   harness mark, and "Can't tell what it waits for. Update koto to read
   it.", "Can't tell what it waits for" or "Can't tell what it waits for
   (its record can't be confirmed)" (R8, R25).
4. Wait `ok`, a wait in effect and `armed: true`: the lead item is the first
   unmet item (`met` false or `"unknown"`) in the order `need`,
   `next-instruction`, `session`, `checks`, `task`, `time`, `event`, then any
   other kind, ties in koto's order. A `need` lead is kind `need` with
   "Waiting on you"; `next-instruction` is kind `next` with "Your turn"; any
   other is kind `other` with the new "Waiting" mark. The line is the lead's
   words and " +N more" (R2, R5). Armed with no unmet item is outside koto's
   contract and reads `cant_tell`.
5. Wait `ok` with `armed: false`, or a wait that is null or ended (R9 reads
   an ended wait as `none-declared`): mode `interactive` is kind
   `owner_turn`, "Your turn", line "Turn ended"; `not_interactive` is kind
   `unarmed` with the "Unarmed" mark and its reason's line ("Stopped with
   nothing declared"; the lead's line and ", but nothing will wake it"; "Its
   wait is over, but nothing woke it"); mode `unreadable` is `cant_tell`; no
   mode answer yet is `pending` (R6).

The words per kind are exported constants, which the words test reads.
`time` formats `at` in the viewer's zone as `HH:MM`, with `D Mon ` before it
when it isn't today. `session` uses the listed name when bunki-core marked
the name with a listed task, else koto's name, and "Waiting on N sessions"
for more than one. `cutLine(s, 120)` counts code points, treats each `\u`
escape as one unit and ends a cut line in "..." at exactly 120. `items` (R4)
lists the items in R2's words, unmet first, then met with " (done)", each
group in lead order, the first eight (`WAIT_ITEMS`) and then one "+N
more" line counting the rest, and `recorded` is "Recorded " and the band's age form of
`recorded_at`.

`needStop(need, raiserTask, raiserAnswer)` gives `holding`, `not_holding` or
`none`: `none` when the answer isn't `ok`, the listed raiser is Not running,
Unknown or gone, or the connection is lost; otherwise `holding` when the
read marks the identity `blocking: true` and the raiser is stopped, and
`not_holding` when it isn't blocking, isn't listed in the read, or the raiser
isn't stopped (R10, R12). A listed raiser is stopped by its harness mark,
whether or not a wait is in effect. One that isn't listed has no mark, so it's
stopped while its wait is in effect. `unarmedHidden` counts the
`unarmed` sessions a collapsed node hides (R7). `needText(identity, needs)`
finds an identity's text and kind in any tree's ok answer, since only the
stop mark depends on the tree.

App's rail memo becomes `{arranged, waits, band}`: `waits` maps each task to
its `sessionWait`, once per draw, and `needsBand` takes `waits` and the
raiser answers. `needsBand` stays the one place that decides what the band
and home view show and count. Items come from the harness mark as today, so
the count doesn't change (R20) and a tagged dialog stays one need item
(R13). Each need item gets its stop mark from the raiser answer for its
owning tree (R14). Within a tree: harness waits in rail order, then
`holding`, `not_holding`, `none`, each oldest first by age, ties in koto's
order (R11). "Turn ended" takes a top with no item whose kind is `next`,
`owner_turn`, `unarmed`, `cant_tell` or `pending`; a top whose kind is
`other` or `need` shows in the rail only (R21).

The marks widen `Mark.tsx`'s one table. `DisplayMark` adds `wait_other` and
`unarmed` to the task marks, and `rowFor` applies lost, gone and refused
first, then the wait's mark, then the harness mark. A second table,
`stopMarks`, holds "Holding up" and "Not holding up" (since
[#372](https://github.com/tsukumogami/bunki/issues/372) "Session is stopped on
this" and "Session isn't stopped on this"), drawn by a `StopMark`
with the same shape-then-word markup, so the mark test checks all eleven
drawings differ (gone and refused stay the one shared pair). The shapes,
each added to the visual design's symbols and legend:

- "Waiting": a ring with a clock hand, in the idle colour. Not gold: it
  doesn't wait on the person.
- "Unarmed": an outlined triangle with a bar and dot inside, in the danger
  colour, the only triangle, so a fault is a family of its own.
- "Holding up": the filled gold diamond with two bars knocked out.
- "Not holding up": an outlined gold diamond with a small chevron inside,
  drawn apart from the reserved idle diamond.

No colour token is added. The fault colour is the design's existing danger
pair, and every new mark clears 3:1 on what it sits on in light and dark
(the closest is 3.14, a gold need mark on the band's tint). `contrast.json`
gains the mark pairs it doesn't list yet. In `ui/scripts/css.mjs`, the gold
classes gain `.mark-holding` and `.mark-not-holding`, the danger classes gain
`.mark-unarmed`, and a selector that holds any `.mark-*` class must hold an
allowed one to take a gold or danger token. Today's rule lets gold through on
any selector holding any gold-allowed class, so a gold "Waiting" mark inside a
band heading would pass; the new rule closes that and makes the planted gold
"Waiting" fail (AC5).

Drawing: the rail row carries the line as a second span inside its button,
so it's in the row's accessible name and Tab reaches it; a collapsed node
with hidden unarmed stops shows a small "Unarmed" mark and the number beside
its toggle, named "N unarmed sessions hidden below". The conversation header
shows the wait's mark, the line under the title, and the full list and
"Recorded" age (R4), with `aria-labelledby` over title, mark word and line.
The band's tree heading carries the top's line, and "Turn ended" entries
carry the display mark and line. `NeedItem` takes a `stop` prop, draws the
stop mark beside the kind word, ends the raiser line " · can't tell if it's
stopped on this" for `none`, and becomes a labelled group whose name holds
the kind word, stop word and text (R28).

#### Alternatives Considered

- **Everything in `lineage.ts` beside `needsBand`.** The logic is the same,
  but that file already holds lineage reads, arrangement and the band, and
  words, clock formatting and cutting would put every word change through the
  tree module. Rejected.
- **bunki-core computes marks and lines.** bunki-core has no tree, no owning
  tree, no needs text for a session's read and no viewer clock. Stop marks,
  order and "Turn ended" would stay on the page, splitting one rule set
  across Go and TypeScript. Rejected.
- **Join the need text in bunki-core.** It needs a fourth koto shape or
  turns the raiser-name map into a display cache, while the page already
  holds the text. Rejected.
- **Write the wait-derived mark into the task's mark.** `needsBand` would
  make a need-lead session a harness-wait item and count the need twice.
  Rejected.

### Decision 4: where the notification is decided, and the channels it travels

The notification's rules (R15 to R19) are app-wide and last until restart,
but the transitions show up only in the wait reads pages ask for, and under
Decision 2 the page decides which read is a need's raiser read and which tree
owns the need. Focus is known only to the Electron main process. The windows
are sandboxed and context-isolated with no preload and no IPC; the main
process holds no page credential; bunki-core's stdout carries one address
line and its stdin is a lifetime pipe. Selection is React state that only
`show(id)` reaches, and both notification lints ban every notification.

Key assumptions:

- Electron keeps the main-process `Notification` (`click`, `failed`,
  `isSupported`), `BrowserWindow.getFocusedWindow`, sandboxed preloads with
  `contextBridge`, and `webContents.send`. If not, only the thin adapter and
  the preload change.
- On Linux and macOS a refusal often comes with no `failed` event and no
  throw. bunki then can't see it, keeps sending, and never shows
  "Notifications are off". This holds wherever the decision lives.
- The requirements' first-cycle rule covers raisers listed in bunki's first
  cycle. A raiser that is never listed counts as already there when bunki
  started if its need was raised before the main process started. AC20
  ("already stopped-on when bunki starts sends nothing") supports that
  reading; the other reading is a one-line change.
- bunki's first cycle is the first unfiltered task list a window forwards,
  the same list bunki-core's first niwa read returns.

#### Chosen: pages forward per-cycle snapshots of the marks they drew; a state machine in the main process decides, deduplicates, groups and raises

The stopped-on rule exists once, in the page model that draws "Holding up"
and "Not holding up". Nothing derives it again, so a notification never
names a need the band doesn't show as stopped-on. The page narrows it for the
notification with one more condition, `waitNames`: a wait in effect names the
need.

*The page.* A pure `notifyBatch` beside `needsBand` builds, at the end of
each 5-second cycle of the wait poller, a full snapshot (never a diff) that
the page sends as `observe(batch)`: `v: 1` and, for each need the band drew
under its owning tree with a stop mark that can tell, its identity, its mark
(`stopped_on` when it's holding and a wait in effect names it, else
`moved_past`), `readAt` (when the raiser's ok answer
arrived), the raiser's koto name and listed task, its age, a title (the
listed name, else koto's name), a body (the kind word, a space and the
stripped text, at most 100 characters, cut to 97 and "..."), and `select`
(the raiser's task id when listed, else the tree's top). A need with no stop
mark is left out, so a read that can't tell reaches the main process as
silence and changes nothing it remembers (R15). Any window, the chooser
included, also sends `listed(ids)` after each ok task list whose ids
differ from the last it sent, with the unfiltered ids. The main process
latches the first one it hears as the first listing, for the baseline, and
keeps each window's latest one, for the click. The page keeps no
notification state.

*The text.* The needs document gains one field: the question with control,
bidirectional and invisible characters removed (not escaped), cut at 100
characters. bunki-core builds it beside `shown.Show`, since only it holds
the raw text. The kind words stay on the page.

*The channel.* A sandboxed preload, attached only to windows showing
bunki-core's page and never to the tool-check or stopped-core pages, exposes
five functions through `contextBridge` and nothing else: `observe(batch)`,
`listed(ids)`, `onSelect(fn)` (a string only) and `notificationsOff()` with
`onNotificationsOff(fn)`. It never exposes `ipcRenderer`. Each handler first
checks the sender is a tracked window's main frame at bunki-core's origin,
takes the root from the main process's own record of that window, and checks
`v`, a closed set of fields, character classes, lengths (at most 200 needs,
2,000 ids) and finite numbers; it takes one batch per window per second and
drops an observation older than 10 seconds. A message that fails any check is
dropped whole. The main process strips and cuts title and body again, and
removes `<`, `>` and `&` from both: the freedesktop notification spec lets a
Linux notification server render a subset of markup in the body, so a need's
text could otherwise draw a link or an image there. The notification test
plants `<a href>`, `<img>` and an entity and checks none reaches the
notifier.

*The state machine* (`desktop/src/shared/notify.ts`, pure, no electron
import, with notifier, focus and clock injected, as `shared/windows.ts` is
built). Its memory lasts until restart: when it started, the first listing,
the raisers it has seen read, and per need its last state, `readAt` and
whether it notified; and an off latch. Observations apply in `readAt` order,
and one no newer than the last applied for its need is ignored, so two
windows on one root, or a slow window, can't flap a need. A raiser's first
observation is a baseline, recorded and never notified, when the raiser is in
the first listing, or is never listed and the need predates the start (R16).
Otherwise `stopped_on` after nothing or `moved_past` is a transition, so "at
most once while it stays stopped-on, again only after moved-past" holds by
construction (R17).

*Grouping.* The first transition opens a group that stays open 1 second,
which transitions from any window join. When it closes, the main process
checks whether one of bunki's windows has the system's focus; if so the group
counts as notified and nothing shows (R15, AC18). Otherwise one notification
names the oldest transition, with " and N more" when the group holds more,
the need's part cut so the body stays within 100 characters (R17, R18).
Since the per-need rule lets a session that keeps raising and answering
needs notify again each time, the main process also shows at most one
notification every 30 seconds app-wide: a group that closes sooner waits
for that time to run out, taking in what arrives meanwhile, and is then
shown as one notification if no bunki window has focus.

*Refusal.* The adapter, `desktop/src/main/notifier.ts`, counts a
notification refused when `Notification.isSupported()` is false, building or
showing it throws, or `failed` fires. A missing `show` event isn't counted:
a wrong guess there would silence notifications until restart. On refusal the
off latch sets and every window is told; a window opened later asks when it
mounts, and the band's last line reads "Notifications are off" (R19).

*The click.* The adapter keeps each live notification referenced until it
closes. On click it brings forward the window that sent the transition if it
still shows that root, else the window on that root, else opens one the way
`openOwn` does and holds the selection until the page asks. It then sends
`select` with the id, which must be in that window's latest listing, and the
page calls `show(id)` (R18).

*Tests and lints.* `desktop/test/notify.test.mjs` runs the state machine
under plain `node --test` with scripted batches, a recording notifier that
can refuse, and scripted focus and clock: the "becomes" rule, the focused
case, five re-records, a can't-tell read between two stopped-on reads,
re-arming, " and 1 more", the baseline with a first read that can't tell, a
raiser listed later, a never-listed raiser, refusal and its latch, a window
opened later, stale cross-window ordering, and rejected messages (AC16 to
AC21). Page tests drive `App` with a fake bridge against fake needs and wait
answers, and a shared JSON fixture of batches holds both halves to one
contract. `ui/scripts/lint.mjs` keeps its total ban: the page never names a
notification. `desktop/test/notifications.test.mjs` becomes an exact
allow-list: `Notification` only in `src/main/notifier.ts`, once each as an
import from `electron`, a `new Notification(...)` with only `title` and
`body`, and a `Notification.isSupported()`. Plants of a second
`new Notification`, `Notification` in another file or in the preload,
`electron["Notification"]`, and `sound`, `actions` or `hasReply` must fail it;
badges, sounds, flashing, bouncing and beeps stay banned everywhere (R27). A
preload-shape test fails on any exposed key beyond the five functions.

#### Alternatives Considered

- **A tracker in bunki-core on the wait-answer path, over stdout and
  stdin.** It needs a second copy of the stop-mark rule that can't know which
  tree's read the band used, so it could notify a need the band shows
  without "Holding up". It also reverses bunki-core's "nothing kept" stance,
  moves the kind words into Go, puts a protocol on both ends of its pipes, and
  routes the click's selection through stdin, a store in bunki-core and a
  page poll. Rejected.
- **A tracker in each page, with a latch in the main process behind a
  preload.** Once the main process keeps per-need memory ordered by answer
  time, per-page memory only filters cheap traffic, and the design gains two
  memories that must agree and a memory that empties on reload. Rejected.
- **Notifications from the page alone, windows coordinating through shared
  storage.** Focus would come from page heartbeats, not the system's focus,
  missing window switches and lost blur events (R15, AC18); a click from a
  renderer isn't known to bring its window forward on Linux or macOS; and
  granting the page notifications opens a path that skips dedup and the
  refusal latch. Rejected; it stays the fallback if a preload were ever
  ruled out.

## Decision Outcome

bunki-core gains three koto reads and three routes, and the page and the
desktop app do the rest. bunki-core reads a stopped session's wait by its
harness id, a need's raiser by the name its own needs answer gave, and a
session's mode by its harness id, each in an exact shape the read-only check
and the strace sentinel pin, each in slots of its own, each mapped to a closed
status in which only `ok` carries koto's fields. It keeps one new piece of
state, per tree top the raiser names its ok needs reads returned, with times,
and that state only authorizes reads.

The page asks for those reads on its 5-second cycle, beside the needs reads on theirs:
the wait of every listed stopped session, the wait of each shown need's raiser
under the tree that owns the need, and the mode of a stopped session whose
wait came back `armed: false` with no harness hold. A pure module,
`waits.ts`, turns the harness mark and the two answers into one kind, mark
and line per session and one stop mark per need, every path that can't tell
keeping the harness mark. `needsBand` stays the one place that decides the
band, its order, "Turn ended" and the count, which waits never change. The
mark table grows "Waiting", "Unarmed", "Holding up" and "Not holding up" on
existing colours, and the gold and danger lints learn which marks may wear
them.

At the end of each cycle, each page forwards the marks it drew to the
desktop app's main process through a five-function preload. A state machine
there, the one place with app-wide memory and the system's focus, decides
which need became stopped-on, holds back needs already stopped-on at start,
groups a burst into one notification, raises it only while no bunki window
has focus, stops for good on a refusal, and on a click brings the right
window forward and selects the raiser. bunki-core's only part in it is a
stripped copy of each need's text.

Together they give each stopped session a line by kind and name, tell a
fault from the person's turn only where the mode read says so, mark the need
that holds work up, keep the one count unchanged, and notify once per stop on
a need of the person's, without a read that can't tell ever counting as an
answer.

## Solution Architecture

### Overview

Three processes each take one part. bunki-core runs the koto reads, bounds
them and maps koto's answers to closed statuses. The page decides what each
session and need reads as, and draws it. The desktop app's main process holds
the notification rule, the one rule that spans windows and the person's
focus. No part re-derives what another decided: the page draws from
bunki-core's statuses, and the main process notifies from the marks the page
drew.

### Components

**bunki-core**

- `core/internal/kotorun`: `HarnessID` and `HarnessIDFor`, `SessionName` and
  `NewSessionName`, `ErrNoHarness`, and the runners `WaitByHarness`,
  `WaitByName` and `Mode`, each from `RootDir` with `MaxAnswer`, the
  existing environment rule and `Timeout`.
- `core/internal/waits` (new): `Read` maps a wait run to `bunki.wait/v1`
  (`ok`, `unconfirmed`, `unreadable`, `update_koto`), checks the answer's
  shape, escapes koto's strings through `shown`, and marks each `session`
  item's names with the listed task they map to through
  `kotorun.AnchorSessions`. `ReadMode` maps a mode run to `bunki.mode/v1`
  (`interactive`, `not_interactive`, `unreadable`).
- `core/internal/needs`: the parse that builds each need's `raised_by` also
  builds its `SessionName` (the only caller of `NewSessionName`), and each
  need gains `notify_text`: the question with control, bidirectional and
  invisible characters removed, cut at 100 characters.
- `core/internal/api/raisers.go` (new): the raiser-name map. On each ok
  needs answer, the needs route records, under the top's task id, every
  raiser name with the time; `Lookup(top, name)` returns the stored
  `SessionName` while it was named in the last 20 seconds. A failed needs
  read records nothing, and nothing in the map is ever shown.
- `core/internal/api/waits.go` (new): `GET /api/tasks/{id}/wait`, `GET
  /api/tasks/{top}/raisers/{name}/wait` and `GET /api/tasks/{id}/mode`, with
  `waitReads` (`WaitSlots = 4`) and `modeReads` (`ModeSlots = 2`) as two more
  `sharedReads` beside `needReads`, single-flight by session id or by top and
  name, 503 at once when full, panic recovery and the shutdown stop.
- Schemas: `schema/bunki.wait.v1.json` and `schema/bunki.mode.v1.json`
  (new), and `notify_text` in `schema/bunki.needs.v1.json`, generated by
  `schemagen`.
- Guards: `readonlycheck` gains the two validated types, the three exact
  shapes, the longest-match `exactShapeOf`, a rule that `NewSessionName` is
  called only from `core/internal/needs`, and their plants. The strace
  sentinel's `kotoShapes` gains the three shapes, and its run exercises them.
  The fake koto answers `wait show` from `wait.*` files or a
  `wait-at/<value>/` folder, and `mode get` from `mode.*` or
  `mode-at/<value>/`, and logs start and end times to `koto-calls.log` so a
  test can count reads in flight. `wordcheck` gets the new wire names.

**Page**

- `ui/src/api.ts`: `getWait(id)`, `getRaiserWait(top, name)`, `getMode(id)`
  and the documents' types.
- `ui/src/poller.ts` (from `needsPoll.ts`): a keyed poller, one class, used
  three times: needs (2 in flight, as now), waits (4) and modes (2), each on
  the 5-second cycle with one retry 1 second after a 503, newcomers first,
  and an answer that stands at most 10 seconds.
- `ui/src/waits.ts` (new): `sessionWait`, `needStop`, `unarmedHidden`,
  `needText`, `waitTargets` (which sessions and raisers to read, as Decision
  2 sets), `cutLine`, the words, and `notifyBatch`.
- `ui/src/lineage.ts`: `needsBand(arranged, needs, waits, raiserAnswers)`
  adds the stop marks, the new order and the narrowed "Turn ended".
- `ui/src/Mark.tsx`: `DisplayMark`, two new rows, the `stopMarks` table and
  `StopMark`.
- `ui/src/TaskList.tsx`, `SessionTree.tsx`, `Conversation.tsx`, `Band.tsx`,
  `Home.tsx` and `NeedItem.tsx`: lines, marks, the collapsed node's unarmed
  count, the selected session's full list, the stop marks and "Notifications are off".
- `ui/src/App.tsx`: the rail memo `{arranged, waits, band}`, the pollers,
  and an optional `bridge` prop (injected as `workspace` is) that sends
  `observe` and `listed` and takes `onSelect` and `onNotificationsOff`. With
  no bridge, as in a plain browser tab, the page works as now and nothing
  notifies.
- `ui/scripts/css.mjs` and `contrast.json`: the gold and danger classes, the
  mark-class rule, the new pairs and their plants.

**Desktop**

- `desktop/src/preload/bridge.ts` (new): the sandboxed preload, exposing
  only `observe`, `listed`, `onSelect`, `notificationsOff` and
  `onNotificationsOff`.
- `desktop/src/shared/notify.ts` (new): the pure state machine, with
  notifier, focus and clock injected.
- `desktop/src/main/notifier.ts` (new): the one `new Notification`, the
  refusal rule, and the click.
- `desktop/src/main/window.ts`: the preload on bunki-core windows only, and
  `backgroundThrottling: false` so the page keeps its pace without focus.
- `desktop/src/main/main.ts`: the IPC handlers with their sender, origin and
  shape checks, the rate limit, and selection on click.

### Key Interfaces

`GET /api/tasks/{id}/wait` and `GET /api/tasks/{top}/raisers/{name}/wait`
answer `bunki.wait/v1`:

```json
{"status": "ok", "armed": true, "reason": "task",
 "wait": {"recorded_at": "2026-12-17T20:40:00Z", "activity_hook": "seen",
          "items": [{"kind": "checks", "checks": ["build", "lint"],
                     "met": "unknown"},
                    {"kind": "session", "sessions": [{"name": "anchor-1f2e",
                     "task": "9c1d"}], "met": false}],
          "ended_at": null},
 "needs": [{"identity": "1f2e/000000000007", "need_kind": "ask",
            "blocking": true}],
 "session": "work-x"}
```

`status` is `ok`, `unconfirmed`, `unreadable` or `update_koto`, and every
field but `status` is present only on `ok`. A session that isn't stopped
answers `{"status": "not_stopped"}` without running koto. An id that isn't
listed is 404; on the raiser route, so is a name the top's needs reads
didn't return in the last 20 seconds.

`GET /api/tasks/{id}/mode` answers `bunki.mode/v1`: `{"status":
"interactive" | "not_interactive" | "unreadable"}`, or `{"status":
"not_asked"}` without running koto when the session isn't stopped or is held
by the harness.

`bunki.needs/v1` items gain `notify_text`, and their `raised_by` stays as it
is; the page passes `raised_by.name` back as the raiser route's `{name}`.

The page's poller targets are keys: `wait:<task id>`, `raiser:<top
id>:<name>` and `mode:<task id>`.

The preload's messages:

```ts
observe({v: 1, needs: [{identity, mark: "stopped_on" | "moved_past",
  readAt, raiser, raiserTask?, ageSeconds, title, body, select}]})
listed(ids: string[])
onSelect((id: string) => void)
notificationsOff(): Promise<boolean>
onNotificationsOff(() => void)
```

The main process takes a window's root from its own record, never from a
message.

### Data Flow

```
page timer (5 s)
  -> GET /api/tasks                    marks, holds, dialog_needs
  -> GET /api/tasks/{top}/needs        2 in flight; core records raiser names
  -> waitTargets
     -> GET /api/tasks/{id}/wait                 wait poller, 4 in flight in all
        -> koto wait show --harness-session <id> --format v1
     -> GET /api/tasks/{top}/raisers/{name}/wait same wait poller and WaitSlots
        -> koto wait show <name> --format v1     (name from core's map)
     -> GET /api/tasks/{id}/mode                 2 in flight, core ModeSlots
        -> koto session mode get <id>            (after armed: false only)
  -> sessionWait, needStop -> needsBand -> rail, header, band, home
  -> notifyBatch -> preload observe(batch)
       -> main: checks -> notify.ts state machine
          -> transition? group 1 s -> focused? -> new Notification
          -> refused? off latch -> every window "Notifications are off"
          -> click -> bring window forward -> select(id) -> page show(id)
```

The design adds one piece of state that outlives a request in bunki-core
(the raiser-name map, authorization only), and the main process's memory of
needs and raisers, which lasts until bunki restarts. Nothing is written to
disk.

## Implementation Approach

### Phase 1: the koto reads in bunki-core

The value types, the three runners, `core/internal/waits` with every row of
both status tables, the guards (validated types, shapes, longest match,
constructor rule, plants, strace allow-list) and the fake koto's `wait` and
`mode` files. Nothing calls them yet, so it lands without changing the
window.

Deliverables:
- `core/internal/kotorun` types and runners
- `core/internal/waits`
- `core/tools/readonlycheck` shapes, rule and plants; `kotoShapes` in the
  sentinel; `core/tools/fakeniwa` wait and mode files
- CLAUDE.md's account of the koto shapes, which each later phase extends
  with what it adds

### Phase 2: the routes and the raiser map

The three routes, the slots, single-flight, the raiser-name map fed by the
needs route, `notify_text` on needs, the schemas and fixture tests for each
route's refusals (not listed, not stopped, held, unknown raiser name, busy).

Deliverables:
- `core/internal/api/waits.go`, `raisers.go`, the needs route's recording
- `schema/bunki.wait.v1.json`, `schema/bunki.mode.v1.json`, `notify_text`
- `core/tools/wordcheck`'s list of wire names

### Phase 3: the page model

The keyed poller, `waits.ts` with unit tests for every kind, line, cut,
time form, stop mark, target rule and batch, and `needsBand`'s new order and
"Turn ended" rule. No drawing changes yet.

Deliverables:
- `ui/src/poller.ts`, `ui/src/waits.ts`, `ui/src/lineage.ts`

### Phase 4: the marks and the views

`Mark.tsx`'s rows and stop marks, the visual design's four symbols and
legend, the views, the lint and contrast changes with their plants, words
and accessibility, and rendered tests for each acceptance criterion the page
owns.

Deliverables:
- `ui/src/Mark.tsx`, `TaskList.tsx`, `SessionTree.tsx`, `Conversation.tsx`,
  `Band.tsx`, `Home.tsx`, `NeedItem.tsx`, `styles.css`
- `ui/scripts/css.mjs`, `contrast.json`, the visual design's symbols

### Phase 5: the notification

The preload, the state machine and its tests, the adapter, the IPC handlers
in `main.ts`, `backgroundThrottling: false`, the page's bridge prop and "Notifications are off",
the shared batch fixture, and the notification lint's allow-list with its
plants. CLAUDE.md and the window-needs design trade "nothing notifies outside
the window" for "exactly one notification, raised by the main process".

Deliverables:
- `desktop/src/preload/bridge.ts`, `desktop/src/shared/notify.ts`,
  `desktop/src/main/notifier.ts`, `main.ts`, `window.ts`
- `desktop/test/notify.test.mjs`, `notifications.test.mjs`, a preload-shape
  test

### Phase 6: end to end

The scripted session sets waits through the fake koto, stops on a need,
clears a wait, makes reads fail and comes back. `TestPromptness` adds a
wait's appearance and departure within 10 seconds, and a load run with 20
trees, 40 stopped sessions and 0.5-second reads checks the bounds in
`koto-calls.log` (AC26). A walk against a released koto records the real
reads' times.

Phases 1 and 2 need only koto's documented answer shapes, which the fake
koto stands in for. Phase 3 needs Phase 2's documents. Phase 5 needs Phase
3's batch. A koto with the wait read must be released before the window can
show waits on a real store; until then every stopped session reads "Update
koto to read it."

## Security Considerations

**What bunki-core runs.** The design adds three koto argument shapes and no
other program, file write or connection. All three only read: koto's
`session mode get` writes its caller record only when a `--caller-*` flag is
passed, and the exact shape ends at the id, so a flag can't be added
without failing `readonlycheck`, and the strace sentinel fails a run that
uses any other shape. The environment rule (local backend, no other
`KOTO_SESSION_` variable), the 3-second cut and the process-group kill are
the existing ones.

**koto's answers are untrusted input.** Item targets, check names, notes,
session names and need text are written by agent sessions. A value reaches
koto's arguments only as a validated type: a harness id that passes koto's
own token rule and starts with a letter or digit, or a session name that passes koto's name grammar (starting
with a letter, so it can't read as a flag) and was parsed from koto's own
needs answer for that tree within the last 20 seconds. The raiser route
looks the request's name up and passes the stored value, so a page can name
only a raiser koto itself just returned. Answers are capped at 1 MiB,
checked for shape and mapped to a closed status; every string goes through
`shown` (control, bidirectional and invisible characters escaped) and the
page renders it as text, never as markup.

A raiser name can name any session in this host's koto store, inside the
workspace or not, since koto records who raised a need and bunki reads it
from `/` on the local backend. The store is the person's own, the read only
reads, and the page takes from a by-name answer only the `blocking` flag of
the needs it already shows, whether the session's wait is in effect, and
whether that wait names one of those needs. So a raiser elsewhere costs one
read and shows nothing of that session but whether it stopped on the need.

**Load.** The new reads run in slots of their own (4 wait, 2 mode), answer
503 at once when full, and are reached only with the per-start credential,
as every `/api/` route is. A page asking too often gets 503s, not more koto
processes. The raiser-name map is bounded by the needs answers' own items
and expires names after 20 seconds. The page reads needs less often when a
pass over the trees takes long: a needs cycle lasts four times its reads, from
5 to 7 seconds, while waits and modes stay on 5.

**The preload.** The desktop app gains its first preload and IPC: five
functions, on bunki-core's windows only, with no `ipcRenderer` and no
generic send, and a test that fails on any added key. A page that ran
hostile script could call them. The main process takes a window's root from
its own record, drops a message from any frame but a tracked window's main
frame at bunki-core's origin, checks a closed shape and lengths, takes one
batch a second per window, ignores observations older than 10 seconds,
strips and cuts title and body again, takes out `<`, `>` and `&` so a
Linux notification server can't render them as markup, and selects only an
id in that window's latest listing. At worst such a page could raise a
deduplicated notification, at most one every 30 seconds app-wide, with
chosen plain text of 100 characters and no actions; it already
holds the start credential, which lets it start sessions, so this adds
little. The notification is a main-process `Notification`, so the web
permission handler still denies every permission but the clipboard write.

**Need text outside the window.** A notification shows up to 100
characters of a need's question on the system's notification surface,
which can include the lock screen, depending on the system's settings. The
text is written by an agent and could hold a path or a secret it read, or
be worded to look like a request from bunki itself; the title is always the
raiser's session name and the body starts with the need's kind word, so it
reads as a session's question. Showing the text is residual: the
requirements ask for it, and bunki doesn't control the system's lock-screen
setting or notification history. A setting that shows only that a session
needs the person, without the text, would remove it; that is a requirements
change and is left to the requirements' owner. bunki itself sends nothing
off the machine, though a system that mirrors notifications to another
device would carry the text with it; the raiser-name map and the main
process's memory of needs are in memory only and go when bunki stops.

**Dependencies.** None are added. koto is found as today, on the absolute
entries of the search path, and the Electron APIs used ship with the
runtime bunki already packages.

## Consequences

### Positive

- Each stopped session says what it waits for, by kind and name, and only
  the sessions that want something from the person wear gold.
- A non-interactive session stopped on nothing reads as a fault, and an
  interactive one never does.
- The need that holds work up is marked and listed first, and the one count
  still means what is asked of the person.
- A read that can't tell is said per session or per need, and it never
  counts as an answer, a fault or a reason to notify.
- Every rule is a pure function on the page or in the main process, so the
  acceptance criteria run against fakes without a desktop.
- The new guard rules (longest match, a constructor called from one package)
  make the next koto shape a small, checked change.

### Negative

- More koto processes: up to one wait read per stopped session and shown
  raiser, and one mode read per unarmed stop, every cycle, each scanning
  koto's store.
- Rail rows grow a second line, so a rail with many stopped sessions is
  taller.
- bunki-core keeps a small map of raiser names per tree, its first state
  that outlives a request for reads.
- The desktop app gains its first preload and IPC, and windows run without
  background throttling, costing some battery while bunki sits behind other
  windows.
- On Linux and macOS a refusal can arrive silently; bunki then keeps
  sending and never shows "Notifications are off". Whether the unsigned
  macOS build can post notifications at all is unverified.
- "Same cycle" is read as a 1-second window across all windows, not one
  page's 5-second cycle, so two stops a few seconds apart give two
  notifications.
- The app-wide limit of one notification every 30 seconds can hold a
  notification back up to 30 seconds after an earlier one.
- A plain browser tab on bunki-core's page gets the marks but never
  notifies.
- Two busy windows on different workspaces share the 4 wait slots; their
  slowest sessions then read can't tell until the load falls.
- Until a koto with the wait read is released, every stopped session reads
  "Update koto to read it.", and until v0.56.0 no stop reads "Unarmed".
- The danger colour now means a fault as well as an error.

### Mitigations

- Separate slots, single-flight, the 3-second cut and the 503 at once keep
  the extra reads off the list, conversation, steps and needs reads; the load
  run in Phase 6 checks the bounds, and the walk records real read times.
- The raiser map only authorizes reads, expires names after 20 seconds, and
  is never shown, so it can't stand in for a failed read.
- The preload exposes five functions to bunki-core windows only, every
  message is checked against the sender's own window record, and a test
  fails on any added key.
- The adapter counts every refusal Electron does report, and the release
  walk checks a real notification on each platform.
- The visual design's legend says what the triangle and the danger colour
  mean.
