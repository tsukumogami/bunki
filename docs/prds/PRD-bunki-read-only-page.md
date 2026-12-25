---
schema: prd/v1
status: Done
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
absorbed:
  - docs/briefs/BRIEF-bunki-read-only-page.md
---

# PRD: bunki read-only page

## Status

Done

Absorbed [BRIEF-bunki-read-only-page](docs/briefs/BRIEF-bunki-read-only-page.md); carried in Absorbed Brief.

## Absorbed Brief

The feature exists because a developer running several niwa-dispatched agent
tasks has nowhere to see them together. Each task lives in its own instance with
its own record, so checking on one means remembering where it runs and reading a
raw record full of tool payloads. With four tasks started in the morning, the
developer either checks too often or stops checking. bunki is meant to be where
tasks are started and followed, and none of it can exist before it can show a
person their tasks. The Problem Statement below states this in full.

The outcome the brief asked for: the developer starts bunki on their own machine,
opens its page, sees their tasks by name, and reads one task's conversation the
way the session recorded it, with tool work condensed to a line per burst and
each turn's last message kept. Looking never sends input, attaches nothing and
changes no setup, and a newly started task appears once the page refreshes. The
page is already the bunki window rather than a throwaway viewer, so the layout is
learned once. The Goals carry this outcome.

The brief followed three people: a developer catching up on several tasks after a
break, the same developer watching a task they just dispatched appear and start
working, and a reviewer reading a finished task top to bottom before reviewing
its pull request. Those are the first three User Stories. Its scope held the
local process, the task list, the conversation view, refresh, the left and middle
regions, and read-only behavior, and pushed out starting tasks, replying,
answering requests, pushed live updates, the context region, remote access, the
desktop shell and list grouping. The Requirements and Out of Scope sections carry
that boundary.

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
  to open each task from a list of names and see its latest closing message and
  when it was written, or that its current turn has no closing message yet, so
  that I can tell which tasks have answered and which are still mid-turn.
- As a developer who just dispatched a new task from a terminal while the page is
  open, I want it to show up in the list under the name niwa gave it, so that I can
  open it and watch its first tool work appear.
- As a reviewer about to read a pull request an agent task opened, I want to read
  that task's whole conversation top to bottom with tool work collapsed to one line
  per burst, so that I can see where the agent changed course without wading
  through every file read and command output.
- As a developer whose installed niwa predates its session listing, I want the
  page to tell me what it needs (the workspace roots to read) instead of showing
  an empty list, so that I can still use it before upgrading niwa.

## Requirements

### Functional

**Starting and serving**

- **R1.** bunki ships a core program the developer starts from a terminal on their
  own machine. On start it prints the address of the page it serves, in the form
  `http://127.0.0.1:<port>/`.
- **R2.** The core listens only on the loopback interface.
- **R3.** The developer can choose the port at start; the printed address uses
  it. When the chosen port is taken, the core exits non-zero with a message naming
  the port instead of picking another one.
- **R4.** The core answers 403 to a request whose Host header doesn't name the
  loopback address and port it printed, and to a data request carrying an Origin
  header other than that address. This keeps other web pages open in the same
  browser from reading conversations.

**Task list**

- **R5.** The task list shows one entry per task (R12) that niwa has a session
  record for, across the workspaces the core reads (R7). When several session
  records share a dispatch id, the entry uses the most recently created one.
- **R6.** Each entry shows the session's display name as niwa records it. When a
  session has no display name, the entry shows its instance name, and when that is
  missing too, the first 8 characters of its session id.
- **R7.** By default the core reads every workspace niwa has registered. The
  developer can limit the core to one or more workspace roots at start. A named
  root that doesn't exist or holds no niwa workspace is reported as unreadable
  under R10.
- **R8.** The list is ordered by the session's creation time as niwa records it,
  newest first. Ties are broken by session id, ascending. Sessions with no
  creation time come last.
- **R9.** The core gets the session list from niwa's own machine-readable session
  listing (`niwa sessions --json`) when the installed niwa offers it, which it
  does when that command prints a session list document. When it doesn't (niwa
  v0.45.0 and earlier don't), the core reads niwa's session record files under
  `<root>/.niwa/sessions/` for each workspace root named at start, and the list
  region says "Reading niwa's session records directly." On the fallback with no
  roots named, the list region says niwa's listing isn't available and names the
  start option for workspace roots. The roots option limits both paths, so with
  the same roots named both produce the same entries.
- **R10.** When the session list can't be read, the list region shows a message
  instead of an empty list. The message names what failed (the niwa command, or
  the workspace root) and the error niwa or the operating system reported. A
  workspace that can't be read doesn't hide the others' sessions.
- **R11.** When the list reads cleanly and holds no sessions, the list region says
  "No tasks yet."
- **R12.** A task's identity is its niwa dispatch id, or its session id when niwa
  recorded no dispatch id. A task keeps that identity across refreshes even when
  niwa resumes it under a new session id.

**Conversation view**

- **R13.** Before any task is selected, the middle region says "Select a task to
  read its conversation." Selecting a task shows its conversation there, under a
  header holding the task's name. If a selected task drops out of the list, its
  conversation stays shown with the line "This task is no longer listed."
- **R14.** The conversation shows, in the order the session's record holds them:
  each prompt the person sent (the first one marked as the request), one line per
  burst of tool activity, and the last assistant message of each turn. Each
  prompt and each closing message shows the time the record gives it, in the
  browser's local time as `YYYY-MM-DD HH:MM`.
- **R15.** A burst is a run of one or more tool calls with no assistant text between
  them. A burst's line reads `<n> tool call: <tools>` for one call and
  `<n> tool calls: <tools>` for more, where `<tools>` names each tool once, in
  order of first use, separated by ", ": for example "5 tool calls: Read, Grep,
  Edit". A call with no tool name is named "unknown". A call that fails counts
  like any other. A subagent call is one call. The line shows no tool input or
  output.

  *2026-12-25: `docs/prds/PRD-window-chat.md` and `docs/designs/DESIGN-window-chat.md`
  replace this line once their steps land. Each call then has a row of its own, or shares
  one with the reads or changes beside it, with the agent's description of a command and
  the file a call read or changed. An agent's call has its own row and opens the agent's
  conversation. A call's input and output are read only for a row a person opens.*
- **R16.** A turn runs from a person's prompt to the next one, or to the end of the
  record. Its closing message is the last assistant text in it; assistant text
  followed by more tool calls in the same turn isn't shown. A turn with no
  assistant text after its last tool call, or with no tool calls and no assistant
  text at all, ends with the line "No closing message yet." Bursts and text
  recorded before the first prompt are shown first, as a turn with no prompt.
- **R17.** A record line counts as a person's prompt only when the harness marks it
  as typed or queued by a person, or, in records that carry no such mark, when it
  is none of the excluded shapes below. Left out of the view, and never starting a
  turn: harness bookkeeping lines, attachments, injected reminders, task
  notifications, messages from other sessions, slash command wrappers and their
  output, compaction summaries, tool results, assistant thinking, and work done
  inside subagents. The repository commits a sample record line for each of these
  shapes, taken from real records with their text replaced, and the tests use
  them.
- **R18.** Prompts and closing messages show as plain text with line breaks kept;
  markup in them is shown, not interpreted. Non-text parts of a prompt (such as an
  image) show as a placeholder naming their kind.
- **R19.** A task whose record doesn't exist yet, or holds no prompt yet, shows its
  header and the line "Nothing recorded yet." The same line shows when the record
  found at the expected place belongs to a different session id. A record that
  exists but can't be opened shows a message naming its path and the error the
  operating system reported.
- **R20.** A record line that can't be parsed, including a last line still being
  written, is skipped; the rest of the conversation still shows.
- **R21.** The core reads Claude Code records only. Selecting a task whose agent
  niwa records as anything else (such as Codex), or doesn't record, shows its
  header and the line "This agent's conversation can't be shown yet."
- **R22.** A task's record is the file
  `~/.claude/projects/<instance path with every non-alphanumeric character
  replaced by "-">/<session id>.jsonl`, each character replaced one for one, using
  the instance path and session id niwa lists for it. For a resumed task, that is
  the session id niwa currently lists.

**Refresh**

- **R23.** The page refreshes the task list and the open conversation every 5
  seconds, and offers a control that refreshes both at once. When the core
  doesn't answer a refresh, the page keeps what it shows and adds the line
  "bunki isn't responding." until a refresh succeeds.
- **R24.** A refresh keeps the selected task selected (by its identity, R12) and
  never moves the reading position; new entries appear below the ones already
  shown.

**Layout**

- **R25.** The page has a list region on the left and a conversation region in the
  middle. The right-hand context region is absent or empty.
- **R26.** The page contains no control for starting a task, writing to a session,
  stepping in, answering a permission request or question, or showing a waiting
  state.

### Non-functional

- **R27. Read-only.** The core writes no files. In particular it writes nothing to the agent harness's settings, its plugin
  registry, anything under the harness's home directory, any session's hooks, or
  any niwa instance or workspace. It opens session records for reading only,
  sends no input to any session and registers no hook. The only program it runs
  is `niwa`.
- **R28. One record per task.** For a task's conversation the core reads only that
  session's own harness record. It reads nothing else under the harness's home
  directory.
- **R29. Replaceable readers.** Reading niwa's session list and reading a harness
  record each sit behind one module with one interface, so the fallback in R9 can
  be deleted, and the record reader replaced by a later event log, without
  changing the page or the data the page receives.
- **R30. Declared page data.** The page gets the task list and a conversation as
  JSON documents, each with a schema committed to the repository. A task entry
  carries its identity, display name, creation time and agent. A conversation
  carries the task's identity and name and an ordered list of items, each a
  prompt (with a request flag), a burst (with its call count and tool names) or a
  closing message, plus its time where R14 shows one.
- **R31. Responsiveness.** On the CI runner, the median of 5 task-list requests
  over a fixture of 100 session records is under 1 second, and the median of 5
  conversation requests for a 20 MB fixture record (about 5,000 lines, mostly
  tool calls and results) is under 2 seconds.
- **R32. Build of record.** The core and the page build and test in the
  repository's hosted CI on every pull request.

## Acceptance Criteria

Fixtures below are files the tests create: a fake `niwa` placed first on the
path, fixture workspace roots with session record files, and a fixture harness
home directory holding records.

**Starting and serving**

- [ ] Starting the core with a free port prints `http://127.0.0.1:<that port>/`,
      and a request to it returns the page. (R1, R3)
- [ ] The core's listening socket is bound to a loopback address; connecting to
      the machine's non-loopback address on that port, from the same machine, is
      refused. (R2)
- [ ] Starting the core on a port another process holds exits non-zero with a
      message naming that port. (R3)
- [ ] A data request whose Host header names another host gets 403; a data
      request carrying an Origin other than the core's own address gets 403; a data
      request to the printed address with no Origin, or with the core's own
      address as Origin, gets 200. (R4)

**Task list**

- [ ] With three sessions recorded across two registered workspaces, the list
      shows three entries ordered by creation time, newest first. (R5, R7, R8)
- [ ] Two sessions with the same creation time are ordered by session id,
      ascending, and a session with no creation time is listed last. (R8)
- [ ] Starting the core limited to one root lists only that workspace's sessions;
      limited to two roots, it lists both; limited to a root that doesn't exist,
      the list region names that root as unreadable. (R7, R10)
- [ ] A session with a display name shows it; one without shows its instance name;
      one without either shows the first 8 characters of its session id. (R6)
- [ ] With a fake niwa that offers the session listing, the core uses it. With a
      fake niwa that has no session listing (as v0.45.0), the list region says
      "Reading niwa's session records directly.", and with the same roots named
      both produce the same entries. (R9)
- [ ] With a fake niwa v0.45.0 and no roots named, the list region names the start
      option for workspace roots and shows no entries. (R9)
- [ ] With niwa absent from the path, the list region names the niwa command and
      the error. With a fake niwa that prints a refusal and exits 1, the list region
      shows the refusal's message. With one of two workspaces unreadable, the
      other's sessions still show beside a message naming the unreadable root. With
      both unreadable, the list region names both. (R10)
- [ ] With a fake niwa that returns no sessions, the list region says "No tasks
      yet." (R11)
- [ ] A fixture where a session's id changes between two refreshes while its
      dispatch id stays the same keeps that task selected, and its conversation
      then comes from the new session id's record. (R12, R22, R24)
- [ ] Two session records sharing a dispatch id show as one entry, using the more
      recently created record. A session with no dispatch id stays selected across
      refreshes by its session id. (R5, R12)

**Conversation view**

- [ ] Before any selection the middle region says "Select a task to read its
      conversation."; selecting a task shows its name in the conversation header;
      removing the selected task from the fake niwa's output keeps its conversation
      shown with "This task is no longer listed." (R13)
- [ ] For a fixture record with two prompts, a first turn of text, three tool calls
      and text, and a second turn of two tool calls and text, the view shows, in
      order: the request, one burst line for 3 calls, the first turn's last text,
      the second prompt, one burst line for 2 calls, the second turn's last text.
      Only the first prompt is marked as the request. Each prompt and closing
      message shows the time from its record line as `YYYY-MM-DD HH:MM` in the
      browser's time zone. (R14, R15, R16)
- [ ] A burst of one Read call shows "1 tool call: Read". (R15)
- [ ] A burst of Read, Grep, Read, Edit and a failed Bash call shows "5 tool calls:
      Read, Grep, Edit, Bash" and none of the calls' inputs or outputs. (R15)
- [ ] A burst holding one subagent call counts it as one call, and nothing from the
      subagent's own files appears. (R15, R17)
- [ ] In a turn with two assistant texts separated by a tool call, only the second
      shows, as the closing message, and the tool call shows as its own burst
      line. (R15, R16)
- [ ] In a fixture where one assistant message is recorded across several lines
      (thinking, then text, then a tool call), the text isn't shown and the tool
      call joins the following burst. (R15, R16, R17)
- [ ] A turn whose last entry is a burst, and a turn holding only a prompt, each
      end with "No closing message yet." (R16)
- [ ] A record whose first entries are a burst and a text before any prompt shows
      them first, with no prompt above them. (R16)
- [ ] A prompt marked as typed and a prompt marked as queued each start a turn. In
      a fixture without the person mark, a plain string prompt starts a turn and the
      excluded shapes don't. (R17)
- [ ] Fixture lines for harness bookkeeping, attachments, injected reminders, task
      notifications, messages from other sessions, slash command wrappers and their
      output, compaction summaries, tool results and thinking blocks don't appear
      in the view and don't start a turn. (R17)
- [ ] A closing message containing `<b>x</b>` and a line break shows those
      characters literally on two lines; a prompt with an image part shows an image
      placeholder. (R18)
- [ ] A session with no record file, one whose record holds no prompt, and one
      whose record carries a different session id each show the header and
      "Nothing recorded yet." A record made unreadable shows a message naming its
      path and the error. (R19)
- [ ] For a fixture instance path `/w/a+b_c/.niwa/x`, the core reads the record from
      `~/.claude/projects/-w-a-b-c--niwa-x/<session id>.jsonl` under the fixture
      home. (R22)
- [ ] A record whose last line is cut off mid-object, or which holds one malformed
      line in the middle, shows every other entry. (R20)
- [ ] Selecting a Codex session, and a session with no agent recorded, each show
      the header and "This agent's conversation can't be shown yet." (R21)

**Refresh**

- [ ] With the page open, a session added to the fake niwa's output appears in the
      list within 7 seconds without any action, and right after using the refresh
      control. (R23)
- [ ] With a conversation open, a line appended to its record appears within 7
      seconds without any action, and right after using the refresh control.
      (R23)
- [ ] With the core stopped while the page is open, the next refresh keeps the
      shown list and conversation and adds "bunki isn't responding."; restarting
      the core removes the line on the next refresh. (R23)
- [ ] After refreshes with and without new record lines, the selected task and the
      conversation region's scroll offset are unchanged, and new entries are below
      the old ones. (R24)

**Layout**

- [ ] The page shows a list region on the left and a conversation region in the
      middle, and nothing in a right-hand region. (R25)
- [ ] The page has no text input, no button that starts a task, and no control
      that sends anything to a session. (R26)

**Non-functional**

- [ ] A test takes a listing of path, size, modification time and content hash of
      every file under the fixture harness home, the fixture workspace roots and
      their instances, runs one task-list read and three conversation reads, and
      takes it again: the listings are identical. (R27)
- [ ] With a fake niwa that logs its calls, and the core's process launches
      recorded, the only program the core starts is that niwa. (R27)
- [ ] With every file under the fixture harness home except the selected task's
      record made unreadable, the list and that conversation load with no access
      error. (R28)
- [ ] A test that replaces each reader module with a stub returning fixed data gets
      the expected task-list and conversation JSON, and a source search finds no
      other module that opens niwa's records, runs niwa, or opens a harness record.
      (R29)
- [ ] The task-list and conversation responses for the fixtures validate against
      the committed schemas, and a response missing a required field fails
      validation. (R30)
- [ ] The benchmark test meets the thresholds in R31 on the CI runner. (R31)
- [ ] The repository's CI runs the core's and the page's builds and tests on a pull
      request. (R32)

## Out of Scope

- **Starting a task from bunki** (the New task bar). Tasks are started through niwa
  for now; starting them from the window is a later feature.
- **Writing to a session** (the composer, a step-in control). This page is
  read-only.
- **Answering permission requests or questions** (cards and a waiting strip). That
  needs a hook endpoint that holds and answers requests, which is later work.
- **Task status badges.** The list shows names only; whether a task has answered
  shows in its conversation (R16), not as a status in the list.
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
  listed by name, but reading their record is later work (R21).
- **Rendering markup** in prompts and messages. Text shows as plain text (R18).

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

**Consequences:** The fallback reader (R9) doesn't read niwa's own configuration to
find the registry, so it reads only the roots the developer names.
<!-- decision:end -->

<!-- decision:start id="refresh-shape" status="confirmed" -->
### Decision: How the page refreshes

**Question:** Does the page refresh on its own, by hand, or both?

**Choice:** Both: it polls every 5 seconds and offers a refresh control. The core
re-reads its sources on each request.

**Alternatives considered:**
- Manual refresh only: the "watching a new task" story would need constant clicks.
- A pushed event stream now: that's the live-updates feature, which needs a change
  source this slice doesn't have. Polling over declared JSON shapes (R30) lets a
  later stream carry the same shapes without changing the page's data.

**Assumptions:**
- Re-reading a few hundred session records and one transcript every few seconds is
  cheap on a developer machine (R31 bounds it).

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

**Consequences:** Turns are delimited by prompts, which R16 relies on.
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
  classified by excluding the shapes R17 lists.

**Consequences:** A follow-up sent through a slash command doesn't start a turn of
its own in the view.
<!-- decision:end -->

<!-- decision:start id="loopback-guard" status="confirmed" -->
### Decision: Guarding the loopback server

**Question:** Is listening on loopback enough to keep conversations private?

**Choice:** No. The core also checks the Host header and refuses cross-origin data
requests (R4).

**Alternatives considered:**
- Loopback only: any web page open in the same browser can reach a loopback
  server, and a rebinding host name can make its reads same-origin.
- A per-start access token in the page address: stronger, but it complicates the
  address the developer opens and belongs with the later remote-access work.

**Assumptions:**
- No other program on the machine is hostile; the guard is against web pages.

**Consequences:** Opening the page through any address other than the printed one
fails.
<!-- decision:end -->

## Known Limitations

- The harness record is an undocumented format. A harness update can change it,
  and the conversation view may then miss or misplace entries until the reader is
  updated. R29 keeps that change in one module.
- Until a niwa release carries the session listing, the developer has to name the
  workspace roots to read.
- Subagent work is kept in separate files beside the session's record. The view
  shows a subagent call as one tool call in a burst and doesn't open those files.
- The harness record's file name is derived from the instance path by a rule that
  can map two paths to one name. The core guards against reading the wrong record
  by checking the session id inside it (R19).
- A resumed task shows only the record of its current session id (R22), so turns
  recorded under an earlier session id don't appear.
- Polling means a new task or new line can take up to one interval to show.
