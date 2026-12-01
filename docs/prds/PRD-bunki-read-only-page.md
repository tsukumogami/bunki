---
schema: prd/v1
status: Draft
problem: |
  A developer who dispatches several agent sessions through niwa has no single
  place to see what each task was asked to do and what it has done since. They
  have to remember which instance holds which task and read that session's raw
  harness record, which mixes the conversation with tool payloads and
  bookkeeping. bunki has no code yet, so nothing it plans to do (start tasks,
  follow them live, answer them) can happen until it can show a person their
  tasks and what each one did.
goals: |
  A developer starts bunki on their own machine, opens the page it serves, and
  reads any of their niwa-dispatched tasks as a short, ordered conversation:
  the request, one line per stretch of tool work, and each turn's closing
  message. Looking never changes anything, new tasks show up on their own, and
  the page is laid out as the first part of the bunki window later features
  fill in.
upstream: docs/briefs/BRIEF-bunki-read-only-page.md
---

# PRD: bunki read-only page

## Status

Draft

## Problem Statement

Developers who use niwa to dispatch agent sessions tend to run several at once.
Each session works in its own niwa instance, with its own clone, branch and
harness record. That isolation is the point, but it leaves the developer with no
single place to look. To answer "what is that task doing?" they recall which
instance belongs to which task, find the session there and read its raw record,
which interleaves the conversation with tool inputs, tool outputs and harness
bookkeeping. The cost grows with the number of tasks and with how long they run:
four tasks started in the morning can't be checked at a glance in the afternoon.

bunki is meant to be the place where a person starts agent tasks and follows each
one through. Its repository holds no code yet. Starting tasks, live progress,
answering a session's questions and remote access all depend on a core that can
find a person's tasks and read what each one did, and on a window that shows it.
This feature builds that first slice, read-only.

## Goals

- A developer can see every task niwa dispatched for them, by name, in one place,
  without knowing which instance or terminal holds it.
- A developer can read one task's conversation in the order the session recorded
  it, condensed to what a person needs: what was asked, what kind of tool work
  happened, and what the agent said at the end of each turn.
- Looking is safe: bunki never changes a session, its configuration, the agent
  harness's configuration or any niwa instance, so the page can stay open beside
  running work.
- A task started after the page opened appears without the developer restarting
  anything.
- The page is the first slice of the bunki window, so later features add regions
  to it rather than replacing it.

## User Stories

- As a developer who dispatched several tasks through niwa before a break, I want
  to go down a list of task names and read each one's latest closing message, so
  that I know within a minute which tasks finished, which are still working and
  which stopped on a problem.
- As a developer who just dispatched a new task from a terminal while the page is
  open, I want it to show up in the list under the name niwa gave it, so that I can
  open it and watch its first tool work appear.
- As a reviewer about to read a pull request an agent task opened, I want to read
  that task's whole conversation top to bottom with tool work collapsed to one line
  per burst, so that I can see where the agent changed course without wading
  through every file read and command output.

## Requirements

### Functional

**Starting and serving**

- **R1.** bunki ships a core program the developer starts from a terminal on their
  own machine. On start it prints the address of the page it serves.
- **R2.** The core serves the page and its data only on the loopback interface. It
  doesn't accept connections from other machines.
- **R3.** The developer can choose the port the core listens on. When the chosen
  port is taken, the core exits with a message naming the port instead of picking
  another one silently.

**Task list**

- **R4.** The task list shows one entry per agent session niwa has a session record
  for, across the niwa workspaces the core reads (R6).
- **R5.** Each entry shows the session's display name as niwa records it. When a
  session has no display name, the entry shows its instance name, and when that
  is missing too, a shortened session id.
- **R6.** By default the core reads every workspace niwa has registered. The
  developer can limit the core to one or more named workspace roots at start.
- **R7.** The list is ordered newest first by the time niwa recorded the session.
- **R8.** The core gets the session list from niwa's own machine-readable session
  listing when the installed niwa offers it. When it doesn't (niwa v0.45.0 and
  earlier don't), the core reads niwa's session record files from the workspace
  roots the developer named at start (R6), and says on start that it is using
  that fallback. Given the same workspace roots, both paths produce the same
  entries.
- **R9.** When the session list can't be read at all (niwa missing, a refusal, an
  unreadable workspace), the page says what failed in the list region instead of
  showing an empty list. A workspace that can't be read doesn't hide the others.

**Conversation view**

- **R10.** Selecting a task shows its conversation in the middle region, under a
  header holding the task's name.
- **R11.** The conversation shows, in the order the session's record holds them:
  each prompt the person sent (the first one marked as the request), one line per
  burst of tool activity, and the last assistant message of each turn.
- **R12.** A burst is a run of one or more tool calls with no assistant text between
  them. A burst's line names how many tool calls it holds and which tools, in
  order of first use, without showing tool inputs or outputs.
- **R13.** A turn runs from a person's prompt to the next one, or to the end of the
  record. Its last assistant message is the last assistant text in it. Assistant
  text that isn't the last in its turn isn't shown, and a turn with no assistant
  text shows no closing message.
- **R14.** Record entries that aren't a person's prompt, an assistant message or a
  tool result are left out. A record line counts as a person's prompt only when
  the harness marks it as typed or queued by a person. Left out, even though some
  are recorded the same way prompts are: harness bookkeeping lines, attachments,
  injected reminders, task notifications, messages from other sessions, slash
  command wrappers and their output, compaction summaries, assistant thinking,
  and work done inside subagents.
- **R15.** A task whose record doesn't exist yet, or holds no prompt yet, shows its
  header and a line saying nothing has been recorded yet, not an error.
- **R16.** A record line that can't be parsed, including a last line still being
  written, is skipped; the rest of the conversation still shows.

**Refresh**

- **R17.** The page refreshes the task list and the open conversation on its own at
  a fixed interval of no more than 5 seconds, and offers a control that refreshes
  both at once.
- **R18.** A refresh keeps the selected task selected and keeps the reading
  position in the conversation when the conversation hasn't changed. A task keeps
  its identity across refreshes even when niwa resumes its session under a new
  session id.

**Layout**

- **R19.** The page has a list region on the left and a conversation region in the
  middle. The right-hand context region is absent or empty.
- **R20.** The page contains no control for starting a task, writing to a session,
  stepping in, answering a permission request or question, or showing a waiting
  state.

### Non-functional

- **R21. Read-only.** The core writes no file outside its own temporary space. In
  particular it writes nothing to the agent harness's settings, its plugin
  registry, anything under the harness's home directory, any session's hooks, or
  any niwa instance or workspace. It opens session records for reading only,
  sends no input to any session and registers no hook.
- **R22. One record per task.** For a task's conversation the core reads only that
  session's own harness record. It reads nothing else under the harness's home
  directory.
- **R23. Replaceable readers.** Reading niwa's session list and reading a harness
  record each sit behind one module with one interface, so the fallback in R8 can
  be deleted, and the record reader replaced by a later event log, without
  changing the page or the data the page receives.
- **R24. Stable page data.** The page gets the task list and a conversation as JSON
  documents with a declared shape. A later live-update stream carries the same
  shapes.
- **R25. Responsiveness.** On a developer laptop, the core answers a task-list
  request for 100 sessions within 1 second, and a conversation request for a
  20 MB record within 2 seconds.
- **R26. Build of record.** The core and the page build and test in the
  repository's hosted CI on every pull request.

## Acceptance Criteria

- [ ] Starting the core prints a `http://127.0.0.1:<port>/` address, and opening it
      in a browser shows the page. (R1)
- [ ] A connection to the core's port from another machine's address is refused;
      the listening socket is bound to a loopback address only. (R2)
- [ ] Starting the core with a port that another process holds exits non-zero with
      a message naming that port. (R3)
- [ ] With three dispatched sessions recorded across two registered workspaces, the
      list shows three entries, newest first. (R4, R6, R7)
- [ ] Starting the core limited to one workspace root lists only that workspace's
      sessions. (R6)
- [ ] An entry for a session with a display name shows it; a session without one
      shows its instance name; a session without either shows a shortened session
      id. (R5)
- [ ] Against a niwa that has the session listing, the core uses it; against niwa
      v0.45.0, the core prints that it is using the record-file fallback. Given the
      same workspace roots and records, both produce the same entries. (R8)
- [ ] A fixture where a session record's session id changes between two refreshes
      while its dispatch id stays the same keeps that task selected. (R18)
- [ ] With niwa absent from the path, the list region shows a message naming the
      failure instead of an empty list. With one of two workspaces unreadable, the
      other workspace's sessions still show, along with a message about the
      unreadable one. (R9)
- [ ] Selecting a task shows its name in the conversation header. (R10)
- [ ] For a fixture record with two prompts, a turn of text then three tool calls
      then text, and a second turn of two tool calls then text, the view shows: the
      request, one tool line naming 3 calls, the first turn's last text, the second
      prompt, one tool line naming 2 calls, the second turn's last text, in that
      order. (R11, R12, R13)
- [ ] A burst line names the tool count and the tools in order of first use, and
      shows no tool input or output text. (R12)
- [ ] In a turn with two assistant texts separated by a tool call, only the second
      text shows as the closing message, and the tool call shows as its own
      burst line. (R12, R13)
- [ ] Fixture lines for harness bookkeeping, attachments, injected reminders, task
      notifications, messages from other sessions, slash command wrappers and their
      output, compaction summaries, thinking blocks and subagent work don't appear
      in the view, and none of them starts a new turn. (R14)
- [ ] In a fixture where one assistant message is recorded across several lines
      (thinking, then text, then a tool call), the text before the tool call isn't
      shown as a closing message and the tool call joins the following burst.
      (R12, R13)
- [ ] A session with no record file, and one whose record holds no prompt, each
      show the header and a "nothing recorded yet" line. (R15)
- [ ] A record whose last line is truncated mid-object, or which holds one
      malformed line in the middle, shows every other entry. (R16)
- [ ] With the page open, a session dispatched through niwa appears in the list
      within 10 seconds without any action, and immediately after using the
      refresh control. (R17)
- [ ] After a refresh with no new record lines, the selected task and the scroll
      position are unchanged. (R18)
- [ ] The page shows a list region on the left and a conversation region in the
      middle, and nothing in a right-hand region. (R19)
- [ ] The page has no text input, no button that starts a task, and no control
      that sends anything to a session. (R20)
- [ ] With the core running through a full session list read and three
      conversation reads, a file-system snapshot of the harness home directory,
      every niwa workspace read and every instance shows no file created, changed
      or removed. (R21, R22)
- [ ] The core's source has one module that reads niwa's session list and one that
      reads harness records; no other module reads either source. (R23)
- [ ] The task-list and conversation responses validate against the schemas the
      repository declares for them. (R24)
- [ ] A benchmark fixture of 100 sessions lists within 1 second, and a 20 MB record
      returns its conversation within 2 seconds, on the CI runner. (R25)
- [ ] The repository's CI runs the core's and the page's builds and tests on a pull
      request. (R26)

## Out of Scope

- **Starting a task from bunki** (the New task bar). Tasks are started through niwa
  for now; starting them from the window is a later feature.
- **Writing to a session** (the composer, a step-in control). This page is
  read-only.
- **Answering permission requests or questions** (cards and a waiting strip). That
  needs a hook endpoint that holds and answers requests, which is later work.
- **Live updates pushed to the page.** The page polls; an event stream that pushes
  changes over the same shapes comes later.
- **The right-hand context region**, such as a task's workflow step.
- **Remote access.** The core serves loopback only; serving the page to another
  machine, and how a remote page may connect, is later work.
- **The desktop shell.** The page runs in a browser; the Electron shell comes later.
- **Grouping, filtering or searching the task list.**
- **Sessions not dispatched through niwa.** A harness session started by hand has
  no niwa session record and isn't listed.
- **Codex sessions' conversations.** niwa can dispatch Codex sessions; they are
  listed by name, but reading their record is later work.

## Decisions and Trade-offs

<!-- decision:start id="which-sessions" status="confirmed" -->
### Decision: Which sessions count as the developer's tasks

**Question:** When several niwa workspaces exist on one machine, which sessions does
the list show?

**Choice:** Every session niwa has a record for, across every registered workspace,
with a start option to limit the core to named workspace roots.

**Alternatives considered:**
- Only the workspace the core was started in: hides tasks the developer dispatched
  elsewhere, which is the problem the page exists to solve.
- Only sessions still running: the reviewer story needs finished tasks.

**Assumptions:**
- niwa's session listing covers every registered workspace by default.

**Consequences:** The fallback reader (R8) can't see the registry the way niwa can,
so it reads only the roots the developer names.
<!-- decision:end -->

<!-- decision:start id="refresh-shape" status="confirmed" -->
### Decision: How the page refreshes

**Question:** Does the page refresh on its own, by hand, or both?

**Choice:** Both: it polls at a fixed interval of no more than 5 seconds and offers
a refresh control. The core re-reads its sources on each request.

**Alternatives considered:**
- Manual refresh only: the "watching a new task" story would need constant clicks.
- A pushed event stream now: that's the live-updates feature, which needs a change
  source this slice doesn't have; polling over the same JSON shapes lets it replace
  polling later without changing the page's data.

**Assumptions:**
- Re-reading a few hundred session records and one transcript every few seconds is
  cheap on a developer machine (R25 bounds it).

**Consequences:** Up to one interval of delay before a new task or line appears.
<!-- decision:end -->

<!-- decision:start id="follow-up-prompts" status="confirmed" -->
### Decision: Showing prompts after the first

**Question:** The framing names the first prompt as the request; are later prompts
shown?

**Choice:** Yes. Every prompt the person sent is shown, the first marked as the
request, because each prompt starts the turn whose closing message follows.

**Alternatives considered:**
- Only the first prompt: later turns' closing messages would appear with no
  question above them.

**Assumptions:**
- A follow-up given to a task through niwa is recorded as a prompt in the same
  record.

**Consequences:** Turns are delimited by prompts, which R13 relies on.
<!-- decision:end -->

<!-- decision:start id="what-is-a-prompt" status="confirmed" -->
### Decision: What counts as a person's prompt

**Question:** The harness records several kinds of entries the same way it records
a typed prompt; which of them start a turn?

**Choice:** Only entries the harness marks as typed or queued by a person. Task
notifications, messages from other sessions, reminders, slash command wrappers
and compaction summaries don't.

**Evidence:** In a sampled finished session, 8 of 61 such entries were a person's
prompts; the rest were notifications, reminders, peer messages and command
wrappers.

**Alternatives considered:**
- Every entry of that shape: turns would split on every background notification,
  and closing messages would land under the wrong prompt.
- Counting slash commands as prompts: they're the person's input, but their
  wrapper carries harness markup rather than a request a reader would recognize.

**Assumptions:**
- Records written by older harness versions without the person marker can be
  classified by excluding the known non-prompt shapes.

**Consequences:** A follow-up sent through a slash command doesn't start a turn of
its own in the view.
<!-- decision:end -->

## Known Limitations

- The harness record is an undocumented format. A harness update can change it,
  and the conversation view may then miss or misplace entries until the reader is
  updated. R23 keeps that change in one module.
- Until a niwa release carries the session listing, the developer has to name the
  workspace roots to read.
- Subagent work is kept in separate files beside the session's record. The view
  shows a subagent call as one tool call in a burst and doesn't open those files.
- The harness record's file name is derived from the instance path by a rule that
  can map two paths to one name. The core guards against reading the wrong record
  by checking the session id inside it.
- Polling means a new task or new line can take up to one interval to show.
