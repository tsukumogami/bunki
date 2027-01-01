---
schema: brief/v1
status: Accepted
problem: |
  A person following many sessions in bunki sees each change late and in
  pieces, waits seconds to see a message they just sent, and is told the whole
  window is lost when one read is slow. An idle window also keeps the machine
  busy asking what bunki already knows.
outcome: |
  When a session changes, the person sees that one change soon after it
  happened and nothing else on the screen moves. Conversations they have opened
  are there at once, a sent message shows as they send it, and while no session
  changes bunki starts nothing to learn a session's state or read its turns.
---

# BRIEF: bunki window store

## Status

Accepted

## Problem Statement

A person keeps a bunki window open to follow many sessions at once and to step
in when one needs them. The window learns everything by asking on timers, and
each part of it asks separately. So when a session stops with a question, its
state changes at one moment, the line saying what it waits for arrives at
another, and its entry among the things waiting on the person at a third. Until
the last one lands, the person is reading a row that disagrees with itself.

Talking to a session feels just as slow. A message goes out and nothing shows
for up to ten seconds, long enough to wonder whether it was sent. The reply can
sit in the session's record for several seconds before the window shows it.
Going back to a session read a minute ago empties the pane and fills it again.

Trouble in one place spreads to the rest. Session names and folders come from
niwa, and when niwa is slow to list them the window can say it has lost bunki,
though the conversation on screen could still be read. A conversation bunki
can't find is asked for again every few seconds for as long as it stays open.

All of this costs work when nothing is happening. With a few dozen sessions
listed and nobody at the keyboard, bunki keeps starting niwa and koto to learn
what it already knew, and does so again for each window. Asking more often would
make the window quicker and the machine busier, so the present arrangement can
only trade one complaint for the other.

## User Outcome

The person can leave the window at the edge of their attention and believe it.
When a session stops, its row says so and says what it waits for in one step,
moments after it happened, and no other row stirs. When they send a message they
see it in the conversation as they send it, and the reply shows as it is
written.

What they were doing is left alone. Half a message stays typed, a scroll
position stays put and the selected session stays selected while others change.
A session nobody touched reads the same five minutes later. A conversation
they've already opened is there the instant they come back to it.

When something can't be read, only the part that depends on it says so, and it
recovers without a click. And while no session changes, bunki starts nothing to
learn a session's state or read its turns.

## User Journeys

### Noticing that a session stopped

A developer has twenty sessions running in one workspace and is reading one of
them when another stops to ask a question. That session's row changes once: it
now says the session is stopped and what for. The question
itself joins the list of things waiting on them as one further change, once koto
has it to give. Nothing they were reading moved.

### Holding a conversation

A developer answers a session that is waiting at its turn. The message is in the
conversation as soon as they press Send, marked as on its way until it's
accepted. The session's reply appears as the session writes it, so the exchange
reads as a conversation and not as a series of refreshes.

### Moving between sessions without losing their place

A reviewer goes back and forth between five sessions to compare what each has
done, with a half-written message in one of them. Every conversation they have
already opened is there at once when they return to it, and the other sessions
changing in the meantime disturb neither the scroll position nor the list.

### Working while niwa is slow

A developer's machine is under load and niwa takes a long time to answer. The
session list says it's out of date. The conversation they have open keeps
updating and they keep working in it. When niwa answers, the list is current
again without them doing anything. If instead they open a conversation whose
record can't be read, the window says so once and leaves it there.

### Checking what an idle window costs

A maintainer who heard the fans suspects bunki. They leave a window open on a
quiet workspace, look at what bunki started in ten minutes, and find nothing
that was run to learn a session's state or read its turns. To check a change to
the page, they make one session change and read which parts of the window were
drawn again: that session's own, and no others.

## Scope Boundary

### In

- Everything the window shows about sessions coming from one place that
  bunki keeps current: the sessions' states, what they wait for, their
  conversations, and what waits on the person.
- The window being told of a change when it happens, for every window open on
  the same bunki.
- Each part of the window holding its own state, so a change reaches only the
  parts it concerns.
- A sent message showing at once, with whether it has been accepted.
- Conversations already opened staying ready to show again.
- Each part being out of date, or unreadable, on its own.
- A way for a maintainer to see which parts were drawn again.
- The earlier bunki designs that chose asking on a timer being amended to say
  what changed and why.

### Out

- How the window looks, and any new panel or view. The same content is drawn
  from a different place.
- Running sessions inside bunki. Those bunki comes to run itself will be
  followed the same way, but starting and holding them is separate work.
- Requiring a session to be run by bunki before a message can be sent to it.
- The words and appearance of loading and failure in every part of the window,
  beyond marking which part is out of date.
- Changes to niwa or koto. What they can only be asked for goes on being asked
  for, by bunki and not by the window.
- Following sessions on another machine.
- A separate bunki per workspace. The arrangement must not stand in its way, but
  it isn't made here.
