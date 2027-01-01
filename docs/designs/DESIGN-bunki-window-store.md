---
schema: design/v1
status: Planned
problem: |
  bunki's window learns everything by asking. The page runs its own timers for the session list, the open conversation, needs, waits, modes, steps and who started whom, each answer arrives apart from the others and redraws the whole page, and every open window asks again. So a session that stops shows its mark in one refresh and what it waits for in a later one, a sent message shows about ten seconds after it's sent, one slow niwa listing reads as a lost connection, and an untouched window keeps starting niwa and koto processes.
decision: |
  bunki-core keeps one record of what its windows show, one entry per session with the mark, the wait answer and the mode answer together. One loop stats the harness's, niwa's and koto's files four times a second and runs niwa or koto only when a file it depends on moved, on a one-minute listing behind that, and on koto's needs and steps cycles. A stopped turn is held for up to a second and a half while koto is asked, then goes in as one commit. Commits reach the page on one streamed answer read with fetch by a shared worker for every window, and each part of the page redraws for its own entry. A sent message shows at the press and is matched to the conversation by its id.
rationale: |
  Keeping the mark until its wait answer is in needs a place to hold it, which is why bunki-core keeps a record and decides what to ask. Stats need no module and cost little, where a file-watching module would break the standard-library rule and timers are what keeps an idle bunki busy. A stream read with fetch can carry the credential header, which server-sent events can't, and one shared by all windows stays clear of the six connections a browser allows, where one per window stops the page at six windows. The page keeps its words and its rules for what to draw, so what the window says doesn't change.
upstream: docs/prds/PRD-bunki-window-store.md
decision_provenance: inline-resolved
---

# DESIGN: bunki window store

## Status

Planned

## Context and Problem Statement

The page draws from `useState` values held in one component, `App`, and fills
them from separate timers: `GET /api/tasks` and the open conversation every 5
seconds, needs every 5 to 7, waits, raisers' waits and modes on a cycle of
their own, steps and lineage on the first timer, and `/api/changes` every
second for permission requests. Nothing on the page uses `memo` or a store a
part can subscribe to, so any answer redraws everything. Which session's needs,
wait and mode to ask for is worked out on the page from answers it already has,
so what a stopped session waits for can't be asked until its new mark has come
back, been drawn and started another cycle.

bunki-core has no memory to match. It runs `niwa sessions --json` for a list
request, shares that answer for ten seconds with requests that only look a
session up, and reads the marks from the harness's files each time it's asked.
It never notices anything by itself except for held messages. A send looks its
session up in a new listing, so it waits for niwa to list everything first.

Three words used throughout: the *harness* is Claude Code, the program a
session's agent runs in. An *anchor* is the koto session that stands for one
harness session. A stopped session has *nothing armed* when koto's wait answer
names nothing that will wake it, as `DESIGN-window-waits.md` says.

Four technical problems follow.

- **Noticing.** bunki-core has to learn that something changed without being
  asked, with the standard library alone. Files can be checked with a stat.
  Needs, waits and steps live in koto, which only a koto process can answer
  for. Which sessions exist is niwa's to say.
- **Joining.** A session's mark comes from the harness's files at once. What it
  waits for comes from koto a moment later, and sometimes from niwa too. To
  change a row once, something has to hold the first until the second is in,
  and stop holding when that takes too long.
- **Telling.** Every window sits on one loopback address, and Chromium opens at
  most six HTTP/1.1 connections to one address for all of them together. A
  connection kept open per window uses them up.
- **Drawing.** The page needs a place to keep what it's told that isn't one
  component's state, so that a changed session redraws that session, and so
  that drafts, opened conversations and scroll positions outlive a selection.

This design covers bunki-core's side of all four, the way the page is told, and
how the page is divided. It doesn't change how anything looks.

## Decision Drivers

- **One origin per fact, one change per event.** Session content comes from one
  record in bunki-core, and a stop's mark and wait line reach the page in one
  piece.
- **Time.** From the stop, 2 seconds to show the mark and wait line together; 5
  when the turn left no turn-end record; the mark alone in time when koto and
  niwa take more than 1.5 seconds in all. 1 second for a sent message, 2 for a
  reply as it's written, 10 for a need once koto lists it.
- **Quiet.** With no session changing and nobody at the window, no niwa or koto
  process runs to learn a session's state or read its turns. Membership is
  asked for at most once a minute, and lineage at most once a minute per
  workspace. Noticing costs under 1% of a core for 50 sessions.
- **Several windows.** Six windows on six workspaces keep every time above, up
  to 20 still show every change, and a question for niwa or koto is put once
  however many show the answer.
- **Trouble stays where it is.** A slow listing marks the list, a failed koto
  read marks what it feeds, and only an unreachable bunki-core is a lost
  connection.
- **What the core may do.** No module outside the standard library, no outbound
  connection, no program but niwa and koto in the shapes `readonlycheck` holds
  them to, the same credential and origin rules, and a stop inside 3 seconds.
- **Sessions of both kinds.** Any listed session can be messaged whoever
  started it. A session whose process bunki holds takes its state from bunki's
  manager.
- **Room for later.** The record can be limited to one workspace by what's put
  in it. When niwa or koto can say that something changed, that replaces a
  check in bunki-core and nothing on the page.
- **Small landings.** Each step passes every check, leaves the window working,
  and puts the page's files last, since other work is changing them.
- **What the window does today stays.** Order, grouping, words, counts,
  notifications, permission requests, presence, starting, removing and making.

## Considered Options

### Decision 1: What the record holds, and which side works out what

Resolved inline.

The page works out two things today. One is what to ask: which sessions are at
the top of a tree (their needs are read), which are stopped (their waits are
read), which have nothing armed (their modes are read) and which koto sessions
raised a need (their waits are read by name). The other is what to draw: the
order of the list, "Waiting on you", the words of a wait line, the count. The
first has to move if bunki-core is to ask by itself. The question is whether
the second moves with it, and what the record is made of.

#### Chosen: facts in the record, words on the page

bunki-core keeps one record, `core/internal/store`, made of entries. Each entry
has a key and a value, and a value is one of the documents bunki-core already
answers with, so the page's types and words carry over.

| Key | Value | Origin of its facts |
|-----|-------|---------------------|
| `list` | ids of every listed session, problems, whether the list is out of date or still waiting for niwa, which workspaces can't be looked at, held messages with no listed session | niwa's listing; bunki's own state |
| `session/<id>` | the task entry (name, created, workspace, role, mark, what a harness hold is for and the needs its dialog names, held message and handed-back one, whether it can be messaged), who started it, the wait answer, the mode answer, the held permission request or question or the hand-off notice, the closing message | see below |
| `talk/<id>` | the open conversation's window: status, start, items, sent messages | the harness's conversation record; bunki's own state for permission lines and sent messages |
| `needs/<id>` | the needs answer of a tree's top session, each need with the time it was raised, and whether the last read failed | koto |
| `raiser/<top>/<name>` | the wait answer of a need's raiser, when no stopped session of the same tree already tells it | koto |
| `steps/<id>` | the workflow step answer of an open session | koto |
| `lineage/<root>` | whether that workspace's lineage has been read, isn't read yet or failed | niwa |

The `<id>` in these keys is the task's id, the one in `/api/tasks/{id}`: niwa's
dispatch id for the session, or the harness session's id when niwa gives none.
The harness session's id is another id. It names the harness's records and the
session's anchor, `anchor-<id>`. Where this design says a conversation's or a
session's id without more, it means the task's.

Within `session/<id>`, name, workspace, role and creation come from niwa's
listing; who started it from niwa's lineage; the mark from the harness's status
record, job state and turn-end line, with niwa's `exists` for a session that
has no process; the wait and mode answers from koto, but for the one mode rule
that already follows niwa; the held message, the request and whether it can be
messaged from bunki-core. For a session whose process bunki holds, the mark
comes from the session manager and its request from the manager's request
holder, and no harness file is read for either.

`core/internal/store/origins.go` lists every field of every value with its one
origin. A test walks the value types and fails on a field the table lacks, a
field with two origins or an entry for a field that's gone.

A change to the record is a commit: a set of entries put in or taken out
together, under one number that goes up by one. A commit that leaves an entry
equal to what it was drops it, and a commit left with nothing makes no number.
Equal means the same encoded bytes, since bunki-core may not use `reflect`.
Ages are never stored, only the times they count from, so nothing changes
because time passed. koto gives a need's age in whole seconds, so the time it
was raised is worked out once, when bunki-core first sees the need, and kept
unchanged for as long as the entry holds that need. The need carries that time
in place of koto's age.

bunki-core takes over what to ask. The page's rules for that are short and
become Go: a tree's top is a listed session, not gone, with no listed session
above it that isn't gone; waits are read for sessions Your turn or Waiting;
modes for sessions Your turn whose wait answer has nothing armed; raisers for
the needs just read, by today's rule: every raiser but one that's stopped in
the same tree and whose own wait answer names the same koto session. A listed
raiser that's Not running, Unknown or gone isn't read, and one whose own first
read is still out waits for that answer. What to draw stays where it is, in
`ui/src/lineage.ts` and `ui/src/waits.ts`, as functions of the record. One rule
there goes: a raiser's answer stops counting after 10 seconds, which made sense
while it was read every 5. Now an answer stands until its entry says otherwise.
A shared set of cases in `testdata/` holds the two sides to the same tops and
raisers, as the notification cases are shared today.

#### Alternatives Considered

**bunki-core works out everything drawn, the band and the wait lines
included.** Rejected: it rewrites in Go a few thousand lines of tested page
rules, their words included, for no gain in time or processes, and any change
to a word would then cross both.

**The page keeps deciding what to ask, and tells bunki-core.** Rejected: a stop
would still go to the page and back before koto is asked, so the mark and the
wait line couldn't arrive together, and each window would ask for itself.

**Keep no record: bunki-core sends "something changed" and the page reads the
documents as now.** Rejected: the joined change needs somewhere to hold the
mark until the wait answer is in, every window would read each document again,
and the page would go on asking.

**Store fields one by one, each its own entry.** Rejected: a mark and its wait
line would be two entries that must never be seen apart. One value per session
makes that impossible instead of forbidden.

### Decision 2: How bunki-core notices a change

Resolved inline.

The standard library has no file watching, and neither niwa nor koto can call
bunki. So bunki-core has to look, and the choice is at what, how often and what
a look costs.

Key assumptions:

- The harness replaces or rewrites a status record when the state changes, so a
  stat shows it.
- niwa and koto go on writing a file under the folders named below for each of
  the changes they stand for.

#### Chosen: one loop that stats, and runs a process only on a sign

`core/internal/watch` runs one loop with a 250-millisecond tick. A tick costs
stats of files and a comparison of what's in bunki-core's own memory. A file is
read when its size, modification time or identity differs from the last look,
and a process is run when something it could answer differently has moved.

| What | Looked at | How often | What a sign does |
|------|-----------|-----------|------------------|
| Marks | the harness's `sessions` folder and each status record in it; each listed session's `jobs/<short id>/state.json` | every tick | reads the record, works out marks |
| Open conversations | the conversation record | every tick | reads on from where the last read stopped |
| A conversation whose session went idle | the conversation record | every tick until the turn-end line or the 3-second rule; after that rule, every fourth tick until the line comes or the session leaves idle | reads back from its end |
| Permission requests, questions, held messages, the session manager | counters and lists in memory | every tick | commits the change |
| Which sessions exist | each workspace's `.niwa/sessions`, `.niwa/watch`, `.niwa-launch`, `.niwa-launch/session-state` and `.niwa/workspace.toml`; niwa's own `config.toml`; status records naming a session bunki doesn't know; a listed session's job state file gone, or the name in it changed | every fourth tick | runs the listing |
| Who started whom | each workspace's `.niwa-lineage` | every fourth tick | runs the lineage read |
| Waits of stopped sessions | the wait pointer on the session's first koto anchor (`koto/wait/pointer` in the context of `anchor-<id>`), and the log of the koto session the last answer named | every fourth tick | runs the wait read |
| Modes of sessions with nothing armed | the mode (`koto/anchor/mode`) on the newest anchor of the session's family, `anchor-<id>` or the last `anchor-<id>-s<n>` counting up from 2 without a gap, and whether the next one has appeared | every fourth tick | runs the mode read |
| Raisers read by name | the raiser's koto log, the needs that name it, and what its last answer waits for: a session that stops, starts or ends, or a time that falls due | every fourth tick | runs the wait read by name |
| Needs, steps | nothing cheap to look at | today's cycles | koto is asked each cycle; only a different answer commits |

koto's folder is `.koto/sessions` under the home bunki-core gives koto. A koto
session `<name>` has its log at `<name>/koto-<name>.state.jsonl` and each
context key as a file at `<name>/ctx/<key>`. So the wait pointer is
`anchor-<id>/ctx/koto/wait/pointer`, and the mode is `ctx/koto/anchor/mode`
under the newest anchor. That one is found by a stat of the next number, so
koto's folder is never listed. These paths come from koto's source, and the
step that uses them checks them against a store koto wrote.

Every look is an `Lstat`: it doesn't follow a link in the last part of a path,
and folders above it are followed as today. A target of another kind than
expected, a link among them, counts as missing.

A look can hang: a workspace may sit on a volume that isn't answering, and Go
can't call a stat back. So the loop itself never touches a file. The harness's
folder, koto's folder and each workspace have a looker of their own, a
goroutine with at most one look under way that hands its findings to the loop.
A hung one delays the marks of nobody else, and the stop doesn't wait for it. A
look that hasn't come back in 10 seconds marks its workspace out of date in
`list`, or every workspace when it's the harness's folder, until it does. One
stuck on koto's folder makes the waits and modes say they can't be read until
it comes back. The answers they had are kept, and stand again then.

The listing also runs when the person presses Refresh, right after bunki
starts, removes or makes something, right after a message reaches niwa, and
when a send, a held message or a permission request names a session the record
doesn't hold. With no sign neither it nor a lineage read runs, so an idle
bunki runs no niwa. The clock starts a listing only to try again what couldn't be
read: a minute after the last one while a workspace is marked out of date, the
look at niwa's configuration hangs, niwa's last answer was no listing, or a
workspace named with `--workspace-root` isn't there. A lineage read that failed
is tried again after a minute. Listings run one at a time, and one no person
asked for starts at least 2 seconds after the end of the one before. Whatever a
later step takes from niwa's answers needs a sign of its own.
`docs/notes/core-sessions.md` lists the signs, and the few changes that have none
(bunki#410). A loop
that looks up a session missing from the record, as the held messages' loop
does every second, sets off one listing when it first misses it and then waits
for the ones that run anyway. A status record naming a session niwa's next
listing doesn't hold, such as one started without niwa, sets off that one
listing and no more. When niwa is too old to list, the listing is today's
reading of its record files under each `--workspace-root`, on the same signs.
The stat of a folder is taken before the run it would set off, so a change made
while niwa lists sets off another.

The listing names every workspace with a state of its own. When one couldn't be
read and the others could, its sessions stay as last listed and `list` names it
as out of date. The same names are what a page's word that a person is there is
checked against, which runs niwa's workspace list each time today.

An answer that began too early is never committed over a newer fact. A listing
begun before niwa answered a start, a removal or a send is thrown away and run
again. A removal niwa confirms takes the session's entries out at once, and a
commit for a session that's no longer listed, a held stop's included, is
dropped. A koto read whose sign moved while it ran is let go of and run again.
That's done twice in a row at most: the third answer is kept, and another read
follows it. Otherwise a log that moves every second would keep a slow koto from
ever giving an answer.

The signs for a stopped session's wait are named in full, since no timer reads
it:

- the stop itself, or a change to its status record or job state while it's
  stopped. One that comes while the stop is held, or within 3 seconds of finding
  it, counts only when it gives the session another mark: the harness goes on
  writing both files as a turn ends, and koto reads neither;
- bunki-core holding no answer for it while some window shows its workspace: at
  a cold start, when a window comes to show the workspace, or when a listing
  first names a session that's already stopped;
- a change in the needs of its tree;
- a stop, a start or the end of a session its wait names;
- a message sent to it;
- a wait on a clock time falling due;
- a move of the koto files in the table;
- the person opening it when the answer is over a minute old, or pressing
  Refresh.

Signs are followed while some window shows the workspace. 30 seconds after none
does, its koto answers are dropped, so an old one is never taken for current. A
workspace newly shown with 50 stopped sessions fills in newest stops first, two
wait reads and one mode read at a time, so that a new stop always has a slot.
If every read took koto's whole 3 seconds, that's 75 seconds for the waits and
150 for the modes.

A wait or mode read that fails says so at once, as a koto failure does today,
and is tried again 5, 10, 30 and 60 seconds after each failure in a row, then
every 5 minutes until it succeeds. A sign starts it over from 5 seconds. What
another read does changes nothing, and only sessions a window shows are read.
Retries take their turns in the order they fell due, after what a sign or an
opened session asks for, so with very many failing reads a turn can take longer
than 5 minutes but every read gets one. bunki's own renewal of a lease is no
sign, for a failing read either. There's no kept mode to compare a renewal's
answer with then, so it's compared with koto's answer to the lease before. With
none of those, the first renewal koto answers is a sign, and when koto answered
none, the tries start over once as the lease ends. Beside the one read as a
lease of bunki's ends, these retries are the only wait or mode reads a timer
starts, so a window with no failed read and no such lease runs none while idle.
An earlier rule stopped after three tries and guessed from other reads when koto
was back. Overlapping reads always left another case in which a session stayed
unreadable. A mode that failed for want of niwa's facts needs no koto run: every
listing's answer works out again the mode of each session koto had no record of.
The next good answer clears the words. An answer that koto is too old isn't a
failure, and isn't asked again until the koto on the search path is another
file.

The koto files are ones koto publishes for other programs: the session's log
and its context keys. A sign only ever makes bunki-core ask koto. Nothing is
read out of those files, and nothing depends on koto's run journal.

One answer changes with the clock alone: a session a person last used 15
minutes ago stops counting as attended. koto's mode answer carries that time,
whether a person set the mode by hand, any lease and the mode on record, and
niwa's listing carries its own time for a session koto has no record of.
bunki-core reads only the answer and its reason today. It now takes those in
too, keeps them with the answer and works out the moment it turns, in the order
koto documents, so no process runs for it. Anything that moves the moment, such
as a person using the session again, changes the mode file, which is a sign.
bunki's own lease for a person who's there sits in that file too, so its first
take and its release are signs. A renewal isn't, if koto's answer to it, which
gives the whole mode, differs only in that lease and in `read_at`, the time of
the answer: bunki-core then moves the end of the lease it keeps and takes the
file's new stat as seen. Otherwise it's a sign. There's no look at the file just
before a renewal, since the answer already shows what was written until then.
A change something else makes after koto wrote the lease and before koto ends
can't be told from the renewal. The next renewal's answer or the release shows
it. Going away only stops the renewals, so when the end of a lease of bunki's
passes with neither, the mode is read once. That's one mode read about two
minutes after the last renewal, and none after it while the person stays away.

Needs keep the page's cycle, 5 seconds or up to 7 with many trees, two reads at
a time, for the trees of the workspaces some window shows. A stop in a tree
puts that tree first in line. Steps keep 5 seconds for each conversation some
window has open. When koto can say that needs or steps changed, that sign takes
the timer's place in this table and nothing else moves.

Due times are compared with the time of day at each tick, since a timer stands
still while the machine sleeps. When the clock has jumped, bunki-core lists at
once.

A look at 50 sessions is about 110 stats a tick, which leaves the time spent
far under the 1% of a core allowed. `BenchmarkIdleTick` measures it, and a test
fails above the limit.

Hosted sessions need no files for their state. Each tick compares the
session manager's list and the change counters of the two request holders with
the last ones. Those are memory reads, so they need no callback from the manager.

#### Alternatives Considered

**A file-watching module.** Rejected: bunki-core holds no module outside the
standard library, and on macOS that kind of watching opens a descriptor per
file.

**The system's watching calls through `syscall`.** Rejected: it would be
written and kept twice, once per system, needs a descriptor per file on macOS,
and saves a cost that's already small.

**Look every 2 seconds.** Rejected: the look alone could spend the whole time a
stop has.

**Hooks in each session that tell bunki-core.** Rejected: they'd reach only
sessions bunki started, and any listed session has to show as promptly.

**Stat koto's stores to skip needs reads.** Rejected for now: a tree's needs
live in the folders of every koto session in the tree, and only koto knows
which those are.

**Read waits on a slow timer as a backstop.** Rejected: it's the process an
idle bunki must not start. A sign that's missed is put right by the next one,
by opening the session or by Refresh.

### Decision 3: How a stop's mark and wait line become one change

Resolved inline.

The mark is known as soon as the harness's record is read. The wait line isn't:
koto has to be asked, a session with nothing armed needs a second koto read,
and one of those needs niwa to say when a person last used it. A row may change
once, and it may not wait longer than 2 seconds.

Key assumptions:

- koto answers a wait read, and a mode read after it, in under 1.5 seconds on
  an ordinary machine.
- The harness writes the turn-end line soon enough after the idle record, on
  turns a person didn't interrupt, to leave time for the rest. This isn't
  established yet. See "The turn-end line's timing" below.

#### Chosen: hold the stop, ask at once, let go on time

A session stops in one of two ways, and only one of them needs koto.

**A permission request, a question or a dialog** is in the harness's own
record, and so is what its line says, but for the text of a need its dialog
names. That text comes from the needs answer, and until it's in the line says
"Question", as today. The hold is committed at the look that finds it: the
mark, the kind, the needs the dialog names, and the card or the notice. koto is
asked afterwards, for the needs the session holds up on.

**The end of a turn** is held. When a look finds a session's record newly idle,
or the turn-end line in a conversation it's reading, `watch/stops.go` opens a
stop for it. The session's entry keeps its old mark meanwhile. A session
already idle, and stopped by today's rule, when bunki-core first looks at it
isn't a stop: its mark is committed at once, and its reads queue as a cold
start's. One that today's rule still calls Working is committed as that and
looked at each tick. Its stop opens when its background work ends or, with
none, at that first look, with the 3 seconds counted from the time in its
record. For a stop, three things run side by side:

1. The wait read starts at once, before it's known whether the turn has really
   ended. If the answer has nothing armed, the mode read follows, and if that
   answer turns on when a person last used the session, niwa's listing is
   needed too, as said below.
2. The conversation record is looked at every tick for the turn-end line.
3. A clock runs from the look that opened the stop, time spent queued for a slot
   included.

The stop is settled when the status record is idle and the turn-end line is
there or, without the line, when the process has been idle 3 seconds. The line
alone may start the reads but settles nothing while the record says the session
works. The stop is answered when every read it asked for is back, or has
failed, since "can't be read" is an answer too. When it's both, one commit puts
in the mark, the wait and mode answers and the closing message.

If it's settled and the clock is past 1.5 seconds, the mark is committed by
itself and the wait answer follows in one commit when it's in. If
the record goes busy again first, the stop is dropped and the row never moves.
A session that's still working by today's rule, a background shell or subagent
running, isn't stopped, whatever its conversation record says. If its record
is idle by the time that work ends, the look that finds it ended opens the
stop.

A session whose process bunki holds stops when its manager says so. The
manager's list says whether a turn is in flight, which it learns from the
process itself. The look that finds the turn over opens the stop and settles it:
there's no turn-end line to wait for and no 3-second rule, and no harness file
is read to decide it. The reads, the 1.5 seconds and the one commit are the
same. A request or a question shows in the request holder's counter, and is
committed at the look that finds it, like any other.

koto has no record of the mode for most sessions niwa started, so there the
answer turns on niwa's listing. Listing at every such stop would make the slow
path the usual one. So the start of a turn, and the session leaving a
permission request, a question or a dialog, are signs for the listing too, for
a session in a shown workspace whose mode koto didn't know last time or hasn't
been asked for. A stop uses the last listing when it began after both the
newest prompt in the conversation record and the last time the session left a
permission request, a question or a dialog, since niwa counts a person's answer
as use too. It runs a listing only when none did.

A stop in a workspace no window shows has no line to wait for. It asks koto
nothing and is committed as soon as it's settled. If the last window leaves
during a hold, the same goes from then on.

What bunki-core does by itself never waits on a held stop: the held-message
loop and a send work out the mark afresh.

| Stop | Noticed | Settled by | Shows |
|------|---------|-----------|-------|
| Permission request, question or dialog | within 0.25 s | the record itself | at once, mark and line together |
| End of an ordinary turn | within 0.25 s | the idle record and the turn-end line | together, within 2 s if the line comes in time |
| Interrupted, or ended with no turn-end line | within 0.25 s | 3 seconds of idle | together, within 5 s |
| Either kind of turn end with koto or niwa slower than 1.5 s | the same | the same | the mark within the same limit, the line in one change after it |

**The turn-end line's timing.** The 2 seconds of an ordinary turn end rest on
how soon the line follows the idle record, and on how many turns leave one.
Neither is established. A comment in today's code gives a time for it, which
isn't established either. A timed run on the harness bunki is used with has to settle
both before the 2 seconds are claimed, though not before the hold is built. The
line may come up to about 1.5 seconds after
the record and still leave time to notice it and draw. If it comes later, the
mark and the line still change together, but late: when the turn-end line is
seen, or at the 3-second rule. The 2 seconds are then missed, and that limit
goes back to the requirements.

What the row shows doesn't depend on that run. When the line comes late, past
the 1.5-second limit, the row reads Working until the look that sees the line.
That look commits the mark and the wait line together, or the mark by itself if
koto still hasn't answered. When the line hasn't come by 3 seconds of idle, or
never does, the same is done then, inside the 5 seconds, and a line that comes
after that changes neither. A measured time can tune those limits and nothing
else.

The closing message can be late too, since the harness marks a session idle
before it has finished writing the turn. So the conversation record of a
stopped session with no turn-end line goes on being looked at, once a second
with the slow looks, until the line comes or the session leaves idle. When the
record moves, its end is read again, and a closing message that differs is
committed by itself. That costs one stat a look and starts no process. Nothing
is read while the record stays as it is. The same goes for a session that was
already stopped at bunki-core's first look, and for one whose process bunki
holds, when their records have no turn-end line.

So the 3-second rule is left for the turns that end without the line: one a
person interrupted, and one whose process was cut off as it ended. Nothing in
the harness's files tells those from a turn whose last lines are still being
written, so they can't make 2 seconds without sometimes calling a working
session stopped.

The arithmetic for the ordinary case is a quarter of a second to notice, up to
1.5 for the reads, and the rest for sending and drawing, which take
milliseconds. A stop's reads go ahead of every other koto read: of the four
wait reads that may run at once, reads set off by anything else take at most
two, and of the two mode reads, at most one.

A need the session raised arrives with the next read of its tree, which the
stop put first in line, as one commit of `needs/<id>`. Until then the wait line
draws the kind koto's wait answer gives for the need, and its text when the
needs answer holds it, as today. The row's mark doesn't change with it.

A session that starts working again isn't held: its mark is committed at the
look that sees it. The same commit takes out its wait and mode answers, so an
old one never shows on the next stop.

#### Alternatives Considered

**Commit the mark at once and the wait line when it's in.** Rejected: that's
two changes to a row for one event, which is the fault being fixed.

**Hold with no limit.** Rejected: a slow koto would keep a stopped session
reading Working.

**Shorten the 3-second rule.** Rejected: the turn-end line can come after the
idle record, so a shorter rule calls a stop early on ordinary turns to gain
time on rare ones.

**Ask koto only once the stop is settled.** Rejected: the reads would start
only after the turn-end line's delay, whatever that is, and for the 3-second
rule it's the difference between fitting in 5 seconds and not.

### Decision 4: How the windows are told

Resolved inline.

The windows are pages on one address, `http://127.0.0.1:<port>`, in one
Chromium. bunki-core speaks HTTP/1.1 with a credential in a request header on
everything. Chromium opens at most six connections to one address, and all
windows share them.

That limit was tried with the runtime bunki ships and its own content policy.
With one kept-open response per window, five windows left one connection for
every request of all of them, and with six no request from any window went
through. With one kept-open response in a shared worker, twenty windows used
one connection, a request took about a millisecond, and closing the window that
had started the worker, or reloading another, didn't interrupt it.

Key assumptions:

- The runtime bunki ships keeps shared workers and the six-connection limit. A
  test in the packaged app covers the first.

#### Chosen: one streamed answer, read by a worker all windows share

`POST /api/feed` answers with a response that stays open. It carries one JSON
document per line, `bunki.feed/v1`:

- `hello`, first: the feed's id.
- `commit`: a number, the entries put in, the keys taken out, and `whole` on
  the first one, which carries every entry the reader asked for. Conversations
  travel in a part of their own, described below.
- `beat`: nothing, every 5 seconds, so that silence means a broken connection.

The body of the request says what the windows show: for each window its
workspace, the conversation it has open and the start of the part it holds.
`PUT /api/feed/{feed}/interest` replaces that when a window selects something,
one request at a time with the latest state, and what it newly asks for comes
as the next commit. Of several that wait on one feed, only the latest counts. So
a conversation left and selected again before bunki-core hears of it was open all
along, and isn't read again for that. A
feed that has ended answers 404, and the worker opens another. What windows
show is also what bunki-core asks koto about.

It's also how the holders of requests and questions learn which conversations
are open. One is open while any window of any feed has it open. When a feed
ends, what its windows had open counts as open for 15 seconds more, or until
the next feed says otherwise, so a broken connection isn't taken for a person
leaving. Content that's kept for longer never counts as open. The holder for
bunki's own sessions, `permreq.Hosted`, keeps one open conversation for each
key it's given, a workspace so far. Two windows on one workspace with different
conversations open would replace each other there, and a request a person is
looking at would be refused as left. So bunki-core gives it the task's id for
both arguments, and each open conversation has a key of its own:
`Viewed(taskID, taskID, true)` when the first window opens it and
`Viewed(taskID, taskID, false)` when the last one leaves. It has to be the
task's id and not the harness session's, since the holder keeps its sessions by
that and would find no request under the other. The holder gains only the
method a crashed window needs, below. The holder of a terminal session's
question (bunki#255) counts a conversation as open for a short while after it's
told, so it's told again each second while a window that still answers has the
conversation open. It isn't told during the 15 seconds after a feed ends: its
own short while covers them. Telling it waits for bunki#255 to merge. Nothing
else counts
as showing it, the loop's own looks least of all, so a question no window shows
is let go as soon as it is today.

A window that crashed counts as open for up to 30 seconds from its last answer
to the worker, whatever becomes of its feed, but for a worker that hangs
(below). When they run out and no window has the conversation open, a permission
request or a question that came in during them is let go at once and isn't kept
for the rest of its normal hold. One that came before that last answer may have
been seen, and keeps the time a person who leaves gives it. So does one that
came while another window, one that answered, had the conversation open: what's
let go is what came after both the crashed window's last answer and the last
moment such a window had it open. When a feed ends and none follows in its 15
seconds, what came in during those is let go the same way.

`permreq.Hosted` gets a method for this, which refuses as left the open
requests of a session that came since a given time. The session is told so, and
can end its turn and say what it needs. A terminal session's question goes back
to its terminal: its holder isn't told again once the window is silent, so its
own short while has to run out inside the 30 seconds. That while is `ViewedFor`
in `core/internal/permreq`, 15 seconds in bunki#255. A window is found silent up
to about 10 seconds after its last answer, since the worker asks every 5 and
names it at the next time it asks, so the question goes back by about 25. The
30 seconds hold only while `ViewedFor` stays under about 20, and a test compares
the two, so that raising it is seen to break the limit.

This matters most for a session bunki runs itself. A request there is refused
after 3 seconds if its conversation isn't open, but can wait up to 10 minutes
while it's believed open, with no terminal to answer it in.

bunki also holds the permission requests of sessions niwa runs, for up to 45
minutes, and that hold doesn't depend on who has the conversation open. The
terminal's own prompt stands beside it and the first answer wins. That was seen
on one version of the harness, as `DESIGN-bunki-permission-requests.md` says,
and is inferred for the one in use now. So a crashed window changes nothing for
those requests, and their table stays as it is.

What a crashed window leaves behind elsewhere is the lease that says a person
is there. bunki-core stops renewing it 30 seconds after the window's last word,
and koto lets it lapse about two minutes after the last renewal. Until then the
session goes on counting as interactive, so niwa is expected to leave its own
prompt to the session alone for that long. That's inferred and hasn't been
checked. This design leaves the lease and its times as they are.

The page reads it through a shared worker, `ui/src/feed/worker.ts`. The first
window to connect hands it the credential. It opens the feed for all windows,
keeps the latest value of each entry, and passes each commit on to the windows
that asked for one of its keys. A window that opens later gets its first commit
from the worker. A window says goodbye as its page goes away. The worker also
asks each window every 5 seconds whether it's there. One that hasn't answered
by the next time is named in the interest as silent, with how long ago it last
did, and one that hasn't answered for 30 is dropped from it, so a window that
crashed doesn't go on being read for. One that answers later is taken back. The
worker keeps nothing outside memory. When a restarted bunki-core refuses its
credential, it takes the one the next window hands it.

**Why a streamed `fetch`.** It sends the credential in the same header as every
other request, so the guard has one rule. It needs only `net/http`: write a
line, flush. It keeps nothing for a reader that's behind: bunki-core remembers
which keys changed since its last write to that reader, and the next write
carries their latest values in one commit. A reader that can't take a write for
5 seconds is cut off and starts again.

**Reconnecting and missed changes.** There's no replay. Every connection starts
with a `whole` commit, so nothing missed can stay missed, and the page compares
each entry with the one it holds, so an entry that didn't change redraws
nothing. Inside one connection lines can't be lost or reordered. The worker
takes 12 seconds of silence as a break, tries again at once and then after 1,
2, 4 and 5 seconds, and tells the windows "Lost connection to bunki." once
there has been no feed for 10 seconds, or 15 from the last sign of life. When
its clock has jumped, as after sleep, it reconnects first and counts from
there. A refused credential isn't a break: it's the answer a restarted
bunki-core gives, and the window says what it says today.

**When the worker itself dies.** A shared worker that dies after it has loaded
tells its windows nothing, and without a rule of their own they'd go on showing
what they had as current. It asks each window every 5 seconds, so a window takes
12 seconds without a word from it as its end, as the worker does for the feed.
What's on the page stays meanwhile. If no feed is back 15 seconds after the last
word, the window says that the connection is lost. A window whose own timer was
late, or whose clock jumped, starts its count over first.

The window then looks for a worker under three names, always in the same order.
It starts the first by its address and name and says what it shows. That's a new
worker when the old one died, and the same one when it hangs. One that hasn't
answered after 5 seconds is left for the next name. One that didn't load takes
its 5 seconds too, so that windows don't race through the names when every load
fails at once. A window that leaves a worker says goodbye to it and takes
nothing more from it, also when it speaks later. After the third name the window
begins with the first again, for as long as it's open. A window that opens looks
the same way. So each window takes the first name that answers it, with nothing
kept anywhere to agree on, and a worker that hangs is passed by about 17 seconds
after its last word. A worker can answer one window and not another, so the
windows can end up on two workers, and stay so for as long as both have windows.
There are never more than three feeds.

A worker that hangs may keep its connection, and one that was only slow goes on
beside the next. Three names mean at most three connections for feeds, so three
are always left for what people do, however many windows there are. A window
never runs the hub itself where there are shared workers: six that did would
take all six connections, and no request would get through. When all three
names are silent, the windows say that the connection is lost and go on looking.

While a worker that hangs keeps its feed, it goes on naming what its windows
showed when it stopped, and tells bunki-core of no silence. So a conversation
one of them had open counts as open until that feed ends, also after the window
has closed or picked another conversation. A permission request or a question
that comes in there meanwhile is held until its holder's own limit: 10 minutes
for a session bunki runs itself, about 2 for a terminal session's question.
That's accepted, with no rule of its own.

**Several windows.** One connection of the six is the feed's, however many
windows there are, and the other five are for what people do. Without the
shared worker, one stream per window works up to five windows and is
comfortable up to four: at five a single slow send holds up everything else
anyone does. Six windows is what the times are held to, and twenty is the most
the app remembers and reopens.

**Conversations go in part.** The store holds each one whole, from the earliest
usable start any window asked for, and for each item the number of the commit
that last changed that position. A reader remembers, for each conversation, the
start and the commit it last sent. When it writes, it sends the items from the
first position changed since then, and `Keep` counts the ones before it. So an
appended reply is one item, a line placed in the middle sends from there on,
and a reader that fell behind gets everything it lacks in one piece. `Keep` is
0 in a `whole` commit, for a conversation the interest newly names, and when
the start changed or the record was replaced. The worker cuts its copy to
`Keep` items, adds the new ones and gives the windows the result. If it holds
fewer than `Keep`, it opens a new feed.

When two windows hold different starts of one conversation, the entry goes back
to the earlier one, and each window drops the items ahead of the first one
whose place in the record is at or after its own start. A window with no start
takes the entry as it is. If the entry starts later than a window's own start,
the window looks at `Asked`, the earliest start asked for when the entry was
read. If `Asked` is at or before the window's own start, bunki-core refused that
start, and the window takes the entry in place of what it held. Otherwise its
start hasn't been read yet, and it keeps what it shows. An entry's start
never moves later while it lives. `Asked` is part of the entry's value, so a
refused start is a commit of its own. Each entry also carries an id for its record, made from the file's identity, a count
of the times bunki-core saw it get shorter and a value made when bunki-core
starts. So it's new whenever the file is replaced or gets shorter, and after a
restart, which may have missed either. A window names that id with its
start, and when the entry comes with another one the window takes it whole and forgets its
start. A start that names another record counts as no start, and isn't in
`Asked`.

The hub inside the worker is a plain module. In a browser without shared
workers the page runs it itself, one stream per window, which is right for the
one or two windows such a browser would have.

#### Alternatives Considered

**A stream per window.** Rejected on the trial above: it stops working at the
sixth window.

**`EventSource` (server-sent events).** Rejected: it can't send a header, so
the credential would go in the address, where logs and history keep it. Its own
reconnection brings a replay number this design doesn't need.

**A WebSocket.** It has its own, larger connection limit, so six windows would
fit. Rejected: the standard library has no server for it, so bunki-core would
hold a hand-written frame parser, and a browser can't set a header on it
either.

**A held request that answers on the next change.** Rejected: it takes a
connection just as a stream does, so it needs the same worker, and adds a round
trip and a gap between answers to cover.

**The change counter that exists, widened.** `/api/changes` answers a number
the page reads each second. Rejected: it's still a timer in every window, a
second is half of what a stop has and all of what a sent message has, and it
says that something changed, not what.

**The desktop app's main process holds the stream and passes it on.** Rejected:
main would have to hold the credential and a new function would cross into the
page, both of which the app avoids today, and the page would stop working in a
browser. It's the fallback if a later runtime drops shared workers.

**One window leads and the others listen to it.** Rejected: the leader can be
closed, hidden or busy, and handing over is code whose failures show only with
several windows.

### Decision 5: How the page is divided and what each part keeps

Resolved inline.

React redraws what depends on the state that changed. Today that's one
component at the top. The page also remounts the conversation on every
selection, which empties it and drops the text in the message box.

#### Chosen: a store outside React, parts that subscribe to keys

`ui/src/store.ts` holds the entries the worker sends, outside any component. A
commit is applied whole, then each subscriber whose key or derived value
changed is told once, so one commit is one redraw. An entry is replaced only
when its content differs, and the parts of a value that didn't differ keep
their identity.

Parts read it through two hooks built on `useSyncExternalStore`:
`useEntry(key)` for one entry, and `useDerived(name)` for a value worked out
from several, such as the arranged list or "Waiting on you". A derived value is
worked out once per commit that touched what it reads, compared by content with
the last one, and kept when equal. The arranged list holds ids, places and
counts only. Each row then reads its own session.

| Part | Reads | Keeps for itself |
|------|-------|------------------|
| Row | its session, its place, the names its wait line needs | nothing |
| Session list | the arranged list | scroll position, collapsed trees, Tree or Flat |
| Waiting on you | the band | nothing |
| Conversation header | its session | a removal in progress |
| Conversation | its status and the ids of its items | reading position, whether tool calls show |
| Conversation item | one item | nothing |
| Message box | whether it can be messaged and what sending would do | nothing: its text is a draft |
| Step line | the steps | its fold |
| Home view | the band, the summaries of the sessions it lists | nothing |
| Top bar | the workspace's name, the connection | nothing |

Each part is wrapped in `memo`, so it redraws only for what it reads.

**Kept across selections**, in the page's memory: the drafts of every session,
and the conversations the window has shown. The ten most recently opened keep
their items, reading position and tool-call setting, and an older one is
dropped. Selecting one of them draws it in the same redraw. The window's
interest then names it with the start it holds. The feed sends it from that
start, however many items follow, as today's read does, and the page puts it in
place of its copy in one redraw, in which an item that didn't change isn't
drawn again. The page keeps drafts and conversations apart from the feed's
entries, so a reconnect touches neither.

A message handed back by bunki-core is written to the draft first. Only then
does the page ask bunki-core to forget it, so a window closed in between shows
it again next time. When two windows show the session, both may write it. The
one bunki-core tells that it's gone already takes the text out of its draft
again, unless the person has changed it. A window that got no answer the first
time it asked keeps the text whatever it's told when it asks again, since its
own request may be why the message is gone. The text may then stand in two
windows, which is better than in none.

**Ages** come from one clock on the page that ticks every 30 seconds and
redraws only an age whose words changed. That isn't a change to session content
and it isn't counted as one.

**The home view** shows a request, a notice or a last line for each session
that waits or ended its turn. All three are in the session's own entry, so it
reads no conversation. bunki-core reads the end of a conversation at each stop
to fill them in, and again when a record that was still being written moves.

**Notifications** go to the main process when what the band shows changes,
instead of at the end of each cycle: snapshots at least 1.25 seconds apart,
since main drops one that comes within a second of the last, the last one
always sent, none before main has the list of sessions, each need's read time
being when its change reached the page, and its age counted to that time. A
page waits 1.25 seconds after it loads before its first snapshot, since main
may have had one from it just before a reload. The rule that decides what to
show stays as it is, and it already ignores a need it has seen in the same
state. A test sends snapshots through `NotifyState` with uneven delays and a
reload, and loses none.

**The redraw count.** Each part calls `useRedrawCount(part, id)`. With
`bunki.redraws` set to `1` in the window's `localStorage` when the page loads,
it counts the part's committed redraws, and `window.bunkiRedraws` reads them.
Otherwise the hook does nothing and nothing is defined.

#### Alternatives Considered

**A state library.** Rejected: React has the one hook this needs, and the page
has two dependencies today.

**Keep the state in `App` and wrap the children in `memo`.** Rejected: `App`
itself still runs for every change, and the values it passes down are made anew
each time, so `memo` would compare unequal.

**React contexts, one per kind of content.** Rejected: a context redraws every
reader when it changes, so one session's change would redraw every row.

**Keep a hidden mounted conversation per opened session.** Rejected: ten full
conversations in the page cost memory and layout for each window, and each
would go on redrawing unseen.

**Keep ten conversations live in the feed.** Rejected: it multiplies what
bunki-core reads and sends for content nobody is looking at, when catching up
on selection fits the second allowed.

### Decision 6: How a sent message shows

Resolved inline.

A send waits for a listing, then for niwa, then for the harness to write the
message, then for the page's next read. The person sees nothing in the
conversation until all four are done.

#### Chosen: the page shows it at the press, bunki-core keeps it until it lands

At the press the page puts the message in the conversation as the person's own,
"on its way", under an id it makes up, and sends that id with the message.
Nothing waits on bunki-core for that.

bunki-core looks the session up in the record, not in a new listing. The record
is good enough because niwa checks the session again itself, under its own
lock, and refuses with the reasons bunki already words. Two things are done
fresh: the mark is worked out from the harness's files at the send, since how a
message is sent depends on it, and a session the record doesn't hold gets one
listing before the send is refused as unknown. A session bunki knows can't be
messaged is turned away as it is now, before niwa is asked. Nothing asks
whether bunki runs the session or started it.

bunki-core then keeps the message in the session's `talk` entry with its state,
so a reload or a lost connection doesn't lose it:

| State | When |
|-------|------|
| on its way | niwa hasn't answered |
| taken | niwa took it and the conversation record doesn't hold it yet |
| held | niwa said the session is busy, so bunki holds the message for the turn's end as it does today; it moves to the held messages in the same commit and can't be put back from here |
| refused | niwa or bunki refused it, with the sentence shown today |
| unknown | the answer couldn't be read, or bunki-core never answered the page |

A send cut off as bunki-core stops isn't unknown: as today, it's a handed-back
held message after the next start. One that arrives during the stop is held.

When a new prompt in the record is the message, that item carries the message's
id and the kept copy goes in the same commit, so it's never drawn twice. It's
the message when the text is the same after the reader's own cleaning (what
niwa puts ahead of it, a command's tags, space at the ends), the prompt was
written after the send began, and no earlier send took it. If a single taken
message is open and a prompt no send matches appears after it, the two are tied
after 5 seconds, so a text the harness rewrote doesn't stand twice. An unknown
message that turns up in the record settles the same way.

The page owns the message until bunki-core shows it holds the id. If the send's
request breaks, the page sends it again with the same id once bunki-core can be
reached, for up to 15 seconds. The answer says what became of the message, a
hold included. Without one, or when a restarted bunki-core refuses the
credential, the page marks the message unknown and sends nothing more by
itself.

A second request with an id bunki-core already has waits for the first one's
outcome, gets the same answer and sends nothing. It remembers each id and its
outcome, without the text, for an hour after the message settles, however it
settled. An id is 32 hex digits. A session keeps at most 50 messages on their
way or taken, and 1 MiB of text over all it keeps. One more is refused before
niwa is asked, so none that niwa hasn't answered is ever dropped. A send that
names no id, as today's page makes, isn't kept.

A refused or unknown message offers to put its text back in the box, which adds
it to the draft, or to dismiss it. Either then removes it with `DELETE
/api/tasks/{id}/sent/{message}`, which takes only a message in one of those two
states. Messages sent with "when the turn ends" are held messages and show
where they show today. One becomes a sent message, already taken, only when
niwa takes it. Until then, and if it's handed back, it stays a held message, so
it never moves back and forth while niwa calls the session busy.

Today, holding a new message replaces one that was handed back, and taking one
out takes whatever is there. With drafts filled from bunki-core that could lose
a text no window has yet. So a session's file keeps both, each with an id of
its own, and a request to take one out names its id. A request with no id, as
today's page makes, takes the one shown in the field that page reads, which is
the handed-back one while there is one. A message handed back while an earlier
one is still there joins it under a new id, so a window that has only the first
text can't have both forgotten. A new message too long to join what's already
handed back, within today's limit for that, is refused as one that's too long
is today. That's for a message the person still has. A send cut off as
bunki-core stops is handed back whatever its length, since nobody is left to
refuse it to. As today, it takes a message still waiting with it, which would
otherwise be sent after it. The direct sends one session has on their way hold
at most 1 MiB of text between them, whether or not the page gave them an id,
and one more is refused before niwa is asked. The file's read limit grows to
hold both messages and that much text as the file encodes it, where a
character of markup takes several bytes. While what's handed back is
over today's limit, a new send is refused before niwa is asked, so another stop
can't add to it.

#### Alternatives Considered

**Show the message when niwa takes it.** Rejected: niwa's answer can take
seconds, and the second counts from the press.

**Keep it on the page only.** Rejected: only bunki-core sees the raw record, a
reload would lose it, and matching would be done on text already cleaned for
display.

**Always list before sending, but list faster.** Rejected: a listing that hangs
would still hold every send.

## Decision Outcome

bunki-core keeps a record of what its windows show and looks for changes
itself. One loop stats the harness's and the workspaces' files four times a
second and runs niwa or koto only when a file it depends on moved, on the two
slow listings that stand behind that, and on koto's needs and steps, which have
no cheap sign yet. The end of a turn is held for up to a second and a half
while koto is asked what the session waits for, then goes in as one commit. A
permission request, a question or a dialog goes in at once. Commits go out on
one streamed answer that a shared worker reads for every window. The page keeps
them outside React, and each part redraws for its own entry.

The parts need each other. The record gives the held stop somewhere to wait.
The commit carries it to the page in one piece, and the page's store turns one
commit into one redraw. What windows say they show decides what koto is asked,
which keeps many windows as cheap as one. And because the record always holds
the last good answer of each source apart from the others, a listing that hangs
changes one flag on one entry.

The choices to look at again are named with their triggers. Needs and steps
leave their timers when koto can say they changed. The marks' files give way to
niwa's own answer when it reports whether a session is working. The shared
worker gives way to the main process if the runtime drops it.

## Solution Architecture

### Overview

```
harness files ─┐
niwa ──────────┤  watch loop   ┌─ store ─┐  POST /api/feed   ┌─ shared worker ─┐
koto ──────────┼─► looks, asks ─► commits ├──── one stream ──►│ latest entries  │
bunki's own ───┘  holds stops  └────▲────┘                   └──┬─────┬─────┬──┘
state                               │ interest                window window window
                                    └──────────────────────── store.ts, parts
```

### bunki-core

**`core/internal/store`** is memory and nothing else: no files, no processes,
no clock.

```go
type Key string // "session/<id>", ...

type Commit struct {
    Seq  uint64
    Put  map[Key]Value
    Drop []Key
}

func (s *Store) Commit(put map[Key]Value, drop []Key) (seq uint64, changed bool)
func (s *Store) Get(k Key) (Value, bool)
func (s *Store) Reader(in Interest) *Reader // Next(ctx) (Line, error), SetInterest

type Interest struct{ Windows []Window }

type Window struct {
    Workspace string
    Open      string // a session's id, or empty
    Start     *int64 // of the part of its conversation the window holds; nil for none, since 0 is the record's start
    Record    string // the id of the record that start is a place in
    Silent    int    // seconds since it last answered the worker; 0 while it answers
}

// Line is one line of bunki.feed/v1.
type Line struct {
    Kind  string        // hello, commit or beat
    Feed  string        // hello's id
    Seq   uint64        // a commit's number
    Whole bool
    Put   map[Key]Value // whole values, never a conversation
    Talks map[Key]Tail  // every talk/<id> goes here
    Drop  []Key
}

// Tail is a conversation as the feed sends it.
type Tail struct {
    Head  Talk       // everything but the items: Record, Start and Asked, the earliest start asked for, among them
    Keep  int        // items kept of what this feed last sent for the key
    Items []TalkItem // everything after them
}

// TalkItem is an item with its place in the record.
type TalkItem struct {
    pagedata.Item
    At *int64 // where its line starts in the record; nil for a line of bunki's own
}
```

A `Reader` keeps its interest, the keys changed since its last `Next` and, for
each conversation, the start and commit it last sent. It never keeps values, so
what a slow reader costs is bounded by the number of entries. `Next` returns
their latest values as one commit. Because each commit holds the store's lock
for all of its entries, a reader sees all of one or none. That lock is the
innermost: no source, request holder or marker is called while it's held.

Some of what bunki-core needs to act has no place on the page: niwa's whole row
for a session, with its instance folder, and the raisers' names as koto wrote
them, in the type only the needs read may make. `watch` keeps those beside the
store and changes them in the same step as the entries they go with. None is in
an entry, so none can reach the feed.

Lookups that bunki-core makes for itself go there and not to niwa. The
held-message loop, presence, a permission request's match, its answer and
removal find a session by id, and each can tell "not listed" from "not listed
yet" and "the listing failed". A person's act that misses sets off one listing
and waits for it. So a hanging niwa holds up neither a send nor Allow once and
Deny.

**`core/internal/watch`** fills it.

| File | Does |
|------|------|
| `watch.go` | the tick, the order of looks, start and stop |
| `looks.go` | the lookers: stats and compares, through `fsread` alone |
| `status.go` | marks, through the `marks.Marker` everything shares |
| `stops.go` | open stops, their reads and their clock |
| `listing.go` | when to list, what a failed or slow listing sets |
| `lineage.go` | when to read lineage, trees and their tops |
| `talk.go` | open conversations, sent messages, closing messages |
| `koto.go` | needs, waits, modes, raisers and steps: queues, slots, cycles |
| `open.go` | which conversations are open over all feeds, when a crashed window stops counting, and telling the holders of requests and questions |
| `hosted.go` | sessions whose process bunki holds |

`watch` takes its sources as functions, so its tests run on a fake clock with
fakes for each. The marker reads the harness's folder itself today and says
only "working" until a stop settles. It gets a second way in, which takes
records already read and says, for an idle session, since when, whether the
turn-end line is there and whether work is still running. While bunki holds a
permission request the loop looks about once a second, and the request table
counts the readings it's given to tell that one was answered in the session. It's
given a wait at once, and a reading without one only after 5 seconds of looks
that all lacked it. Two readings without a wait close a request, a rule made for
readings a page refresh apart, and two a second apart could close one that's
still open. The conversation is put together by the code that does it for the
route today, permission lines included. That code moves out of `api` so that
both can call it.

The readings that close a request answered in its own session count from the
first look that finds it held, as today's first reading of the marks does,
whether or not a window shows it. The request table notes that first look as the
card being handed out, so the note is no proof that a window showed the request,
and nothing here takes it for one. Where that matters, the signal is the
interest: a window that still answers has the conversation open. Tying the
readings to a window would leave a request
nobody was sent standing after it was answered in the terminal: its session
would read Waiting, its held messages would wait, and its next request would be
turned away, for up to 45 minutes. Closing one that way sends the session no
answer, so nothing is lost by it, and the request table stays as it is.

**Life of what's kept.** A session's entry lives while niwa lists it. One that
leaves the list while a window has it open keeps its conversation until no
window does, with "no longer listed" on it. Conversations, needs, raisers and
steps live while some window's interest covers them and 30 seconds more. What
the id of a conversation's record is made from, and the file's last size, are
kept beside the store for as long as the session is listed or a window has it
open, so the id outlives the entry. Sent messages go when they're matched, put
back or dismissed, and one niwa took goes after an hour if the record never
holds it. They keep their session's `talk` entry until then, whatever windows
show. Nothing is written to disk that isn't today.

**`core/internal/api/feed.go`** serves the feed, the interest and
`POST /api/refresh`, which runs a listing and a lineage read for a workspace
and reads the open session's wait again, for the Refresh control. It's a sign
for the failed wait and mode reads of the sessions that window shows as well.
Its body names the workspace and, when the window has one open, the session. The
answer is 204 at once, and what it finds comes over the feed.

- All three need the credential and the page's exact origin, like every request
  that changes something.
- At most 32 feeds are open; one more is answered 503. An interest names at
  most 20 windows in at most 64 KiB. A workspace niwa doesn't list is ignored,
  and so is a session it doesn't list, unless the record still holds its
  conversation. At most 32 different conversations are open over all feeds, and
  one more reads as busy until a place is free, when it's read with no click.
  Its entry has the status `unreadable` and says that too many conversations are
  open, so the page needs no status of its own for it.
- Conversations are read two at a time, as now, each once however many windows
  show it. Earlier messages share the two, and closing messages wait behind
  open conversations. A start the record has no window at gets the latest
  window, as now.
- Each write sets its own 5-second deadline, since the server's own limit on
  writing would end a stream after ten minutes. Its limit on reading a request
  ends with the request's body, and a test holds a feed open past that limit.
- When the server's context ends, the feed's write deadline is set to that
  moment, and no later write moves it. So a handler stuck in a write returns at
  once, and a stop waits on no stream. The watch loop's niwa and koto runs end
  with the same context, and the shutdown waits for them as it does for today's
  reads.

### The page

| File | Does |
|------|------|
| `ui/src/feed/hub.ts` | reads the feed, reconnects, keeps the latest entries, serves windows |
| `ui/src/feed/worker.ts` | runs the hub in a shared worker |
| `ui/src/feed/client.ts` | a window's side: its interest in, its commits out |
| `ui/src/store.ts` | entries, derived values, subscriptions |
| `ui/src/kept.ts` | drafts, opened conversations, sent messages |
| `ui/src/redraws.ts` | the redraw count |

The worker is a second entry point of the page's build, under a name with its
content's hash that the page's HTML carries. It's served from bunki-core's own
origin, which the content policy already allows. A new version of the page has
a new worker, so the two can't disagree about the format.

`poller.ts` and `needsPoll.ts` go. Asking stays for what isn't session content
and happens on an act: workspaces, kinds to start, making a workspace (whose
1-second read runs only while one is being made), earlier messages, sending,
answering, removing. The page still says every 10 seconds that a person is
there, which tells bunki-core something rather than asking it.

### One stop, from start to end

1. A session raises a question in koto, says what it waits for and ends its
   turn. The harness writes an idle status record and the turn-end line.
2. The next look, at most 250 milliseconds later, sees the record and opens a
   stop. The wait read starts. The stop is settled at the first look that finds
   the turn-end line as well.
3. koto answers. One commit puts in the session's entry with its new mark and
   its line.
4. The feed writes the commit, the worker passes it to the windows on that
   workspace, and one row redraws. The band's content may have changed too, and
   then it redraws with it.
5. The tree's needs are read next. `needs/<top>` changes in a second commit,
   and the need joins "Waiting on you".
6. If the 3-second rule settled the stop and the session's last reply is
   written after it, the look that sees the record move reads its end again. The
   closing message changes in a commit of its own, and only the home view
   redraws.

### When something fails

| What happens | What's committed | What the person sees |
|--------------|------------------|----------------------|
| The listing fails, or its 10 seconds run out | `list` says since when it's out of date and why; entries stay | the list says it's out of date and that niwa didn't answer; everything else goes on |
| The first listing hasn't answered | `list` says it's waiting for niwa | the list says so |
| The lineage read fails | `lineage/<root>` says so; who started whom stays | sessions keep their places |
| A needs read fails | the needs stay, marked as not read | today's line that some can't be read |
| A wait or mode read fails | the entry says it can't be read, at the first failure; it's tried again after 5, 10, 30 and 60 seconds, then every 5 minutes until it succeeds, and a sign starts that over | today's words for it |
| A workspace's or the harness's folder doesn't answer a look | `list` names that workspace, or every one, as out of date until it does; entries stay | the list says it's out of date |
| koto's folder doesn't answer a look | the waits and modes say they can't be read until it does; the answers they had are kept | today's words for it, then those answers again |
| A steps read fails | that answer says it can't be read, until the next cycle | today's words for it |
| A turn's last reply is written after its stop was shown | the closing message by itself, read again when the record moves | the home view's last line put right; the mark and the wait line stay |
| The conversation can't be read | the `talk` entry's status | said once; looked for again only when its file appears or changes, or the person opens it again |
| The feed breaks | nothing | after 10 to 15 seconds, the lost-connection line; the page keeps its rows and conversation, with every mark Unknown and Start and Send off, as today, until there's a feed again |

A failed listing is tried again after 5 seconds, each time as a new niwa run,
and an answer is committed as it arrives. The marks of listed sessions go on
changing while niwa doesn't answer, since they come from files.

### Room for one workspace

Workspaces are named in one place, the scope `watch` is given: today every
workspace niwa lists. Everything the loop looks at or asks for starts from a
workspace in that scope, and every session's entry names its workspace. To hold
one workspace, the scope names one, and the listing's answer is cut to it. The
feed, the worker and the page don't change, since a window already asks for the
workspaces it shows. A test fills a store from two workspaces' files with a
scope of one and finds nothing of the other's.

### Where each requirement is met

| What's asked | Met by | Checked by |
|--------------|--------|------------|
| A stop's mark and wait line together within 2 seconds, and nothing else moves (R3, R6) | a hold committed at once, a turn's end held (Decision 3), one commit, one entry per session | a stop on each kind of hold and an ordinary turn end, timed end to end; redraw count of the other rows zero |
| 5 seconds with no turn-end record; the mark alone in time when koto or niwa is slow (R4) | the 3-second rule and the 1.5-second limit | an interrupted turn; koto, then niwa, slowed to 2.5 seconds; and no turn-end line together with two slow koto reads |
| The need follows in one further change (R5) | needs as their own entry, the stop's tree read first | the same run, with scroll position and rows compared |
| A changed session redraws its row and its open conversation only (R1, R2) | entries, derived values kept when equal, `memo` | the redraw count over twenty rows, the message box and the panes |
| Drafts, scroll and selection survive; untouched rows keep their words (R6, R7, R8) | state kept outside the parts; ages never stored | three sessions changing under a half-typed message; samples over five minutes |
| Opened conversations at once, brought up to date in a second (R9) | conversations kept on the page, the interest's start | ten sessions, twice round, no empty pane drawn |
| A sent message within a second of the press, once (R10) | shown at the press, matched by id | a send with niwa slowed to 5 seconds |
| A send doesn't wait on a listing (R11) | lookup in the store | a send, and a permission answer, with the listing hanging |
| A reply within 2 seconds of being written (R12) | a stat of the open record each tick | an appended item, timed |
| An idle window starts no niwa or koto process for state or turns (R17) | signs instead of timers, but for one mode read as a lease of bunki's ends | ten idle minutes with the runs counted by kind |
| A listing that hangs marks the list and recovers by itself (R13, R14) | the `list` entry, retries after 5 seconds | a hanging, failing and unreadable niwa; one that hangs from the first load; a failing koto and a failing lineage read |
| A conversation that can't be read is asked for once (R15) | its status in the entry | one minute on a missing record, then the record appears; opened again with no sign from the record, it's read once more |
| Lost connection only when bunki-core can't be reached (R16) | beats and the worker's retries | the connection cut and restored, with every mark Unknown and Start and Send off meanwhile |
| Asked once for all windows; six windows keep the times; twenty show every change (R18, R19) | the store, one feed, the interest | three windows against one, by processes; six and twenty windows; a window killed without a goodbye, whose reads end within 30 seconds |
| Sessions bunki runs itself (R21) | `watch/hosted.go`, `watch/open.go` | a stand-in process and no harness file read for its state; a request and a question in its entry, answered from the page; two windows on one workspace with a request in each one's conversation, where closing one lets only its own run out; a crashed window, where a request or a question that came in since is let go by 30 seconds |
| Any listed session can be messaged (R20) | the send never asks who runs it | the terminal-session run that exists today |
| Noticing under 1% of a core (R26) | stats only | the idle benchmark on 50 sessions |
| Redraws counted, off by default (R22) | `redraws.ts` | on and off, in the packaged app |
| Nothing else changes, on the standard library, behind the same guard (R23, R24, R25) | the documents, rules and words carried over; `net/http` alone | the checks on what the window does today; `readonlycheck`; the sentinel; a stop with a stalled reader and one with a hung look |
| Room for one workspace, small landings, earlier designs amended (R27, R28, R29) | the scope, the phases, the notes | the two-workspace test; each step's own run; the notes themselves |

### Issues this settles

- **bunki#66**, a conversation answered 404 is asked for forever: settled by
  the page's move to the feed. The status is in the entry and nothing asks
  again.
- **bunki#103**, the home view reads every waiting session's conversation:
  settled by the same move. What it needs is in each session's entry, filled in
  by bunki-core at each stop.
- **bunki#69**, on macOS the list stays on niwa's timeout for minutes after the
  system's prompt is allowed: the words are settled, since the list says it's
  waiting for niwa and the connection line stays out of it. Recovery is a new
  niwa run within 5 seconds of a failed one, with its answer shown as it
  arrives. Why the old retries went on failing after the prompt was allowed
  isn't known, so the issue closes only once someone tries it by hand on a Mac
  with the folder on a removable volume.

### Earlier designs this amends

Four designs chose asking on a timer over telling the page, and one chose not
to read waits in bunki-core. Each gets a dated note at the decision that names
this design, in the pull request that brings this document. Their other
decisions stand.

| Design | What it said | Why it no longer holds |
|--------|--------------|------------------------|
| `DESIGN-bunki-read-only-page.md` | Server-sent events need a change source, file watching or a hook, that the slice doesn't build. Later file watching uses `fsnotify`. | The change source is the loop in Decision 2. It stats, so no module is needed, and `fsnotify` would break the rule against them. |
| `DESIGN-bunki-start-and-talk-to-task.md` | A stream is a second transport and a long-lived connection to guard, for bounds the poll already meets. A faster poll has no requirement asking for it. | The bounds were 5 and 10 seconds and are now 1 and 2. The guard's rule is the same header and origin, and one connection serves all windows. |
| `DESIGN-bunki-permission-requests.md` | A push stream for cards is faster than the limit needs, and a second kind of connection for the guard and the shutdown to handle. | A request now shares its session's one change, and the stream exists for everything, not for cards. The handler ends with the server's context, so the shutdown waits on nothing new. |
| `DESIGN-bunki-make-workspace.md` | Server-sent events for progress would reverse the earlier decision for one view, with its own reconnection and guard handling. | The reversal is no longer for one view. The 1-second read stays: it runs only while a workspace is being made, and progress isn't session content. |
| `DESIGN-window-waits.md` | A sweep in bunki-core needs a 2-second poll and a store of results, keeps answers past their request, and guesses what a window shows. | There's a store, a wait is read on a sign and not in a sweep, an answer is kept because the signs that could change it are watched, and windows say what they show. |

`DESIGN-window-needs.md` paces the needs reads from the page and keeps nothing
in bunki-core, so that a kept answer never stands for a failed one. The cycle
moves to bunki-core with its numbers. The rule stays: a failed read marks the
entry, whatever answer it goes on showing. That design gets a dated note too.

## Implementation Approach

The core's steps touch no page file, but for one new test file with the cases
both sides share, and can start at once. Phase 6 adds files the page doesn't use
yet and doesn't wait either. The page's steps from Phase 7 on wait until the
list of what the window does today, which bunki#286 brings, is merged with its
checks, and until the page work now open in other pull requests has landed.

The phases group the work by subject. Some parts are built out of their order.
The hold on a stop, from Phase 3, comes after the feed, so its limits can be
timed end to end on the stream in the same step. No window reads the feed before
Phase 7, so nobody sees a stop arrive in two commits meanwhile. The ids of held
messages, from Phase 4, come before Phase 2: they need nothing else here, and
Phase 2 changes the same routes. The sent messages of Phase 4 come after the
feed, and the time one takes to arrive is measured with them. The page's own
store, from Phase 6, waits for nothing and is built early, so the session list
can move to it as soon as a stop shows whole.

### Phase 1: The record

`core/internal/store` with its origins table, commits, readers and interest,
and its tests. Nothing uses it yet.

### Phase 2: Listing, lineage and marks

`core/internal/watch` with the tick, the lookers, listing, lineage and status,
started from `main.go`. Lookups in the API move to the store, so a send, a
removal, held messages, presence, the request match and a permission answer
stop waiting on listings. The routes the page reads answer as before: each list
request still has a listing run for it, by the loop's one runner, so the page's
Refresh works as it does and the store gets every answer. Its marks are worked
out afresh for each request, as now, since the store's may be a look old. Both
go with the routes. The tests that count a listing per lookup are moved to the
loop here, with their limits kept. This shortens a send for the page as it is.

### Phase 3: Stops, waits, modes, needs and steps

The hold in `stops.go`, and `koto.go`, with the shared cases for tops and
raisers. None of it waits for the timing of the turn-end line. That has to be
settled before the 2 seconds are claimed for an ordinary turn's end, and until
then the comment in `marks.go` that gives one says it isn't. Two tests in
`core/internal/watch` hold what the row shows whatever that timing is:
`TestLateTurnEndLineShowsMarkAndWaitTogether` and
`TestMissingTurnEndLineSettlesAfterThreeSeconds`. A third,
`TestLateReplyPutsClosingMessageRight`, writes the reply at 4 seconds and finds
the closing message alone committed again. koto is asked only for what
some feed's interest covers, so until the page has a feed this runs in tests
alone, and a test holds the list route's marks to the times they had.
While the old routes stand, they and the loop take koto's slots from one place,
so a page still asking doesn't double what runs, and a stop waits for the runs
of both.

### Phase 4: Conversations and sent messages

`talk.go`: open conversations, closing messages, kept sends and their matching,
removing a refused one, and a handed-back message kept beside a held one. The
message route takes the page's id, and answers a page that names none as it
does today. The route that takes a held message out takes an id too, and
without one takes the message today's page shows.

### Phase 5: The feed

`feed.go`, its schema and shutdown, Refresh, and `open.go`, with end-to-end
times for a reply measured on the stream, a stop's once the hold is in and a
sent message's once Phase 4 brings those, idle processes counted and six readers
at once. Its tests cover a conversation that gains an item, one whose middle
changes, a new `whole` commit, a second window with an earlier start, an entry
dropped and made again, a start that names another record, and a reader that
fell behind. The phase also adds the method `permreq.Hosted` needs for a crashed
window. `TestCrashedWindowLetsItsRequestsGo` in `core/internal/watch` has a
window stop answering and a request come in at second 10, and finds it let go by
second 30. One that came before keeps its time, and one whose conversation
another window has open stays. Telling the holder of a terminal session's
question waits for bunki#255 to merge, and the test covers a question from then
on. The method and its test may come as late as that, since no window takes a
conversation from the feed before the page moves over, but they come before
Phase 9.

### Phase 6: The page's store and worker

`feed/`, `store.ts`, `kept.ts` and `redraws.ts`, built and tested on their own,
unused by the page.

### Phase 7: The page moves over

The list, band and home view first, with needs, raisers, waits and modes
together, since the raiser route answers only for names the needs route has
just given. Then the conversation, the message box and the step line. Each part
reads the store, and the window works after each. The tests that pin the timers
are rewritten to feed commits; what they check about words, order and behaviour
stays.

### Phase 8: What nothing uses goes

The page's pollers and the read routes only they used, with the limits on them.
By then Refresh calls `POST /api/refresh`, and the page checks a stored
credential with `GET /api/run-as`, which runs no niwa. Both moved in Phase 7. The
limits all go
but for the two conversation reads at a time, which stay for the feed and
earlier messages. The tests that read those routes, the promptness and load
runs among them, are moved to the feed with their limits kept.
`docs/bunki-core.md` and the notes under `docs/notes/` describe the new
arrangement. Each step that changes behaviour updates its own part of them.

### Phase 9: Sessions bunki runs itself

`hosted.go`, once bunki-core opens the session manager, which it doesn't yet,
and the manager's list gives each session's workspace and name. It also waits
for bunki#231, which has bunki-core serve these sessions' requests and questions
and take the answers to them. It needs the feed, with the method for a crashed
window, and nothing from the page's steps, so it can land before or after them.

## Security Considerations

bunki-core listens on 127.0.0.1 and the page is the only client it's meant for.
This design adds one long-lived answer, a worker that holds the credential,
more session content kept in memory, and more paths looked at. It adds no
program, no outbound connection and no dependency.

**Who can read the feed.** It carries what every session says, so it's guarded
as the routes it replaces are, and more strictly than a read: the credential,
the page's exact origin and the host check. The credential stays in a header
and never in an address. A web page in another browser tab can't read the feed,
since its origin is refused before anything is written, and another program on
the machine needs the credential.

**The worker holds the credential.** A shared worker can be reached only by
pages of its own origin, which are bunki's own windows, and those already share
the credential through `localStorage`. The worker keeps it in memory, sends it
only to bunki-core, and never passes it to a window. When bunki-core restarts
with a new credential the worker's is refused. It then takes the one the next
window hands it, and it never tries a refused one again. The content policy
isn't widened: `default-src 'self'` already lets the page start a worker from
its own origin and nothing else.

**What a client can make bunki-core do.** An interest starts koto processes, so
it's bounded: at most 32 feeds, 20 windows each, 64 KiB, 32 different
conversations over all of them read two at a time, and only workspaces and
sessions niwa lists or whose conversation is still held. A window that has gone
stops counting within 30 seconds, unless its worker hangs and keeps the feed.
The slots on koto reads hold whatever the interest asks for. A reader that stops
reading costs a set of keys and is cut off after 5 seconds.

**What a stop does.** Every feed and every process the loop started end with
the server's context, inside today's shutdown limit, so no niwa or koto run is
left behind. A feed stuck in a write is let go by its deadline, and a look
stuck on a volume isn't waited for.

**Paths.** The loop looks and reads only through `fsread`. A look follows no
link in the last part of a path, and a read opens regular files alone. Paths
are built from the workspace folders niwa lists, the harness sessions' ids
already checked against bunki's rule and koto's own folder. A koto session's
name taken
from a wait answer is held to koto's name form, which has no separator, before
it's part of a path. That check yields a path and nothing koto can be run with,
so the rule that only the needs read makes a name for koto stands. A name off
that form is never looked at. No file under koto's folder is opened, and the
folder isn't listed.

**A session can write its own signs.** A session runs as the same user, so it
can touch the files bunki watches. That can make bunki-core ask niwa or koto
more often, up to the same limits: one listing at a time, at least 2 seconds
from the end of one to the start of the next that no person asked for, and the
koto slots. It can't make bunki-core run anything else or read anything
new.

**Permission requests.** The card reaches the page by the feed and is answered
where it's answered now, with the request's id and, for a shortened text, the
digest of the whole. A window that shows a card already answered gets the same
refusal as today. A window that crashed counts as having its conversation open
for up to 30 seconds, so a request of a session bunki runs itself, or a terminal
session's question, that comes in that time is held as if someone could see it.
When the time runs out and no window has the conversation open, it's let go at
once, not kept for the rest of its hold. Under a worker that hangs and keeps its
feed, it's kept for that rest.

**Sending.** Taking the session from the record instead of a new listing
doesn't loosen who can be messaged: niwa checks the target again as it takes
the message. The message goes to the harness session's id, never its name.

**Content kept.** Open conversations stay in bunki-core's memory while a window
shows them, and sent messages until they're in the record, with a limit on
their number and size, and nothing new goes to disk. The worker's copy and the
page's drafts are in memory and end with the app. The redraw count holds part
names, session ids and numbers.

**Text from sessions** is escaped, cut and drawn as text by the code that does
it now.

What's left is what's true today: another program running as the same user can
read the harness's files and the page's stored credential directly, and nothing
here changes that.

## Consequences

### Positive

- A stop, a need, a reply and a sent message each reach the window as one
  change, within seconds, in every window.
- An idle bunki runs no niwa while everything can be read, and koto only for
  needs and steps. Windows after the first cost no process.
- A send no longer depends on a listing, from the second step on.
- What each source failed to answer is said where it matters.
- When niwa or koto learn to say that something changed, one row of the loop's
  table changes.

### Negative

- bunki-core now holds state that can be wrong for as long as a sign is missed.
  For the list, until the next listing that something else runs, or Refresh; for
  a wait line, until the next sign, the person opening the session, or Refresh.
- Signs rest on where niwa, koto and the harness keep their files. A release
  that moves one makes bunki slow to notice, without an error.
- For a while both ways exist: the feed is served and the page still asks.
- After a turn a session goes on reading Working until the turn-end line is
  there and koto has answered or run out of time, and without the line for 3
  seconds or more, as today.
- The 2 seconds for an ordinary turn end rest on a timing of the harness's that
  has yet to be established.
- A shared worker is a second place where page code runs, and its errors don't
  show in a window's console. No event tells a window that it died.
- In a browser without shared workers the page reads the feed itself, so one
  that's slow with a long line can lose it after 5 seconds, and then reads it
  anew (bunki#444).
- A shared worker that's itself slow with a long line, on a very busy machine
  for instance, wasn't tried.
- Tests that pin the timers have to be rewritten.

### Mitigations

- What bunki takes from niwa's answers has a sign, but for the few changes the
  note names, and a test changes each while the clock runs nothing. A listing runs
  each minute while something can't be read, opening a session reads its wait again
  when the answer is old, and the end-to-end tests use the real tools' recorded
  layouts for each sign.
- A sign that a watched folder is missing where a workspace has sessions is
  logged once on standard error, so a moved layout is noticed.
- Phases are ordered so that the time both ways exist starts only with the
  page's steps, and the last step removes the old one.
- The hub is a plain module tested without a worker, and passes its errors to
  the windows.
- Behaviour tests keep their assertions and change only how content arrives, so
  a lost behaviour fails a test that already existed.
