---
schema: prd/v1
status: Done
problem: |
  bunki draws a session whose Claude Code job is gone exactly like one that's
  only stopped and can be resumed, and offers both a message box, so a person
  learns a session is gone only when a send fails. And a person can't remove a
  finished session from bunki at all; that takes niwa in a terminal, and until
  they do the gone and finished sessions crowd the ones still in use.
goals: |
  A person reading bunki's list can tell at a glance which sessions are gone
  for good, with a mark and word of their own and no message box, while a
  resumable session looks as it does today. A person done with a session
  removes it from bunki after confirming, through niwa, and sees it leave the
  list, or reads niwa's own reason when niwa won't, with the session left as
  it was. bunki may ask niwa for that one change and for no other.
absorbed:
  - docs/briefs/BRIEF-bunki-gone-and-destroy.md
---

# PRD: bunki gone and destroyed sessions

## Status

Done

Absorbed [BRIEF-bunki-gone-and-destroy](docs/briefs/BRIEF-bunki-gone-and-destroy.md); carried in Absorbed Brief.

## Absorbed Brief

The feature exists so a person can tell from bunki's list which sessions are
over and can tidy them away without leaving bunki. The brief framed two gaps
in one list: bunki draws a session whose Claude Code job is gone exactly like
a stopped, resumable one and offers both a message box, so the person learns
it's gone only when niwa refuses a send; and removing a finished session
takes niwa in a terminal, so gone and finished sessions crowd the ones still
in use. The Problem Statement below states both, with the measure from one
busy workspace.

The outcome it set: gone sessions carry a mark and word of their own in the
rail, the band, the home view and the header, with no message box and a
sentence saying why, while resumable and unknown sessions look as they do
today; and a person destroys a session after confirming, sees it leave the
list, or reads niwa's own reason with the session left as it was, never
losing work by accident. Goals carries this outcome.

It drew four journeys (spotting gone sessions, opening one, destroying a
finished session, and a destroy niwa refuses), which the first four User
Stories carry. Its boundary admitted bunki asking niwa for this one removal
and nothing else, and left out several sessions or a whole workspace at once,
forcing past a refusal, niwa's other cleanup actions, resuming, any change to
niwa, Claude Code or koto or reliance on an unreleased version of them, and
any change bunki makes itself; Requirements and Out of Scope carry it. It
left to the design what a removal takes, what happens to children and other
windows, which niwa command and how the guards admit it, and how the person
confirms; this document settles the product side of those and leaves the
command and the guards' mechanics to the design.

## Problem Statement

bunki lists every session niwa knows about in a workspace and draws each with
a mark: Working, Waiting on you, Your turn, Not running or Unknown. A session
that isn't running gets Not running whether it can still be resumed or not.
niwa already tells the two apart. Its session listing reports, for each
session, whether its Claude Code job still exists (`exists`: `yes`, `no` or
`unknown`), and says `no` only when the job has been removed, by `claude rm`
or by a reap. Those rows stay listed on purpose, sometimes for a long while: a
reap keeps the record while the instance holds unpushed work, or while the
workspace's on-reap command hasn't yet run. On one busy workspace, 17 listed
sessions were gone this way.

bunki reads that answer only to know that niwa answered, so a gone session
reads Not running and offers a message box, the same as a stopped one. A
person can't tell which sessions they can still pick up and which are over,
and finds out by typing a message and having niwa refuse it.

The second half of the gap is getting rid of a session. Once a session is
finished, or was started by mistake, the only way to remove it and its
instance is to leave bunki, open a terminal in the workspace and run niwa
there. Until they do, the session keeps its row in bunki's list, and the gone
and finished sessions crowd out the ones the person is still working with.

## Goals

- A person reads, in the rail and a session's own header, which sessions are
  gone for good, from a mark and a word of their own, and a gone session's
  page says why it takes no messages without a send having to fail first.
- A session that's stopped but can be resumed, and one whose state niwa
  couldn't tell, look exactly as they do today.
- Gone sessions don't crowd the live ones, and never ask for the person's
  attention in the band or the home view.
- A person removes a session from bunki after confirming, sees it leave the
  list once niwa has removed it, and reads niwa's own reason when niwa
  refuses, with nothing changed.
- bunki gains the ability to ask niwa for this one removal and nothing else,
  and its guards prove it.

## User Stories

- As a developer coming back to a workspace after a day of dispatching
  sessions, some since removed from Claude Code, I want the gone sessions to
  carry their own mark and word in the rail, after the live ones, so that I
  can tell which sessions I can still resume without opening or messaging any.
- As a developer opening a gone session to read what it did, I want its
  conversation shown as before, the gone mark in its header and, where the
  message box would be, a sentence saying it was removed and can't be resumed
  or messaged, so that I don't type a message niwa will refuse. Opening a
  stopped, resumable session next, I want its message box there as usual.
- As a developer whose session's work is merged and done, I want to remove it
  from its page, be asked to confirm with a plain statement of what goes with
  it, and see it leave the list once niwa has removed it, so that I never
  leave bunki to tidy up after my sessions.
- As a developer asking to remove a session that still has a commit nobody
  pushed, I want niwa's refusal shown on the page in niwa's own words, with the
  session keeping its row, mark and conversation, so that I can push the work
  and try again and never lose work by accident.
- As a developer with the same workspace open in two windows, I want a
  session removed in one window to show as no longer listed in the other, and
  a message typed in a window opened before a session went gone to be turned
  away by bunki, so that neither window messages a session that no longer
  exists.
- As a developer whose removal was cut off because bunki quit or niwa never
  answered, I want the page to say it can't tell whether the session was
  removed and to show me what niwa lists next, so that I neither assume it's
  gone nor remove it twice by mistake.

## Requirements

### Terms

- **Live process record**: a record of the session's Claude Code process that
  bunki's marks already read and that, by today's rules, gives the session
  the mark Working, Waiting on you or Your turn.
- **Gone session**: a listed session whose row in niwa's session listing has
  `exists` equal to `no` and that has no live process record. A session with a
  live process record keeps the mark that record gives it, whatever `exists`
  says.
- **Connection lost**: the page's existing state in which it shows that it
  lost its connection to bunki-core.
- **Remove**: bunki asking niwa to take away one session: its instance folder,
  its Claude Code entry and niwa's record of it, in niwa's own way and under
  niwa's own checks.
- **niwa's refusal**: niwa's `niwa.refusal/v1` document, whose `reason` word
  and one-line `detail` bunki shows.
- **bunki's reason words**: two new words bunki-core answers with when it
  turns a request away itself, without running niwa: `session-gone` (R6) and
  `removal-running` (R17).

### Functional: gone sessions

- **R1. Gone is decided from the listing.** bunki-core gives a gone session
  the mark value `gone` on every read, from niwa's current listing. A session
  with `exists` `yes` and no live process record keeps `not_running`; one with
  `exists` `unknown`, any other value, or none (the records fallback) keeps
  today's mark.
- **R2. Mark and word.** The page draws `gone` with a mark and the word
  "Session gone", drawn differently from every other mark, and coloured with
  the same colour tokens Not running uses (`--off`, and `--rail-off` in the
  rail). It appears wherever a session's mark is drawn: the rail rows and the
  conversation header. While the connection is lost, every mark reads Unknown
  as today, gone included.
- **R3. Never asks for attention.** A gone session never appears in the band
  or the home view's list of sessions waiting on the person, and no count the
  band, home view or rail shows of working or waiting sessions includes it.
- **R4. Listed after live ones.** In the rail, at each level of the session
  tree and in the flat list, every gone session comes after every session
  that isn't gone; within each group the order is today's. A gone session
  whose started sessions are still listed stays visible with them under it.
- **R5. No message box.** A gone session's page shows no message box, no send
  controls and no held message; in their place it shows the sentence "This
  session was removed from Claude Code, so it can't be resumed or messaged."
  The conversation itself shows as before. (Since bunki#234, words the person
  had typed for the session stay above that sentence, read-only.)
- **R6. Refused server-side too.** bunki-core refuses a message or a held
  message sent to a gone session with reason `session-gone` and the sentence
  in R5, without running niwa, so a page opened before the session went gone,
  or another window, can't send one. Other routes keep today's behaviour.
- **R7. A waiting held message is handed back.** A held message that is
  waiting for a session that becomes gone is handed back to the person
  (returned) with the R5 sentence by the held-message loop's next pass after
  the session reads gone (that loop retries every 10 seconds today), without
  niwa being asked to deliver it.

### Functional: removing a session

- **R8. Where it's offered.** A session's page offers to remove the session,
  for every listed session whatever its mark, gone included, except while the
  connection is lost.
- **R9. Confirm first.** Choosing to remove shows an in-page confirmation
  before anything runs. It names the session by the name the rail shows for
  it and says that its instance folder and Claude Code entry go with it, that
  sessions it started stay, and that niwa refuses rather than lose unpushed
  work. Cancelling closes it and nothing runs.
- **R10. Under way.** Once confirmed, the page shows the removal under way
  until bunki-core answers, and offers no second removal of that session
  meanwhile. Another window, or this one reloaded, may still offer it while
  the removal runs; bunki-core turns that request away as R17 says.
- **R11. Success.** When niwa reports the session removed, the window that
  asked moves off the session to the workspace's home view. Its next list
  read is a fresh read of niwa's listing, started after the removal answered,
  and shows the session only if niwa still lists it (as when niwa kept its
  record, see Known Limitations), with the mark that listing gives.
- **R12. Refusal.** When niwa refuses, the page shows the sentence bunki keeps
  for niwa's reason word, followed by niwa's `detail` verbatim. bunki keeps a
  sentence, saying "session", for every reason word the chosen niwa command
  documents, and a general sentence for a word it doesn't know; the design
  fixes their text. The session keeps its row, mark, conversation and message
  box as they were, and the removal is offered again.
- **R13. Can't tell.** When niwa's answer can't be read, the run outlasts the
  removal's time limit (a fixed number the design sets), or bunki-core stops
  while the removal runs, the page says it can't tell whether the session was
  removed and to check the session list, and offers the removal again if the
  session is still listed. The next list read shows whatever niwa then lists.
- **R14. Other windows.** Another window showing the removed session shows it
  as no longer listed on its next poll, as it does today for a session that
  leaves the listing, and offers no message box for it.
- **R15. Started sessions stay.** Removing a session never removes a session
  it started; those stay listed and keep their marks.
- **R16. A held message for a removed session.** A held message waiting for a
  removed session is kept and shown where bunki shows held messages for
  sessions no longer listed, as today.
- **R17. One at a time.** While a removal of a session runs, bunki-core
  refuses a second removal request for it with reason `removal-running` and a
  sentence saying a removal of this session is already under way, without
  running niwa again.
- **R18. Nothing forced.** bunki never asks niwa to override a refusal: no
  force, discard or keep-session option, and no removal of a whole workspace
  or of several sessions in one request. The removal request carries no body
  beyond an empty one or `{}`; bunki-core refuses any other body with 400
  before niwa runs.
- **R19. What bunki asks for.** The removal names the session from bunki-core's
  current listing of that session, never from the request: the request carries
  only the session's id, and an id not in the listing is refused before niwa
  runs.

### Non-functional

- **R20. One new niwa command shape.** bunki-core's list of niwa command
  shapes grows by exactly one, the removal of one named session in one
  workspace with JSON output, with fixed words and validated values only.
  The seven existing shapes don't change.
- **R21. Guards hold it exactly.** The guards that hold niwa's argument lists
  admit the new shape with exactly the allowed words and values and nothing
  more, each with planted violations that fail it:
  - readonlycheck (the dependency-graph check) fails the shape with a force,
    discard or keep-session flag, with no value or two values, without JSON
    output, with a value that isn't a validated value (a plain string or an
    appended list), and run from a folder other than the allowed one;
  - the strace allow-list fails the shape with a force, discard or
    keep-session flag, with no value or two values, without JSON output, and
    with a value that starts with `-`;
  - the scripted session's call check, which the sentinel and the end-to-end
    check run against the fake niwa's call log, fails a removal with other
    arguments or from another folder.
  The existing planted `workspace destroy` still fails both readonlycheck and
  the strace allow-list. The lint rules, which keep every process start in
  the runner packages, don't change and their fixture still passes.
- **R22. Read-only otherwise.** bunki-core still writes files only under its
  data directory. The removal's changes are niwa's, made by niwa. The
  sentinel's scripted session removes a session through the fake niwa and
  finds no file changed outside the data directory, and the data directory
  holding exactly the entries the sentinel allows today (`held`, `hook-path`,
  `lock`, `makes`, `plugin`).
- **R23. Released niwa only.** The removal works with bunki's current niwa
  minimum, 0.49.0, and the desktop app's minimum doesn't change.
- **R24. The route is an acting route.** The removal is a non-GET route under
  `/api/`, so it needs the credential, the page's exact Origin and same-origin
  fetch metadata, like every acting route.
- **R25. Shutdown.** A removal in flight when bunki-core stops ends within
  bunki-core's shutdown limit (`ShutdownLimit`, 3 seconds today), and the page
  reads it as R13 says.
- **R26. Words.** Every new word on the page says "session", never "task";
  the core word check and the page's words test pass.
- **R27. Documents and docs.** The task list document's mark enum gains
  `gone`, regenerated from Go types and checked in CI. CLAUDE.md names the
  gone mark among the marks, lists the new niwa shape beside the seven (eight
  in all), and names the new planted violations among the guards'; each pull
  request's body passes the pr-body check.

## Acceptance Criteria

- [ ] With the fixture listing three stopped sessions, `exists` `yes`, `no`
      and `unknown`, and no live process records, the marks test reads
      `not_running`, `gone` and `unknown`; a stopped session with `exists`
      `maybe` or an empty `exists` reads what it reads today, and a
      records-fallback session reads `unknown`. (R1)
- [ ] Sessions with `exists` `no` and a live process record that is idle,
      working, or waiting on a permission read `your_turn`, `working` and
      `waiting` respectively. (R1)
- [ ] The page draws `gone` with the word "Session gone", a drawing that
      differs from every other mark's drawing, and the class colour rule
      using `--off` (and `--rail-off` in the rail) that Not running uses; with
      the connection lost it draws Unknown. (R2)
- [ ] With a gone session among the listed sessions, including a gone parent
      with a live child, the band and the home view's waiting list don't
      show it, and every working or waiting count they and the rail show is
      the same as without it. (R3)
- [ ] In a rail with sessions newest first `a` (gone), `b`, `c` (gone), `d`,
      the flat list reads `b`, `d`, `a`, `c`; in the tree, gone siblings come
      after their live siblings at every level, and a gone parent with a live
      child is shown with the child under it. (R4)
- [ ] Opening a gone session shows its conversation, the gone mark in the
      header and exactly the R5 sentence, and no textarea, send button or held
      message; opening a `not_running` session shows its message box. (R5;
      since bunki#234, words already typed for the gone session stay, in a
      read-only textarea)
- [ ] A message and a held message sent to a gone session's routes are
      refused with reason `session-gone` and the R5 sentence, and the fake
      niwa's call log shows no retask. (R6)
- [ ] A held message waiting for a session whose listing turns `exists` `no`
      reads `returned` with the R5 sentence after the held-message loop's
      next pass, with no retask in the call log. (R7)
- [ ] Every session page, gone, working and not running, offers the removal;
      with the connection lost it doesn't. A gone session's removal runs
      through the same confirmation and answer as any other. (R8)
- [ ] Choosing to remove shows the confirmation with the session's rail name
      and the R9 statements; cancelling closes it and the call log shows no
      removal. (R9)
- [ ] After confirming, the page shows the removal under way until the
      answer, with no second offer. (R10)
- [ ] With the fake niwa reporting the removal and its listing then lacking
      the session, the window moves to the home view and its next list read,
      started after the answer, lacks the session. With the listing still
      holding the session with `exists` `no`, the window still moves home and
      the rail shows the session as gone. (R11)
- [ ] With the fake niwa refusing with reason `unpushed-work` and a detail,
      the page shows bunki's sentence for that word, which says "session" and
      differs from the general sentence, followed by the detail verbatim;
      with an unknown reason word it shows the general sentence and the
      detail. In both, the session's row, mark and message box are unchanged
      and the offer is there again. (R12)
- [ ] With the fake niwa printing text that isn't JSON, exiting without a
      document, or sleeping past the removal's time limit, the page says it
      can't tell whether the session was removed and, the session being
      still listed, offers the removal again. A removal cut off by bunki-core
      stopping ends within `ShutdownLimit` and reads the same. (R13, R25)
- [ ] With the removed session open in a second window, that window shows the
      session as no longer listed after its next poll and no message box.
      (R14)
- [ ] Removing a parent session leaves its started sessions listed with their
      marks. (R15)
- [ ] A held message waiting for a session that is then removed shows among
      held messages for sessions no longer listed. (R16)
- [ ] A second removal request for a session whose removal is running is
      refused with reason `removal-running`, and the call log shows one
      removal. (R17)
- [ ] Every removal in the call log has exactly the allowed words and one
      value naming the listed session, run from the allowed folder, and no
      force, discard or keep-session flag. (R18, R19, R20)
- [ ] A removal request with a body holding a force field or a list of ids is
      refused with 400 and no removal in the call log. (R18)
- [ ] A removal request for an id that isn't listed is refused, with no
      removal in the call log. (R19)
- [ ] `go run ./core/tools/readonlycheck -self-test` passes, with planted
      violations for the new shape with a force, discard and keep-session
      flag, with no value and with two values, without JSON output, with a
      plain-string value, with an appended argument list, and from another
      folder, each failing; the existing `workspace destroy` plant still
      fails; and the real code passes. (R21)
- [ ] `TestStraceAllowList` accepts the new shape with an instance-style value
      holding `+`, refuses it with a force, discard or keep-session flag, with
      a value starting with `-`, with no value, with two values and without
      JSON output, still refuses `workspace destroy --json`, and counts nine
      shapes in a clean trace (seven niwa, the new one, koto's). (R20, R21)
- [ ] The scripted session's call check fails on a planted call log holding a
      removal with an extra flag, and on one holding a removal run from
      another folder, and passes on the real script's log. (R21)
- [ ] The end-to-end check under strace runs every allowed shape, the removal
      included, and the lint fixture still reports its planted process start
      outside the runners. (R21)
- [ ] The sentinel's scripted session removes a session through the fake
      niwa, once with a removal answer and once with a refusal, and reports
      no file changed outside the data directory and the data directory
      holding exactly `held`, `hook-path`, `lock`, `makes` and `plugin`.
      (R22)
- [ ] The removal's niwa command and every option it uses appear in the help
      that the niwa 0.49.0 release binary prints for that command, checked by
      hand when the design is written and recorded there, and
      `desktop/src/main/toolkit.ts` still names 0.49.0 as niwa's minimum.
      (R23)
- [ ] The removal route refuses a request without the credential, with
      another Origin, or with cross-site fetch metadata, and niwa doesn't run.
      (R24)
- [ ] `go run ./core/tools/wordcheck` and `ui/test/words.test.tsx` pass with
      every new view rendered. (R26)
- [ ] `go run ./core/tools/schemagen -check` passes with `gone` in the task
      list's mark enum; CLAUDE.md holds the word "Session gone" among the
      marks, the new shape in its list of niwa shapes, and the new planted
      violations among the guards'; the pr-body check passes on each pull
      request. (R27)

## Out of Scope

- Removing several sessions at once, or a whole workspace. One session at a
  time only.
- Forcing a removal past niwa's refusal, including discarding unpushed work.
  A refusal is shown, never overridden from bunki.
- Removing a session's Claude Code job alone while keeping its instance, or
  any of niwa's other cleanup actions, such as reaping, stopping or retiring.
- Resuming a stopped session from bunki.
- Folding gone sessions behind a "Show" toggle; this release lists them after
  the live ones.
- Showing a removed session's transcript, launch record or lineage entry,
  which niwa and Claude Code keep after a removal.
- Any change to niwa, Claude Code or koto, or reliance on an unreleased
  version of them.
- Any change bunki makes itself to the sessions, their folders or their
  records. niwa does the removing; bunki only asks.

## Decisions and Trade-offs

### Decision: Gone is a mark, decided from the listing

The brief's open choice was where "gone" lives. It could have reused the
refused state bunki already draws after niwa turns a send away
(`can_message` false), which keeps the session out of the band for free. But
that state is learnt from a refusal and kept in memory only, so it is lost at
restart and appears only after a send fails, which is the problem itself.
A `gone` mark is derived from niwa's listing on every read, reaches the task
list document, the band rules and the held-message loop through the plumbing
marks already have, and lets the marks tests cover all three `exists` values.
The cost is a new value in the task list document's mark enum.

### Decision: A live process record wins over `exists` no

A session can have a process record bunki reads while niwa's listing says its
job is gone, briefly, if the job was removed while the session ran. The
record is the more direct evidence of what the session is doing, and today's
rule already lets it win. Gone applies only when there's no live record.

### Decision: Listed after, not folded

The issue allowed listing gone sessions after the live ones, collapsing them,
or hiding them behind a toggle. Folding hides rows and needs a remembered
toggle and a rule for a gone parent of live children; listing them last keeps
every session visible and changes one ordering rule. The design page's folded
sketch stays available for later.

### Decision: No box at all, and the server refuses too

Today a session that can't take messages still shows a read-only box and any
held message. For a gone session the brief asks for no box. Hiding it on the
page alone would leave a stale page or another window able to send, so
bunki-core refuses too, and a waiting held message is handed back rather than
retried against a job that no longer exists.

### Decision: Offer removal on every session, let niwa refuse

bunki could hide the removal for running sessions, but it would be guessing
at niwa's checks (unpushed work, a held lock, the workspace's own removal
gate) from marks that lag by a poll. Offering it everywhere and showing
niwa's refusal keeps niwa the one authority, and the confirmation says niwa
refuses rather than lose work.

### Decision: The command must ship in niwa 0.49.0

The research found that `niwa destroy` with JSON output is in niwa's source
but in no released niwa up to 0.56.0, while niwa's single-session cleanup
command, with typed refusal reasons, ships at 0.49.0. The brief rules out
relying on an unreleased niwa, so R23 holds the removal to a command bunki's
current minimum has. Which command and argument shape is the design's call.

### Decision: Started sessions stay

A dispatched session lives in its own instance, so removing its parent
touches nothing of the child's. The child stays listed and loses only its
place under the parent in the tree, as any session whose parent is no longer
listed does today.

## Known Limitations

- When the workspace's on-reap command fails, niwa keeps its record of a
  removed session, so the session can stay listed, now gone, until a later
  reap settles it.
- Claude Code keeps the removed session's transcript; niwa keeps the launch
  record and the lineage entry. bunki doesn't show those for a removed
  session.
- Another window learns of a removal only on its next poll, up to 5 seconds
  later.
- niwa's removal can take tens of seconds (repository checks, `claude rm`),
  so the under-way state can last that long.
