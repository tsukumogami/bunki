---
schema: brief/v1
status: Draft
problem: |
  A person running several agent sessions through niwa has no one place to see
  what each task was asked to do and what it has done since. Finding out means
  remembering which terminal or instance holds which task and reading the raw
  session record there, which gets harder with every task they start.
outcome: |
  The person starts bunki on their own machine, opens the page it serves, and
  sees their tasks by name. They pick one and read its conversation in order:
  their request, a line per stretch of tool work, and each turn's last message.
  Reading never changes a session, and a newly started task shows up on refresh.
---

# BRIEF: bunki read-only page

## Status

Draft

## Problem Statement

People who use niwa to dispatch agent sessions tend to run several at once. Each
session works in its own niwa instance, with its own clone, its own branch and its
own record of what was said and done. That isolation is the point, but it leaves
the person with no single place to look. To answer "what is that task doing?" they
have to recall which instance belongs to which task, find the session there, and
read its raw record, which mixes the conversation with tool payloads and harness
bookkeeping.

The cost grows with the number of tasks and with how long they run. A person who
started four tasks in the morning can't tell at a glance which one finished, which
one is still working, or what any of them concluded, without stopping their own
work to go and look in each place. They end up either checking too often or not
checking at all.

bunki exists to be the place where a person starts agent tasks and follows each one
through. None of bunki exists yet: its repository holds no code. Before it can
start tasks, answer questions or show live progress, it has to show a person their
tasks and what each one has done. That's the gap this feature closes.

## User Outcome

A person who has tasks running starts bunki on their own machine and opens the page
it serves in their browser. They see their tasks listed by name. They pick one and
read its conversation the way the session itself recorded it: the request they gave
it first, a single line for each stretch of tool work instead of every call's raw
output, and the last thing the agent said at the end of each turn. They can follow
a task from start to where it is now without opening a terminal or knowing which
instance it runs in.

The page only reads. Looking at a task never sends it input, never attaches
anything to it and never changes how the person's agent tooling is set up, so the
person can keep it open beside running work without worrying about disturbing
anything. When they start another task through niwa, it shows up in the list once
the page refreshes.

What they see is already the bunki window, not a throwaway viewer: the tasks and
the conversation sit where they'll stay as bunki grows, so the person learns the
layout once.

## User Journeys

### Catching up on several tasks after a break

A developer dispatched four tasks through niwa before lunch and comes back wanting
to know which ones finished and what each concluded. They start bunki, open its
page and go down the list of task names, opening each in turn and reading only the
newest turn's last message. Within a minute they know which task is done, which is
still working and which stopped to report a problem, without opening a terminal or
remembering which instance holds which task.

### Watching a task that was just started

With the page already open, the same developer dispatches a fifth task through niwa
from a terminal. They come back to the page, and once it refreshes the new task is
in the list under the name niwa gave it. They open it and see their request at the
top, with little or nothing after it yet, and check back later as the first lines
of tool work appear.

### Reviewing how a finished task got its result

A reviewer is about to look at a pull request an agent task opened and wants to
know how the agent got there before reading the diff. They open that task and read
it top to bottom: the request it was given, each burst of tool work as one line,
and each turn's last message, in the order the session recorded them. The tool
lines keep the thread readable, so they can see where the agent changed course
without wading through every file read and command output.

## Scope Boundary

### In scope

- A local bunki process the person starts on their own machine, which serves the
  page to a browser on that machine.
- The task list: the person's niwa-dispatched sessions, shown by task name.
- The conversation view for one task: a header with the task name, the first
  request, one line per burst of tool activity, and each turn's last message, in
  the order the session's own record holds them.
- Picking up tasks started after the page opened, through the page refreshing.
- The window layout this page belongs to: a list region on the left and a
  conversation region in the middle, with room left for the parts that come later.
- Reading only: the process never writes to the person's agent harness settings or
  plugins, to any session's configuration or hooks, or to any niwa instance, and
  never sends a session input.

### Out of scope

- Starting a task from bunki (the New task bar). Tasks are started through niwa for
  now; starting them from the window is a later feature.
- Replying to a session or steering it (the composer and a way to step in). This
  page is read-only.
- Answering a session's permission requests or questions (cards and a waiting
  strip). That needs a way to hold and answer requests, which is later work.
- Live updates pushed from the process to the page. This page refreshes; a stream
  of changes comes later.
- The right-hand context region, such as a task's workflow step. It stays empty
  here.
- Opening the page from another machine. The page is served for the local machine
  only; remote access is later work.
- The desktop shell. The page runs in an ordinary browser; packaging it as a
  desktop app comes later.
- Grouping or filtering the task list. The list is a plain list of names here.

## Open Questions

- How quickly a newly started task must appear, and whether the person refreshes
  by hand, automatically, or both, is for the PRD to settle.
- Which sessions count as "the person's tasks" when several niwa workspaces exist
  on one machine is for the PRD to settle.

None of these questions block the brief.
