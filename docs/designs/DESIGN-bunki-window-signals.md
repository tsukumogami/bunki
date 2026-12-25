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

The design of the window's record (tsukumogami/bunki#300, which this
one builds on) gives bunki-core one loop, `core/internal/watch`, that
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

### Decision 1: How koto leaves a sign that an answer changed

Delegated to /decision.

The sign has to come after a command's last write, cost a reader one stat
however many sessions there are, and say enough to read one tree, one session or
one folder. koto has a precedent, the wake file: opaque lines, one `O_APPEND`
write each, cut in place at a cap, never a reason for a command to fail.

Key assumptions:

- One short append isn't interleaved with another on a local file system. Where
  it is, a torn line reads as "anything may have changed", so it costs reads.
- koto's local links between sessions are the ones its own tree read uses. Where
  they can't be followed, the line says it's incomplete.
- koto's maintainers accept the ask. This rests on reading koto's source; nothing
  was built.

#### Chosen: one appended file for the store

`<sessions dir>/.changes.jsonl` gets one JSON line from each command that changed
something. Every write that may change an answer notes the session and the kind of
change in memory. A hook at the process's end writes the line. A command about to
start a gate's or an action's program, or to push to a bucket, sends what it has
first, so a gate that runs for minutes doesn't hold back a step already taken. The
last line repeats all the process's marks.

A line names each changed session, its kinds, every anchor that holds it, the
anchors above those for a question or a session, and its execution folder. A
question's raiser is usually a workflow session bunki has never heard of, so a
name alone would nearly always mean reading every tree. The anchors make it one.
A line that couldn't name everything says `more`.

The file is cut in place at 1 MiB with no lock, and the first line of a file
always says `more`. `koto session dir --json` says that this koto announces, in
what version, and where. Key Interfaces holds the format, the reader's rule and
the promise.

#### Alternatives Considered

**One file per session, plus one for the store**: as the wake file does.
Rejected because a reader needs a stat for each session, and the store's file
would have to name raisers nobody knows anyway, so that file alone does the work.

**A promise that existing files move**: no new file, and a killed process is
covered too. Rejected because the files are spread over every session of a tree, a
new session can't be known from them, and the promise would freeze how koto lays
out decisions and modes.

**A counter file replaced at each change**: the smallest sign, with nothing to
cut. Rejected because it doesn't say what changed, so every change reads every
tree, and counting without loss needs a lock.

**A socket or a system notification**: the soonest. Rejected because it's lost on
whoever isn't running at that moment, and koto would depend on its listeners.

**A line at every write, with a closing one**: it covers a killed process.
Rejected because most lines would come before the command's last write, and each
would make a reader read an answer about to change.

### Decision 2: How bunki-core follows the sign and chooses its reads

Resolved inline.

The loop looks at files every 250 ms and owns the queues and slots for koto. It
has to turn a line into the fewest reads, at once, on a store where one tree's
questions can take seconds and where most of what koto announces belongs to other
workspaces.

Key assumptions:

- An anchor's name gives the harness session's id, as bunki relies on today.
- A line without `more` names every tree whose answer can hold the change. koto
  is asked to promise that.

#### Chosen: a look each tick, a table from line to reads, one pending flag per read

Each tick stats the file. When it moved, the new lines go through a fixed table
(Key Interfaces) that marks reads as due. A due read starts when a slot is free.
One that becomes due while it runs is run once more. Trees a line names go to the
front.

There are three outcomes for a name. One that bunki shows marks its own reads. One
whose anchors are given and all belong to trees bunki doesn't show marks
nothing: that's another workspace's work, and it would otherwise make a busy
computer cost what the timers did. One with no anchor, or a line with `more`,
marks every shown thing of that kind, at most once every 5 seconds for each tree
and folder.

Marking twice is the same as marking once, so a burst costs what one change does.

#### Alternatives Considered

**Read everything shown at every line**: no table to keep. Rejected because any
koto command in any workspace would start a read of up to 20 trees.

**Wait a moment before reading, to gather lines**: fewer reads in a burst.
Rejected because it takes part of the two seconds from every single change, while
the pending flag gathers for nothing whenever a read is running.

**Ask koto for one read that answers for several trees**: one process in place of
twenty. Rejected for now because the anchors bring the common case to one tree,
and it's one more promise to ask for. The measuring step says whether to ask.

**Treat a line about unknown anchors as unplaceable**: safer if koto's naming is
wrong. Rejected because it's the common line on a computer with several
workspaces, and the slow check covers a wrong one.

### Decision 3: How bunki-core knows it can't hear, and what it does then

Resolved inline.

Silence is right for a quiet store and wrong for a deaf bunki. Three things make
it deaf: a koto that doesn't announce, a file that can't be read or written, and
an older koto used inside some session.

Key assumptions:

- `koto session dir --json` answers the first for certain. Without the field, an
  old koto can't be told from a quiet store.
- An older koto still moves the files the record's design looks at for waits and
  modes, and a workflow's log. Where it doesn't, only the slow check finds it.

#### Chosen: ask koto once, check the file, compare answers with what was announced

bunki-core runs that command at start and when the koto on the search path is
another file, which it checks every fourth second. Each look at the sign's file
checks from its stat that it's a regular file, owned by this person and with
owner's read and write permission.

For the third, every answer that differs from the last one for another reason than
time is held for 10 seconds against the lines that came. A line that marked that
read explains it. If none did, some koto changed the store in silence.

To find such a change sooner than the slow check would, the record's looks at the
wait and mode files stay, and the log of each workflow shown in a step line gains
one. A moved file that no line explains within 10 seconds sets off one read, at
most once a minute for each thing. The answer is judged, never the moved file, so
a file rewritten with nothing changed raises no alarm.

While it can't hear, bunki-core reads each thing shown once a minute, says so in
the record, and still follows lines that come. Everything is read again 30 minutes
after the last full read in any case.

#### Alternatives Considered

**A line koto writes regularly to show it's alive**: silence would then be proof.
Rejected because koto has no process that runs all the time.

**Read the version of the koto each session uses**: finds an older one before it
does harm. Rejected because bunki can't see another process's search path.

**Take a moved file with no line as proof**: quicker by one read. Rejected because
koto rewrites files without changing an answer, for bunki's own lease renewals
among others.

**Go back to the 5 second timers**: the freshest page with an old koto. Rejected
because all of today's asking would stay in place for good.

### Decision 4: How a mode set with niwa reaches koto

Resolved inline.

niwa doesn't know koto. A workspace may configure a command that answers niwa's
mode question (`session.answers.mode`). Where koto is used, that command passes
niwa's record to `koto session mode get`, which stores it. niwa asks when its
watcher or a removal needs the answer, which may be long after `niwa mode set`.

Key assumption: koto refuses a caller's values inside an agent session. niwa runs
answer commands with a small environment of its own, which carries no sign of one,
so a mode an agent sets with niwa gets through too.

#### Chosen: niwa asks its configured mode question once, right after recording

`niwa mode set` replaces the state file as today, lets go of its lock, asks the
configured command once under that command's own time limit, and returns. The
answer isn't used. A failure is one warning on stderr, and the exit code stays
that of the recorded change. With no command configured, nothing runs. niwa's
guide also promises that the state file is replaced whole at each change of mode.
koto then announces the mode it stored, so bunki follows one sign for modes too.

#### Alternatives Considered

**bunki watches niwa's state file and works the mode out itself**: needs no new
behaviour in niwa. Rejected because bunki asks koto first, and would have to merge
two records by koto's rules.

**bunki runs koto's mode read with niwa's values**: no wait for niwa. Rejected
because that read writes to koto's store, which bunki's guard refuses.

**niwa runs koto directly**: no configuration needed. Rejected because niwa would
depend on a tool its workspaces may not have.

### Decision 5: How the timers go away

Resolved inline.

The timers for questions and steps are what hides a mistake in the sign today.
They can go before, with or after the part that follows it.

Key assumption: the record's steps that move the reads into the loop are merged
first. This work changes the loop's queues, not the page's old pollers.

#### Chosen: follow the sign beside the timers, then remove them in one change

One pull request adds the follower and the table with the timers still running. A
test build counts each answer a timer found before the sign did, which should be
none. A later one takes the timers away and brings the slow asking, the slow check
and the window's line together, since each is only right with the others.

#### Alternatives Considered

**A setting that turns the sign on**: could be tried and turned back. Rejected
because both ways would need tests, and nobody would know when to remove it.

**Remove the timers with the first use of the sign**: one change less. Rejected
because it would be the first time the sign met real sessions, with nothing behind
it to show what it missed.

## Decision Outcome

**Chosen: one appended file in koto's store, followed by the loop that's already
planned, with a slow check and a spoken doubt behind it.**

### Summary

koto gains a module that collects what a command changed and writes it as one line
of `<sessions dir>/.changes.jsonl` when the command ends, and before it starts a
program that may run long. A line names the changed sessions, the kinds of change,
the anchors that hold them and the folder they work in. It never holds what a
question says. `koto session dir --json` tells a reader that this koto announces,
and where. niwa gains one call: after `niwa mode set` has recorded a mode, it asks
the workspace's mode command once, which hands the mode to koto.

bunki-core runs that koto command at start, takes the file's end as its place, and
reads everything it shows. From then on each 250 ms tick stats one file. New lines
go through a table to the few reads they call for, in the queues the record's
design has: two at a time for questions, steps and modes, four for waits. A line
about trees no window shows starts nothing. When the file was cut, replaced or
holds something bunki doesn't understand, it reads everything once and goes on.

Some answers turn by time alone: a lease that ends, 15 minutes without the person,
a wait's clock time. bunki-core works those out from the times in koto's last
answer, with no process, as the record's design does for modes.

It isn't hearing when koto doesn't have the field, when the file can't be read or
written, or when an answer changed and no line within 10 seconds explains it. Then
the window says that questions, waits and workflow steps may be out of date, the
heading of what waits on the person ends in "may be old", and each thing shown is
read once a minute. The first two end within 5 seconds of being put right, after
one read of everything. The third ends after 30 minutes with every change
explained. A read of everything 30 minutes after the last one runs in all cases.

### Rationale

Each part covers the weak side of another. The file is cheap to look at but can
lose a line, so nothing on the page is taken from it and the slow check stands
behind it. The names make a slow store bearable but could be wrong, so an answer
that changed without a matching line is taken as a sign of trouble. An older koto
gives no error, and comparing answers finds it with no knowledge of versions.

The price is a promise koto has to keep at every new write path, and up to 30
minutes for a change that nothing announced and nothing else gave away.

## Solution Architecture

### Overview

```text
koto command ── marks in memory ── writes ── last line ─┐
niwa mode set ── state file ── mode command ── koto ────┤
                                                        v
                                    <sessions dir>/.changes.jsonl
                                                        │ one stat a tick
bunki-core:  follower ── table ── due reads ── slots ── koto (reads)
                │                                          │
             hearing <── answers no line explains ─────────┤
                └────────────── record ── stream ── page <─┘
```

### Components

**koto** (paths from koto's root)

| Part | Does |
|------|------|
| `src/engine/changes.rs` (new) | collects marks, looks names up, writes lines, cuts the file |
| `src/main.rs`, `src/exit.rs` | the hook at the end, registered right after `flush_session_records` so it runs before it; a guard for a panic of the main thread |
| `src/engine/persistence.rs` | marks at each append, through a match with no catch-all, so a new event type has to choose |
| `src/decisions/store.rs`, `src/session/mode.rs`, `src/session/context.rs`, `src/cli/wait.rs` | marks for questions, modes, koto's own context keys and the wait's pointer |
| `src/session/` (local, cloud, prune, anchor) | marks for creating, renaming, replacing, removing, pulling and swapping in session folders |
| `src/action.rs`, `src/engine/background.rs` | send the line so far before starting a program |
| `session_dir_report` in `src/cli/mod.rs` | the `changes` field |
| a test over the source | lists the functions that write in the sessions directory, fails on one it doesn't know |

**niwa**: `internal/cli/mode.go` asks the configured mode question after
`UpdateSessionState`; the guide on session modes states the promise.

**bunki**

| Part | Does |
|------|------|
| `core/internal/kotorun` | one more command shape, `koto session dir --json`, and its answer's type |
| `core/internal/kotosigns` (new) | the follower: place, lines, faults. Pure but for `fsread`; starts nothing |
| `core/internal/watch/signs.go` (new) | the table, the index from koto's names to what's shown, the 5 second limit |
| `core/internal/watch/hearing.go` (new) | the three causes, the 10 second comparison, recovery, slow asking, slow check |
| `core/internal/watch/koto.go`, `looks.go` | due flags in place of the cycles; the look at a shown workflow's log |
| `core/internal/store`, `pagedata` | the `hearing` entry and its schema |
| `ui/src/Hearing.tsx` (new), `ui/src/Band.tsx` | the line; the heading's ending |
| `core/tools/readonlycheck`, the strace allow-list, the fake koto | the new shape and file; the fake announces |

### Key Interfaces

**The line.** A newline, one JSON object, a newline, in one write of at most 4096
bytes. The leading newline keeps a line cut short from swallowing the next.

```json
{"v":1,"id":"1767000000000000000.4242.0","changes":[{"session":"design-foo","kinds":["question"],"anchors":["anchor-1a2b"],"above":["anchor-9f8e"],"dir":"/work/project"}]}
```

- `id`: time, process and counter, so no two lines are alike.
- `anchors`: every anchor that holds the session; an anchor names itself; empty
  when none is found.
- `above`: for `question` and `session`, the anchors further up the dispatcher
  records. A dispatched session's question shows in its dispatcher's tree too.
- `dir`: the session's execution folder in the form `--execution-dir` compares,
  or null.
- `more`: true when the line doesn't name everything.

| Kind | Noted when |
|------|------------|
| `question` | a decision's record is written, pulled or repaired; names the session written to and the raiser |
| `wait` | a wait is recorded or ended, or its pointer written |
| `mode` | a mode file changes in more than a lease's end |
| `step` | a session moves, rewinds or is cancelled |
| `session` | one is created, renamed, replaced, removed, pruned, pulled, or changes place in a tree |
| `activity` | a session did something that ends a wait, if it had one; koto writes nothing of its own then |

**What koto promises.** Every command that ends by itself and changed an answer in
this store has added a line after its last change, and a read started after seeing
the line gives the new answer. Without `more`, a line names every tree whose
answer can hold the change. A line never changes a command's output or exit code,
and no command waits on a reader. Not promised: that an answer did change, that
lines are kept, or a line for a killed process, for a turn made by time alone, or
for an older koto on the same store. When a wait turns because another session or
question did, the line names that other one.

**Saying so.** `koto session dir --json` gains
`"changes":{"version":1,"path":"…/.changes.jsonl"}` and still writes nothing. In
every version the file stays appended and cut in place; only a line's fields
depend on `v`, and new fields don't raise it.

**The reader's rule.** The follower keeps the file's identity, size, times, its
place and the last line read there.

1. At start, take the end as the place, then read everything.
2. When the stat differs, check that the last line still stands before the place,
   then read on.
3. If the file is gone, is another one, is shorter, or that line isn't there, take
   the present end first, then read everything.
4. A line with `more`, one that isn't JSON, a `v` or kind that isn't known, and an
   end without a newline that's still so at the next look all mean that anything
   may have changed.
5. No file yet means nothing was announced yet. A link, a folder, or a file this
   person can't read and write is a fault, and so is no file in a folder that
   can't be written.

A look reads at most 256 KiB. More than that behind counts as a lost place.

**The table.**

| Kind | Reads marked, for what windows show |
|------|-------------------------------------|
| `question` | the needs of each tree whose top or members are in `anchors` or `above`; waits that name the question's session |
| `wait` | the wait of the stopped session an anchor names; the wait of a raiser with that session's name |
| `mode` | the mode of the session whose anchor family is named |
| `step` | the steps of each open conversation whose folder is `dir` or above it, or that shows that session; waits that name it; waits held under its anchors |
| `session` | all of the above |
| `activity` | waits held under its anchors, and raisers with that name; nothing when none is in effect |
| no anchor, `more`, not understood | everything shown of that kind, or of every kind, within the 5 second limit |

A new raiser's wait and a newly shown thing are read as today. Four rules that
rested on repeated reads change: a raiser may be read for as long as its question
is in the record; ages are worked out by the page; "may be old" comes from the
`hearing` entry and not from an answer's age; and a notification goes out for a
need that's new in the record, whichever read found it.
The record's own rule that opening a session reads its wait again after a minute
applies only while bunki can't hear.

**The entry.** `hearing`: `{state: "hearing" | "deaf", cause: "old_koto" | "place"
| "unannounced"}`. The first cause that holds, in that order, is the one given.
The page adds "Update koto to fix this." for the first and "A session may be
using an older koto." for the last.

### Data Flow

*A question.* A session raises one. koto writes the decision, the hook writes the
line. Within 250 ms the follower sees it, the table finds the tree and puts it
first, koto is asked, and the record commits a changed answer to every window.
With an answer inside a second that's under 2 seconds. If a read of that tree is
already running, the change waits for it to end and is read then.

*A deaf spell.* Someone puts an older koto in place. The next check of the search
path finds another file, `koto session dir --json` has no `changes` field, and the
entry turns to `old_koto`. The page shows the line and keeps what it had. Each
thing is read a minute after its last read. When a newer koto is back, bunki-core
takes the file's end, reads everything, and clears the entry when those reads have
answered.

*A sleep.* The loop sees the clock jump by more than 5 seconds and marks
everything once.

## Implementation Approach

Each step is a pull request in one repository. koto's and niwa's start with an
issue that a maintainer has to accept, and bunki's steps that need an ask wait for
that.

### Phase 1: Measure, and ask

Time koto's reads of needs, waits, modes and steps on a throwaway store of
realistic size, and count how often each kind of command writes. This confirms or
changes the 5 second limit, the cap and the need for a read of several trees.
Then file the asks.

Deliverables:
- the issue in koto (the file, the field, the promise) and the one in niwa

### Phase 2: koto announces

The collector, the writer and the `changes` field come first, then the marks by
group, then the test over the source. The field is added last, since it's the
promise.

Deliverables:
- `src/engine/changes.rs`, marks at each write path, the field
- `docs/STABILITY.md`, `docs/workspace-layout.md`

### Phase 3: niwa passes a mode on

Deliverables:
- `internal/cli/mode.go` and its tests, the guide's promise

### Phase 4: bunki follows the sign beside its timers

Needs the record's steps that move waits, modes, needs and steps into the loop.
It can be built against the fake koto before koto's release.

Deliverables:
- the new koto shape, `core/internal/kotosigns`, the table, the fake's
  announcements, guards and notes

### Phase 5: bunki notices when it can't hear

Deliverables:
- `hearing.go`, the entry and its schema, the page's line and the heading's
  ending, with the timers still running and the line not yet shown for a koto
  that never announced

### Phase 6: The timers go

Needs Phases 4 and 5, a koto release that announces, and the record's page steps.

Deliverables:
- due flags in place of the cycles, the slow asking and the slow check, the four
  rules that rested on repeats, the idle test and the benchmark
- the bounds amended in `docs/prds/PRD-window-needs.md` and
  `docs/prds/PRD-bunki-workflow-step-line.md`

### Phase 7: Try it with the released tools

Deliverables:
- the timed run with a real koto and niwa in a throwaway home

## Security Considerations

Everything here stays on one computer, inside one person's account. Nothing is
downloaded and no library is added. The new surfaces are a file that several
programs append to and bunki reads, and a command niwa runs sooner than before.

**Lines are untrusted text.** Any program of this person can append to the file,
an agent's included. bunki compares the names in a line with names it already
holds and does nothing else with them: none reaches the page, a log, a path or a
command's arguments. A line over 4096 bytes, one that isn't JSON and one with an
unknown kind only cause reads. A forged line can make bunki ask koto something it
would ask anyway, and can't change what the page shows.

**Too many lines.** A program that appends without pause could keep bunki reading.
A look reads at most 256 KiB, more than that counts as one lost place, reads of
everything are held to once in 5 seconds for each tree and folder, and the slots
cap the processes. Lines naming one shown tree can keep one read after another
running. That's what's left, and it's bounded by the slots.

**What stands in the file's place.** koto opens it without following a link and
without blocking, refuses anything but a regular file, and creates it readable
and writable by its owner alone. bunki checks the file it opened, not the name,
for the same: no link followed, regular, owned by this person. It never writes,
cuts or removes it. The path comes from koto's answer, so bunki takes it only if
it's absolute and lies directly in the sessions directory the same answer names.
That koto is the one bunki already runs, found the way it's found today.

**What the file tells.** It holds session names and folder paths, as the logs
beside it do, and never a question, an answer or a context key. One thing is new:
the name of a removed session stays until the file is next cut. koto's
documentation has to say so. The file isn't pushed to a shared bucket.

**Silence as an attack.** A program of this person that cuts the file, or an older
koto, can keep a question from showing. A cut makes bunki read everything. A
change nobody announces is found by the 30-minute check at the latest, and the
window then says that it may be out of date. A program with those rights could
change koto's records themselves, so this adds no power.

**niwa's call.** An agent that may set a session's mode with niwa now makes niwa
run the workspace's mode command at once. The command, its fixed environment and
its time limit are the ones the watcher uses, and niwa's check of who may set
which session's mode comes first. koto refuses some mode changes from inside an
agent session, and a mode passed on by niwa comes from outside one. That's so
today whenever the watcher asks. It now happens sooner, and niwa's own check is
what holds it. The ask to niwa has to say this, so that its maintainers judge it.

What's left is a late question when an older koto raises it in silence. The
window says so once it's found, and nothing in this design can find it sooner
without going back to asking on a timer.

## Consequences

### Positive

- A question, a wait, a mode or a step shows within two seconds with a quick koto,
  and a quiet window starts no program to look for them.
- One stat a tick covers every session, however many there are.
- The person is told when the window may be out of date, which today they aren't.
- koto's sign serves any reader, and is useful with no bunki around.

### Negative

- koto takes on an obligation: every new write path has to mark. One that's missed
  gives a change no window hears of for up to 30 minutes.
- An older koto in one session turns the line and the once-a-minute reads on for
  everything shown, for 30 minutes after each change it makes.
- A change that lands while the same thing is being read waits for that read too.
  With a slow koto that's two slow reads.
- On a busy computer the cut of the file and lines with `more` read everything
  shown, though nothing shown changed.
- The work spans three repositories and waits for a koto release.
- If koto's naming of trees is wrong somewhere, a question is late with no line in
  the window until the slow check finds it.

### Mitigations

- koto's test over its own source fails on a writer it doesn't know, and bunki's
  10 second comparison catches a missed mark once any read finds its change.
- The timers stay until the sign has been compared with them on real sessions.
- The 5 second limit keeps the worst storm of lines at the cost of today's timers.
- Each repository's part works with the old version of the others.
