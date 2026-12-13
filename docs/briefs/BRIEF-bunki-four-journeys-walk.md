---
schema: brief/v1
status: Draft
problem: |
  Each piece of bunki Desktop's first version is judged on its own, mostly in
  CI or a development build. Nobody has run the four journeys end to end in
  the installed app opened from the launcher, so nobody can say whether the
  app is ready to replace the harness for a person's ordinary work.
outcome: |
  The day the last piece is confirmed, a reviewer on each system follows one
  written walk from the installed package through every journey and ends with
  a verdict the owner can act on: the journeys work, or a list of failures,
  each tied to the piece that caused it.
motivating_context: |
  The first version carries four journeys: make a workspace, start a task,
  watch and unblock it, and talk to it. Its last milestone is a walk of those
  journeys in the installed app on macOS and on Ubuntu 24.04. The walk is
  scoped ahead of the pieces it walks so it can run the day they're confirmed
  rather than waiting on a procedure to be written then.
---

# BRIEF: bunki four journeys walk

## Status

Draft

## Problem Statement

bunki Desktop's first version is built as separate pieces: starting a task
from a sentence and talking to it, making a workspace from the window, a
permission card with a notice that hands toolkit questions off to where they
can be answered, a line showing which workflow step a task is on, and an
unsigned package for macOS and Ubuntu 24.04. Each piece has its own evidence,
and most of that evidence runs in CI, against stand-in tools, or in a
development build started from a terminal.

None of that shows what a person meets when they install the package, open
bunki from the launcher and try to do their work in it. An app opened from the
launcher finds the toolkit through a different environment than a terminal
gives it. A task it starts has to reach the person's own git and GitHub
credentials. A permission card, a step line and a hand-off notice that each
pass alone can still fail together, in a real task, on a real workspace that
the window made. Until someone walks the whole path on each system, the owner
can't tell whether the app is ready to replace the harness's own interface for
ordinary work, and a failure found later, in daily use, is hard to pin to the
piece that caused it.

There's a timing problem too. The walk can't run until every piece is
confirmed, and the last pieces land at different times. If the walk's steps,
what it records and who runs it are only worked out after the last piece lands,
the verdict waits on that writing, and the steps get shaped by whatever the
pieces happen to do rather than by what the journeys need.

## User Outcome

The owner gets a verdict on the first version they can act on, on the day its
last piece is confirmed. On Ubuntu 24.04 an agent walks the four journeys on
the owner's own machine, from the released package installed by its written
steps, asking the owner for nothing but the sudo password the install line
needs. On macOS the owner walks the same journeys themselves from an issue
that is ready when the pieces are. Either way the reviewer follows numbered
steps and records the same things at each one.

The verdict is either that a person can make a workspace, start a task in it,
watch it, unblock it and talk to it without leaving the app except where it
hands off a toolkit question, or a list of the points where the walk failed or
the reviewer had to leave the app, each tied to the piece of the first version
that caused it. A piece that lands early can be walked early, so a failure in
it shows up before the last piece arrives.

## User Journeys

### An agent walks the Ubuntu journeys on the owner's machine

An agent working for the coordinator on the owner's Ubuntu 24.04 machine is
told the pieces are confirmed. It installs the released package by the written
steps, asks the owner to type the sudo password for the one install line that
needs it, opens bunki from the launcher, and walks all four journeys, running the
checks that need no person along the way. It ends with a record of each step
and a verdict it reports to the coordinator.

### The owner walks the macOS journeys from an issue

When the walk is ready to run on a Mac, an issue is filed for the owner. The
owner installs the package on their Mac by its written steps, opens bunki from
the launcher, follows the same numbered journeys, and records what they saw at
each step and every point where they had to leave the app. Their record gives
the macOS verdict.

### A walk runs before every piece has landed

The permission card or the step line lands after the others. A reviewer walks
the steps that don't depend on them, marks the rest as waiting on the named
piece, and walks those once it lands, without repeating the rest. A failure in
an early piece surfaces while the later ones are still being built.

### The coordinator reads the verdict

The coordinator reads the two records, sees whether each of the four journeys
passed on each system, sees the list of points where the reviewer left the
app, and takes the milestone's verdict from them: pass, or a set of failures
each naming the piece to fix.

## Scope Boundary

**In scope:**

- The four journeys as the first version defines them: make a workspace, start
  a task in it as a shirabe skill and see its step, deny and then allow a
  permission request where the allowed action uses the person's git or GitHub
  credentials, reply at a turn's end and message a working task, follow one
  toolkit-question hand-off and come back.
- The walk on macOS and on Ubuntu 24.04, from the package installed by its
  written steps and opened from the launcher.
- Who walks on each system, and how many tasks the walk runs.
- What the reviewer records at each step, including every point where they
  had to leave the app.
- The checks on Ubuntu that an agent can run with no person present.
- Which steps wait on the permission card and which on the step line, so they
  can be walked as those land.

**Out of scope:**

- Building or fixing any piece the walk exercises. A failure becomes a fix in
  that piece, not work in the walk.
- Walking every install route. The routes each get their own evidence; the
  walk installs by one route per system.
- Journeys outside the first version: answering a toolkit question in the
  window, stopping or cleaning up a task, other machines, opening an existing
  folder as a workspace.
- Desktop notifications. The first version raises none, and the walk checks
  that none appear rather than looking for one.
- The owner's ordinary use of the app after the verdict, which feeds later
  work and closes nothing here.
- Ubuntu releases other than 24.04, and Windows.

## Open Questions

- How many tasks the walk runs. The reviewers are settled above (an agent on
  Ubuntu, the owner on macOS); the task count is left to the PRD.
- How an agent drives the window while bunki is still opened from the
  launcher. It doesn't block the outcome: if no way holds up, a person walks
  the Ubuntu steps the agent can't, and the agent runs the checks that need
  no person.
- Where the walk's record lives, and what it holds.
