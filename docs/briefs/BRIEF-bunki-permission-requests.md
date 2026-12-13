---
schema: brief/v1
status: Draft
problem: |
  A task started from bunki's page that stops on a permission request reads
  Working in the list, and only a terminal attached to the session can answer
  it. A task waiting on a toolkit question, or on a request raised while bunki
  was closed, shows no sign in the page, so the person keeps watching a terminal.
outcome: |
  A person working from bunki's page sees every task that waits on them,
  allows a permission request once or denies it there and watches the task
  carry on, and for a wait the page can't answer is told exactly where to
  answer it, without keeping a terminal open to find out.
---

# BRIEF: bunki permission requests

## Status

Draft

## Problem Statement

bunki's page lets a person start a task from a sentence, watch its
conversation, and reply when its turn ends. Every task it starts is an
interactive session niwa dispatched in the background, and the harness's
own permission prompts still apply to it: when the session wants to run a
command or edit a file its rules don't already allow, it stops and asks.

Today that stop is invisible where the person is looking. The list marks a
session held on a permission prompt as Working, the same as one that is
busy, because the page has no way to tell the two apart beyond the
harness's status and nothing to answer the prompt with. The person finds
out only when the task seems to take too long, and the only place to answer
is a terminal attached to the session with the harness's own interface,
which is exactly the second tool the page was meant to replace.

Two more kinds of wait leave the person just as blind. A toolkit question,
a question a shirabe workflow puts to the person as a dialog in the
session, stops the task the same way, and the page shows nothing. A
permission request raised while bunki was closed has nobody in the page to
hand it to, so when the person reopens the app the task looks busy and
the request is still standing in the session, unseen.

The cost is time and trust. A task that waits unseen for an hour can be
retired by the harness's background supervisor, and a person who can't
tell a waiting task from a working one goes back to watching terminals.

## User Outcome

A person who works from bunki's page sees, in the task list, every task
that is stopped and waiting on them, told apart from tasks that are
working. When a task asks permission, they open it, read what it wants to
do, and allow it once or deny it right there; the session then carries on,
with the action or without it. When they send the task a message while it
is asking, they decide whether the message turns the request down or waits
for the turn to end.

When a task waits on something the page can't answer, a toolkit question
or a permission request raised while bunki was closed, the person still
sees it marked as waiting, and the page tells them where to answer it.
Once they answer it there, the mark and the notice go away. No desktop
notification is raised for any of this: the mark in the window is the
signal.

## User Journeys

### A permission request answered in the page

A person has two tasks started from the page and is reading the first. The
second task tries to run a command its rules don't allow. The person sees
the second task marked in the list as waiting on them, opens it, and finds
a card naming the tool and the command. They choose Deny, and the session
is told no and carries on without it. Later the same task asks again; they
choose Allow once, and the command runs.

### A message sent while a request waits

A person has a task open with a permission card showing and decides to
redirect the task instead of answering. When they send a message, the page
first says that sending now turns the pending request down. They either
send anyway, and the card closes as declined and the session acts on the
message without running the request, or choose to deliver the message when
the turn ends, and the card stays open and the session keeps waiting.

### A request raised while the app was closed

A person quits bunki while a task works. The task reaches a permission
request with nobody in the page to take it. When the person reopens bunki,
the task is marked as waiting, and its conversation shows a notice saying
the request is waiting in the session and how to reach it there. They
answer it there and the notice clears. When that same task asks again,
with bunki now running, the new request arrives as a card in the page.

### A toolkit question

A person runs a task as one of shirabe's skills, and the workflow puts a
question to them as a dialog in the session. The task is marked as waiting,
and its conversation shows a notice, not a card, saying a question is
waiting and where to answer it. They follow it, answer the question there,
and see the notice clear once the session moves on.

## Scope Boundary

**In:**

- A mark in the task list for a task stopped on a permission request, a
  toolkit question, or a permission request the page can't answer.
- A permission card in the task's conversation naming the tool and what it
  asks to do, offering Allow once and Deny, and the session carrying on
  either way.
- Sending a message while a card is open: the warning, the decline-and-send
  path, and the hold-until-the-turn-ends path.
- A hand-off notice for a toolkit question and for a permission request
  raised while bunki was closed, saying where to answer it, and clearing
  once the wait ends.
- What a card does once its request has been answered elsewhere, has moved
  on, or has stood longer than the session can hold it.
- Whatever bunki must change in how it starts a task so that a permission
  request is raised and reaches the page at all.

**Out:**

- Allow always, or any change to the person's permission rules from the
  page.
- Answering a toolkit question in the page. The page hands it off; a
  second answer channel for questions is later work.
- Desktop notifications, sounds, or badges outside the window.
- Permission requests from sessions bunki didn't start, such as a lead
  started through niwa outside the app. They can be marked, but no card is
  offered for them.
- Running the recorded probe of whether an allow from outside a background
  session works on the route bunki uses. That probe is separate work; this
  feature names what it assumes and what changes if the probe finds
  otherwise.
- Showing which workflow step a task is on, and packaging changes beyond
  keeping whatever bunki adds reachable after an app update.

## Open Questions

- Whether an allow sent from outside a background session reaches the held
  request so the action then runs, on the route bunki starts tasks with, is
  still unmeasured. The PRD and design carry it as a named assumption.
