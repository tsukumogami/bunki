---
schema: prd/v1
status: Done
problem: |
  bunki's page shows a task's conversation but gives the person no way to act
  on it. Starting a task, finding which task has ended its turn and wants
  them, and replying to or redirecting a running task all happen in a
  terminal or in the harness's own interface, so the person keeps a second
  tool open. When the process behind the page stops or niwa refuses a
  request, nothing tells them and nothing they typed is kept.
goals: |
  A person starts a task from a sentence in the page, watches it work, sees
  which tasks have ended a turn and wait on them, replies when a turn ends
  and messages a task that is still working, without opening the harness's
  interface. When the page can't do what they asked, it says why and keeps
  what they typed. The requirements for making a workspace from the page and
  for answering a permission request there are settled too, so those
  features need only a design.
absorbed:
  - docs/briefs/BRIEF-bunki-start-and-talk-to-task.md
---

# PRD: bunki start and talk to a task

## Status

Done

Absorbed [BRIEF-bunki-start-and-talk-to-task](docs/briefs/BRIEF-bunki-start-and-talk-to-task.md); carried in Absorbed Brief.

## Absorbed Brief

The feature exists because bunki's page can show a task's work but the person
can't act on it: starting a task, seeing which task has stopped and wants
them, and replying to or redirecting a running task all send them back to a
terminal or the harness's own interface, and with several tasks that's why
the page goes unused. The brief also named the quieter gap of the page
saying nothing, and keeping nothing typed, when its process stops or niwa
refuses. The Problem Statement below states this in full.

The outcome the brief asked for: the person types a sentence, picks a
workspace and a plain or shirabe-skill run, and the task starts; its
conversation arrives as it happens; the list tells working tasks from ones
that wait on them; they reply at a turn's end or message a working task,
interrupting or holding the message for the turn's end; and when something
fails the page says why and keeps their text. The Goals carry this outcome.

The brief followed five journeys: starting a task from a sentence (and as a
skill), seeing which task waits and answering it, redirecting a task that
is still working, talking to a lead the app didn't start, and finding out
something went wrong. Those are the first five User Stories. Its scope held
starting through niwa as interactive sessions, live conversations, the
waiting marks, replies and messages through niwa's follow-up, failure
reporting, the requirements for making a workspace and for the permission
card, and the app's need for its own files and for finding the installed
tools. It
pushed out building those two later features, the workflow step, packaging,
answering toolkit questions in the page, desktop notifications, mode
buttons, starting a lead, allow always, the per-wait record, stopping and
cleaning up tasks, other machines, and anything unreleased, with niwa
v0.49.0 as the oldest supported niwa. The Requirements and Out of Scope
sections carry that boundary.

## Problem Statement

bunki today is a page that reads. bunki-core lists a person's niwa-dispatched
agent tasks and shows a task's conversation: the request, one line per burst
of tool calls, and each turn's closing message. Everything the person wants
to do about what they read happens somewhere else.

To start a task they open a terminal, change into a workspace and run
`niwa dispatch` with the right flags. To learn which task has finished a turn
and is waiting on them, they look in the harness's session list, because the
page shows no difference between a task that's working and one that has
stopped. To answer a task, or to tell a working task it's going the wrong
way, they go back to a terminal or attach the harness's interface to the
session. With one task this is a detour. With several it's why the page goes
unused: it shows the work, but the person can't act from it.

There's a second gap. The page has no sense of what the person was in the
middle of when something fails. If the process behind the page stops, or
niwa refuses a request, nothing tells the person, and nothing they typed is
kept for them to try again.

This is the first bunki feature that changes anything on the machine, so it
also needs a place for bunki's own files, needs to find the installed tools
when it's started from a desktop launcher rather than a terminal, and has to
say what the person can still count on now that bunki is no longer
read-only. Where the files go and how the tools are found are settled by
the unsigned desktop package feature's design, which is being written
alongside this one; this feature states only what it needs from them.
Two later features build on it, making a workspace from the page and
answering a permission request in the page; their requirements are settled
here so they need only a design.

The feature runs on the niwa, koto and shirabe already installed on the
person's machine. niwa v0.49.0 is the oldest niwa it supports, and it needs
nothing that hasn't been released.

This feature depends on tsukumogami/bunki#10 being fixed before its
acceptance walks can pass. Today bunki's task list refuses every task whose
niwa instance name contains a `+`, which every niwa-dispatched task's does,
so the list comes up empty. That fix is separate work; this PRD assumes it
has landed.

## Goals

- A person can start a task from the page with a sentence, a workspace and a
  choice of running it plain or as a shirabe skill, and its conversation
  arrives without a reload.
- The task list tells working tasks apart from tasks that have ended a turn
  and wait on the person.
- The person can reply at a turn's end and message a working task, either
  stopping the turn now or having the message delivered when it ends, for
  tasks the page started and for tasks started through niwa elsewhere.
- When the page loses its source or niwa refuses, the page says so and keeps
  what the person typed.
- Opening, reading and refreshing the page still change nothing; bunki
  changes things only when the person acts, and only through niwa or in its
  own files.
- Making a workspace from the page and answering a permission request in the
  page have written requirements a design can start from.

## User Stories

- **Starting a task from a sentence.** As a person with two niwa workspaces
  and the harness's interface closed, I want to type one sentence, pick the
  second workspace and start the task, so that I can get a bug fixed without
  opening a terminal. A second time, I want to pick one of shirabe's skills
  to run the sentence as, so that the session follows that workflow from its
  first turn.
- **Seeing which task waits and answering it.** As a person with two tasks
  running and one of them open, I want the other marked in the list when it
  ends its turn, so that I can open it, read its closing message, reply, and
  see the session carry on.
- **Redirecting a task that is still working.** As a person watching a task
  head the wrong way, I want to send a correction that stops the turn now,
  so that the session acts on it immediately. Later, I want to send another
  message without interrupting, see it shown as waiting, and have it
  delivered when the turn ends, so that I don't have to watch for the end
  myself.
- **Talking to a task the app didn't start.** As a person who started a lead
  from a terminal with niwa, I want it listed like any other task and to
  send it a message at a turn's end, so that I can follow it from the same
  page.
- **Finding out something went wrong.** As a person with the page open, I
  want to be told when the bunki process stops, with no task left looking
  like it's working, and to see niwa's reason when it refuses something I
  sent, with my text still in the box, so that I know whether anything went
  anywhere and can try again.
- **Making a workspace (later feature).** As a person starting work on a new
  set of repositories, I want to name a workspace and list its repositories
  in the page, watch each clone, retry one that failed without redoing the
  rest, and land in the new-task box with that workspace chosen, so that I
  never set a workspace up by hand.
- **Answering a permission request (later feature).** As a person whose task
  stopped to ask permission for a command, I want the task marked as
  waiting and to allow it once or deny it in the page, so that the session
  carries on either way without me opening the harness. When it waits on
  something the page can't answer, I want to be told where to answer it.

## Requirements

Requirements R1 to R33 are this feature's. R34 to R47 belong to two later
features (making a workspace and the permission card) and are written here
so those features need only a design; this feature doesn't build them.

The marks a task can carry in the list are named once here and used
throughout:

- **Working**: the session is in the middle of a turn, or has ended its turn
  while background work it started (such as subagents) still runs.
- **Your turn**: the session has ended its turn, has no background work
  running, and is waiting for the person's next message.
- **Not running**: the session has no running process (it was stopped,
  ended or its process died) and isn't in the middle of a turn.
- **Unknown**: bunki can't tell which of the above holds.

### Functional

**Starting a task**

- **R1.** The page has a new-task box: a text field for the request, a
  workspace choice, a run-as choice and a start control. The start control is
  disabled while the request is empty or only whitespace.
- **R2.** The workspace choice offers each workspace niwa lists on the machine
  as readable (`niwa workspace list --json` rows in state `ok`), one entry per
  workspace folder: when several registered names point at the same folder,
  they show as one entry carrying all the names. Workspaces in any other
  state aren't offered. With no readable workspace, the box says "niwa has no
  workspace on this machine yet." and the start control is disabled.
- **R3.** The run-as choice offers "Plain request" first, then the skills of
  the shirabe plugin the harness has installed for the person (the user-level
  install, at the version the harness would load), each by its full name (for
  example `shirabe:work-on`), in alphabetical order. "Plain request" is
  selected by default. When the shirabe plugin isn't installed or its skills
  can't be read, the choice offers only "Plain request".
- **R4.** Starting runs `niwa dispatch` for the chosen workspace as an
  interactive session, detached, with machine-readable output. A plain
  request passes the person's text as the prompt unchanged. A skill run
  passes a prompt whose first line is `/<skill> <text>`, for example
  `/shirabe:work-on fix the login redirect`, where `<text>` is the person's
  first line and any further lines follow unchanged, and nothing niwa adds
  comes before it, so the session invokes the skill on its first turn.
- **R5.** While niwa is starting the task, the box shows "Starting…" and
  keeps the request, workspace and run-as choice shown but not editable, and
  the start control is disabled, so one click starts at most one task. When
  niwa reports the started session, the task appears in the list, is
  selected, and the box clears.
- **R6.** When niwa refuses the start, the box shows the refusal (R25) and
  keeps the request, the workspace and the run-as choice as they were,
  editable again.

**Following a task**

- **R7.** The conversation of the selected task updates on its own as the
  session records new prompts, tool bursts and closing messages, without the
  person reloading the page. The rules for what is shown are the read-only
  page's, unchanged.
- **R8.** A message the person sent to a task from the page (a reply, an
  interrupting message or a held message once delivered) shows in the task's
  conversation as a prompt from the person.

**Working and waiting marks**

- **R9.** Each task in the list carries one mark: Working, Your turn, Not
  running or Unknown, as defined above. The selected task's conversation
  header shows the same mark.
- **R10.** A task is marked Your turn only when the session has ended its
  turn and isn't still running background work it started (such as
  subagents). A task waiting on a permission request or a question dialog is
  never marked Your turn.
- **R11.** A task is marked Working only while bunki has a current reading
  that the session is mid-turn. When bunki can't read the session's state,
  or the reading is older than the latest refresh, the task is marked
  Unknown, never Working.
- **R12.** Each mark shows in the list as a text label ("Working", "Your
  turn", "Not running", "Unknown"), so marks never depend on colour alone.
  Tasks marked Your turn also carry a visual cue no other mark uses.

**Replying and messaging**

- **R13.** The selected task's conversation has a message box below it: a
  text field and a send control, disabled while the text is empty or only
  whitespace.
- **R14.** When the task is marked Your turn, Not running or Unknown, sending
  delivers the message through niwa's follow-up (`niwa retask`) at once.
  If niwa answers that the session is busy, the message becomes a held
  message (R16, R17) and the page says it's held because the task is still
  working; this isn't shown as a failure.
- **R15.** When the task is marked Working, the message box offers two send
  choices: "Interrupt and send", which stops the current turn and delivers the
  message (`niwa retask --interrupt`), and "Send when the turn ends", which
  holds the message. "Send when the turn ends" is the default. The interrupt
  choice says the current step is cut off.
- **R16.** A held message shows in the conversation, below the last item,
  marked as waiting to be sent, with a control to withdraw it. Withdrawing it
  puts its text back in the message box and sends nothing. A task has at most
  one held message: sending another without interrupting while one is held
  adds the new text to the held message, after a blank line.
- **R17.** bunki delivers a held message through niwa's follow-up without the
  person doing anything. While a message is held, bunki asks niwa to deliver
  it when the task's mark becomes Your turn or Not running, and otherwise at
  least every 10 seconds whatever the mark, and never more than once every 5
  seconds per task. When niwa answers that the session is busy, bunki keeps
  holding the message; a busy answer is never shown to the person as a
  failure, except as R19 says. Once delivered, the message shows as a sent prompt (R8) and the
  held marker goes away.
- **R18.** A held message survives bunki stopping and starting again. After a
  restart the page shows it held again, and bunki delivers it under R17. If
  bunki can't read its held messages at start, the page says "bunki couldn't
  read its held messages." and bunki leaves the file as it found it.
- **R19.** When niwa refuses a held message because the session is busy or
  because another niwa command has it, bunki goes on holding it and tries
  again. It stops holding the message when niwa refuses it for any other
  reason, keeps answering busy for a minute after the turn has ended, or
  keeps naming another command for 2 minutes and 10 seconds. The page then
  shows the refusal (R25) with the message's text back in that task's
  message box. A held message whose task
  is no longer listed stays held and shown under the task's last known name
  until niwa delivers or refuses it.
- **R20.** When a reply cancels something the session was waiting on or
  doing (niwa reports declined calls), the page says so after sending,
  naming each cancelled tool (or "an unnamed tool" when niwa gives no name)
  and whether it was waiting for approval or was cut off while running. A
  reply that cancels nothing shows no such notice.
- **R21.** Replies and messages work for every task that niwa started with
  `niwa dispatch`, whether bunki started it or not, detached or not, and in
  either of niwa's modes (interactive or auto). A listed task niwa can't send
  a follow-up to (niwa refuses with `unknown-target`, `job-entry-gone`,
  `instance-gone` or `transcript-gone`) shows its message box disabled with
  the refusal's sentence (R25).
- **R22.** The message box refuses, without sending, text whose first
  non-whitespace characters are `/compact` or `/clear`, and says these
  commands can't be sent from the page. Text that only contains them later
  is sent.

**When something goes wrong**

- **R23.** When the page can't reach bunki-core, it shows "Lost connection
  to bunki." in place of the current "bunki isn't responding." line, and
  every task's mark changes to Unknown. The text in the new-task box and the
  message box stays as typed. When a request succeeds again, the line goes
  away and marks come back from the next reading.
- **R24.** A start or message the person sends while the page can't reach
  bunki-core isn't sent; the page says it wasn't sent and keeps the text.
- **R25.** When niwa refuses a start or a message, the page shows, next to the
  box the person used, a sentence bunki keeps for that refusal reason, and
  niwa's own explanation as plain text beneath it. The box keeps what the
  person typed and their choices. bunki chooses the sentence by niwa's
  reason word alone and never by niwa's wording. Each reason word niwa
  v0.49.0 documents for `niwa dispatch` and `niwa retask` refusals has its
  own sentence; the design lists them. Any other reason word gets "niwa
  refused this request (reason: `<word>`)." followed by niwa's explanation.
  For `copy-left`, `copy-started` and `copy-kept` the sentence says bunki
  can't tell whether the message arrived and to look at the conversation
  before sending it again, and niwa's explanation isn't shown: it tells a
  person to remove, stop or wake a session, which can be the very session the
  message went to. For `wake-unconfirmed` and `woke-with-drift` the sentence
  says the message may have arrived and to look at the conversation before
  sending it again. For `session-unplaced` it says that niwa found another
  session beside this one, that the message may have arrived or may still
  arrive, and to look at the sessions before sending it again. For
  `stop-failed` and `settle-timeout` it says the message wasn't sent and the
  session may be stopped, and for `stray-session` that the message wasn't sent.
  niwa's explanation is shown for these six. When a text that may have arrived
  is sent again and refused, the page keeps saying so above the new refusal.
- **R26.** When niwa isn't found, or the installed niwa is older than
  v0.49.0, the task list and conversations work as the read-only page's do,
  starting and sending are disabled, and the page says which: "bunki can't
  find niwa." or "bunki needs niwa v0.49.0 or later." bunki decides niwa's
  version from niwa's machine-readable output, never from the text of `niwa
  version`. Changed by tsukumogami/bunki#370: bunki needs v0.71.0, which no
  machine-readable output tells from the versions before it, so bunki now
  compares the number `niwa --version` prints. Both sentences now
  give the command that installs niwa, and the second names v0.71.0.
- **R26a.** When niwa, asked to start a task or deliver a message, exits
  without a document, prints one bunki can't read, or doesn't finish within
  the time limit the design sets for that command, the page says "bunki
  couldn't read niwa's answer. Check the task list before trying again." and
  keeps the text. bunki doesn't retry a start on its own. A held message
  stays held and is tried again under R17.

**The app's files and the installed tools**

- **R27.** bunki keeps the files it writes (such as held messages) in one
  per-user directory, and nowhere else. The directory and its files are
  readable and writable by their owner only. Where that directory is
  follows the unsigned desktop package feature's design; this feature reads
  it from one place in bunki, so adopting that design's answer changes
  nothing else. Tests can name the directory at start.
- **R28.** When bunki itself was started from a desktop launcher with a
  minimal environment rather than from a terminal, it still finds niwa, and
  the tasks it starts find `claude`, `koto`, shirabe and the person's other
  tools just as a task started by `niwa dispatch` from the person's terminal
  would. How bunki finds them follows the unsigned desktop package feature's
  design; this feature takes the resulting search path from one place in
  bunki and passes it to the tasks it starts.

### Non-functional

- **R29. Changes only on request.** Opening the page, selecting a task,
  reading a conversation and every refresh change nothing on the machine.
  bunki changes something only when the person starts a task, sends,
  withdraws or holds a message, or when it delivers a held message (R17).
  It runs `niwa` with only these commands: `sessions --json` (with or
  without a target), `workspace list --json`, `dispatch` and `retask`. The
  only other program it may run is whatever the desktop package feature's
  design names for finding tools under R28, at most once per bunki start.
  Besides
  niwa's output it reads only session records, the harness's state for the
  marks, and the installed shirabe plugin's skill list. The only files it
  writes are in its own directory (R27). It writes nothing under the
  harness's home directory, its settings or plugin registry, or any niwa
  workspace or instance, attaches no hook, and holds no permission request.
  The build enforces these rules, as it enforces the read-only page's today,
  with each guard self-tested.
- **R30. Only the person's page can act.** A request that starts a task or
  sends, holds or withdraws a message is refused unless it carries a
  credential bunki creates when it starts and gives only to the page it
  serves, and comes from that page's origin. The credential changes each
  time bunki starts. Another web page open in the same browser, and another
  user on the same machine who can reach the loopback port, can't start a
  task or send a message. The read-only page's Host and Origin checks stay
  on every request.
- **R31. niwa's contract only.** Everything bunki learns from niwa it reads
  from niwa's machine-readable output: it branches on the document's schema
  and on reason words, ignores fields it doesn't know, and never matches on
  human-readable text.
- **R32. Promptness.** With 20 listed tasks: a started task appears in the
  list within 5 seconds of niwa reporting it; a new conversation item
  appears within 10 seconds of the session recording it; a task's mark
  changes within 10 seconds of the session's state changing; a held message
  is delivered within 15 seconds of the first moment niwa would accept it.
- **R33. Platforms.** Everything above works on macOS and on Ubuntu 24.04,
  with niwa v0.49.0 or later and the koto and shirabe the person has
  installed. The automated tests pass on both; the walks are done on Linux
  for this feature, and on macOS once the app is packaged.

### Later feature: making a workspace from the page

These requirements are this PRD's contract for the later workspace-making
feature. This feature doesn't build them.

- **R34.** The new-task box offers "Make a workspace". It asks for a
  workspace name and one or more repositories, each given as niwa accepts
  one, and makes the workspace through `niwa workspace make`. R29's list of
  niwa commands grows by `workspace make --json` and
  `workspace retry --json` for this feature, and by nothing else.
- **R35.** While the workspace is being made, the page shows each step niwa
  reports and, once niwa lists the repositories, each repository with its
  own state: waiting, cloning, cloned or failed. A failed clone shows a
  sentence bunki keeps for niwa's clone reason (cannot be reached, network
  problem, other) and niwa's explanation as plain text.
- **R36.** A failed repository can be retried on its own, through
  `niwa workspace retry`, without cloning the others again. Retrying shows
  the same per-repository progress.
- **R37.** When the workspace is made (with every repository cloned, or with
  some left failed after the person stops retrying), the page returns to the
  new-task box with the new workspace chosen.
- **R38.** When niwa refuses the make, the page shows the refusal under R25
  and keeps the name and repositories as typed.
- **R39.** If bunki or the page closes while a workspace is being made,
  reopening the page never shows that workspace as fully made unless niwa
  reports every repository cloned; a workspace left with repositories not
  cloned offers their retry.
- **R40.** The person can see, before making it, the folder the new
  workspace will be created in.

### Later feature: the permission card

These requirements are this PRD's contract for the later permission-card
feature. This feature doesn't build them.

- **R41.** When a task the page can see stops on a permission request, the
  task is marked as waiting on the person in the list (standing out under
  R12), and its conversation shows a card naming the tool and what it asks
  to do.
- **R42.** The card offers "Allow once" and "Deny". Either answer closes the
  card, and the session carries on: with the call run after "Allow once",
  without it after "Deny". There is no "Allow always".
- **R43.** When the person sends a message while a card is open, the page
  first says that sending will decline the pending request. Sending anyway
  delivers the message and closes the card as declined. Choosing "Send when
  the turn ends" holds the message and leaves the card open.
- **R44.** A task waiting on a toolkit question (a question dialog the
  session raised), or on a permission request raised while bunki wasn't
  running, is marked as waiting on the person, and its conversation shows a
  notice saying where to answer it. The page doesn't answer it.
- **R45.** A card for a request that has already been answered elsewhere,
  or whose session has moved on, closes and says so; it never sends an
  answer to a request that's no longer waiting.
- **R46.** The permission card raises no desktop notification. The mark in
  the list is the only signal.
- **R47.** The permission card keeps R29 to R31: it uses only released
  niwa and harness surfaces, and an answer reaches only the request it was
  shown for.

## Acceptance Criteria

"Fake niwa" below is a test program placed first on the path that prints
recorded niwa documents; "fixture record" is a harness record file the test
creates. The walks marked **(walk)** are done by a person on a real machine
with niwa v0.49.0 installed and two niwa workspaces, with the harness's own
interface closed, on Linux; each is the check for one of the feature's
evidence lines. They depend on tsukumogami/bunki#10 being fixed. "The
session acts on a message" in a walk means: the message asks the session to
answer with a word chosen for the walk (for example "Reply with the word
heron."), and the session's next closing message contains that word.

**Walks**

- [ ] **(walk)** Open the page, type one sentence, see both workspaces
      offered, pick the second and start. The task appears in the list
      within 5 seconds of niwa reporting it, and its first conversation
      items appear within 10 seconds of being recorded, without reloading
      the page. (R1, R2, R4, R5, R7, R32)
- [ ] **(walk)** Start a second task with the run-as choice set to a shirabe
      skill. The session's record shows the skill invoked in its first turn,
      before any other tool call, and the page shows the request as
      `/<skill> <text>`. (R3, R4)
- [ ] **(walk)** With one task open and another ending its turn, the other is
      marked Your turn in the list within 10 seconds, without being opened.
      Open it, reply, and see the reply in its conversation as a prompt and
      the session act on it. (R8, R9, R10, R12, R14)
- [ ] **(walk)** Mid-turn, send a message with "Interrupt and send": the turn
      stops and the session acts on the message. Mid-turn again,
      send one with "Send when the turn ends": it shows as waiting to be sent;
      after the turn ends it is delivered within 15 seconds without any
      action, shows as a sent prompt, and the session acts on it. (R15, R16,
      R17, R8, R32)
- [ ] **(walk)** Start a lead with `niwa dispatch` from a terminal, outside
      the page. It appears in the list. At its turn's end, send it a message
      from the page and see the lead act on it. (R21, R14)
- [ ] **(walk)** Stop the bunki-core process with the page open. The page
      shows "Lost connection to bunki." and no task is marked Working. Restart
      it; send a message niwa refuses (for example to a task niwa holds for a
      person); the page shows the refusal's sentence and niwa's explanation,
      and the typed text is still in the box. (R23, R25)

**Starting a task**

- [ ] With an empty or whitespace-only request the start control is
      disabled. (R1)
- [ ] With a fake niwa listing four workspaces, two `ok` rows naming the same
      folder, one other `ok` row and one `root-missing` row, the choice offers
      two entries, the first carrying both names. With only non-`ok` rows,
      the box says "niwa has no workspace on this machine yet." and start
      is disabled. (R2)
- [ ] With a fixture harness home holding an installed shirabe plugin with
      skills `work-on` and `design`, the choice reads "Plain request",
      `shirabe:design`, `shirabe:work-on`, with "Plain request" selected.
      With no shirabe plugin in the fixture, "Plain request" is the only
      entry. (R3)
- [ ] Starting a plain request records a niwa call that dispatches
      interactively, detached, with machine-readable output, in the chosen
      workspace, with the typed text as the prompt unchanged. Starting
      "fix the login redirect" as `shirabe:work-on` records a prompt whose
      first line is `/shirabe:work-on fix the login redirect`. (R4)
- [ ] With a fake niwa that takes 3 seconds to answer, the box shows
      "Starting…" with the fields uneditable and the start control disabled;
      clicking it again records no second niwa call; when the dispatch
      document arrives, the task is listed and selected and the box is
      empty. (R5)
- [ ] With a fake niwa that refuses with reason `not-in-workspace`, the box
      shows bunki's sentence for that reason and niwa's detail as plain
      text, and keeps the text, the workspace and the run-as choice, all
      editable. (R6, R25)

**Following, marks**

- [ ] With a fixture record that gains a closing message while the task is
      selected, the message appears without reloading. (R7)
- [ ] A message sent from the page is shown in the conversation as a
      person's prompt once the session records it. (R8)
- [ ] With fixtures for a session mid-turn, one that has ended its turn, one
      that ended its turn while a subagent still runs, one waiting on a
      permission request, one waiting on a question dialog, and one stopped,
      the marks are Working, Your turn, Working, not Your turn, not Your
      turn, and Not running. Selecting each task shows the same mark in its
      conversation header. (R9, R10)
- [ ] When the session state source can't be read, the task is marked
      Unknown. When the latest reading of a task that was Working fails, the
      task is marked Unknown on that refresh, not Working. (R11)
- [ ] Each of the four marks renders its text label; the Your turn entry
      carries a cue (class or icon) that entries with the other three marks
      don't. (R12)

**Replying and messaging**

- [ ] With an empty message the send control is disabled. (R13)
- [ ] Sending to a task marked Your turn, Not running or Unknown records one
      `niwa retask` call without `--interrupt`. When the fake niwa answers
      `busy` to that call, the message shows as held with the "still
      working" note and no failure. (R14)
- [ ] For a Working task the box offers "Interrupt and send" and "Send when
      the turn ends", the latter selected; "Interrupt and send" records a
      `niwa retask --interrupt` call. (R15)
- [ ] A held message shows as waiting with a withdraw control; withdrawing
      puts its text back in the box and records no niwa call. Sending a
      second held message produces one held message holding both texts
      separated by a blank line. (R16)
- [ ] With a fake niwa that answers `busy` twice and then accepts, for a
      task whose mark stays Working, a held message is sent on the third
      attempt, no failure is shown, and the held marker goes away. The
      recorded attempts are at least 5 seconds apart and at most 10. (R17)
- [ ] Holding a message, stopping bunki-core and starting it again shows the
      message still held, and it's delivered once the fake niwa accepts. The
      held message is in a file inside bunki's own directory. With that file
      made unreadable before the restart, the page says "bunki couldn't read
      its held messages." and the file's bytes are unchanged. (R18, R27)
- [ ] With a fake niwa that refuses a held message with `held-for-person`,
      the hold ends, the refusal shows, and the text is back in the box. A
      held message whose task is removed from the fake niwa's listing stays
      shown as held under the task's name until the fake niwa accepts it.
      (R19)
- [ ] With a fake niwa whose retask document lists one declined call
      labelled `waiting` and one labelled `cut`, the page names both tools,
      one as waiting for approval and one as cut off while running. A
      document with no declined calls shows no notice. (R20)
- [ ] Messages to tasks the fake niwa lists as started interactive and as
      started auto, from inside and outside bunki, each record one retask
      call. With a fake niwa that answers `unknown-target` for a listed
      task, the message box is disabled with that reason's sentence. (R21)
- [ ] Text "/compact", "  /clear now" isn't sent, and the page says why;
      "please don't /compact yet" is sent. (R22)

**When something goes wrong**

- [ ] With the core stopped, the page shows "Lost connection to bunki.", all
      marks read Unknown, and typed text stays. After the core comes back
      the line goes away and a task the fake source shows mid-turn reads
      Working again. (R23)
- [ ] With the core stopped, sending a message or starting a task shows that
      it wasn't sent and keeps the text and choices. (R24)
- [ ] Two fake niwa refusals with the same reason word and different detail
      text produce the same bunki sentence; a refusal whose detail text
      contains another reason's wording still gets its own reason's sentence.
      A refusal with the reason word `made-up-reason` shows "niwa refused
      this request (reason: `made-up-reason`)." and the detail. Every reason
      word the design lists has a sentence test. (R25, R31)
- [ ] A fake niwa that exits 0 with no output, one that prints a document
      with an unknown schema, and one that never exits within the design's
      time limit each leave the page saying "bunki couldn't read niwa's
      answer. Check the task list before trying again." with the text kept,
      and no second dispatch call is recorded. (R26a)
- [ ] With no niwa on the path, the page says "bunki can't find niwa." With
      a fake niwa that behaves as v0.48.2, it says "bunki needs niwa v0.49.0
      or later." In both, start and send are disabled. A fake niwa whose
      `niwa version` text claims a newer version but whose machine-readable
      output is v0.48.2's still gets the second message. (R26, as first
      written; the version is now read from `niwa --version`)

**Files, tools, guarantees**

- [ ] With bunki started on a named test directory, every file it writes
      during a start, a send, a hold, a withdraw and a delivery is inside
      that directory; the directory is mode 0700 and its files 0600. The
      directory's default location is checked by the desktop package
      feature's criteria. (R27)
- [ ] With bunki's tool search path set (through its one lookup) to a
      directory holding a stub `niwa`, `claude` and `koto`, and PATH set to
      the system directories only, bunki runs that `niwa`, and the recorded
      dispatch call puts that directory first on the task's search path.
      How the path is found from a launcher is checked by the desktop
      package feature's criteria. (R28)
- [ ] With the sentinel's harness home and workspace fixtures, opening the
      page, selecting tasks and 10 refreshes change no file anywhere and run
      no program but `niwa sessions --json` and `niwa workspace list --json`
      (and any R28 lookup once at start). Starting a task, sending, holding,
      withdrawing and delivering a held message change files only in
      bunki's directory and run only `niwa dispatch` and `niwa retask`. The
      guards fail on a planted write outside bunki's directory and on a
      planted program start. (R29)
- [ ] A start or send request without the credential, with a credential from
      an earlier bunki start, with a foreign Origin, or with no Origin, is
      refused and starts nothing; the same request from the served page
      succeeds. (R30)
- [ ] A fake niwa document with an extra unknown field is read as if the
      field weren't there. (R31)
- [ ] With a fake niwa listing 20 tasks and fixture records, a timed test
      measures each of R32's four intervals and each is within its bound.
      (R32)
- [ ] CI runs every automated criterion above on a Linux runner and a macOS
      runner, and they pass on both. (R33)

**Later features**

The criteria for R34 to R47 are written by the designs of those features;
this feature's acceptance doesn't include them.

## Out of Scope

- **Building the workspace-making flow and the permission card.** Their
  requirements are R34 to R47; designs and code come later.
- **Showing which workflow step a task is on.** A later feature.
- **Packaging the app as an installable desktop program.** A later feature.
  Its design also settles where bunki keeps its files and how it finds the
  installed tools; R27 and R28 keep both behind one place in bunki so this
  feature adopts that answer without other changes.
- **Answering a toolkit question in the page.** A task waiting on one is
  handed off (R44).
- **Desktop notifications.** A waiting task is marked in the list and
  nowhere else.
- **Buttons that switch a task between running with the person and running
  on its own.** Stepping in means opening a running task and sending it a
  message.
- **Starting a lead from the page, "Allow always", and a per-task record of
  where each wait was answered.**
- **Stopping a task and cleaning up its workspace instance.**
- **Tasks on another machine,** and serving the page to one.
- **Resuming a task niwa can no longer send a follow-up to.** The page says
  it can't take messages (R21).
- **Anything that needs an unreleased niwa, koto, shirabe or harness
  release.**
- **Fixing tsukumogami/bunki#10.** It's separate work this feature depends
  on.

## Decisions and Trade-offs

<!-- decision:start id="marks-source" status="confirmed" -->
### Decision: What the marks rest on

**Question:** niwa v0.49.0's machine-readable session listing doesn't say
whether a session is mid-turn. What decides a task's mark?

**Choice:** The marks describe the session's state as the harness reports it,
and whether a message is actually delivered is always decided by niwa's
follow-up result. Where bunki can't tell, the mark is Unknown, never
Working (R11). Which harness surface bunki reads is the design's to settle,
within R29.

**Evidence:** In recorded turns on a working machine, the harness's
turn-end line never appeared mid-turn, but it is absent after interrupts,
stops and crashes, and a session waiting on a permission prompt looks like a
running tool call in the record. Some sessions the harness called busy had
already written a turn end, with subagents still running, and
niwa's follow-up refuses exactly those as busy.

**Alternatives considered:**
- Marks from niwa's listing alone: it has no turn state at v0.49.0, so the
  page couldn't mark Your turn at all, and the first user story fails.
- Waiting for niwa to add turn state to its listing: needs an unreleased
  niwa.
- Marks from the harness record's last reply alone: roughly one turn in a few
  hundred carries on after a reply that looks final, and permission waits would
  read as working.

**Consequences:** The marks depend on harness surfaces that aren't a
documented contract, so a harness update can turn marks Unknown until bunki
is updated. Sending never depends on the mark being right.
<!-- decision:end -->

<!-- decision:start id="held-messages" status="confirmed" -->
### Decision: Holding a message until the turn ends

**Question:** niwa refuses a follow-up to a busy session and doesn't queue
it. Who holds a "send when the turn ends" message, and what happens to it if
bunki closes first?

**Choice:** bunki holds it, in a file in its own directory, so it survives a
restart (R18), and delivers it through niwa when niwa stops answering busy
(R17). One held message per task; later text is added to it (R16).

**Alternatives considered:**
- Hold it only in memory: a held message would vanish silently if bunki
  closed, which the brief rules out by keeping what the person typed.
- Hold it in the page: closing the browser tab would lose it, and it would
  only be delivered while the page is open.
- A queue of separate held messages: the session would wake for each in
  turn, and the person couldn't easily see what it will get next.

**Consequences:** bunki now writes files, so its read-only guarantee is
restated as R29. A held message to a session that never ends its turn
(stopped and never woken) is delivered once niwa accepts it, since niwa
wakes a stopped session.
<!-- decision:end -->

<!-- decision:start id="send-default" status="confirmed" -->
### Decision: The default when messaging a working task

**Question:** Which send choice is pre-selected for a Working task?

**Choice:** "Send when the turn ends". Interrupting cuts off whatever the
session is running, which can leave a half-made change, so it takes a
deliberate choice.

**Alternatives considered:**
- "Interrupt and send" as the default: faster for corrections but makes a
  destructive act the easy one.
- No default, forcing a choice each time: adds a step to every message.

**Consequences:** A person correcting a task heading the wrong way picks the
interrupt choice explicitly.
<!-- decision:end -->

<!-- decision:start id="write-guard" status="confirmed" -->
### Decision: Guarding the routes that act

**Question:** The read-only page accepted any local request with the right
Host and no foreign Origin. Is that enough once a request can start an
agent?

**Choice:** No. Requests that act require proof they come from the page bunki
served to the person who started it (R30). The read-only design deferred a
per-start credential to remote access; starting tasks brings it forward.

**Alternatives considered:**
- Keep the Host and Origin check only: a request with no Origin passes, and
  any local user can reach the loopback port, so another account could start
  an agent as the person.

**Consequences:** How the page gets and presents the credential is the
design's.
<!-- decision:end -->

<!-- decision:start id="interactive-only" status="confirmed" -->
### Decision: How tasks are started

**Question:** Should bunki start tasks some other way than niwa, or in auto
mode?

**Choice:** Every task bunki starts is started through niwa, detached and
interactive, and every reply goes through niwa's follow-up. This keeps one
record of every task in niwa, makes bunki's tasks indistinguishable from
ones started in a terminal, and lets a lead started elsewhere be talked to
the same way.

**Alternatives considered:**
- Running the harness directly: bunki would own a second launch path and
  record, and niwa couldn't list or follow up on the task.

**Consequences:** Every refusal the person sees is niwa's, explained by
reason word (R25).
<!-- decision:end -->

<!-- decision:start id="permission-message" status="confirmed" -->
### Decision: A message sent while a permission request waits

**Question:** niwa's follow-up declines any pending permission request before
delivering a message. Should the later card close as declined, or stay open,
when the person sends a message?

**Choice:** Both, by the person's choice: sending now declines the request
and closes the card, after the page says so; holding the message until the
turn ends leaves the card open (R43). For this feature, the page reports any
declined call after sending (R20).

**Alternatives considered:**
- Always decline: the person might not realise a reply cancels a pending
  command.
- Never send while a request waits: the person couldn't redirect a task stuck
  on a request they don't want to answer.
<!-- decision:end -->

## Known Limitations

- The marks read harness surfaces that aren't a documented contract. A
  harness update can turn marks Unknown until bunki is updated. Delivery
  doesn't depend on them.
- A task stopped on a permission request reads Working (or Unknown) in this
  feature, never Your turn. Telling it apart is the permission card's work.
- A reply to a session waiting on a permission request or question cancels
  that request; this feature reports it after the fact (R20).
- niwa's follow-up wakes even an idle session by stopping and resuming it, so
  a reply restarts the session's process. The conversation carries on in the
  same session.
- Starting a task provisions a niwa instance first, which can take a while;
  the page shows only "Starting…" for that time, since niwa reports no
  progress for it.
- Sessions not started with `niwa dispatch` can be listed but can't take
  messages.
- Two pages open on the same bunki at once see the same held messages,
  since bunki holds them; when both change one, the later change wins. Two
  pages can each start a task, and each start is its own task.
