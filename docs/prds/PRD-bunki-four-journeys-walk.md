---
schema: prd/v1
status: In Progress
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
absorbed:
  - docs/briefs/BRIEF-bunki-four-journeys-walk.md
---

# PRD: bunki four journeys walk

## Status

In Progress

Absorbed [BRIEF-bunki-four-journeys-walk](docs/briefs/BRIEF-bunki-four-journeys-walk.md); carried in Absorbed Brief.

## Absorbed Brief

The walk exists because each piece of the first version is judged on its own,
mostly in CI, against stand-in tools or in a development build, and none of
that shows what a person meets in the installed app opened from the launcher:
a different environment for finding the toolkit, a task that has to reach the
person's own credentials, and a card, a step line and a notice that can fail
together though each passes alone. The brief added a timing problem: the walk
can only run once every piece is confirmed, so its steps, records and
reviewers have to be written first. The Problem Statement below carries both.

The outcome it set: on the day the last piece is confirmed, the owner gets a
verdict they can act on, either that a person can make a workspace, start a
task, watch it, unblock it and talk to it without leaving the app except at
the toolkit-question hand-off, or a list of failures each tied to the piece
that caused it, with early pieces walkable early. Goals carries this outcome.

It drew four scenarios (an agent walking Ubuntu on the owner's machine with
only the sudo password asked of the owner, the owner walking macOS from an
issue, a walk run before every piece has landed, and the coordinator reading
the verdict), which the User Stories carry, and a boundary that holds the
four journeys on macOS and Ubuntu 24.04 from one install route per system and
leaves out building or fixing pieces, other routes, journeys outside the first
version, notifications beyond checking none appear, daily use, and other
systems. Requirements and Out of Scope carry that boundary.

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
the walk runs on can be set up so that no permission request is ever raised. A
card, a step line and a notice that each pass alone can still fail together.
Until a person walks the whole path on each system, the owner can't tell
whether the app can replace the harness's own interface for their work, and a
failure found later is hard to pin on one piece.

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
- Each of the four evidence clauses below maps to numbered steps, and each step
  says what the reviewer records and what counts as a pass, so two reviewers'
  records can be compared line by line.
- A failure names the piece that caused it.
- A piece that lands early can be walked early.

### The evidence the walk judges

The walk judges the first version's last milestone, whose evidence is four
clauses. They're quoted here so this document can be checked on its own.

- **Clause A.** A reviewer, on each system, from the package installed by the
  package's written steps and opened from the launcher, makes a workspace and
  starts a task in it as a shirabe skill, and sees its step.
- **Clause B.** The reviewer denies one permission request and allows the next,
  the allowed action being one that needs their git or GitHub credentials, and
  sees it succeed.
- **Clause C.** The reviewer replies at a turn's end and sends a message to the
  task while it works, and sees the session act on each. They follow one
  toolkit-question notice, answer where it says, return to the app, and see the
  notice gone and the task working.
- **Clause D.** The reviewer notes each point where they had to leave the app,
  and the list holds only the hand-off.

Two of the first version's decisions apply to the whole walk: bunki raises no
desktop notifications, and every task it starts is dispatched as interactive.

### The pieces a failure can point to

| Piece | What it covers |
|---|---|
| Package | the install, the launcher entry, finding the toolkit, closing |
| Start and talk | starting a task, marks, replies, messages, interactive dispatch |
| Make a workspace | making a workspace from the window |
| Permission card | the card, the deny and allow, the hand-off notice |
| Step line | the workflow step line |
| Machine | the owner's own settings, outside bunki |

## User Stories

- As the agent walking Ubuntu on the owner's machine, I want numbered steps
  from the install to the last step, with the checks I can run myself, so that
  I can produce the Ubuntu record and verdict asking the owner for nothing but
  the sudo password.
- As the owner walking macOS, I want an issue that holds the same steps for my
  system and a place to put my record, so that I can walk it when it's ready
  and give the macOS verdict without working out the procedure myself.
- As a reviewer walking before the permission card or the step line has
  landed, I want to know which steps wait on which piece, so that I can walk
  the rest now and come back for those without repeating the rest.
- As a reviewer whose precondition fails on the owner's machine, I want the
  walk to stop with the reason, so that a setting outside bunki isn't reported
  as a bunki failure.
- As a reviewer re-walking after a fix lands, I want to walk only the steps
  that failed or waited, on the same install, so that a fix is confirmed
  without a full walk.
- As the coordinator, I want both records in one shape, each failure tied to a
  piece and the list of points where the reviewer left the app, so that I can
  take the milestone's verdict from the records alone.

## Requirements

### Functional

- **R1. Preconditions.** Before step one the reviewer checks each of these but
  item 4, which is read when the first task starts, and records the observed
  value:
  1. the system and its version are macOS, or Ubuntu 24.04;
  2. niwa, koto, shirabe and Claude Code are each at or above the minimum that
     bunki's install guide for that system states for the build being walked;
  3. on a first run, no copy of bunki is installed or running; on a re-walk,
     only the copy the first run installed is, and it isn't running;
  4. the permission mode bunki itself passes when it dispatches a task is
     one that asks before acting, whatever the machine's niwa default is;
     it's read when the walk's first task starts, and a fail there stops the
     walk as a failed gate does;
  5. the person's shirabe skills are available to a session started in a
     newly made workspace: before the gates, the reviewer installs shirabe at
     user scope with `claude plugin install shirabe@shirabe --scope user`,
     a preparation step the guide states, agreed for the walk and left in
     place afterwards, and the gate then checks it took;
  6. a command that needs the person's GitHub credentials succeeds when run by
     the harness's background service on the machine, read from that service
     without starting a task.
  Every item is a gate. A failed gate stops the walk with verdict stopped
  (R14) and the reason, and is recorded against the machine, except item 4,
  which is recorded against the permission card; a failed item 5
  also names Make a workspace, and a failed item 6 Start and talk, as the
  pieces to look at, so the owner can tell which it is. The reviewer doesn't
  change the owner's settings to pass a gate without the owner's agreement.
- **R2. Install.** The reviewer installs bunki by the written procedure for one
  named route per system: on Ubuntu the .deb route, on macOS the route the walk
  names. The walk installs bunki 0.1.0, the release cut once every piece is
  confirmed, on both systems. They record the package's file name and version, each prompt the
  install showed, and whether each prompt was one the procedure lists. On
  Ubuntu the only person's step is the sudo password for the install line. An
  install that fails stops the walk and is recorded against the package.
- **R3. Opened from the launcher.** On each system bunki is first opened from
  the launcher, and the reviewer records whether the window showed the task
  list within 30 seconds of the launcher click; a window that doesn't fails
  against the package. On Ubuntu the agent may then quit and reopen bunki
  in a launch with the launcher's environment plus one argument that lets it
  read and drive the page; the walk names that argument, and the record names
  each step taken in that launch. Every other step on macOS runs in the
  launcher-opened window.
- **R4. Make a workspace.** The reviewer makes a workspace from the window from
  a unique name and one public repository, cloned read-only, and records the
  progress the window showed, whether every repository was reported cloned,
  and whether the new workspace was chosen in the new-task box afterwards.
- **R5. The skill task.** The reviewer starts the first task in the new
  workspace as the shirabe skill the walk names, chosen so that its workflow
  passes at least three steps before it first waits on the person and changes
  nothing outside the workspace. They record the step line's current step and
  each step passed with its time, beside the times in koto's own record for
  the same session. It passes when the step names match and each time is
  within 60 seconds of koto's.
- **R6. Reply at a turn's end.** When the skill task ends its turn, the
  reviewer sees it marked as waiting on them, replies in the page with the
  reply the walk gives, which asks for one named, observable result, and
  records the reply text. It passes when the harness's record shows that text
  arrive as a new turn and the named result appear after it.
- **R7. The plain task: deny, then allow.** The reviewer starts the second task
  in the same workspace from the prompt the walk gives, which asks for two
  actions in order: one that writes a named file in the workspace, and one
  read-only action that needs the person's GitHub credentials. The reviewer
  denies the first card and allows the second. They record each card's text,
  whether the named file exists afterwards (it must not), the allowed action's
  result (it must succeed), and the harness's own record of each answer (deny,
  then allow once).
- **R8. The plain task: message while it works.** The prompt then sets the
  plain task a turn long enough to message mid-turn. The reviewer sends a
  message during that turn, choosing to interrupt, and records whether the
  turn stopped and whether the harness's record shows the message arrive as a
  new turn. It passes only when both hold; otherwise it fails against Start
  and talk.
- **R9. The plain task: the hand-off.** The prompt then has the plain task ask
  the person a question through its question tool. The reviewer records the
  notice the page shows, follows it, answers where it says, returns to the
  app, and records where the notice sent them. It passes when the notice is
  gone and the task is marked as working within 60 seconds of the answer.
  A notice that doesn't appear, or doesn't clear within 60 seconds, fails
  against the permission card.
- **R10. Leaving the app.** Leaving the app means any action the reviewer had
  to take outside the bunki window to make a walk step pass: a terminal, the
  harness's own interface, a browser, a file manager. The preconditions, the
  install, the checks the walk runs to read records, and the agent's driven
  Ubuntu launch (R3) aren't leaving the app; they judge or set up the walk,
  they don't advance it. The reviewer lists each
  point of leaving with its step and reason. Clause D passes only when the
  list holds exactly one entry, the R9 hand-off.
- **R11. No notifications, every task interactive.** The reviewer records
  whether any desktop notification appeared from bunki between the first
  launch and the last close, across every launch, and, for each task bunki started, the dispatch mode in
  niwa's own record of it. Both pass only with no notification and every mode
  recorded by the dispatch as interactive.
- **R12. Closing.** Each time the reviewer closes bunki, after every launch,
  they record whether any bunki process is left five seconds later, not
  counting the tasks' own sessions. None left after every close is the pass;
  any left fails against the package.
- **R13. The record.** Each walk produces one record in the template the walk
  gives: the build and route, then each precondition with its value, then the
  install's prompts, each marked listed or not listed, then one line per
  numbered step with its result (pass; fail; waiting on a named piece; or
  blocked, when an earlier failed step left it nothing to run on), what was
  recorded, and for a fail the piece from the table above,
  then the list of points of leaving the app, then the verdict. The record
  quotes no credential, token or key, and names no private repository.
- **R14. The verdict.** A walk's verdict is one of four. Stopped, when a
  precondition gate failed. Otherwise fail, when any step failed, the leaving
  list holding anything but the hand-off counting as R10 failing. Otherwise
  incomplete, when some steps wait on a piece. Otherwise pass. A blocked step
  never decides the verdict; the failure that blocked it does. A failed step names the piece
  the step exercises, from the walk's own step-to-piece mapping, unless the
  reviewer records evidence that another piece caused it.
- **R15. Steps that wait on a piece.** The plain task can't get past its first
  permission request without the card, so the whole plain task (R7, R8, R9 and
  the R10 hand-off entry) and R1's item 4 depend on the permission card, and the step part of
  R5 depends on the step line. A walk run before either has landed walks every
  other step and marks those as waiting on that piece, starting no plain task
  when the card hasn't landed. A re-walk walks only the steps marked waiting,
  failed or blocked, on the same install and workspace when they're still
  there, and adds its lines to the same record. The unit of a re-walk is a
  task: any plain-task step reruns the whole plain task in a new plain task,
  and any skill-task step the whole skill task in a new skill task. R11 and
  R12 are checked again in every re-walk.
- **R16. Who walks.** On Ubuntu 24.04 an agent walks it on the owner's machine.
  On macOS the owner walks it, from an issue filed when every piece the walk
  depends on is confirmed, with the record posted on that issue. The Ubuntu
  record is posted on an issue of its own.
- **R17. Two tasks.** A full walk runs exactly two tasks, both in the
  workspace it makes: the skill task (R5, R6) and the plain task (R7, R8, R9).
  A re-walk starts only the tasks R15 says it reruns.
- **R18. Agent checks.** On Ubuntu the walk gives a check an agent runs with no
  person present, each with its pass value: the package is installed at the
  version of the file installed; the launcher entry exists and starts the
  installed app; no bunki process runs with the sandbox turned off and every
  renderer runs sandboxed; each task's dispatch mode is interactive; the step
  names and times match koto's record within 60 seconds; the harness's record
  holds each permission answer and each delivered message; no desktop
  notification came from bunki; and no bunki process is left after closing. On macOS the owner records the same facts from
  the window and the steps the walk gives, without those checks.

### Non-functional

- **R19. Repeatable.** Every step's action and pass condition is written so a
  second reviewer on the same system and build gets the same results, apart
  from times and identifiers: the prompts, the skill, the repository and the
  answers are fixed in the walk.
- **R20. Leaves the machine as it was.** The walk publishes nothing to GitHub
  from a task, and puts back any setting it changed with the owner's
  agreement. It keeps the install and the workspace until the last run that
  needs them, then removes the workspace and the tasks' sessions and records
  that it did. bunki stays installed: removing it takes a second sudo
  password, which the owner's one-password rule leaves to the owner.
- **R21. Short.** The walk's steps, with every piece landed, are sized to take
  a reviewer an hour or less, install included; the record notes the time
  taken, and a walk over an hour is reported, not failed.

## Acceptance Criteria

- [ ] The walk quotes or cites Clauses A to D, and each clause maps to named
      numbered steps: A to R3, R4 and R5; B to R7; C to R6, R8 and R9; D to R10.
- [ ] Each numbered step states what the reviewer records and its pass
      condition.
- [ ] The preconditions section lists the six R1 checks, each with how to
      observe it and its pass value, and says a failed gate stops the walk
      with verdict stopped.
- [ ] The Ubuntu install step names the .deb route and needs the owner only for
      the sudo password; the macOS install step names one route.
- [ ] The first launch on each system is from the launcher with a 30-second
      task-list check; the Ubuntu driven launch names its one extra argument.
- [ ] The workspace step names one public repository and a unique-name rule.
- [ ] The skill-task step names the skill, says which three or more steps it
      passes before it first waits, and its pass compares the step names and
      times with koto's record within 60 seconds.
- [ ] The reply step gives the reply text and its named result, and its pass
      reads the harness record for both.
- [ ] The plain task's prompt is given in full, asking for the file write, the
      credentialed read-only action, the long turn and the question, in that
      order.
- [ ] The permission step's pass is: file absent, credentialed action
      succeeded, harness record shows deny then allow once.
- [ ] The message step fixes the choice to interrupt, and passes only when the
      turn stopped and the harness record shows the message as a new turn.
- [ ] The hand-off step fails when the notice doesn't appear or doesn't clear
      within 60 seconds of the answer.
- [ ] The walk defines leaving the app as in R10, and Clause D passes only with
      exactly the hand-off in the list.
- [ ] The walk checks for no desktop notification and reads each task's
      dispatch mode from niwa's record.
- [ ] The closing step checks for no bunki process five seconds after every
      close, including the Ubuntu launcher launch.
- [ ] The walk gives the record template with the R13 sections, including the
      install prompts and the blocked result, and the four verdicts of R14.
- [ ] The plain task (R7, R8, R9 and the hand-off entry of R10) is marked as
      depending on the permission card, and the step part of R5 on the step
      line; the re-walk rule of R15, a task as its unit, is stated.
- [ ] A full walk runs exactly two tasks, assigned as R17 says.
- [ ] Each Ubuntu agent check listed in R18 is a command or script an agent can
      run without a person, with the pass value R18 gives; the macOS steps say
      what the owner records instead.
- [ ] The macOS walk is the owner's, from an issue filed when it's ready, and
      both records are posted on their issues.
- [ ] The walk fixes the prompts, skill, repository and answers (R19).
- [ ] The walk ends by removing the workspace and the tasks' sessions, records
      each setting changed with the owner's agreement and that it was put
      back, and no step publishes to GitHub (R20).
- [ ] The record has a field for the time taken, and the walk's steps carry
      an estimate that sums to an hour or less (R21).
- [ ] The walk's documents and records name no private repository and quote no
      credential.

## Out of Scope

- Building or fixing any piece the walk exercises. A failure becomes a fix in
  that piece.
- Walking every install route. Each route has its own evidence; the walk
  installs by one route per system.
- A failed clone and its retry when making a workspace. That has its own
  evidence and isn't in Clauses A to D.
- Answering a toolkit question in the window, stopping or cleaning up a task,
  other machines, opening an existing folder as a workspace.
- Desktop notifications, beyond checking that none appear.
- The owner's daily use of the app after the verdict.
- Ubuntu releases other than 24.04, and Windows.

## Known Limitations

- On Ubuntu a launch from the launcher's own entry can't be driven by an agent:
  the entry passes no extra argument, and the app's runtime turns off every
  other way in. The agent's walk therefore opens bunki from the launcher once,
  then walks the rest in a launch that keeps the launcher's environment and adds
  one argument. The owner's macOS walk is a launcher start throughout.
- Credentials reach a task through the harness's background service, which may
  have been started before bunki and from somewhere else. The walk checks that
  service rather than restarting it, because other sessions on the machine
  depend on it.
- A precondition can fail on the owner's machine because of the owner's own
  settings, not bunki. The walk then stops and reports; changing those settings
  is the owner's call.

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
setup for no new evidence. Two keeps the skill's step line and its turn end
apart from the permission, message and hand-off steps, which one fixed prompt
triggers in a known order.

**Preconditions stop the walk.** Research on the owner's Ubuntu machine found
that its niwa settings start every dispatched task in a mode that raises no
permission request, that a newly made workspace may not load the person's
shirabe skills, and that credentials come from the harness's background
service. Each would fail a step for a reason outside the piece being judged.
The walk checks them first and stops rather than reporting a false failure,
and doesn't change the owner's settings on its own.

**One launcher start, then a driven launch.** The alternative for the agent was
driving the launcher-opened window with screenshots and synthetic input alone.
That keeps the launch exact but loses the page's text, which most steps record,
and breaks on any layout change. The driven launch keeps the launcher's
environment and changes only the argument that lets the agent read the page.

**Interrupt, not wait.** A message to a working task can interrupt it or wait
for the turn's end. The walk fixes interrupt: Clause C asks only that the
session act on a message sent while it works, and waiting for the turn's end
would make the message step indistinguishable from the reply step.

**Where the record lives.** Each walk's record is posted on that system's walk
issue. A record committed to the repository would be a durable file about a
moment nobody needs to keep in the tree, and the coordinator reads the issue
anyway.
