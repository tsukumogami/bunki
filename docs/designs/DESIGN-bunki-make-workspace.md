---
schema: design/v1
status: Draft
problem: |
  bunki-core runs niwa only for commands that answer within seconds and
  print one document. Making a workspace is a run of up to an hour whose
  answer is a stream of progress lines, which the page has to show as it
  arrives, and which bunki may not see finish. The core needs a way to run
  that stream, carry it to a page that only polls, and remember a make
  across its own restart, without adding a second way to act, write or run
  niwa beside the ones the start-and-talk design puts in place.
upstream: docs/prds/PRD-bunki-make-workspace.md
---

# DESIGN: bunki make a workspace

## Status

Draft

## Context and Problem Statement

The PRD asks for a "Make a workspace" form in the new-task box that runs
`niwa workspace make --json`, shows each step and each repository's state
within 2 seconds of niwa printing it, retries one repository with
`niwa workspace retry --json`, and lands in the new-task box with the new
workspace chosen. A workspace bunki didn't see finish must never show as
ready, and the page must keep working when it is closed and reopened while a
make runs.

This builds on the start-and-talk design (tsukumogami/bunki#11), which isn't
merged yet. That design gives bunki-core four pieces this feature uses as
they are:

- `core/internal/guard`: a per-start credential the page gets by spending a
  single-use start code, required on every `/api/*` route as the
  `X-Bunki-Credential` header, with an exact `Origin` and a same-origin
  `Sec-Fetch-Site` on every route that changes something.
- `core/internal/appenv` and `core/internal/appdata`: `appenv.Resolve`
  returns the data directory and the tool search path, following the desktop
  package design (tsukumogami/bunki#12); `appdata` is the only package that
  writes, under that directory only, with owner-only files and plain names.
- `core/internal/niwarun`: typed functions, one per niwa command, each with a
  fixed argument list, run from the search path with a minimal environment
  and a per-command timeout. The build's guards (lint bans, `readonlycheck`,
  the sentinel and the strace test) allow no process start outside it and no
  argument list that isn't built from constants and validated values.
- The dispatch route, `POST /api/tasks`, with the new-task box, the workspace
  choice fed by `GET /api/workspaces`, and the `refusal` package's sentence
  table that the page shows above niwa's `detail`.

Four things in this feature don't fit those pieces as they stand.

**A long run with a stream.** Every `niwarun` function today waits for one
document. A make prints `niwa.create.progress/v1` lines (`step-started`,
`step-finished`, `repos`, `repo-started`, `repo-finished`) for up to the
PRD's 60 minutes, then one last line: `niwa.workspace.make/v1`,
`niwa.workspace.retry/v1` or `niwa.refusal/v1`. A last line that is a
progress line, or a stream with no newline at the end, means niwa was cut
off. Exit 7 means made but not every repository is cloned.

**A page that only polls.** The start-and-talk design keeps the page's
5-second poll and adds no push channel (its Decision 7). The PRD's 2-second
bound on showing each change doesn't fit a 5-second poll.

**State that outlives bunki.** Measured on niwa v0.49.0: a make ended
partway leaves a workspace `niwa workspace list --json` reports as `ok`, with
no instance record, so every retry is refused `instance-unknown`. niwa's own
listing can't tell bunki a make didn't finish, so bunki has to keep its own
record, in its data directory, and read it back at start.

**A child that must not outlive its reason.** When bunki ends, niwa ends with
it (the PRD's R15), so the next start can say the make was cut off. The
desktop package design ends bunki-core when the app quits through
`--exit-with-stdin`; nothing yet ends the niwa a make started.

The PRD's other requirements shape the edges: the default folder is the
parent shared by the most `ok` workspaces, else the home directory (R2); the
page checks the form before niwa runs, including that the folder's parent
exists, and bunki creates no directory (R3); one make or retry at a time
(R4); a retry names the instance by the workspace name and runs from the
workspace's folder (R9); every make and retry refusal word gets its own
sentence (R7, R10); and the niwa command list grows by exactly `workspace
make --json` and `workspace retry --json` (R19).

## Decision Drivers

- **No second mechanism (PRD R22).** The credential, the data directory and
  search path, running niwa and the new-task box each stay one piece. A new
  route uses `guard`; the record uses `appdata`; the two commands are
  `niwarun` functions; the form lives in the new-task box.
- **Enforced, not stated (PRD R19).** The guards keep their shape and each
  new exception has a planted-violation self-test. `readonlycheck` must still
  be able to tell an allowed niwa call from any other.
- **Promptness (PRD R5).** A change reaches the page within 2 seconds of niwa
  printing it.
- **niwa's contract only (PRD R21).** Lines are read by `schema`, event name
  and reason word; unknown events and fields are ignored; niwa's text is
  shown, never parsed.
- **Truthful after a crash (PRD R13, R14).** A record that says a run was in
  progress when bunki starts means the run was cut off, whatever niwa did
  after.
- **Small footprint.** One more package at most, no new dependency (the core
  is standard library only), and nothing the start-and-talk design must
  change to make room.
- **Both platforms (PRD R23).** Process handling works on macOS and Linux.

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
