---
schema: design/v1
status: Current
problem: |
  bunki-core reads a session's status but throws away what it waits on,
  holds no channel a session can ask it through, and starts tasks in
  whatever permission mode the machine defaults to. To answer permission
  requests in the page it needs a way for each task it starts to hand a
  request to bunki and wait for the answer, a way to tell the kinds of
  wait apart, and a start that makes requests happen, all without breaking
  its rule that it writes only under its own directory and runs no program
  but niwa.
decision: |
  Each task bunki starts is dispatched with `--permission-mode default` and
  a plugin directory at a fixed path in bunki's data directory, whose
  `PermissionRequest` hook runs bunki-core in a `hook` mode found through a
  pointer file bunki-core rewrites at each start. The hook connects to a
  unix socket in the 0700 data directory and holds the request until the
  person answers on the page's card, the request ends elsewhere, or 45
  minutes pass; every failure exits 0 with no output, leaving the request
  standing in the session. The Waiting mark and the kind of wait come from
  the harness status record's `waitingFor`; any wait bunki doesn't hold gets
  a hand-off notice with the attach command, and held messages wait out
  every wait.
rationale: |
  A unix socket in the owner-only data directory authenticates both ends to
  the person's account and tells each side at once when the other is gone,
  so the request falls back to the session on every failure, which no TCP
  or file-spool channel gave as cheaply. Running bunki-core itself as the
  hook ships no new binary, and a fixed plugin path with a rewritten pointer
  keeps every task's address valid across restarts and updates while niwa
  re-checks it. An explicit `default` mode raises requests whatever the
  machine's default, and niwa's existing retask declines a wait when the
  person chooses to send now, so no new niwa shape is needed.
upstream: docs/prds/PRD-bunki-permission-requests.md
decision_provenance: inline-resolved
---

# DESIGN: bunki permission requests

## Status

Current

Since this design, the list of programs bunki-core runs grew by one, koto, in one
shape only: `koto session list --execution-dir <folder>`, run from a session's
instance folder to read the step its running workflow is at, and started only
by `core/internal/kotorun`. That added nothing else to what it
runs. The workflow step line design has the reasons.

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
dialogs, so a question gets a hand-off notice and never a card (R13, R14;
since bunki#234 a question the page can answer has a question card instead),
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

Some of the harness behaviour this rests on was measured on the route bunki
uses (a niwa-dispatched interactive session carrying a plugin-directory
hook) while this design was written: an allow returned from outside makes
the action happen, a 3-hour hold stayed alive, and a task started in
permission mode `default` raised the request. Others are not yet measured
there, chiefly what a follow-up does to an open request a hook holds and
what the harness does with the hook when a person answers in the session.
The design names each assumption where it is used, the measurement it
rests on, and what changes if the recorded probe finds otherwise.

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

### Decision 1: How a request reaches bunki-core and its answer gets back

Delegated to /decision.

Each task bunki starts has to carry a hook that hands its permission
requests to the running bunki-core and waits for the person's answer. niwa
v0.49.0 records a task's plugin directories at dispatch as plain paths and,
on every retask and resume, checks only that each still exists, is a
listable directory that isn't world-writable, and holds a valid
`.claude-plugin/plugin.json`. So the directory's path has to stay valid for
the task's whole life, through bunki restarts and app updates, while the
bunki-core executable moves on some install routes (the tarball route
removes old version folders on upgrade) and the app's resources don't
exist at all when bunki-core runs on its own. `appdata` makes only 0700
directories and 0600 files, so nothing bunki-core writes can be executable.

The hook event is measured on the route bunki uses. In a niwa-dispatched
task carrying a plugin through `--environment` `plugin_dirs`, on Claude
Code 2.1.346 in permission mode `default`, a `PermissionRequest` hook that
printed an allow decision made the call run, recorded with source `hook`;
an outside deny reached the session in 0.18 seconds and the session carried
on; while the hook holds, the harness's own dialog stands in the session as
well, and the first answer wins (a person's Yes in an attached terminal
beat the outside allow); a stopped session's hook gets SIGTERM about 0.16
seconds later; a 3-hour hold stayed alive.

Key assumptions:

- A `PermissionRequest` hook that exits 0 with no output leaves the dialog
  standing for a person in the session. Every give-up path rests on it.
- When a person answers in the session's own dialog while the hook holds,
  the harness ends the hook, as it does when the session stops. This is not
  measured. If the harness leaves the hook running, the card still closes
  when bunki sees the session move past the request (decision 4's second
  check), and the 45-minute limit is the last backstop; a late answer from
  the card is ignored by the harness, since the first answer wins.
- A hook command runs as the session's user, outside the Bash sandbox, so it
  can connect to a unix socket under the person's home.
- The data directory's path fits the unix socket limit (104 bytes on macOS,
  108 on Linux) for bunki-core's bind; default paths are 40 to 75 bytes.
- Starting the bunki-core binary per request is cheap: about 2.7 ms and
  7.4 MB measured with a 3 MB stand-in page. The real page is to be
  measured again.

#### Chosen: bunki-core's own `hook` mode over a unix socket in the data directory

The hook is a `PermissionRequest` command hook with matcher `*`. It fires
only when the harness would prompt, so calls the person's rules allow run
untouched.

bunki-core writes a plugin directory, `<data dir>/plugin`, through `appdata`
at every start: `.claude-plugin/plugin.json` (name `bunki`) and
`hooks/hooks.json`. Its content depends only on the data directory's
absolute path, which it names quoted, and is rewritten at every start when
it differs, so the path bunki gives niwa stays valid for every task's life,
across restarts, app updates and bunki-core run on its own, and a changed
copy is put back at the next start. The hook command reads a pointer file,
`<data dir>/hook-path`, which bunki-core rewrites at each start with its
own absolute executable path; if the pointer names an executable, the
command changes to the data directory and runs it as `bunki-core hook`,
then exits 0 whatever the program's status, otherwise it exits 0. The
command never takes its exit status from the program, because the harness
reads exit status 2 from a hook as a deny, and a Go program exits 2 on a
fatal runtime error. After an update, the next start points every older
task at the new binary; between the update and that start a dangling
pointer only means the request stands in the session.

`bunki-core hook` branches first in `main`, before flag parsing and before
`appdata.Open`, so it never takes the data directory's lock. It reads the
hook's input from standard input (size-capped), dials `hook.sock` relative
to its working directory with a short timeout, sends the request and waits.
On an answer it prints the decision and exits 0; on a refused or missing
socket, a closed connection, a timeout, SIGTERM, its parent process going
away, a recovered panic or any error it prints nothing and exits 0.

bunki-core listens on `<data dir>/hook.sock` through a new `appdata`
method that removes a stale socket under the lock and binds. The data
directory is 0700 and owner-checked, so only the person's account can bind
or connect, both ends are authenticated to that account, and no web page
can reach a unix socket. One connection carries one request.

This follows the drivers directly. A refused connection tells the hook in
microseconds that bunki isn't there, and a closed one tells bunki-core the
hook is gone, so every failure falls toward the session. Request contents
stay in memory. No new binary ships: the hook is the bunki-core every
package already builds, signs and checks.

#### Alternatives Considered

- **A separate `bunki-hook` binary over the same socket.** The channel,
  wire, plugin directory and pointer are the same; only the program the
  pointer names differs, and bunki-core's own binary would hold no dial at
  all. Rejected because it adds about ten packaging and check edits now, and
  doubles every per-binary build, signing, architecture and version check
  later, while a missing second binary would show only as requests silently
  standing. It protects no guarantee the PRD states. It stays the fallback
  if the owner wants a dial-free bunki-core binary for its own sake;
  switching changes only what `hook-path` names.
- **The hook reaching bunki-core's TCP loopback port with a hook
  credential** (the harness's `http` hook, or a hook program with a key
  file). Rejected because every local account can reach loopback TCP, and
  the `http` hook can't check who listens: another account holding port
  7471 while bunki is down would receive request contents and could answer
  allow. It also needs a newer harness and can be switched off by settings.
  A key-file variant only rebuilds what the 0700 directory already gives.
- **A spool directory of request and answer files.** Rejected because it
  needs a second writer in the data directory outside the lock, a change to
  how `appdata` keeps a second bunki-core out, and polling, and it leaves
  tool input, file contents included, on disk after a crash.
- **A symbolic link in the data directory to the bunki-core executable,
  named directly in `hooks.json`.** It would drop the pointer file and the
  shell line. Rejected because `appdata` writes only regular files, so it
  would need a new kind of write, and a dangling link fails as an exec
  error whose exit status the harness reads, where the shell line always
  exits 0.

### Decision 2: The permission mode tasks start in

Resolved inline.

niwa v0.49.0 takes the mode from `dispatch --permission-mode` when given,
otherwise from the host's `dispatch_permission_mode`, otherwise from the
workspace's bypass posture, and otherwise passes none, leaving the person's
own default. On a machine set to skip prompts that raises no request: the
permission-route spike saw a bypassed task run the tool with no request and
the hook never start. The mode is recorded at dispatch: retask keeps it and
refuses with `policy-tightened` only when policy has become stricter; resume
launches with the stricter of the recorded and current modes.

Key assumptions:

- The permission-route probe ran its hook in mode `default` and the request was raised.
  If it later turns out another prompting mode is needed, the constant
  changes; nothing else in this design depends on which one.
- A host whose `dispatch_permission_mode` is `plan` makes retask refuse with
  `policy-tightened`; bunki shows niwa's refusal as it does today.

#### Chosen: `--permission-mode default` on every dispatch

Every `niwa dispatch` bunki runs carries `--permission-mode default` as
constant words in its one dispatch shape. `default` prompts for every call
the person's allow rules don't cover and runs those they do, which is what
R19 asks for. No mode that asks is stricter (`plan` and `dontAsk` refuse
calls rather than ask), and resume takes the stricter of the recorded and
current modes, so a later policy change can't loosen it. A constant keeps `readonlycheck`'s word rules and
the strace allow-list exact.

#### Alternatives Considered

- **Leave the mode unset.** Rejected: a machine whose default skips
  prompts never shows a card.
- **`acceptEdits`.** Rejected: file edits would never reach a card, so what
  the person sees would differ by tool without saying so.
- **A mode the person picks in the new-task box.** Rejected for now: more
  surface with no requirement behind it; it can be added later.
- **Writing the host's `dispatch_permission_mode`.** Rejected: it changes
  the person's settings, which the PRD forbids.

### Decision 3: Telling the kinds of wait apart

Resolved inline.

The harness's per-process status record, which `core/internal/marks`
already opens on every refresh, carries `waitingFor` beside `status`. The
session-watch spike recorded its values for each dialog: `input needed`
for the question dialog, `permission prompt` for a permission request, and
others for other dialogs. The record is not a documented contract.

Key assumptions:

- The `waitingFor` strings stay as recorded on Claude Code 2.1.3xx. If they
  change, a question reads as another dialog (the notice says a dialog
  waits rather than a question) until bunki's table is updated; the mark
  stays right.
- `waitingFor` can go stale while a subagent runs, so bunki reads it only
  together with `status` `waiting` from the same reading.

#### Chosen: read the kind from `waitingFor`, and card eligibility from bunki's own table

With `status` `waiting`: `permission prompt` is a permission wait, `input
needed` is a question, and any other string, an absent or null one, or an
object is another dialog; any other type (a number, say) keeps today's
reading, where the record is unreadable and the mark `unknown`. Whether a permission wait gets a card is not
read from the record but from bunki-core's table of requests it holds
(decision 1): a request bunki holds shows its card; any other permission
wait gets a hand-off notice. The notice's command is built from the task's
niwa row as `claude attach <short id>`, niwa's own wording for answering
a held session, from the row's `short_id` (which bunki's listing decoder gains), the `session_id` when `short_id` is empty, and only
when the id matches `^[A-Za-z0-9][A-Za-z0-9-]{0,63}$`; otherwise the notice gives no
command.

A request bunki holds is a second current reading of the same wait: the
hook's connection is open only while the harness's dialog stands, so a
live connection is direct evidence the session is stopped on a permission
request. The mark is therefore Waiting, kind permission, when either the
status record's current reading says `waiting` or bunki holds a live
request for the session; the held request wins when the record is
unreadable, since it is the fresher of the two. With no held request, an
unreadable record gives Unknown, as R2 asks.

It costs one field in a record bunki already reads, so it fits the
5-second refresh with no new source, and every reading bunki can't place
falls to another dialog or to Unknown, never to Working.

#### Alternatives Considered

- **A `PreToolUse` hook on the question tool reporting questions to
  bunki.** The permission-route probe showed such a hook can answer a question from
  outside. Rejected: a second hook path in every session, only to mark a
  wait the record already shows; the PRD keeps question answers out of the
  page.
- **Reading the transcript's last line for an open question.** Rejected:
  slower, and it can't tell a question asked and answered between two
  refreshes from one still open.
- **Treating every permission wait as card-eligible.** Rejected: it would
  offer a card for requests bunki can't answer, those raised while it was
  closed or by tasks it didn't start.

### Decision 4: One card per request, and what ends it

Resolved inline.

R6 asks that an answer reach only its own request, R8 one card at a time,
R9 that a card close when its request ends elsewhere, R10 a standing time of
at most 45 minutes, and R18 that quitting leave the request standing.

Key assumptions:

- When the person answers in the session, the harness ends the hook (signal
  or closed input). If it doesn't, the second check below still closes the
  card within two refreshes, inside R25's 10 seconds. Measured false on
  Claude Code 2.1.346 (see the list of harness behaviours under Decision
  Outcome): the hook stays alive after an answer in the session. The
  readings below therefore carry it, and one reading out of `waiting` also
  frees the session's slot for its next request.
- With the hook lingering, the harness still starts a hook for the
  session's next request, and closing the lingering hook's connection
  (it exits 0 with no output) changes nothing in the session. Both
  measured true on Claude Code 2.1.346 (see the list of harness
  behaviours under Decision Outcome).
- A held request is not retired by the harness before 45 minutes; a 3-hour
  hold was measured alive. If the probe's final record finds otherwise, the
  standing time shortens to stay under it.

#### Chosen: an id bunki-core mints, tied to the live connection

bunki-core gives each request it accepts a random 128-bit id, and the card
and every answer carry it. It holds at most one open request per session.
The harness asks one request at a time, but it doesn't end a hook whose
request was answered in the session, so the old connection may still be
open when the real next request arrives. Each held request is therefore
checked against the session's status record at the readings taken after
its card was shown, and once one reading sees the record out of `waiting`
the request is marked ended in the session. Only readings at least a
second apart count (`ReadingGap` in `core/internal/permreq`): the first a
second after the card was shown, each later one a second after the last
that counted. Every read of the marks is a reading, the task list, the
conversation and a send's check alike, so two can land milliseconds apart
just after the card shows, and the status record can trail the hook by a
moment; without the gap they'd end a request still waiting in the session.
A reading inside the gap changes nothing, except that one showing a
permission wait still starts the count of misses again. Inside the gap or
not, a permission wait that starts the count again also clears the mark, so a
card still on the page can be answered again. A second
connection for a session replaces the held request once a counted reading has
seen the session out of `waiting`, even when a permission wait has cleared the
mark since: the record doesn't say which request a wait is for, so that wait
may be the second request's own. The old connection is closed
unanswered, so the lingering hook exits 0 with no output, and its card
closes saying the request ended elsewhere. A second connection for a
session no counted reading has seen out of `waiting` since the held request's
card was shown is closed unanswered, and that
request stands in the session. A process that forges requests (decision
1's socket is reachable by anything running as the person, a steered agent
included) therefore can't push out a card whose session never left
`waiting`. An answer is
applied only when its id is the session's current request, that request isn't
marked ended, and the hook's connection is still open. Otherwise nothing is
applied. For a request that isn't current or is marked ended, the page says
that press sent no answer and that the person can try again if the request is
still shown; it doesn't say the request has ended, since the mark can clear.
When the write to the hook fails, it says the answer didn't reach the session.

A request can come before niwa lists its session, since niwa starts the
session first and writes its record afterwards. It then waits for a listing
that has the session, 30 seconds from its arrival at most, with no card, and
goes back unanswered after that (bunki#496). Until it has a card, a newer
connection for the same session does replace it: nothing the person can see
goes away. One answered in the session during that wait gets no card, by two
looks at the status record a second apart.

A card ends when:

1. the person answers it in the page;
2. the hook's connection closes, because the session stopped or the
   harness ended the hook;
3. two counted readings in a row, at least a second apart, don't show a
   permission wait for the session (this is how a request answered in the
   session ends, and it also drops, within 10 seconds, a card for a session
   that was never waiting); an unreadable reading counts as no permission
   wait here, so a forged request can't hold a card up while the record is
   unreadable, but it doesn't mark the request ended for a newcomer, so a
   forged request can't free the slot either;
3a. a new request for the session arrives after one counted reading has seen
   the session out of `waiting` (above), and replaces the held one, whether or
   not a permission wait has cleared its mark since;
4. its standing time, 45 minutes, is reached; or
5. bunki quits.

In cases 2 to 5, 3a included, nothing is answered and the request is left to the session.
In cases 4 and 5 the record still shows a permission wait bunki no longer
holds, so the page shows the hand-off notice instead, saying bunki stopped
holding the request and where to answer it. The standing time is enforced
on both sides: bunki-core closes the connection at 45 minutes, the hook
gives up on its own at 45 minutes 30 seconds, and the hook's harness
timeout is 2,760 seconds (46 minutes) so the harness never cuts it first.

#### Alternatives Considered

- **An id taken from the hook's input, such as the tool-use id.** Rejected:
  not present in every request shape recorded, and a hook-supplied id would
  let a stale hook claim a newer card.
- **A standing time kept only in bunki-core.** Rejected: a hook left behind
  by a crash would hold the dialog with nobody to answer; the hook must give
  up on its own.
- **Several cards per session.** Rejected: the harness asks one request at
  a time per session, and R8 asks for one card at a time.
- **Two readings alone free the slot** (once the hook was measured to
  linger). Rejected: a next request arriving within those two readings
  would stand in the session with no card, against R8.
- **The newest connection always replaces the held one.** Rejected: a
  forged request could push a real card out.
- **Reading the transcript for the held request's result.** Rejected: it
  adds a read and ties the socket's holder to the transcript's format, for
  nothing the status record doesn't already show.

### Decision 5: Sending and held delivery while a task waits

Resolved inline.

niwa v0.49.0's retask stops a session blocked on a prompt without
`--interrupt`, records the open call as declined while waiting for
approval, and wakes the session with the message. The held-message loop in
`core/internal/held` tries a held message every 10 seconds whatever the
mark (`Retry` in `deliver.go`).

Key assumptions:

- Retask on a session whose request a bunki hook holds behaves as measured
  for an unheld dialog: the hook is ended with the session (SIGTERM about
  0.16 seconds after retask began). bunki-core doesn't wait for that: it
  closes the card and the hook's connection when the send returns
  delivered, and a refused or unreadable send leaves the card as it was.
- Unknown tasks are still tried every 10 seconds; if a wait hides behind an
  unreadable record, delivery declines it, as it does today.

#### Chosen: retask without `--interrupt`, and no held delivery while Waiting

"Decline and send" runs the existing `niwa retask --json -- <target>
<text>`. The page offers it, with "Send when the turn ends" as the default,
whenever the task is marked Waiting, card or notice. bunki-core closes the
card when the send returns, saying it was declined. "Send when the turn
ends" holds the message through the existing held store, and the loop's
`due()` returns false while the task's mark is Waiting, whatever the kind
and including the 10-second fallback; once the mark leaves Waiting, the
existing rules apply.

No new niwa shape is needed, and the held loop changes by one condition,
which is exactly what R12 asks.

#### Alternatives Considered

- **`--interrupt` for Decline and send.** Rejected: not needed for a
  session stopped on a prompt, and it would cut a running tool if the
  session moved on in between.
- **Answering Deny through the hook, then sending.** Rejected: two actions
  where niwa's one does both, with a race if the session moves between
  them.
- **Delivering a held message after a timeout behind a wait.** Rejected: it
  answers the request without the person.

### Decision 6: How the page learns of a card

Resolved inline.

The page refreshes the task list every 5 seconds and the open task's
conversation on the same cycle. A request can arrive between refreshes.

#### Chosen: carry the wait in the documents the page already polls

The task-list entry gains a `wait` object (its kind, and whether bunki holds
a card for it), and the conversation document gains the card itself (its
id, tool, the text to show, whether it was shortened, and when it was
raised) or the hand-off notice (its kind and attach command). Answers go to
a new `POST /api/tasks/{id}/requests/{request}` with `allow` or `deny`.
The existing refresh meets R25's 5 seconds, and nothing new holds a
connection open from the page.

**Amended 2026-12-24 by DESIGN-bunki-window-store.** Until that design's steps
land, the page works as described here. Once they land, the card reaches the
page on the stream that carries every session's changes, in the same change as
its mark, and the page polls neither document. The stream isn't one for cards
alone, which is what this decision weighed. Its guard is the one every request
has, and it ends when the server stops, so the shutdown waits on nothing new.
How a card is answered doesn't change.

#### Alternatives Considered

- **A push stream (server-sent events or a long poll) for cards.** Rejected:
  faster than the limit needs, and a second kind of connection for the
  guard and the shutdown path to handle.
- **A separate `GET /api/requests` list.** Rejected: the page would have to
  join it with the task list itself, and the mark and the card could
  disagree for a refresh.

### Decision 7: Where an answered request's line is kept

Resolved inline.

R7 replaces a card with one line saying what was allowed or denied, and R9
says the conversation tells when a request was answered or ended
elsewhere. The session's own record shows a denial's message and an allowed
call's output, but not who answered.

#### Chosen: in memory, beside the `can_message` reasons

bunki-core keeps, per task, the lines for requests it held (tool, the
shortened text, the outcome and when), each put in the conversation
document right after the tool call it was for. The harness gives the hook no
call id, so that's the one call with the request's tool and whole input that
was waiting when the request was raised. When none or several fit, when a
waiting call can't be compared (a relative file path, say), or when two
requests fit one call, the line goes after the item it follows. A line whose
call is, or could be, from before the window the page shows goes ahead of the
window's first item and says "(call not identified)". Beside each line bunki-core keeps when its
request was raised and a digest of its input, in memory too. They go when bunki quits. The data
directory keeps holding only what it holds today plus the plugin
directory, the pointer and, while running, the socket.

#### Alternatives Considered

- **A record file per task under the data directory.** Rejected: it would
  keep request contents, which can hold secrets, on disk, for a line the
  session's own record mostly repeats.

## Decision Outcome

Each task bunki starts is dispatched with `--permission-mode default` and
with bunki's plugin directory, `<data dir>/plugin`, in `plugin_dirs`. When
the session reaches a call the person's rules don't allow, the harness
raises its dialog and runs the plugin's `PermissionRequest` hook, which
runs `bunki-core hook` through the pointer file. The hook connects to
`<data dir>/hook.sock`; if bunki-core is there, it mints the request an id,
the task reads Waiting and the open conversation shows the card at the next
refresh. Allow once or Deny goes from the page, with its credential and
Origin, to bunki-core, which checks the id against the session's live
request and writes the decision down that one connection; the hook prints
it and exits, and the session carries on. Everything else, from bunki not
running to a request answered in a terminal, ends with the hook gone and
the request standing in the session, where the hand-off notice tells the
person how to reach it.

The status record supplies the rest: `status` `waiting` gives the Waiting
mark, `waitingFor` names the kind, and bunki's own table says whether a
permission wait has a card. Held messages wait out every wait, and sending
now while a task waits is a choice the page names as declining.

The five questions left open before this design are settled like this:

- **How the card reaches the held request, and at what address:** a
  `PermissionRequest` hook in a plugin directory bunki gives each task,
  running bunki-core in its `hook` mode, connected to a unix socket in the
  data directory (decision 1); one connection per request, with an id bunki
  mints (decision 4).
- **How that address survives an app restart:** the plugin directory sits at
  a fixed path in the data directory, which outlives restarts and updates;
  the hook finds the current binary through a pointer bunki-core rewrites at
  each start, and the socket is bound again at each start (decision 1).
- **How the page learns a toolkit question is waiting:** from the status
  record's `waitingFor` with `status` `waiting`, shown as a hand-off notice
  (decision 3).
- **Which permission mode a task is started with:** `default`, passed to
  niwa explicitly on every dispatch (decision 2).
- **What a card shows once its request is older than it can stand:** at 45
  minutes bunki stops holding it without answering; the card closes and a
  hand-off notice says the request waits in the session and how to attach
  to it (decision 4).

What rests on the permission-route probe, and what changes if it finds otherwise:

- **Allow from outside.** Measured for this route: a `PermissionRequest`
  hook's allow made the call run, recorded with source `hook`. Were it to
  stop working, the card would offer Deny only, with the allow handed off.
- **How long a request can stand.** A 3-hour hold was measured alive. If
  the final record finds the harness retires a held request sooner, the
  standing time shortens below that; the design keeps the number in one
  constant on each side.
- **What a follow-up does to an open request.** Retask on an unheld dialog
  is measured to stop the session and record the call as declined; this
  design assumes the same with a hook holding. If the hook isn't ended,
  decision 4's second check closes the card within 10 seconds.
- **The default permission mode.** The probe's task ran in `default` and
  raised the request. If another mode is needed, decision 2's constant
  changes.
- **First answer wins.** Measured: a person's answer in an attached terminal
  beats the outside one. The design treats "answered elsewhere first" as a
  normal outcome: the card closes saying so.
- **A hook that exits 0 with no output leaves the dialog standing.**
  Measured true on Claude Code 2.1.346 (step 3 of the plan, an interactive
  session under a pseudo-terminal, `--permission-mode default`, a
  plugin-directory hook that read its input and exited 0 with no output, a
  Bash request): the hook ran, the dialog stayed, the command didn't run
  for 8 seconds, and answering Yes in the session then ran it. Every
  failure path in this design rests on this.
- **The hook is ended when its request is answered in the session.**
  Measured false on Claude Code 2.1.346 (same setup, with `bunki-core hook`
  holding the request against a socket that never answered): answering Yes
  in the session ran the command at once, but the `bunki-core hook` process
  stayed alive and its connection stayed open for the full 60 seconds
  watched, three times out of three; it ended only when the session's
  process was ended. So the hook's connection closing doesn't tell bunki a
  request was answered in the session (decision 4's case 2), and while the
  connection stays open its session holds bunki's one slot, so the
  session's next request would be refused and stand in the session with no
  card. Decision 4 was revised for it: the status record's readings now
  end a request answered in the session, and one reading out of `waiting`
  lets the session's next request replace it.
- **A hook starts for the next request while the last one lingers.**
  Measured true on Claude Code 2.1.346 (step 3 of the plan, the same setup
  as above: an interactive session under a pseudo-terminal in a throwaway
  folder, `--permission-mode default`, the plugin bunki-core writes loaded
  through `--plugin-dir`, `bunki-core hook` holding against a socket the
  test held and never answered). After the first Bash request was answered
  Yes in the session and its hook lingered, the session's next Bash
  request started a second `bunki-core hook`, which connected about 0.3
  seconds after the request was raised while the first connection stayed
  open, three times out of three.
- **Closing a lingering hook changes nothing in the session.** Measured
  true on Claude Code 2.1.346 (same setup). With the second dialog
  standing, the socket's holder closed the first, lingering hook's
  connection; that hook exited 0 with no output, the second hook stayed
  connected, the second dialog still stood 5 seconds later with its
  command not run, answering Yes then ran it, and the session went on to
  answer a further prompt. Three times out of three.

## Solution Architecture

### Overview

The feature adds one channel and one mark. The channel runs from a hook
in each task bunki starts to the bunki-core that started it, through a unix
socket in bunki's data directory; it carries one permission request out
and one answer back, and drops the request into the session on any
failure. The mark, Waiting, comes from the status record bunki already
reads, with the kind of wait beside it. The page shows a card for a
request bunki holds and a hand-off notice for any other wait.

### Components

```
 session (harness)                       bunki-core (server)                 page
 -----------------                       -------------------                 ----
 dialog raised
   -> hooks.json command                 core/internal/permreq
      sh: read hook-path, exec              accept on hook.sock (appdata)
   -> bunki-core hook          --unix-->    match session to task
      (core/internal/hookclient)            mint id, hold, 45 min timer    GET /api/tasks
      wait                                  table: session -> request  ->  GET .../conversation
                                                                            card or notice
      print decision, exit 0   <--------    write decision           <--  POST .../requests/{id}
                                                                            (guard: credential, Origin)
 status record ----------------------->  core/internal/marks
   status, waitingFor                       Waiting + kind
                                         core/internal/held
                                            no delivery while Waiting
                                         core/internal/niwarun
                                            dispatch --permission-mode default
                                            --environment {"path","plugin_dirs"}
```

- **`core/internal/hookclient`** (new). `Run(stdin, stdout) int`: reads up
  to 1 MiB of the hook's input, keeps `session_id`, `tool_name` and
  `tool_input`, dials `unix` `hook.sock` with a 1-second timeout, writes one
  JSON request line, reads one JSON answer line, prints the
  `hookSpecificOutput` decision for an answer and nothing otherwise, and
  always returns 0: a deferred `recover` turns a panic into no output. It
  gives up after 45 minutes 30 seconds (sooner for a question:
  [DESIGN-bunki-terminal-questions](DESIGN-bunki-terminal-questions.md), "The
  hold"), on SIGTERM, and when its parent
  process goes away (checked every second), so a hook the harness forgot
  doesn't keep a card open. It imports only standard-library packages on a
  fixed list.
- **`core/cmd/bunki-core/main.go`**. When the first argument is exactly
  `hook`, it calls `hookclient.Run` and exits before anything else runs.
- **`core/internal/appdata`**. Two new methods: `WritePlugin(executable
  string)`, which writes `plugin/.claude-plugin/plugin.json`,
  `plugin/hooks/hooks.json` (each only when its content differs), removes
  anything else under `plugin/`, and writes `hook-path`; and `ListenHook() (net.Listener, error)`, which under the
  lock removes a stale `hook.sock` and binds it, through a path it builds
  from the data directory it has already checked, with `readonlycheck`
  recognizing that one `net.Listen("unix", ...)` call in `appdata` as its
  only listen. The bind is safe outside the `os.Root` handle because the directory it names is the one `appdata` already checked as owner-only and not a link, and the socket's own name is fixed; `appdata` gains a remove, held to `plugin/` the same way, for clearing stray files. Closing the listener at shutdown removes the socket again. A data directory whose
  socket path would exceed the platform's limit returns a named error.
- **`core/internal/permreq`** (new). The table of held requests: one per
  session, each with its id, task, tool, the text to show, whether it was
  shortened, when it was raised, and its connection. It accepts
  connections (at most 64 open at once, one more closed unanswered; the
  request line must arrive within 5 seconds and fit in 1 MiB, so held
  input never passes 64 MiB), matches the hook's `session_id` to the `session_id` field of niwa's
  session rows, refuses a request that matches no listed task within 30
  seconds (closing it unanswered), applies answers, closes requests at 45
  minutes and on shutdown, and keeps the answered lines (decision 7). A request it stopped
  holding at 45 minutes is remembered for its session until the record
  stops showing the wait, so the notice can say why (`stood_too_long`). A
  connection that closes before an answer gives one line, "answered or
  ended in the session": the hook can't tell bunki which it was. It builds the
  card's text: a command's text for `Bash`, with a line saying so when the
  call asks to run outside the sandbox, and, when the call has them, labelled
  lines for whether it runs in the background, its timeout and its
  description; the file path for `Write`, followed
  by its content; for `Edit`, the file, the replaced text and the new text,
  each under its own label; for `NotebookEdit`, the notebook, the cell, what
  happens to it and the new source; and the tool's input as indented JSON for
  anything else. Those four tools' fields are read by their exact names, and a
  call holding one bunki has no label for says so on the first line and shows
  the field's name and value last; so does a `Bash` call whose sandbox,
  background, timeout or description field holds another type than its own.
  A call of theirs without a field its card is built from, or with one in
  another type, shows as JSON too, every field in it.
  On a card with labels every line of the call's own text starts with a
  marker, and a command or a file with a line that would read as one of
  bunki's gets a card with labels, so neither can pass for them. The text is cut at 2,000 characters, and
  control, bidirectional and other invisible characters are shown
  as escapes. A shortened card says how much isn't shown yet and offers
  "Show all", and Allow once is enabled only once the whole text has been
  shown. A request whose text names
  bunki's data directory carries a warning that it touches bunki's own
  files, since a write there could change what bunki's hook runs. An answer
  is applied only when the request belongs to the task in the URL.
- **`core/internal/marks`**. Keeps `waitingFor`. `status` `waiting` from a
  current reading gives `waiting` with a kind: `permission`, `question` or
  `dialog`. A live request `permreq` holds is the second current reading
  decision 3 names: it gives `waiting`, kind `permission`, even when the
  record is unreadable. `marks` doesn't import `permreq`: the `Marker` takes
  a function reporting whether a session has a held request, which
  bunki-core passes in, so the task list and the held loop, which share the
  `Marker`, both see a held card as a wait.
- **`core/internal/pagedata`**. `MarkWaiting = "waiting"` joins `Marks`;
  task entries gain `wait` and the conversation document gains `card`,
  `notice` and request lines. `core/tools/schemagen` regenerates
  `schema/bunki.task-list.v1.json` and `schema/bunki.conversation.v1.json`.
- **`core/internal/held`**. `due()` returns false while the mark is
  `waiting`.
- **`core/internal/niwarun/dispatch.go`**. The dispatch shape gains
  `--permission-mode default`, and the environment document gains
  `plugin_dirs: ["<data dir>/plugin"]`.
- **`core/internal/api`**. `POST /api/tasks/{id}/requests/{request}`
  behind `core/internal/guard`; the message endpoint accepts the page's
  Decline and send and closes the card when the send returns.
- **`ui/`**. The Waiting label ("Waiting on you") and icon in
  `TaskList.tsx` and the conversation header, the heading count, a
  `PermissionCard` component, a `HandOffNotice` component with a copy
  control, and `MessageBox.tsx`'s warning with "Decline and send" and "Send
  when the turn ends".

### Key Interfaces

The plugin bunki-core writes:

```json
{"name": "bunki", "description": "Hands this task's permission requests to bunki."}
```

```json
{"hooks": {"PermissionRequest": [{"matcher": "*", "hooks": [{"type": "command",
  "timeout": 2760,
  "command": "d='<data dir>'; p=$(cat \"$d/hook-path\" 2>/dev/null) && [ -x \"$p\" ] && cd \"$d\" && \"$p\" hook; exit 0"}]}]}}
```

`<data dir>` is the data directory's absolute path, written by bunki-core in
single quotes with any single quote in it escaped, so the command never
depends on where the harness says the plugin lives.

The socket carries one JSON line each way:

```
hook -> core   {"v":1,"session_id":"...","tool_name":"Bash","tool_input":{...}}
core -> hook   {"v":1,"decision":"allow"}
               {"v":1,"decision":"deny","message":"The person denied this in bunki."}
```

The hook prints, for an allow:

```json
{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow"}}}
```

and for a deny the same with `"behavior":"deny","message":"..."`. It never
prints `updatedPermissions`, so Allow once adds no rule.

The page's documents:

```
task entry:  "mark": "waiting", "wait": {"kind": "permission|question|dialog", "card": true}
conversation: "card": {"id": "...", "tool": "Bash", "text": "...", "shortened": false, "raised_at": "..."}
              "notice": {"kind": "...", "reason": "not_held|stood_too_long|not_delivered", "attach": "claude attach 1a2b3c"}
              ("reason" only on a permission notice; a question or dialog notice has none)
answer:      POST /api/tasks/{id}/requests/{request}  {"answer": "allow|deny"}
             200 {"applied": true} | 409 {"applied": false, "reason": "ended|not_delivered"}
```

The dispatch shape:

```
niwa dispatch --detach --json --interactive --keep-alive=false
  --permission-mode default --environment - [--name n] [--skill s] -- <prompt>
stdin: {"path": [...], "plugin_dirs": ["<data dir>/plugin"]}
```

### Data Flow

1. At start, bunki-core opens its data directory, calls `WritePlugin` with
   `os.Executable()`, and `ListenHook`. A failure of either is logged once
   and the page says requests stay in each task's terminal; the core runs
   on. When either failed, tasks it starts are dispatched without
   `plugin_dirs`: niwa never sees a missing plugin folder, and no task
   carries a hook that has nothing to reach while this bunki-core runs.
   The task list's `requests_in_terminal` is set, and the page says each
   task's requests stay in its own terminal. A listener that did open is
   still served when only `WritePlugin` failed, so tasks started earlier,
   which carry the plugin, keep their cards.
2. A task is started with the dispatch shape above. niwa records the mode
   and the plugin directory.
3. The session reaches a call its rules don't allow. The harness shows its
   dialog and runs the hook command, which runs `bunki-core hook`.
4. The hook connects and sends the request. `permreq` matches the session
   to a listed task, mints an id and holds the connection. If bunki-core
   isn't listening, the connect fails and the hook exits 0 at once: the
   dialog stands, and the next refresh shows a hand-off notice because the
   record reads `permission prompt` with no held request.
5. The page's next refresh marks the task Waiting and shows the card.
6. The person chooses Allow once or Deny. The page posts the answer with
   the request id. `permreq` checks the id and the connection, writes the
   decision and drops the request, and only once the write has succeeded
   records the allowed or denied line; the hook prints the decision and
   exits, and the session goes on. When the write fails, the answer didn't
   reach the session: bunki can't tell whether the request still stands there
   or was answered there first, the endpoint answers 409
   with reason `not_delivered`, no allowed or denied line is recorded, and
   the task gets the hand-off notice with reason `not_delivered`, saying
   the answer didn't reach the session, that a terminal shows whether a
   request is still open, and giving `claude attach <id>`,
   until the session's record leaves `waiting`.
7. If instead the request ends in the session (answered in a terminal,
   which two readings out of `waiting` show, or a new request after one
   such reading; or the session stopped, which closes the connection),
   `permreq` closes the connection unanswered if it's still open, drops the
   request and records the line "answered or ended in the session". A
   Decline and send that returns delivered ends it the same way at once,
   with the line saying it was declined by the message. If the standing time runs out,
   or bunki quits, `permreq` closes the connection without answering; the
   hook exits 0 and the request stands, shown after the next refresh or
   start as a hand-off notice.
8. Throughout, the held loop leaves any message for a Waiting task where it
   is until the mark leaves Waiting.

## Implementation Approach

### Phase 1: The Waiting mark and hand-off notices

Mark waits and hand them off, before any hook exists. This alone covers
toolkit questions and every wait bunki can't answer, and it changes the
held loop so nothing declines a wait behind the person's back.

Deliverables:

- `core/internal/marks`: keep `waitingFor`, the `waiting` mark and its kind.
- `core/internal/pagedata`: `MarkWaiting`, `wait`, `notice`; regenerated
  schemas.
- `core/internal/held`: `due()` false while Waiting.
- `ui/`: label, icon, heading count, `HandOffNotice` with copy, the message
  box's warning and two choices for Waiting tasks.
- Fixtures and tests: status records for each `waitingFor` value, an
  unreadable one, and a stale one.
- Guard: the page's lint (`ui/scripts/lint.mjs`) and a new desktop test
  fail on any use of a desktop notification, sound or badge interface
  (`Notification`, `new Audio`, `setBadgeCount`, `dock.setBadge`,
  `dock.bounce`, `flashFrame`, `setOverlayIcon`, `shell.beep`) in `ui/src`
  or `desktop/src`, each with a self-test that plants one, so a wait is
  only ever shown in the page.

### Phase 2: Starting tasks with the mode and the plugin

Give every new task the permission mode and the plugin directory. Here
`bunki-core hook` only reads its input and exits 0 with no output, so every
request stands in the session and Phase 1's hand-off notice shows it.
Tasks started from here on carry the address the later phases use. Phases
2 to 4 land in the same release, so no released bunki starts tasks in
`default` mode without cards; a build between them still hands every
request off correctly.

Deliverables:

- `core/internal/niwarun/dispatch.go` and its test: `--permission-mode
  default` and `plugin_dirs`.
- `core/internal/appdata`: `WritePlugin`; the plugin's constant content.
- `core/cmd/bunki-core/main.go`: the `hook` branch, first in `main`.
- Guards: `readonlycheck`'s dispatch shape, the e2e and strace shapes, the
  e2e stdin check, the sentinel's and tests' data-directory listing
  (`held`, `hook-path`, `lock`, `makes`, `plugin`), the installed-app test's
  process check ignoring `bunki-core hook`, and CLAUDE.md.

### Phase 3: The hook channel

Connect the hook to bunki-core, without a card yet: requests are held and
released unanswered, which proves the channel and every failure path.

Deliverables:

- `core/internal/hookclient` and its tests.
- `core/internal/appdata`: `ListenHook`.
- `core/internal/permreq`: accepting, matching, holding, the standing time,
  shutdown.
- Guards: `readonlycheck`'s fenced exception for `hookclient`'s one dial and
  for `appdata`'s one unix-socket listen (a new rule bans `unix` listens
  anywhere else; the existing TCP listener in `main.go` is untouched), with
  planted violations in its self-tests; the golangci exclusion for that
  dial; the strace check widened to `connect`, failing on any connect by
  the server's own process (niwa's children are not counted), with `TestStraceAllowList` planting
  one; the guarantee wording in `.golangci.yml`, `readonlycheck`'s doc and
  CLAUDE.md.
- End-to-end cases: the hook with no server, against the scripted server,
  killed mid-hold, and while a server holds the lock.

### Phase 4: The card and answers

Show the card and apply answers.

Deliverables:

- `core/internal/permreq`: ids, answers, answered lines, card text.
- `core/internal/api`: the answer endpoint behind the guard, the card in
  the conversation document.
- Guards: a `readonlycheck` rule that only the answer endpoint's handler in
  `core/internal/api` calls `permreq`'s answer method, with a self-test
  planting a call from elsewhere (from `held`, say), so nothing answers a
  request without a person's click.
- `ui/`: `PermissionCard`, with "Show all" gating Allow once on a
  shortened text and the warning for requests naming bunki's data
  directory; the line that replaces it.
- The fixture's scripted session gains a permission round trip (a deny, an
  allow, a request ended elsewhere and a stale answer); `TestPromptness`
  gains the card's 5 seconds and the answer's 2 seconds.

### Phase 5: Sending while a task waits

Extend Phase 1's message box, which already offers the two choices for a
task with a notice, to tasks with a card, and close the card when "Decline
and send" returns.

Deliverables:

- `core/internal/api`: closing the card when a send returns.
- `ui/MessageBox.tsx`: the choices for a card, matching the notice's.
- Tests: Decline and send against a held request (the card closes as
  declined, the session acts on the message), and a held message waiting
  out a card.

### Phase 6: Walks on both platforms

Run the PRD's walks against the packaged app on Linux and macOS, and add
what CI can run of them to the installed-app test.

Deliverables:

- The installed-app test: a card shown, answered and closed; a hand-off
  notice copied.
- `docs/install/` notes where the data directory now holds the plugin.

## Security Considerations

**What the feature can do.** It lets the person allow or deny a call a
running agent asks to make, from bunki's page. Allow once runs one call the
person's rules didn't allow, so the channel that carries an allow is the
part to protect.

**Who can reach the channel.** The socket lives in the data directory,
which `appdata` makes 0700 and checks is owned by the person, so another
local account can neither connect to it nor bind it, and a web page can't
reach a unix socket at all. Answering goes through bunki-core's existing
HTTP API, where `core/internal/guard` requires the per-start credential and
the page's exact Origin, as starting a task does, and an answer applies
only to a request that belongs to the task named in its URL. Anything
running as the person can connect to the socket, and that includes an
agent steered by what it reads: its tools run as the person too.

**Forged requests.** A process running as the person can send a request
naming any listed task's session. It can't get an allow out of that: the
answer goes back down its own connection, and the harness holds no
request for it. What it could do is show a decoy card. Three rules bound
that. A session whose request bunki holds refuses a second connection until
a counted reading has seen the session out of `waiting`, so a card whose
session never left waiting can't be pushed out (decision 4). A card that two readings
taken after it appeared don't confirm as a permission wait is dropped,
within 10 seconds. And a decoy that lands while the session really waits
on a request bunki doesn't hold applies, if answered, to nothing. The cost
left is a decoy card shown for up to 10 seconds, or for as long as such an
unheld request stands, which also keeps that task's held messages waiting
as the wait itself already does.

**What crosses the socket.** The hook reads at most 1 MiB of input and
keeps three fields. bunki-core accepts at most 64 connections at once,
needs the request line within 5 seconds and within 1 MiB, and decodes it
strictly, closing anything else unanswered; held input stays under 64 MiB.
The page renders the card's text as text, never as markup.

**What a request carries.** Tool input can hold secrets (a command with a
token, the content of a file being written). It stays in bunki-core's
memory: it isn't written to the data directory, logged, or kept after the
request ends beyond the shortened text of the answered line, which also
goes when bunki quits. The page receives it only with the credential.

**What the hook runs, and the exit status.** The harness runs the hook
command as the person, outside the agent's sandbox, at every permission
request. The command runs only the program the pointer file names, and
always exits 0: the harness reads a hook's exit status 2 as a deny, and a
Go program exits 2 on a fatal runtime error, so the command never passes
the program's status on, and the program recovers panics into no output.
A missing, unreadable or non-executable pointer exits 0 too. The hook never
decides by default.

**A new place for code to run.** This adds something that wasn't there
before: a command the harness runs, unprompted and unsandboxed, whose
target lives in bunki's data directory. A call that writes `hook-path` or
the plugin's files would make whatever it names run at the next request.
Three things guard it. A direct write there is itself a permission
request in `default` mode, unless the person's own rules allow writes
there (a program the person already allowed, such as a test command,
writes without one), and a card
for a request whose text names bunki's data directory warns that it
touches bunki's own files, a hint only, since a path built from `$HOME`, a variable or a link gets past its text match. bunki-core rewrites `hook-path` and both plugin
files at every start and removes anything else under `plugin/`, so a
changed or added file lasts at most until then. The
socket is the same kind of point: a process that can write into the data
directory could unlink `hook.sock` and bind its own, while bunki runs or while it is closed, and
answer every request itself until bunki next starts; it needs the
same write into bunki's directory, and is named as residual risk with
it. And the
pointer must name an executable file. A person who allows such a write
from a card, or whose rules allow it without asking, has let the agent
change what bunki's hook runs; that is named as residual risk below.

**A request designed to mislead.** The agent writing a request can be
steered, so a command could be built to look harmless on the card.
Its lines can't stand in for bunki's: each starts with a marker wherever it
could be taken for one. A field whose name differs from a known one only in
case never takes that one's place, and shows as a field bunki doesn't know.
Control, bidirectional and other invisible characters, those Unicode only
reserves among them, are shown as escapes. A command asking to run outside
the sandbox says so on its own line. An edit or write shows the content as well as the path. A text past
2,000 characters says "(shortened)" and how much isn't shown yet, and offers
"Show all", and Allow once stays disabled until the whole text has been
shown, so the person can't allow what the page didn't show them. The line
keeps its room once all is shown, so Allow once and Deny can't move up to
where "Show all" was and take a second click meant for it.

**The hand-off notice's command.** The command the notice offers to copy
is built from the row's `short_id`, or its `session_id` when that is empty, only when it matches
`^[A-Za-z0-9][A-Za-z0-9-]{0,63}$`; otherwise the notice names the task without a
command, so nothing pasted from it can carry shell syntax.

**Guarantees.** bunki-core still runs only niwa and writes only under its
data directory. The server process never connects anywhere, now checked at
run time by strace as well as in source. Its hook mode dials one constant
name, `hook.sock`, relative to the data directory, fenced in
`readonlycheck` with self-tests. Tasks start in `default` mode: no mode
that asks is stricter. No new dependency is added; the hook is the
standard-library bunki-core every package already builds and checks.

**Residual risk.** Four things remain, each accepted here and named for
the owner's review of this design:

- A person who allows, or whose rules allow, a write into bunki's data
  directory lets an agent change what bunki's hook runs until bunki's next
  start. The card warns; bunki can't refuse the person's own rules.
- A process running as the person can show a decoy card briefly, as above.
  One that connects naming a session just before that session's real
  request gets in first: the real request is refused and stands in the
  session, and an answer on the decoy reaches nothing. Such a process can
  also hold all 64 connections, so requests stand in their sessions.
  Neither yields an allow; both are the same-user boundary. An answer on a
  decoy still reads as applied in the page while the real request stands
  in the session.
- A request bunki holds also stands as the harness's own dialog, so a
  person can answer it in two places; the first answer wins and the card
  closes saying so.
- bunki's plugin directory stays named in every task it started: if the
  person deletes bunki's data directory, niwa refuses further messages to
  those tasks (`environment-unusable`) until they are started again.

The safety of every failure path rests on two harness behaviours first
accepted here as assumptions: that a `PermissionRequest` hook exiting 0
with no output leaves the dialog standing, and that the hook is ended when
its request is answered in the session. Both are now in the one list of
harness behaviours under Decision Outcome, with what the plan's step 3
measured: the first holds and the second doesn't, so decision 4 now ends
a request answered in the session from the status record's readings. Two
behaviours that revision rests on, a hook starting for the next request
while the last lingers and closing a lingering hook changing nothing, are
in the same list, both measured true in step 3 before any failure path
landed.

## Consequences

### Positive

- A person can allow or deny a running task's request from the page, and
  every other wait is named with the exact command to reach it.
- Every failure, from bunki being closed to a broken hook, leaves the
  request standing in the session; nothing is ever answered by default.
- No new binary ships, and no new niwa shape or harness feature is needed.
- The server's "never connects" rule becomes a run-time check, stronger
  than today's source rule.

### Negative

- bunki-core's binary now holds one dial, in its hook mode, and the
  guarantee wording narrows to "the server never connects; its hook mode
  dials only its own data directory's socket".
- The data directory gains `hook-path`, `plugin/` and, while running,
  `hook.sock`; the sentinel, tests and docs change with it.
- Tasks started by bunki depend on bunki's data directory staying where it
  is; deleting it makes niwa refuse their messages.
- The wait's kind depends on `waitingFor`, which the harness doesn't
  document.
- A request may stand as a card and a terminal dialog at once.
- The harness now runs, unprompted and outside the sandbox, a program named
  by a file in bunki's data directory at every permission request.
- Answered lines are lost when bunki quits.

### Mitigations

- The one dial is fenced by name in `readonlycheck`, with planted
  violations in its self-tests, and the server's connects are checked by
  strace.
- The new files are fixed names with fixed content, listed in the
  sentinel's expected set, and the install docs name them.
- The hand-off notice and niwa's refusal tell the person what happened when
  a task's plugin directory is gone; `install.sh --purge` already says it
  removes the app's data.
- An unrecognised `waitingFor` reads as another dialog, still Waiting, still
  handed off; nothing reads as Working.
- The first answer wins in the harness, and the card closes saying the
  request was answered elsewhere.
- The session's own record keeps every denial's message and every allowed
  call's output.
- bunki-core rewrites the pointer and the plugin files at every start, and a
  card for a request naming bunki's data directory warns that it touches
  bunki's own files.
