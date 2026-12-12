---
schema: design/v1
status: Draft
problem: |
  bunki-core is built and checked to be read-only, and nothing it reads tells
  it whether a session is mid-turn. To let a person start tasks and talk to
  them from the page, the core has to run state-changing niwa commands,
  keep messages waiting for a turn's end in files of its own, tell working
  sessions from ones whose turn ended, accept acting requests only from the
  person's own page, and find niwa and the person's tools when a desktop
  launcher starts it, all on niwa v0.49.0's released contract.
upstream: docs/prds/PRD-bunki-start-and-talk-to-task.md
---

# DESIGN: bunki start and talk to a task

## Status

Draft

## Context and Problem Statement

bunki-core today is a Go program, standard library only, serving an embedded
React page on 127.0.0.1. On each request it runs `niwa sessions --json` (or
reads niwa's record files on older niwas) and, for a selected task, reads the
one harness record that holds its conversation. It keeps no state between
requests. It's read-only by construction: lint rules ban write calls and
process starts outside two packages (`core/internal/fsread`, which only reads,
and `core/internal/niwarun`, which only runs `niwa sessions --json`);
`core/tools/readonlycheck` checks the binary's whole dependency graph the same
way; a sentinel run fails if any file under a fixture home changes; and an
end-to-end test under strace checks that the only program started is
`niwa sessions --json`. The page polls every 5 seconds.

The PRD asks for five things this structure can't do yet.

**Acting through niwa.** The person starts a task from a sentence, a
workspace and a run-as choice (plain, or a shirabe skill invoked on the first
turn as `/<skill> <text>`), and bunki starts it with `niwa dispatch`,
detached, interactive, with machine-readable output. Replies and messages go
through `niwa retask`, with `--interrupt` when the person chooses to stop the
turn. niwa v0.49.0 decides the workspace from the working directory (neither
command takes `--workspace`), refuses a busy session with reason `busy`
rather than queueing, and declines any pending permission request or
question before delivering. A start provisions a whole niwa instance and can
take minutes, longer than the 10-second limit `niwarun` puts on every run
today. Every niwa answer must be read by schema and reason word, never by
wording, and any reason word bunki doesn't know gets a fixed fallback
sentence.

**Knowing a turn ended.** The list has to mark each task Working, Your turn,
Not running or Unknown, and Your turn only when the session has really ended
its turn with no background work running; a task waiting on a permission
request or a question dialog is never Your turn, and a task bunki can't read
is Unknown, never Working. niwa v0.49.0's parseable output carries no turn
state: `niwa sessions --json` says whether the harness still lists a session
and when a person was last active, nothing more. Research on this machine
found the harness's record marks a turn's end with a `system` line of subtype
`turn_duration`, which never appeared mid-turn in 18,662 turns, but is absent
after interrupts, stops and crashes, and a session waiting on a permission
prompt looks like a running tool call in the record. The harness's own
per-process status (`busy`, `idle`, `waiting`, `shell`) is what `niwa retask`
consults to refuse busy sessions.

**Holding a message.** "Send when the turn ends" has no niwa support, so
bunki holds the message, survives its own restart with it, retries no more
than every 5 seconds and at least every 10 per task, treats `busy` as "not
yet", and on any other refusal hands the text back to the person. This is
the first time bunki writes files: the PRD requires one owner-only per-user
directory and nothing written anywhere else. Where that directory sits is
settled by the unsigned desktop package feature's design, not here.

**Keeping "looking changes nothing".** Opening, reading and refreshing must
still change nothing. bunki may run only `niwa sessions --json`, `niwa
workspace list --json`, `niwa dispatch` and `niwa retask` (plus, once per
start, whatever the desktop package design names for finding tools), read
only niwa's
output, session records, the harness's state for the marks and the installed
shirabe plugin's skill list, and write only its own directory. The build has
to keep enforcing this, with each guard shown failing on purpose. And
because a request can now start an agent, requests that act must carry a
credential bunki creates at start and gives only to the page it serves, so
another web page or another local user can't act.

**Starting from a launcher.** A packaged app is started by a desktop launcher
with a minimal environment, and niwa, koto and shirabe live under
`~/.tsuku/tools/current`, which isn't on that PATH. bunki must still find
niwa, and tasks it starts must find `claude`, `koto` and the person's other
tools as they would from a terminal. How bunki finds them is settled by the
unsigned desktop package feature's design, being written alongside this
one; this design only has to keep this feature's code behind one seam that can adopt
that answer. Telling niwa older than v0.49.0 from a current one, without
parsing `niwa version`, is this design's own question.

The PRD also fixes requirements for two later features (making a workspace,
the permission card); this design leaves room for them without building
them. This feature depends on tsukumogami/bunki#10 (the task list refuses
instance names containing `+`) being fixed separately before its acceptance
walks can pass.

## Decision Drivers

- **niwa's released contract only.** niwa v0.49.0 is the floor; nothing
  unreleased. Branch on `schema` and reason words; ignore unknown fields;
  show `detail` only as plain text.
- **Every task interactive, every message through niwa.** No hook attached,
  no permission request held, no direct harness launch.
- **Sending never trusts the mark.** Whatever the page shows, niwa's retask
  result decides whether a message was delivered.
- **Fail toward Unknown.** Harness surfaces aren't a documented contract; any
  read that fails or doesn't match the known shape yields Unknown.
- **Enforced, not stated.** The new write and process rules are checked by
  the build and by run-time tests the way the read-only rules are, each with
  a planted violation.
- **Small, deletable seams.** The mark reader and the skill-list reader each
  sit behind one interface, so a later niwa that reports turn state, or a
  later shirabe command that lists skills, replaces one package.
- **Standard library only** in the core, as today.
- **Promptness without a new transport.** A started task listed within 5
  seconds of niwa reporting it; conversation items and mark changes within
  10 seconds; a held message delivered within 15 seconds of niwa first
  accepting it, with 20 listed tasks.
- **macOS and Ubuntu 24.04.** Automated tests pass on both; walks on Linux.

## Considered Options

### Decision 1: Where the marks come from

Resolved inline.

The list marks each task Working, Your turn, Not running or Unknown, and
Your turn must mean the turn really ended with no background work. niwa
v0.49.0's parseable output carries no turn state, and the PRD allows nothing
unreleased. The harness keeps one small JSON record per live process under
`<harness home>/sessions/<pid>.json`, with `sessionId`, `status` (`busy`,
`idle`, `waiting`, `shell`) and `waitingFor`; it's the status `niwa retask`
consults before refusing a busy session. The transcript marks a turn's end
with a `system` line of subtype `turn_duration`.

Key assumptions:

- The per-process record keeps its field names across the harness versions
  in use. If it changes, marks turn Unknown and delivery is unaffected,
  because sending never trusts the mark.
- A record left behind by a crashed process is rare. While it lingers, the
  mark can read Working until the harness removes it; this is a known
  limitation.

#### Chosen: the harness's per-process status, cross-checked

A `marks` package reads, for each listed session, the live per-process
record whose `sessionId` matches, niwa's `exists` field, and the kind of the
transcript's last turn-bearing line. The mapping is:

- no live record and niwa's `exists` isn't true: Not running;
- `busy` or `shell`: Working;
- `waiting` (a permission request or a question): Working in this feature,
  never Your turn; the later permission card gives it a mark of its own;
- `idle`: Your turn only when the transcript's last turn-bearing line is a
  `turn_duration` line, otherwise Working, which covers the moment between
  the harness flipping its status and the transcript catching up;
- an unreadable record, an unknown status, or two live records for one
  session: Unknown.

This agrees with what delivery will do, since it's the same status retask
checks, and it tells a permission wait and background work apart from a
finished turn, which the transcript alone can't. The transcript check reuses
the conversation reader bunki already has and keeps only the line's subtype,
never its content.

#### Alternatives Considered

- **The transcript's `turn_duration` line alone.** Rejected: a permission
  prompt or a crash reads Working forever, and background work after a
  turn's end is invisible.
- **Running `claude agents --json` on each refresh.** Rejected: a second
  program on every refresh, outside the allowed set, and slower.
- **niwa's job state files.** Rejected: they hold a credential in their
  environment block, so reading them widens what bunki touches.
- **Probing with `niwa retask`.** Rejected: it changes state when it
  succeeds, so it can't be used to draw a mark.
- **Waiting for niwa to report turn state.** Rejected: needs an unreleased
  niwa.

### Decision 2: Where a held message lives

Resolved inline.

niwa refuses a busy session and doesn't queue, so "Send when the turn ends"
needs bunki to keep the text, keep trying, and survive its own restart. The
PRD allows one held message per task, appended to by later messages, and
withdrawable.

Key assumptions:

- One core process per data directory. A lock file created exclusively in
  the data directory at start refuses a second core.

#### Chosen: one file per task, delivered by a loop in the core

Each held message is one JSON file under `<data dir>/held/`, named by the
task's id (already validated as a plain token), owner-only, written
atomically (temporary file, fsync, rename). A delivery loop in the core
ticks every second. For each held task it tries `niwa retask --json` when the
latest mark is Your turn or Not running and at least 5 seconds have passed
since its last attempt, and otherwise once 10 seconds have passed. A `busy`
refusal keeps the file. A delivered answer removes it and records the
delivery for the page. Any other refusal moves the file to a `returned`
state holding the text, reason word and detail, until the page puts the text
back in the message box and acknowledges. At start the loop reads the
directory, so a message held when the app closed is delivered late rather
than lost; files it can't read are reported once and left untouched.

A file per task makes "one held message per task" structural, keeps each
append a read-modify-write of one small file, and limits a bad write to one
task.

#### Alternatives Considered

- **Memory only.** Rejected: lost on restart, which the PRD forbids.
- **Browser storage.** Rejected: delivery would need the page open, and
  another browser wouldn't see it.
- **One journal for all tasks.** Rejected: one bad write affects every held
  message, and one-per-task becomes a rule to enforce rather than a shape.
- **A queue of separate messages per task.** Rejected: each would wake the
  session separately; the PRD settled on one combined message.

### Decision 3: How the read-only rule changes

Resolved inline.

Today the build enforces read-only behaviour with lint bans, an AST check
over the whole dependency graph, a sentinel run that fails if any fixture
file changes, and an strace test that allows only `niwa sessions --json`.
The PRD keeps the guarantee's shape (looking changes nothing; acting changes
only bunki's directory and runs only named niwa commands) and requires it to
stay enforced.

Key assumptions:

- Whatever the desktop package design runs to find tools can sit behind
  the one seam of Decision 6 with a single named guard exception.

#### Chosen: keep every guard and narrow each to named exceptions

- A new `core/internal/appdata` package is the only one allowed to write,
  and only under the data directory it was opened on. It opens the root
  once, refuses symlinks (`O_NOFOLLOW` and lstat checks), creates
  directories 0700 and files 0600, and exposes only `Write`, `Read`,
  `Remove` and `List` on validated plain names.
- `niwarun` grows typed functions for the four allowed niwa commands with
  fixed argument shapes and no free-form argv:
  `sessions --json [target]`, `workspace list --json`,
  `dispatch --detach --json --interactive --keep-alive=false --environment - [--name n] [--skill s] -- <prompt>`,
  and `retask --json [--interrupt] -- <target> <prompt>`.
- Lint's write and process bans stay global, with path exclusions only for
  `appdata`'s write calls.
- `readonlycheck` keeps its rule that a process start names the literal
  `niwa`, and gains a rule that every `niwarun` call builds its arguments
  from constants plus validated values.
- The sentinel gains a scripted start, send, hold, withdraw and delivery,
  and fails if anything outside the data directory changes.
- The strace test accepts exactly the four niwa command shapes.
- Each guard keeps its planted-violation self-test and gains one per new
  exception.
- Run timeouts become per command: listing and workspace list 10 seconds,
  retask 2 minutes, dispatch 10 minutes.

If the desktop package design names a program to run for finding tools, it
lives inside the Decision 6 seam, and its guard exception is added there with
its own self-test.

#### Alternatives Considered

- **Dropping the guards and relying on review.** Rejected: the PRD keeps
  "enforced, not stated".
- **A separate writer process.** Rejected: two binaries and an IPC channel
  for the same guarantee.
- **Letting `niwarun` take arbitrary argv.** Rejected: the AST check
  couldn't tell an allowed call from any other niwa command.

### Decision 4: How the acting routes are guarded

Delegated to /decision.

Once bunki can start tasks and send messages, a forged request runs an agent
as the person. Today's guard checks Host, refuses an `/api/` request with
another site's Origin or `Sec-Fetch-Site: cross-site`, and lets a request
with no Origin through. Any local user can reach the loopback port, and curl
can send any Host and Origin.

Three facts shape the answer. Anything served without a credential,
`GET /` included, is readable by every local user, so the credential can't
live in the HTML. Cookies on `127.0.0.1` aren't isolated by port, and two
loopback ports count as the same site, so a server another user runs on a
sibling port receives a `SameSite=Strict` cookie once the person's browser
lands there. And on Ubuntu the default link handler starts the browser with
the URL as an argument while `/proc` is readable by every user, so a link
Ctrl+clicked from the terminal with no browser running sits in a
world-readable command line for that browser's whole life.

Key assumptions:

- The supported browsers send the exact Origin on a same-origin `fetch`
  POST. If not, the page's own acting requests are refused, and the guard
  would accept `Sec-Fetch-Site: same-origin` in place of a missing Origin.
- The person's terminal scrollback, browser profile and clipboard are
  readable only by their own account.
- On macOS a clicked link reaches the browser without passing through
  another-user-readable process arguments. If not, the single-use code
  covers it the same way as on Linux.
- No browser restores `localStorage` for `127.0.0.1:<port>` to anyone but
  the profile owner.

#### Chosen: a single-use start code exchanged for a per-start credential

At start, bunki-core makes two random values with `crypto/rand` and keeps
both in memory only: a 32-byte credential and a single-use start code. It
prints `http://127.0.0.1:<port>/#<code>`; a fragment never reaches a server,
a proxy or a Referer.

The page reads `location.hash` before it renders, strips it with
`history.replaceState`, and POSTs the code once to `POST /api/session`, which
answers with the credential. The first valid exchange spends the code; a
spent or unknown code gets 403 with reason `link-used`. There's no failure
cap, revoke-on-reuse or expiry, since each would let a local user who read
the code lock the person out. The page keeps the credential in
`localStorage`, which is scoped to `http://127.0.0.1:<port>` (so a sibling
port can't read it) and lets reloads and new tabs work for the whole start.
It sends the credential as an `X-Bunki-Credential` header from the one fetch
wrapper in `ui/src/api.ts`. The header isn't CORS-safelisted, so a
cross-origin caller would need a preflight, which bunki never answers. The
core compares with `crypto/subtle.ConstantTimeCompare`.

The guard becomes:

- every request: Host must equal the printed address, as today;
- every `/api/*` request, reads included: the credential header must match,
  a foreign Origin (including `null`) is refused, and `Sec-Fetch-Site`, when
  sent, must be `same-origin` (a sibling loopback port sends `same-site`,
  which today's check lets through);
- acting routes and the exchange: POST (or DELETE) only, and Origin must be
  present and exactly `http://127.0.0.1:<port>`;
- `GET /` and `/assets/*` stay open; they hold no data, and the page must load
  before it can read the fragment.

A missing or refused credential gets 403 with reason `credential-refused`;
the page clears its stored value and shows "Open the link bunki printed when
it started." That covers a tab opened on the bare address and one left from
an earlier start, since both values change every start. If the exchange
answers `link-used` while the page holds no working credential, the page
says someone else may have used the link and that restarting bunki issues a
new one.

Port-scoped browser storage is the only carrier a browser page has that no
other local user and no other origin can read. The single-use code means a
copy caught from a world-readable command line is dead once the page has
used it; an attacker who wins the race makes the person's page fail
visibly, and a restart rotates both values. Gating reads costs nothing once
the page holds a header credential, and closes a real gap: held messages
are owner-only on disk, and an open read API would serve the same text to
any local user.

#### Alternatives Considered

- **A reusable per-start secret in the fragment, sent as a header.**
  Rejected: a copy caught from a cold-started browser's world-readable
  command line stays a working credential, silently, for the whole start.
- **A query token exchanged for an HttpOnly `SameSite=Strict` cookie.**
  Rejected: cookies aren't port-isolated, so another local user's loopback
  server collects the cookie and replays it with a forged Origin.
- **The credential embedded in the served HTML.** Rejected: any local user
  can `GET /` with the right Host and read it.
- **A Unix socket or file permissions.** Rejected for now: no browser can
  reach a Unix socket. It's the natural path once a desktop shell's main
  process can proxy for the page.

### Decision 5: Where the run-as list comes from

Resolved inline.

The PRD wants the shirabe skills the harness would load for the person,
read without running another program, with Plain request first. niwa's
`--skill` flag only records telemetry, so a skill run must start with the
slash command as the prompt's first text.

Key assumptions:

- The harness's installed-plugins record keeps its shape (key
  `shirabe@<marketplace>`, entries with `installPath`, `scope`, `version`).
  A change degrades the list to Plain only.
- The workspace's configuration installs shirabe into new niwa instances. If
  it doesn't, the session receives the slash text as a plain request; this is
  a known limitation.

#### Chosen: the harness's installed-plugins record

A `skills` package reads `<harness home>/plugins/installed_plugins.json`,
takes the shirabe entry with scope `user` if there is one, else the entry
with the highest version across scopes, and lists the
`skills/<name>/SKILL.md` directories under its install path as
`shirabe:<name>`, alphabetically after Plain request. A skill run sends the
prompt `/shirabe:<name> <first line>` followed by the remaining lines, with
`--skill shirabe:<name>` for niwa's telemetry and `--keep-alive=false` so
niwa doesn't put its own paragraph first. Any failure (no record, no shirabe
entry, an unreadable directory) yields Plain only.

On a machine where shirabe is installed per project, including niwa
instances, a user-scope-only rule would list nothing; the newest installed
version is the best stand-in for what a new instance will load, and skill
names change rarely between versions.

#### Alternatives Considered

- **The user-scope entry only.** Rejected: empty where shirabe is installed
  per project.
- **A list compiled into bunki.** Rejected: stale with every shirabe release.
- **Running `claude plugin list` or a shirabe command.** Rejected: another
  program outside the allowed set.
- **Listing the plugin cache directory.** Rejected: it holds versions the
  harness no longer loads.

### Decision 6: The app's files, finding tools, and niwa's version

Resolved inline.

Where bunki keeps its files and how a launcher-started bunki finds niwa, koto
and shirabe (installed under `~/.tsuku/tools/current`, which a launcher's
PATH doesn't include) are settled by the unsigned desktop package feature's
design, being written alongside this one. Deciding them here would give two
answers. How bunki tells niwa older than v0.49.0 from a current one is this
design's question; `niwa version` has no parseable form.

Key assumptions:

- The desktop package design's answer can be expressed as a data directory
  plus an ordered list of search directories, computed once per start.

#### Chosen: one seam for both, and a contract probe for the version

Both questions follow the desktop package design. This feature's code reads
them through one seam: an `appenv` package whose single
`Resolve(opts) (Env, error)` returns the data directory and the tool search
path. It runs once at start, and its result is handed to everything that
writes files or runs niwa; nothing else computes a path. Until the desktop
package design lands, `Resolve` takes the directory from a required
`--data-dir` flag and the search path from the inherited PATH, so bunki
writes nowhere it wasn't told to. Adopting that design's answer changes only
`Resolve`'s body. niwa is looked up on the search path, and dispatch passes
the path to the task through `--environment -` (`{"path": [...]}`), which
niwa keeps first on the task's PATH across resume and retask.

niwa's version is checked once per start by running
`niwa sessions --json bunki-version-probe` from the filesystem root. A
`niwa.refusal/v1` document whose reason isn't `usage` means v0.49.0 or later;
v0.48.2 answers `usage` because its `sessions` takes no arguments.

#### Alternatives Considered

- **Deciding the platform data directory or a login-shell lookup here.**
  Rejected: owned by the desktop package feature's design.
- **Computing paths at each use site.** Rejected: adopting that design's
  answer would become a change across packages.
- **Parsing `niwa version`.** Rejected: that's matching on wording.

### Decision 7: How the page learns about changes

Resolved inline.

Marks, held-message states and new conversation lines must reach the page
within 10 seconds, and a started task within 5. The page polls every 5
seconds today.

#### Chosen: keep the 5-second poll

The page keeps polling `GET /api/tasks` and the selected conversation every
5 seconds; the new fields ride on the existing answers. Acting requests
answer synchronously, so the person sees a send's result without waiting for
a poll. Each bound in the PRD is met with one poll interval of slack.

#### Alternatives Considered

- **Server-sent events or a WebSocket.** Rejected: a second transport and a
  long-lived connection to guard, for bounds the poll already meets.
- **A faster poll.** Rejected: more niwa runs and harness reads per minute
  with no requirement asking for it.

## Decision Outcome

bunki-core stays a single Go process and gains the ability to act, with
each new power arriving through one named seam that the build still checks.

At start it resolves its data directory and tool search path through one
function whose answer will come from the unsigned desktop package feature's
design (Decision 6), checks niwa's version with a contract probe, takes a
lock on the data directory, and makes a fresh credential and single-use
start code (Decision 4). The page exchanges the code for the credential and
sends it on every data request.

Starting a task and sending a message each run one typed niwa command,
`dispatch` or `retask`, from a fixed argument shape; the only package that
writes files writes under the data directory, and every existing guard
keeps working with these named exceptions (Decision 3). The list's marks
come from the same per-process status the harness keeps and `niwa retask`
consults, cross-checked with niwa's `exists` and the transcript's turn-end
line, and fail toward Unknown (Decision 1). When a send meets a busy session,
or the person chooses to wait, the message becomes one file per task that a
loop in the core keeps delivering through `retask`, across restarts
(Decision 2). The run-as list comes from the harness's installed-plugins
record, and a skill run is the slash command as the prompt's first text
(Decision 5).

The decisions fit together on one rule: the page's marks are advice, and
niwa's answer to `retask` is the only thing that decides whether a message
was delivered. A wrong mark can delay a held message by at most the 10-second
retry, never lose or duplicate it.

Two things change for the earlier read-only page. Every `/api/*` request,
reads included, now needs the credential, which supersedes the read-only
page's acceptance criterion that a data request with no Origin gets 200; and
the printed address now carries the start code in its fragment, so the
line warning that any local user can read the page goes away.

## Solution Architecture

### Overview

bunki-core stays one Go process serving the embedded page on 127.0.0.1. At
start it resolves its environment once (data directory and tool search
path) through the `appenv` seam, checks niwa's version, takes the data
directory's lock, makes a fresh credential and single-use start code, and
starts a delivery loop for
held messages. Reads work as today, with two more read routes (workspaces
and the run-as list) and three additive fields on each task (mark, held
message, refusal state). Acting goes through three new routes that start a
task, send or hold a message, and withdraw a held one. Each acting route
checks the credential and the request's origin, then calls one typed
`niwarun` function; everything bunki writes goes through `appdata`.

### Components

```
core/cmd/bunki-core        flags, start sequence, wiring
core/internal/appenv       Resolve(): data dir + tool search path   (the seam)
core/internal/appdata      the only writer; owner-only files under the data dir
core/internal/niwarun      typed niwa commands: Sessions, Workspaces,
                           Dispatch, Retask, Probe; per-command timeouts
core/internal/marks        harness per-process status + exists + turn end -> mark
core/internal/held         held-message store (on appdata) + delivery loop
core/internal/skills       installed-plugins record -> run-as list
core/internal/guard        credential and origin checks for acting routes
core/internal/refusal      reason word -> sentence table, with the fallback
core/internal/api          routes; uses the packages above
core/internal/tasks, transcript, fsread   as today (transcript gains the
                           last-turn-line kind used by marks)
ui/src                     new-task box, message box, held-message strip,
                           marks, credential handling in the fetch wrapper
```

`appenv` and `appdata` sit under everything that touches the disk; `api`
never builds a path or a niwa argument list itself.

### Key Interfaces

**The seam.**

```go
package appenv
type Env struct {
    DataDir    string   // owner-only directory for bunki's files
    SearchPath []string // directories searched for niwa; passed to tasks
}
func Resolve(opts Options) (Env, error)
```

Until the desktop package design lands, `Options` carries `--data-dir`
(required) and the inherited PATH; adopting that design changes only
`Resolve`.

**niwa commands.** Each function builds a fixed argument list, runs niwa
from the search path with a minimal environment (PATH from the search path,
HOME, LANG, `XDG_*`, `LC_*`, and `CLAUDE_CONFIG_DIR` when set, so tasks use
the person's harness home), and parses by `schema` and reason word only:

| Function | Command | cwd | Timeout |
|---|---|---|---|
| `Sessions` | `niwa sessions --json` | as today | 10 s |
| `Workspaces` | `niwa workspace list --json` | as today | 10 s |
| `Probe` | `niwa sessions --json bunki-version-probe` | `/` | 10 s |
| `Dispatch` | `niwa dispatch --detach --json --interactive --keep-alive=false --environment - [--name n] [--skill s] -- <prompt>` | the chosen workspace folder | 10 min |
| `Retask` | `niwa retask --json [--interrupt] -- <target> <prompt>` | the task's workspace root | 2 min |

`Dispatch` writes `{"path": SearchPath}` to niwa's standard input for
`--environment -`. Timeouts, a missing document and an unreadable document
all return one "couldn't read niwa's answer" result, which the page shows as
the PRD's sentence and never retries on its own.

**Routes.** Every `/api/*` request needs the `X-Bunki-Credential` header
and passes the origin checks of Decision 4; acting routes also need an exact
Origin. `GET /` and `/assets/*` stay open.

| Route | Purpose |
|---|---|
| `POST /api/session` | spends the single-use start code and answers the credential; `link-used` once spent |
| `GET /api/tasks` | as today, plus per task `mark` (`working`, `your_turn`, `not_running`, `unknown`), `held` (text, mode, `returned` reason and detail, or absent), `can_message` (false after unknown-target, job-entry-gone, instance-gone or transcript-gone) |
| `GET /api/tasks/{id}/conversation` | as today; sent messages appear as prompts from the record |
| `GET /api/workspaces` | rows in state `ok`, deduplicated by folder; or the "no workspace yet" state |
| `GET /api/run-as` | `Plain request`, then `shirabe:<name>` alphabetically |
| `POST /api/tasks` | `{workspace, run_as, text}`: one dispatch; answers the new task's id or a refusal |
| `POST /api/tasks/{id}/messages` | `{text, mode: now \| interrupt \| hold}`: `now` sends and turns a `busy` answer into a held message; `interrupt` sends with `--interrupt`; `hold` stores or appends |
| `DELETE /api/tasks/{id}/held` | withdraws the held message and returns its text |
| `POST /api/tasks/{id}/held/ack` | the page took a returned message back into the box |

Each acting answer is a small JSON document: `{"result": "started" |
"delivered" | "held" | "refused" | "unreadable", "reason", "detail",
"declined": [...]}`. `declined` carries niwa's declined calls, with "an
unnamed tool" where niwa gives no name.

**Refusal sentences.** `refusal` maps each dispatch and retask reason word
in niwa v0.49.0 (dispatch: not-in-workspace, disk-floor,
environment-unusable, session-unknown, failed, usage, detach-required;
retask: busy, held-for-person, unknown-target, invalid-record,
job-entry-gone, instance-gone, transcript-gone, options-drift,
policy-tightened, concurrency, environment-unusable, build-forks,
not-in-workspace, usage, failed) to one sentence, and any other word to
"niwa refused this request (reason: `<word>`)." niwa's `detail` is shown
under the sentence as plain text.

**Held file.** `<data dir>/held/<task id>.json`:

```json
{"v":1,"target":"<niwa target>","workspace":"<root>","text":"...",
 "state":"waiting|returned","reason":"","detail":"",
 "created":"<RFC 3339>","last_attempt":"<RFC 3339>"}
```

The data directory also holds `lock` (created exclusively at start, holding
the pid) and nothing else in this feature.

### Data Flow

**Start.** `appenv.Resolve` gives the data directory and search path;
`appdata.Open` creates the directory 0700 if needed and takes `lock` (a
second core exits with a message); `niwarun.Probe` decides between "bunki
can't find niwa", "bunki needs niwa v0.49.0 or later" and ready; the
credential and start code are made; `held` reads `held/` and reports unreadable files once,
leaving them untouched; the address `http://127.0.0.1:<port>/#<code>` is
printed. The page strips the fragment, exchanges the code once, and keeps
the credential in `localStorage`.

**Listing.** On each `GET /api/tasks`, `Sessions` lists tasks as today;
`marks` reads `<harness home>/sessions/*.json` once per request (bounded
count and size), matches records to sessions, and combines status, niwa's
`exists` and the transcript's last turn-bearing line into a mark; `held`
adds each task's held message. Any failed read yields Unknown for that task
only.

**Starting a task.** The page posts the sentence, workspace and run-as
choice and locks its fields. The core validates the workspace against the
latest `Workspaces` answer, builds the prompt (`/shirabe:<name> <first line>`
plus the remaining lines for a skill run, the sentence itself otherwise),
runs `Dispatch` from the workspace folder, and answers. The page unlocks
only on a refusal or an unreadable answer; a started task appears on the
next poll.

**Sending.** For `now`, the core runs `Retask`. Delivered: the answer
carries any declined calls. `busy`: the core stores a held message and
answers `held`. Any other refusal: the text comes back with the sentence.
`interrupt` is the same with `--interrupt`. `hold` writes or appends to the
held file without running niwa.

**Delivery loop.** Every second, for each waiting held file: if the task's
latest mark is Your turn or Not running and 5 seconds have passed since the
last attempt, or 10 seconds have passed regardless, run `Retask`. Delivered
removes the file; `busy` updates `last_attempt`; any other refusal sets
`returned` with the reason and detail. A task that drops out of the list
keeps its file.

**Connection loss.** The page's poll failing shows "Lost connection to
bunki." and every mark as Unknown; the page sends no start or message until
a poll succeeds.

## Implementation Approach

### Phase 1: The seam and the writer

`appenv` with `Resolve`, the `--data-dir` flag, `appdata` with owner-only
writes, symlink refusal and the lock file, and the guards' new exceptions:
lint path exclusion, `readonlycheck`'s niwarun argument rule, and planted
violations for each. Nothing acts yet.

Deliverables:
- `core/internal/appenv`, `core/internal/appdata`
- `.golangci.yml`, `core/tools/readonlycheck` updates and self-tests

### Phase 2: Typed niwa commands and the version probe

`niwarun` grows `Workspaces`, `Probe`, `Dispatch` and `Retask` with
per-command timeouts and `--environment -`; the fake niwa grows matching
documents and refusals; `refusal` holds the sentence table.

Deliverables:
- `core/internal/niwarun`, `core/internal/refusal`, `core/tools/fakeniwa`

### Phase 3: Marks

`marks` over the harness's per-process records, `exists` and the transcript's
last line kind, with fixtures for each status and each failure; the task
list gains `mark`.

Deliverables:
- `core/internal/marks`, `core/internal/transcript` addition,
  `schema/bunki.task-list.v1.json` additive fields

### Phase 4: Acting routes and the guard

The credential and start code, `POST /api/session`, `guard` on every
`/api/*` route, the page's code exchange, the start, message, withdraw and acknowledge
routes, `GET /api/workspaces` and `GET /api/run-as` (with `skills`).

Deliverables:
- `core/internal/guard`, `core/internal/skills`, `core/internal/api`

### Phase 5: Held messages

`held` store and delivery loop, restart recovery, returned messages.

Deliverables:
- `core/internal/held`, wiring in `core/cmd/bunki-core`

### Phase 6: The page

New-task box, message box with the send choice, held-message strip with
withdraw, marks with text labels, declined-calls notice, refusal and
connection sentences, credential in the fetch wrapper.

Deliverables:
- `ui/src` components and tests

### Phase 7: Guards end to end

The sentinel's scripted start, send, hold, withdraw and delivery; the
strace test's allowed command shapes; the timed promptness test with 20
tasks; CI on Linux and macOS.

Deliverables:
- `core/tools/sentinel`, `core/cmd/bunki-core/e2e_test.go`, CI workflow

## Security Considerations

This is the first bunki feature that can change anything: it starts agent
tasks as the person, sends messages into their sessions (and so declines any
pending permission request or question), and writes files. Four areas apply.

**Who can act.** Anything listening on 127.0.0.1 is reachable by every local
user and by any web page the person's browser opens. The guard of Decision 4
answers this: a per-start credential, reached through a single-use start
code in the printed link's fragment, kept in `localStorage` scoped to
bunki's exact origin and port, and sent as the non-safelisted
`X-Bunki-Credential` header, compared in constant time. Acting routes also
need an exact Origin, and `Sec-Fetch-Site` must be `same-origin` when sent,
which shuts out a page on a sibling loopback port. Host stays checked on
every request. The tests for this include a request from another loopback
port with `Sec-Fetch-Site: same-site`, a forged-header curl request, an
earlier start's credential and a spent code, because a curl-only test would
pass a guard that leaks.

Residual risk: a local user who reads the start code before the page uses
it (on Linux, from a browser that a click on the printed link cold-started,
whose arguments every user can read) can redeem it and act as the person
until bunki restarts. The person's page then fails visibly with "someone
else may have used the link", and a restart rotates both values. Any process
running as the person can always act; that's outside what a loopback guard
can stop. Whatever later starts bunki from a launcher must hand the code to
the page without putting it in process arguments or a log other users can
read.

**What bunki may write and run.** Only `appdata` writes, only under the data
directory it opened, refusing symlinks, with directories 0700 and files
0600; a lock file stops a second core from sharing the directory. niwa runs
only through typed functions with fixed argument shapes and `--` before any
free text, so prompt text can't become a flag. The build keeps enforcing
this (lint, the dependency-graph check, the sentinel, the strace test), each
guard with a planted violation that must fail.

**Inputs bunki parses.** niwa's documents, the harness's per-process status
records, transcripts, the installed-plugins record, held files and request
bodies are all size- and count-capped and parsed with the standard decoder.
A task id or skill name is checked as a plain token before it names a file
or appears in an argument. niwa's `detail` and all message text are rendered
as text, never markup. A bad read yields Unknown or Plain only, never a
guess. bunki downloads and runs nothing it fetched.

**Data exposure.** Conversations and held messages are personal. The read
API used to serve conversations to any local user who could reach the port;
it now needs the credential, and held files are owner-only on disk. The
fragment keeps the code out of servers, proxies and Referers. bunki logs no
credential, code or message text, and never reads the harness's job state
files, which carry a credential. The tool search path comes from the one seam
and gives tasks the same trust a terminal-started dispatch already has; a
writable directory early on that path is a risk the person's own terminal
shares.

## Consequences

### Positive

- The page can start tasks and talk to them using only niwa v0.49.0's
  released commands, with every answer read by schema and reason word.
- Marks agree with what delivery does, because both come from the status
  the harness keeps for each live process.
- A held message survives bunki closing and is delivered late rather than
  lost.
- The read-only guarantee keeps its shape and its enforcement: each new
  write or program start is a named exception with a self-test.
- Where files go and how tools are found can change to the desktop package
  design's answer by editing one function.

### Negative

- Marks depend on harness files that aren't a documented contract; a change
  in their shape turns marks Unknown until bunki is updated.
- A record left by a crashed harness process can keep a task Working until
  the harness cleans it up.
- The run-as list is a best guess at what a new instance will load when
  shirabe is installed per project.
- Until the desktop package design lands, bunki needs `--data-dir` to start
  and uses the inherited PATH, so a launcher-started bunki isn't yet usable.
- Every data request, reads included, needs the credential from the
  printed link. This supersedes the read-only page's criterion that a data
  request with no Origin gets 200, and its test that pins the printed line.
  A tab opened on the bare address shows nothing until the person opens the
  printed link, and losing the race for the start code means restarting
  bunki.
- A launcher-started bunki has no terminal to print the link to; the desktop
  package design has to hand the code to the page without putting it in
  process arguments or a log other users can read.
- Dispatch can take up to 10 minutes, during which the new-task box stays
  locked.

### Mitigations

- Every mark read fails toward Unknown, and sending never trusts the mark,
  so a stale or wrong mark can't lose or misdeliver a message.
- The `marks` and `skills` packages are each one seam, so a niwa that reports
  turn state or a shirabe command that lists skills replaces one package.
- The desktop package design is being written alongside this one; the seam
  is shaped to its expected answer (a directory and a list of search
  directories).
- The page says how to get a credential when it lacks one; a restart costs
  little, since tasks are niwa sessions and held messages are on disk. The
  start box shows "Starting…" while a dispatch runs.
