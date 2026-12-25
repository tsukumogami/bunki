---
schema: prd/v1
status: Draft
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
upstream: docs/briefs/BRIEF-bunki-window-signals.md
motivating_context: |
  The work on one record of what the window shows takes the page's own timers
  away and leaves two in bunki-core, for questions and workflow steps, because
  no file koto writes says that either has changed. It names a sign from koto as
  what would replace them.
---

# PRD: Changes that reach bunki's window when they happen

## Status

Draft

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
- As a person who leaves bunki open on a laptop over twenty stopped sessions, I
  want it to do no work while nothing changes, so that I never close it to save
  the battery.
- As a maintainer who has put an older koto in place, I want the window to say
  that it may be out of date and why, and to catch up without a restart once the
  newer koto is back, so that I never take silence for good news.
- As a maintainer of koto or niwa, I want to read what bunki asks for as a
  promise useful to any reader, so that I can accept or refuse it without
  learning how bunki works.

## Requirements

Words used below:

- **The four kinds**: questions waiting on the person; the wait a stopped session
  declared; a session's mode, which the window shows only through what it says
  under a stopped session with nothing armed; and the workflow steps of an open
  conversation.
- **Change**: anything that makes koto's answer to one of bunki's reads of the
  four kinds different, apart from an age or the time of the read.
- **Announce**: leave a sign, where any program on the computer can look at it
  without starting koto, that a change was made.
- **Hearing**: bunki can look at that sign, and has no reason to believe a change
  was made without one.

### What the window does

- **R1. Questions show and leave at once.** A question raised for the person, or
  passed up to them, shows under "Waiting on you" within 2 seconds of the
  command that did it returning. One that is answered, settled, withdrawn or
  passed on leaves, and the count follows, within the same time.
- **R2. Waits.** The line under a stopped session follows a wait that's declared,
  cleared or ended within 2 seconds of the command returning. That holds when a
  wait ends because another session finished or a question was answered.
- **R3. Mode.** When a session's mode changes, what the window says under it
  follows within 2 seconds of the command returning. It holds for a change made
  with koto, and for one made with niwa once R19 is met.
- **R4. Steps.** The workflow steps of an open conversation follow every workflow
  koto runs in that session's folder, one just started included, within 2
  seconds of the command returning.
- **R5. The two seconds and a slow koto.** R1 to R4 hold while bunki is hearing,
  koto answers a read within 1 second and no more than 20 trees are shown. When
  koto takes longer, a change shows within 1 second plus the time the reads it
  needs take. When a change names a session bunki shows, the read of that
  session's own tree goes first.
- **R6. Changes made by time alone.** When an answer turns because a moment
  passes (a lease on a mode ends, a person hasn't used a session for 15 minutes,
  a wait's clock time falls due), the window follows within 2 seconds of that
  moment, though no command ran.
- **R7. Quiet when nothing changes.** While none of the four kinds changes and
  bunki is hearing, bunki starts no koto and no niwa process to look for them,
  however many sessions are listed or have been waiting, except the slow check
  of R8. Processes bunki starts for something else (niwa's listing and lineage
  at most once a minute, the lease for a person who's present, held messages)
  stay as they are and don't count.
- **R8. A slow check behind it.** While some window is open, bunki reads all it
  shows of the four kinds again every 30 minutes, spread so that no more reads
  run at once than for a change.
- **R9. A busy store costs no more than today.** Changes to sessions no window
  shows never make bunki start koto more often than its timers do today: at most
  one read of a tree's questions, and one of a folder's steps, every 5 seconds.
  Several changes close together are read once. A change made while a read runs
  is followed by another read.
- **R10. What the window says stays.** The order, grouping, hold, merging and
  count of what waits on the person, every mark and its words, and when a
  notification is sent stay as they are. Rules that rest on reads being repeated
  are kept without the repeats: the raiser of a shown question can be read for as
  long as the question is shown, a question's age keeps counting, and an answer
  isn't called old only because nothing has changed since.

### When bunki can't hear

- **R11. bunki knows it can't hear.** bunki isn't hearing in each of these
  cases, and finds out within the time given:
  - (a) the koto it runs is too old to announce, or was replaced by one that is:
    5 seconds after the replacement;
  - (b) the place where changes are announced can't be read, isn't what koto
    promises, or can't be written by koto: 5 seconds;
  - (c) a read finds a change that nothing announced within 10 seconds of the
    read: at once. It covers a session that runs an older koto than bunki does.
- **R12. The window says so.** While bunki isn't hearing, the "Waiting on you"
  heading ends in "may be old", and one line in the window says: "bunki can't hear
  about changes from koto. Questions, waits and workflow steps may be out of
  date." In case (a) it adds "Update koto to fix this." In case (c) it adds "A
  session is using an older koto." What was last read stays on the page.
- **R13. It asks slowly instead.** While it isn't hearing, bunki reads each of
  the four kinds about once a minute, and no more often, for what the window
  shows. The person's Refresh reads them at once.
- **R14. It comes right by itself.** When the reason in (a) or (b) is gone, bunki
  hears again within 5 seconds, reads everything it shows, and takes the line
  away once those reads have answered, with nothing restarted. In case (c) the
  line goes once 30 minutes have passed with every change found announced.
- **R15. Doubt means reading again.** bunki reads everything it shows once when
  it starts, when the computer wakes from sleep, and when the signs it was
  following were cut short, replaced or can't be understood. None of these by
  itself makes R12's line show.
- **R16. A read that fails is still said where it is today.** Each of the four
  kinds keeps the words and the behaviour it has for a failed read. A workflow
  step whose read fails is replaced by the sentence that it can't be read, hearing
  or not.

### What is asked of koto and niwa

- **R17. koto announces every change.** Every koto command that makes a change on
  this computer announces it, after the last thing it writes and before it
  returns, whether it ends well or with an error. It covers sessions that are
  created, renamed, replaced, removed or pruned, decisions copied from another
  session, records repaired later, and a mode written while reading one. A change
  to a file that leaves every answer the same, such as renewing a lease, needn't
  be announced. A failed announcement never fails or slows the command.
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
- **R20. The asks are general.** Each ask is written for any reader and names no
  bunki behaviour. bunki's part that depends on an ask starts only once the
  repository's maintainer has accepted it.

### Non-functional

- **R21. Looking is cheap.** What bunki-core does to notice changes, on 50 listed
  sessions with none changing, stays under 1% of one processor core on average,
  as the record's own requirement says, this feature's looks included.
- **R22. bunki stays a reader.** bunki writes, shortens or removes nothing in
  koto's or niwa's folders for this, follows no link out of them, adds no module
  outside the standard library, and shows no text it found in an announcement.
- **R23. Delivered in steps.** Each step passes every check the repository has
  then. With a koto that doesn't announce, a step before the last leaves bunki
  working as it did.
- **R24. Earlier bounds are amended.** The documents that set a cycle or a 10
  second bound for questions and steps say what replaced it.

## Acceptance Criteria

"Fake koto" is the repository's scripted one, whose log counts every start.
"Announce" in a criterion with the fake koto means the fake writes what the design
says a koto announces.

- [ ] AC1 (R1, R3, R4). With a real koto that announces, in a throwaway home: a
  question raised for the person, one passed up to them, a mode set with koto on
  a stopped session with nothing armed, and a workflow started and moved on in an
  open conversation's folder each show in the window within 2 seconds of the
  command returning. The question answered, settled or withdrawn from a terminal
  leaves the list and the count within 2 seconds.
- [ ] AC2 (R2). With the same koto, a wait declared and one cleared on a stopped
  session each show within 2 seconds, and so does the end of a wait on another
  session when that session finishes, and of a wait on a question when it's
  answered.
- [ ] AC3 (R5). With 20 trees and a fake koto that takes 0.5 seconds a read, an
  announced question naming a session of any one tree shows within 2 seconds.
  With one that takes 4 seconds, it shows within 5.
- [ ] AC4 (R6). A mode lease that ends and a wait on a clock time that falls due
  each change the window within 2 seconds of the moment, with no announcement.
- [ ] AC5 (R7). With 20 sessions listed, 10 of them stopped and 5 waiting, two
  conversations open and nothing changing for 10 minutes, the fakes' logs show
  no koto read of questions, waits, modes or steps, and no niwa run but the
  listing and lineage, each at most once a minute for a workspace.
- [ ] AC6 (R8). With the clock moved on 30 minutes, each kind shown is read once
  more, and at most two question reads run at once.
- [ ] AC7 (R9). With 100 announcements in 10 seconds for sessions no window
  shows, the fake koto's log shows no tree's questions and no folder's steps read
  more than 3 times. An announcement that comes while a read of the same thing
  runs is followed by one more read, and what that read answers is shown.
- [ ] AC8 (R10). The existing tests of order, hold, merging, count, words and
  notifications pass with only their timing changed. With nothing changing for
  10 minutes, the stop mark of a shown question's raiser is still told, the
  question's age has gone up, and no heading says "may be old".
- [ ] AC9 (R11, R12). With bunki running, replacing the fake koto with one that
  doesn't announce makes the line and its "Update koto to fix this." show within
  5 seconds, while the questions last read stay. Making the place unreadable,
  putting a link or a folder there, or making it read-only does the same without
  that addition.
- [ ] AC10 (R11, R12). A question, a wait or a step that changes with no
  announcement, found by a read bunki makes for another reason, makes the line
  show with "A session is using an older koto."
- [ ] AC11 (R13). While the line shows, a change made with no announcement shows
  within 70 seconds, no kind is read more than once in 55 seconds for one session,
  tree or folder, and Refresh reads at once.
- [ ] AC12 (R14). After AC9, putting the announcing koto or the place back takes
  the line away within 5 seconds plus the time the reads take, and a question
  raised in between shows, with no restart. After AC10, the line goes 30 minutes
  after the last change found with no announcement.
- [ ] AC13 (R15). Each of these makes one read of everything shown and no line:
  bunki-core starting, the clock jumping by more than 5 seconds, and the signs
  being emptied, removed and made again, replaced by another file, or holding a
  line that can't be read.
- [ ] AC14 (R16). With a fake koto that fails one kind of read, the page says
  what it says today for that kind, whether bunki hears or not, and a step whose
  read fails isn't kept on the page.
- [ ] AC15 (R17). In koto's own tests, each of these leaves an announcement that
  can be read once the command has returned, and after which the matching read
  gives the new answer: a question raised, answered, settled, withdrawn, passed
  up and repaired; a wait set, cleared, replaced and ended by the session going
  on; a mode set, leased, released and written by a read; a session created,
  moved to another state, finished, renamed, replaced, removed and pruned; an
  anchor closed. A command refused after it had written announces too. With the
  place unwritable, the command's result and exit code are the same.
- [ ] AC16 (R18). The koto command that says where changes are announced leaves
  the store as it was, and a search of what's announced in AC15 finds no text of
  a question or an answer.
- [ ] AC17 (R19). niwa's published guide states the promise about the state file,
  with a test that `niwa mode set` moves it. After `niwa mode set` returns in a
  workspace whose mode question koto answers, koto's own read gives the new mode.
- [ ] AC18 (R20). A search for "bunki" in koto's and niwa's repositories after
  these changes finds nothing the changes added, and each ask is accepted in
  writing before bunki's step that needs it is merged.
- [ ] AC19 (R21). The repository's idle benchmark covers this feature's looks and
  fails above 1% of a core.
- [ ] AC20 (R22). The repository's guard checks and its trace of what bunki-core
  opens pass, with no write under koto's or niwa's folders, and an announcement
  holding odd names or control characters puts none of them on the page.
- [ ] AC21 (R23, R24). Before the last step, the window with a koto that doesn't
  announce passes the tests it passed before. The questions and step-line
  requirements each say which of their bounds this feature replaced.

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
