---
schema: design/v1
status: Draft
problem: |
  bunki-core can tell from files when a session's turn ends, but not when koto's
  answer about a question, a wait, a mode or a workflow step would be different.
  koto writes those records in several places and through several functions, some
  of them without touching a session's log, and says nowhere that it did. So
  bunki-core runs koto every 5 seconds for each tree and each open conversation,
  and has no way to tell a quiet store from one it has stopped seeing.
upstream: docs/prds/PRD-bunki-window-signals.md
---

# DESIGN: Changes that reach bunki's window when they happen

## Status

Draft

## Context and Problem Statement

The design of the window's record (`docs/designs/DESIGN-bunki-window-store.md`,
which this one builds on) gives bunki-core one loop, `core/internal/watch`, that
looks at files four times a second and starts niwa or koto only when a file it
depends on has moved. It leaves two things on a timer, because it found nothing
cheap to look at: the questions of each tree of sessions, and the workflow steps
of each open conversation, both asked for every 5 seconds. Waits and modes it
follows by looking at two context values and one log in koto's store. koto
publishes where those are (`docs/STABILITY.md`) and promises nothing about
whether a changed answer moves them. That design names the way out itself: when
koto can say that questions or steps changed, that sign takes the timer's place
and nothing else moves.

So the technical problem is a sign, in three programs.

**In koto**, no one function sees every change. A transition and a wait pass
through the log append of `LocalBackend`, but a question is written by the
decision store (`src/decisions/store.rs`) with files of its own, and a mode by
`src/session/mode.rs`, neither of which appends to a log. Removing, renaming,
replacing and pruning sessions each touch the store their own way, two commands
append to a log directly, and closing an anchor writes through a staging store in
another folder. One command often makes several of these writes, and a reader
woken by the first would read an answer that the last one changes again. Every
koto process does end in one place, `koto::exit::exit`, which runs registered
hooks, and koto already has a file made for "look again", the wake file of
`src/engine/wake_signal.rs`, which this design can learn from.

**In niwa**, `niwa mode set` replaces the session's published state file and
returns. koto learns of the new mode only when niwa next asks koto its mode
question and passes the new values along. Until then koto, which bunki asks,
gives the old mode.

**In bunki**, following a sign is cheap. Knowing that the sign itself has
stopped isn't. A session may run an older koto than the one bunki found, and that
koto changes the store in silence, with a clean exit.

What this design has to meet, in the requirements' own substance:

- A question raised for the person, passed up to them, answered, settled,
  withdrawn or passed on, a wait declared, cleared or ended, a mode set, and a
  workflow started or moved in an open conversation's folder each show within 2
  seconds of the command returning. That holds with koto answering a read within
  1 second and up to 20 trees shown. With a slower koto the bound is 1 second
  plus the reads the change needs. A change whose sign names nothing bunki can
  place takes 5 seconds plus the time to read every tree, two at a time.
- What turns because a moment passes (a lease's end, 15 minutes without the
  person, a wait's clock time) turns within 2 seconds of it and starts no koto.
- Nothing changing means no koto and no niwa started to look for any of these.
  What stays is a slow check of everything shown, 30 minutes after the last full
  read, and a read at a first showing, a Refresh, a failure's retry, a start, a
  wake from sleep and a loss of place in the sign.
- At most two reads of a kind run at once, four for waits. Changes close
  together are read once, and one that lands during a read gets another read.
- When bunki can't hear, it knows within 5 seconds for a koto too old to announce
  and for a sign it can't read or koto can't write, and 10 seconds after a read
  shows a change nobody announced. One line in the window says so, the band's
  heading says "may be old", each thing is read once a minute, and recovery takes
  5 seconds once the cause is gone. For the third cause the line stays until 30
  minutes have passed with no such change.
- koto's part is written for any reader. It carries no text of a question or an
  answer, never changes a command's result, and waits on nobody.
- The words, order, count and notifications of the window don't change.

## Decision Drivers

- **A sign after the last write, never before.** A sign that can be seen before
  the answer has changed makes bunki read the old answer and then stay quiet.
- **One place to look.** The looks of an idle bunki-core together stay under 1%
  of a processor core with 50 sessions, and the record's own looks use some of
  that already. A sign for each session would add stats with every session.
- **A lost sign has to cost time, not truth.** A sign only ever makes bunki ask
  koto. Nothing on the page is taken from it.
- **Few koto processes on a slow store.** One read of a tree's questions can take
  seconds, so the sign has to say enough to pick the tree.
- **A promise koto would make to anyone.** The ask is judged by koto's
  maintainers on its own merit, and koto writes only inside its own store.
- **bunki's guards.** bunki-core only reads koto's and niwa's folders, uses no
  module outside the standard library, opens files through `fsread`, and runs koto
  in a closed set of command shapes.
- **What's planned stands.** The record's loop, queues, slots and store are used
  as designed. This feature changes what sets a read off.
- **Changes land one repository at a time.** bunki has to work with an old and a
  new koto and niwa at every point.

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
