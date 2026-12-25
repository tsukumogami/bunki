---
schema: prd/v1
status: In Progress
problem: |
  Nothing tells bunki that a session has asked a question, declared a wait,
  changed its mode or moved to another workflow step. bunki starts koto every
  few seconds to find out, so the window is late when something happens and the
  computer works for nothing when nothing does.
goals: |
  A person sees a question, a wait, a mode change or a workflow step in the
  window within two seconds of it happening. A window left open over quiet
  sessions starts no program to look for them. When bunki can't hear about
  changes any more, the window says so, and it comes right by itself.
motivating_context: |
  The work on one record of what the window shows takes the page's own timers
  away and leaves two in bunki-core, for questions and workflow steps, because
  no file koto writes says that either has changed. It names a sign from koto as
  what would replace them.
absorbed:
  - docs/briefs/BRIEF-bunki-window-signals.md
---

# PRD: Changes that reach bunki's window when they happen

## Status

In Progress

Absorbed [BRIEF-bunki-window-signals](docs/briefs/BRIEF-bunki-window-signals.md); carried in Absorbed Brief.

## Absorbed Brief

The feature exists because the only way bunki can learn about a question, a wait,
a mode change or a workflow step is to ask koto, and asking is both late and
wasteful. The brief drew two consequences that shape everything below. The first
is that asking less often can't fix it, since a longer pause makes the window
calmer and later at once. The second is that silence becomes dangerous once
bunki stops asking: a change nobody announced shows as nothing at all.

The outcome it set is a window the person can take as the current state of their
sessions, leave open all day, and never wonder about. When bunki can no longer
hear about changes, the window says so, keeps what it last knew and comes right
by itself. Goals carries this.

It drew four scenes: someone writing in another window when a question arrives,
someone who settles a question from a terminal, someone who leaves the window
open over quiet sessions, and someone whose koto stops telling bunki. The User
Stories carry them. Its boundary leaves out the window's one record, the session
list, permission requests, the speed of koto's own reads and changes made on
another computer, and takes in the workflow step, because bunki asks for it on a
timer for the same reason as the rest. Requirements and Out of Scope carry that
boundary.

## Problem Statement

A person running several agent sessions keeps bunki open to learn which of them
need something. A session may have raised a question for the person, declared
that it's waiting on something else, or been switched between working alone and
working with the person. koto records all of that on the same computer, from
whichever terminal or program made the change, and tells nobody.

So bunki asks. Every few seconds it starts koto for every tree of sessions on the
page to read which questions wait on the person, for every stopped session to
read what it waits for, and for each open conversation to read its workflow step.
A question raised just after a read shows only after the next one. A question
already answered from a terminal stays under "Waiting on you" meanwhile. And a
window over sessions that haven't moved all afternoon keeps starting programs
that each find nothing new. Asking less often would make the window calmer and
later, so the two can't both be fixed by asking.

The work on one record of what the window shows, which this feature builds on,
notices a changed wait or mode by looking at files in koto's store. koto promises
where a session's files are, but not that such a change moves one of them. For
questions and steps there's no file to look at, so that work keeps their timers.

Once bunki stops asking, silence has to mean that nothing changed. Today a read
that fails shows on the page. A change nobody announced would show as nothing at
all, and a person who trusts a quiet window would leave a session waiting for
hours.

## Goals

- The window shows a session's questions, waits, mode and workflow step as they
  are now, whichever program changed them.
- A window left open over sessions that don't change costs next to nothing.
- The person never has to wonder whether the window is still listening.
- koto and niwa each know exactly what is asked of them, and can say yes or no.

## User Stories

- As a developer writing in an editor while six sessions run, I want a question
  one of them raises to be under "Waiting on you" at once, so that I answer while
  the session's work is still fresh in mind.
- As a developer who settles a question from the terminal I already have open, I
  want it gone from bunki, and from the count, by the time I look back, so that I
  don't open it a second time to check.
- As a developer following an open conversation, I want the step line above it to
  move on when the session's workflow does, so that I know where it stands.
- As a developer with a stopped session in the list, I want the line under it to
  say what it waits for now, and to change when I switch the session between
  working alone and working with me, so that I know whether it's my turn.
- As a person who leaves bunki open on a laptop over twenty stopped sessions, I
  want it to do no work while nothing changes, so that I never close it to save
  the battery.
- As a person who opens a laptop that has slept, I want the window to show what
  the sessions need now, so that I don't act on what they needed last night.
- As a maintainer who has put an older koto in place, I want the window to say
  that it may be out of date and why, and to catch up without a restart once the
  newer koto is back, so that I never take silence for good news.
- As a maintainer of koto or niwa, I want to read what bunki asks for as a
  promise useful to any reader, so that I can accept or refuse it without
  learning how bunki works.

## Requirements

Words used below:

- **The four kinds**: questions waiting on the person; the wait declared by a
  stopped session, or by the session that raised a shown question; a session's
  mode, which the window shows only through what it says under a stopped session
  with nothing armed; and the workflow steps of an open conversation.
- **Shown**: in a window that's open, minimised or hidden windows included. With
  no window open bunki reads none of the four kinds, as today.
- **Change**: anything that makes koto's answer to one of bunki's reads of the
  four kinds different, apart from an age, the time of the read, or the end of a
  lease that moves while the mode stays the same.
- **Announce**: leave a sign, where any program on the computer can look at it
  without starting koto, that a change was made.
- **Hearing**: none of the cases in R11 holds.

### What the window does

- **R1. Questions show and leave at once.** A question raised for the person, or
  passed up to them, shows under "Waiting on you" within 2 seconds of the
  command that did it returning. One that is answered, settled, withdrawn or
  passed on leaves, and the count follows, within the same time.
- **R2. Waits.** The line under a stopped session follows a wait that's declared,
  cleared or ended within 2 seconds of the command returning. That holds when a
  wait ends because another session finished or a question was answered. The wait of
  the session that raised a shown question is followed in the same way.
- **R3. Mode.** When a session's mode changes, what the window says under it
  follows within 2 seconds of the command returning. It holds for a change made
  with koto, and for one made with niwa once R19 is met.
- **R4. Steps.** The workflow steps of an open conversation follow every workflow
  koto runs in that session's folder, one just started included, within 2
  seconds of the command returning.
- **R5. The two seconds and a slow koto.** R1 to R4 hold while bunki is hearing,
  koto answers each read within 1 second and no more than 20 trees are shown.
  When koto takes longer, a change that names a session bunki shows takes at most
  1 second plus the time of the reads it needs. The tree of a named session is
  read before the others, those already queued included. When reads that are
  already running hold up the one a change needs, the time they still take is
  added. A change whose
  announcement names nothing bunki can place, such as a question from a session
  that has just been created, takes at most 5 seconds plus the time to read
  every tree shown, two at a time. While bunki isn't hearing, an announcement
  that does arrive is still followed as here, and R13 bounds the rest.
- **R6. Changes made by time alone.** When an answer turns because a moment
  passes (a lease on a mode ends, a person hasn't used a session for 15 minutes,
  a wait's clock time falls due), the window follows within 2 seconds of that
  moment, hearing or not and however slow koto is, though no command ran. bunki
  works the new state out from the times in koto's last answer and starts no
  read for it.
- **R7. Quiet when nothing changes.** While bunki is hearing, it starts koto or
  niwa to look for the four kinds only: after an announcement; to show something
  for the first time (a window or conversation opened, a session newly listed or
  newly stopped, a question's raiser newly named); when the person presses
  Refresh; again after a read that failed, as today or less often; when a file
  koto keeps for something shown has moved and no announcement accounts for it
  within 10 seconds, at most once a minute for each thing; for the reads
  in R14 and R15; and for the slow check in R8. It also runs R18's command when
  bunki starts, and when the koto it would run has become another file. What bunki starts for something else
  (niwa's listing and lineage at most once a minute, the lease for a person who's
  present, held messages) stays as it is.
- **R8. A slow check behind it.** While some window is open, bunki reads all it
  shows of the four kinds again once 30 minutes have passed since it last read
  all of it.
- **R9. A busy store costs no more than today.** At most two reads of each of the
  four kinds run at once, four for waits. Several changes close together are
  read once, and a change made while a read runs is followed by another read.
  Announcements that name nothing bunki can place never make it read any one
  tree's questions, or any one folder's steps, more than once every 5 seconds.
- **R10. What the window says stays.** The order, grouping, hold, merging and
  count of what waits on the person, every mark and its words, and when a
  notification is sent stay as they are. Four rules that rest today on reads
  being repeated are kept without the repeats: the raiser of a shown question can
  be read for as long as the question is shown; a question's age keeps counting;
  an answer isn't called old only because nothing has changed since; and a
  notification is sent for a question found by any read.

### When bunki can't hear

- **R11. bunki knows it can't hear.** bunki isn't hearing in each of these
  cases, and finds out within the time given:
  - (a) the koto it runs is too old to announce, whether it was when bunki
    started or was put in place since: within 5 seconds;
  - (b) the place where changes are announced exists and can't be read, isn't the
    kind of thing koto promises, or can't be written by the person running bunki,
    or koto fails to say where that place is: within 5 seconds;
  - (c) a read gives an answer that changed for another reason than time, and no
    announcement that could account for it came between the last read of the same
    thing and 10 seconds after this one: when those 10 seconds are over. An
    announcement accounts for a changed answer when it's one that makes bunki
    read that thing. This covers a session that runs an older koto than bunki
    does.
- **R12. The window says so.** While bunki isn't hearing, one line in the window
  says: "bunki can't hear about changes from koto. Questions, waits and workflow
  steps may be out of date." In case (a) it adds "Update koto to fix this." In
  case (c) it adds "A session may be using an older koto." When several cases
  hold, (a)'s wording comes before (b)'s and (b)'s before (c)'s. The "Waiting on
  you" heading, when it's there,
  ends in "may be old", unless it already ends in "incomplete" or
  "reading", which come first as they do today. What was last read stays on the
  page.
- **R13. It asks slowly instead.** While it isn't hearing, bunki reads each thing
  shown once every 60 seconds, counted from the end of the last read of it, so a
  change shows within 70 seconds while koto answers as in R5. The person's
  Refresh reads at once.
- **R14. It comes right by itself.** When the reason in (a) or (b) is gone, bunki
  hears again within 5 seconds, reads everything it shows, and takes the line
  away once those reads have answered, with nothing restarted. In case (c) the
  line goes once 30 minutes have passed with every change found announced.
- **R15. Doubt means reading again.** bunki reads everything it shows once when
  it starts, when the time of day has moved more than 5 seconds, either way, from
  what bunki expected (the computer woke from sleep, or its clock was set), and
  when the signs it was following were cut short, replaced or can't be
  understood. With a koto that announces in a version of the format bunki doesn't
  know, each announcement counts as one that names nothing bunki can place. None
  of these by itself makes R12's line show.
- **R16. A read that fails is still said where it is today.** Each of the four
  kinds keeps the words and the behaviour it has for a failed read. A workflow
  step whose read fails is replaced by the sentence that it can't be read, hearing
  or not.

### What is asked of koto and niwa

- **R17. koto announces every change.** Every koto command that makes a change on
  this computer announces it, after the last thing it writes and before it
  returns, whether it ends well or with an error. A command that brings records
  from another computer into this one's store is one of them. It covers sessions that are
  created, renamed, replaced, removed or pruned, decisions copied from another
  session, records repaired later, and a mode written while reading one. A change
  to a file that leaves every answer the same, such as renewing a lease, needn't
  be announced. An announcement that fails never changes a command's result, and
  no command waits on another program to announce.
- **R18. koto says whether it announces and where.** One koto command, which
  writes nothing, says that this koto announces changes, in what version of the
  format, and where, so that bunki holds no path of koto's by heart. An
  announcement carries the kind of change and the names needed to read less; it
  carries no text of a question or an answer. A reader may treat any announcement
  it doesn't understand as "anything may have changed".
- **R19. niwa's side.** niwa states as a promise what holds today: a session's
  mode changed with niwa always moves that session's published state file, and
  the file is replaced whole. And a mode set with niwa reaches koto's record
  before niwa's command returns, in a workspace where koto answers for the mode.
  The exception is a mode an agent sets where passing it on would take settings
  from that agent's own environment; that one arrives as it does today.
  With a niwa that does neither, a mode set with niwa shows within 2 seconds of
  koto's record getting it, which may be much later, and R12's line isn't shown
  for it.
- **R20. The asks are general.** Each ask is written for any reader and names no
  bunki behaviour. bunki's part that depends on an ask starts only once the
  repository's maintainer has accepted it in the issue that holds it. If koto
  refuses, this feature isn't built as written and comes back to its
  requirements. If niwa refuses, only the second half of R3 is dropped.

### Non-functional

- **R21. Looking is cheap.** What bunki-core does to notice changes, on 50 listed
  sessions with none changing, takes under 1% of one processor core on average.
  That is one limit for all its looks together, the record's own and this
  feature's.
- **R22. bunki stays a reader.** bunki writes, shortens or removes nothing in
  koto's or niwa's folders for this, follows no link out of them, adds no module
  outside the standard library, and shows no text it found in an announcement.
- **R23. Delivered in steps.** The work can land as several pull requests, each
  of which passes every check the repository has then. Until the pull request
  that takes the timers for questions and steps away, bunki works as it did with
  any koto.
- **R24. Earlier bounds are amended.** The documents that set a cycle or a 10
  second bound for questions and steps say what replaced it.

## Acceptance Criteria

"Fake koto" and "fake niwa" are the repository's scripted ones, whose logs count
every start. The fake koto announces, unless a criterion says otherwise, by
leaving what the design says koto leaves. "The line" is R12's sentence. Time in a
criterion with fakes is the test's own clock: moving it on step by step isn't a
jump, and a jump is moving it at once.

- [ ] AC1 (R1). With a real koto that announces, in a throwaway home: a question
  raised for the person, and one passed up to them, each show within 2 seconds of
  the command returning. One answered, one settled, one withdrawn and one passed
  on to somebody else each leave the list and the count within 2 seconds. The same
  holds with the window minimised, and the notification is sent.
- [ ] AC2 (R2, R3, R4). With the same koto, each of these shows within 2 seconds
  of the command returning: a wait declared and one cleared on a stopped session;
  the end of a wait on another session, when that session finishes; the end of a
  wait on a question, when it's answered; the wait of a shown question's raiser,
  set and cleared; a mode set with koto on a stopped
  session with nothing armed; a workflow started, and one moved to another step,
  in an open conversation's folder.
- [ ] AC3 (R3, R19). With a koto and a niwa that both do what's asked of them, a
  mode set with `niwa mode set` on such a session shows within 2 seconds of the
  command returning. With a niwa that doesn't, it shows within 2 seconds of `koto
  session mode get` running with niwa's values, and the line never shows.
- [ ] AC4 (R5). With 20 trees and a fake koto that takes 0.5 seconds a read, an
  announced question naming a session of any one tree shows within 2 seconds,
  and so does each of three announced together in three trees. With a fake that
  takes 4 seconds, one announced alone shows within 5, and one announced just
  after a read of all 20 trees was queued shows within 9, ahead of the trees still
  waiting. With either fake, one that names no session bunki knows shows within
  the time it takes to read all 20 trees two at a time, plus 5 seconds.
- [ ] AC5 (R6). A lease on a mode that ends, a person's last use of a session
  reaching 15 minutes and a wait's clock time falling due each change the window
  within 2 seconds of the moment, with no announcement and no koto started, and
  none makes the line show. The same holds while the line already shows, and with
  a fake koto that takes 4 seconds a read.
- [ ] AC6 (R7). With 20 sessions listed, 10 stopped and 5 of those waiting, two
  conversations open, two questions shown and nobody touching the window, 10
  minutes start no koto at all apart from the lease of a person who's present,
  and no niwa but the listing and each workspace's lineage at most once a minute.
- [ ] AC7 (R8, R9). In AC6's set-up, the 31st minute after the last full read has
  each thing shown read once more, with never more than two reads of a kind
  running, four for waits, with a fake koto that takes 1 second a read. With no
  window open, nothing is read then.
- [ ] AC8 (R9). With 100 announcements in 10 seconds that name no session a
  window shows, no tree's questions and no folder's steps are read more than 3
  times. With 100 in 10 seconds that all name one shown session, its tree is read
  no more often than one read after another allows, and the limits on reads at
  once hold. An announcement that comes while a read of the same thing runs is
  followed by one more read, and the page shows that read's answer.
- [ ] AC9 (R10). The repository's tests of the band, the needs list, raisers,
  waits, modes, steps and notifications pass. Those whose subject is the timer
  are the only ones changed, and the pull request lists each with what replaced
  it. After 10 minutes with nothing changing, the page still tells whether a
  shown question's raiser is stopped on it, the question's age has gone up by 10
  minutes, and the heading doesn't end in "may be old". A question first found by
  the slow check, by R13's read, by the read at a wake or by Refresh sends its
  notification.
- [ ] AC10 (R11, R12). Both when bunki starts with a fake koto that doesn't
  announce and within 5 seconds of one being put in place while it runs, the
  line shows with "Update koto to fix this.", the heading ends in "may be old",
  and the questions last read stay. With a tree that can't be read the heading
  ends in "incomplete" instead, and during a first read in "reading". The waits and
  steps last read stay too.
- [ ] AC11 (R11, R12). Taking away the permission to read the place, taking away
  the permission to write it, and putting a link or a folder where koto's file
  belongs each show the line, with no addition, within 5 seconds.
- [ ] AC12 (R11). A step, a question, a wait and a mode that each changed with no
  announcement, found when the person presses Refresh, show at once, and the line
  shows 10 seconds later with "A session may be using an older koto." It shows too
  when the only announcement in that time names another shown session, one that
  has nothing to do with the change. The line doesn't show when the
  announcement comes 5 seconds after that read, when only a lease's end moved, or
  when a read found nothing changed.
- [ ] AC13 (R13). While the line shows, a question, a wait, a mode and a step that
  change with no announcement each show within 70 seconds. With no announcement,
  no Refresh and nothing new shown, no thing is read twice within 60 seconds.
  Refresh reads at once, and in case (c) an announced question shows within 2
  seconds.
- [ ] AC14 (R14). After AC10 and after each case of AC11, putting things back
  makes bunki read everything it shows within 5 seconds. A question raised in
  between shows, and the line goes when those reads have answered and not before,
  with no restart. After AC12, the line goes 30 minutes after the last change
  found with no announcement.
- [ ] AC15 (R15). Each of these makes one read of everything shown and no line:
  bunki-core starting, a jump of the clock of 6 seconds forward, one of 6 seconds
  back, and the announcements bunki had followed being cut short, removed, put
  back as a new file, or followed by one whose kind bunki doesn't know. With a
  koto that announces in a version bunki doesn't know, an announced question shows
  within the time AC4 gives one that names no session bunki knows, with no line.
- [ ] AC16 (R16). For each of the four kinds, the existing test of its failed read
  passes while hearing and while not. A step whose read fails isn't kept.
- [ ] AC17 (R17). In koto's own tests, once each of these commands has returned
  there's an announcement that wasn't there before, and a read made after it gives
  the new answer: a question raised, answered, settled, withdrawn, passed up,
  copied into another session and repaired; a wait set, cleared, replaced and
  ended by its session going on; a mode set, leased, released and written by a
  read; a session created, moved to another state, finished, renamed, replaced,
  removed and pruned; an anchor closed; records pulled from a shared store. A
  reader that runs at the moment the announcement appears already gets the new
  answer. A command refused after it had written announces too. With the place
  unwritable, or held open by a reader that has stopped reading, each command
  returns with the same stdout and exit code.
- [ ] AC18 (R18). koto's command prints the place and the version of the format,
  and leaves every file of the store as it was. bunki finds the announcements in
  a store whose place that command moved. A search of everything AC17 announced
  finds none of the words of its questions and answers.
- [ ] AC19 (R19). niwa's published guide states the promise, and niwa's tests show
  that `niwa mode set` replaces the state file with a new one. After it returns in
  a workspace whose mode question koto answers, koto's own read gives the new
  mode.
- [ ] AC20 (R20). Neither the change nor the ask in koto's and niwa's repositories
  holds the word "bunki", outside a line that says who asked, and the pull
  request for each of bunki's parts that needs an ask links the issue where a
  maintainer accepted it.
- [ ] AC21 (R21). A benchmark of an idle bunki-core with 50 listed sessions, 20 of
  them stopped, covers every look it makes, and a test fails when its processor
  time is 1% of one core or more, averaged over the looks of one minute.
- [ ] AC22 (R22). The repository's guard checks pass, among them the one on modules
  and the trace of files bunki-core opens, with no write under koto's or niwa's
  folders. A link in the place of the announcements isn't followed. An
  announcement whose session name holds a slash, a newline, a control character
  or 10,000 letters puts none of it on the page and makes bunki open no other
  file.
- [ ] AC23 (R23, R24). Every pull request of this work passes the repository's
  checks when it's merged. Before the one that takes the timers away, bunki's
  tests from before this work pass unchanged with a fake koto that doesn't
  announce. The questions and
  step-line requirements each say which of their bounds this feature replaced.

## Out of Scope

- **The window's one record** and the way windows hear about it. That's separate
  work this feature builds on. This feature changes only what makes bunki read a
  question, a wait, a mode or a step again.
- **The list of sessions and who started whom.** bunki already looks for signs of
  a change there, and its once-a-minute check stays.
- **Working or idle, and the conversation.** They come from the agent's own
  records.
- **Permission requests**, which already reach bunki directly.
- **Making koto's reads faster.** The design may ask for one read that answers for
  several trees, but how fast a single read is stays koto's own work.
- **Answering a question in the window.** The window shows a question's choices
  and doesn't act on them, as today.
- **Which record wins when koto and niwa disagree on a mode.** bunki asks koto
  first, as today.
- **Another koto home.** bunki reads the default store of the person running it.
  A session that keeps its records elsewhere isn't shown today either.
- **Changes made on another computer** that shares a session store. The copy that
  later arrives on this computer is found by the slow check at the latest.
- **Other readers.** What koto announces may serve them, but none is weighed here.

## Known Limitations

- An older koto run inside a session makes a change with no sign and no error. If
  it's a question and nothing else that session does is noticed first, it can
  take up to 30 minutes to show.
- A koto command killed between its last write and its announcement, or run on a
  full disk, leaves a change unannounced. The slow check finds it.
- An announcement that names nothing bunki can place accounts for any change. In
  a store where those are frequent, an older koto in one session may go unnoticed;
  the slow check still finds what it changed.
- A question's read covers the whole tree, and one announcement can call for a
  read of every tree shown when it doesn't name a session bunki knows. On a slow
  store those reads take longer than 2 seconds.

## Decisions and Trade-offs

- **Two seconds is promised only while koto answers quickly.** An announcement
  tells bunki when to read and can't make the read faster. Putting the question
  itself in the announcement would have avoided the read, but would make a second
  copy of a record that koto works out from several sessions each time it's asked.
- **A slow check stays.** Without one, a change that nothing announced would never
  show, and the most likely cause, an older koto in a session's search path,
  gives no error anywhere. Thirty minutes keeps an idle window quiet and bounds
  how long a miss can last. No check at all, and one every minute, were weighed:
  the first hides a miss for good, the second is today's cost again. The product
  owner can change the figure.
- **Once a minute while it can't hear.** Going back to today's five seconds would
  keep the window fresher with an old koto, and would keep all of the old asking
  in place for good. Once a minute, with a line that says so, keeps the window
  usable and gives a reason to update.
- **What was read stays on the page while bunki can't hear.** An empty list would
  read as nothing waiting. The workflow step keeps its rule that a failed read
  removes it, because not hearing isn't a failed read.
- **An answer that changed is what counts, not a file that moved.** bunki itself
  renews a lease in a session's mode record while the person is present. If each
  rewrite were a change, bunki would keep waking itself.
- **niwa has little to add.** Its record of a mode is already a published file. It
  lacks a promise that the file moves on every change, and passing a mode it sets
  on to koto, which today happens only the next time niwa asks koto.
- **Questions raised while bunki couldn't hear notify as usual** when they're
  found, under the rules notifications have today.

## References

- `docs/notes/core-koto-reads.md`: how bunki reads questions, waits, modes and
  steps from koto today.
- `docs/notes/core-guards.md`: what bunki-core may read, write and run.
- [PRD-window-needs](PRD-window-needs.md) (its R12 and R19) and
  [PRD-bunki-workflow-step-line](PRD-bunki-workflow-step-line.md) (its R16 and
  R17): the bounds R24 amends.
