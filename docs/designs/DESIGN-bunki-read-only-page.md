---
schema: design/v1
status: Draft
problem: |
  bunki has no code, and its first slice needs a local core process that finds a
  developer's niwa-dispatched tasks and turns each task's undocumented harness
  record into a short conversation, plus a page that shows both without ever
  writing anything. The core chosen here is the one later features grow: live
  updates, remote access and answering sessions all land in it, so its language
  and its seams have to fit those features, not only this read-only page.
upstream: docs/prds/PRD-bunki-read-only-page.md
---

# DESIGN: bunki read-only page

## Status

Draft

## Context and Problem Statement

bunki is an empty repository: a license, a README and a placeholder CI job. This
design builds its first code. Two pieces are already settled and aren't reopened
here: a separate local core process that owns every call to other tools and every
file it reads, and a React and TypeScript interface that holds view state only and
talks to the core over a loopback HTTP API. The desktop shell comes later; for now
the core serves the interface to an ordinary browser.

The technical problem has three parts.

**Finding the tasks.** niwa already knows every session it dispatched. Its
machine-readable listing, `niwa sessions --json`, prints a `niwa.session.list/v1`
document with one row per session: a session object (dispatch id, session id,
short id, session name, instance name, instance path, workspace root, agent), plus
whether the agent is alive, whether the instance still exists and when the session
was created. The listing covers every workspace in niwa's registry, has no option
to limit itself to one, and orders rows by workspace root and session id rather
than by time. A workspace whose records can't be read comes back with state
`sessions-unreadable` and a warning, while the command still exits 0; a real
refusal prints a `niwa.refusal/v1` document and exits 1. The command is merged in
niwa's source but not yet in a release; niwa v0.45.0 and earlier don't have it. So
the core needs a fallback that reads niwa's session record files,
`<workspace root>/.niwa/sessions/<session id>.json`, directly, and the fallback
has to be easy to delete once niwa v0.46.0, the first release after v0.45.0,
ships the command. Those files are niwa's private format, which is the other
reason to keep the fallback small and contained.

The page has to list one entry per task, where a task is identified by its
dispatch id (or its session id when niwa recorded none), so a session resumed
under a new id stays the same task. Entries are named by session name, then
instance name, then the first 8 characters of the session id, and ordered newest
first by creation time, ties by session id, untimed last. An empty listing says
"No tasks yet."; a failed one says what failed instead of showing nothing; one
unreadable workspace doesn't hide the others.

**Reading a conversation.** A task's conversation lives in the Claude Code
transcript at `~/.claude/projects/<instance path with every non-alphanumeric
character replaced by "-">/<session id>.jsonl`. That rule is one-way and lossy (two
paths can map to one directory name), so the core checks the session id inside the
file before trusting it. The file is JSON lines of more than twenty line types,
almost all bookkeeping. What matters:

- Only `user` and `assistant` lines carry the conversation.
- Each assistant line holds exactly one block (text, thinking or tool use), so one
  model message is spread over several lines that share a message id.
- A user line with string content is a person's prompt only when the harness marks
  it as typed or queued by a person (`origin.kind` is `human`). Task notifications,
  messages from other sessions, injected reminders, slash command wrappers and
  their output, and compaction summaries are recorded the same way and must not
  start a turn.
- Tool results arrive as user lines and only close tool calls.
- Subagent work lives in separate files and isn't read.
- A live file can end in a half-written line.

From that the page shows: every prompt (the first marked as the request), one line
per burst of tool calls with no assistant text between them, reading
`<n> tool call(s): <tools named once, in order of first use>`, and each turn's
closing message, the last assistant text before the next prompt. Text followed by
more tool calls in the same turn is dropped. A turn without closing text ends with
"No closing message yet." Prompts and closing messages carry their time, rendered
as plain text. A missing or empty record, or one for another session id, shows
"Nothing recorded yet."; a non-Claude agent shows "This agent's conversation can't
be shown yet."

**Staying read-only and private.** The core must write no files at all: nothing in
the harness's settings, plugin registry or home directory, no session hooks,
nothing in any niwa workspace or instance. It opens records for reading only,
sends no input to any session, registers no hook, runs no program other than
`niwa`, and reads nothing under the harness home except the one record for the
selected task. It listens on loopback only and answers 403 to requests whose Host
header isn't the address it printed, or whose Origin is another site, so other web
pages in the same browser can't read conversations.

**What it grows into.** The same core will later stream changes to the page
instead of being polled, serve the page to another machine and decide how a remote
page may connect, and run a hook endpoint that holds a session's permission
requests and questions, answers them and resumes the session. Those features are
out of scope here, but the core's language and module seams are chosen for them
now, because rewriting the core later costs more than choosing well once.

## Decision Drivers

From the requirements:

- **Read-only by construction.** No file writes anywhere and only `niwa` as a child
  process. A guarantee that the build enforces beats one that review enforces.
- **Replaceable readers.** The niwa listing reader (with its fallback) and the
  transcript reader each sit behind one module with one interface, so the fallback
  can be deleted and the transcript reader replaced by a hook-fed event log without
  touching the page or the JSON it receives.
- **Declared page data.** The task list and the conversation are JSON documents
  with schemas committed to the repository; a later event stream carries the same
  shapes.
- **Refresh.** The page polls every 5 seconds and offers a refresh control; the
  core re-reads its sources on every request and keeps no cache that could go
  stale.
- **Responsiveness.** On the CI runner, a task list over 100 session records
  answers in under 1 second and a 20 MB transcript in under 2 seconds (median of
  5).
- **Hosted CI is the build of record.** Everything builds and tests on GitHub
  Actions, and the existing `skeleton` job name stays.

For the core this page grows into:

- **Live updates.** Long-lived server-sent event or websocket streams fed by file
  watching and, later, the hook endpoint.
- **Remote access.** Serving over TLS to another machine with an access check on
  every connection.
- **Answering sessions.** A hook endpoint that holds a request open while a person
  decides, then answers it and resumes the session, which means many concurrent
  long-held connections and careful process handling.
- **Shipping beside Electron.** One self-contained binary per platform that the
  desktop shell can sign, bundle and start, with no runtime to install.
- **Reuse within the project's own tools.** Code the core can link from tools
  bunki works alongside counts for more than code it has to call as a CLI.

## Considered Options

Not written yet: a later /design phase replaces this line.

## Decision Outcome

Not written yet: a later /design phase replaces this line.

## Solution Architecture

Not written yet: a later /design phase replaces this line.

## Implementation Approach

Not written yet: a later /design phase replaces this line.

## Security Considerations

Not written yet: a later /design phase replaces this line.

## Consequences

Not written yet: a later /design phase replaces this line.
