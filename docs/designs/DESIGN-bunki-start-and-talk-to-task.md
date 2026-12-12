---
schema: design/v1
status: Draft
problem: |
  bunki-core is built and checked to be read-only, and nothing it reads tells
  it whether a session is mid-turn. To let a person start tasks and talk to
  them from the page, the core has to run state-changing niwa commands,
  keep messages waiting for a turn's end in files of its own, tell working
  sessions from ones whose turn ended, accept acting requests only from the
  person's own page, and find niwa and the person's tools when a desktop
  launcher starts it, all on niwa v0.49.0's released contract.
upstream: docs/prds/PRD-bunki-start-and-talk-to-task.md
---

# DESIGN: bunki start and talk to a task

## Status

Draft

## Context and Problem Statement

bunki-core today is a Go program, standard library only, serving an embedded
React page on 127.0.0.1. On each request it runs `niwa sessions --json` (or
reads niwa's record files on older niwas) and, for a selected task, reads the
one harness record that holds its conversation. It keeps no state between
requests. It's read-only by construction: lint rules ban write calls and
process starts outside two packages (`core/internal/fsread`, which only reads,
and `core/internal/niwarun`, which only runs `niwa sessions --json`);
`core/tools/readonlycheck` checks the binary's whole dependency graph the same
way; a sentinel run fails if any file under a fixture home changes; and an
end-to-end test under strace checks that the only program started is
`niwa sessions --json`. The page polls every 5 seconds.

The PRD asks for five things this structure can't do yet.

**Acting through niwa.** The person starts a task from a sentence, a
workspace and a run-as choice (plain, or a shirabe skill invoked on the first
turn as `/<skill> <text>`), and bunki starts it with `niwa dispatch`,
detached, interactive, with machine-readable output. Replies and messages go
through `niwa retask`, with `--interrupt` when the person chooses to stop the
turn. niwa v0.49.0 decides the workspace from the working directory (neither
command takes `--workspace`), refuses a busy session with reason `busy`
rather than queueing, and declines any pending permission request or
question before delivering. A start provisions a whole niwa instance and can
take minutes, longer than the 10-second limit `niwarun` puts on every run
today. Every niwa answer must be read by schema and reason word, never by
wording, and any reason word bunki doesn't know gets a fixed fallback
sentence.

**Knowing a turn ended.** The list has to mark each task Working, Your turn,
Not running or Unknown, and Your turn only when the session has really ended
its turn with no background work running; a task waiting on a permission
request or a question dialog is never Your turn, and a task bunki can't read
is Unknown, never Working. niwa v0.49.0's parseable output carries no turn
state: `niwa sessions --json` says whether the harness still lists a session
and when a person was last active, nothing more. Research on this machine
found the harness's record marks a turn's end with a `system` line of subtype
`turn_duration`, which never appeared mid-turn in 18,662 turns, but is absent
after interrupts, stops and crashes, and a session waiting on a permission
prompt looks like a running tool call in the record. The harness's own
per-process status (`busy`, `idle`, `waiting`, `shell`) is what `niwa retask`
consults to refuse busy sessions.

**Holding a message.** "Send when the turn ends" has no niwa support, so
bunki holds the message, survives its own restart with it, retries no more
than every 5 seconds and at least every 10 per task, treats `busy` as "not
yet", and on any other refusal hands the text back to the person. This is
the first time bunki writes files: the PRD requires one owner-only per-user
directory and nothing written anywhere else. Where that directory sits is
settled by the unsigned desktop package feature's design, not here.

**Keeping "looking changes nothing".** Opening, reading and refreshing must
still change nothing. bunki may run only `niwa sessions --json`, `niwa
workspace list --json`, `niwa dispatch` and `niwa retask` (plus, once per
start, whatever the desktop package design names for finding tools), read
only niwa's
output, session records, the harness's state for the marks and the installed
shirabe plugin's skill list, and write only its own directory. The build has
to keep enforcing this, with each guard shown failing on purpose. And
because a request can now start an agent, requests that act must carry a
credential bunki creates at start and gives only to the page it serves, so
another web page or another local user can't act.

**Starting from a launcher.** A packaged app is started by a desktop launcher
with a minimal environment, and niwa, koto and shirabe live under
`~/.tsuku/tools/current`, which isn't on that PATH. bunki must still find
niwa, and tasks it starts must find `claude`, `koto` and the person's other
tools as they would from a terminal. How bunki finds them is settled by the
unsigned desktop package feature's design, being written alongside this
one; this design only has to keep this feature's code behind one seam that can adopt
that answer. Telling niwa older than v0.49.0 from a current one, without
parsing `niwa version`, is this design's own question.

The PRD also fixes requirements for two later features (making a workspace,
the permission card); this design leaves room for them without building
them. This feature depends on tsukumogami/bunki#10 (the task list refuses
instance names containing `+`) being fixed separately before its acceptance
walks can pass.

## Decision Drivers

- **niwa's released contract only.** niwa v0.49.0 is the floor; nothing
  unreleased. Branch on `schema` and reason words; ignore unknown fields;
  show `detail` only as plain text.
- **Every task interactive, every message through niwa.** No hook attached,
  no permission request held, no direct harness launch.
- **Sending never trusts the mark.** Whatever the page shows, niwa's retask
  result decides whether a message was delivered.
- **Fail toward Unknown.** Harness surfaces aren't a documented contract; any
  read that fails or doesn't match the known shape yields Unknown.
- **Enforced, not stated.** The new write and process rules are checked by
  the build and by run-time tests the way the read-only rules are, each with
  a planted violation.
- **Small, deletable seams.** The mark reader and the skill-list reader each
  sit behind one interface, so a later niwa that reports turn state, or a
  later shirabe command that lists skills, replaces one package.
- **Standard library only** in the core, as today.
- **Promptness without a new transport.** A started task listed within 5
  seconds of niwa reporting it; conversation items and mark changes within
  10 seconds; a held message delivered within 15 seconds of niwa first
  accepting it, with 20 listed tasks.
- **macOS and Ubuntu 24.04.** Automated tests pass on both; walks on Linux.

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
