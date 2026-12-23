---
schema: brief/v1
status: Draft
problem: |
  A newcomer with Claude Code installed and signed in can't get from bunki's
  README to a task running in the window without guessing. The README says
  there's no release, the install steps bring only the app, and the window
  doesn't notice a missing sign-in until a task fails on it.
outcome: |
  Following only the README on a clean Ubuntu 24.04 or macOS 15 machine, a
  newcomer has a task running in the window within fifteen minutes, and the
  window names anything still missing, with what to do, before a session starts.
---

# BRIEF: A newcomer's first fifteen minutes

## Status

Draft

## Problem Statement

Someone who has never used bunki, niwa, koto or shirabe, and who has Claude
Code installed and signed in, should be able to read bunki's README and have
a task running in the window a quarter of an hour later. Today they can't do
that without knowing things the README doesn't tell them.

The README turns them away first. Its status paragraph says there's no
release yet, while the releases page carries a series of them, each with
packages for Ubuntu and macOS. A newcomer who believes the README stops
there, or sets out to build from a clone.

A newcomer who finds the install section anyway gets the app and nothing it
runs on. Every install route puts bunki on the machine and leaves niwa, koto,
shirabe and the shirabe plugin for Claude Code to be found somewhere else:
the install script checks for one of the four at the end and mentions the
rest in a sentence. The window then opens on a page listing what's missing,
each with a link to another project's front page, and the newcomer works
through several other READMEs, each with its own install conventions,
before bunki starts anything.

The last gaps show up late. The window's first-run check covers the tools
and the plugin, but not whether Claude Code is signed in, so a session can
start and then stall on a login nobody was told about. A task that ends by
opening a pull request needs a GitHub sign-in the window never looks for,
and the newcomer learns that from a failed step deep inside the task. In
both cases the first sign of trouble is a task that went wrong, not a line
that said what to do.

Nobody has measured the walk either. There's no written start state, no
agreed points to start and stop a stopwatch, and no record of which steps
need a guess, so nobody can say whether fifteen minutes is close or far.

## User Outcome

A newcomer follows the README from top to bottom on a clean Ubuntu 24.04 or
macOS 15 machine and, within fifteen minutes, watches a task they started
run in the window. They never leave the README to work out what to install
or where to get it, and nothing they install surprises them, because the
README said what it was going to ask for.

When something is still missing or too old the first time the window opens,
whether that's a tool, the plugin or the Claude Code sign-in, the window
says which one and what to do about it, and it starts no session until
they're all there. A newcomer who's about to start a task that will open a
pull request without a GitHub sign-in hears about it from the window before
the task reaches GitHub, not from a failure afterwards.

The person who later times the walk, someone who didn't write the README and
hasn't installed bunki, has a script to follow: where each system starts,
when the stopwatch starts and stops, and a record to fill in. What they
measure is the README as written, and a step that needed a guess shows up
in the record as one.

## User Journeys

### A newcomer on a clean machine

A developer with Claude Code installed and signed in, and none of bunki's
tools, opens bunki's README because someone pointed them at it. The README
tells them the current release and one way to install it on their system.
They follow the steps in order, open the window, and start a task in a
workspace. They reach a running task without opening another project's
documentation.

### A newcomer who skipped a step

A developer installs the app but misses a step: a tool didn't install, the
plugin wasn't added, or they've signed out of Claude Code since. They open
the window. It names each thing that's missing or too old and gives the
step that fixes it, and offers nothing that would start a session. They fix
what it names, come back, and the window lets them start.

### A newcomer whose task would open a pull request

A developer with everything installed, but no GitHub sign-in on the
machine, picks a kind of task that ends in a pull request. Before the task
gets to its first GitHub step, the window tells them the sign-in is missing
and how to add it. They sign in and start the task, or choose a task that
doesn't need GitHub; either way they aren't left reading a failed step.

### The person timing the walk

Someone who didn't write the README and has never installed bunki is asked
to time a newcomer's run on Ubuntu 24.04 and again on macOS 15. They take
the walk script, put the machine in the start state it describes, start the
stopwatch where it says, follow only the README, and fill in the record:
the time at each point and every step where they had to guess. Their record
is the evidence for whether fifteen minutes holds.

## Scope Boundary

**In scope**

- The README's account of the project's status: the current release and how
  a newcomer gets it.
- Install steps that bring niwa, koto and shirabe along the same path as the
  app, with the shirabe plugin for Claude Code covered by the same steps.
- What the README asks a newcomer to install, stated up front.
- The window's first-run check naming each missing or too-old tool, the
  plugin and the Claude Code sign-in, with what to do for each, and starting
  no session until all are present.
- A notice in the window, ahead of a task that would open a pull request,
  when the GitHub sign-in is missing.
- A dry run of the README's steps from a home folder with none of the tools
  present, recording each step that needed a guess.
- A walk script for the timed run: start state per system, stopwatch points
  and the record to fill in.

**Out of scope**

- The timed walks themselves and finding the newcomers to do them. A person
  who did none of this work runs them afterwards with the walk script.
- Signing or notarizing the packages. They stay unsigned on Ubuntu and
  ad-hoc signed on macOS, so the system's warning about them remains.
- An installer program, or tools bundled inside the app. The newcomer still
  installs niwa, koto and shirabe as separate programs.
- Sessions bunki runs itself. The newcomer's task is a niwa session started
  from the window.
- Any change to niwa, koto, shirabe or tsuku. Where the install path needs
  something from one of them, it uses what that tool already offers to any
  program, and a gap is written down as a finding, not built.
- Signing the person in. bunki never touches the Claude Code login or the
  GitHub one; it says what's missing and which command the person runs.
- Changing how sessions started from a terminal behave in the window. They
  keep showing there and stay drivable, and sessions keep outliving the
  window.

## Open Questions

- What exactly does the README ask a newcomer to install: the four tools one
  by one, a package manager that brings them, or a single script?
- Does the newcomer's first task have to reach GitHub inside the fifteen
  minutes, or does a task that stays on the machine count?
- Is the system's warning about an unsigned package part of the fifteen
  minutes, and does the README have to walk the newcomer through it?

None of these blocks the brief; the requirements settle each one or name it
as left for a person.
