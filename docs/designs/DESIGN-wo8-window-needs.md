---
schema: design/v1
status: Draft
problem: |
  The band and its count are worked out on the page from session marks alone.
  To list the needs open in each session tree, bunki-core has to run a third
  koto command per top session, map koto's answer to the page, tell a store it
  can't read from a session with no records, cover a top session's later koto
  records, merge a question dialog with the need it asks, and keep 20 trees
  inside the 5-second cycle without crowding the reads the page already makes.
upstream: docs/prds/PRD-wo8-window-needs.md
---

# DESIGN: the window shows every open need per session tree

## Status

Draft

## Context and Problem Statement

The rail's band and the home view are built in the page by `arrange` in
`ui/src/lineage.ts`. `waitsOnPerson` picks sessions from the task list: every
Waiting on you session, and a session at its turn with no listed session above
it. The band is flat and newest first, its count is the number of entries
(`Band.tsx`), and the home view's line "N working · M waiting on you" counts
the same list. Nothing in bunki-core reads what a session asked of the person;
the only koto command it runs is `koto session list [--steps] --execution-dir
<folder>` for the step line, through `core/internal/kotorun`.

The requirements change the band's unit from a session to an item. An item is
either a need, which is an entry of koto's scoped read whose `waiting_on` is
`person:owner` and whose `kind` is `open` or `carried`, of any `need_kind`, or
a harness wait, which is a session showing the Waiting on you mark. Items
group under the tree they belong to. A tree is a listed session with no listed
session above it in the rail, plus everything below it (gone sessions are
never trees). The band's one count is the number of items, and the home view
mirrors the band. A session at its turn adds no item. A top session at its
turn with no item shows, uncounted, in a "Turn ended" part below the trees.

Six technical problems follow.

**A new koto read.** For each tree, bunki-core runs `koto decisions open
--person owner --at <top session's anchor> --format v1` and only that, never
a listing across the workspace or the machine. A harness session id `ID` is
the anchor `anchor-<ID>` in koto. The page doesn't know a session's harness
id (a task's `id` is niwa's dispatch id), so bunki-core builds the anchor.
That read has to pass the read-only check, the strace sentinel and the fake
koto, like the two shapes kotorun runs now. It runs on the local backend
only, so a need from another machine is never shown, as the requirements ask.

**Telling failure from nothing.** On koto 0.54.2 an unreadable store and a
session koto has never heard of give the same exit-2 refusal, `invalid_decision`
on field `at`. The requirements say a top session that never wrote to koto
shows no needs and no error, a store that can't be read shows "This session's
needs can't be read.", and a koto that can't tell the two apart shows the
same line plus "Update koto to read them." koto's read has to give a distinct
answer for each, from koto's answer alone; bunki-core mustn't look at koto's
files.

**A top session's later records.** When koto closes or moves an anchor it
continues the family as `anchor-<ID>-s2`, `-s3` and so on. The scoped read at
`anchor-<ID>` doesn't reach those, and no read-only command names the live
member. The requirements ask that needs raised there show under the tree,
each once.

**A question dialog that asks a need.** A koto change being built alongside
this one gives every open need a tag, `[need <identity>]`, which a session
puts into the text of a question dialog that asks that need. The requirements
ask that such a dialog show once, as the need, and count once. bunki knows a
session is held on a question dialog from the harness's status record, which
carries no text; the dialog's text is in the session's own record, as the
input of its last `AskUserQuestion` tool call.

**Cost.** Each scoped read scans koto's whole local store: about 40 ms at 100
sessions, under 5 seconds at 1,000 in koto's own tests. The window reads
every tree each 5-second cycle. With 20 trees, the requirements ask that a
change still shows within 10 seconds, at most 2 koto needs reads run at once,
each cut at 3 seconds, and the task list and conversation reads keep
answering within the page's 4-second timeout. The step line already holds 2
koto slots of its own.

**Holding and failing per tree.** Until every tree has answered or failed
once, the band shows "Reading needs..." and no count. A tree whose read fails
keeps its heading and harness waits, shows the can't-be-read line, stays in
the band even with nothing else, and makes the count end "· some can't be
read". A read from an earlier cycle never stands in for a failed one.

The page's text rules stay: koto's text and choice labels are plain text,
with control, bidirectional and invisible format characters escaped and a cut
at 2,000 characters, as the permission card does. Choices are list text, not
controls; nothing settles a need. Every word says "session", and nothing
notifies outside the window.

## Decision Drivers

- **Records only.** No item comes from conversation prose, a closing line, a
  name or a mark other than Waiting on you. The dialog's text is read only for
  koto's tag, never as a question.
- **koto stays apart.** Any koto change is a general read any program can
  use, and nothing in koto names bunki.
- **One error shape for koto reads.** The koto change under way for declared
  waits refuses with `{"v":1,"error":{"code":...}}`, exit 1 for
  `unknown_session` or `no_anchor` and exit 3 for `store_unreadable`. The
  needs read should refuse the same way, so a reader handles both reads one
  way.
- **The read-only guard holds.** bunki-core runs no program but niwa and
  koto, each in exact shapes the read-only check, the strace sentinel and
  their self-tests pin. A new shape has one validated variable value.
- **No crowding.** Needs reads mustn't take the step line's slots or push the
  task list and conversation reads past the page's 4-second timeout.
- **A failure is never empty.** A failed, timed-out, refused or
  out-of-shape read is reported as such for its tree; nothing cached stands
  in for it.
- **Fit the page's existing pieces.** The band, the home view, the
  permission card, the hand-off notice, the mark table and the text escaping
  exist; reuse them, and keep the rail's tree and role grouping as they are.
- **Room for later work.** Settling a need in the window and showing what a
  session waits for come next. Items keyed by koto's identity and choices
  drawn where controls would go keep that room without building it.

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
