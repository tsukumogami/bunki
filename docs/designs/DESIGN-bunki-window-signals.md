---
schema: design/v1
status: Planned
problem: |
  bunki-core can tell from files when a session's turn ends and when a wait or a
  mode may have changed, but not when koto's answer about a question or a workflow
  step would be different. koto writes a question in one of several folders, without
  touching the session's log, and says nowhere that it did. So bunki-core runs koto
  every 5 to 7 seconds for each tree and each open conversation, and niwa once a
  minute, and can't tell a quiet store from one it has stopped seeing.
decision: |
  bunki takes niwa's runs off the clock first, with a few more looks at files. koto
  is asked for one more of its wake files, one for the whole koto home, with a line
  for each changed question, step, session and link that names the session and never
  what a question says. bunki-core looks at that file four times a second, finds the
  tree from the sessions koto's last answer went through, and asks koto for that
  tree alone. Once a minute it compares the change times of koto's session files, so
  a missed line is found. When it can't hear, the record's timers run and the window
  says so.
rationale: |
  One file costs one look however many sessions there are, and the place in a tree
  comes from an answer bunki has anyway, so koto's line stays short and promises
  little. A line can be lost and an older koto writes none, so a line only ever makes
  bunki ask, and a look at files that starts no program stands behind it. Keeping the
  timers for the case with no lines makes bunki no worse than today at any point. The
  price is a rule koto has to keep at every new write path.
upstream: docs/prds/PRD-bunki-window-signals.md
decision_provenance: inline-resolved
---

# DESIGN: Changes that reach bunki's window when they happen

## Status

Planned

## Context and Problem Statement

The design of the window's record (tsukumogami/bunki#300, which this one builds on)
gives bunki-core one loop, `core/internal/watch`, that looks at files four times a
second and starts niwa or koto only when a file it depends on has moved. It leaves
two things on a timer because it found nothing cheap to look at: the questions of
each tree of sessions, asked for every 5 to 7 seconds, and the workflow steps of
each open conversation, every 5 seconds. It also runs niwa's listing, and its read
of who started whom, once a minute with no sign. That design names the way out for
the first two itself: when koto can say that questions or steps changed, that sign
takes the timer's place and nothing else moves.

So the technical problem is a sign, in three programs.

**In koto**, no one function sees every change. A transition passes through the log
append of `LocalBackend`, but a question is written by the decision store
(`src/decisions/store.rs`) with files of its own and no line in any log, and in the
folder of the session that writes it: an answer lands with whoever answered, not
with whoever asked. Sessions are made, linked, moved and removed in further places.
One command often makes several of these writes, and a reader woken by the first
would read an answer that the last one changes again. koto already has a kind of file
made for "look again", the wake files of `src/engine/wake_signal.rs`. They ring
sessions, one file for each, and never a person.

**In niwa**, everything bunki takes from a listing comes from files niwa replaces by
renaming, so their folder moves. The record's loop already looks at most of them. A
few have no look yet, and that's all the once-a-minute run is still for.

**In bunki**, following a sign is cheap. Knowing that the sign itself has stopped
isn't. A session may run an older koto than the one bunki found, and that koto
changes the store in silence, with a clean exit.

Words used below. A **tick** is one turn of the loop, four a second. A **slot** is the
right to run one koto process; the record has a few for each kind of read. An **anchor**
is the koto session that stands for a Claude Code session, and its **dispatcher** is the
one it was started from; anchors form the trees whose questions koto answers for. bunki
**hears** while it can follow koto's lines, and is **deaf** while it can't. The **net** is
the once-a-minute comparison of file times that finds a missed line.

The requirements are in
[PRD-bunki-window-signals](../prds/PRD-bunki-window-signals.md). The ones that shape
the design are the two-second bound and what a slow koto adds to it (R1 to R5), no
process while nothing changes (R7, R25), the look behind the lines (R8), the limits
on reads (R9), the ways of not hearing (R11 to R15), and what koto is asked to
promise (R17, R18).

## Decision Drivers

- **A sign after the last write, never before.** A sign that can be seen before the
  answer has changed makes bunki read the old answer and then stay quiet.
- **One place to look.** The looks of an idle bunki-core together stay under 1% of a
  processor core, and the record's own looks use some of that already.
- **A lost sign has to cost time, not truth.** A sign only ever makes bunki ask koto.
  Nothing on the page is taken from it.
- **Few koto processes on a big store.** A read's cost grows with the store, so the
  sign has to lead to one tree.
- **A promise koto would make to anyone.** The ask is judged by koto's maintainers on
  its own merit, and should resemble what koto already has.
- **bunki's guards.** bunki-core only reads koto's and niwa's folders, uses no module
  outside the standard library, opens files through `fsread`, and runs koto in a
  closed set of command shapes.
- **What's planned stands.** The record's loop, queues, slots and store are used as
  designed. This feature changes what sets a read off.
- **Changes land one repository at a time.** bunki has to work with an old and a new
  koto at every point, and what needs nothing from koto goes first.

## Considered Options

### Decision 1: What starts niwa once its minute is gone

Resolved inline.

An idle bunki starts niwa twice a minute: the listing, and for each workspace the
read of who started whom. For ten quiet minutes with no process at all, each change
a window needs must have a file that moves with it.

This is what bunki uses from the two reads, and the sign for each:

| What bunki uses | Sign | Looked at today |
|-----------------|------|-----------------|
| a session started, stopped, renamed, removed; its mode in niwa and its role | `.niwa/sessions`, `.niwa-launch`, `.niwa-launch/session-state` in its workspace, its status record and its job file | yes |
| who started whom, a session handed on | `.niwa-lineage` in its workspace | yes |
| a workspace added to niwa or taken out of it | niwa's own `config.toml` | no |
| a workspace moved, deleted, or without its configuration | `.niwa/workspace.toml` in it | no |
| a session under review | `.niwa/watch` in its workspace | no |
| when a person last used a session koto has no mode for | the session's own stop | the stop is, the run isn't |
| a session of another agent that niwa counts as ended by idle time | none | no |

The last one has no sign and needs none: bunki shows such a session as Unknown
whatever niwa says about it.

#### Chosen: a look for each, then no run by the clock

`looks.go` gains the three missing files. When a session whose mode comes from niwa's
record goes from working to stopped, the listing runs once, since the time a person
last used it may have moved and the 15 minutes count from it. The clock's branch in
the loop's `due` goes, and with it the only two niwa runs of an idle bunki. The constant it uses,
`idleGap` in `watch.go`, stays: the minute's run and the minute's retry below use it, and so does
record step 9 for something else.

The end of a session's process runs the listing once too, whatever the session was doing and
whoever has its mode. For that end alone niwa's answer stays the same, since niwa goes by the
session's job entry, and the job file's going is a sign of its own. The run is an extra check at
the point where most sessions change, for the price of one. The listing runs once more when a job
file doesn't go with what niwa last said of its session, as after niwa met it half written.

What the record has otherwise stays: a run at start, after a jump of the clock, on
Refresh, after bunki or a message changed something, when a session is missed, and
again after a run that failed. The read of who started whom has no retry of its own
today and counts on the minute, so it gets one, a minute after each failure. A sign doesn't
wait for that minute: it starts the read 2 seconds after the failed one ended, as after any other.

While a workspace's files can't be looked at, it's marked out of date as today and the
minute's run goes on. That covers both ways bunki learns of it: its own look hangs, or
niwa says it couldn't read the workspace. In the second, giving the permission back moves
no time bunki compares, so it's the minute's run that finds it. Two more states have no file to
look at and are asked about once a minute while they last: niwa's answer isn't a list, so bunki
shows sessions from their own records, and a workspace named with `--workspace-root` isn't there.

niwa's configuration is outside every folder the loop looks at today. bunki-core works
out its place once at start (`XDG_CONFIG_HOME`, else `~/.config`, then
`niwa/config.toml`) and gives it a look of its own.

niwa writes its times in whole seconds, so two changes within one second can carry the
same time in what it prints. That doesn't matter here: a sign is a file's own change time,
and what's shown comes from the run it sets off.

It needs nothing from koto and nothing new from niwa, so it goes first.

#### Alternatives Considered

**Keep the minute's run as a net.** Rejected: it's the process a quiet window must
not start, and every change it could find has a file.

**A longer interval.** Rejected: ten quiet minutes would still hold one, and a change
it alone finds would be later still.

**Ask niwa for a sign of its own.** Rejected: its files move already, and it would
hold this step up.

### Decision 2: How koto leaves a sign that an answer changed

Resolved inline. The shape is **agreed but not built**, in
[koto#1310](https://github.com/tsukumogami/koto/issues/1310), and what follows takes it
from there. bunki keeps all that depends on it in one package. If the koto that's built behaves
otherwise, the step that follows the lines comes back to this design first.

The sign has to come once the change it tells of is on disk, cost a reader one stat however
many sessions there are, and lead to one tree or one conversation.

#### Chosen: one more wake file, for the whole koto home

koto appends a line to one file beside its wake files. A line says what kind of thing changed and
which session it was, by name and id. Every change to a question has the same kind, so bunki asks
koto what happened. An answer's line names the session it was given in and the one that raised the
question, and doesn't say "answered". A question carried up names the session it left and the one
that holds it now. A question's content is written after the question and has a line of its own.
Links name child and parent. A line names no tree and no folder.

The tree comes from koto's other half of the ask: its answer about a tree's open
questions also lists every session it went through. bunki asks for that answer
anyway. It keeps the list, and a line whose session is in no list is about a session
no window shows. Today's bunki takes an answer with a field it doesn't know, so koto
can add the list at any time.

A command that does several things, such as making a session and linking it, leaves a line
for each kind of change and session once that change is on disk. One line for a whole
command would have to hold several subjects, and a command that runs on for minutes after
its change, as one that runs a check does, would hold its line back.

koto does it in two parts. The first has the kinds `question`, `step` and `session`, the last for
a session made, linked, unlinked, moved within a tree or removed. The second has `folder` for a
move of a session's folder, `import`, and `pull` for records a writing command fetched from a
shared store.

A replace, an import and an anchor are built in a staging folder. Their line comes only once the
finished folder is in place, and the two seconds count from there: before that no reader could
find the session.

#### Alternatives Considered

**The trees in each line**: the reader needs no list. Rejected because working out
every tree a session is in costs koto a walk at each write, a line about a question
that waits on another tree would have to name that one too, and a wrong or cut list
is a question nobody sees.

**One file for each session**, as the wake files are now. Rejected because a reader
needs a stat for each session and can't know the new ones.

**A promise that existing files move**: no new file, and a killed process is covered
too. Rejected as the main sign because it would freeze how koto lays out decisions,
and because looking at every session four times a second costs too much. Without a
promise, it's the net of Decision 4.

**A counter file replaced at each change.** Rejected because it doesn't say what
changed, so every change would read every tree.

**A socket or a system notification.** Rejected because it's lost on whoever isn't
running at that moment.

**koto's run journal.** Rejected because koto plans to remove it.

### Decision 3: How bunki-core turns a line into a read

Resolved inline.

Most of what koto announces on a busy computer belongs to sessions no window shows,
and a working session changes many times a minute.

#### Chosen: a look each tick, an index of shown sessions, the first change at once

Each tick stats the file. When it moved, the new lines are read on from the last
place and go through a fixed table (Key Interfaces) that marks reads as due. The
index says for each session by id, and by name where a line has none, which shown
trees and which open conversations it belongs to. It's rebuilt from each answer.

- **The anchors of the sessions shown** are in the index from the start, before koto has
  answered anything: for each shown tree the anchor bunki asks about, and by
  `AnchorSessions` any later one of the same session. koto refuses to answer for a session
  it doesn't know yet, and the first line about such a session has to find its tree.
- **A session in the index** marks its tree or its conversation.
- **A `session` line that names one session** tells of one made or removed, and doesn't say
  which. Trees and conversations are looked up apart. It marks each tree that has the session or
  has it for its anchor, and each conversation that has it. It may also have just been made, and the
  line names no folder, so bunki can't tell whose it is: it marks the steps of every other open
  conversation too, each at most once in 5 seconds, also when a tree has the session.
- **A `session` line that names a parent too** tells of a link, an unlink or a move. One into a
  shown tree, or a change of parent into or out of one, marks that
  tree. The answer brings the new list, so everything below the link is found with
  it.
- **Any other session in no list** marks nothing by itself.
- **Every line that names a session is kept** for a while, whether or not a list has the session,
  since a read under way may be about to answer with what was so before the line: a session
  removed during the read is still in its answer, and one linked a moment ago is only then in a
  list. A `question` line is kept until every read of questions that was due or running when it
  came has answered, a `step` line until every such read of steps has, and any other line until
  both have. A read that failed counts as answered here, since its retry begins after the line,
  and so does one that no window needs any more.
  Each answer is compared with the kept lines: a line marks the tree or conversation when the
  answer has any session the line names, a parent included, and the read began before the line
  came, unless a read that's due already covers it. Past 4,096 kept lines the place counts as
  lost.
- **A line bunki doesn't understand** marks everything of the kinds it may be about,
  and each thing is read for such a line at most once in 5 seconds.

A thing that was quiet is read at once. A further change to it is read no sooner than
2 seconds after its last read began, and one that comes while it's read is followed
by one more read. A tree a line named goes to the front of the queue, except that
every second free slot takes the read that has been due the longest, so one busy tree
can't hold the others back. The rest bunki keeps after a slow read doesn't hold back
the first read a line asks for.

A question with content comes in two lines of the same kind: the question's, then its content's.
The first sets off the read that puts the question in the record, and nothing waits for the
second. The second is a further change to the same tree, so it's followed by one more read, also
when it comes while the first read runs. koto's answer about open questions doesn't say whether a
question's content is there; its answer about a single question does, in `packet` and
`content_stored`. Whatever comes to read a question's details asks again after every `question`
line about the session that raised it, and stops saying that they're coming 5 seconds after the
question first showed, since some content never comes.

A stopped session's wait on a question has no file that moves when the question is
answered from elsewhere: in the record it's read again when its tree's questions change.
One read after the other wouldn't fit two seconds. So a `question` line marks, together
with its tree, the wait of each stopped session there whose last answer names a question,
and of the question's raiser. The line comes after the change, so both reads see it. While
bunki is deaf, such a wait follows its question at the pace of the timers.

Other waits and modes stay on the record's looks, which are to follow them within two
seconds from two context files and one log. koto's lines could replace the look at the log of the
koto session a wait names, for a wait on a workflow, and the look at a raiser's log,
if koto later adds a line for waits. They can't replace the look at the mode file
without a line for modes. Nothing here needs either.

#### Alternatives Considered

**Read everything shown at every line.** Rejected because any koto command in any
workspace would start a read of up to 20 trees.

**Always wait a moment, to gather lines.** Rejected because it takes part of the two
seconds from every single question.

**Read at every line.** Rejected because one busy session would keep koto running
without a pause.

### Decision 4: How a missed line is found

Resolved inline.

Three things lose a line: an older koto used inside some session, a koto that died
between its write and its line, and a write path koto forgot.

#### Chosen: compare file times once a minute, in the record's koto looker

Once a minute, while a window is open, the looker the record has for koto's folder
goes over the sessions there. It extends `lookKoto` in `core/internal/watch/koto.go`,
which looks today only at files it can name. The record's rule that koto's folder is
never listed ends here.

1. For each session: the folder's change time and its log's. Neither moved: done.
2. For a folder that moved: the times of `ctx/koto/decisions` and `ctx/koto/aimed`
   with its subfolders. Only these say "question"; koto rewrites other files in the
   folder for its own reasons. A subfolder of `aimed` has for its name the id of the
   session that raised the question, which may be in another tree than the one that
   answered, or in none shown. So a subfolder that moved marks the raiser's trees, and
   `decisions` marks the session's own.
3. For a session that's new, or that's in no list and moved: the names of its
   `held-by` and `dispatched-by` links under `ctx/koto/links`, which are the parents'
   names. They place it with no file opened. An anchor of a session shown needs no link:
   its name places it.

Nothing is opened and no program starts. `decisions` and `aimed` lead to the tree's questions, a
log to the steps of the open conversation that has the session. bunki waits 10 seconds after it
saw the move, for a line that comes late and the read it sets off. If a read of that tree or
conversation began after the file's change time and answered, it has seen the change, and nothing
more is needed; a read that failed has a retry of its own. If none did, one is marked. So the net
compares files with reads and not with lines: a line about something else, one that came before a
second change, or one that was dropped can't hide a change. koto also moves a session's log for a
link, which may cost one read of steps. A session that's new or whose folder moved, and that the
net places in a tree whose last answer doesn't list it, marks that tree once whatever its files'
times: an old question may only now belong there. A session that can't be placed marks nothing.

On a made-up store, one pass of three looks a session took about 1.4 ms for 300
sessions, 8 ms for 1,000 and 35 ms for 3,000. Once a minute, the largest is 0.06% of
a processor core.

A missed line so costs up to about 70 seconds. Neither the lines nor the look catch a
context value that koto fetches from a shared store over one already there, a link
taken away with no line, or a new session with no link to a shown tree. The next line
about the tree, opening the conversation, Refresh and a wake bring those in.

koto makes no promise about change times and isn't asked for one. If it moves or
renames these files, only the net is lost, and a test in bunki against a store a real
koto wrote fails.

#### Alternatives Considered

**Ask koto for everything every 30 minutes.** Rejected: it starts koto in a window
where nothing happens, and a missed question could be half an hour late.

**Look at all of it each tick.** Rejected: at 3,000 sessions that's 14% of a core.

**Trust the lines alone.** Rejected: an older koto in one session gives no error and
no line.

### Decision 5: How bunki-core knows it can't hear, and what it does then

Resolved inline.

Silence is right for a quiet store and wrong for a deaf bunki.

#### Chosen: what koto says about the file, the file's own state, and the net

bunki-core runs `koto session dir --json` at start and when the koto on the search path is another
file, which the looker checks every fourth tick. The answer gives the file's place, the version of
its format and the list of kinds of change this koto writes. The version is checked first, since
another format may well have other fields and kinds. In an answer with the version bunki knows, a
missing list or place, or a list that lacks a kind of the first part, comes from a koto whose
lines bunki can't go by, and bunki is deaf with the cause `old_koto`; when none can be started the
cause is `no_koto`.

The version goes up only when an existing reader would break. So with any version but the one
bunki was built for it doesn't open the file at all: it's deaf, with the cause `format` whatever
else the answer holds or lacks, and the timers run. An answer with no version at all is
`old_koto`. A version bunki doesn't know means that koto is newer than this bunki, so the page
adds "Update bunki to fix this." A kind bunki doesn't know, in
the list or in a line, isn't a reason to be deaf. A koto that refuses the command is `old_koto`
too, and is asked again only when the program changes. Any other failure is `no_koto` and is tried
again every 5 seconds, so that bunki hears within 5 seconds of koto being back. That's one quick
command, and only while deaf.

The place is taken only when it's a clean absolute path inside the koto home
the same answer gives as `root`. Any other is the cause `place`.

The file is checked from its stat at each look: a regular file, of this person,
written by nobody else. Anything else that exists there, or one that can't be opened,
is the cause `place`. No file yet means nothing was announced yet.

While deaf, the record's timers for questions and steps run, exactly as without this
feature. When the cause goes, bunki-core takes the file's end as its place, reads the
questions and steps shown, and takes the words away once they've answered.

The third case isn't deafness. When a read the net asked for gives a **changed** answer, and no
line named, since the look before and up to those 10 seconds after this one, the session whose
files or place led to that read, some koto changed the store without a line. A line that was
dropped, because its session was in no list yet, counts here as a line: an imported session is
placed by the net although its line came. The read itself never depends on this. A move from a
time when bunki was deaf, and a read made while it is, don't count either, since the line may have
been there. The entry then says `late` for 30 minutes from the last such answer, if the list of
the koto bunki runs holds all three kinds of the second part: `folder`, `import` and `pull`. With
none or only some of them, a current koto makes changes with no line too, and bunki can't tell
those from an older koto's. So `late` stays off, as with none; the net finds the changes all the
same, and the lines of the kinds that are there set off their reads. When another koto is put in
place, the new list decides, and a `late` that's on goes if a kind is missing. bunki holds the
names of all six kinds in one place, in `kotolines`. A change that a mere read fetched from a
shared store never has one, and bunki can't tell it from an older koto's. So the sentence names
both.

What counts as changed, here and in the count of Decision 6, is a question, a wait, or a
workflow's start, state, step or history. When a workflow was last active doesn't count:
koto moves that time for a context write too, which leaves no line and isn't a step. The
step line's last activity may so be up to about 70 seconds behind.

#### Alternatives Considered

**Read each thing once a minute while deaf.** Rejected: it makes the window later with
an older koto than it was before this feature, and needs a second set of times.

**Slow the timers or run them always, as a net.** Rejected: they're the processes this
feature is meant to end.

**Compare koto's own version with the first that leaves lines.** Rejected because koto
says it directly, and bunki would hold numbers that a build from source doesn't have.

**Take a moved file with no line as proof of an older koto.** Rejected because koto
rewrites files with nothing changed for a reader.

### Decision 6: How the timers stop

Resolved inline.

#### Chosen: follow the lines beside the timers, then stop them in one change

One change adds the reader, the table and the net with the timers still running, and counts the
answers a timer found changed that no line accounted for. A second lets the window speak. The last
stops the timers while bunki hears, after at least one whole day of real use with a count of zero
for changes made on that computer. Each counted change is logged with its time, and only one
that's matched to the koto command that fetched it from another computer may be left out. The
timers themselves stay, for a koto that leaves no lines.

#### Alternatives Considered

**A setting that turns the lines on.** Rejected because both ways would need tests, and
nobody would know when to remove it.

**Stop the timers with the first use of the lines.** Rejected because the lines would
meet real sessions with nothing behind them to show what they missed.

## Decision Outcome

**Chosen: niwa's runs move to signs first; then one shared wake file from koto,
followed by the loop that's already there, with a look at file times and today's timers
behind it.**

### Summary

A change in koto's store appends one line to one file. Within 250 ms bunki-core sees the
file moved, reads the line, finds the session in the list koto's last answer gave, and
asks koto about that tree or that conversation. The record commits a changed answer to
every window. A line about anything no window shows starts nothing, but for
a session made or removed, which may belong to an open conversation.

Once a minute, a pass over change times finds what no line told of. With an older koto,
or a file it can't use, bunki asks on the timers it has today and the window says that
two parts may be out of date. While niwa's files can be looked at and its answers are good, niwa
runs only on a sign.

### Rationale

Each part covers the weak side of another. The file is cheap to look at but can lose a
line, so nothing on the page is taken from it and the net stands behind it. The net has
no promise under it, so it only ever makes bunki ask. The timers are kept where neither
can work. And the part that depends on nobody ships first.

### What bunki can ship before koto has the change

All of Decision 1. The rest can be built against the scripted koto now that the shape
is agreed, and is merged only once it has been tested against a koto that leaves the lines, since
bunki would otherwise hold code for a file that may in the end look different.

## Solution Architecture

### Overview

```text
koto command -- writes -- last line --> koto's shared wake file
                  |                          | one stat a tick
                  v                          v
        session files' times          reader -- table -- due reads -- slots -- koto
                  | once a minute          ^  ^                         |
                  +--------- net ----------+  +--- index <--- answers --+
                                                                        |
niwa's files -- looks -- listing, lineage --> record -- feed -- page <--+
```

### Components

**bunki**

| Part | Does |
|------|------|
| `core/internal/watch/looks.go`, `watch.go`, `lineage.go` | the added looks at niwa's files; the clock's branch in `due` goes; a retry for the lineage read |
| `core/cmd/bunki-core/main.go`, `core/internal/api/api.go` | the place of niwa's configuration, handed to the loop |
| `core/internal/kotorun` | one more exact command shape, the tenth: `koto session dir --json`, run from `/` with the local store like the others |
| `core/internal/fsread` | a read of new lines that follows no link, doesn't block, checks the opened file's kind, owner and mode and returns its identity; a listing of a folder's names that follows no link |
| `core/internal/kotolines` (new) | the shared file: place, checks, reading on, lines to values, the version and the names of the kinds. All that depends on the agreed shape is here. Starts nothing |
| `core/internal/watch/lines.go` (new) | the index, the table, kept lines, the pace of reads |
| `core/internal/watch/net.go` (new) | the comparison: what moved, and what no read has seen since |
| `core/internal/watch/koto.go` | `lookKoto` gains the pass over koto's sessions once a minute; needs and steps gain due flags beside their cycles |
| `core/internal/needs`, `pagedata` | `sessions` from koto's answer, kept in bunki-core and never sent to the page |
| `core/internal/store` | the `hearing` entry, its origins and its schema |
| `ui/src/Band.tsx`, `ui/src/StepLine.tsx` | the words of a part that may be out of date |
| `core/tools/readonlycheck`, the strace allow-list, the scripted koto | the new shape, file and listing of a folder; the scripted koto leaves lines |

`core/internal/watch/koto.go` is the file of the record's step 7 (bunki#383). The needs
and steps cycles come into it with the record's step 8.

**koto**: a writer beside `src/engine/wake_signal.rs`, calls after each change made by
each command that changes one of the kinds, the `sessions` field in the answer of `koto
decisions open`, and the entry in `docs/STABILITY.md`.

**niwa**: nothing. [niwa#1970](https://github.com/tsukumogami/niwa/issues/1970) asks that a mode
set with `niwa mode set` reach koto at once, for finer times, and that the example in niwa's guide
set `path` and the guide say why: without it, a koto outside the default search path is taken for
absent. Until then such a mode reaches koto late or not at all, and the window goes on saying what
koto has. bunki follows koto's record of a mode whenever it changes, so no part waits for it.

### Key Interfaces

**The line, as agreed in koto#1310 and not built yet.** One JSON object to a line, in one write.
The kinds have these names; what the fields are called is koto's to choose:

| Kind | Part | Written when | Names |
|------|------|--------------|-------|
| `question` | 1 | a question is raised, answered, settled, withdrawn, passed up, passed on or carried up, or its content is written | the session it happened in, and the raiser when that's another; for one passed or carried up, the session it left and the one that holds it now |
| `step` | 1 | a workflow moves, rewinds, finishes or is cancelled | the session |
| `session` | 1 | a session is made or removed | the session |
| `session` | 1 | a link between sessions is made or taken away | child and parent, the old one for a link taken away |
| `session` | 1 | a session gets another parent with no link, as when its dispatcher is corrected | child, old and new parent |
| `folder` | 2 | a session's folder is moved | the session |
| `import` | 2 | a session is imported | the session |
| `pull` | 2 | a writing command fetched a change | the session |

The three of the first part have to be in koto's list for bunki to hear. All three of the second
have to be there as well before it says `late`.

What bunki relies on: one file for the koto home beside the wake files; appended, and cut in place
once it reaches 256 KiB; no two lines the same; a session given by name and id; no text of a
question or an answer; a line written as soon as its change is on disk, also when the command runs
on; no line from a read, one that fetches included; a failed line never fails the command;
readable by its owner alone and never sent to a shared store; the place, the format's version and
the kinds this koto writes in `koto session dir --json`, with the place and the format promised in
`docs/STABILITY.md`; a version that goes up only when an existing reader would break, so a reader
takes fields and kinds it doesn't know; and, in the answer of `koto decisions open`, `sessions`
with the name and id of every session and anchor it read, one it couldn't read marked as unread,
and `covered` as it is today.

**The reader's rule.** The reader keeps the file's identity, size, its place and the last
line it read there.

1. At start, take the end as the place, then read the questions and steps shown.
2. When the stat differs, check that the last line still stands before the place, then
   read on. No two lines are the same, so another line there means that the file was cut.
3. If the file is gone, is another one, is shorter, or that line isn't there, take the
   present end first, then read the questions and steps shown once.
4. A line without an end is left for the next look. One that's still so then, one over
   4096 bytes, one that isn't JSON and one of an unknown kind may be about anything.

A look reads at most 256 KiB. More than that behind counts as a lost place. However
often the place is lost, each thing is read for it at most once in 5 seconds. None of these
makes the window say anything.

**From a line to a read.**

| Line | Marks, for what windows show |
|------|------------------------------|
| `question` | the questions of each tree that has a session the line names, so both trees of a question carried up; the waits on a question there |
| `step` | the steps of each open conversation whose last answer had the session |
| `session` with a parent | the questions of each tree that has the child or a parent; the steps of the conversation whose anchor that is |
| `session` alone | the questions of each tree that has it, or has it for its anchor; the steps of each conversation that has it, and of every other open conversation at most once in 5 seconds |
| `folder`, `import`, `pull` | the questions of each tree, and the steps of each conversation, that has the session; when none does, the net places it if it now belongs to a shown tree |

Each line is also kept until the reads that were due or running when it came have answered, and
marks what their answers show it to be about ("Every line that names a session is kept", above).

The steps read lists every koto session of a folder, finished ones included, so it gives
the index for steps as the questions answer does for trees. Until a koto lists the
sessions of a tree, the index has only the anchors in `covered` and the raisers, so every
`question` line that isn't placed marks all shown trees under the 5 second limit. A koto
with lines and no list isn't expected, but that's what bunki would do.

A changed questions answer still sets off the wait reads it does in the record, unless one
began after the line that led to it. No other part of the record's design moves.

**The entry.** `hearing`: `{state: "hearing" | "deaf", cause: "old_koto" | "no_koto" | "place" |
"format", late: bool}`. The page draws the words from it. With `deaf`, the heading "Waiting on
you" gets what it has for old answers in `Band.tsx`: the ending "may be old" and, as hover text
and accessible name, "Some sessions' questions may be out of date." The step line gets "The steps
may be out of date." `old_koto` adds "Update koto to fix this." to both sentences, `format` adds
"Update bunki to fix this.", and `place` adds nothing. `no_koto` keeps
today's words. `late` adds one sentence under the heading. The general words for a part that's out
of date belong to other work (R12), and these parts take them over when they're there.

**Nothing takes a stray press.** The words sit where the heading's ending and the step
line are, so they add at most one line of height. Whatever they move goes through the
guard in `ui/src/cardPlace.tsx`, which already holds a permission card and the message box
against a commit that moves them. A question that arrives or leaves is a commit like any
other, and so are details that arrive in a question's card. The card has no place for details
today (`ui/src/NeedItem.tsx` draws the text, the choices, the raiser and the age), and drawing
them is a change of its own, outside this design. It follows the rules here: the question shows
without them, and what they push down takes no press for 700 milliseconds.

**What the local read misses.** bunki runs koto on this computer's store
(`KOTO_SESSION_BACKEND=local`). By koto's code that's a safe, quick look at this computer,
and it leaves out or gets wrong:

- A question answered or withdrawn on another computer looks open until something here
  fetches that session. So "leaves within two seconds" is about what's settled here.
- What exists only on another computer is missing, and `unread` doesn't say so. An empty
  answer means that nothing waits on this computer. The window's words for that change
  with bunki#400.
- `machine` always names this computer, and `raiser_ended` is always false for an anchor
  below the one asked about. bunki uses neither today and mustn't start to.
- A wait on something settled elsewhere goes on until it's fetched. Waits and steps are
  answered from the same store, so they need no read of their own for this.

If koto comes to name the store an answer was read from, an answer from another store than
the one asked for counts as a failed read.

Questions waiting on another computer are for later: koto's read across computers takes
one run for each tree, and no koto command answers for several. That's an ask of its own
to koto. When it's there, bunki asks at most every 5 minutes while a window is open, and
at once when one comes to the front, on Refresh and after a sleep.

### Data Flow

*A question.* A session raises one. koto writes the decision, then the line. Within 250 ms
the reader sees it, the index gives the tree, koto is asked, and the record commits the
answer to every window. *An answer from a terminal* is written in another session's folder,
and its line names the raiser, so it takes the same way.

*A new session.* A session is made, with a line. Its anchor is linked to its dispatcher's,
which a window shows: that tree is read, and the answer lists the new session. A question
it raises while that read runs is kept, placed by the answer, and read.

*A deaf spell.* Someone puts an older koto in place. Within 5 seconds the looker finds
another file, its answer has no place for lines, the timers start and the page says so. When a newer
koto is back, bunki-core takes the file's end, reads what's shown, stops the timers and
clears the words.

*A sleep.* The loop sees the clock jump by more than 5 seconds and marks the questions and
steps once.

### The two seconds

They count from when a change can be read on this computer ("Readable here" in the PRD). With a
store koto shares with other computers, koto uploads a question before it writes it here, so that
upload comes before the two seconds and isn't in them.

| Part of the way | Time |
|-----------------|------|
| before the two seconds: a question's upload to a shared store | not measured |
| from the line to the look | up to 0.25 s |
| koto's read of the tree | see below |
| from the answer to the card | not measured |

The local questions read took 0.4 to 0.9 seconds on a store of about 2,500 sessions. On made-up
stores it took 0.01 seconds with 41 sessions and one open question, 0.02 with 41 sessions
and 40 open questions, and 0.3 to 0.8 with 2,521 sessions and 40 open questions. So the
size of the store costs, and the number of questions hardly does.

**The whole way, from the line to the card in the window, isn't measured, and until it is
the two seconds are open.** The step that follows the lines measures it to the record, and
the one that stops the timers to the card, each with a tree of 40 open questions as well.
Both also time ten raises with a shared store, from the start of the raise until the question can
be read here and from there on, and write the two down side by side. Nothing is called met on the
two seconds until the upload's figure is known too. If the way from the line to the card doesn't
fit, the read and the way from the record to the page are what can get smaller.

## Implementation Approach

Each phase but the second is one pull request in this repository.

### Phase 1: niwa runs on signs alone

Stands on the record's loop as its steps 6 and 7 leave it (bunki#368 and bunki#383). It takes
a session's change from working to stopped from the marks step 6 has the loop work out. Beyond
that it needs nothing they add, but they change the same files and merge first. Needs nothing
from koto or niwa.

### Phase 2: koto leaves lines

In koto, as agreed in koto#1310.

### Phase 3: bunki follows the lines beside its timers

The reader, the index, the table, the net and the `hearing` entry, which the page doesn't draw
yet. Needs a koto that leaves the lines to test against, and the record's steps that bring waits
and modes, then needs and steps, into the loop, and its feed. bunki-core counts, by kind and with
no name, the answers that a timer found changed and no line accounted for.

### Phase 4: the window says when it may be out of date

Needs the record's page steps, for the list and "Waiting on you" and for the step line.

### Phase 5: the timers stop while bunki hears

Needs a released koto with the first part and a day of the count at zero, as Decision 6 has it.
The bounds in `docs/prds/PRD-window-needs.md` and `docs/prds/PRD-bunki-workflow-step-line.md` are
amended here.

## Security Considerations

This feature sends nothing off the computer, downloads nothing and adds no library. The new
surfaces are a file that several programs append to and bunki reads, and a listing of names
in koto's folder.

**Lines are untrusted text.** Any program of this person can append to the file. bunki
compares the names and ids in a line with ones it already holds, and does nothing
else with them: none reaches the page, a log, a path or a command's arguments. A line it
can't read only causes reads. A forged line can make bunki ask koto something it would ask
anyway, up to once in 2 seconds for a thing, more often than the timers do. It can't change
what the page shows.

**Too many lines.** A look reads at most 256 KiB, reads for lines without a subject are held
to once in 5 seconds for each thing and reads for one thing to once in 2, kept lines are
capped, and the slots cap the processes. Every second free slot takes the read that has been
due the longest, so lines about one tree can't hold back the rest.

**What stands in the file's place.** bunki opens it without following a link and without
blocking, and checks the file it opened, not the name: regular, owned by this person, not
writable by others. It never writes, cuts or removes it.

**Names in koto's folder.** The net lists the sessions folder and the folders of links. A
name goes into a path only when it has koto's own form for a session, with no separator, and
a link in the place of a folder counts as missing. No file there is opened.

**Silence as an attack.** A program that cuts the file, or an older koto, can keep a question
from showing for about a minute. A program with those rights could change koto's records
themselves, so this adds no power.

## Consequences

### Positive

- A question or a step is meant to show within two seconds of when it can be read here, with a
  quick koto, which is still to be measured, and a quiet window starts no program at all.
- One stat a tick covers every session, however many there are.
- niwa's runs go off the clock without waiting for anyone.
- With an older koto bunki is as good as today, and says why it isn't better.
- koto's sign serves any reader.

### Negative

- koto takes on an obligation: every new write path has to leave a line. One that's missed
  makes a change up to about 70 seconds late.
- The net rests on where koto keeps its files, which koto doesn't promise.
- Two ways of asking stay in bunki, the lines and the timers, for as long as it has to work
  with a koto that leaves no lines.
- Three kinds of change are found by neither the lines nor the net.
- The largest part waits for a koto release and for most of the record's steps.

### Mitigations

- The net finds a missed line, the count shows it before the timers stop, and the `late`
  sentence tells the person.
- A test runs the net against a store a released koto wrote.
- The timers are today's code with today's tests, only started and stopped.
- The first phase is useful by itself.
