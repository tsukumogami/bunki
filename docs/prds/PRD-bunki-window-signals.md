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
  window within two seconds of the moment it can be read on this computer. A
  window left open over quiet sessions starts no program to look for them. When
  bunki can't hear about changes any more, the window says so, and it comes right
  by itself.
motivating_context: |
  The work on one record of what the window shows takes the page's own timers
  away and leaves two in bunki-core, for questions and workflow steps, because
  no file koto writes says that either has changed. It names a sign from koto as
  what would replace them. It also still runs niwa once a minute.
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
It also runs niwa's listing, and its read of who started whom, once a minute when
nothing has changed.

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
- As a developer who starts, renames and removes sessions from a terminal, I want
  the list to follow without a pause, so that I don't press Refresh to find them.
- As a person who opens a laptop that has slept, I want the window to show what
  the sessions need now, so that I don't act on what they needed last night.
- As a maintainer who has put an older koto in place, I want the window to say
  that it may be out of date and why, and to catch up without a restart once the
  newer koto is back, so that I never take silence for good news.
- As a developer with an older koto left in one session, I want the window to say
  that some changes reach it late, so that I know to update that session.
- As a maintainer of koto or niwa, I want to read what bunki asks for as a
  promise useful to any reader, so that I can accept or refuse it without
  learning how bunki works.

## Requirements

Words used below:

- **The four kinds**: questions waiting on the person; the wait declared by a stopped session, or
  by the session that raised a shown question; a session's mode, which the window shows only
  through what it says under a stopped session with nothing armed, that is with nothing declared
  that will wake it; and the workflow steps of an open conversation.
- **Shown**: in a window that's open, minimised or hidden windows included. With
  no window open bunki reads none of the four kinds, as today.
- **On this computer**: made by a command that ran on the computer bunki runs on.
  R1 to R4 are about these changes only.
- **Readable here**: a change is readable here from the moment it can be read on this computer. The
  2 seconds of R1 to R5 count from that moment. With a store koto shares with other computers, koto
  uploads a question, and what's stored with it, first and only then writes it on this computer, so
  nobody can read it here before that. The upload comes before the 2 seconds and isn't in them.
  Other changes, such as steps, modes and links, are written here first and uploaded after. This
  says what is counted and isn't a looser goal: the upload's own time is measured and written down
  beside the 2 seconds (AC1), and nothing is called met on the 2 seconds until that figure is known.
- **The record**: the one record of what the window shows, which bunki-core is
  being given in work of its own (tsukumogami/bunki#300). Its plan has
  it follow waits and modes by looking at files, and ask for questions and steps
  every 5 to 7 seconds. **The record's timers** are those two.
- **A line**: the sign koto leaves for a change (R17).
- **Hearing**: neither R11 (a) nor (b) holds.
- **koto's first and second part**: the two parts R17 splits its ask into.

### What the window does

- **R1. Questions show and leave at once.** A question raised for the person on
  this computer, or passed up to them, shows under "Waiting on you" within 2
  seconds of being readable here. One that is answered, settled, withdrawn or
  passed on leaves, and the count follows, within the same time.
- **R2. Waits.** The line under a stopped session follows a wait that's declared,
  cleared or ended within 2 seconds of that being readable here. That holds when a
  wait ends because another session finished or a question was answered. The wait of
  the session that raised a shown question is followed in the same way.
- **R3. Mode.** When a session's mode changes, what the window says under it
  follows within 2 seconds of koto's record of the mode changing. Where koto has
  none, it follows niwa's record within the 5 seconds of R25.
- **R4. Steps.** The workflow steps of an open conversation follow every workflow
  koto runs in that session's folder, one just started included, within 2
  seconds of the change being readable here.
- **R5. The two seconds, a slow koto and a busy session.** R1 to R4 hold while bunki is hearing
  and koto answers the read a change needs within 1 second. When koto takes longer, the change
  takes at most 1 second plus that read, and plus what's left of a read of the same thing that was
  already running. The first change to something after a quiet spell is asked about at once.
  Further changes to the same thing are gathered, and asked about no sooner than 2 seconds after
  the last read of it began, so a change in the middle of a burst may take 2 seconds longer. A
  workflow started within 5 seconds of another session being made or removed may show up to 5
  seconds later, since a line about a session bunki doesn't know doesn't say whose it is. R2 and
  R3 hold whether bunki hears or not, but for a wait on a question: its end is known from the
  question, so while bunki isn't hearing it follows the question on the record's timers.
- **R6. Changes made by time alone** follow the record's own rules: a mode that
  turns 15 minutes after the person last used the session, a lease that ends and a
  wait's clock time falling due. This feature takes none of them away.
- **R7. Quiet when nothing changes.** While bunki is hearing, no clock makes it
  start koto or niwa. It starts one of them only when a line, a file it looks at
  or R8's look says something changed; to show something for the first time; for
  something the person did; after a read that failed, as today or less often; at
  the moments in R6; in the states in which R25 lists once a minute; and for the reads in R14 and
  R15. The lease that tells koto a
  person is present, which bunki renews while they are, isn't a read and stays.
- **R8. A look behind the lines.** While a window is open, bunki compares about
  once a minute the change times of koto's session files with those of the look
  before. It starts no program for that and opens no file. When something changed
  that no read has seen since, bunki asks koto once, for the tree or the
  conversation it belongs to and for no other. A missed line on this computer so
  costs at most about a minute, for every change that moves such a file. Known
  Limitations names those that don't.
- **R9. A busy store costs no more than today.** The limits on how many reads run
  at once stay as the record has them. Several changes close together are read
  once, and a change made while a read runs is followed by another read. When bunki
  can't tell what a line is about, it reads everything it shows at most once in 5
  seconds.
- **R10. What the window says stays.** The order, grouping, hold, merging and
  count of what waits on the person, every mark and its words, and when a
  notification is sent stay as they are. Four rules that rest today on reads
  being repeated are kept without the repeats: the raiser of a shown question can
  be read for as long as the question is shown; a question's age keeps counting;
  an answer isn't called old only because nothing has changed since; and a
  notification is sent for a question found by any read.

### When bunki can't hear

- **R11. bunki knows it can't hear.** bunki finds each of these within 5 seconds:
  - (a) the koto it runs is too old to leave lines, whether it was when bunki
    started or was put in place since, or can't be started at all;
  - (b) the place of the lines exists and can't be read, or isn't what koto
    promises there, or koto gives its format a version bunki doesn't know.

  And (c) when R8's look leads to an answer that changed, with no line since the look before
  about the session it noticed, some
  koto changed the store without leaving one. That can be an older koto used
  inside a session. bunki still hears the others.
- **R12. The window says so.** In (a) and (b) the parts fed by lines, "Waiting on you" and the
  step line, say they may be out of date, in the words and the place the window has for a part
  that is. In (a) it adds "Update koto to fix this.", but for a koto that can't be started, where
  today's words for that stay. In (b) it adds "Update bunki to fix this." when the format has a
  version bunki doesn't know, since koto is then the newer of the two. In (c) those parts stay as
  they are and the window adds, for 30 minutes after the last such change, "Some changes reach
  bunki late. A session may be using an older koto, or fetching changes from another computer."
  The two look alike from here. It does so only while the koto bunki runs says it writes every
  kind of change of koto's second part. While one is missing, a current koto makes changes with no
  line too, and the sentence would blame the wrong thing. While (a) or (b) holds, their words show
  and (c)'s don't. No other part of the window says anything, and what was last read stays.
- **R13. It works as it did before.** While it isn't hearing, bunki asks for
  questions and steps on the record's timers, so everything shows as it would
  without this feature. While it hears, those timers stand still.
- **R14. It comes right by itself.** When the reason in (a) or (b) is gone, bunki
  hears again within 5 seconds, reads the questions and steps it shows, and takes
  the words away once those reads have answered, with nothing restarted.
- **R15. Doubt means reading again.** bunki reads the questions and steps it shows
  once when it starts, when the time of day has moved more than 5 seconds, either
  way, from what it expected (the computer woke from sleep, or its clock was set),
  and when it can't find its place in the lines any more. A line of a kind bunki
  doesn't know counts as one it can't tell the subject of. None of these by itself
  makes R12's words show.
- **R16. A read that fails is still said where it is today.** Each of the four
  kinds keeps the words and the behaviour it has for a failed read. A workflow
  step whose read fails is replaced by the sentence that it can't be read, hearing
  or not.

### What is asked of koto and niwa

The shape of what R17 and R18 ask is agreed in
[koto#1310](https://github.com/tsukumogami/koto/issues/1310), and not built yet.

- **R17. koto leaves a line for every change.** Each koto command that changes an answer about a
  question or a step on this computer leaves a line for each kind of change and session, once that
  change is on disk and before the command returns, in one file for the whole koto home. The line
  says what kind of change it was and which koto session it was, by name and id. Every change to a
  question is of one kind, so a reader asks koto what happened. A question's content is written
  after the question and has a line of its own, of the same kind. A question that's answered from
  another session gives the session that raised it as well, and one passed up or carried up gives
  the session it left and the one that holds it now. One for a link made or removed gives child
  and parent, and one for a session that moves in its tree with no link gives the child, the old
  parent and the new one. In a first part koto does so for questions, for steps, and for sessions
  made, linked, unlinked, moved in their tree and removed: three kinds, one for each of the three.
  In a second it does for moves of a session's folder, imports and records that a command which
  writes pulled from a shared store. Each of those three has a kind of its own. One that a mere
  read pulled leaves none; R8's look finds those. A session that's built aside and put in place
  when it's finished, as in a replace or an import, gets its line when it's in place, and R1 to R4
  count from there. A line that can't be written never fails the command.
- **R18. What a reader can rely on.** koto tells a program where the file is, which version its
  format has and which kinds of change this koto writes. The list of kinds shows which of the two
  parts are there. The version goes up only when a reader of the one before would break; a new
  kind or field doesn't raise it. koto's list of stable surfaces promises the place and the
  format. A line never holds what a question or an answer says. A command that only reads leaves
  no line. No two lines are the same, so a reader that kept the last line it read can tell that
  the file was cut. The file is readable by its owner alone and is never sent to a shared store.
  koto's answer about a tree's open questions also names every session it went through, so that a
  reader can tell which tree a line belongs to.
- **R19. niwa's side.** bunki needs nothing new from niwa for this feature. A mode
  set with niwa in a workspace where koto keeps the mode shows as soon as koto has
  it, and [niwa#1970](https://github.com/tsukumogami/niwa/issues/1970) is what
  brings that moment close to the command.
- **R20. The asks are general.** Each ask is written for any reader and names no
  bunki behaviour. A part of bunki that depends on koto's lines isn't built before
  koto has agreed their shape.

### The rest

- **R21. Looking is cheap.** What bunki-core does to notice changes, on 50 listed
  sessions with none changing and a koto home of 3,000 sessions, takes under 1% of
  one processor core on average. That is one limit for all its looks together, the
  record's own and this feature's.
- **R22. bunki stays a reader.** bunki writes, shortens or removes nothing in
  koto's or niwa's folders for this, follows no link out of them, adds no module
  outside the standard library, and shows no text it found in a line.
- **R23. Delivered in steps.** The work lands as several pull requests, each of
  which passes every check the repository has then. What needs nothing from koto
  goes first. The record's timers stop while bunki hears in a change of its own,
  after the lines have been followed beside them in daily use for at least a day
  with no change made on that computer found that lacked a line.
- **R24. Earlier bounds are amended.** The documents that set a cycle or a 10
  second bound for questions and steps say what replaced it.
- **R25. niwa runs on signs alone.** bunki runs niwa's listing, and its read of who
  started whom, when something changed that could change the answer, and not by the
  clock. A session started, stopped, renamed, removed or handed on shows within 5
  seconds while niwa answers within 1, whichever program did it. So does a
  workspace added to niwa or taken out of it, and so does a mode set with niwa. A
  workspace whose files can't be looked at is marked out of date in the list, as
  today, and is listed once a minute until they can. bunki also asks niwa once a
  minute while niwa's answer isn't a list and while a workspace bunki was started
  with isn't there. The end of a session's process runs the listing once, whatever
  the session was doing, and so does a session whose job file doesn't go with what
  niwa last said of it. bunki needs nothing new from niwa for this, so there's no
  niwa too old for it.
- **R26. Every session alike, and only what's shown.** R1 to R25 hold in the same
  way for a session bunki didn't start. A change in a session that no open window
  shows starts no koto, except where bunki can't tell whose change it is (R9).
- **R27. Nothing that moves takes a press.** When a question arrives or leaves, a
  wait ends or a part turns out of date, no click and no key press meant for what
  was there before lands on what took its place, for 700 milliseconds after
  the move, as the window's guard has it today. Details that arrive under R28 are
  such a move.
- **R28. A question's details come in behind it.** koto writes a question first and
  its content after, so the question shows at once, with no error, and R1's 2
  seconds count from when the question itself is readable here, not its content.
  While content that was announced isn't there yet, the card may say that details
  are coming, for 5 seconds at most. After that it shows the question without them, since some never come. Details
  that come later still are filled in.

## Acceptance Criteria

"Fake koto" and "fake niwa" are the repository's scripted ones, whose logs count
every start. The fake koto leaves lines unless a criterion says otherwise. Time in
a criterion with fakes is the test's own clock: moving it on step by step isn't a
jump, and a jump is moving it at once. Each timed change follows a quiet spell of
more than 2 seconds unless a criterion says otherwise. In a quiet period none of
R6's moments falls due. A **timed bound** is 2 seconds when koto's read takes up to
1 second, and otherwise 1 second plus that read, as R5 has it; a criterion that uses
one records how long the read took.

- [ ] AC1 (R1). With a released koto that leaves lines, in a throwaway home: a
  question raised for the person, and one passed up to them, each show within the
  timed bound of being readable here. One answered, one settled, one withdrawn
  and one passed on to somebody else each leave the list and the count within the
  same bound. The time is taken from when the change is readable here to the card on
  the page, once with a tree that holds one open question and once with one that
  holds 40, in a store of at least 1,000 sessions. The same holds with the window
  minimised, and the notification is sent. With a store koto shares with other
  computers, ten raises are timed in two stretches, written down side by side: from
  the start of the raise until the question is readable here, which has no bound, and
  from there until bunki shows it.
- [ ] AC2 (R2, R3, R4). With the same koto, each of these shows within the timed
  bound of being readable here: a wait declared and one cleared on a stopped session;
  the end of a wait on another session, when that session finishes; the end of a
  wait on a question, when it's answered; the wait of a shown question's raiser,
  set and cleared; a mode set with koto on a stopped session with nothing armed; a
  workflow started, and one moved to another step, in an open conversation's
  folder.
- [ ] AC3 (R3, R19). A mode set with niwa on a session koto has no mode for shows
  within 5 seconds of niwa's record of it changing, with a niwa that answers within
  1 second. Where koto keeps the mode, it shows within 2 seconds of koto's record
  changing.
- [ ] AC4 (R5, R9). With 20 trees and a fake koto that takes 0.5 seconds a read, a
  question in any one tree shows within 2 seconds, and so does each of two raised
  together in two trees. With a fake that takes 4 seconds, one raised alone shows
  within 5. Of ten changes in one tree within 5 seconds, the first is read at once,
  the tree is read at most 4 times, and the page ends on the last answer. With the
  fake that takes 4 seconds, one that comes while the tree is being read is followed by
  one more read, and shows within 1 second plus what was left of the first read plus the
  second.
- [ ] AC5 (R6). The record's tests of a mode's 15 minutes, a lease that ends and a
  wait's clock time pass unchanged while bunki hears and its timers stand still.
- [ ] AC6 (R7, R25). With 20 sessions listed, 10 stopped and 5 of those waiting,
  two conversations open, two questions shown, lines being heard and nobody touching
  the window, 10 minutes start no koto and no niwa at all. With no window open,
  none of the four kinds is read either, whatever lines come.
- [ ] AC7 (R8). In AC6's set-up, a question raised, one answered and a step taken
  with no line each show within 70 seconds plus koto's read, and koto's
  log shows one read, of that tree or that conversation. A question or a
  step with a line starts no second read at the next look. A file that moved with no changed answer
  starts at most one read, and shows no words.
- [ ] AC8 (R9, R26). With 100 lines in 10 seconds about sessions no window shows, none of them
  about a session made or removed, koto isn't started. With two workspaces and a window on one of
  them, a question in the other starts none either. With 100 lines in 10 seconds whose subject
  bunki can't tell, no tree's questions and no conversation's steps are read more than 3 times,
  and each is read at least once after the last line.
- [ ] AC9 (R10). The repository's tests of the band, the needs list, raisers,
  waits, modes, steps and notifications pass. Those whose subject is the timer are
  the only ones changed, and the pull request lists each with what replaced it.
  After 10 minutes with nothing changing, the page still tells whether a shown
  question's raiser is stopped on it, and the question's age has gone up by 10
  minutes. A question first found by R8's look, by a read at a wake or by Refresh
  sends its notification.
- [ ] AC10 (R11, R12, R13). Both when bunki starts with a fake koto that leaves no
  lines and within 5 seconds of one being put in place while it runs, "Waiting on
  you" and the step line say they may be out of date, with "Update koto to fix
  this.", and no other part does. The questions and steps last read stay. A
  question and a step then show within 7 seconds plus the read, as on the record's
  timers. A stopped session's wait on a question ends within the same time of its
  answer. With no koto that can be started, the same two parts say what they say
  today.
- [ ] AC11 (R11, R12). Taking away the permission to read koto's file, and putting a link or a
  folder in its place, and a fake koto that gives the format a version bunki doesn't know, each
  make the same two parts say so within 5 seconds, without the sentence about updating koto. In the
  last case they add "Update bunki to fix this.", which the others don't, and no line is read.
- [ ] AC12 (R11, R12). With a fake koto that has both parts, the sentence of R12 (c) shows after
  AC7's changes with no line, and goes 30 minutes after the last of them. Meanwhile a change with
  a line still shows within 2 seconds, and the record's timers don't start. The sentence doesn't
  show when a file moved and the answer stayed the same, nor with a fake that has the first part
  alone or only some kinds of the second.
- [ ] AC13 (R14). After AC10 and after each case of AC11, putting things back makes
  bunki read the questions and steps it shows within 5 seconds. A question raised
  in between shows, and the words go when those reads have answered and not before,
  with no restart. After that, koto's log shows no further read while nothing
  changes.
- [ ] AC14 (R15). Each of these makes one read of the questions and steps shown
  and no words: bunki-core starting, a jump of the clock of 6 seconds forward, one
  of 6 seconds back, and koto's file being cut short, removed or put back as a new
  file. So does a line of an unknown kind. A jump of 4 seconds
  makes none.
- [ ] AC15 (R16). For each of the four kinds, the existing test of its failed read
  passes while hearing and while not. A step whose read fails isn't kept.
- [ ] AC16 (R17). In koto's own tests, once each of these commands has returned there's a line for
  it that wasn't there before: a question raised, answered, settled, withdrawn, passed up, passed
  on and carried up, and its content written; a session made, moved to another step, rewound,
  finished, cancelled, linked, unlinked and removed; an anchor moved under another dispatcher.
  Each line gives the right kind and the session's name and id; the raiser as well when another
  session answered; both sessions of a question passed up or carried up; child and parent of a
  link and an unlink; child, old and new parent of a move. A reader that asks koto as soon as the
  line appears gets the new answer. A command that only reads leaves no line. With the file
  unwritable each command gives the same answer and exit code, with one warning on its error
  output. For the second part the same holds for a move of a session's folder, an import and a
  record that a command which writes fetched from a shared store.
- [ ] AC17 (R18). koto's own output gives the file's place, its format's version and the kinds
  this koto writes. The second part adds its three kinds to that list and leaves the version as it
  was. koto's list of stable surfaces promises the place and the format. The file can be read and
  written by its owner alone, and a push to a shared store doesn't take it along. A reader that
  kept its last line finds out that the file was cut, also when it has grown past its old length
  since. A search of the lines of AC16 finds none of the words of its questions and answers. The
  answer about a tree's open questions names each session of a tree three levels deep.
- [ ] AC18 (R20). Neither the change nor the ask in koto's repository holds the
  word "bunki" outside a line that says who asked, and each of bunki's pull
  requests that needs koto's lines links the issue where koto agreed them.
- [ ] AC19 (R21). A benchmark of an idle bunki-core with 50 listed sessions, 20 of
  them stopped, and a koto home of 3,000 sessions covers every look it makes. A test
  fails when its processor time is 1% of one core or more, averaged over the looks
  of two minutes.
- [ ] AC20 (R22). The repository's guard checks pass, among them the one on modules
  and the trace of files bunki-core opens, with no write under koto's or niwa's
  folders. A link in the place of koto's file isn't followed. A line whose session
  name holds a slash, a newline, a control character or 10,000 letters puts none of
  it on the page and makes bunki open no other file.
- [ ] AC21 (R23, R24). Every pull request of this work passes the repository's checks when it's
  merged. The one that stops the timers says on which day or days, at least one whole day, the
  lines were followed beside them, and that no change made on that computer without a line was
  found in that time. The part that needs nothing from koto was merged before any that does. The
  requirements for questions and for the step line each say which of their bounds this feature
  replaced.
- [ ] AC22 (R25). With the fake niwa, each of these runs the listing once and shows
  within 5 seconds: a session started, stopped, renamed and removed by a program
  other than bunki, and a workspace added and one removed. One handed on to another
  session runs the read of who started whom. Over an hour with none of them neither
  runs. While a workspace's files can't be looked at, the list marks it out of date
  and the listing runs once a minute, and both end with the first listing after they
  can. The listing also runs once a minute while the fake's answer isn't a list and
  while a workspace bunki was started with isn't there. It runs once when a session's
  process ends, whether the session was working, waiting or at rest, and once when
  a job file doesn't go with niwa's last answer about it. These six changes
  and the hand-off are made once with a released niwa too, in a throwaway home, and each shows.
- [ ] AC23 (R26). AC1, AC4 and AC7 are run once with a session started from a
  terminal, which bunki had no part in.
- [ ] AC24 (R27). With the pointer resting on a question, a permission card or the
  message box, and with the focus on each, a question that arrives above it, one
  that leaves, a wait line that goes and the words of R12 appearing and going each
  leave the next click and key press within 700 milliseconds without an effect on
  whatever moved into its place. A click made after that works, and typing in the
  message box goes on reaching it throughout. The existing cases of stray presses
  keep their checks.
- [ ] AC25 (R27, R28). A question whose content is written after it shows within R1's bound of its
  first line, with no error. Once the card draws a question's details, which is work of its own,
  they show after the second line when that comes while the read for the first still runs, and
  when it comes 20 seconds later. With content that never comes, nothing says that details are
  coming once 5 seconds have passed. Details that arrive with the pointer or the focus on one of
  the card's buttons leave the next click and key press within 700 milliseconds without an effect
  on whatever moved into its place.

## Out of Scope

- **The window's one record** and the way windows hear about it. That's separate
  work this feature builds on. This feature changes only what makes bunki read a
  question or a step again, and what makes it run niwa.
- **Working or idle, and the conversation.** They come from the agent's own
  records.
- **Permission requests**, which already reach bunki directly.
- **Making koto's reads faster.** How fast a single read is stays koto's own work.
- **What a question says**, its options, how its details are read and drawn, what's
  withheld, and **answering it in the window**. This feature brings a question in on
  time, and says when its details follow (R28).
- **How the list and "Waiting on you" look**, their order and their count, and the
  window's words for loading, current, out of date and failed. This feature uses
  what's there.
- **Which record wins when koto and niwa disagree on a mode.** bunki asks koto
  first, as today.
- **Another koto home.** bunki reads the default store of the person running it.
  A session that keeps its records elsewhere isn't shown today either.
- **Questions raised on another computer** that shares a session store. bunki reads
  this computer's store only, as today. Known Limitations says what that misses and
  what would change it.
- **Other readers.** What koto writes may serve them, but none is weighed here.

## Known Limitations

- Three kinds of change move neither a line nor a file that R8's look compares, or
  move one bunki can't place: a value fetched from a shared store that replaces one
  already there; a link taken away by a koto that leaves no line for it; and a
  session made by such a koto with no link to a tree bunki shows. Each comes in
  with the next line about its tree, when the conversation is opened, with Refresh,
  or after a sleep.
- Until koto's second part is there, moves of a session's folder, imports and fetched
  records leave no line. R8's look finds most of them within about a minute, and
  R12's sentence about an older koto isn't shown.
- bunki sees what this computer's store holds. A question that exists only on
  another computer is missing, and koto's answer doesn't say so: an empty one means
  that nothing waits on this computer. One answered or withdrawn on another computer
  still looks open here until something here fetches its session, and a wait on it
  goes on. koto's read across computers takes one run for each tree and asks the
  shared store, which can take many seconds. bunki takes it up when koto can answer
  for several trees in one run: then at most every 5 minutes while a window is open,
  and at once when a window comes to the front, on Refresh and after a sleep. That
  will be an exception to R7 and is to be written as one.
- A change that niwa makes without moving a file bunki looks at, or one bunki
  misses, comes in with the next listing: at the next sign, with Refresh, or after
  a sleep. R8's look doesn't cover niwa.
- When a workflow was last active also moves with a context write, which leaves no
  line. That time on the step line may be about a minute behind.
- A mode set with niwa in a workspace where koto keeps the mode shows only once
  koto has been told, which today can be long after the command.
- A question's read covers the whole tree. On a store where that takes longer than
  a second, the 2 seconds don't hold. The time from the line to the card with many
  open questions is still to be measured, which AC1 does.

## Decisions and Trade-offs

- **Two seconds is promised only while koto answers quickly.** A line tells bunki
  when to read and can't make the read faster. Putting the question itself in the
  line would have avoided the read, but would make a second copy of a record that
  koto works out from several sessions each time it's asked. The two seconds count
  from when a change is readable here, since bunki can't show it sooner. A question's
  upload to a shared store comes before that, and how long it takes isn't known yet.
- **The first change at once, the rest gathered.** A working session can change
  many times a minute. Reading at every change would keep koto running without
  pause, and always waiting a little to gather would take that time from every
  single question.
- **A look at files stands behind the lines, not a read.** Asking koto for
  everything now and then finds every missed change and starts programs in a window
  where nothing happens, which is what this feature is to end. Comparing change
  times starts none and finds nearly all of them within a minute. koto makes no
  promise about those times: if it moves its files, the look stops finding things,
  the lines still work, and a test in bunki fails.
- **While it can't hear, bunki works as it did.** Asking more rarely than today
  would save work with an older koto and make the window later than it was before
  the feature. The timers are there already, so keeping them for this case costs
  least.
- **What was read stays on the page while bunki can't hear.** An empty list would
  read as nothing waiting. The workflow step keeps its rule that a failed read
  removes it, because not hearing isn't a failed read.
- **An answer that changed is what counts, not a file that moved.** koto rewrites
  files for its own reasons, and a file that moved with the same answer says
  nothing about an older koto.
- **Waits and modes stay on the record's looks.** The record's plan has them followed within
  two seconds from two files and a log. Lines for them could replace the looks
  later, but nothing here needs that.
- **Questions raised while bunki couldn't hear notify as usual** when they're
  found, under the rules notifications have today.

## References

- `docs/notes/core-koto-reads.md`: how bunki reads questions, waits, modes and
  steps from koto today.
- `docs/notes/core-guards.md`: what bunki-core may read, write and run.
- [PRD-window-needs](PRD-window-needs.md) (its R12 and R19) and
  [PRD-bunki-workflow-step-line](PRD-bunki-workflow-step-line.md) (its R16 and
  R17): the bounds R24 amends.
