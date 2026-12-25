---
schema: brief/v1
status: Accepted
problem: |
  A session's conversation in bunki reads like a log: newest at the top, a label
  over every entry, and runs of tool calls shown only as a count. Nobody can see
  there what the agent is doing, what a tool call did, or what the session's own
  agents said, so people go to the terminal to find out.
outcome: |
  A person reads a session's conversation as they'd read any chat, sees what the
  agent is doing now and what each step did, and opens the detail they want
  beside the conversation, putting it away when they're done with it.
motivating_context: |
  The window's one record of what it shows is being built, and with it the page
  stops asking for the conversation on a timer. That is the first moment the
  conversation can be drawn afresh without what a person reads moving under them.
---

# BRIEF: A conversation that reads as a conversation

## Status

Accepted

## Problem Statement

Someone who opens a session in bunki wants to know three things: what was asked,
what the agent answered, and what it did in between. The conversation makes each
of them hard to get.

- **It reads backwards.** The newest entry is at the top and the message box
  above it, so following an exchange means reading up the page, one entry at a
  time.
- **Nothing tells the person's words from the agent's at a glance.** Each entry
  carries a label naming its kind and a time written for a machine. On a wide
  window a line of prose runs the whole width.
- **What the agent did can't be seen.** A run of tool calls shows as a number and
  the tools' names. Which command ran, which file changed, whether it worked and
  what it printed are all in the session's record, and bunki reads past them.
- **The workflow's steps take the conversation's room.** Their history opens above
  the first message and pushes it down.
- **The session's own agents are invisible.** A session often hands parts of its
  work to agents of its own. In bunki each is one more tool call.

So a person who wants to check a session's work leaves the window for a terminal,
and the window can't replace it.

## User Outcome

A person reads a session from top to bottom, as they'd read a chat: their own
messages stand apart from the agent's, the lines are short enough to read, and
the message box is always in the same place. While the agent works they can see
what it's working on. When something it did matters, they open it and it appears
beside the conversation, which stays where it was. When it no longer matters they
put it away and the conversation has the room back. It's the same for a session
bunki didn't start.

## User Journeys

### Catching up on a session after an hour away

A developer comes back to a session they left working. They open it and land at the
newest message, directly above the message box. They scroll up to where they left
off and read down, and what arrives in the meantime doesn't move the line they're
on. They finish knowing what the agent did and what it said.

### Checking a result that looks wrong

The agent says the tests pass, and a developer reviewing its work doubts it. They find the row for the
test run in the conversation, open it, and read what was run and what it printed
beside the message that claims it. They finish able to agree or object without a
terminal.

### Following an agent the session started

A session has handed out two pieces of work, and the developer who started it wants
to know how they stand. They see both agents in the
conversation, one finished and one working, opens the working one and reads its
conversation while the main one stays beside it. They finish knowing what was
asked of the agent and how far it has come.

### Making room to read

A developer reading a long answer on a small screen has the sessions list and the side pane both open.
One press on the conversation's header gives the conversation all the width, with
the count of what waits on them still in sight, and another brings everything back
as it was.

### Opening a session whose detail is gone

A developer looking for an old decision opens a session started from a terminal
weeks ago. The conversation is
there, but the record of one tool call has been removed since. They open its row
and read, in plain words, that the output can't be shown any more. They finish
knowing that nothing else is wrong, and they're never shown some other call's
output.

## Scope Boundary

### In

- The order, look and width of the conversation, and the place of the message box.
- What the agent is doing now, what each tool call ran or touched, and how it
  ended.
- A session's own agents: which there are, how each stands, and its conversation.
- A side pane for agents, a tool call's output and the workflow's steps, with its
  width, folding, maximizing and what bunki remembers of it.
- One button that gives the conversation all the width and takes it back.
- What each part says when a session's record lacks what it would show.

### Out

- The message box's own words and keys, and what a message does to a session
  that's working. That is separate work; here the box only keeps its place.
- The sessions list, the title bar and the raised sheet the conversation sits on,
  which are being built already.
- Questions and permission requests in the pane. They keep their place in the
  conversation and on the Waiting screen.
- Messages a session gets from other sessions. bunki doesn't show them today, and
  showing them is work of its own.
- Writing to a session's agent. The conversation is where a person writes.
- How soon and by what means the window learns that something changed.

## References

- [The window's look](docs/wireframes/visual-design/index.html)
- [What a page may read, and what it leaves out](docs/prds/PRD-bunki-read-only-page.md)
