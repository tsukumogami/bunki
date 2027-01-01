---
schema: design/v1
status: Current
problem: |
  bunki has no code, and its first slice needs a local core process that finds a
  developer's niwa-dispatched tasks and turns each task's undocumented harness
  record into a short conversation, plus a page that shows both without ever
  writing anything. The core chosen here is the one later features grow: live
  updates, remote access and answering sessions all land in it, so its language
  and its seams have to fit those features, not only this read-only page.
decision: |
  The core is a Go program, bunki-core, serving an embedded React page and two
  versioned JSON documents (a task list and a conversation) on 127.0.0.1 behind a
  Host, Origin and Sec-Fetch-Site guard, polled by the page every 5 seconds. The
  task reader runs `niwa sessions --json` on each request and falls back to a
  separate, deletable package that reads niwa's session record files from named
  roots; both feed one pure shaping function. The conversation reader opens only
  the selected task's harness record, classifies lines with a whitelist and
  assembles prompts, tool bursts, messages and closing messages with a small
  state machine.
  "Writes no files, runs only niwa" is enforced by lint bans, an AST test, a
  dependency allowlist and a sentinel-home run, each shown failing on purpose.
rationale: |
  Go's standard library covers what the core grows into (event streams, held hook
  requests, TLS with per-connection checks, supervising niwa) with one
  cancellation model and a release pipeline copied from niwa. Rust's distinct
  advantage, linking koto's reader, gives this page nothing because that crate
  reads koto's store, and later koto state arrives as a printed document any
  language reads; Node would ship a large runtime per release and guard read-only
  only at run time. Classifying niwa's output instead of its version, re-reading
  records statelessly, and keeping both readers behind one interface each keep
  the fallback and the record parser easy to delete or replace later.
upstream: docs/prds/PRD-bunki-read-only-page.md
decision_provenance: inline-resolved
---

# DESIGN: bunki read-only page

## Status

Current

Since this design, the list of programs bunki-core runs grew by one, koto, in one
shape only: `koto session list --execution-dir <folder>`, run from a session's
instance folder to read the step its running workflow is at, and started only
by `core/internal/kotorun`. That added nothing else to what it
runs. The workflow step line design has the reasons.

## Context and Problem Statement

bunki is an empty repository: a license, a README and a placeholder CI job. This
design builds its first code. Two pieces are already settled and aren't reopened
here: a separate local core process that owns every call to other tools and every
file it reads, and a React and TypeScript interface that holds view state only and
talks to the core over a loopback HTTP API. The desktop shell comes later; for now
the core serves the interface to an ordinary browser.

The technical problem has three parts.

**Finding the tasks.** niwa already knows every session it dispatched. Its
machine-readable listing, `niwa sessions --json`, prints a `niwa.session.list/v1`
document with one row per session: a session object (dispatch id, session id,
short id, session name, instance name, instance path, workspace root, agent), plus
whether the agent is alive, whether the instance still exists and when the session
was created. The listing covers every workspace in niwa's registry, has no option
to limit itself to one, and orders rows by workspace root and session id rather
than by time. A workspace whose records can't be read comes back with state
`sessions-unreadable` and a warning, while the command still exits 0; a real
refusal prints a `niwa.refusal/v1` document and exits 1. The command is merged in
niwa's source but not yet in a release; niwa v0.45.0 and earlier don't have it. So
the core needs a fallback that reads niwa's session record files,
`<workspace root>/.niwa/sessions/<session id>.json`, directly, and the fallback
has to be easy to delete once the first niwa release that ships the listing,
expected to be v0.46.0, is the oldest niwa bunki supports. Those files are niwa's private format, which is the other
reason to keep the fallback small and contained.

The page has to list one entry per task, where a task is identified by its
dispatch id (or its session id when niwa recorded none), so a session resumed
under a new id stays the same task. Entries are named by session name, then
instance name, then the first 8 characters of the session id, and ordered newest
first by creation time, ties by session id, untimed last. An empty listing says
"No tasks yet."; a failed one says what failed instead of showing nothing; one
unreadable workspace doesn't hide the others.

**Reading a conversation.** A task's conversation lives in the Claude Code
transcript at `~/.claude/projects/<instance path with every non-alphanumeric
character replaced by "-">/<session id>.jsonl`. That rule is one-way and lossy (two
paths can map to one directory name), so the core checks the session id inside the
file before trusting it. The file is JSON lines of many line types,
almost all bookkeeping. What matters:

- Only `user` and `assistant` lines carry the conversation.
- Each assistant line holds exactly one block (text, thinking or tool use), so one
  model message is spread over several lines that share a message id.
- A user line with string content is a person's prompt only when the harness marks
  it as typed or queued by a person (`origin.kind` is `human`). Task notifications,
  messages from other sessions, injected reminders, slash command wrappers and
  their output, and compaction summaries are recorded the same way and must not
  start a turn.
- Tool results arrive as user lines and only close tool calls.
- Subagent work lives in separate files and isn't read.
- A live file can end in a half-written line.

From that the page shows: every prompt (the first marked as the request), one line
per burst of tool calls with no assistant text between them, reading
`<n> tool call(s): <tools named once, in order of first use>`, and each turn's
closing message, the last assistant text before the next prompt. Text that tool
calls or more text follow in the same turn shows too, as a message. A turn whose
last event is a tool call ends with
"No closing message yet." Prompts and closing messages carry their time, rendered
as plain text. A missing or empty record, or one for another session id, shows
"Nothing recorded yet."; a non-Claude agent shows "This agent's conversation can't
be shown yet."

**Staying read-only and private.** The core must write no files at all: nothing in
the harness's settings, plugin registry or home directory, no session hooks,
nothing in any niwa workspace or instance. It opens records for reading only,
sends no input to any session, registers no hook, runs no program other than
`niwa`, and reads nothing under the harness home except the one record for the
selected task. It listens on loopback only and answers 403 to requests whose Host
header isn't the address it printed, or whose Origin is another site, so other web
pages in the same browser can't read conversations.

**What it grows into.** The same core will later stream changes to the page
instead of being polled, serve the page to another machine and decide how a remote
page may connect, and run a hook endpoint that holds a session's permission
requests and questions, answers them and resumes the session. Those features are
out of scope here, but the core's language and module seams are chosen for them
now, because rewriting the core later costs more than choosing well once.

## Decision Drivers

From the requirements:

- **Read-only by construction.** No file writes anywhere and only `niwa` as a child
  process. A guarantee that the build enforces beats one that review enforces.
- **Replaceable readers.** The niwa listing reader (with its fallback) and the
  transcript reader each sit behind one module with one interface, so the fallback
  can be deleted and the transcript reader replaced by a hook-fed event log without
  touching the page or the JSON it receives.
- **Declared page data.** The task list and the conversation are JSON documents
  with schemas committed to the repository; a later event stream carries the same
  shapes.
- **Refresh.** The page polls every 5 seconds and offers a refresh control; the
  core re-reads its sources on every request and keeps no cache that could go
  stale.
- **Responsiveness.** On the CI runner, a task list over 100 session records
  answers in under 1 second and a 20 MB transcript in under 2 seconds (median of
  5).
- **Hosted CI is the build of record.** Everything builds and tests on GitHub
  Actions, and the existing `skeleton` job name stays.

For the core this page grows into:

- **Live updates.** Long-lived server-sent event or websocket streams fed by file
  watching and, later, the hook endpoint.
- **Remote access.** Serving over TLS to another machine with an access check on
  every connection.
- **Answering sessions.** A hook endpoint that holds a request open while a person
  decides, then answers it and resumes the session, which means many concurrent
  long-held connections and careful process handling.
- **Shipping beside Electron.** One self-contained binary per platform that the
  desktop shell can sign, bundle and start, with no runtime to install.
- **Reuse within the project's own tools.** Code the core can link from tools
  bunki works alongside counts for more than code it has to call as a CLI.

## Considered Options

### Decision 1: The core's language

Delegated to /decision.

The core chosen now is the one later features grow: an event stream fed by file
watching, the page served over TLS to another machine with a check on every
connection, and a hook endpoint that holds a session's permission requests and
questions open, answers them and resumes the session. It has to write no files,
run no program but `niwa`, and ship as one self-contained binary per platform the
desktop shell can sign, bundle and start. Rust, Go and TypeScript on Node are all
live; the interface is React and TypeScript in every case.

The case for Rust rested on reuse. koto ships `koto-session-reader`, a Rust crate
that's read-only by construction: `#![forbid(unsafe_code)]`, a `clippy.toml` that
bans every write, create, remove, spawn and socket call, one module allowed to
open files, a dependency allowlist, and a check script that tests itself in CI.
But that crate reads koto's own session store, not harness records or niwa's
session files, so this page would link nothing from it. niwa and tsuku keep their
Go code under `internal/`, so a Go core links nothing from them either. Whatever
the language, reading niwa's listing and condensing harness records is bunki's
own code. For later koto workflow state, shirabe's dashboard design names the
bunki desktop app as a client of the JSON document `shirabe` prints, says clients
don't recompute what it holds, and rejects a library crate shared with bunki. So
the one in-process koto read planned for bunki's data happens inside shirabe, and
bunki reads printed bytes.

Key assumptions:

- bunki reaches koto workflow state through shirabe's printed document, or
  another command's printed output, not by linking koto's or shirabe's crates. If
  that changes, Rust's reuse case comes back and Rust should win.
- Starting tasks from the window, when it comes, goes through `niwa`, not
  through koto's session-creating API. If that changes, the core gains a writing
  koto link and Rust wins outright.
- Remote access means this same core serving the page to another machine, not a
  separate headless host.
- The first platforms are Linux and macOS on amd64 and arm64, matching the
  release pipelines of the tools bunki works beside.

#### Chosen: Go

The core is one Go module that builds a single `CGO_ENABLED=0` binary per
platform. `net/http` serves the loopback API behind the Host and Origin checks.
The later event stream is a flushing handler per connection
(`http.ResponseController`). Remote access uses `crypto/tls` with `ClientAuth` and
`VerifyConnection` for the per-connection check, plus server read, write and idle
timeouts. A held hook request is a handler blocked on a channel with a deadline,
cancelled through the request context when the client goes away. The task-list
read is shared by the requests in flight and runs on when the request that
started it goes away, so the others still get its result: `niwa` is bounded by
its timeout, and the session-record fallback by its file-size caps. `niwa` runs
through `exec.CommandContext` in its own process group, the shape niwa's own
session supervisor uses. `//go:embed` carries the built interface. Later file
watching uses `fsnotify`.

**Amended 2026-12-24 by DESIGN-bunki-window-store.** Until that design's steps
land, the page works as described here. Once they land, bunki-core holds no module
outside the standard library, so it doesn't use `fsnotify`. It notices changes
with a stat of the files it already reads, four times a second.

"Writes no files, runs only `niwa`" is enforced by the build, copying koto's
discipline into Go, in four layers that each fail CI on their own:

- golangci-lint's `forbidigo`, with type information, bans every write, create,
  remove, rename, link, chmod and truncate call and every environment change, plus
  `os.Open*` outside the file-reading package and `exec.Command*`,
  `os.StartProcess`, `syscall.Exec` and `syscall.ForkExec` outside the `niwa`
  runner; `depguard` bans `os/exec`, `syscall`, `unsafe`, `plugin` and
  `golang.org/x/sys` outside those two packages. It also bans outbound network
  clients everywhere (`net.Dial`, `net.Dialer`, `DialContext`, `http.Get`,
  `http.Post`, `http.Client`, `Client.Do`, `http.DefaultClient`), so the core
  can't send a session input over the network; the `niwa` runner's `os/exec`
  stays allowed by name.
- An AST test, in the style of tsuku's lint tests, requires every `os.OpenFile`
  flag to be built from read-only constants, the runner's program name to be the
  literal `"niwa"`, and no `//nolint`, `//go:linkname`, `import "C"` or assembly
  in any package the binary is built from.
- A `go list -deps` module allowlist, with a `--self-test` that plants each
  violation and expects the check to catch it, as koto's script does.
- A run of the built binary against a sentinel home directory that fails if
  anything appears in it, as niwa's tests do.

The drivers that separate the options are the later features and shipping, and Go
is the simplest fit for both. Long-held streams, held hook requests, TLS with
per-connection checks, timeouts, graceful shutdown and supervising `niwa` children
all come from Go's standard library with one cancellation model. In Rust they need
either an async stack (tokio, hyper or axum, tower, rustls), whose dependency
graph no clippy rule inspects and which koto's dependency gate bans, or a
synchronous thread-per-connection core where disconnect detection, waiting on a
child with a timeout and fan-out to many streams are hand-written. The project's
Rust precedent stops here: koto chose synchronous Rust because it has no
networking, no concurrency and no long-running tasks. Go's release pipeline already
exists in niwa and can be copied nearly as is, and Go is the language of the one
program the core runs.

#### Alternatives Considered

- **Rust**: a Cargo workspace with a strict readers crate, a single `niwa`-runner
  crate and a server crate, copying koto's clippy bans, `forbid(unsafe_code)`,
  sanctioned file module, dependency allowlist and self-testing check. Its tested
  read-only pattern, stronger enums and the project's recent moves to Rust are real
  advantages, and an earlier recommendation for bunki favored a Rust core on the
  strength of linking koto's reader. This design reverses that recommendation
  because, once the files were read, there turned out to be nothing for this core
  to link. Rejected because its distinct advantage, linking koto's reader, gives
  this page nothing, later koto reads go through a printed document any language
  reads, and the rest doesn't outweigh Go's simpler long-held-connection code,
  smaller standard-library dependency graph and cheaper release. Rust wins instead
  if the core will read koto's store or shirabe's code in process, or if bunki
  takes on creating sessions through koto.
- **TypeScript on Node**: a strict TypeScript core sharing types with the
  interface, shipped as a Node single executable now and run through Electron's
  `utilityProcess` later, guarded by ESLint bans and Node's permission model.
  Rejected because every release before the desktop shell carries a standalone
  executable of roughly 90 to 120 MB per platform with no pipeline anywhere in the
  project, the read-only guarantee is a run-time guard rather than a build check
  and can't express "only `niwa`", and Go matches its concurrency while adding
  small binaries and static checks. Its one lasting edge, one language with the
  interface, is narrowed by the committed schemas this design already requires.

### Decision 2: Getting the task list

Resolved inline.

niwa's listing is the right source, but it isn't released yet, so the core needs
a way to tell whether the installed niwa has it and a fallback for when it
doesn't. The fallback reads files niwa considers private and has to be deleted
later, so it should be as small as possible, and the two paths have to produce the
same entries for the same workspaces.

Key assumptions:

- `niwa sessions --json` finishes in well under a second for a few hundred
  sessions. It reads the same record files the fallback would.
- An older niwa prints no `niwa.session.list/v1` document when it's handed an
  unknown subcommand.

#### Chosen: Probe the listing on every request, classify by output, share the shaping

On every task-list request the core runs `niwa sessions --json` and looks at what
it printed. A document whose `schema` is `niwa.session.list/v1` is used. A
`niwa.refusal/v1` document is a failure, shown with the refusal's message. A
failure to start `niwa` at all is a failure naming the command and the operating
system's error. Anything else, which is what an older niwa produces when it
rejects an unknown subcommand, means the listing isn't available and the fallback
runs.

The fallback module reads `<root>/.niwa/sessions/*.json` for each root named with
`--workspace-root`, maps each record to the same session type the listing yields,
skips files that don't parse, and checks the names it will display against the
character set niwa itself allows, since any process of the same user can write
those files. With no roots named, it returns one problem telling the developer
the listing isn't available and to name roots with `--workspace-root`. It never
reads niwa's own configuration to find the registered workspaces.

Both paths feed one shaping function: filter to the named roots (compared after
canonicalizing paths), key each session by dispatch id or else session id, keep
the most recently created session per key, name the task by session name, then
instance name, then the first 8 characters of the session id, and sort newest
first by creation time, ties by session id ascending, untimed last. A workspace
the listing reports as `sessions-unreadable` becomes a problem naming that root
while the other workspaces' tasks still come through.

Classifying by output avoids knowing how old niwa builds reject an unknown command
and works for development builds, where a version number would mislead. Probing on
every request costs one or two short process launches per 5-second poll (the
conversation request looks the task up again) and notices a niwa upgrade without
a restart. Keeping the shaping outside both sources is what makes
"the same entries for the same roots" a property of shared code, and keeps the
fallback down to reading files and mapping fields.

#### Alternatives Considered

- **Check `niwa version` against the first release with the listing**: rejected
  because the release number isn't known yet, and the check misreads
  development builds and costs a second process launch when the listing's output
  already says which case applies.
- **Detect once at start**: rejected because a niwa upgrade during a session would
  go unnoticed and the fallback message would stay wrong until a restart.
- **Let the fallback read niwa's global configuration to find every registered
  workspace**: rejected because it reaches into a second private niwa file, and a
  configuration file at that, which the core shouldn't open.

### Decision 3: Turning a harness record into a conversation

Resolved inline.

The harness record is undocumented, grows new line types, and records many things
in the same shape as a person's prompt. The parser has to pick out exactly the
prompts, tool calls and closing text, ignore everything else, and stay correct on
a file that's being written while it reads.

Key assumptions:

- Each assistant line holds one content block, in the order the model produced
  them. Sampled records all did; a line holding several blocks would still be read
  in block order.
- The request that starts a dispatched session carries the harness's person
  marker.

#### Chosen: Stateless re-read, whitelist classifier, small turn assembler

The module derives the record's path as
`<harness home>/projects/<instance path, each non-alphanumeric character replaced
by "-">/<session id>.jsonl`, where the harness home is `$CLAUDE_CONFIG_DIR` when
that's set and `~/.claude` otherwise. It opens only that path. A missing file or
directory means "Nothing recorded yet."

A request reads a window of the record, not all of it (bunki#142). A last line
with no newline is held back as possibly half-written, and a line that isn't
valid JSON is skipped. The first conversation line's `sessionId` must equal the
requested id; if it doesn't, the record belongs to some other session that maps to
the same directory, and the page shows "Nothing recorded yet."

A window starts only at a cut, a line where the state machine below can start
without anything before it: offset 0, a person's prompt, an unknown command
line, or an assistant line whose first block that makes an item is text. The
latest window is found by reading the record backward from its end in 64 KB
chunks, counting the items each line would make, to the first cut with at least
the window's limit counted (40 by default, at most 500), and is then assembled
reading forward from that cut to the end. A window that starts past 0 also
reads forward from the record's start up to its first prompt or the window,
whichever comes first: that's the session check above, and it says whether the
window's first prompt is the request. Each window is named by byte offsets into
the record: `start`, its first line, and `end`, where its items stop. A poll
(`from=<start>`) assembles from that cut to the end, so new items follow the
ones the page holds; Earlier messages (`before=<start>`) finds the window that
ends at the earliest start the page holds by reading backward from there, and
assembles up to that line, ending the turn as that line would: a prompt or an
unknown command closes it, a text line shows the open burst and turns the held
text into a message. A cursor that isn't a cut of the record (past its end, or
inside or at another kind of line, as after the record was replaced) is
answered with the latest window, whose `start` or `end` tells the page to
replace what it holds.

Classification is a whitelist. Only `user` and `assistant` lines count, and lines
marked `isSidechain`, `isMeta` or `isCompactSummary` are ignored. A `user` line is
a prompt when its content is a string, or an array of text and image blocks, and
its `origin.kind` is `human`. When a line has no `origin` at all, as in records
written before the marker existed, a string is a prompt unless it starts with one
of the harness's own tags (`<task-notification`, `<command-name`,
`<command-message`, `<local-command-`, `<system-reminder`) or the interruption
marker. A `user` line holding `tool_result` blocks only closes calls. An
`assistant` line's one block becomes a text event (`text`), a tool event
(`tool_use`, with its name or "unknown"), or nothing (`thinking` and anything
unknown).

A small state machine turns events into items. It holds the open burst (a call
count and the tool names in first-use order) and the pending text. A tool event
turns pending text into a message item, since text followed by more calls was
said mid-turn, and joins the burst. A text event closes any open burst into a
burst item, turns any earlier pending text into a message item, and becomes the
pending text. A prompt, an unknown command, or the end of the record, closes the turn: an
open burst becomes an item, then the pending text becomes the closing message, or
the turn gets a "no closing message yet" item. Events before the first prompt, or after
an unknown command, form a turn with no prompt, which gets that item only if
something happened in it. Prompts and closing messages carry the time of the line
they came from, and so do messages. Every item has a stable id: a prompt's,
message's or closing message's line
`uuid`, a burst's first tool line `uuid`, and for a "no closing message yet" item
the id of the prompt or unknown command line its turn started at (or `start` for
the turn before the first of either) with `:no-closing` appended. A line with no
`uuid` is named `line@<offset>`, its byte offset, which every window reads the
same. The items from a cut to the
end are the whole record's items from that line on, but for one: a window that
opens at a text cut opens in the middle of a turn whose first line it doesn't hold,
so if that turn ends with no closing text its "no closing message yet" item is
named by the cut line's id instead.

A whitelist is the only safe shape for a format that changes underneath the
reader. The person marker was the one clean test for a prompt in real records
(few string user lines in one sampled session were prompts), and the tag
fallback covers older records. Re-reading the window on every request keeps the
core free of caches that could disagree with the file. The latest window reads
the record's end and its first lines only: about 270 KB of a 22 MB record in
the reader's test, a few milliseconds where the whole 20 MB record takes about
150. Only a page that has loaded every window back to the start polls the whole
record, still one sequential read inside the 2-second budget. The state machine holds every turn rule in one place, which is
where the tests point.

#### Alternatives Considered

- **Tail the file incrementally with a cached offset per record**: rejected
  because the state has to survive file replacement and compaction, and the event
  log that replaces this module brings incremental updates properly.
- **Follow the `parentUuid` chain instead of file order**: rejected because the
  chain forks on parallel tool calls and resumes, and file order matched the chain
  in every sample.
- **Treat every string user line as a prompt**: rejected because turns would split
  at every task notification, injected reminder and slash command.

### Decision 4: Loopback API, page data and refresh

Resolved inline.

The page needs a task list and one conversation, refreshed every 5 seconds, from
an API that only this machine's browser, and only the page bunki serves, can read.
The same data later travels over an event stream and possibly to a remote page.

Key assumptions:

- Re-rendering a few thousand conversation items every 5 seconds is cheap in React
  when each item has a stable key.

#### Chosen: Two versioned JSON resources, a Host and Origin guard, and polling

The core binds `127.0.0.1:<port>`, IPv4 loopback only, with a default port of 7471
and a `--port` option. A taken port makes it exit non-zero naming the port. On
start it prints `http://127.0.0.1:<port>/`.

It serves `GET /` and `GET /assets/*` (the built page), `GET /api/tasks` (a
`bunki.task-list/v1` document) and `GET /api/tasks/{id}/conversation` (a
`bunki.conversation/v1` document). One middleware in front of every route answers
403 when the Host header isn't exactly `127.0.0.1:<port>`, and 403 on any `/api/`
request carrying an Origin other than `http://127.0.0.1:<port>`. The core sends no
CORS headers.

The page fetches both resources on load, every 5 seconds, and when the refresh
control is used. Items are keyed by id, so React keeps rendered rows in place and
appends new ones, and the scroll position holds. A failed fetch keeps the shown
data and adds "bunki isn't responding." until a fetch succeeds.

The JSON Schemas for both documents are generated from the core's response types
and committed under `schema/`. A CI check regenerates them and fails on any
difference, and the page's TypeScript types are generated from the committed
schemas.

Polling two plain resources is the least machinery that meets a 5-second refresh,
and the same documents become the payloads a later event stream sends, so the
page's state code doesn't change when the stream arrives. The versioned names let
that stream and a future remote client check what they're reading. The Host check
closes DNS rebinding, and the Origin check closes cross-site reads, which binding
to loopback alone doesn't.

**Amended 2026-12-24 by DESIGN-bunki-window-store.** Until that design's steps
land, the page works as described here. Once they land, bunki-core has the
change source this slice went without: a loop that stats the files session
state comes from and runs niwa or koto only on a sign. The page is told of each
change on one streamed answer all windows share, so it no longer polls the two
resources, and the documents above are what the stream carries, as expected
here. The stream is read with `fetch` and not as server-sent events, which
can't send the credential header.

#### Alternatives Considered

- **Server-sent events now**: rejected because it needs a change source, file
  watching or the hook endpoint, that this slice doesn't build; that's the live
  updates feature.
- **A per-start token in the URL, exchanged for a cookie**: deferred, not
  dismissed. It would stop other local users and programs from reading
  conversations over the loopback port, which the guard here doesn't. It changes
  the printed address and makes a request without the token fail, both of which
  the requirements fix for this slice, and it's the first piece of the connection
  check remote access has to design anyway. Until then the core says on start that
  any local user can read the page (see Security Considerations).
- **Hand-written TypeScript types**: rejected because they drift from the core
  without anything noticing.

### Decision 5: Building, laying out and shipping the interface

Resolved inline.

The interface is a small React and TypeScript app that has to ship with the core,
leave named room for the regions later features add without showing any of them,
and build in hosted CI next to the repository's existing checks.

Key assumptions:

- The core's language can embed a directory of files into its binary at build
  time.

#### Chosen: esbuild-built app in `ui/`, embedded in the core, with named empty slots

`core/` holds the core, `ui/` the interface, `schema/` the committed JSON Schemas
and `testdata/` the shared fixtures. The Go module's root is the repository root,
so a one-file Go package in `ui/` can embed `ui/dist/`; one binary carries the page
and nothing is served from disk at run time.

The interface is React with TypeScript. esbuild bundles it, `tsc` type-checks
it, and its unit tests are esbuild bundles run by Node's built-in test runner; a
small script over the TypeScript compiler's API is its lint. Its packages are
React, React DOM, esbuild, TypeScript and their type definitions. It has no router and no state library: two fetch loops and React
state cover one list and one conversation. Styling is plain CSS with custom
properties.

The page is a CSS grid with three named columns, `list`, `conversation` and
`context`, under a header row; `context` has zero width in this slice. The
components follow the regions later features fill. `TaskList` on the left has an
empty `TaskListHeader` slot where the New task bar goes. `Conversation` in the
middle has an empty `ConversationFooter` slot where the composer and Step in go,
and renders items by `kind`, so cards and a waiting strip arrive as new kinds.
`ContextPanel` on the right is in the tree and renders nothing. The slots are
named places in the code, not visible placeholders, so the page shows no control
it doesn't support.

CI keeps the `skeleton` job as it is and adds two jobs on every pull request:
`ui` (install from the lockfile, type-check, lint, unit tests, build) and `core`
(format check, lint including the read-only rules, unit and fixture tests, the
schema check, the response-time benchmark, and a build embedding the `ui` job's
output). Dependabot gains the core's package ecosystem and npm. These are the
jobs as first decided: a `page` job builds the page now, and `core` embeds that
job's output. [The CI notes](../../notes/ci.md) describe today's jobs.

Embedding keeps the one-binary-per-platform property the desktop shell wants and
keeps the core from opening files the requirements don't name. A page of two
regions needs a bundler, a type checker and a test runner, not a framework's
dev server and plugin graph: esbuild, `tsc` and Node's runner cover them with
seven packages, type definitions included, so the lockfile, Dependabot's load and the supply-chain surface
stay small. Naming the future slots
in code leaves room without drawing anything. Separate jobs keep the existing
repository checks untouched and let the page and the core fail independently.

#### Alternatives Considered

- **Serve `ui/dist` from disk beside the binary**: rejected because it's two
  things to ship and the core would open files outside the requirements' list.
- **Vite with Vitest, Testing Library and ESLint**: the plain default for a new
  React app, rejected because it brings several hundred packages for a page that
  needs a bundle, a type check and a handful of tests.
- **Next.js or another server-rendering framework**: rejected because it brings
  its own server, and the core is the server.
- **A component library such as Material or Chakra**: rejected because the slice
  needs neither the weight nor the look, and the desktop work decides styling.
- **Visible "coming soon" placeholders**: rejected because the page must show no
  control for features it doesn't have, and the text would have to come out
  later.

## Decision Outcome

bunki's core is a Go program, `bunki-core`, that binds `127.0.0.1:7471` (or the
`--port` it's given), prints its address, and serves three things: the React page
embedded in its binary, a `bunki.task-list/v1` document and a
`bunki.conversation/v1` document. Every request passes a Host and Origin check
first. The page polls both documents every 5 seconds and on the refresh control,
keying items by id so the selection and scroll position hold.

Behind the API sit two readers, each one Go interface with one job. The task
reader runs `niwa sessions --json` on every request and uses the listing when the
output says it's one; otherwise it falls back to a separate package that reads
session record files from the roots the developer named. Both paths feed one
shaping function that keys, names and orders tasks, so they can't disagree. The
conversation reader opens exactly one harness record, classifies its lines with a
whitelist that ignores anything it doesn't know, and runs a small state machine
that emits prompts, bursts and closing messages, over a recent window of the
record read backward from its end. A later hook-fed event log
replaces it behind the same interface, and the fallback package is deleted once
bunki requires the first niwa release that ships the listing, expected to be
v0.46.0.

The pieces fit because each later feature lands in one place. Live updates add a
server-sent event handler that pushes the same two documents. Remote access adds
a TLS listener and a connection check in front of the same handlers. Answering
sessions adds a hook endpoint whose held requests are ordinary Go handlers waiting
on a channel. None of them changes the page's data shapes, and the read-only
checks the build enforces now, lint bans, an AST test, a dependency allowlist and
a sentinel home directory, keep holding for every package except the ones those
features deliberately add.

## Solution Architecture

### Overview

The developer runs `bunki-core` in a terminal. It parses its flags, binds the
loopback port, prints `http://127.0.0.1:<port>/` and serves until interrupted. A
browser opening that address gets the page, which asks the core for the task list
and, once a task is selected, its conversation, and asks again every 5 seconds.
Each request is answered from scratch: the core runs `niwa` or reads one record,
shapes the result and returns JSON. It keeps no state between requests except its
flags.

### Components

```
repository
├── go.mod                     one Go module, rooted here
├── core/
│   ├── cmd/bunki-core/        main: flags, bind, print address, wire, serve
│   ├── internal/api/          Server: guard, headers, limits, routes, handlers
│   ├── internal/tasks/        TaskSource interface, ResolveRoots, Shape
│   │   ├── listing/           niwa listing reader (runs niwa through niwarun)
│   │   └── records/           fallback: reads <root>/.niwa/sessions/*.json; deleted later
│   ├── internal/transcript/   ConversationSource: path rule, classifier, turn assembler
│   ├── internal/niwarun/      the only package that may start a process; runs "niwa"
│   ├── internal/fsread/       the only package that touches the file system; read-only
│   ├── internal/pagedata/     response types for both documents (schema source)
│   ├── tools/schemagen/       writes schema/*.json from pagedata types
│   └── tools/readonlycheck/   AST test and dependency allowlist with --self-test
├── ui/                        React + TypeScript, esbuild, node:test
│   └── embed.go               package ui: //go:embed dist
├── schema/                    bunki.task-list.v1.json, bunki.conversation.v1.json
├── testdata/                  fake niwa, workspace roots, harness home, large record
└── .golangci.yml              forbidigo and depguard rules
```

`cmd/bunki-core` depends on `api`, which depends on the two interfaces, never on
their implementations; `main` chooses the implementations. `tasks/listing` depends
on `niwarun`; `tasks`, `tasks/records` and `transcript` depend on `fsread`. Nothing
else starts a process or touches the file system.

The read-only bans cover every non-test Go file under `core/cmd` and
`core/internal`, with no exceptions inside them. `core/tools` and `_test.go`
files sit outside the bans, because the schema generator writes `schema/` and
tests build fixture directories; `readonlycheck` fails if the `bunki-core`
binary's dependency list (`go list -deps`) includes any `core/tools` package.

`api.Server` owns the request path: it runs the guard and the headers, holds the
concurrency limits, and its handlers call `TaskSource`, `ResolveRoots` and `Shape`
for the list, look the task up by id for a conversation (404 when it's gone), and
call `ConversationSource`.

`fsread` offers `Lines(path, caps)` for records, `ReadSmall(path, max)` for
session record files, `List(dir, pattern)` for the fallback's directory, and
`Stat` and `Resolve` (symlink resolution) for roots and the record path check.

### Key Interfaces

```go
// internal/tasks
type Session struct {
    DispatchID, SessionID, SessionName, InstanceName string
    InstancePath, WorkspaceRoot, Agent              string
    Created                                         *time.Time
}
type Problem struct{ Subject, Error string } // a command or a root, and what failed
type Mode string                             // "listing" or "records"
type SourceResult struct {
    Sessions []Session
    Problems []Problem
    Mode     Mode
}
type TaskSource interface {
    Sessions(ctx context.Context, roots []string) SourceResult
}
// Task is one list entry plus the session it currently points at.
type Task struct {
    Entry   pagedata.TaskEntry // id, name, created, agent, workspace_root
    Session Session            // the most recently created session for the key
}
// ResolveRoots checks each named root through fsread (exists, has .niwa/,
// symlinks resolved) and returns the usable ones plus a problem per bad one.
func ResolveRoots(named []string) (roots []string, problems []Problem)
// Shape is pure: no file system, no processes.
func Shape(r SourceResult, roots []string) ([]Task, pagedata.TaskList)

// internal/transcript
type ConversationSource interface {
    Conversation(ctx context.Context, t Task) pagedata.Conversation
}
```

`listing.Source` runs `niwa sessions --json` with a 10-second timeout and decodes
stdout. A `niwa.session.list/v1` document yields its rows, and each workspace with
state `sessions-unreadable` becomes a problem naming its root. A
`niwa.refusal/v1` document becomes one problem with the refusal's message. Failing
to start `niwa` becomes a problem naming `niwa` and the error. Any other output
sends the request to `records.Source`, which returns `Mode: "records"`; with no
roots it returns one problem naming `--workspace-root`.

`Shape` first validates every session: ids must be plain tokens (letters, digits,
`.`, `_` and `-`, no `..`), instance paths must be absolute, and names must
use the characters niwa allows; a session failing a rule becomes a problem entry,
not a task. When roots were named, it drops sessions whose workspace root isn't
one of the roots `ResolveRoots` returned (compared after `filepath.Clean`); with
no roots named in listing mode, every registered workspace's tasks are shown. It
then keys sessions by dispatch id or else session id, keeps the latest created
per key, names each task, and sorts. The task id the page
sees is the key; it's only ever a lookup into the current list, never part of a
path.

`transcript.Source` finds the task's current session, derives the record path from
`$CLAUDE_CONFIG_DIR` or `~/.claude`, the instance path and the validated session
id, resolves symlinks in it, and checks the resolved path stays under the resolved
`<harness home>/projects/`. It reads the file through `fsread.Lines`, which opens
it `O_RDONLY|O_NOFOLLOW|O_NONBLOCK` (so a planted FIFO can't block the open),
checks with `fstat` that it's a regular file before reading, stops at 256 MB,
skips lines over 16 MB, and yields complete lines only. Any agent other than `claude` returns the other-agent
status without opening anything. `niwarun` caps `niwa`'s stdout at 32 MB and
passes it a minimal environment.

The two documents, as `pagedata` types and committed schemas:

```
bunki.task-list/v1
  schema    "bunki.task-list/v1"
  mode      "listing" | "records"
  problems  [{ subject, error }]
  tasks     [{ id, name, created (RFC 3339 or null), agent, workspace_root }]

bunki.conversation/v1
  schema    "bunki.conversation/v1"
  task      { id, name }
  status    "ok" | "nothing_recorded" | "other_agent" | "unreadable"
  error     string, set only when status is "unreadable" (names the path)
  items     [{ id, kind: "prompt" | "burst" | "message" | "closing" |
                         "no_closing" | "permission" | "unknown_command" |
                         "omitted",
               time (RFC 3339; prompt, message, closing, permission and
                     unknown_command),
               text (prompt, message, closing, permission and
                     unknown_command), request (prompt; true for the first),
               calls, tools (burst), tool, outcome (permission) }]
  start     string, the window's first line as a byte offset (status "ok")
  end       string, the byte offset where the window's items stop (status "ok")
  earlier   true when the record holds lines before start, absent otherwise
```

Routes: `GET /` and `GET /assets/*` serve the embedded page; `GET /api/tasks`
returns the task list; `GET /api/tasks/{id}/conversation` returns a window of a
conversation (404 for an unknown id, which the page treats as "no longer
listed"). Its query takes `limit` (1 to 500 items, 40 when absent) and at most
one of `from` and `before`, each a `start` an earlier answer gave; with neither
it's the latest window, with `from` the window from that start to the record's
end, and with `before` the window that ends at that start. Any other query is
400. Permission lines merge into the window whose time range holds them: from
the time of its first line (unbounded at the record's start) to the time of
the line at its `end` when it ends before the record's end. In that window a
line whose call can be told stands right after that call, and when more calls
follow in its burst they become a second burst below the line, with the id of
their own first call. Every other
method gets 405. The guard runs before routing: besides the Host and Origin
checks, it answers 403 to an `/api/` request whose `Sec-Fetch-Site` is
`cross-site`, since a cross-site request made without CORS carries no Origin.
Responses carry a Content-Security-Policy of `default-src 'self'; frame-ancestors
'none'; base-uri 'none'; form-action 'none'`, `X-Content-Type-Options: nosniff`,
`Referrer-Policy: no-referrer`, and `Cache-Control: no-store` on the API
documents. The core sets no cookies and stores no credentials. The server sets
read-header, read, write and idle timeouts. At most one `niwa` run is in flight
at a time: requests that need the task list while it runs wait for its result and
share it instead of starting another. At most two conversation requests are in
flight at a time; a third gets 503 at once rather than queueing, and the page
treats it like any failed refresh.

### Data Flow

1. The page loads and requests `/api/tasks`. The guard checks Host and Origin.
2. `api.Server` calls `ResolveRoots` and `TaskSource.Sessions`, which runs
   `niwa sessions --json` through `niwarun` or, when that isn't a listing, reads
   record files through `fsread`.
3. `Shape` turns the result into a `bunki.task-list/v1` document; `api` writes it.
4. When the developer selects a task, the page requests its conversation.
   `api.Server` runs steps 2 and 3 again and looks the id up in the fresh list,
   since a resumed task's session id may have changed; an id that's gone gets
   404. It then calls `ConversationSource.Conversation` with the `Task`.
5. `transcript` reads the one record, classifies lines, assembles items and
   returns a `bunki.conversation/v1` document.
6. Every 5 seconds, and on the refresh control, the page repeats steps 1 to 5 for
   the list and the selected task, asking for the conversation from the latest
   window's `start`, so new items follow what it holds, and keeps the scroll
   offset. "Earlier messages", at the old end of the items, asks for the window
   before the earliest `start` it holds and puts its items before the others.
   An answer whose `start` (for a poll) or `end` (for Earlier messages) isn't
   the cursor asked for replaces what the page holds. A
   failed request leaves the last data on screen with "bunki isn't responding."

The page renders every string as text through React, never as HTML, and shows an
image block in a prompt as an "[image]" placeholder.

## Implementation Approach

### Read-only guard acceptance

The read-only guarantee is the claim this design leans on most, and a guard whose
configuration exists but has never been seen to fail doesn't count. The guard is
accepted only when CI shows each of these failing on purpose and passing on the
real code:

- **Lint.** golangci-lint's `forbidigo` and `depguard` rules fail on a fixture
  package that calls `os.Create`, `os.WriteFile`, `os.OpenFile` with `O_WRONLY`,
  `O_RDWR`, `O_CREATE` or `O_APPEND`, `os.Remove`, `os.Rename`, `os.Mkdir`,
  `os.Chmod`, `os.Link`, `os.Symlink`, `os.Truncate`, `os.Setenv`,
  `os.StartProcess`, `syscall.Exec`, `exec.Command("sh")`, `net.Dial`, a
  `net.Dialer`, `http.Get`, `http.Post`, an `http.Client` and
  `http.DefaultClient`, report each one, and pass on the real packages.
- **AST test.** `readonlycheck --self-test` plants a write call, an `os.OpenFile`
  with write flags, a non-literal program name in `niwarun`, an `os/exec` import
  outside `niwarun`, a `//nolint` and an `import "C"`, and passes only when every
  planted violation is reported.
- **Dependency allowlist.** It fails on a planted module outside the list, and on
  a `core/tools` package in the binary's dependencies.
- **Sentinel-home run.** The built binary runs with `HOME` and
  `CLAUDE_CONFIG_DIR` pointing at fixture directories, both endpoints are
  exercised, and the run fails when any file in those directories or the fixture
  workspace roots was created, changed or removed. A deliberately writing test
  build proves the check catches a write.

All four land in Phase 1. The sentinel-home run exercises both endpoints from
the first commit, against the skeleton's fixture task, so every later package is
checked by it as it lands.

### Phase 1: Core skeleton and read-only guard

The Go module, `main`, the guarded server with an embedded placeholder page, and
the read-only enforcement go in first, so every later package is written under the
lint bans from its first commit.

Deliverables:
- `go.mod`, `core/cmd/bunki-core`, `core/internal/api` (`Server`, guard, headers,
  limits, port handling), `core/internal/fsread`, `core/internal/niwarun`
- `.golangci.yml` with `forbidigo` and `depguard`; `core/tools/readonlycheck`
  with its self-test
- CI job `core`: gofmt, vet, golangci-lint, readonlycheck, govulncheck,
  `go test -race` on Ubuntu and macOS
- The lint, AST-test, allowlist and sentinel-home checks from the guard
  acceptance above, the sentinel-home step with its deliberately writing test
  build

### Phase 2: Task list

The listing reader, the fallback, root resolution, the shaping function and the
task-list document, wired to `GET /api/tasks` and tested against the fake `niwa`
and fixture roots. Phases 2 and 3 don't depend on each other.

Deliverables:
- `core/internal/tasks`, `tasks/listing`, `tasks/records`; the `/api/tasks`
  handler
- `core/internal/pagedata` task-list types, `core/tools/schemagen`,
  `schema/bunki.task-list.v1.json`, and the schema regenerate-and-compare step in
  the `core` job
- `testdata/niwa/` fake `niwa` scripts (listing, v0.45.0 rejection, refusal) and
  fixture workspace roots; the 100-session benchmark

### Phase 3: Conversation reader

The path rule, classifier and turn assembler, wired to
`GET /api/tasks/{id}/conversation` and tested against committed sample lines for
every line shape the requirements name and a generated 20 MB record.

Deliverables:
- `core/internal/transcript`; the conversation handler
- `pagedata` conversation types and `schema/bunki.conversation.v1.json`
- `testdata/harness/` sample record lines; the 20 MB benchmark

### Phase 4: The page

The React app with both regions, polling, refresh and the status messages,
embedded in the core binary.

Deliverables:
- `ui/` (React, TypeScript, esbuild, node:test), types generated from `schema/`
- `TaskList`, `Conversation`, `ContextPanel` and the named empty slots
- CI job `ui`; the `core` job builds with the `ui` job's output embedded (the
  `page` job's today, as [the CI notes](../../notes/ci.md) describe)
- Dependabot entries for `gomod` and `npm`; README section on starting the core

### Phase 5: Release

A release configuration copied from niwa's for Linux and macOS on amd64 and
arm64.

Deliverables:
- `.goreleaser.yaml` and a tag-triggered release workflow that publishes
  checksums and a build provenance attestation

## Security Considerations

The core reads private conversations and serves them over HTTP, so the main risks
are who can read that port, what a crafted input file can make the core open, and
how much work a request can cause. It writes nothing and runs one program, and
the build checks both (Decision 1 and the read-only guard acceptance).

**Inputs it doesn't control.** The core parses `niwa`'s output, niwa's session
record files and harness records, any of which another process of the same user
can write. None of them is executed. Every session id, instance path and name is
validated in the shared shaping step before either source's data is used, and a
session that fails becomes a problem entry instead of a task. The record path is
built from the converted instance path and the validated id; symlinks in it are
resolved and the result must stay under the resolved `<harness home>/projects/`
before it's opened. `fsread` opens files read-only and non-blocking without
following a final symlink, so a FIFO planted at the record path can't stall the
open, and checks the opened file is a regular file before reading. It caps sizes:
256 MB per record, 16 MB per line (longer lines are skipped), and 32 MB of `niwa`
output, past which the listing counts as failed. A conversation's text is a subset
of its record, so a response is never larger than the 256 MB cap, and with at most
one `niwa` run in flight (concurrent requests share its result) and at most two
conversation requests (a third gets 503 at once instead of queueing) several tabs
polling can't stack up work or memory.
A task id from the URL is a lookup key into the current list and never becomes
part of a path.

**Programs it runs.** Only `niwa`, found through `PATH` (Go's `os/exec` already
refuses a result in the current directory), with a fixed argument list, a 10-second
timeout, its own process group and a fixed environment: `PATH`, `HOME`, `LANG`,
the `LC_*` variables, `XDG_CONFIG_HOME`, `XDG_STATE_HOME` and `XDG_DATA_HOME`, and
nothing else. The program name is a literal and can't come from a flag, variable
or request. Its output is untrusted data, and any of it that reaches the terminal
or a log is quoted with `%q`.

**Who can reach it.** The core binds `127.0.0.1` only. The guard answers 403 to
any request whose Host isn't exactly the printed address, which closes DNS
rebinding, and to any `/api/` request with another Origin, which closes cross-site
reads. Browsers that send `Sec-Fetch-Site` also get 403 for a `cross-site`
request, which keeps hostile pages from triggering work; an older browser that
doesn't send it can still make the core do a read whose response it can't see.
No CORS headers are sent, no cookies are set and no credentials are stored. The
server sets timeouts and a header size limit, accepts only GET, and sends a
Content-Security-Policy of `default-src 'self'; frame-ancestors 'none'; base-uri
'none'; form-action 'none'`, `nosniff`, `no-referrer`, and `no-store` on the API
documents.

**What reaches the browser.** Prompt, closing and error text, tool names and
names from niwa are rendered as React text, never as HTML, and images show as an
"[image]" placeholder. Rendering Markdown or links later needs a sanitizer and
scheme checks first. The core logs no conversation text and no raw `niwa` output,
only counts, statuses, durations and paths; error fields hold a path and an
operating-system error, never file contents.

**Dependencies and releases.** Go modules are pinned by `go.sum`, limited by the
module allowlist and scanned with `govulncheck` in CI. npm packages install from
the lockfile with `npm ci --ignore-scripts`, and the built page loads nothing from
other origins. Third-party Actions and linters are pinned by commit or exact
version. Releases come from a tag-triggered workflow with checksums and a build
provenance attestation; code signing comes with the desktop shell's packaging.

**Residual risks accepted.** Any process on the machine, including another
user's, a sandboxed app, or a forwarded port in an editor or container, can
connect to the loopback port and read conversations, which may hold secrets pasted
into prompts. A per-start token would close this, but it changes the printed
address and the requests the requirements say must succeed, so it's deferred to
the remote access work, where the connection check gets designed. Until then the
core prints, right after the address, a line saying any local user can read the
page and that it shouldn't be run on a shared machine. Another local process could
also take port 7471 first; the core then exits naming the port rather than picking
another, but a developer who opens the address anyway reaches that process. A
same-user process that can write the harness home or niwa's files can change what
the page shows. The harness record format is undocumented and trusted only as far
as the whitelist classifier. Remote access will need an authenticated, encrypted
connection before any non-loopback listener exists; the loopback guards here don't
carry over.

## Consequences

### Positive

- The read-only guarantee is checked by the build: a change that writes a file or
  runs another program fails lint, the AST test or the sentinel run before review.
- Each later feature lands in one package: the event stream in `api`, remote
  access as a second listener, the hook endpoint as new handlers, the event log as
  a second `ConversationSource`. The page's data shapes don't change.
- Deleting the fallback is deleting `tasks/records` and one branch in
  `tasks/listing`; shaping and tests stay.
- One static binary per platform, built by a pipeline copied from niwa, is what
  the desktop shell will sign and start.

### Negative

- The Go read-only lint setup doesn't exist anywhere yet and carries the most
  important guarantee, so it has to be written and kept with care.
- The core can't link koto's Rust reader. If bunki later needs to read koto's
  store in process, that's a second program or a port.
- Re-reading a whole record every 5 seconds costs a full scan of a large file per
  poll while a task is selected.
- The repository carries two toolchains, Go and npm.
- The harness record format is undocumented; a change upstream can break the
  classifier until the event log replaces it.
- koto's `docs/STABILITY.md` describes bunki as a Rust importer of koto's
  session-creating API, which this design doesn't do.

### Mitigations

- `readonlycheck --self-test` plants every banned call and import in CI, so a
  weakened rule fails loudly, the same way koto's check proves itself.
- Later koto workflow state comes from `shirabe`'s printed dashboard document,
  which any language reads; adding that program to the allowed list is a
  deliberate change to `niwarun`'s sibling, reviewed like any other.
- The benchmark test pins the 20 MB budget in CI; incremental reading arrives
  with the event log rather than as a cache here.
- `ui` and `core` are separate CI jobs with their own lockfiles and Dependabot
  entries.
- The classifier whitelists what it knows and ignores the rest, and sample lines
  for each shape are committed, so a format change shows up as a failing fixture
  when the samples are refreshed.
- The route bunki takes to koto state (a printed document, sessions started
  through niwa) is recorded here, so a reader comparing it with koto's stability
  note knows which plan bunki follows.
