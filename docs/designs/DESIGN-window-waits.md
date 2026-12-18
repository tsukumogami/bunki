---
schema: design/v1
status: Draft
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
---

# DESIGN: the window shows what each stopped session waits for

## Status

Draft

## Context and Problem Statement

The requirements this design answers live in a private tracker. They're
restated here as this design needs them, under the numbers that document
gives them (R1 to R28), so the design stands on its own. "window-needs R*n*"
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
`source`, `recorded_at`, `activity_hook` (`seen` or `unseen`), `items`, and
`ended_at` and `ended_reason` once it's over. Each item has a `kind` (one of
`checks`, `session`, `need`, `event`, `time`, `task`, `next-instruction`, or
a kind a later koto adds), its target fields (`checks` and `ref`; `sessions`;
`needs`; `event`; `at`; `task`), an optional `signal`, and `met`: `true`,
`false` or `"unknown"`. `needs` lists every open typed need the session
raised, each with `identity`, `need_kind`, `blocking` and `dialog_tag`; a
need is `blocking` exactly while the wait in effect names it. A read that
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
tagged with a need reads that need's line (R3). A selected session's header
lists every item, unmet first, met ones with " (done)", then "Recorded 5m"
(R4). The mark follows the wait (R5): a `need` lead reads "Waiting on you",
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
`blocking: true` and the raiser, when listed, is stopped; "Not holding up"
when the read can tell, it isn't stopped-on, and a listed raiser is Working
or stopped; and no mark, with " · can't tell if it's stopped on this" on its
raiser line, otherwise (R10). Both marks are gold, each a shape of its own.
Within a tree: harness waits, stopped-on needs, moved-past needs, unmarked
needs, each group oldest first (R11). The mark follows the raiser's wait and
harness mark (R12). A tagged dialog is its need, once, with the need's mark
(R13). A need's mark comes from its raiser's read in the tree it's shown
under, never from a read made for another tree (R14).

**One notification.** bunki sends a desktop notification when a need becomes
stopped-on while none of bunki's windows has the system's focus (R15).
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
  session or need only. Nothing cached stands in for a failed read.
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
