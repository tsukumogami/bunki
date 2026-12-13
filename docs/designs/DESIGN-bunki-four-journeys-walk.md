---
schema: design/v1
status: Draft
problem: |
  The first version's last check is a person walking four journeys in the
  installed app on macOS and Ubuntu 24.04, and it has to be ready to run the
  day the last piece is confirmed. That needs a written walk two different
  reviewers can follow to the same results, a record they fill in the same
  shape, and checks an agent can run on Ubuntu without a person, against an
  app whose packaged runtime turns off most ways an agent could watch it.
upstream: docs/prds/PRD-bunki-four-journeys-walk.md
---

# DESIGN: bunki four journeys walk

## Status

Draft

## Context and Problem Statement

The walk judges four clauses. On each system the reviewer installs the
package by its written steps, opens bunki from the launcher, makes a
workspace and starts a task in it as a shirabe skill and sees its step
(Clause A); denies one permission request and allows the next, the allowed
action needing their git or GitHub credentials (Clause B); replies at a
turn's end, messages the task while it works, and follows one
toolkit-question notice out and back (Clause C); and lists every point they
had to leave the app, which must hold only that hand-off (Clause D). bunki
raises no desktop notifications, and every task it starts is dispatched
interactive; the walk checks both.

Nothing here changes bunki itself. What has to be built is a procedure, a
record template and a set of checks, and the technical problem sits in four
places.

**Driving the installed app.** On Ubuntu an agent is the reviewer, and the
installed app is built to keep agents out. Its fuses turn off
`ELECTRON_RUN_AS_NODE`, `NODE_OPTIONS` and the `--inspect` arguments, its
window stays on bunki-core's origin, and its launcher entry,
`Exec=/opt/bunki/bunki %U`, passes nothing else. The installed-app test in
`desktop/test/installed.test.mjs` already gets in the one way left: it
starts the app with `--remote-debugging-port=0` and drives the window over
the DevTools protocol. A launch from the launcher's own entry can't carry
that argument, so the PRD asks for one launch from the launcher (R3,
recorded as whether the task list shows within 30 seconds of the click) and
then a launch with the launcher's environment plus one argument that lets
the agent read and drive the page, named in the walk.

**Reading what happened from records, not from the page.** Most pass
conditions read a record bunki doesn't own. The step line's times are
checked against koto's own record of the session's step transitions, within
60 seconds (R5). The reply, the interrupt and the permission answers are
checked in the harness's transcript of the task (R6, R7, R8): the reply text
arriving as a new turn and a named result after it, the turn stopping and
the message arriving, deny then allow once. Each task's dispatch mode is
read from niwa's record of the dispatch, which must say interactive, set by
the dispatch (R11). No desktop notification from bunki is checked on the
session bus across every launch, and no bunki process may remain five
seconds after any close (R11, R12). Each of these is a read an agent can
script.

**The machine the walk runs on.** Research on the owner's Ubuntu machine
found three settings outside bunki that would fail a step for the wrong
reason: niwa's own configuration starts every dispatched task in a mode that
raises no permission request; a workspace niwa makes may not load the
person's shirabe plugins, which are installed only at local scope; and
tasks get git and GitHub credentials from the harness's background service,
which was started from a terminal. The PRD makes each a precondition gate
that stops the walk with verdict stopped (R1), checked before the install,
and forbids the reviewer from changing the owner's settings to pass one
without agreement.

**Repeatable inputs.** Two reviewers must reach the same results apart from
times and identifiers (R19), so the skill, the prompts, the reply, the
message, the answer and the repository are fixed in the walk. The walk runs
exactly two tasks in the workspace it makes (R17): a skill task, whose
workflow passes at least three steps before it first waits on the person and
changes nothing outside the workspace (R5, R6), and a plain task whose one
prompt asks, in order, for a file write the reviewer denies, a read-only
action needing GitHub credentials the reviewer allows, a turn long enough to
interrupt, and a question through the task's question tool that raises the
hand-off notice (R7, R8, R9).

The walk also has to survive pieces landing late. The whole plain task
waits on the permission card, since it can't pass its first request without
it, and the step part of the skill task waits on the step line (R15). A
re-walk reruns whole tasks on the same install and workspace and adds its
lines to the same record. The record's shape is fixed (R13): build and
route, preconditions, install prompts, one line per step with pass, fail,
waiting on a piece or blocked, the leaving list, the verdict (stopped, fail,
incomplete or pass, R14) and the time taken (R21), with no credential and no
private repository named. On Ubuntu an agent walks it on the owner's machine,
asking only for the sudo password; on macOS the owner walks it from an issue
filed when it's ready, and each record is posted on its system's walk issue
(R16).

## Decision Drivers

- **No change to bunki.** The walk judges the pieces; it can't patch them to
  be walkable. Anything the agent needs has to work against the package as
  shipped, fuses included.
- **One person's step on Ubuntu.** The owner types the sudo password for the
  install line and nothing else (R2). Every other Ubuntu step, check and
  record read runs unattended.
- **Reads are read-only.** Checks read records and process lists; they don't
  edit the harness's, koto's or niwa's files, and they never print a settings
  or credentials file whole (R13's no-credential rule).
- **The launcher's environment is what's judged.** Any launch the agent
  drives has to start bunki the way the launcher does, with the same
  environment, so the toolkit search the package piece built is the one
  walked.
- **Same results from two reviewers** (R19): fixed inputs, pass values stated
  as values, and a record template both fill.
- **Walkable early** (R15): steps that wait on the card or the step line can
  be skipped and walked later without redoing the rest.
- **An hour, install included** (R21).
- **Public repository.** The walk, its scripts and its records name no
  private repository and quote no credential.
- **Maintained beside what it reads.** The procedure names file names,
  versions and record formats that move; it lives where a change to them is
  seen.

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
