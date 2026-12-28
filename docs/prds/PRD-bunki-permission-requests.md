---
schema: prd/v1
status: Done
problem: |
  A person working from bunki's page can't see which tasks are stopped
  waiting on them. A task held on a permission request reads Working, a
  toolkit question shows nothing, and a request raised while bunki was
  closed stays standing unseen in the session. The only place to answer
  any of them is a terminal attached to the session, and a wait left
  unseen for about an hour can get the session stopped.
goals: |
  Every task waiting on the person is marked as waiting in the list. A
  permission request from a task bunki started is answered in the page,
  allow once or deny, and the session carries on. A wait the page can't
  answer carries a notice saying where to answer it, which clears once it
  is answered. Nothing reaches the person outside the window.
absorbed:
  - docs/briefs/BRIEF-bunki-permission-requests.md
---

# PRD: bunki permission requests

## Status

Done

Absorbed [BRIEF-bunki-permission-requests](docs/briefs/BRIEF-bunki-permission-requests.md); carried in Absorbed Brief.

## Absorbed Brief

**Why this feature.** Tasks started from bunki's page are interactive
sessions, and the harness's permission prompts still stop them. Today the
page can't tell such a stop from work: a permission request reads Working,
a toolkit question shows nothing, and a request raised while bunki was
closed stands unseen until the person goes back to a terminal, the tool the
page was meant to replace. A wait left unseen for about an hour can get the
session stopped.

**The outcome a person should have.** Every task waiting on them is marked
as waiting in the list. A permission request is answered in the page,
allow once or deny, and the session carries on; a message sent while a
request waits either turns it down or waits for the turn's end, as the
person chooses. A wait the page can't answer is still marked, with a
notice saying where to answer it, which clears once it's answered. The
mark in the window is the only signal: no desktop notification.

**The boundary.** In: the waiting mark, the permission card, a message
sent while a card is open, the hand-off notices, the card's end of life,
and what bunki changes in how it starts tasks so requests reach it. Out:
Allow always and any rule change, answering toolkit questions in the page,
desktop notifications, cards for sessions bunki didn't start, the
outside-allow probe itself, workflow step display, and packaging beyond
keeping bunki's additions reachable after an update. The User Stories
below are the brief's four journeys.

## Problem Statement

bunki's page lets a person start a task from a sentence, follow its
conversation and reply when its turn ends. Every task it starts is an
interactive session niwa dispatched in the background, and the harness's
own permission prompts still apply to it: when the session wants to run a
command or edit a file its rules don't already allow, it stops and asks.

Today that stop is invisible where the person is looking. The list marks a
session held on a permission prompt as Working, the same as a busy one,
and the page has nothing to answer the prompt with. The person finds out
only when the task seems to take too long, and the only place to answer is
a terminal attached to the session, which is the second tool the page was
meant to replace.

Two more kinds of wait leave the person just as blind. A toolkit question,
a question a shirabe workflow puts to the person as a dialog in the
session, stops the task the same way, and the page shows nothing. A
permission request raised while bunki was closed has nobody in the page to
hand it to, so when the person reopens the app the task looks busy and the
request still stands in the session, unseen.

The cost is time and trust. The harness's background supervisor stops a
session it reads as idle after about an hour, so a wait left unseen that
long can end the task, and a person who can't tell a waiting task from a
working one goes back to watching terminals.

This PRD settles the permission card that the start-and-talk PRD
(`docs/prds/PRD-bunki-start-and-talk-to-task.md`) set aside as a later
feature in its R41 to R47, and replaces those requirements.

## Goals

A person who works from bunki's page sees, in the task list, every task
stopped and waiting on them, told apart from tasks that are working. When
a task asks permission, they open it, read what it wants to do, and allow
it once or deny it right there; the session then carries on, with the
action or without it. When they send the task a message while it asks,
they decide whether the message turns the request down or waits for the
turn to end.

When a task waits on something the page can't answer, a toolkit question
or a permission request raised while bunki was closed, the person still
sees it marked as waiting, and the page tells them where to answer it.
Once they answer it there, the mark and the notice go away. No desktop
notification is raised for any of this: the mark in the window is the
signal.

## User Stories

- **A permission request answered in the page.** As a person with two tasks
  started from the page, reading the first, I want the second task marked
  as waiting when it tries a command its rules don't allow, and a card in
  its conversation naming the tool and the command, so that I can deny it
  and see the session carry on without it, and later allow its next
  request once and see the command run.
- **A message sent while a request waits.** As a person looking at a
  permission card who decides to redirect the task instead, I want the page
  to tell me that sending now turns the request down, so that I can either
  send anyway (the card closes as declined and the session acts on my
  message) or hold the message for the turn's end (the card stays open and
  the session keeps waiting).
- **A request raised while the app was closed.** As a person who quit
  bunki while a task worked, I want the task marked as waiting when I
  reopen the app, with a notice saying the request waits in the session
  and how to reach it, so that I can answer it there and see the notice
  clear; and when the same task asks again with bunki running, I want that
  request to arrive as a card.
- **A toolkit question.** As a person running a task as one of shirabe's
  skills, I want the task marked as waiting when the workflow puts a
  question to me as a dialog, with a notice (not a card) saying a question
  waits and where to answer it, so that I can follow it, answer there, and
  see the notice clear once the session moves on.

## Requirements

A **wait** is a task's session stopped on something only a person can
answer: a permission request, a toolkit question, or another dialog the
harness raises. "Another dialog" is any wait the harness reports that is
neither a permission request nor a question, or whose kind bunki can't
read. A **card** is the page's answer control for one permission
request. A **hand-off notice** is the page's text for a wait it can't
answer, saying where to answer it. "Tasks bunki started" are those started
from bunki's new-task box; the requirements that offer a card apply only to
them.

### Functional

**The waiting mark**

- **R1.** A task whose session is stopped on a wait is marked Waiting, a
  fifth mark beside Working, Your turn, Not running and Unknown. It shows in
  the list and the conversation header as the text label "Waiting on you",
  with an icon no other mark shows, so it never depends on colour alone.
- **R2.** A task is marked Waiting only while bunki has a current reading
  that its session is stopped on a wait; a reading is current when it was
  taken at the latest refresh, as the start-and-talk PRD defines for
  Working. A task that isn't waiting reads as the start-and-talk PRD's marks
  define. When bunki can't read whether a stopped session is waiting, the
  task is marked Unknown, never Working and never Your turn.
- **R3.** While at least one task is marked Waiting, the task list's
  heading shows how many are, as "N waiting on you". The count is gone when
  none are.

**The permission card**

- **R4.** When a task bunki started raises a permission request while bunki
  runs, the task is marked Waiting and its conversation shows a card below
  the last item. The card names the tool and what it asks to do: for a
  command, the command text; for a file edit or write, the file path; for
  any other tool, the tool's name and its input. The command text, path or
  input shown (not the tool's name) is cut at 2,000 characters when longer,
  and followed by "(shortened)".
- **R5.** The card offers two answers, "Allow once" and "Deny". Allow once
  lets that one call run and changes none of the person's permission rules.
  Deny tells the session the person said no; the session carries on without
  the action in the same turn: a new conversation item follows the denial
  and the task isn't marked Not running.
- **R6.** An answer reaches only the request its card was shown for. When
  the request has been answered elsewhere, withdrawn, or replaced by a later
  one before the answer arrives, the answer is not applied to anything, and
  the page says that press sent no answer because the request couldn't be
  answered just then.
- **R7.** After an answer is applied, the card is replaced by one line in
  the conversation saying what was allowed or denied, and the task's mark
  follows the session again under R2.
- **R8.** A task asking several permission requests in a row shows one card
  at a time, for the request standing now; each new request arrives as a
  new card under R4.
- **R9.** When a card's request is answered in the session itself, or the
  session stops or moves on without an answer from the page, the card
  closes within the promptness limit (R25) and the conversation says the
  request was answered or ended elsewhere. The page never answers a request
  that is no longer standing.
- **R10.** A card stands for at most 45 minutes, under the hour after which
  the harness's supervisor was measured to stop an idle session; the design
  may shorten it, never lengthen it. When a request reaches it unanswered,
  the page stops holding it: the card closes, the request is left to the
  session, and a hand-off notice (R13) replaces it saying the request now
  waits in the session. The page never answers a request on the person's
  behalf.

**A message while a card is open**

- **R11.** While a card is open, the message box says that sending now
  turns the pending request down, and offers "Decline and send" and "Send
  when the turn ends", with "Send when the turn ends" the default.
  "Decline and send" delivers the message at once: the request is declined
  without running, the card closes saying so, and the session acts on the
  message. "Send when the turn ends" holds the message under the
  start-and-talk PRD's held-message rules, and the card stays open. When
  the request has already ended by the time "Decline and send" is chosen,
  the message is sent as an ordinary message and the card closes under R9.
  The same warning and the same two choices apply to a task marked Waiting
  with a hand-off notice, since sending at once would decline its wait too.
- **R12.** A held message is never delivered while its task is waiting on a
  person, whatever the kind of wait, because delivering it would decline
  the request. It is delivered under the held-message rules once the wait
  ends. This replaces the start-and-talk rule that a held message is tried
  whatever the task's mark.

**Hand-off notices**

- **R13.** A task marked Waiting that has no card shows a hand-off notice in
  its conversation. The notice says what kind of wait it is (a permission
  request, a question, or another dialog), that the page can't answer it,
  and where to answer it: the command that attaches a terminal to the
  session, with the session's identifier filled in, and a control that
  copies that command. After an answer that didn't reach the session, it
  says instead that the terminal shows whether a request is still open.
- **R14.** A toolkit question always gets a hand-off notice, never a card,
  including for tasks bunki started. (Since bunki#234 a question the page can
  answer shows a question card in its conversation, and no notice while it does.)
- **R15.** A permission request raised while bunki wasn't running gets a
  hand-off notice when bunki starts and finds it standing, not a card. A
  request raised after bunki is running again, by the same task, gets a card
  under R4.
- **R16.** A permission request from a task bunki didn't start gets a
  hand-off notice, not a card.
- **R17.** A hand-off notice clears, and the mark follows the session again,
  within the promptness limit (R25) of the wait ending, whoever answered it.
- **R18.** When bunki quits with a card open, the request is left standing
  in the session, unanswered. After the next start it shows as a hand-off
  notice under R15.

**Starting tasks so requests reach the page**

- **R19.** bunki starts each task so that a call the person's rules don't
  already allow raises a permission request, whatever default permission
  mode the person's machine or workspace sets (calls the person's own rules
  allow still run without a request), and so that the request
  reaches bunki while it runs. A task started this way keeps that through
  every message bunki sends it and through bunki's restarts and updates;
  starting a task never changes the person's settings.
- **R20.** If what bunki adds to a task so its requests reach the page is
  missing or broken, the task's requests stand in the session as if bunki
  weren't running (R15), never denied or allowed by default.

### Non-functional

- **R21. No desktop notification.** Nothing in this feature raises a
  desktop notification, plays a sound, sets a badge, or draws attention
  outside bunki's window.
- **R22. Changes only on request, amended.** The start-and-talk PRD's rule
  that bunki changes nothing unless the person acts (its R29) holds, with
  these additions and no others: bunki may give each task it starts what
  the design names so its permission requests reach bunki (R19); it may
  hold a standing permission request while it runs, for at most the card's
  standing time (R10); and it answers a request only when the person
  chooses Allow once or Deny on its card. Everything it writes stays in its
  own directory. It still writes nothing under the harness's home, its
  settings or plugin registry, or any niwa workspace or instance, runs no
  program but niwa, and keeps the build's guards, each self-tested, covering
  every new part.
- **R23. Only the person's page can answer.** Allow once and Deny are
  refused unless they carry the page's per-start credential and come from
  the page's origin, as starting a task and sending a message are. Nothing
  else on the machine that can reach bunki, including another user, can
  answer a request or read what one asks: whatever carries requests to
  bunki is reachable only by the person's own user account.
- **R24. Released surfaces only.** Everything bunki reads or uses for this
  feature comes from released niwa (v0.49.0 or later) and released harness
  behaviour; bunki reads niwa's machine-readable output only, as the
  start-and-talk PRD requires.
- **R25. Promptness.** With 20 listed tasks: a raised permission request
  shows as a card, and a wait shows as the Waiting mark with its notice,
  within 5 seconds of the session stopping, or, for a wait already standing
  when bunki starts, within 5 seconds of the page first loading; an answer
  from the card reaches
  the session within 2 seconds of the click; a closed or answered-elsewhere
  request's card closes, and a cleared wait's notice clears, within 10
  seconds.
- **R26. Platforms.** Everything above works on macOS and on Ubuntu 24.04,
  in the packaged desktop app and from bunki-core run on its own. The
  automated tests for it run in CI on both; the walks in the acceptance
  criteria are done on Linux, and on macOS for the packaged app.

## Acceptance Criteria

Each criterion names the requirements it checks. "Within N seconds" is
measured from the session's own record of the event, or from the page's
first load after a restart (R25).

**Requests answered in the page**

- [ ] With two tasks started from the page and the first open, the second
      reaches a command its rules don't allow: within 5 seconds it is marked
      "Waiting on you" with the Waiting icon in the list, the list's heading
      reads "1 waiting on you", and the first task keeps its own mark;
      opening the second shows a card naming the tool and the command text.
      (R1, R3, R4, R19)
- [ ] Choosing Deny on that card: within 2 seconds the session's record
      shows the denial with the person's no; the card is replaced by a line
      saying the command was denied; a new conversation item follows in the
      same turn; the command never ran; the task is never marked Not
      running. (R5, R7)
- [ ] When the same task next asks, choosing Allow once runs the command
      (its output appears in the conversation), the task leaves Waiting
      within 10 seconds and the list's waiting count is gone, and the same
      command asked again later raises a new card, showing no rule was
      added. (R3, R5, R7)
- [ ] A task that asks three permission requests one after another shows
      exactly one card at a time, each naming the request standing at that
      moment, in the order they were raised. (R8)
- [ ] A card for a file edit names the file path; a card for another tool
      whose input is 5,000 characters shows its first 2,000 followed by
      "(shortened)". (R4)
- [ ] With a card open, the request is answered in an attached terminal:
      within 10 seconds the card closes and the conversation says the
      request was answered elsewhere. (R9)
- [ ] With a card open, the session is stopped (niwa stop): within 10
      seconds the card closes saying the request ended. (R9)
- [ ] An answer sent for a request that has already ended applies nothing
      and the page says that press sent no answer; an answer sent for
      request A after request B replaced it is not applied to B, and B's
      card stays open. (R6)
- [ ] A request left unanswered for the standing time (45 minutes, or the
      design's shorter figure; an automated test may set a shorter one
      through a test-only setting, and one walk uses the real figure): the
      card closes, a hand-off notice says the request
      waits in the session, the request is still standing there, and
      nothing was allowed or denied. (R10, R13)

**A message while a card is open**

- [ ] With a card open, the message box says sending now turns the request
      down and offers "Decline and send" and "Send when the turn ends",
      the latter selected by default. (R11)
- [ ] "Decline and send": the card closes saying the request was declined,
      the command never ran, and the session acts on the message. (R11)
- [ ] "Decline and send" chosen after the request ended elsewhere sends the
      message as an ordinary one. (R11)
- [ ] A task marked Waiting with a hand-off notice shows the same warning
      and the same two choices in its message box. (R11)
- [ ] "Send when the turn ends": the card stays open; 60 seconds later the
      message is still held and the request still standing; answering the
      card with Deny, and in a second run with Allow once, lets the message
      deliver once the turn ends. (R11, R12)
- [ ] A held message for a task waiting on a toolkit question, and one for
      a task waiting on a request handed off because bunki was closed, is
      not delivered while the wait stands and is delivered after it ends.
      (R12)

**Waits the page can't answer**

- [ ] bunki quits while a task started from it works; the task raises a
      permission request; bunki restarts: within 5 seconds the task is
      marked Waiting with a notice saying a permission request waits in the
      session, the attach command with the session's identifier, and a copy
      control that puts exactly that command on the clipboard. (R13, R15,
      R25)
- [ ] Answering it in the attached terminal clears the notice and the mark
      within 10 seconds; the same task's next request, with bunki running,
      arrives as a card. (R15, R17)
- [ ] A request raised while bunki was closed and answered in a terminal
      before bunki restarts shows no notice after the restart. (R15)
- [ ] Quitting bunki with a card open leaves the request standing in the
      session unanswered, and the next start shows it as a hand-off notice.
      (R18)
- [ ] A task run as a shirabe skill that asks a question as a dialog is
      marked Waiting with a notice, and no card, saying a question waits,
      with the attach command; answering it there clears the notice within
      10 seconds. (R13, R14, R17)
- [ ] A session whose status record reports a wait of a kind that is
      neither a permission request nor a question is marked Waiting with a
      notice saying another dialog waits. (R13)
- [ ] A session started through niwa outside bunki that stops on a
      permission request is marked Waiting with a hand-off notice and no
      card. (R16)
- [ ] With what bunki adds to its tasks for requests removed, and in a
      second run made to fail (exiting with an error), a task's request
      stands in the session with a hand-off notice; the transcript shows it
      neither allowed nor denied. (R20)
- [ ] A stopped session whose status record is made unreadable (replaced
      with text that isn't JSON) is marked Unknown, never Working or Your
      turn, and returns to its true mark once the record is readable again.
      (R2)

**Tasks keep raising requests to the page**

- [ ] A task started from the page still raises a card after it has been
      sent a message, after bunki has been quit and started again, and after
      the app has been replaced by a newer build of itself. (R19)
- [ ] A task started on a machine whose settings make the harness's default
      permission mode skip prompts still raises a card for a command its
      rules don't allow, and the settings files are byte-for-byte unchanged
      after the start. (R19, R22)

**Guarantees**

- [ ] A guard with a self-test fails the build when the app's source calls
      a desktop notification, sound or badge interface; and during the walks
      above the system's notification list gains no entry from bunki. (R21)
- [ ] The build's guards cover every part this feature adds, each with a
      self-test, and fail when a planted change writes outside bunki's
      directory, runs a program other than niwa from bunki-core, or answers
      a request without a person's click. (R22)
- [ ] After a scripted session that shows, answers and hands off cards, no
      file under the harness's home directory, its settings or plugin
      registry, or the workspace has changed, as the existing sentinel
      checks. (R22)
- [ ] An Allow once or Deny request without the credential, or with another
      origin, is refused and the request stays standing; a connection to
      whatever carries requests to bunki, attempted as another user account
      on the same machine, is refused. (R23)
- [ ] The end-to-end test runs against niwa v0.49.0's recorded output and a
      guard rejects reading any niwa output but its JSON documents. (R24)
- [ ] With 20 listed tasks, an automated promptness test measures the card
      appearing within 5 seconds, an answer reaching the session within 2
      seconds, and a closed card and a cleared notice going within 10
      seconds. (R25)
- [ ] The automated tests for this feature pass in CI on macOS and Ubuntu
      24.04. (R26)

## Out of Scope

- **Allow always, or any change to permission rules from the page.** The
  card answers one call; changing rules stays in the harness, where the
  person can see them.
- **Answering a toolkit question in the page.** The page hands it off; a
  second answer channel for questions is later work. (bunki#236 and
  bunki#234 have added it since.)
- **Desktop notifications, sounds or badges.** The owner decided the mark in
  the window is the signal.
- **Cards for sessions bunki didn't start.** They're marked and handed off
  (R16); bunki can only hold requests from tasks it gave what R19 adds.
- **Running the probe of whether an allow from outside works on the route
  bunki uses.** That's separate work; this PRD names what changes if it
  fails (Known Limitations).
- **Showing which workflow step a task is on.**
- **Packaging beyond keeping bunki's additions to its tasks reachable after
  an app update.**

## Known Limitations

- **Allow from outside rests on one measured harness version.** On the
  route bunki uses, an allow returned from outside the session made the
  action happen and a deny let the session carry on, both measured on one
  Claude Code release. A later release that stops honouring an outside
  allow would leave R5's Allow once unmet; the owner would then decide
  whether the card offers Deny only and hands allowing off to the session.
- **How long a request can stand rests on one measurement.** One held
  request stood three hours unretired, while a held turn end was retired
  after an hour. R10 caps the card at 45 minutes to stay under the shorter
  figure; if a later harness retires a held request sooner, the cap
  shortens with it.
- **The kind of wait comes from the harness's per-session status record,**
  which isn't a documented contract. When it can't be read, R2's Unknown
  applies, and a notice may say "another dialog" where it could have said
  "question".
- **Starting tasks so requests are raised can mean more prompts** than the
  person's own default mode gives in a terminal: a machine set to skip
  prompts will see requests from tasks bunki starts. That is the point of
  R19, and the person can still allow once.
- **A held message waits behind any open wait** (R12), so a task whose
  request nobody answers keeps its held message until the wait ends.

## Decisions and Trade-offs

- **A held message waits behind an open request.** The start-and-talk
  feature tried a held message whatever the task's mark, so it never
  stalled; delivering through niwa's follow-up declines any open request,
  which would make "Send when the turn ends" behave like "Decline and
  send". Keeping the card open is what the person chose, so delivery waits
  for the wait to end (R12). Alternative: deliver after a timeout. Rejected,
  since it answers the request without the person's choice.
- **Tasks are started so requests are raised, whatever the machine's
  default.** Leaving the person's default mode in place would mean a
  machine set to skip prompts never shows a card and the feature can't be
  checked. bunki already chooses how its tasks start (interactive, no
  keep-alive); choosing that requests are raised is the same kind of
  choice, and it changes no settings (R19).
- **Cards only for tasks bunki started.** bunki can hold a request only from
  a session it gave what R19 adds. Sessions started elsewhere are marked and
  handed off (R16) rather than left looking busy.
- **The page never answers on its own.** A request bunki stops holding, at
  its standing time, at quit, or when its own part is missing, is left to
  the session, never allowed or denied by default (R10, R18, R20). A
  default deny would be quieter but would turn the person's absence into an
  answer.
- **A new mark rather than a notice on Working.** The waiting state is what
  the person scans the list for; folding it into Working with a notice
  inside the conversation would keep the list as blind as today (R1, R3).
- **R41 to R47 of the start-and-talk PRD are replaced.** That PRD set them
  aside for this feature; this PRD carries their intent (the card, the
  message warning, the hand-off, the stale card, no notification, released
  surfaces) with numbered requirements of its own, and amends its R29 by R22.
