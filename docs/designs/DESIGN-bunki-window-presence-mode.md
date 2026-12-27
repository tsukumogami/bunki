---
schema: design/v1
status: Planned
problem: |
  bunki-core starts every session with `niwa dispatch --interactive`, so each
  one reads as a session a person is talking to for its whole life, and
  nothing tells koto when the owner actually opens it, reads it or walks
  away. The checks meant for unattended sessions never reach a session the
  owner started from the window and left, and simply dropping
  `--interactive` would treat the session the owner is typing into as
  unattended. bunki has to record the launch as unattended, hold a koto
  lease only while the owner is really in a session, and have that lease
  end on its own within a bounded time by every route, a crash included.
decision: |
  A window start drops `--interactive` only in a workspace whose sessions
  load koto's start hook and whose root configuration names niwa's mode
  command, with niwa new enough to ask it. For such a start bunki-core keeps
  a pending launch and runs `koto session mode launch <id> --mode auto --by
  person --at <time> --label dispatch` once a second until koto holds the
  anchor. The page computes presence (open conversation, window focus,
  trusted input in the last 300 seconds) and posts `present`, `away` or
  `left` to a new route, beating every 10 seconds. A one-second loop in a new
  `presence` package holds one 120-second lease per window's holder,
  renewed every 40 seconds while the page says `present` and spoke in the
  last 30 seconds, released on a deliberate leave and at shutdown, and never
  started once bunki-core's context ends. Three new `kotorun` shapes on
  validated types are admitted exactly by readonlycheck and the strace
  allow-list.
rationale: |
  Each fact is computed where it can be seen: input and focus in the page,
  timers and koto runs in bunki-core, the only process that can run koto and
  the one whose cutoff still applies when the page hangs. koto's clock ends
  every lease with nothing running, so a crash costs at most about two
  minutes. bunki writes the launch record because niwa's adapter asks koto
  only on a dialog or at removal, which would leave a quiet session reading
  interactive forever; koto's start hook would be better but needs koto and
  niwa changes. Every doubt falls back to `--interactive` at launch, the
  lesser harm, except a failed lease, which the requirements answer with a
  notice.
decision_provenance: inline-resolved
---

# DESIGN: window presence and the session mode

## Status

Planned

## Context and Problem Statement

The requirements this design answers live in a private tracker. This section
restates the ones that shape a decision, so the design stands on its own.

**What koto offers.** koto v0.56.0 keeps a mode per agent session in a
host-local file on the session's anchor and answers one read, `koto session
mode get <session id>`, under a fixed rule: a mode a person set by hand
first, then any live lease, then activity reported in the last 900 seconds,
then any other record (such as the mode the session was launched with), and
`interactive` with `because: "no-record"` when there's none. A program
outside any agent session can hold a lease with `koto session mode lease <id>
--holder <label> [--for <seconds>]` (15 to 900 seconds, 120 by default) and
drop it with `--release`. `koto session mode launch <id> --mode auto|interactive
--by person|agent --at <time> --label <label>` records a launch value, and is
ignored when the session's chain already holds a record. Every write refuses
inside an agent session (a `CLAUDE_CODE_SESSION_ID` or `KOTO_ANCHOR` in its
environment), and every write needs the anchor: before koto's start hook has
made it, koto answers `no_anchor`. Leases expire on koto's clock at read
time; nothing has to run for one to end.

**What niwa offers.** niwa's dispatch records its own mode for a session,
`auto` without `--interactive`. niwa's in-review mode question
(tsukumogami/niwa#1192, with #1193 on top) lets a workspace configure
`[session.answers.mode]`, a command niwa asks before it acts on a session's
mode; the documented adapter passes niwa's own record to `koto session mode
get` as `--caller-*` values, and koto records a launch value it receives that
way on that first read. niwa asks that question only when it decides about a
session: when the session stands on a permission prompt or question dialog,
and when the removal rule judges it. The request's activity is read from
niwa's session ledger, which claims every prompt niwa delivered (a dispatch's
first prompt, a retask, a continuation), so a prompt niwa delivered is never
reported as a person's activity.

**What has to change in bunki.** Five things, each a requirement:

- A session started from the window in a workspace whose sessions load
  koto's start hook is dispatched without `--interactive`, but only where
  niwa reads the mode through koto, since otherwise niwa's own `auto` record
  would let niwa's dialog handling act on a session the owner is in. Starts
  anywhere else keep `--interactive`.
- koto holds the launch value (`auto`, origin `launch`) for such a session
  within 2 seconds of its anchor existing, so it never reads `no-record`
  (which koto answers as interactive) from then on while bunki runs. This is
  the change made to the requirements before this design, with the exact
  command shape: niwa's adapter can't be the writer, because a session that
  never raises a dialog and isn't judged for removal is never asked about.
- The owner is *in* a session while it is the one open in a bunki window,
  that window has the system's input focus, and the window has had input (a
  key, a click, a scroll, or a pointer move while focused) in the last 300
  seconds. Nothing else counts: a session in the rail, the band, the home
  view or shown under the open one in its tree is not one the owner is in.
- While the owner is in a session, bunki holds a 120-second koto lease on it
  under a holder of `bunki:` and the first 16 hex digits of SHA-256 of the
  window's workspace root, renewed every 40 seconds, taken within 5 seconds
  of presence starting. A deliberate leave (another session, the home view,
  closing the window, quitting) releases at once, within 5 seconds. Losing
  focus or going idle only stops renewing, so the lease lapses on koto's
  clock and a quick glance elsewhere doesn't flip the session.
- When bunki dies by any route, nothing keeps any lease alive. bunki-core
  takes no lease once its standard input closes, and when the page stops
  talking it renews none of that window's leases from 40 seconds after its
  last word.

Two more rules bound the posture. bunki-core runs only niwa and koto, and
koto must never name bunki. bunki's only new koto runs are the launch write
and the two lease shapes, from `/`, with `CLAUDE_CODE_SESSION_ID`,
`KOTO_ANCHOR` and every `KOTO_SESSION_` variable but
`KOTO_SESSION_BACKEND=local` kept out, held exactly by the static source
check and the strace allow-list. bunki reports no `koto session mode
activity` and never runs `set`: a mode the owner sets by hand keeps the last
word.

The technical problem is where each of those facts is computed. Input focus
and input live in a sandboxed renderer with no preload and no channel to the
Electron main process. koto runs only from bunki-core, the Go server the page
talks to over HTTP. A lease must stop being renewed when the page dies, the
main process dies, or the owner looks away, and a release must happen on a
close the page itself is being torn down by.

## Decision Drivers

- **The owner in a session must never read as unattended.** Every failure to
  tell, or to switch the launch value on, falls back to today's
  `--interactive`, and every doubt about presence errs toward holding the
  lease until a bound runs out.
- **Every lease ends on its own.** No route may leave a lease renewed after
  the evidence of presence stops: a lapse bound must be written down for
  each of focus loss, idle, a page that hangs, a dead main process and all
  processes killed.
- **The posture holds.** bunki-core starts only niwa and koto, from fixed
  argument lists of constants and validated values, and the guards admit
  each new shape exactly. bunki reads none of koto's files.
- **No page view waits on koto.** Lease runs happen in a background loop;
  at most one lease take and one release per window are alive at once, each
  under the 3-second koto limit.
- **Reuse what bunki already trusts.** The held loop's one-second tick, the
  shutdown accounting, the `skills` reader of a workspace's settings and the
  `kotorun` invocation pattern are the models.

## Considered Options

### Decision 1: Who writes the launch record

Resolved inline.

The session has to read `auto` with origin `launch` soon after its anchor
exists, and before any of niwa's or koto's unattended checks first read it.

#### Chosen: bunki-core, retrying `koto session mode launch` until the anchor exists

When niwa answers that a window start began, and the start went out without
`--interactive`, bunki-core keeps a pending launch in memory: the dispatch
id, the workspace and the dispatch time (bunki-core's clock when niwa
answered, RFC 3339 UTC with milliseconds). While any launch is pending, the
presence loop reads the task listing once a tick (once a second) and looks
each dispatch id up in it; from the first listing that names its session id,
it runs `koto session mode launch <session id> --mode auto --by person --at
<dispatch time> --label dispatch` from `/` until koto answers with a mode
object. A `no_anchor` refusal, or any other failure, waits for the next tick;
every pending launch is dropped 600 seconds after its dispatch whatever the
failure, which caps the retries. A successful answer ends the pending launch.
koto ignores a launch on a chain that already holds a record, so a later
write by niwa's adapter with the same values can't change it, and an earlier
one leaves bunki's a no-op.

The setter is `person` because the owner pressed Start, and the label is
`dispatch`, the label niwa's adapter passes, so both writers produce the same
record. koto stamps the record's `set_at` from its own clock when it writes
it; `--at` feeds only the launch lease an `interactive` launch takes, so for
an `auto` launch it changes nothing, but koto requires it.

When the owner already has the new session open (the window opens it after
a start), the tick runs the lease take before the launch, so the session
reads `lease` from its first record rather than `auto` for a tick.

The `no-record` window is the time from the start hook making the anchor to
the next tick that both finds the session id in the listing and runs the
launch: about a second when niwa's listing names the session as soon as the
harness starts, which the walks measure against the 2-second bound. A pending
launch held in memory is lost when bunki quits or crashes before the anchor
exists; niwa's adapter then records the same value the first time niwa asks
about the session, and until then the session reads `no-record`, which is
interactive: the safe direction for what niwa and koto act on. What bunki shows
for a stopped session follows the mode in niwa's listing while koto has no
record (`DESIGN-window-waits.md`), which changes nothing koto holds.

#### Alternatives Considered

- **niwa's adapter alone.** koto records niwa's launch value on the
  adapter's first read. Rejected: niwa asks only on a dialog or at removal,
  so a window session that works quietly and is left would read `no-record`
  for its whole life, hidden from the stall check and the push the
  requirements exist for.
- **koto's start hook writing a launch value niwa passes into the
  session's environment.** Written at the moment the anchor is made, with no
  gap, and it would cover sessions dispatched from a terminal too. Rejected
  for now: it needs a koto change (a launch from inside a session, which koto
  refuses today) and a niwa change, and bunki can meet the bound alone. It
  stays a good later change; bunki's write would then become a no-op.
- **A persisted pending-launch file under the data directory.** Would
  survive a bunki restart in the seconds before the anchor. Rejected: the
  window is seconds long, niwa's adapter covers it, and a new owner-only
  file adds a reader and a cleanup for no case that matters.

### Decision 2: When a window start drops `--interactive`

Resolved inline.

#### Chosen: per workspace, from the plugin settings and the workspace's mode command, with a raised niwa minimum

A start drops `--interactive` only when all of these read true for the
chosen workspace at start time:

1. Its sessions load koto's start hook: `koto-skills` is enabled, read by
   the same code that reads whether shirabe is (`skills.Enabled`, from
   `enabledPlugins` in the harness's settings and the workspace root's
   `.claude/settings.json` and `.claude/settings.local.json`, and from the
   `plugins` line under `[claude]` in the root's `.niwa/workspace.toml`),
   generalized to take the plugin's name.
2. The root's `.niwa/workspace.toml` has a `[session.answers.mode]` table
   with a `command` line, read by a narrow line reader beside the existing
   `plugins` one in `core/internal/skills/config.go`: the table header on its
   own line and a `command = "<non-empty string>"` line inside it. Only that
   plain form reads true; a dotted key, an inline table or a commented-out
   line reads false, which keeps `--interactive`.
3. The niwa on the search path carries the mode question. The desktop app's
   tool check already refuses a niwa older than bunki's minimum; that
   minimum rises to the niwa release that ships the mode question, and
   koto's to 0.56.0.

Any read that fails or doesn't parse reads false, and the start keeps
`--interactive`. A table that lives somewhere bunki doesn't read (an overlay
niwa merges at apply time and never writes to the root) also reads false:
the owner keeps today's behaviour there and nothing is harmed.

This is the condition that matters for safety. With a mode command
configured, niwa asks it before acting on a dialog (without `final_say`, an
`interactive` answer holds the session back; with it, the answer decides
both ways) and before removing a session, so bunki's lease reaches niwa
through koto. Without one, niwa's own `auto` record would decide, and the
session the owner is typing into could have its dialog dismissed.

#### Alternatives Considered

- **A bunki setting the owner turns on.** Rejected: a second switch that
  can disagree with the workspace's real configuration; turned on for a
  workspace with no mode command, it causes the harm the condition exists
  to prevent.
- **Always on once niwa's minimum carries the mode question.** Rejected for
  the same reason: carrying the question isn't configuring it.
- **Asking niwa whether a mode command is configured.** No niwa command
  answers that today, and adding one is a niwa change for a fact a line of
  the workspace's own configuration already states.

### Decision 3: Where presence is computed

Resolved inline.

#### Chosen: the page computes it, bunki-core holds the lease state

The page is the only place that sees all three facts. It tracks:

- the open session: the conversation the window shows, as the page already
  knows it (the rail's selection, a band or home-view open, or the
  conversation opened after a start);
- focus: `document.hasFocus()` at load, then the window's `focus` and `blur`
  events, which follow the BrowserWindow's system focus;
- input: the time of the last `keydown`, `pointerdown`, `wheel` or
  `pointermove` on the window, counted only while it has focus, only when
  `event.isTrusted`, and for `pointermove` only when the pointer's screen
  position differs from the last one seen. The `scroll` event isn't counted:
  it also fires when the page scrolls itself as new conversation items
  arrive, and Chromium sends a pointer move with an unchanged position when
  content shifts under a still pointer, so either would let the agent's own
  output keep presence alive. A person's scroll still arrives as a `wheel`, a
  key or a press on the scrollbar.

Presence holds while a session is open, the window has focus and the last
input is under 300 seconds old. The page sends its state to bunki-core with
`POST /api/presence`, carrying its workspace root, the open task's id (or
none) and one of three states: `present`, `away` (focus lost or idle) or
`left` (a deliberate leave). A fourth, `open`, isn't about the lease (see Key
Interfaces). The page sends its word on every change of state or session,
and again every 10 seconds while `present`. A `setTimeout` set for the
moment the last input turns 300 seconds old sends `away` then.

bunki-core keeps one entry per holder (one per window, since windows are
one per workspace): the task, the session id it resolves to, the state, the
time of the last word from the page, and the lease's own state. The loop
renews only while the state is `present` and the last word is under 30
seconds old. The page can't run koto, and the main process can't see input
in a sandboxed page without a preload bunki doesn't have; bunki-core can run
koto and outlives nothing it shouldn't.

#### Alternatives Considered

- **The main process computes focus and forwards it.** Electron's main
  process sees window focus but not in-page input, so it would still need the
  page; it has no channel to bunki-core but the standard input pipe that
  today only signals the main process's death. Rejected: two sources for one
  fact, joined over a new protocol.
- **The page runs the lease timer and bunki-core only runs koto on demand.**
  Rejected: a page that hangs would leave renewals to its own timers, and
  bunki-core would need a per-request lease route anyway; holding the timer
  in bunki-core lets it apply the cutoff on its own clock.
- **Report koto `activity` on input instead of a lease.** Rejected by the
  requirements: koto counts activity for 900 seconds, far past the
  120-second bound.

### Decision 4: The renewal loop, its cutoffs and its releases

Resolved inline.

#### Chosen: a one-second loop in a new `presence` package

`core/internal/presence` runs a loop that ticks every second until
bunki-core's context ends, the held loop's shape. On each tick, for each
holder:

- **Take or renew.** When the state is `present`, the last word is under 30
  seconds old, no take is in flight, and either no lease is held for the
  resolved session id or the last successful take started 40 or more
  seconds ago, it runs `koto session mode lease <session id> --holder
  <holder> --for 120`. A take after `away` turns back to `present` runs on
  the next tick, so a return renews within a second.
- **Session id changes.** The loop resolves the task's current session id
  from the listing when presence for the task starts and at each renewal, and
  reads the listing for that only then (and once a tick while a launch is
  pending). When the id differs from the leased one (a resume or a cleared
  context), the old id gets a release and the new one a take. A task the
  listing names with no session id yet stays `pending` and is looked up
  again on the next tick.
- **Release.** A `left` state, a `present` naming a different task, or a
  window's entry being replaced releases the lease on the session left with
  `koto session mode lease <session id> --holder <holder> --release`, when
  no release for that holder is in flight; otherwise on the next tick. A
  release that fails isn't retried: the lease lapses within 120 seconds.
- **Abandon.** `away`, or a last word 30 or more seconds old, stops renewing.
  A take not yet started is never started; a take already running finishes,
  since killing it after koto wrote changes nothing.

A holder's entry is dropped once it holds no lease and its last word is 30
or more seconds old; entries are keyed by holder, and a holder exists only
for a workspace niwa lists, so the table never holds more than one entry per
listed workspace.

At most one take and one release are alive per holder, each killed with its
process group at 3 seconds. A switch from one session to another is one of
each, run together. No route waits on the loop: `POST /api/presence` records
the state and answers at once with the lease's last known outcome.

**Shutdown.** bunki-core's context ends on an interrupt, a quit, or its
standard input closing (the main process died). The loop checks the
context before starting any take, so no lease is taken after that. Shutdown
then releases every lease the loop holds, all at once, inside the existing
`api.ShutdownLimit` of 3 seconds and inside the app's 5-second quit bound;
a release cut off there lapses on koto's clock.

**The bound, route by route.** A take run that started at time *s* has koto
write the lease no later than *s* + 3 seconds (the koto limit), so it
expires by *s* + 123 seconds. No take starts after the evidence of presence
stops, so:

| Route | Lease gone by |
|-------|---------------|
| deliberate leave, close, quit | release, within 5 s; else as below |
| focus lost, idle 300 s | 123 s after the change |
| page hangs or crashes | last word + 30 s + 123 s at most |
| main process killed | stdin closes, releases within 3 s; else 123 s |
| every bunki process killed | 120 s after koto's write of the last take |

The 3 seconds over 120 is a take already running when presence ended, and
matches the 123 seconds the acceptance checks allow. The page route is
bounded by the cutoff of 30 seconds, under the 40 the requirements allow,
with a 10-second beat that survives one lost beat with room to spare.

#### Alternatives Considered

- **A per-holder goroutine with its own timer.** Rejected: one loop with a
  tick is how the held loop already works, is simple to stop on the context,
  and keeps "at most one in flight" a field check, not a channel protocol.
- **Kill a running take when presence ends.** Rejected: koto may already
  have written; a kill would only lose the answer.
- **Release on focus loss.** Rejected by the requirements: a glance at
  another application would flip the session and anything acting on the
  flip would hit the owner mid-thought.

### Decision 5: Whether a message from the window stretches presence

Resolved inline.

#### Chosen: nothing on the path reports one, and the guards keep it so

A message the owner sends from the window must not keep the session
interactive past the lease's bound. Every path a window message or answer
takes was checked:

- A send, a held message's delivery and "Decline and send" all run `niwa
  retask`. niwa claims the prompt in its session ledger before delivering
  it, and the mode request's activity is read through that ledger, so a
  retasked prompt is never reported as a person's activity
  (`TestModeRequestNeverReportsADeliveredPrompt` in niwa#1192).
- An answer on a permission card goes back through bunki's
  `PermissionRequest` hook; it isn't a prompt and makes no transcript turn.
- koto's `activity` member is written only by `koto session mode activity`
  or by a `get` carrying `--caller-active-*` values. bunki runs neither
  (the guards fail a planted `activity`), and niwa's adapter passes only the
  ledger's person activity.
- koto itself reads no transcript to infer activity.

So after presence ends, nothing bunki or niwa does turns a window message
into koto activity, and the table in Decision 4 is the whole bound. A
person typing into the session from a terminal (after `claude attach`, say)
is activity niwa reports, and keeps the session interactive by koto's rule,
as intended.

#### Alternatives Considered

- **Have bunki report the owner's sends as activity.** Rejected: 900 seconds
  of activity breaks the 120-second bound, and the lease already covers the
  owner while they type.

### Decision 6: How the new koto shapes are held

Resolved inline.

#### Chosen: three `kotorun` invocations on validated types, admitted exactly by every guard

`kotorun` gains three functions, each one `invocation` literal of constants
and validated values, run from `RootDir` (`/`):

- `Launch(ctx, id niwarun.SessionID, at LaunchTime)`:
  `session mode launch <id> --mode auto --by person --at <at> --label dispatch`;
- `Lease(ctx, id niwarun.SessionID, h Holder)`:
  `session mode lease <id> --holder <h> --for 120`;
- `Release(ctx, id niwarun.SessionID, h Holder)`:
  `session mode lease <id> --holder <h> --release`.

`Holder` is made only by `HolderFor(workspaceRoot)` (`bunki:` and 16 lower-case
hex digits of SHA-256 of the clean absolute root), and `LaunchTime` only by
`LaunchTimeOf(time.Time)` (UTC, milliseconds, `Z`). Each run's environment is
`kotorun.Env`, niwa's allow-listed environment, which already carries no
`CLAUDE_CODE_SESSION_ID`, no `KOTO_ANCHOR` and no `KOTO_SESSION_` variable,
plus `KOTO_SESSION_BACKEND=local`; a test pins that for each new shape. The
dispatch gains its form without `--interactive`, chosen by a field on
`DispatchRequest`, in all four name and skill combinations.

`core/tools/readonlycheck` admits exactly these shapes and their value types;
its self-test fails each planted variant (an added flag, `--for 60`, no
`--for`, a `set`, an `activity`, a holder literal, `--mode interactive`, `--by
agent`, another label). The strace allow-list admits the same argv and the
environment rule, and fails a lease run carrying `CLAUDE_CODE_SESSION_ID`.
The fake koto answers all three, and the scripted end-to-end session drives
each.

#### Alternatives Considered

- **One generic `Mode(args ...string)` runner.** Rejected: the guards hold
  shapes by their literal argument lists, and a variadic runner is exactly
  what they exist to refuse.

## Decision Outcome

A window start drops `--interactive` only in a workspace that loads koto's
start hook and configures niwa's mode command, with niwa new enough to ask
it. For such a start, bunki-core keeps a pending launch and writes `koto
session mode launch ... --mode auto --by person --label dispatch` as soon as
the listing names the session and koto holds its anchor. The page computes
presence from the open conversation, focus and input in the last 300
seconds, and tells bunki-core `present`, `away` or `left`, beating every 10
seconds. A one-second loop in bunki-core holds one 120-second lease per
window's holder, renews it every 40 seconds while the page says `present` and
has spoken in the last 30 seconds, releases on a deliberate leave and at
shutdown, and starts nothing once its context ends. Nothing on the path turns
a window message into koto activity. The pieces fit because each fact is
computed where it is visible, the only process that can run koto holds every
timer, and time on koto's clock ends every lease no matter which process
dies.

## Solution Architecture

### Overview

Four parts change. The page gains a presence tracker. bunki-core gains a
`presence` package with its loop and one route. `kotorun` gains three shapes
and `niwarun` the dispatch form without `--interactive`. The guards and the
desktop tool check follow.

### Components

- **`ui/src/presence.ts`** (new). Tracks the open task, focus and last input;
  computes the state; posts it on change and every 10 seconds while
  `present`; sends `left` on a deliberate leave and on `pagehide` with
  `fetch(..., {keepalive: true})`, which carries the credential header and
  which Chromium hands to the browser process so it survives the page's
  teardown; a `left` that never arrives leaves the lease to lapse under the
  page cutoff. Exposes the lease outcome from each answer.
- **`ui/src/App.tsx`, `ui/src/Conversation.tsx`** (edit). Feed the tracker
  the open task; the conversation shows one notice, "bunki can't tell koto
  you're here, so this session may be treated as unattended", while the
  outcome for the open task is `failed`.
- **`core/internal/presence`** (new). `Table` (per holder: workspace,
  task, leased session id, state, last word, last take's start and outcome,
  in-flight flags), `Launches` (pending window starts), and `Run(ctx)`, the
  loop. It takes `Tasks func(ctx) ([]tasks.Task, bool)` (the reader the held
  loop uses) and a koto runner interface, so tests drive it with a fake
  clock and a fake koto.
- **`core/internal/api/presence.go`** (new). `POST /api/presence`: checks the
  credential like every route, validates the workspace against niwa's listed
  workspaces and the task against the latest listing for that workspace on
  this host, records the state, and answers the lease outcome.
- **`core/internal/api/start.go`** (edit). Reads the start condition
  (Decision 2) for the chosen workspace, sets the dispatch form, and on a
  started answer without `--interactive` adds a pending launch.
- **`core/internal/skills`** (edit). `Enabled` takes a plugin name;
  `config.go` gains the `[session.answers.mode]` command reader.
- **`core/internal/kotorun`** (edit). `Holder`, `LaunchTime`, `Launch`,
  `Lease`, `Release`.
- **`core/internal/niwarun/dispatch.go`** (edit). `DispatchRequest.Auto` and
  the four argument lists without `--interactive`.
- **`core/cmd/bunki-core/main.go`** (edit). Starts the presence loop beside
  the held loop and runs its release-all inside the shutdown accounting.
- **`core/tools/readonlycheck`, the strace allow-list in
  `core/cmd/bunki-core/trace_test.go`, `core/tools/fakeniwa` and the fake
  koto, `core/tools/fixture/script.go`** (edit). The shapes of Decision 6.
- **`desktop/src/main/toolkit.ts`** (edit). koto's minimum to 0.56.0 and
  niwa's to the release with the mode question.

### Key Interfaces

The page's word:

```json
POST /api/presence
{"workspace":"/home/me/ws","task":"<task id or null>","state":"present","window":"<id>","word":1}
```

`state` is `present`, `away` or `left`. A `present` with `task` null is
refused as `bad-request`. `window` names one load of the page and `word` counts
its words. Neither touches the lease: they're for the requests of the sessions
bunki runs itself, and so is a fourth state, `open`, which is answered with 204
alone. A window repeats it every 10 seconds while it's `away`, and says it once
for the next session on a switch, ahead of the words that wait for the last
one's `left` to be answered. The answer to the other three:

```json
{"lease":"held"}
```

`lease` is `held` (the last take for this task succeeded), `pending` (no take
yet, or koto answered `no_anchor`), `failed` (koto missing, a refusal other
than `no_anchor`, a time-out or unreadable output; retried at the next
renewal) or `none` (no lease wanted).

The koto runs, from `/`:

```text
koto session mode launch <session id> --mode auto --by person --at 2026-12-17T20:00:00.123Z --label dispatch
koto session mode lease <session id> --holder bunki:3f2a9c0d1e4b5a67 --for 120
koto session mode lease <session id> --holder bunki:3f2a9c0d1e4b5a67 --release
```

A run's outcome is read from its exit and its JSON: an answer object is
success; `{"error":{"code":"no_anchor",...}}` with exit 2 is `pending`; any
other is `failed`.

### Data Flow

The owner starts a session from the form in a workspace that meets Decision
2. bunki-core dispatches without `--interactive` and records a pending
launch at the time niwa answered. The window opens the new conversation;
the tracker posts `present`. Each tick, the loop finds the dispatch's
session id once the listing names it, runs the lease and then the launch; both
answer `no_anchor` until the start hook has run, then succeed on the next
tick. koto now reads the session `interactive` because `lease`, with a
`launch` record of mode `auto` underneath.

The owner switches to another application. The tracker posts `away`; the
loop stops renewing; 120 seconds after the last take's write the session
reads `auto` because `record`. Coming back posts `present`, and the next tick
renews. Opening the home view posts `left`; the loop releases and the session
reads `auto` within a second or two. If the page hangs, its beats stop and
the loop stops renewing 30 seconds after the last one. If the main process
dies, bunki-core's standard input closes, the loop stops, and shutdown
releases. If everything dies, koto's clock ends the lease.

## Implementation Approach

### Phase 1: The koto shapes and their guards

`kotorun`'s three functions with `Holder` and `LaunchTime`, the dispatch form
without `--interactive` (not yet chosen by anything), the readonlycheck
admissions and planted variants, the strace allow-list entries, the fake
koto's answers, and the environment test. Nothing calls the new shapes yet but
tests, and no minimum moves.

### Phase 2: The presence loop and route

`core/internal/presence` with its loop, cutoffs, in-flight limits, id-change
handling and release-all, tested against a fake clock and fake koto for
every row of the bound table; `POST /api/presence`; the loop's start and
shutdown in `main.go`. koto's minimum in the desktop tool check rises to
0.56.0 here, since this is the first phase that runs a lease.

### Phase 3: The page tracker and the notice

`ui/src/presence.ts`, its wiring into the open conversation and the
deliberate leaves, the `pagehide` release, and the notice. Unit tests drive
focus, blur, input and timers with fakes.

### Phase 4: The auto launch

The start condition readers in `skills`, `start.go` choosing the form, and
the pending launches in the loop, and niwa's minimum in the desktop tool
check raised to the release with the mode question. The scripted end-to-end
session drives a start, a launch and a lease through the fake koto. This
phase switches the behaviour on, so it lands last, and it waits for that
niwa release; Phases 1 to 3 don't, and presence alone already helps
sessions started from a terminal.

### Phase 5: Walks and the state description

Window walks against a real koto, in a workspace whose root
`.niwa/workspace.toml` names a mode command and enables koto's plugin, for
each acceptance check (start and leave,
focus away and back, idle, close, quit, SIGKILL of the main process and of
everything, two windows, a hand-set mode), and `CLAUDE.md`'s State section
updated to describe the presence loop and the new shapes.

## Security Considerations

**The new route is the first that changes whether a session reads as
attended.** It sits behind bunki-core's existing guard: the Host must be the
printed loopback address, every `/api/` request needs the per-run
credential, and a request that changes something needs the page's exact
Origin, which the `pagehide` request carries since the page is served from
bunki-core's own origin. Its body is read through `http.MaxBytesReader` with
a small cap, like the message route's, and the table holds at most one entry
per workspace niwa lists. A same-user process that reads the credential
(from the page's memory, or another same-user route such as the process
table) could post `present` and hold a session interactive. It could as
well run `koto session mode lease` itself: koto accepts a lease from any
program outside an agent session, and the requirements accept that trust in
the program, so the route adds no power such a process lacks.

**Argument injection.** Every value reaching koto's argv is a validated type:
the session id by `niwarun.SessionID`'s check (starts with a letter, so never
a flag), the holder from a SHA-256 of the workspace root (never the root
itself), the launch time formatted by bunki-core. The page's workspace and
task are checked against niwa's own listings before any is used, and a task
not on this host's listing is refused. readonlycheck holds the literals.

**An agent's own output can't hold presence open through bunki.** The page
decides presence from input to its own window, and counts only trusted
key, press, wheel and moved-pointer events, never `scroll` or a pointer move
with an unchanged position, so a conversation streaming into a focused,
untouched window still goes idle at 300 seconds. Content an agent writes
into the conversation is rendered as text, as it is today, so it can't run
script in the page to post `present` itself.

**An agent that bypasses bunki is out of bunki's reach.** koto's refusal of
lease writes inside an agent session reads the session's environment, so an
agent with a shell can unset those variables and run `koto session mode
lease`, `launch` or `set` itself. That is a limit of koto's in-session check,
which koto's own design names advisory against a same-user process; bunki
neither adds to it nor can close it. bunki-core removes the variables from
its own koto runs only so its legitimate leases aren't refused when bunki
itself was started from a shell inside a session.

**Argument injection.** Every value reaching koto's argv is a validated type:
the session id by `niwarun.SessionID`'s check (starts with a letter, so never
a flag), the holder from a SHA-256 of the workspace root (never the root
itself), the launch time formatted by bunki-core. The argv is passed without
a shell. The page's workspace and task are checked against niwa's own
listings before any is used, and a task not on this host's listing is
refused. readonlycheck holds the literals.

**One holder per workspace.** The holder depends only on the workspace root,
as the requirements fix it, so two bunki processes on one host would share
it and one's release would drop the other's lease. bunki's single-instance
lock allows one per host; were it bypassed, the failure is toward
unattended, and is listed under Negative.

**koto's files stay unread by bunki-core.** It learns each outcome only from
koto's answer. The strace check is scoped to bunki-core's own process, since
the koto it starts opens its store as it always does.

**The mode command bunki checks for is the owner's.** bunki only tests that
the workspace's configuration names one; it never runs it, and can't tell
whether it works. niwa covers a command that fails: a failed, timed-out or
unreadable answer leaves the dialog alone without `final_say` and reads as
can't tell with it, and keeps the session at removal (niwa#1192 and #1193,
`TestRemovalModeCantTellForEachFailure`,
`TestModeAnswerFailureWithoutFinalSayLeavesTheSession`). A command that
answers wrongly but cleanly is the owner's configuration, outside bunki.

**When a lease fails, the session can read unattended with the owner in it.**
After the launch record, a failed lease (koto gone from the search path, a
refusal, a time-out) leaves the session reading `auto`, so niwa's dialog
handling could act on it. bunki can't push the read back toward interactive
without running `set`, which would override the owner's own word. The
requirements' answer is the notice on the open conversation, shown at the
first failure and kept until a take succeeds; a failed take is retried at
the next renewal, and koto missing at start already stops the app at its
tool check. This is a residual risk the owner should know about.

**Secrets.** No new credential is read or passed, and koto runs with the
local backend only, so no cloud credential reaches it.

## Consequences

### Positive

- Sessions the owner starts from the window and leaves read as unattended,
  so the stall check, the push and the permission rule can reach them.
- The session the owner is in reads interactive within a second of opening
  it and stays so through short switches away.
- Every lease ends on koto's clock with no process running, so a crash can
  leave a session exempt for at most a couple of minutes.
- The same presence lease covers sessions started from a terminal and
  opened in the window, with no launch record written for them.

### Negative

- Presence is a proxy. Reading a long conversation without touching
  anything for five minutes ends it, and a focused window left alone keeps a
  session exempt for up to seven minutes.
- A page that hangs keeps its lease for up to about two and a half minutes.
- A bunki that quits in the seconds between a start and its anchor leaves
  the launch record to niwa's adapter, so that session reads interactive
  until niwa first asks about it.
- A workspace whose mode command lives only in an overlay bunki doesn't read
  keeps `--interactive`.
- bunki's niwa and koto minimums rise, so the auto launch can't ship before
  niwa's mode question is released.
- A failed lease on a window-started session leaves it reading unattended
  while the owner is in it, with only a notice to say so.
- Two bunki processes on one host, were the single-instance lock bypassed,
  would release each other's leases.

### Mitigations

- The proxy: the two-week tally the requirements set measures its misses,
  and the input filter keeps the agent's own output from stretching it.
- The hung page: the 30-second cutoff is tighter than the 40 seconds
  allowed.
- The quit before the anchor, and the overlay workspace: both fall back to
  interactive, the mistake the owner ranked as the lesser one, and koto's
  start hook taking a launch value from niwa would close the first; bunki's
  write would then do nothing and can be dropped later.
- The minimums: presence (Phases 1 to 3) ships first and helps sessions
  started from a terminal; only Phase 4 waits on niwa.
- The failed lease: the notice, a retry at every renewal, and koto's
  presence checked at start.
- The shared holder: the single-instance lock.
