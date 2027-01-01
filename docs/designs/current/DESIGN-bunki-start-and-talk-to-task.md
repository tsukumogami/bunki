---
schema: design/v1
status: Current
problem: |
  bunki-core is built and checked to be read-only, and nothing it reads tells
  it whether a session is mid-turn. To let a person start tasks and talk to
  them from the page, the core has to run state-changing niwa commands, keep
  messages waiting for a turn's end in files of its own, tell working
  sessions from ones whose turn ended, accept requests only from the
  person's own page, and find niwa and the person's tools when a desktop
  launcher starts it, all on niwa v0.49.0's released contract.
decision: |
  The core runs niwa dispatch and retask through typed functions with fixed
  argument shapes, and writes only through one package confined to its data
  directory, with every existing build guard kept and narrowed to these
  named exceptions. Marks come from the harness's per-process status,
  cross-checked with niwa's exists field and the transcript's turn-end line,
  and fail toward Unknown. A message held for a turn's end is one owner-only
  file per task that a loop in the core delivers through retask, across
  restarts, handing the text back whenever delivery is uncertain. Every data
  request needs a per-start credential the page gets by exchanging a
  single-use code from the printed link's fragment. The data directory and
  tool search path come from one seam that follows the unsigned desktop
  package design.
rationale: |
  niwa v0.49.0 reports no turn state and doesn't queue, so bunki has to read
  the same status retask consults and hold messages itself; files survive
  restarts where memory and browser storage don't. Keeping the guards and
  adding named exits is cheaper and safer than replacing them. Port-scoped
  browser storage is the only credential carrier no other origin or local
  user can read, and a single-use code makes a leaked link worthless once
  used. Deferring file location and tool finding to the desktop package
  design behind one seam avoids two answers to the same question.
upstream: docs/prds/PRD-bunki-start-and-talk-to-task.md
decision_provenance: inline-resolved
---

# DESIGN: bunki start and talk to a task

## Status

Current

Since this design, the list of programs bunki-core runs grew by one, koto, in one
shape only: `koto session list --execution-dir <folder>`, run from a session's
instance folder to read the step its running workflow is at, and started only
by `core/internal/kotorun`. That added nothing else to what it
runs. The workflow step line design has the reasons.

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
`turn_duration`, which never appeared mid-turn, but is absent
after interrupts, stops and crashes, and a session waiting on a permission
prompt looks like a running tool call in the record. The harness's own
per-process status (`busy`, `idle`, `waiting`, `shell`) is what `niwa retask`
consults to refuse busy sessions.

**Holding a message.** "Send when the turn ends" has no niwa support, so
bunki holds the message, survives its own restart with it, retries no more
than every 5 seconds and at least every 10 per task, treats `busy` and
`concurrency` as "not yet", and on any other refusal hands the text back to
the person. This is the first time bunki writes files: the PRD requires one
owner-only per-user directory and nothing written anywhere else. Where that
directory sits is settled by the unsigned desktop package feature's design,
not here.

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

- no live record: Not running when niwa answered for the session (whether
  or not `exists` is true, since a listed session with no live process
  isn't running); Unknown when niwa's answer for it couldn't be read;
- `busy` or `shell`: Working;
- `waiting` (a permission request or a question): Working in this feature,
  never Your turn; the later permission card gives it a mark of its own;
- `idle`: Your turn when the transcript's last turn-bearing line is a
  `turn_duration` line, or when `marks` has seen the same process `idle`
  for at least 3 seconds (an interrupt or stop never writes
  `turn_duration`, and how soon the line follows the status in other turns
  isn't established); otherwise Working, which covers the moment between the harness
  flipping its status and the transcript catching up;
- an unreadable record, an unknown status, or two live records for one
  session: Unknown.

This agrees with what delivery will do, since it's the same status retask
checks, and it tells a permission wait and background work apart from a
finished turn, which the transcript alone can't. The transcript check reuses
the conversation reader bunki already has and keeps only the line's subtype,
never its content. `marks` keeps one small in-memory table (for each `idle`
process, the time it counts from and the latest time its record said the
status changed; a later one moves the count on), shared by the task list and the
delivery loop, so a mark is computed the same way whether or not a page is
polling.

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

- One core process per data directory. An advisory lock (`flock`) on a
  `lock` file in the data directory refuses a second core; the operating
  system releases it when a core dies, so a crash leaves no stale lock.

#### Chosen: one file per task, delivered by a loop in the core

Each held message is one JSON file under `<data dir>/held/`, named by the
task's id (already validated as a plain token), owner-only, written
atomically (temporary file, fsync, rename). Every read-modify-write of a
task's file, by a route or by the loop, takes that task's mutex in the
`held` store for the file write only, never across a niwa call. Text
added while an attempt is in flight goes into the file's `pending` field;
when the attempt ends, `pending` becomes the held text (after a delivery)
or is appended to it after a blank line (after any other answer), so an
append is never lost to a delivery. A delivery loop in the
core ticks every second. For each held task it computes the mark through
`marks` and tries `niwa retask --json` when the mark is Your turn or Not
running and at least 5 seconds have passed since its last attempt, and
otherwise once 10 seconds have passed. Before each attempt it writes the
file's state as `sending`. A `busy` refusal sets it back to `waiting`, and so
does a `concurrency` one, until niwa has gone on refusing for too long: as
`busy` once the turn reads as ended (`held.BusyTurnEnded`), or with
`concurrency` (`held.LockedLimit`). Either time starts again after a spell
without attempts longer than `held.RefusalGap`. A delivered answer sets it to
`delivered` with niwa's declined calls, so the page shows the delivery and
any declined permission request or question even if it was closed at the
time; the page clears that notice once it has shown it. Any other refusal
sets `returned` with the reason word and detail. An answer bunki can't read,
or a timeout, sets `returned` with reason `unreadable` rather than trying
again, because niwa may have delivered it. At start the loop reads the
directory: a file left in `sending` (a crash mid-attempt) becomes `returned`
with reason `unreadable` for the same reason; files it can't read are
reported once and left untouched. A message held when the app closed is
delivered late rather than lost, and no message is sent twice by bunki on
its own.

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
both in memory only: a 32-byte credential and a 32-byte single-use start
code. It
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

The port is fixed and the desktop app keeps its window's `localStorage`
across launches, so a new start often finds a credential an earlier
bunki-core start left behind while its address carries a fresh code. A code
in the address always wins: the page exchanges it and replaces the stored
credential, never trying the stale one first. When that exchange answers
`link-used` (the same spent address loaded again) and the stored credential
is accepted, the page uses it quietly; it shows `link-used` only when no
stored credential works. The start code travels only in the printed
address's fragment, and the desktop window loads exactly that address.
It sends the credential as an `X-Bunki-Credential` header from the one fetch
wrapper in `ui/src/api.ts`. The header isn't CORS-safelisted, so a
cross-origin caller would need a preflight, which bunki never answers. The
core compares both the code and the credential with
`crypto/subtle.ConstantTimeCompare`. The exchange route reads at most 1 KiB
of body.

The guard becomes:

- every request: Host must equal the printed address, as today;
- every `/api/*` request except the exchange, reads included: the
  credential header must match;
- every `/api/*` request, the exchange included: a foreign Origin (including `null`) is refused, and `Sec-Fetch-Site`, when
  sent, must be `same-origin` (a sibling loopback port sends `same-site`,
  which today's check lets through);
- acting routes and the exchange: POST (or DELETE) only, and Origin must be
  present and exactly `http://127.0.0.1:<port>`;
- `GET /` and `/assets/*` stay open; they hold no data, and the page must load
  before it can read the fragment;
- every answer carries `Content-Security-Policy: default-src 'self';
  frame-ancestors 'none'`, `X-Content-Type-Options: nosniff` and
  `Referrer-Policy: no-referrer`, so an injected script has nowhere to send
  the credential and no other page can frame the send controls.

A missing or refused credential gets 403 with reason `credential-refused`;
the page shows "Open the link bunki printed when it started." It leaves the
refused value in storage, where it opens nothing, since removing it could remove
the one another window is just storing. It doesn't try it again until it is
reloaded; a reloaded page tries what's stored and is refused once more. The next
link's credential replaces it. That covers a tab opened on the bare address and
one left from an earlier start, since both values change every start. If the exchange
answers `link-used` while the page holds no working credential, the page
says someone else may have used the link and that restarting bunki issues a
new one. It then waits for the credential another window of the browser stores,
as a page opened without a code does.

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
`--skill shirabe:<name>` for niwa's telemetry. Every dispatch, plain or
skill, passes `--keep-alive=false` so niwa puts nothing of its own before
the person's text. Any failure (no record, no shirabe entry, an unreadable
directory) yields Plain only.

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

Both questions follow the desktop package design (tsukumogami/bunki#12, its
section "Shared Decisions: App Files and Finding the Toolkit"). There, the
desktop app fixes its name to `bunki`, keeps every file under its per-user
app-data folder (`~/Library/Application Support/bunki` on macOS,
`$XDG_CONFIG_HOME/bunki` or `~/.config/bunki` on Ubuntu), and finds the
toolkit on every start: it reads the login shell's environment once, then
puts `~/.tsuku/bin`, `~/.tsuku/tools/current`, `~/.local/bin`,
`~/.claude/local`, the platform's Homebrew and `/usr/local/bin` directories
and the system default PATH after the shell's PATH, and starts bunki-core
with that environment. The minimum versions are the ones that design lists:
niwa 0.49.0, koto 0.48.0, shirabe 0.66.0 and Claude Code 2.1.183.

This feature's code reads both answers through one seam: an `appenv`
package whose single `Resolve(opts) (Env, error)` returns the data directory
and the tool search path. It runs once at start, and its result is handed to
everything that writes files or runs niwa; nothing else computes a path.
`Resolve` takes the directory from the required `--data-dir` flag, which the
desktop app fills with a subfolder of its app-data folder, and the search
path from the PATH bunki-core inherited, which the desktop app has already
built. So bunki-core runs the same way from a terminal and from the app, and
it writes nowhere it wasn't told to. The desktop app and bunki-core each
decide nothing of this on their own: the app computes it in one place
(`findToolkit()`), and the core reads it in one place (`Resolve`).

bunki-core keeps listening on `127.0.0.1:7471` by default, the fixed port
the desktop package design relies on. The per-start credential below is the
secret that design says every state-changing route on that fixed port needs;
it defines none of its own. Whatever its source, `Resolve` drops empty and relative
entries from the search path, so nothing resolves against bunki's working
directory, and entries that aren't directories when it runs (symlinks
followed), since niwa refuses a search path holding any. niwa is looked up on the search path, and dispatch passes
the path to the task through `--environment -` (`{"path": [...]}`), which
niwa keeps first on the task's PATH across resume and retask.

niwa's version is checked once per start by running
`niwa sessions --json bunki-version-probe` from the filesystem root. A
`niwa.refusal/v1` document whose reason isn't `usage` means v0.49.0 or later;
v0.48.2 answers `usage` because its `sessions` takes no arguments.

That probe is replaced (tsukumogami/bunki#370): bunki now needs niwa v0.71.0,
which no refusal tells from the versions before it, so `Probe` runs
`niwa --version` from the filesystem root and compares the number, and a
removal takes a new reading first. `docs/notes/core-sessions.md` has the
current rule.

#### Alternatives Considered

- **Deciding the platform data directory or a login-shell lookup here.**
  Rejected: owned by the desktop package feature's design.
- **Computing paths at each use site.** Rejected: adopting that design's
  answer would become a change across packages.
- **Parsing `niwa version`.** Rejected: that's matching on wording. Taken
  since, for the reason above; only the number is read.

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

**Amended 2026-12-24 by DESIGN-bunki-window-store.** Until that design's steps
land, the page works as described here. Once they land, the bounds are 2
seconds for a stop and a reply and 1 second for a sent message, which a
5-second poll can't meet and a faster one would meet only by starting more niwa
and koto runs. So bunki-core notices changes itself and tells the page on one
long-lived answer. It costs what was feared here, a connection to guard, once:
the credential and origin rules are the ones every request follows, all windows
share one connection, and it ends with the server.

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
design (Decision 6), takes a lock on the data directory, checks niwa's
version with a contract probe, and makes a fresh credential and single-use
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
retry. bunki never sends a held message twice on its own: when it can't tell
whether niwa delivered one (an unreadable answer, a timeout, a crash
mid-attempt, or a refusal saying the wake started a copy of the session), it
hands the text back to the person instead of retrying.

Two things change for the earlier read-only page. Every `/api/*` request,
reads included, now needs the credential, which supersedes the read-only
page's acceptance criterion that a data request with no Origin gets 200; and
the printed address now carries the start code in its fragment, so the
line warning that any local user can read the page goes away.

## Solution Architecture

### Overview

bunki-core stays one Go process serving the embedded page on 127.0.0.1. At
start it resolves its environment once (data directory and tool search
path) through the `appenv` seam, opens the data directory and takes its
lock, checks niwa's version, makes a fresh credential and single-use start
code, and starts a delivery loop for held messages. Reads work as today,
now behind the credential, with two more read routes (workspaces and the
run-as list) and additive fields on each task (mark, held message, whether
it can take messages). Acting goes through four routes that start a task,
send or hold a message, and withdraw or take back a held one, plus the
route that exchanges the start code. Each acting route checks the
credential and the request's origin, then calls one typed `niwarun` function
or the `held` store; everything bunki writes goes through `appdata`.

### Components

```
core/cmd/bunki-core        flags, start sequence, wiring
core/internal/appenv       Resolve(): data dir + tool search path   (the seam)
core/internal/appdata      the only writer; owner-only files under the data dir
core/internal/niwarun      typed niwa commands: Sessions, Workspaces,
                           Probe, Dispatch, Retask; per-command timeouts
core/internal/marks        harness per-process status + exists + turn end
                           -> mark; in-memory "idle since" table
core/internal/held         held-message store (on appdata), per-task mutex,
                           delivery loop
core/internal/skills       installed-plugins record -> run-as list
core/internal/guard        credential, start code, origin checks and
                           response headers for every /api/* route
core/internal/refusal      reason word -> sentence table, with the fallback
core/internal/api          routes; uses the packages above
core/internal/tasks, transcript, fsread   as today (transcript gains the
                           last-turn-line kind used by marks)
ui/src                     new-task box, message box, held-message strip,
                           marks, code exchange and credential in the fetch
                           wrapper
```

`appenv` and `appdata` sit under everything that touches the disk; `api`
never builds a path or a niwa argument list itself.

### Key Interfaces

**The seam.**

```go
package appenv
type Env struct {
    DataDir    string   // owner-only directory for bunki's files
    SearchPath []string // absolute directories searched for niwa; passed to tasks
}
func Resolve(opts Options) (Env, error)
```

Until the desktop package design lands, `Options` carries `--data-dir`
(required) and the inherited PATH; adopting that design changes only
`Resolve`.

**The writer.** `appdata.Open(dir)` creates the directory 0700 if it's
missing; if it exists, it must be a real directory (not a symlink) owned by
the current user with mode 0700, or bunki stops with a message naming the
path. It then opens it as an `os.Root`, so every later file operation is
relative to that handle and can't follow a symlink out, and takes an
advisory `flock` on `lock`; a second core fails to take it and exits. Files
are created 0600. `Write`, `Read`, `Remove` and `List` accept only names
made of `[a-z0-9_-]` (lowercase, so no two names collide on a
case-insensitive disk).

**niwa commands.** Each function builds a fixed argument list, runs niwa
from the search path with a minimal environment (PATH from the search path,
HOME, LANG, `XDG_*`, `LC_*`, and `CLAUDE_CONFIG_DIR` when set, so tasks use
the person's harness home), and parses by `schema` and reason word only:

| Function | Command | cwd | Timeout |
|---|---|---|---|
| `Sessions` | `niwa sessions --json` | as today | 10 s |
| `Workspaces` | `niwa workspace list --json` | as today | 10 s |
| `Probe` | `niwa --version` (at first `niwa sessions --json bunki-version-probe`) | `/` | 10 s |
| `Dispatch` | `niwa dispatch --detach --json --interactive --keep-alive=false --environment - [--name n] [--skill s] -- <prompt>` | the chosen workspace folder | 10 min |
| `Retask` | `niwa retask --json [--interrupt] -- <target> <prompt>` | the task's workspace root | 2 min |

`Dispatch` writes `{"path": SearchPath}` to niwa's standard input for
`--environment -`. Only one `Dispatch` runs at a time; a second start while
one is running is refused with "bunki is already starting a task." Timeouts,
a missing document and an unreadable document all return one "couldn't read
niwa's answer" result, which the page shows as the PRD's sentence and which
bunki never retries on its own.

**Routes.** Every `/api/*` route passes the origin checks of Decision 4 and,
except the exchange, needs the `X-Bunki-Credential` header; routes that
change something also need an exact Origin. `GET /` and `/assets/*` stay
open.

| Route | Purpose |
|---|---|
| `POST /api/session` | spends the single-use start code and answers the credential; `link-used` once spent |
| `GET /api/tasks` | as today, plus per task `mark` (`working`, `your_turn`, `not_running`, `unknown`), `held` (state `waiting`, `sending`, `delivered` with declined calls, or `returned` with reason and detail, and `may_have_arrived` when the message may have arrived; absent when none), `can_message` (false after unknown-target, job-entry-gone, instance-gone or transcript-gone) |
| `GET /api/tasks/{id}/conversation` | as today; sent messages appear as prompts from the record |
| `GET /api/workspaces` | rows in state `ok`, deduplicated by folder; or the "no workspace yet" state |
| `GET /api/run-as` | `Plain request`, then `shirabe:<name>` alphabetically |
| `POST /api/tasks` | `{workspace, run_as, text}`: one dispatch; answers the new task's id or a refusal |
| `POST /api/tasks/{id}/messages` | `{text, mode: now \| interrupt \| hold}`: `now` sends and turns a `busy` answer into a held message; `interrupt` sends with `--interrupt`; `hold` stores or appends |
| `DELETE /api/tasks/{id}/held` | withdraws a waiting message or takes back a returned one, answering its text; clears a `delivered` notice once the page has shown it |

Each acting answer is a small JSON document: `{"result": "started" |
"delivered" | "held" | "refused" | "unreadable", "reason", "detail",
"declined": [...]}`. `declined` carries niwa's declined calls, with "an
unnamed tool" where niwa gives no name. A refusal that leaves it open whether
the message arrived also has `"may_have_arrived": true`, and the sessions are
then listed again, as after a delivery.

**Refusal sentences.** `refusal` maps each dispatch and retask reason word
in niwa v0.49.0 (dispatch: not-in-workspace, disk-floor,
environment-unusable, session-unknown, failed, usage, detach-required;
retask: busy, held-for-person, unknown-target, invalid-record,
job-entry-gone, instance-gone, transcript-gone, options-drift,
policy-tightened, concurrency, environment-unusable, build-forks,
copy-left, copy-started, not-in-workspace, usage, failed), retask's
copy-kept, which came with niwa v0.71.0, wake-unconfirmed, woke-with-drift,
stop-failed, settle-timeout and stray-session as niwa v0.73.0 gives them, and
session-unplaced, which comes with tsukumogami/niwa#2253, to
one sentence, and any other word to
"niwa refused this request (reason: `<word>`)." niwa's `detail` is shown
under the sentence as plain text, except for copy-left, copy-started and
copy-kept: niwa may have delivered the message, and its detail tells a person
to remove, stop or wake a session that can be the one the message went to.
After wake-unconfirmed, woke-with-drift and session-unplaced the message may
have arrived too, and the detail stays. After stop-failed, settle-timeout and
stray-session it wasn't sent.

**Held file.** `<data dir>/held/<task id>.json`:

```json
{"v":1,"session_id":"<id>","target":"<niwa target>","workspace":"<root>",
 "text":"...","pending":"","state":"waiting|sending|delivered|returned",
 "reason":"","detail":"","declined":[],
 "created":"<RFC 3339>","last_attempt":"<RFC 3339>"}
```

On load, `target` and `session_id` must be plain tokens and `workspace` must
be the root of a workspace niwa currently lists; a file that fails either is
reported as unreadable and left as it is. The data directory holds `lock`
and `held/` and nothing else in this feature.

### Data Flow

**Start.** `appenv.Resolve` gives the data directory and search path;
`appdata.Open` checks or creates the directory and takes the lock;
`niwarun.Probe` decides between "bunki can't find niwa", "bunki needs niwa
v0.49.0 or later" and ready; the credential and start code are made; `held`
reads `held/`, turns any file left in `sending` into `returned` with reason
`unreadable`, and reports unreadable files once, leaving them untouched;
the address `http://127.0.0.1:<port>/#<code>` is printed. The page strips
the fragment, exchanges the code once, and keeps the credential in
`localStorage`.

**Listing.** On each `GET /api/tasks`, `Sessions` lists tasks as today;
`marks` reads `<harness home>/sessions/*.json` once per request (bounded
count and size), matches records to sessions, and combines status, niwa's
`exists`, the transcript's last turn-bearing line and its idle-since table
into a mark; `held` adds each task's held state. Any failed read yields
Unknown for that task only.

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

**Delivery loop.** Every second, for each held file in `waiting`, the loop
computes the task's mark through `marks` (whether or not a page is open). If
the mark is Your turn or Not running and 5 seconds have passed since the
last attempt, or 10 seconds have passed regardless, it writes `sending` and
runs `Retask`. Delivered sets `delivered` with the declined calls; `busy` and
`concurrency` set `waiting`, up to the limits in Decision 2; any other refusal,
an unreadable answer or a timeout sets `returned`. Text the person added
meanwhile moves from `pending` as described in Decision 2. A task that drops
out of the list keeps its file.

**Stopping.** A start's `Dispatch` and a send's `Retask` run apart from the
request that asked for them, so a page that goes away doesn't cut one short,
and while the core is up each keeps its own time limit. They don't outlive
the core, though. When it's told to stop, it refuses new ones, gives those
running 2 seconds to finish, then cancels the rest, which kills each one's
niwa process group, and its whole shutdown ends within 3 seconds, under the
desktop app's 3.5-second wait. A dispatch cut off this way answers unreadable,
as one at its time limit does. A send cut off this way can't tell whether niwa
got the message, so its text becomes a `returned` held message with reason
`unreadable`, shown after the next start and never sent again by bunki on its
own; a send asked for once the core is stopping is held instead, joined to
such a message rather than replacing it.

**Connection loss.** The page's poll failing shows "Lost connection to
bunki." and every mark as Unknown; the page sends no start or message until
a poll succeeds.

## Implementation Approach

Each phase builds only on the ones before it, so every phase can merge with
its tests passing and the guards green.

### Phase 1: The seam and the writer

`appenv` with `Resolve`, the `--data-dir` flag, and `appdata` with its
ownership and mode check, `os.Root` handle, name rule and `flock`. Lint gains
the path exclusion for `appdata`'s writes, with a planted violation outside
it. Nothing acts yet.

Deliverables:
- `core/internal/appenv`, `core/internal/appdata`
- `.golangci.yml` update and its self-test

### Phase 2: Typed niwa commands and the version probe

`niwarun` grows `Workspaces`, `Probe`, `Dispatch` and `Retask` with
per-command timeouts, `--environment -` and the single dispatch at a time.
`readonlycheck` gains the rule that `niwarun` builds its arguments from
constants and validated values, now that the functions exist; the strace
test's allowed command shapes grow to match. The fake niwa grows matching
documents and refusals, and `refusal` holds the sentence table.

Deliverables:
- `core/internal/niwarun`, `core/internal/refusal`, `core/tools/fakeniwa`
- `core/tools/readonlycheck` rule and self-test, strace allow-list

### Phase 3: Marks

`marks` over the harness's per-process records, `exists`, the transcript's
last line kind and the idle-since table, with fixtures for each status and
each failure; the task list gains `mark`.

Deliverables:
- `core/internal/marks`, `core/internal/transcript` addition,
  `schema/bunki.task-list.v1.json` additive fields

### Phase 4: Held messages

The `held` store with its per-task mutex, `pending` handling and load
checks, and the delivery loop using `marks` and `Retask`, including restart
recovery from `sending`. It needs Phases 1 to 3 and nothing after.

Deliverables:
- `core/internal/held`, wiring in `core/cmd/bunki-core`

### Phase 5: The guard and the routes

The credential and start code, `POST /api/session`, `guard` on every
`/api/*` route with the response headers, `GET /api/workspaces`, `GET
/api/run-as` (with `skills`), and the start, message and held routes on top
of `niwarun` and `held`. The read-only page's test that pins the printed
line and its "no Origin gets 200" test change with it.

Deliverables:
- `core/internal/guard`, `core/internal/skills`, `core/internal/api`

### Phase 6: The page

Code exchange and credential in the fetch wrapper, new-task box, message box
with the send choice, held-message strip with withdraw and take-back, marks
with text labels, declined-calls notice, refusal and connection sentences.

Deliverables:
- `ui/src` components and tests

### Phase 7: End to end

The sentinel's scripted start, send, hold, withdraw and delivery; the
strace test run over the same script; the timed promptness test with 20
tasks; CI on Linux and macOS.

Deliverables:
- `core/tools/sentinel`, `core/cmd/bunki-core/e2e_test.go`, CI workflow

## Security Considerations

This is the first bunki feature that can change anything: it starts agent
tasks as the person, sends messages into their sessions (and so declines any
pending permission request or question), and writes files. Five areas
apply.

**Who can act.** Anything listening on 127.0.0.1 is reachable by every local
user and by any web page the person's browser opens. The guard of Decision 4
answers this: a 32-byte per-start credential, reached through a 32-byte
single-use start code in the printed link's fragment, kept in `localStorage`
scoped to bunki's exact origin and port, and sent as the non-safelisted
`X-Bunki-Credential` header. Both values are compared in constant time.
Routes that change something also need an exact Origin, and
`Sec-Fetch-Site` must be `same-origin` when sent, which shuts out a page on a
sibling loopback port. Host stays checked on every request. Every answer
carries a Content-Security-Policy of `default-src 'self'; frame-ancestors
'none'`, `nosniff` and `no-referrer`, so an injected script has nowhere to
send the credential and no page can frame the send controls; all niwa
`detail` and message text is rendered as text, never markup. Only one
dispatch runs at a time, so even a caller holding the credential can't start
instances in parallel. The tests cover a request from another loopback port
with `Sec-Fetch-Site: same-site`, a forged-header curl request, an earlier
start's credential, a spent code, the headers on each answer, and the page's
own flow succeeding, because a curl-only test would pass a guard that leaks.

**What bunki may write and run.** Only `appdata` writes. It refuses a data
directory that is a symlink, isn't owned by the person or isn't mode 0700,
works through an `os.Root` handle so no file operation can follow a link out,
accepts only lowercase plain names, and creates files 0600; an `flock` on
`lock` stops a second core and dies with the process. niwa runs only through
typed functions with fixed argument shapes and `--` before any free text,
so prompt text can't become a flag. The search path drops empty and relative
entries, so nothing resolves against bunki's working directory, and entries
that aren't existing directories, which niwa would refuse. The build
keeps enforcing all of this (lint, the dependency-graph check, the sentinel,
the strace test), each guard with a planted violation that must fail.

**Inputs bunki parses.** niwa's documents, the harness's per-process status
records, transcripts, the installed-plugins record, held files and request
bodies are all size- and count-capped and parsed with the standard decoder.
A task id, session id or skill name is checked as a plain token before it
names a file or appears in an argument. A held file's `workspace` is used as
a working directory only when niwa currently lists it as a workspace root.
A bad read yields Unknown or Plain only, never a guess. bunki downloads and
runs nothing it fetched.

**Data exposure.** Conversations and held messages are personal. The read
API used to serve conversations to any local user who could reach the port;
it now needs the credential, and held files are owner-only on disk. The
fragment keeps the code out of servers, proxies and Referers. bunki logs no
credential, code or message text, and never reads the harness's job state
files, which carry a credential.

**Unattended delivery.** A held message can be delivered with no page open,
including after a restart, and `retask` declines any permission request or
question the session is waiting on. The PRD requires delivery to keep
trying whatever the mark, so bunki doesn't skip waiting sessions; instead
the delivered state keeps niwa's declined calls in the held file until the
page has shown them, so the person learns what was declined even if they
weren't watching. bunki never sends a held message twice on its own: an
unreadable answer, a timeout, a crash mid-attempt or a refusal saying the wake
started a copy of the session hands the text back.

### Residual risks

- **Message text in process arguments.** niwa v0.49.0 takes the prompt as an
  argument to `dispatch` and `retask`, so other users on the machine can read
  it from the process list while the command runs (up to minutes for a
  dispatch). bunki can't avoid this without a niwa change; if a later niwa
  reads the prompt from standard input, `niwarun` should use it. The
  exposure is the same as running `niwa dispatch` from the person's own
  terminal.
- **The start code race.** A local user who reads the start code before the
  page uses it (on Linux, from a browser that a click on the printed link
  cold-started, whose arguments every user can read) can redeem it and act
  as the person until bunki restarts. The person's page then fails visibly
  ("someone else may have used the link"), and a restart rotates both
  values. Whatever later starts bunki from a launcher must hand the code to
  the page without putting it in process arguments or a log other users can
  read; that's a requirement on the desktop package design, with a test.
- **Agents started by bunki.** The tasks bunki starts run as the person and
  handle untrusted content. One that can read the browser profile could take
  the credential and start or message tasks without a permission prompt. A
  harness sandbox that blocks reads of the browser profile prevents this;
  without one, it's accepted, since such an agent can already act as the
  person through niwa directly.
- **Held messages kept indefinitely.** A held message for a task that drops
  out of the list stays on disk, owner-only, until the person withdraws it;
  the PRD asks for it to be kept.

## Consequences

### Positive

- The page can start tasks and talk to them using only niwa v0.49.0's
  released commands, with every answer read by schema and reason word.
- Marks agree with what delivery does, because both come from the status
  the harness keeps for each live process.
- A held message survives bunki closing and is delivered late rather than
  lost, and bunki never sends one twice on its own.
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
  locked, and only one start runs at a time.
- When bunki can't tell whether niwa delivered a held message, it hands the
  text back rather than retrying, so the person sometimes has to check the
  conversation and send again.
- Message text is visible in the process list while niwa runs, as it is for
  a dispatch from the person's terminal.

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
- A handed-back message comes with the PRD's "check the task list before
  trying again" sentence, and the conversation shows whether it arrived.
