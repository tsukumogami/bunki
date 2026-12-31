---
schema: design/v1
status: Current
problem: |
  bunki-core has the parts to run Claude Code sessions itself: a session
  manager, a package that drives one process, a holder for the requests a
  session makes, and a store for messages that wait. Nothing joins them. Joined
  as they stood, a first message would count as sent before it was written, a
  message could reach a session twice or out of order, and an interrupt could
  stop a turn the person never saw.
decision: |
  `core/internal/hostproc` joins the manager to `core/internal/child`. A send
  returns once the message is written to the process, or once it's queued while
  a turn runs. `child` numbers its turns, and an interrupt names the one it's
  for. A message sent during a turn waits in the store that niwa's sessions
  already use. One function builds the environment a session gets.
rationale: |
  The manager's log can only be right about the first message if a send's answer
  means something, and only `child` knows when a line was written. Turn numbers
  settle what an interrupt or a decline covers without comparing texts or times.
  Using the store that exists lets the page show a waiting message and take it
  back, and keeps it over a quit, with no second queue to explain.
---

# DESIGN: running bunki's own sessions through one path

## Status

Current

The parts are built in the order under Implementation Approach. No session runs
this way in a released bunki: niwa's library has no client here yet, and nothing
in the program, no setting, flag or variable, can give the manager one.

## Context and Problem Statement

`core/internal/sessions` starts, stops and restores sessions, and logs each step.
It drives a process through two interfaces, `Processes` and `Process`.
`core/internal/child` runs Claude Code and reads its stream. `permreq.Hosted`
holds a request until a person answers it. `core/internal/held` keeps a message
until a session can take it.

Joining them has to settle what a send promises, where a message waits while a
turn runs, which turn an interrupt stops, and what the person is told when a send
fails halfway.

## Decision Drivers

- Each message a person sends arrives once, in an order they can predict.
- The page never says a message was sent when nobody knows that.
- A request the person never saw isn't declined by a message.
- niwa's library is called by the session manager and nothing else.
- What a session is given holds neither the API's credential nor anything that
  makes it pass for another session.

## Considered Options

- **A message during a turn waits in the process.** The page couldn't show it or
  take it back, and a quit would lose it.
- **The manager waits for the turn to end before it sends.** A send would hang for
  as long as a turn takes, and the manager would need a queue of its own.
- **An interrupt stops whatever runs.** With a message queued in the process, the
  next turn starts by itself, so the interrupt could stop the wrong one.
- **The adapter inside the manager.** The manager is written against two
  interfaces, and its tests drive it with made-up processes. The code that turns
  one package's types into the other's is easier to test by itself, with a real
  process.

## Decision Outcome

`core/internal/hostproc` joins the manager to `child`, and the manager keeps its
two interfaces. `child` answers a send when the message is written or queued, and
numbers its turns. The held-message store is the one place a message waits. The
API's routes decide which of the two a message gets.

## Solution Architecture

### What a send promises

`Process.Send` returns nil in two cases:

- No turn is running: the whole text has been written to the process's input.
  That doesn't say Claude Code has read it. The first message is always this
  case.
- A turn is running: the text is queued in the process, and is written when the
  turns before it have ended. The send doesn't wait for that.

It returns an error as soon as the process exits or is being ended.

### Where a message waits during a turn

In the held-message store, as for niwa's sessions. Two cases still queue in the
process: a turn that starts between the route's look and the send, and a message
that declined a request whose turn didn't stop in time. If the process ends
first, `child` reports the texts it never wrote, and they're handed back as a
held message. One it had begun to write, with nothing heard from Claude Code since,
may have arrived: that one is handed back too, says so, and is never sent again
unasked. A bunki-core that is killed outright loses those.

### What the send route looks at, in order

1. The mode "Send when the turn ends": the message goes into the store.
2. A request is open: "Decline and send" declines it, and the message is sent.
   Any other message goes into the store.
3. "Interrupt and send" with nothing open: the turn is stopped, and the message
   sent.
4. The session is working, or a plain send finds an earlier message still held:
   the message goes into the store. "Decline and send" comes here too when its
   request has just ended and the turn still runs.
5. Otherwise the message is sent.

With a message A held and a request open, a message B that declines the request
goes at once. A stays held, where the person can see it and take it back, and
goes after B's turn. "Send when the turn ends" joins B to A instead, A first, and
leaves the request open. That's what happens in niwa's sessions.

The fourth look differs from niwa's sessions in one way. There, a plain send
overtakes a held message; here it's joined to it. Only texts a person sent from
the window are joined, never one from a program.

### Which turn an interrupt stops

`child` numbers a process's turns from 1. The number is on each `TurnStarted` and
`TurnEnded` event and on each request. An interrupt names the turn it's for, and
is refused for any other. Declining covers the requests of turns up to the one
being stopped. So a message that was already queued in the process keeps its
place, and its turn's requests open cards of their own. A turn Claude Code starts
by itself has no number, so no interrupt can name it.

### What the person is told

| What happened | What the page gets |
|---|---|
| Sent, nothing was open | delivered |
| The request declined, the message sent | delivered, and that a request was declined |
| Declined, the turn not stopped | "The request was declined, but the turn hasn't stopped yet. Your message comes after it." |
| Declined, the send failed | "The request was declined, but bunki can't tell whether your message arrived. Check the conversation before you send it again." |
| The send failed, nothing declined | "bunki can't tell whether your message arrived. Check the conversation before you send it again." |
| The process ended before a queued message was written | the message back, unsent |
| It ended when a queued message may have arrived | the message back, and that bunki can't tell whether it arrived |
| The session is working | held |
| The session can't take a message | why, ending "Nothing was sent." |
| The message starts with `/compact` or `/clear` | that a message can't, ending "Nothing was sent." |
| bunki couldn't open its own sessions, and this may be one | that, ending "Nothing was sent." |

### The process a leftover belongs to

An earlier bunki can leave a process behind. Ending it needs the path of the
program it runs, to be sure it's the right one, so the session log's line for a
started process has that path. A log from before that has none, and then the
`claude` on bunki's own search path is used. If it's a different one, the process
isn't confirmed and is left alone.

### The session's environment

`hostproc.Env` makes it from bunki-core's own. It leaves out `BUNKI_` variables,
any entry that holds the credential, and the variables that identify or connect
to the Claude Code session bunki-core was started from. A person's settings, such
as `CLAUDE_CONFIG_DIR`, stay. niwa composes the final environment from it, so
`child` checks that one too and refuses `CLAUDECODE` and `CLAUDE_CODE_ENTRYPOINT`.

bunki-core's own environment is never changed. niwa's library reads it to tell
whether an agent's session is behind a launch.

### How a workspace is spelled

One workspace can be reached by two paths. `permreq.Hosted` compares the page's
workspace with the session's, so it keeps the spellings it was given for a
session, the log's and the task list's, and takes a page's word with any of them.
They all belong to that one session. A word that names another workspace is still
refused.

### Whose a session is

niwa must never get a message or a removal for a session bunki runs: it would start a
second process on the same conversation, or remove a session that's running. One
function decides whose a session is, and every route that acts on one asks it. It goes
by niwa's id and then by the session's own, so a log that lost niwa's id is still
found. The few cases it still gets wrong are in
`docs/notes/core-own-sessions.md`.

When the manager can't be opened, bunki goes on without it. Reading, starting and
answering niwa's sessions work as before. Nobody can say then which sessions are
bunki's own, so no message and no removal goes to any, and messages already held keep
waiting. bunki-core's log names the folder to look at. The next start tries again.

## Implementation Approach

1. `child`'s send, the adapter, the environment, and the program's path in the log.
2. Turn numbers, and what an interrupt and a decline cover.
3. The send and answer routes, the delivery of held messages, and the function
   that joins the parts, with a test of the whole way through a scripted process.
4. What the page says of a question a message closed.

## Security Considerations

A session gets neither the API's credential nor the name of bunki's plugin
folder. `child` refuses a launch that holds either, whatever niwa composed. An
exit's reason is logged as the status or signal, or in bunki's own words, since
what Claude Code prints can quote the conversation. Only a click on the page marks
an answer as the person's; a message that declines a request isn't one.

## Consequences

### Positive

- The first message's log line is true: it's written after the message was.
- One store holds waiting messages for both kinds of session.

### Negative

- A send that has to stop a turn first can take about 10 seconds, and other
  actions on that session wait for it.
- A message queued in a process is lost if bunki-core is killed.
