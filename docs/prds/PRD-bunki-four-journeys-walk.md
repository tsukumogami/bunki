---
schema: prd/v1
status: Draft
problem: |
  bunki Desktop's first version is built as separate pieces, each judged on its
  own evidence, mostly in CI or a development build. Nobody has walked the four
  journeys (make a workspace, start a task, watch and unblock it, talk to it) in
  the installed app opened from the launcher, so the owner can't tell whether
  the app is ready for ordinary work, and the walk has to be ready to run the
  day the last piece is confirmed.
goals: |
  A reviewer on each system follows one written walk from the installed package
  through the four journeys and ends with a record and a verdict: the journeys
  work and the only exit from the app is the toolkit-question hand-off, or a
  list of failures each tied to the piece that caused it. On Ubuntu 24.04 an
  agent runs it on the owner's machine; on macOS the owner does.
upstream: docs/briefs/BRIEF-bunki-four-journeys-walk.md
---

# PRD: bunki four journeys walk

## Status

Draft

## Problem Statement

bunki Desktop's first version is five pieces: starting a task from a sentence
and talking to it, making a workspace from the window, a permission card with
a notice that hands a toolkit question off to where it can be answered, a line
showing which workflow step a task is on, and an unsigned package for macOS
and Ubuntu 24.04. Each piece has its own evidence, and most of it runs in CI,
against stand-in tools, or in a build started from a terminal.

That evidence can't show what a person meets in the installed app. An app
opened from the launcher finds the toolkit through a different environment
than a terminal gives it. A task it starts has to reach the person's own git
and GitHub credentials, and on a real machine those come from wherever the
harness's background service was started, not from bunki. A task started in a
workspace the window made has to load the person's shirabe skills. The machine
the walk runs on can be set up so no permission request is ever raised. A card,
a step line and a notice that each pass alone can still fail together. Until a
person walks the whole path on each system, the owner can't tell whether the
app can replace the harness's own interface for their work, and a failure found
later is hard to pin on one piece.

The walk also has a timing problem. It can run only once every piece is
confirmed, and the pieces land at different times. If its steps, its records
and its reviewers are worked out only after the last one lands, the verdict
waits on that writing.

## Goals

- The day the last piece is confirmed, a reviewer can start the walk with
  nothing left to decide.
- An agent walks Ubuntu 24.04 on the owner's machine, asking the owner only for
  the sudo password the install line needs. The owner walks macOS from an issue
  filed when the walk is ready to run there.
- Each of the milestone's four evidence clauses maps to numbered steps, and
  each step says what the reviewer records, so two reviewers' records can be
  compared line by line.
- A failure names the piece that caused it.
- A piece that lands early can be walked early.

## User Stories

- As the agent walking Ubuntu on the owner's machine, I want numbered steps
  from the install to the last step, with the checks I can run myself, so
  that I can produce the Ubuntu record and verdict asking the owner for nothing
  but the sudo password.
- As the owner walking macOS, I want an issue that holds the same steps for my
  system and a place to put my record, so that I can walk it when it's ready
  and give the macOS verdict without working out the procedure myself.
- As a reviewer walking before the permission card or the step line has
  landed, I want to know which steps wait on which piece, so that I can walk
  the rest now and come back for those without repeating the rest.
- As the coordinator, I want both records in one shape, each failure tied to a
  piece and the list of points where the reviewer left the app, so that I can
  take the milestone's verdict from the records alone.

## Requirements

### Functional

- **R1. Preconditions before the walk.** Before step one, the reviewer checks
  and records: the system and its version; each toolkit tool's version against
  bunki's minimums; that no copy of bunki is installed or running; that the
  machine's setup lets a task bunki starts raise a permission request; that the
  person's shirabe skills will load in a newly made workspace; and that the
  harness's background service was started where a task will get the person's
  git and GitHub credentials. A precondition that fails stops the walk with the
  reason recorded; the reviewer doesn't change the owner's settings to pass it
  without the owner's agreement.
- **R2. Install by the written steps.** The reviewer installs bunki from one
  package by the written procedure for one route on their system, records the
  package's name and version, every prompt the install showed, and whether it
  matched the procedure. On Ubuntu the only person's step is typing the sudo
  password for the install line.
- **R3. Opened from the launcher.** On each system bunki is first opened from
  the launcher, and the reviewer records that the window showed the task list.
  Any later launch the walk needs carries the launcher's environment, and the
  record says how it differed from a launcher start.
- **R4. Make a workspace.** The reviewer makes a workspace from the window from
  a name and at least one repository that needs no private access and changes
  nothing public, and records the progress shown and the workspace chosen in
  the new-task box afterwards.
- **R5. A task as a shirabe skill and its step.** The reviewer starts a task in
  the new workspace as a shirabe skill whose workflow passes at least three
  steps, and records the step line's current step and each step passed with
  its time, next to the times in koto's own record for the same session.
- **R6. Deny, then allow.** In a task started from the window, the reviewer
  denies one permission request and allows the next, the allowed action being
  one that needs their git or GitHub credentials. They record each card's text,
  that the denied action didn't happen, that the allowed one succeeded, and the
  harness's own record of each answer.
- **R7. Reply at a turn's end.** The reviewer replies to a task that has ended
  its turn and is marked as waiting on them, and records that the session acted
  on the reply.
- **R8. Message a working task.** The reviewer sends a message to a task in the
  middle of a turn and records the choice they made (interrupt or wait for the
  turn's end) and that the session acted on the message.
- **R9. The hand-off.** The reviewer follows one toolkit-question notice,
  answers where it says, returns to the app, and records where the notice sent
  them, that the notice cleared, and that the task went back to working.
- **R10. Leaving the app.** Throughout the walk the reviewer keeps a list of
  every point where they had to leave the app, each with the step and the
  reason. The walk passes this clause only when the list holds the hand-off and
  nothing else. The install, the preconditions and the checks the walk itself
  runs outside the window aren't points of leaving.
- **R11. No notifications, every task interactive.** The reviewer records that
  no desktop notification appeared from bunki at any point, and that every task
  bunki started was dispatched as interactive, read from niwa's record of each
  task, not from the page.
- **R12. Closing.** The reviewer closes the window and records whether any
  bunki process was left running.
- **R13. The record.** Each walk produces one record in a fixed shape: the
  preconditions, then one line per numbered step with its result (pass, fail,
  or waiting on a named piece), what was recorded, and for a failure the piece
  it points to; then the list of points of leaving the app and the verdict.
  The record holds nothing that names a private repository or a credential.
- **R14. Steps that wait on a piece.** The walk names which steps depend on
  the permission card and which on the step line. A walk run before either has
  landed walks every other step and marks those as waiting on that piece; a
  later run walks only the marked steps, on the same install when it's still
  there.
- **R15. Who walks.** On Ubuntu 24.04 an agent walks it on the owner's machine.
  On macOS the owner walks it, from an issue filed when every piece the walk
  depends on is confirmed.
- **R16. How many tasks.** The walk runs exactly two tasks, both in the
  workspace it makes: one as a shirabe skill and one plain.
- **R17. Agent checks.** On Ubuntu the walk includes checks an agent runs with
  no person present: the package's install state, the launcher entry, the
  renderer's sandbox, the dispatch mode of each task, the step times against
  koto's record, the harness's record of each permission answer and each
  delivered message, the absence of desktop notifications, and no process
  left after closing.

### Non-functional

- **R18. Repeatable.** A second reviewer following the same steps on the same
  system gets the same results for the same build, apart from times and
  identifiers.
- **R19. Leaves the owner's machine as it was.** The walk changes nothing on the
  owner's machine that it doesn't put back, apart from the workspace it made,
  which it names in the record. It publishes nothing to GitHub from a task.
- **R20. Short.** A walk with every piece landed takes a reviewer no more than
  an hour, install included.

## Acceptance Criteria

- [ ] Every one of the milestone's four evidence clauses maps to at least one
      numbered walk step, and every step names what the reviewer records.
- [ ] The preconditions list covers the toolkit minimums, no bunki installed or
      running, a permission request being raisable, shirabe skills loading in
      a new workspace, and where the background service's credentials come
      from, and says that a failed precondition stops the walk.
- [ ] The Ubuntu install step needs the owner only for the sudo password.
- [ ] The first launch on each system is from the launcher, and any other
      launch the walk uses is named with how it differs.
- [ ] The workspace step uses a repository needing no private access.
- [ ] The skill-task step compares the step line's times with koto's record.
- [ ] The permission step denies once and allows once, the allowed action
      needing git or GitHub credentials, and checks the harness's record of
      each answer.
- [ ] The talk steps include a reply at a turn's end and a message to a working
      task, each checked against the harness's record of the delivered text.
- [ ] The hand-off step records where the notice sent the reviewer and that the
      notice cleared.
- [ ] The walk has a list of points of leaving the app, and passes only when it
      holds the hand-off alone.
- [ ] The walk checks for no desktop notification and that every task was
      dispatched as interactive, from niwa's record.
- [ ] Each step that depends on the permission card or the step line is marked
      with the piece.
- [ ] The walk runs exactly two tasks.
- [ ] The record has a fixed shape and names no private repository or credential.
- [ ] The Ubuntu walk's agent checks need no person.
- [ ] The macOS walk is the owner's, from an issue filed when it's ready.

## Out of Scope

- Building or fixing any piece the walk exercises. A failure becomes a fix in
  that piece.
- Walking every install route. Each route has its own evidence; the walk
  installs by one route per system.
- A failed clone and its retry when making a workspace. That has its own
  evidence and isn't one of the four journeys' clauses.
- Answering a toolkit question in the window, stopping or cleaning up a task,
  other machines, opening an existing folder as a workspace.
- Desktop notifications, beyond checking that none appear.
- The owner's daily use of the app after the verdict.
- Ubuntu releases other than 24.04, and Windows.

## Known Limitations

- On Ubuntu a launch with the launcher's own entry can't be driven by an
  agent. The agent's walk therefore opens bunki from the launcher once, then
  walks the journeys in a launch that keeps the launcher's environment and adds
  only a way to drive the window. The owner's macOS walk is a launcher start
  throughout.
- Credentials reach a task through the harness's background service, which
  may have been started before bunki and from somewhere else. The walk records
  where it came from rather than restarting it, because other sessions on the
  machine depend on it.
- The walk can find that a precondition fails on the owner's machine because
  of the owner's own settings, not bunki. It then stops and reports; changing
  those settings is the owner's call.

## Decisions and Trade-offs

**Who walks.** An agent walks Ubuntu on the owner's machine and the owner walks
macOS. The owner decided this: agents run the Ubuntu walks themselves, and the
owner types only a sudo password; the Mac walk is filed as an issue for the
owner when it's ready. A person walking Ubuntu as well was the alternative;
it costs the owner time the decision was meant to save.

**Two tasks.** The walk runs one shirabe-skill task and one plain task. One
task carrying everything would tangle the records: a skill's own questions and
turn ends would mix with the permission requests and messages, and a failure
early in it would block every later step. One task per clause would multiply
setup for no new evidence. Two keeps the skill's step line apart from the
permission, message and hand-off steps, which a plain prompt can trigger in a
known order.

**Preconditions stop the walk.** Research on the owner's Ubuntu machine found
that its niwa settings start every dispatched task in a mode that raises no
permission request, that a newly made workspace may not load the person's
shirabe skills, and that credentials come from the harness's background
service. Each would fail a step for a reason outside the piece being
judged. The walk checks them first and stops rather than reporting a false
failure, and doesn't change the owner's settings on its own.

**One launcher start, then a driven launch.** The alternative for the agent was
driving the launcher-opened window with screenshots and synthetic input alone.
That keeps the launch exact but loses the page's text, which most steps record,
and it breaks on any layout change. The driven launch keeps the launcher's
environment and changes only the argument that lets the agent read the page.

**Where the record lives.** Each walk's record is posted on that system's walk
issue. A record committed to the repository would be a durable file about a
moment nobody needs to keep in the tree, and the coordinator reads the issue
anyway.
