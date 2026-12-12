---
schema: brief/v1
status: Accepted
problem: |
  bunki's page shows a task's conversation but gives the person no way to act
  on it. Starting a task, finding which task has stopped and wants them, and
  replying or redirecting a running task all still happen in a terminal or in
  the harness's own interface, so the person keeps a second tool open.
outcome: |
  A person starts a task from a sentence in the page, watches it work, sees
  which tasks wait on them, replies when a turn ends and messages a task that
  is still working, without opening the harness's interface. When the page
  can't do what they asked, it says why and keeps what they typed.
---

# BRIEF: bunki-start-and-talk-to-task

## Status

Accepted

## Problem Statement

bunki today is a page that reads. bunki-core lists a person's agent tasks and
shows a task's conversation: the request, one line per burst of tool calls,
and each turn's closing message. That's where its usefulness stops. Everything
the person wants to do about what they read happens somewhere else.

To start a task they open a terminal, change into a workspace and run
`niwa dispatch` with the right flags. To learn which of their tasks has
finished a turn and is waiting on them, they look in the harness's session
list, because the page shows no difference between a task that's working and
one that has stopped. To answer a task, or to tell a working task it's going
the wrong way, they go back to a terminal or attach the harness's interface
to the session. With one task this is a detour. With several it's the reason
the page doesn't get used: it can show the work, but the person can't do
anything from it, so they keep the other tools open and switch between them.

There's a second, quieter gap. The page has no sense of what the person was
in the middle of when something fails. If the process behind the page stops,
or niwa refuses a request, nothing tells the person, and nothing they typed
is kept for them to try again.

## User Outcome

A person who uses bunki can run their agent work from the page. They type
what they want in a sentence, pick one of the workspaces on their machine,
choose whether the task runs as a plain request or as one of shirabe's
skills, and the task starts. Its conversation arrives as it happens. In the
task list they can tell at a glance which tasks are working and which have
ended a turn and wait on them. They reply to a task when its turn ends, and
they can send a message to a task that's still working, choosing to stop the
turn now or to have the message delivered when the turn ends.

None of it sends them to the harness's own interface or to a terminal. When
the page loses the process behind it, or niwa refuses what they asked, the
page says what happened and keeps what they typed, so they aren't left
guessing whether a message went anywhere.

## User Journeys

### Starting a task from a sentence

A person with two niwa workspaces on their machine and the harness's own
interface closed wants a bug fixed in one of them. They open the page, type
one sentence into the new-task box, see both workspaces offered, pick the
second, and start it. The task appears in the list and its first messages
arrive within seconds, without a reload. A second time, they pick one of
shirabe's skills to run the sentence as, and the session runs that skill
from its first turn.

### Seeing which task waits and answering it

A person has two tasks running and is reading one of them. The other ends its
turn with a question. Without opening it, they see it marked in the list as
waiting on them. They open it, read the closing message, type a reply, and
see the session pick the reply up and carry on.

### Redirecting a task that is still working

A person watching a task sees it head the wrong way partway through a turn.
They type a correction and choose to interrupt: the turn stops and the
session acts on the correction. Later they think of something it should do
next and send it without interrupting. The page shows the message as waiting,
and once the turn ends the session gets it and acts on it.

### Talking to a task the app didn't start

A person started a lead, a task that hands work out to other tasks, from a
terminal with niwa. It shows up in the page's list like any other task. When
its turn ends, they send it a message from the page and see the lead act on
it.

### Finding out something went wrong

A person has the page open when the bunki process behind it stops. The page
says it lost its source and stops showing any task as working, rather than
leaving stale marks. Another time, niwa refuses a reply they sent; the page
shows the reason niwa gave, and what they typed is still in the box.

## Scope Boundary

### In

- Starting a task from the page: a sentence, a workspace chosen from the
  workspaces niwa knows on the machine, and a choice of running it plain or
  as a shirabe skill. Every task the page starts is started through niwa as
  an interactive session.
- The conversation of a running task arriving as it happens.
- A mark in the task list for tasks that have ended a turn and wait on the
  person, and for tasks that are working.
- Replying to a task whose turn has ended, and sending a message to a task
  mid-turn, either interrupting it or holding the message until the turn
  ends. Replies and messages go through niwa's follow-up command, for tasks
  the page started and for tasks started through niwa elsewhere.
- Saying so on the page when the process behind it is gone or niwa refuses,
  and keeping what the person typed.
- The requirements for two later features that build on this one, so they
  need only a design: making a workspace from the page, and answering a
  permission request in the page with notices for waits the page can't
  answer.
- Where the app keeps its own files and how it finds the installed tools,
  since this is the first feature that needs either.

### Out

- Building the workspace-making flow and the permission card. Their needs
  are written down here; their designs and code come later.
- Showing which workflow step a task is on.
- Packaging the app as an installable desktop program.
- Answering a toolkit question in the page. A task waiting on one is handed
  off to where the question can be answered.
- Desktop notifications. A waiting task is marked in the task list and
  nowhere else.
- Buttons that switch a task between running with the person and running on
  its own. "Stepping in" means opening a running task and sending it a
  message.
- Starting a lead (the coordinate entry), "allow always" for permissions,
  and a per-task record of where each wait was answered.
- Stopping a task and cleaning up its workspace instance.
- Tasks on another machine.
- Anything that needs a niwa, koto or shirabe release that hasn't shipped.
  niwa v0.49.0 is the oldest niwa the feature supports.
