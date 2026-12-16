---
schema: prd/v1
status: Draft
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
upstream: docs/briefs/BRIEF-bunki-gone-and-destroy.md
---

# PRD: bunki gone and destroyed sessions

## Status

Draft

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
  session removed in one window to show as no longer listed in the other, so
  that neither window offers to message a session that no longer exists.

## Requirements

### Terms

- **Gone session**: a listed session whose row in niwa's session listing has
  `exists` equal to `no` and that has no live process record bunki reads
  today. A session with a live process record keeps the mark that record
  gives it, whatever `exists` says.
- **Remove**: bunki asking niwa to take away one session: its instance folder,
  its Claude Code entry and niwa's record of it, in niwa's own way and under
  niwa's own checks.
- **niwa's refusal**: niwa's `niwa.refusal/v1` document, whose `reason` word
  and one-line `detail` bunki shows.

### Functional: gone sessions

- **R1. Gone is decided from the listing.** bunki-core gives a gone session
  the mark value `gone` on every read, from niwa's current listing. A session
  with `exists` `yes` and no live process record keeps `not_running`; one with
  `exists` `unknown`, any other value, or none (the records fallback) keeps
  today's mark.
- **R2. Mark and word.** The page draws `gone` with a mark and the word
  "Session gone", distinct from Not running in shape, and in the same off
  colour family as Not running and Unknown. It appears wherever a session's
  mark is drawn: the rail rows and the conversation header. While the page
  shows it lost its connection, every mark reads Unknown as today, gone
  included.
- **R3. Never asks for attention.** A gone session never appears in the band
  or the home view's list of sessions waiting on the person, and is never
  counted as working or waiting.
- **R4. Listed after live ones.** In the rail, at each level of the session
  tree and in the flat list, every gone session comes after every session
  that isn't gone; within each group the order is today's. A gone session
  whose started sessions are still listed stays visible with them under it.
- **R5. No message box.** A gone session's page shows no message box, no send
  controls and no held message; in their place it shows the sentence "This
  session was removed from Claude Code, so it can't be resumed or messaged."
  The conversation itself shows as before.
- **R6. Refused server-side too.** bunki-core refuses a message or a held
  message sent to a gone session with its own reason word and the sentence in
  R5, without running niwa, so a page opened before the session went gone, or
  another window, can't send one.
- **R7. A waiting held message is handed back.** A held message that is
  waiting for a session that becomes gone is handed back to the person
  (returned) with the R5 sentence on the next delivery pass, without niwa
  being asked to deliver it.

### Functional: removing a session

- **R8. Where it's offered.** A session's page offers to remove the session,
  for every listed session whatever its mark, while the page has its
  connection to bunki-core. The offer is absent while the connection is lost.
- **R9. Confirm first.** Choosing to remove shows an in-page confirmation
  before anything runs. It names the session and says that its instance
  folder and Claude Code entry go with it, that sessions it started stay, and
  that niwa refuses rather than lose unpushed work. Cancelling closes it and
  nothing runs.
- **R10. Under way.** Once confirmed, the page shows the removal under way
  until bunki-core answers, and offers no second removal of that session
  meanwhile.
- **R11. Success.** When niwa reports the session removed, the window that
  asked moves off the session to the workspace's home view, and the session is
  absent from that window's next list read; that read is a fresh read of
  niwa's listing, not one that started before the removal answered.
- **R12. Refusal.** When niwa refuses, the page shows the sentence bunki keeps
  for niwa's reason word, or a general sentence for a word it doesn't know,
  followed by niwa's `detail` verbatim. The session keeps its row, mark,
  conversation and message box as they were, and the person can try again.
- **R13. Can't tell.** When niwa's answer can't be read, the run times out, or
  bunki-core stops while the removal runs, the page says the outcome isn't
  known and to check the session list, and the next list read shows whatever
  niwa then lists.
- **R14. Other windows.** Another window showing the removed session shows it
  as no longer listed on its next poll, as it does today for a session that
  leaves the listing, and offers no message box for it.
- **R15. Started sessions stay.** Removing a session never removes a session
  it started; those stay listed and keep their marks.
- **R16. A held message for a removed session.** A held message waiting for a
  removed session is kept and shown where bunki shows held messages for
  sessions no longer listed, as today.
- **R17. One at a time.** While a removal of a session runs, bunki-core
  refuses a second removal request for it with its own reason word and
  sentence, without running niwa again.
- **R18. Nothing forced.** bunki never asks niwa to override a refusal: no
  force, discard or keep-session option, and no removal of a whole workspace
  or of several sessions in one request.
- **R19. What bunki asks for.** The removal names the session from bunki-core's
  current listing of that session, never from the request: the request carries
  only the session's id, and an id not in the listing is refused before niwa
  runs.

### Non-functional

- **R20. One new niwa command shape.** bunki-core's list of niwa command
  shapes grows by exactly one, the removal of one named session in one
  workspace with JSON output, with fixed words and validated values only.
  The seven existing shapes don't change.
- **R21. Guards hold it exactly.** Each guard that holds niwa's commands today
  (the dependency-graph check readonlycheck, the lint rules, the strace
  allow-list in the end-to-end check, and the sentinel) admits the new shape
  with exactly the allowed words, values and working folder and nothing more,
  and each has planted violations that fail it: the shape with a force,
  discard or keep-session flag, with a missing or extra value, with a value
  that starts with `-`, without JSON output, and with a working folder other
  than the allowed one. The existing planted `workspace destroy` still fails.
- **R22. Read-only otherwise.** bunki-core still writes files only under its
  data directory. The removal's changes are niwa's, made by niwa. The
  sentinel's scripted session removes a session through the fake niwa and
  finds no file changed outside the data directory.
- **R23. Released niwa only.** The removal works with bunki's current niwa
  minimum, 0.49.0, and the desktop app's minimum doesn't change.
- **R24. The route is an acting route.** The removal is a non-GET route under
  `/api/`, so it needs the credential, the page's exact Origin and same-origin
  fetch metadata, like every acting route.
- **R25. Shutdown.** A removal in flight when bunki-core stops ends within
  bunki-core's shutdown limit, and the page reads it as R13 says.
- **R26. Words.** Every new word on the page says "session", never "task";
  the core word check and the page's words test pass.
- **R27. Documents and docs.** The task list document's mark enum gains
  `gone`, regenerated from Go types and checked in CI. CLAUDE.md's account of
  the marks, the niwa command shapes and the guards stays accurate, and each
  pull request's body passes the pr-body check.

## Acceptance Criteria

- [ ] With the fixture listing three stopped sessions, `exists` `yes`, `no`
      and `unknown`, and no live process records, the marks test reads
      `not_running`, `gone` and `unknown`, and a records-fallback session
      reads `unknown`. (R1)
- [ ] A session with `exists` `no` and a live idle process record reads
      `your_turn`. (R1)
- [ ] The page draws `gone` with the word "Session gone" and a drawing that
      differs from every other mark's, in the off colour; with the
      connection lost it draws Unknown. (R2)
- [ ] With a gone session among the listed sessions, the band and the home
      view's waiting list don't show it, and the working and waiting counts
      don't include it. (R3)
- [ ] In a rail with sessions newest first `a` (gone), `b`, `c` (gone), `d`,
      the flat list reads `b`, `d`, `a`, `c`; in the tree, gone siblings come
      after their live siblings at every level, and a gone parent with a live
      child is shown with the child under it. (R4)
- [ ] Opening a gone session shows its conversation, the gone mark in the
      header and exactly the R5 sentence, and no textarea, send button or held
      message; opening a `not_running` session shows its message box. (R5)
- [ ] A message and a held message sent to a gone session's routes are
      refused with bunki's reason word and the R5 sentence, and the fake
      niwa's call log shows no retask. (R6)
- [ ] A held message waiting for a session whose listing turns `exists` `no`
      reads `returned` with the R5 sentence after the next delivery pass, with
      no retask in the call log. (R7)
- [ ] Every session page, gone, working and not running, offers the removal;
      with the connection lost it doesn't. (R8)
- [ ] Choosing to remove shows the confirmation with the session's name and
      the R9 statements; cancelling closes it and the call log shows no
      removal. (R9)
- [ ] After confirming, the page shows the removal under way until the
      answer, with no second offer. (R10)
- [ ] With the fake niwa reporting the removal, the window moves to the home
      view and its next list read, made after the answer, lacks the session.
      (R11)
- [ ] With the fake niwa refusing with reason `unpushed-work` and a detail,
      the page shows bunki's sentence for that word followed by the detail
      verbatim; with an unknown reason word it shows the general sentence and
      the detail. In both, the session's row, mark and message box are
      unchanged and the offer is there again. (R12)
- [ ] With the fake niwa printing text that isn't JSON, exiting without a
      document, or never answering, the page says the outcome isn't known;
      the same holds for a removal cut off by bunki-core stopping, which ends
      within the shutdown limit. (R13, R25)
- [ ] With the removed session open in a second window, that window shows the
      session as no longer listed after its next poll and no message box.
      (R14)
- [ ] Removing a parent session leaves its started sessions listed with their
      marks. (R15)
- [ ] A held message waiting for a session that is then removed shows among
      held messages for sessions no longer listed. (R16)
- [ ] A second removal request for a session whose removal is running is
      refused with bunki's reason word, and the call log shows one removal.
      (R17)
- [ ] Every removal in the call log has exactly the allowed words and one
      value naming the listed session, run from the allowed folder, and no
      force, discard or keep-session flag. (R18, R19, R20)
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
      a value starting with `-`, with no value and with two values, still
      refuses `workspace destroy --json`, and counts nine shapes in a clean
      trace (seven niwa, the new one, koto's). (R20, R21)
- [ ] The end-to-end check under strace runs every allowed shape, the removal
      included. (R21)
- [ ] The sentinel's scripted session removes a session through the fake niwa
      and reports no file changed outside the data directory and the data
      directory holding only its usual entries. (R22)
- [ ] The removal's niwa command and every option it uses appear in niwa
      0.49.0's own help for that command, and the desktop app's niwa minimum
      stays 0.49.0. (R23)
- [ ] The removal route refuses a request without the credential, with
      another Origin, or with cross-site fetch metadata, and niwa doesn't run.
      (R24)
- [ ] `go run ./core/tools/wordcheck` and `ui/test/words.test.tsx` pass with
      every new view rendered. (R26)
- [ ] `go run ./core/tools/schemagen -check` passes with `gone` in the task
      list's mark enum; CLAUDE.md names the gone mark, eight niwa shapes and
      the new planted violations; the pr-body check passes on each pull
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
