---
schema: design/v1
status: Draft
problem: |
  bunki-core reads a session's status but throws away what it waits on,
  holds no channel a session can ask it through, and starts tasks in
  whatever permission mode the machine defaults to. To answer permission
  requests in the page it needs a way for each task it starts to hand a
  request to bunki and wait for the answer, a way to tell the kinds of
  wait apart, and a start that makes requests happen, all without breaking
  its rule that it writes only under its own directory and runs no program
  but niwa.
upstream: docs/prds/PRD-bunki-permission-requests.md
---

# DESIGN: bunki permission requests

## Status

Draft

## Context and Problem Statement

bunki-core lists tasks from `niwa sessions --json` and marks each one from
the harness's per-process status record, `<harness home>/sessions/<pid>.json`.
`core/internal/marks` decodes `status` and `waitingFor` from that record but
keeps only `status`, and maps `waiting` to Working: a task stopped on a
permission prompt, a question dialog or any other dialog reads the same as
a busy one. The PRD asks for a fifth mark, Waiting ("Waiting on you", with an
icon of its own, R1), set only from a current reading and falling to Unknown,
never Working, when the reading can't be trusted (R2), and a count of waiting
tasks in the list heading (R3).

Nothing in bunki today can answer a permission request. The harness raises
one when a call isn't already allowed by the person's rules and the session's
permission mode prompts; a `PermissionRequest` hook a plugin supplies is run
by the harness at that moment, gets the tool and its input on standard
input, and may print an allow or a deny decision, or exit with no decision,
which leaves the dialog standing in the session for a person there to
answer. The PRD's card (R4 to R10) needs exactly that: bunki shows the tool
and what it asks to do, the person chooses Allow once or Deny, the answer
reaches that one request and no other (R6), and a request answered or ended
elsewhere closes its card (R9). A card stands at most 45 minutes, then is
left to the session with a hand-off notice (R10); the page never answers on
its own.

So bunki needs three things it doesn't have. First, a hook each task it
starts carries, and a channel from that hook to the running bunki-core: the
hook's address. The address has to survive bunki restarting and the app
being updated, since a task started before keeps its plugin directory for
life (niwa records `plugin_dirs` at dispatch and re-checks them on every
retask and resume, refusing a later message if the directory has gone or
changed). When bunki isn't running, or the hook is missing or fails, the
request must stand in the session exactly as if bunki weren't there (R15,
R20). Second, a start that raises requests: niwa v0.49.0 passes no
permission mode unless told, so a machine whose default skips prompts never
raises one; bunki must start tasks so that a call the person's rules don't
allow raises a request whatever the default, while calls the rules allow
still run (R19), and keep that through every message and restart. Third, a
way to tell a permission request from a toolkit question and from other
dialogs, so a question gets a hand-off notice and never a card (R13, R14),
and a request bunki isn't holding, raised while it was closed or by a task
it didn't start, gets one too (R15, R16).

Two existing behaviours have to change. The held-message loop in
`core/internal/held` tries a held message every 10 seconds whatever the
task's mark, and niwa's follow-up stops and wakes a session, declining any
open request. The PRD reverses that: a held message is never delivered while
its task waits on a person (R12), and while a card or a hand-off notice is
showing, the message box warns that sending now declines the wait and offers
"Decline and send" or "Send when the turn ends" (R11).

All of it has to fit bunki's guarantees, amended only as far as the PRD
says (R22): bunki-core writes only under its data directory, runs no program
but niwa, attaches what it attaches to tasks only through the start it
already makes, and holds a request no longer than the card's standing time;
the build's guards (golangci rules, `readonlycheck`, the sentinel, the
strace allow-list), each self-tested, cover every new part. Answering needs
the page's per-start credential and exact Origin, and whatever carries
requests to bunki is reachable only by the person's own user account (R23).
Promptness with 20 tasks: a card or Waiting mark within 5 seconds of the
session stopping (or of the page's first load after a restart), an answer
reaching the session within 2 seconds of the click, a closed card or
cleared notice within 10 seconds (R25). No desktop notification, sound or
badge (R21). Everything works on macOS and Ubuntu 24.04, in the packaged app
and from bunki-core alone (R26), with released niwa v0.49.0 and released
harness behaviour only (R24).

Some harness behaviour this rests on is not yet measured on the route bunki
uses (a niwa-dispatched interactive session carrying a plugin-directory
hook): whether an allow returned from outside makes the action happen, how
long a held request can stand, what a follow-up does to an open request
held by a hook, and which permission mode makes a request be raised. The
design names each assumption where it is used, the measurement it rests on,
and what changes if the recorded probe finds otherwise.

## Decision Drivers

- **The page never answers on its own (R10, R18, R20).** Every path where
  bunki stops holding a request (standing time, quit, crash, missing or
  broken hook, bunki not running) must leave the request standing in the
  session, never allowed or denied by default.
- **Fail toward the session.** The hook runs inside the person's session; a
  bug in it must not block or kill the session. It must give up quickly and
  quietly when bunki isn't there.
- **The guarantees stay enforced (R22).** bunki-core still runs only niwa
  and writes only under its data directory; any new binary and any new
  channel needs a guard with a self-test, and the strace allow-list and
  `readonlycheck` keep holding the exact niwa shapes.
- **An address that outlives the process (R19).** A task keeps its plugin
  directory and permission mode for life, through retask, resume, bunki
  restarts and app updates; anything baked into the plugin directory has to
  stay valid across all of them.
- **Own-user only (R23).** The channel from hook to bunki-core must not be
  reachable by another user account or by a web page, and answering needs
  the page's credential and Origin.
- **One answer, one request (R6).** An answer carries an identity that ties
  it to the request it was shown for; a stale answer applies to nothing.
- **Released surfaces only (R24).** niwa v0.49.0's dispatch, retask and
  sessions shapes; the harness's hook contract and status record as
  measured; no new niwa feature.
- **Promptness inside the existing poll (R25).** The 5-second refresh stays;
  a card may arrive faster than a poll, an answer must reach the session in
  2 seconds.
- **Small, deletable pieces.** Like the session-record fallback, parts that
  exist only to bridge an unmeasured harness behaviour should be easy to
  remove once it is measured.

## Considered Options

Not written yet: a later /design phase replaces this line.

## Decision Outcome

Not written yet: a later /design phase replaces this line.

## Solution Architecture

Not written yet: a later /design phase replaces this line.

## Implementation Approach

Not written yet: a later /design phase replaces this line.

## Security Considerations

Not written yet: a later /design phase replaces this line.

## Consequences

Not written yet: a later /design phase replaces this line.
