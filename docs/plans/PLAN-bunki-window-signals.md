---
schema: plan/v2
status: Active
execution_mode: multi-pr
split_mode_source: intent
split_rationale: |
  Hard Constraint. The work lands in two repositories, bunki and koto. bunki may only
  read koto's lines once a koto leaves them in the agreed shape, and may only stop its timers once
  a released koto leaves them and a day of use has shown that none is missing.
tracking_level: none
upstream: docs/designs/DESIGN-bunki-window-signals.md
milestone: "Changes that reach bunki's window when they happen"
step_count: 5
---

# PLAN: Changes that reach bunki's window when they happen

## Status

Active

## Scope Summary

A question raised for the person, a wait, a session's mode and a workflow's step reach
bunki's window within two seconds of the command that changed them on this computer, and a
quiet window starts neither koto nor niwa. bunki first takes niwa's runs off the clock.
koto then leaves a line for each change, bunki follows the lines and asks koto only about
the tree or conversation a line is about, and the window says when part of it may be out of
date.

What a person can see at the end, and what brings it:

| What they see, for what happens on this computer | Requirements | Steps |
|--------------------------------------------------|--------------|-------|
| A question raised from a session shows under "Waiting on you" within two seconds, and one settled from a terminal leaves within two seconds | R1, R5, R9, R17, R18, R26 | 2 and 3; measured to the page in 5 |
| In ten minutes on a workspace of twenty sessions, some stopped and waiting, with nothing changing, bunki starts no koto and no niwa at all, for questions, waits, mode or steps | R7, R8, R10, R21, R25 | 1 for niwa; 3 and 5 for koto |
| With the source of the lines stopped, the window says which part may be out of date, and it catches up without a restart when the source is back | R11 to R15 | 3 notices and catches up; 4 says it |

Waits and modes come mostly from the record of what the window shows (bunki#300), whose plan
has them followed from files within the same two seconds (R2, R3). The one kind it can't, a
wait that ends because a question was answered, is in step 3. Its steps are called
**record steps** below, by their numbers in that plan.

Not in this plan: the record itself; how the list and the "Waiting on you" view look; what a
question says; and questions waiting on another computer, which need a koto read that covers
several trees in one run.

## Decomposition Strategy

By what each part waits for, with as few steps as the gates between the two repositories
allow. The part that needs nobody goes first and is useful alone. koto's part is second and
has a shape that's **agreed but not built**; how it's cut is koto's to choose, so it isn't cut into
issues here.
bunki then listens beside its timers, the window learns to say what it can't promise, and the
timers stop last.

Each step is one pull request, but for step 2, whose cut is koto's to choose.

| Step | Repository | Stands on | Takes the place of |
|------|------------|-----------|--------------------|
| 1 | tsukumogami/bunki | the loop in `core/internal/watch` as record steps 6 and 7 (bunki#368, bunki#383) leave it, mainly for the order of merging: they change the same files | the clock's branch for niwa's two reads in `due` in `watch.go`; the constant `idleGap` stays, since record step 9 uses it too |
| 2 | tsukumogami/koto | koto as it is | nothing |
| 3 | tsukumogami/bunki | the record: steps 7, 8 and 11 | the rule in `watch/koto.go` that koto's folder is never listed |
| 4 | tsukumogami/bunki | the record's page: steps 16 and 19 | nothing |
| 5 | tsukumogami/bunki | the record: steps 8 and 21 | the two timers record step 8 brings into `watch/koto.go`, while bunki hears |

Steps 3 to 5 stand on the record since the loop, queues, commits and feed they need are what
it builds. Doing them on today's page would mean building a second way to the page and
throwing it away.

## Steps

### Step 1: a quiet bunki starts no niwa

**Goal**: With nothing changing, bunki-core runs niwa's listing and its read of who started
whom not at all, and still shows each change to a session or a workspace within 5 seconds.
Repository: tsukumogami/bunki. This crosses niwa's files, the loop's looks, a run of niwa and
the list bunki-core serves, on the scripted niwa's workspace.

**Acceptance Criteria**:

- [ ] Over an hour of the test's clock with nothing changing, the scripted niwa's log holds no
  listing and no lineage read after those of the start.
- [ ] A session started, stopped, renamed and removed by a program other than bunki each run
  the listing once and are in the served list within 5 seconds, with a niwa that answers
  within 1. A session handed on to another runs the lineage read once.
- [ ] So do a workspace added to niwa's configuration and one taken out, a workspace whose
  folder or `.niwa/workspace.toml` goes, and a session put under review.
- [ ] With `XDG_CONFIG_HOME` set, the change is found in the configuration there.
- [ ] A session that has its mode from niwa and goes from working to stopped runs the listing
  once. A mode set with niwa on it shows within 5 seconds.
- [ ] While a workspace's files can't be looked at, the list marks it out of date and the
  listing runs once a minute, when bunki's own look hangs and when niwa says it can't read
  them. Both end with the first listing after the files are readable again.
- [ ] A start, a clock jump of 6 seconds forward or back and Refresh still each lead to the runs
  they lead to today. A failed listing is run again after 5 seconds, and a failed lineage read
  after a minute, or 5 seconds at most after a session is handed on meanwhile.
- [ ] The existing cost test of the idle loop passes with the added looks.

**Check**: Run `go test -count=1 -run '^TestNiwaOnSignsAlone$' -v ./core/internal/watch` and
look for `--- PASS: TestNiwaOnSignsAlone` with one subtest for each change above. Then, with a
released niwa in a throwaway home, start, stop, rename, hand on and remove a session, and add
and remove a workspace, and see each one in what bunki-core serves within 5 seconds. Nobody
runs this against their own home folder.

**Dependencies**: None

**Files**: `core/internal/watch/watch.go`, `core/internal/watch/looks.go`, `core/internal/watch/listing.go`, `core/internal/watch/lineage.go`, `core/internal/api/api.go`, `core/cmd/bunki-core/main.go`, `core/internal/watch/watch_test.go`, `core/internal/watch/cost_test.go`, `docs/notes/core-sessions.md`

### Step 2: koto leaves a line after each change to a question or a step

**Goal**: A reader outside koto learns from one file that an answer about a question or a workflow
step changed on this computer, and which session it was. Repository: tsukumogami/koto, in
[koto#1310](https://github.com/tsukumogami/koto/issues/1310). The shape is agreed there and not
built. If the koto that's built behaves otherwise, step 3 goes back to its design first. koto's
second part (moves of a session's folder, imports, changes a writing command fetched) may land in
a later koto, each with a kind of its own. It holds up no step. Until all three kinds are in
koto's list, the sentence about an older koto in a session isn't shown and this work isn't
finished.

**Acceptance Criteria**:

- [ ] A maintainer's agreement to the shape is older than the first commit of its code.
- [ ] After each of these commands returns, the file holds a line for it that wasn't there before:
  a question raised, answered, settled, withdrawn, passed up, passed on and carried up; a session
  made, moved to another step, finished, linked, unlinked and removed; an anchor moved under
  another dispatcher.
- [ ] Each line gives its kind and the session's name and id; the raiser as well when another
  session answered; both sessions of a question carried up; child and parent of a link, an unlink
  and a move. Every change to a question has the same kind. No two lines are the same. It holds
  none of the words of a question or an answer.
- [ ] A reader that asks koto as soon as the line appears gets the new answer. A command that goes
  on running after its change has left its line by then. A replace, an import and an anchor leave
  theirs once the finished folder is in place, and none before.
- [ ] For the second part, when it lands: a move of a session's folder, an import and a record
  fetched by a writing command each leave a line of a kind of its own, the three kinds are in
  koto's list, and the format's version is the same as before.
- [ ] Neither koto's issue nor its change says "bunki" outside a line that says who asked.
- [ ] A command that only reads leaves no line, and with the file unwritable each command gives
  the same answer and exit code, with one warning.
- [ ] A reader that kept its last line can tell that the file was cut, also once it has grown
  past its old length.
- [ ] The answer about a tree's open questions names, in a field of its own, every session of a
  tree three levels deep, and says which couldn't be read. The fields it has today don't change.
- [ ] The file is its owner's alone, a push to a shared store leaves it behind, and koto's list
  of stable surfaces promises its place and format. `koto session dir --json` prints both, with the
  version and every kind this koto writes.

**Check**: Run `cargo test` in koto and see the new tests for the list above pass. By hand, in a
throwaway home, follow the file with `tail -f` in one shell, raise a question and withdraw it in
another, and see one line for each, with the raiser's name and without the question's words.

**Dependencies**: None

**Files**: `src/engine/wake_signal.rs`, `src/decisions/store.rs`, `src/session/local.rs`, `src/session/fleet/record.rs`, `src/cli/mod.rs`, `docs/STABILITY.md`

### Step 3: a change koto announces is in bunki's record within two seconds

**Goal**: bunki-core follows koto's lines and asks koto about the tree or conversation a line is
about, finds a missed line by comparing file times once a minute, and knows when it can't hear.
Repository: tsukumogami/bunki. The record's timers run on beside it, so nothing a person sees
gets worse. It waits for record steps 7, 8 and 11, and for
step 2 in a koto that can be tested against.

**Acceptance Criteria**:

- [ ] The tests set the record's two timers to an hour, so they can't do this step's work.
- [ ] With 20 trees and a scripted koto that takes half a second a read, a question raised in any
  one, and one answered, is in the record within 2 seconds, and koto's log shows a read of that
  tree alone. With a read of 4 seconds it's within 5. Two raised together in two trees
  each meet the 2 seconds. A step taken in an open conversation's
  folder, and a workflow started there, are in the record within 2 seconds.
- [ ] Of ten changes in one tree within 5 seconds the first is read at once, the tree is read at
  most 4 times, and the record ends on the last answer. A change during a read is followed by
  exactly one more read.
- [ ] While lines about two trees keep coming, every second free slot goes to the read
  that has been due the longest.
- [ ] A question raised by a session that was made and linked into a shown tree a moment before
  is in the record within 2 seconds plus one more read, though no list held the session yet.
- [ ] A workflow is made and moved to its next step while the steps read of its start still runs:
  the record ends on the step it moved to, within 2 seconds of that read's end.
- [ ] A listed session koto refused as unknown raises its first question: it's in the record
  within 2 seconds with lines, and within 70 without.
- [ ] A stopped session's wait on a question ends in the record within 2 seconds of the answer,
  and so does the wait of a shown question's raiser, set and cleared.
- [ ] 100 lines in 10 seconds about sessions no window shows, none about a session
  made, start no koto. A question in a workspace no window shows starts none, and with no window
  open no line and no look does. The same number of
  lines of an unknown kind, or that aren't JSON, read no tree and no conversation more than 3
  times, and each at least once after the last line. 100 lines about sessions made read no
  conversation more than 3 times, and each at least once after the last line. A workflow started 1
  second after another session was made is in the record within 5 seconds plus the read.
- [ ] A question raised, one answered and a step taken with no line are each in the record within
  70 seconds, with one read, of that tree or conversation. So is an answer given from a session no
  window shows, and one given from another shown tree, and a question raised with no line in a
  session that then takes a step with one.
- [ ] A question or a step with a line starts no second read at the next look, also when the line
  comes up to 10 seconds after the file moved. A question with no line, raised in a session that
  had one with a line since the look before, is still found within 70 seconds. So is a question a
  day old in a session that's linked into a shown tree with no line. A folder that moved with no
  changed answer starts at most one read. This also holds on a store a released koto wrote, so the
  test fails when koto moves its files.
- [ ] A question carried up from one shown tree to another marks both, and both are in the record
  within 2 seconds.
- [ ] With a koto that has both parts, a changed answer with no line sets `late` in the `hearing`
  entry, and it goes 30 minutes after the last such answer. A file that moved with the same answer
  doesn't set it, nor does a koto with the first part alone or with two of the second part's three
  kinds, whose lines still set off their reads, nor a
  context write that moves only the time a workflow was last active. Nor does a session imported
  into a shown tree with a line, though the net is what places it, nor a change made while bunki
  was deaf. Changes with a line are still in the record within 2 seconds
  meanwhile. A koto that lacks one of the three, put in place while `late` is on, ends it within 5
  seconds.
- [ ] A start, a clock jump of 6 seconds forward or back and the file being cut, removed or put
  back each read what's shown once, and a file that's cut again and again no more than once in 5
  seconds. A jump of 4 seconds reads nothing. A half-written line waits for its end.
- [ ] An older koto at start, or put in place later, and a file that can't be read, that others
  may write, or that has a link, a folder or a pipe in its place, or a place koto gives outside
  its own home, a list without a kind of the first part, or a version of the format bunki doesn't
  know, are each in the record's `hearing` entry within 5 seconds with their cause, and the timers
  go on. With such a version the file isn't opened, and the cause is the version's own also when
  the list lacks a kind of the first part. A field or a listed kind bunki doesn't know makes it
  neither deaf nor `late`. Putting it back clears the entry within 5 seconds, after a read of
  what's shown has answered.
- [ ] A line whose session name holds a slash, a newline, a control character or 10,000 letters
  leaves none of it in the record, in a log or in koto's arguments, and opens no other file. A
  link in the place of one of koto's folders isn't followed.
- [ ] With 50 listed sessions and 3,000 koto sessions, all of bunki-core's looks together take
  under 1% of one core, averaged over two minutes.
- [ ] The pull request links koto#1310 and says where its shape was agreed. The names of all kinds
  are koto's own; if the koto built by then has none for the second part's three, the pull request
  says that `late` can't come on yet and which later change adds them.
- [ ] bunki-core's log counts, by kind and with no name or text, each answer a timer found changed
  that no line accounted for. Each
  entry has its time. A new time of last activity alone isn't counted.
- [ ] With the koto of step 2 in a throwaway home, the time from the command's return to the
  record's commit is measured and written in the pull request with koto's own share of it, for a
  tree with one open question and for one with 40, in a store of at least 1,000 sessions. It's
  within 2 seconds when koto's read takes up to 1.

**Check**: Run `go test -count=1 -run '^TestLines' -v ./core/internal/watch ./core/internal/kotolines`
and look for a passing subtest for each criterion above. Then run the
same package's test against a real koto, `TestLinesRealKoto`, with `BUNKI_TEST_KOTO` naming the
koto of step 2, and read the two measured times it prints. Without the variable it says it's
skipped, which doesn't count.

**Dependencies**: Step 1, Step 2

**Files**: `core/internal/kotolines/`, `core/internal/watch/koto.go`, `core/internal/watch/lines.go`, `core/internal/watch/net.go`, `core/internal/kotorun/`, `core/internal/needs/needs.go`, `core/internal/pagedata/`, `core/internal/store/values.go`, `core/internal/store/origins.go`, `core/internal/fsread/`, `core/tools/fixture/`, `core/tools/readonlycheck/check.go`, `core/cmd/bunki-core/trace_test.go`, `schema/`, `docs/notes/core-tests.md`, `docs/notes/core-koto-reads.md`, `docs/notes/core-guards.md`

### Step 4: the window says when questions and steps may be out of date

**Goal**: A person sees that "Waiting on you" or the step line may be out of date, what to do
about it, and that it's over, and no press of theirs lands on something that moved. Repository:
tsukumogami/bunki. It waits for record step 16, which draws the list from the record, and for
record step 19, which does so for the step line.

**Acceptance Criteria**:

- [ ] With a koto that leaves no lines, "Waiting on you" and the step line say they may be out of
  date, with "Update koto to fix this.", and nothing else on the page does. What was last read
  stays, and questions and steps go on showing at the pace of the record's timers.
- [ ] With koto's file unreadable, or its format in a version bunki doesn't know, the same two
  parts say so without that sentence. With no koto that can be started they say what they say
  today.
- [ ] When the cause goes, the words go once the questions and steps have been read again, with no
  restart, and a question raised in between shows.
- [ ] With a koto that has both parts, a changed answer that no line told of adds "Some changes
  reach bunki late. A session may be using an older koto, or fetching changes from another
  computer." for 30 minutes. It doesn't show with a koto that has the first part alone or only
  some kinds of the second, nor beside the words of the first two criteria.
- [ ] With the pointer or the focus on a question, a permission card or the message box, a question
  that arrives above it, one that leaves, a wait line that goes, and these words appearing or going
  leave the next click and key press within 700 milliseconds without effect on what moved there.
  A later click works, and typing in the message box goes on reaching it.
- [ ] The existing tests of the band, the step line and stray presses pass unchanged.

**Check**: From `ui/`, run `npm test` and look for the new cases in `test/band.test.tsx`,
`test/steps.test.tsx` and `test/misclick.test.tsx`. Then start bunki on a throwaway home with an
older koto on the search path, see the words, put the newer koto there, and see them go.

**Dependencies**: Step 3

**Files**: `ui/src/Band.tsx`, `ui/src/StepLine.tsx`, `ui/src/cardPlace.tsx`, `ui/src/types.ts`, `ui/test/band.test.tsx`, `ui/test/steps.test.tsx`, `ui/test/misclick.test.tsx`, `docs/notes/ui-views.md`

### Step 5: a quiet window starts no koto

**Goal**: While bunki hears, the record's timers for questions and steps stand still, and the
window is as current as before. Repository: tsukumogami/bunki. It waits for a koto release with
step 2, for steps 3 and 4 in a bunki in daily use for at least one whole day in which the count of
step 3 stayed at zero for changes made on that computer, and for record step 21, which removes the
page's own polling.

**Acceptance Criteria**:

- [ ] The pull request names the day or days and gives the count, and links koto#1310. The count
  is zero but for changes the pull request lists one by one, each with the koto command that
  fetched it from another computer. One that can't be explained so counts.
- [ ] With 20 sessions listed, 10 stopped and 5 of those waiting, two conversations open and two
  questions shown, ten minutes in which nothing changes start no koto and no niwa at all.
- [ ] With an older koto the timers run as before this feature. They stop within 5 seconds of
  bunki hearing again.
- [ ] After those ten minutes the page still tells whether a shown question's raiser is stopped on
  it, the question's age has gone up by ten minutes, and nothing is called old.
- [ ] A question first found by the look at file times, by a read after a wake or by Refresh sends
  its notification.
- [ ] The tests of a mode's 15 minutes, a lease that ends and a wait's clock time pass unchanged,
  and so do those of failed reads, for all four kinds. Only tests whose subject is the timer change,
  and the pull request lists each with what replaced it.
- [ ] With the released koto and niwa in a throwaway home, the time from a command's return to the
  card on the page is measured for a question raised, passed up, answered, settled, withdrawn and
  passed on, its place in the count included; for a wait declared, cleared, ended by another
  session finishing and ended by an answered question; for the wait of a question's raiser, set
  and cleared; for a mode set with koto; and for a workflow started and one moved to another step.
  It's within 2 seconds when koto's read takes up to 1, and otherwise within 1 second plus that
  read. The questions are measured with one open question and with 40, in a store of at least
  1,000 sessions, once with the window minimised, where the notification is sent too, and once
  from a session started in a terminal. That session's changes with no line show within 70 seconds
  as well.
- [ ] `docs/prds/PRD-window-needs.md` (R12, R19) and `docs/prds/PRD-bunki-workflow-step-line.md`
  (R16, R17) say which of their bounds this replaced.

**Check**: Run `go test -count=1 -run '^TestQuietWindow$' -v ./core/internal/watch` and see it
pass with no start in either scripted program's log. Then leave the built bunki open for ten
minutes on a throwaway home with the released tools, with the page's twenty sessions, nobody
touching the window, and with a small script in the place of koto and one in the place of niwa
that note each start and run the real one. See nothing noted in those ten minutes. Last, run the
timed walk of the measured criterion and read its times.

**Dependencies**: Step 1, Step 3, Step 4

**Files**: `core/internal/watch/koto.go`, `core/internal/watch/watch_test.go`, `docs/prds/PRD-window-needs.md`, `docs/prds/PRD-bunki-workflow-step-line.md`, `docs/notes/core-koto-reads.md`

## Implementation Sequence

Step 1 is built on the head of bunki#383 and merges after it. Step 2 is koto's and can run beside
it. Steps 3, 4 and 5 follow in that order.

What holds each step back from outside this plan:

- **Step 1**: record steps 6 and 7 (bunki#368 and bunki#383), mainly for the order of merging. They
  change `watch.go`, `looks.go`, `listing.go`, `api.go` and `main.go`, which this step changes too,
  and step 6's marks tell it when a session goes from working to stopped. Nothing in koto or niwa
  holds it.
- **Step 2**: koto's maintainers, who build it. Its shape is agreed in koto#1310.
- **Step 3**: record steps 7, 8 and 11, and a koto that leaves the lines.
- **Step 4**: record steps 16 and 19.
- **Step 5**: a koto release, a day of use, and record step 21.

[niwa#1970](https://github.com/tsukumogami/niwa/issues/1970) asks that a mode set with niwa reach
koto at once. No step waits for it: bunki shows the mode when koto has it.

Until koto has its part, bunki ships step 1, and the record's own plan is to give waits and modes
their two seconds. Questions and steps stay on the record's timers of 5 to 7 seconds.
