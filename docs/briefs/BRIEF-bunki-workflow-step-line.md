---
schema: brief/v1
status: Accepted
problem: |
  A developer following a task in bunki's page can read what the task said and
  did, but when the task runs a koto workflow they can't see which step it's on
  or which steps it has already passed. Finding out means leaving the page and
  asking koto from a terminal opened in that task's own workspace folder.
outcome: |
  Beside a task that runs a koto workflow, the developer sees the step it's on
  and the steps it has passed, each with the time koto recorded, without leaving
  the page. A task with no workflow shows no step line, and when the step can't
  be read the page says so rather than showing an old one.
---

# BRIEF: bunki workflow step line

## Status

Accepted

## Problem Statement

bunki's page lists a developer's niwa-dispatched tasks and shows each task's
conversation: the prompts, one line per burst of tool calls, and each turn's
closing message. That's enough for a task that is just a conversation. Many
tasks aren't. A task started as a shirabe skill, such as one that scopes a
feature or works an issue, runs a koto workflow, and the workflow is where its
progress actually lives. koto knows the task has finished intake, is three steps
into a chain, and entered its current step twenty minutes ago. The conversation
doesn't say any of that in a form a person can pick out; the step changes are
buried among tool calls.

So a developer who wants to know "how far along is it?" leaves the page. They
find which workspace folder the task runs in, open a terminal there, and ask
koto, because koto answers from the workspace it's called in. With several
skill-driven tasks running at once, that check repeats for each one, every time
the developer wants to know where a long-running task stands.

## User Outcome

A developer opens bunki's page, picks a task that runs a workflow, and reads
where it stands: the step it's on now, and the steps it has passed, in order,
each with the time it was reached. The times are koto's own, so they agree with
what koto would print from a terminal. They learn how far along the task is
without opening a terminal or knowing where the task's workspace folder lives.

A task that runs no workflow looks exactly as it does today. When bunki can't
read a task's step, because koto isn't reachable or its record can't be read,
the page says the step can't be read; it never shows a step that may no longer
be true. The developer can trust that a step on the page is the current one.

## User Journeys

### Checking how far a skill-driven task has got

A developer started a task as a shirabe skill an hour ago and comes back to it.
They open bunki's page and select the task. Beside it they see the step the
workflow is on and the steps it has already passed, each with its time, and the
times match what koto records for that task. They can tell from the list of
passed steps that the task is past its early steps and into the work, without
any count of steps shown.

### Looking at a task that runs no workflow

The same developer selects a different task, one they started as a plain
request with no skill behind it. The page shows its conversation as before and
no step line at all: no empty box, no "no workflow" placeholder that suggests
something is missing.

### Reading a task when its step can't be read

The developer selects a skill-driven task while bunki's read of koto fails, for
example because the koto program can't be run or its record for the task can't
be read. The page shows the conversation and, where the step line would be, a
short note that the step can't be read. It doesn't keep showing the step from
an earlier successful read. When the read works again, the step line returns.

## Scope Boundary

**IN:**

- Showing, for a task that runs a koto workflow, the current step and the steps
  it has passed, each with the time koto recorded for it.
- Showing nothing extra for a task that runs no workflow.
- Saying plainly that the step can't be read when bunki's read of koto fails,
  with no stale step left on screen.
- bunki-core reading this from koto as already installed (koto 0.48.0 and niwa
  0.49.0 or later), including when koto keeps its state in its cloud backend
  and only answers from the task's workspace folder.
- Keeping bunki-core read-only, with its guards admitting the koto read as
  narrowly as they admit niwa today.
- Fitting the step line beside the start-and-talk work being built in parallel
  in the same core and page; whichever lands second fits the first.

**OUT:**

- Any count or fraction of steps ("3/5"), progress bar or percentage. The page
  shows step names and times only.
- Grouping or banding the task list by state, and a separate work panel.
- Starting tasks, replying to them, messaging them, or answering their
  permission requests.
- Any change to koto, niwa or shirabe, or depending on an unreleased version of
  them. If koto's read proves unreliable from the app, that finding is reported
  rather than worked around.
- Refusing instance names that contain `+` (tracked as tsukumogami/bunki#10);
  this work assumes that fix.
- Packaging bunki as a desktop app.

Two things are left to the design on purpose, and its pull request names both:
where in the page's layout the step line sits, and how bunki-core runs koto so
the answer comes from the task's own workspace folder when koto keeps its state
in its cloud backend.
