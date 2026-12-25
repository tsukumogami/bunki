---
schema: brief/v1
status: Accepted
problem: |
  Nothing tells bunki that a session has asked a question, declared a wait,
  changed its mode or moved to another workflow step. bunki finds out by asking
  koto again and again, so the window is late when something does happen and the
  computer works for nothing when nothing does.
outcome: |
  A person sees a question, a wait or a mode change in the window when it
  happens, from whichever program made it. A window left open over quiet
  sessions costs next to nothing, and when bunki can't hear about changes any
  more the window says so.
motivating_context: |
  bunki is moving to one record of what the window shows, kept by bunki-core.
  That work takes the listing, waits and modes off a timer where a file on disk
  shows a change, by watching files koto never promised would move. It leaves the
  questions and the workflow steps on one, because no file koto writes today
  says that either has changed.
---

# BRIEF: Changes that reach bunki's window when they happen

## Status

Accepted

This brief frames one feature of bunki that depends on changes in koto, and
possibly in niwa. What each of those has to write is for the requirements and
the design.

## Problem Statement

A person running several agent sessions keeps bunki open to learn which of them
need something. A session may have raised a question for the person, declared that
it's waiting on something else, or been switched between working alone and
working with the person. All of that is recorded by koto, on the same computer,
by whichever terminal or program made the change. koto tells nobody.

So bunki asks. Every few seconds it starts koto to read which questions wait on
the person, for every tree of sessions on the page, and again for the workflow
step of each open conversation. One such read can take seconds on a large store.
The person pays for it twice. A question raised just after a read shows only
after the next one, and a question they've already answered from a terminal
stays under "Waiting on you" meanwhile. And a window that's merely open, over
sessions that haven't moved all afternoon, keeps starting programs that each
find nothing new.

Waits and modes are a little better off. A change to one of them moves a file in
koto's own store, and bunki can look at that file cheaply. But koto promises
only where a session's files are, never that such a change moves one, so a new
koto can make bunki late again without anything failing.

Asking less often would trade one cost for the other. A longer pause makes the
window calmer and later. The two can't both be fixed while the only way to learn
about a change is to ask.

Once bunki stops asking, a new risk comes with the calm. Today a failed read
shows on the page, because bunki made it. A change nobody announced shows as
nothing at all, and a person who trusts a quiet window leaves a session waiting
for hours.

## User Outcome

The person can treat the window as the current state of their sessions. When a
session asks them something, it's there by the time they look up. When they
answer from a terminal, the question is gone from the window by the time they
switch back. The same holds for a declared wait, for a change of mode and for
the workflow step shown above an open conversation.

They can leave bunki open all day. While nothing changes, bunki starts no
program to look for questions, waits, modes or steps, however many sessions are
listed and however long some have been waiting.

They don't have to wonder whether the window is still listening. If bunki can no
longer hear about changes, the part of the window that depends on them says it
may be out of date, keeps showing what it last knew, and comes right by itself
when the changes can be heard again.

## User Journeys

### Someone working in another window

A developer has six sessions running and is writing in an editor. One session
reaches a choice it can't make and raises a question for them. bunki shows it
under "Waiting on you" and sends its usual notification at once, so the
developer answers while the session's work is still fresh in mind, rather than
finding it on a later look. The step line above the open conversation moves on
as the session's workflow does.

### Someone who answers from a terminal

A developer sees a question in bunki, but already has a terminal open in that
session's folder and settles it there. When they return to bunki the question
is gone, and the count of what waits on them is right. They don't open it a
second time to check.

### Someone who leaves the window open

A person on a laptop leaves bunki open over twenty sessions, several of them
stopped and waiting, and goes to a meeting. Nothing changes in that time. The
laptop's battery and fans show no sign of bunki having been asked to watch.

### Someone whose koto stops telling bunki

A maintainer replaces koto with an older build, or the place koto announces
changes becomes unreadable. bunki notices, and the window says that questions
and waits may be out of date, instead of showing an empty list. The maintainer
puts the newer koto back. The window catches up with whatever happened in
between, and nobody restarts bunki.

## Scope Boundary

### In scope

- Questions raised for the person, and their being answered, withdrawn or passed
  on, whichever program did it.
- Waits a session declares, and their ending.
- Changes of a session's mode, by the person or by a program.
- The workflow step shown for an open conversation, since it comes from the same
  place and is the other thing bunki asks for on a timer.
- What bunki needs koto and niwa to promise so that a change can be noticed
  without asking, stated so that each can accept or refuse it.
- What the window says when changes can't be heard, and how it recovers.
- How bunki behaves with a koto or niwa that doesn't announce changes yet.

### Out of scope

- The window's one record and the way windows hear about it. That is separate
  work this feature builds on. This feature changes only what makes bunki read
  a question, a wait, a mode or a step again.
- The list of sessions and who started whom. bunki already looks for signs of a
  change there, and its rare check without a sign stays as it is.
- Whether a session is working or idle, and its conversation. They come from the
  agent's own records, not from koto or niwa.
- Permission requests, which already reach bunki directly.
- Making koto's own reads faster. Fewer reads make a slow one matter less, but a
  slow read stays slow.
- Changes made on another computer that shares a session store. Nothing on this
  computer happens when they're made.
- Telling programs other than bunki. What koto writes may serve them, but no
  other reader's needs are weighed here.

## References

- `docs/notes/core-koto-reads.md`: how bunki reads questions, waits, modes and
  steps from koto today.
- `docs/notes/core-guards.md`: what bunki-core may read, write and run.
