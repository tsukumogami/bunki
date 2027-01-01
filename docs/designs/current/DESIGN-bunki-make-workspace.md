---
schema: design/v1
status: Current
problem: |
  bunki-core runs niwa only for commands that answer within seconds and
  print one document. Making a workspace is a run of up to an hour whose
  answer is a stream of progress lines, which the page has to show as it
  arrives, and which bunki may not see finish. The core needs a way to run
  that stream, carry it to a page that only polls, and remember a make
  across its own restart, without adding a second way to act, write or run
  niwa beside the ones the start-and-talk design puts in place.
decision: |
  A new core package, makes, owns one background run of `niwa workspace
  make --json` or `niwa workspace retry --json`, started through two new
  typed niwarun functions in their own process group. It reads niwa's lines
  as they arrive, keeps one record per make under appdata (written before
  niwa starts, cleared of its running mark only by niwa's answer or by the
  ended-without-a-result rule, applied again at start-up), and serves the
  state on credential-guarded /api/makes routes that the page polls every
  second while a run is live. Refusal sentences join the refusal package,
  the form joins the new-task box, and readonlycheck, the sentinel and the
  strace test each allow the two new command shapes with a self-test.
rationale: |
  Every piece the feature needs already exists in the start-and-talk
  design, so the design adds a package and extends four others rather than
  a second credential, writer, way of running niwa or push channel. A
  1-second poll meets the 2-second promptness bound without a new
  transport. bunki's own record is the only reliable signal of a cut-off
  make, because niwa lists one as ok. A process group plus Linux's
  parent-death signal ends niwa with bunki, and where that can't be
  guaranteed (macOS, git's own children) the record still keeps the page
  truthful.
upstream: docs/prds/PRD-bunki-make-workspace.md
decision_provenance: inline-resolved
---

# DESIGN: bunki make a workspace

## Status

Current

## Context and Problem Statement

The PRD asks for a "Make a workspace" form in the new-task box that runs
`niwa workspace make --json`, shows each step and each repository's state
within 2 seconds of niwa printing it, retries one repository with
`niwa workspace retry --json`, and lands in the new-task box with the new
workspace chosen. A workspace bunki didn't see finish must never show as
ready, and the page must keep working when it is closed and reopened while a
make runs.

This builds on the start-and-talk design (tsukumogami/bunki#11), which isn't
merged yet. That design gives bunki-core four pieces this feature uses as
they are:

- `core/internal/guard`: a per-start credential the page gets by spending a
  single-use start code, required on every `/api/*` route as the
  `X-Bunki-Credential` header, with an exact `Origin` and a same-origin
  `Sec-Fetch-Site` on every route that changes something.
- `core/internal/appenv` and `core/internal/appdata`: `appenv.Resolve`
  returns the data directory and the tool search path, following the desktop
  package design (tsukumogami/bunki#12); `appdata` is the only package that
  writes, under that directory only, with owner-only files and plain names.
- `core/internal/niwarun`: typed functions, one per niwa command, each with a
  fixed argument list, run from the search path with a minimal environment
  and a per-command timeout. The build's guards (lint bans, `readonlycheck`,
  the sentinel and the strace test) allow no process start outside it and no
  argument list that isn't built from constants and validated values.
- The dispatch route, `POST /api/tasks`, with the new-task box, the workspace
  choice fed by `GET /api/workspaces`, and the `refusal` package's sentence
  table that the page shows above niwa's `detail`.

Four things in this feature don't fit those pieces as they stand.

**A long run with a stream.** Every `niwarun` function today waits for one
document. A make prints `niwa.create.progress/v1` lines (`step-started`,
`step-finished`, `repos`, `repo-started`, `repo-finished`) for up to the
PRD's 60 minutes, then one last line: `niwa.workspace.make/v1`,
`niwa.workspace.retry/v1` or `niwa.refusal/v1`. A last line that is a
progress line, or a stream with no newline at the end, means niwa was cut
off. Exit 7 means made but not every repository is cloned.

**A page that only polls.** The start-and-talk design keeps the page's
5-second poll and adds no push channel (its Decision 7). The PRD's 2-second
bound on showing each change doesn't fit a 5-second poll.

**State that outlives bunki.** Measured on niwa v0.49.0: a make ended
partway leaves a workspace `niwa workspace list --json` reports as `ok`, with
no instance record, so every retry is refused `instance-unknown`. niwa's own
listing can't tell bunki a make didn't finish, so bunki has to keep its own
record, in its data directory, and read it back at start.

**A child that must not outlive its reason.** When bunki ends, niwa ends with
it (the PRD's R15), so the next start can say the make was cut off. The
desktop package design ends bunki-core when the app quits through
`--exit-with-stdin`; nothing yet ends the niwa a make started.

The PRD's other requirements shape the edges: the default folder is the
parent shared by the most `ok` workspaces, else the home directory (R2); the
page checks the form before niwa runs, including that the folder's parent
exists, and bunki creates no directory (R3); one make or retry at a time
(R4); a retry names the instance by the workspace name and runs from the
workspace's folder (R9); every make and retry refusal word gets its own
sentence (R7, R10); and the niwa command list grows by exactly `workspace
make --json` and `workspace retry --json` (R19).

## Decision Drivers

- **No second mechanism (PRD R22).** The credential, the data directory and
  search path, running niwa and the new-task box each stay one piece. A new
  route uses `guard`; the record uses `appdata`; the two commands are
  `niwarun` functions; the form lives in the new-task box.
- **Enforced, not stated (PRD R19).** The guards keep their shape and each
  new exception has a planted-violation self-test. `readonlycheck` must still
  be able to tell an allowed niwa call from any other.
- **Promptness (PRD R5).** A change reaches the page within 2 seconds of niwa
  printing it.
- **niwa's contract only (PRD R21).** Lines are read by `schema`, event name
  and reason word; unknown events and fields are ignored; niwa's text is
  shown, never parsed.
- **Truthful after a crash (PRD R13, R14).** A record that says a run was in
  progress when bunki starts means the run was cut off, whatever niwa did
  after.
- **Small footprint.** One more package at most, no new dependency (the core
  is standard library only), and nothing the start-and-talk design must
  change to make room.
- **Both platforms (PRD R23).** Process handling works on macOS and Linux.

## Considered Options

### Decision 1: How a make runs and reaches the page

Resolved inline.

A make lasts from seconds to the PRD's 60-minute limit and prints a line per
change. The page has to show each change within 2 seconds (PRD R5), keep
showing it after being closed and reopened (R15), and allow one make or retry
at a time while tasks keep starting and talking (R4). The start-and-talk
design chose to keep the page's 5-second poll and add no push channel.

Key assumptions:

- niwa's lines are small and few (a handful per repository).
- One run at a time is enough; the PRD asks for nothing more.

#### Chosen: a background run in the core, polled at 1 second while it runs

A new package, `core/internal/makes`, owns at most one run: a make or a
retry. `POST /api/makes` (or a retry route) starts it and answers at once;
the run reads niwa's lines in a goroutine and applies each to the current
state. `GET /api/makes` answers that state. The page polls it every second
while a run is live and on its usual 5-second poll otherwise. Closing the
page leaves the run alone, and reopening simply polls again. A 1-second poll
keeps each change within 2 seconds of niwa printing it, with a second to
spare for the request itself.

**Amended 2026-12-24 by DESIGN-bunki-window-store.** Until that design's steps
land, the page works as described here. Once they land, the page's 5-second poll is
gone and session changes reach it on a stream, so the start-and-talk design's
Decision 7 no longer stands behind this one. The 1-second poll stays as chosen
here. It runs only while a make or a retry is live, its progress isn't
something a session says, and outside a run the page reads the state when it
opens and when the person acts.

#### Alternatives Considered

- **Server-Sent Events for progress.** Rejected: a second transport beside
  the poll, reversing the start-and-talk design's Decision 7 for one view, with
  its own reconnection and guard handling.
- **One request held open for the whole make.** Rejected: closing the page
  would end it (R15 says it mustn't), and the server would need hour-long
  request timeouts.
- **Polling at the usual 5 seconds.** Rejected: misses R5's 2-second bound.

### Decision 2: Where the make's record lives and how a cut-off make is recognised

Resolved inline.

The PRD needs bunki to know, after its own restart, that a make didn't finish
(R13), to keep each repository's last state and whether retry is still
possible, and to forget the record when the workspace is finished (R16), on
dismiss (R17), or at once when niwa refuses the make. niwa's listing shows a
cut-off make as `ok`, so it can't be the source.

Key assumptions:

- `appdata` can replace a file atomically (write a temporary name, then
  rename, both inside its root). If the start-and-talk build doesn't already,
  this feature adds it inside `appdata`, not beside it.

#### Chosen: one file per make under `appdata`, with a running flag

Each make has `makes/<id>.json` in the data directory, written through
`appdata`. The record holds what R13 lists and a `running` field naming the
run in progress (`make`, `retry` or empty). It is first written before
niwa starts, with the name and folder but without the repository lines; if
that write fails, the make is refused (PRD R18) and niwa never runs. The
lines are added when niwa prints its first progress line, so a make niwa
refuses before any work (a pasted token included) never puts them on disk.
After that it is written on each `repos` and `repo-finished` line, at most
once a second for other lines, and when the run ends.

One rule covers every run that ends without niwa's result line (cut stream,
time limit, bunki shutting down): `running` is cleared and waiting and
cloning repositories become unknown. The core applies it when it can; when
bunki was killed before it could, the next start applies it to any record
whose `running` isn't empty, before serving any request. A finished
workspace's record is removed; so is a refused make's.

#### Alternatives Considered

- **Reading niwa's instance record.** Rejected: outside niwa's contract (R21),
  and a cut-off make has none.
- **An append-only log of niwa's lines per make.** Rejected: more writes and a
  replay at start for no extra information.
- **Keeping the state in memory only.** Rejected: lost on restart, which is
  the case R13 is about.

### Decision 3: How `niwarun` and the guards grow

Resolved inline.

The two commands print a stream and run for minutes, unlike the four
`niwarun` already has. R19 keeps the build's guards and needs each new
exception self-tested; `readonlycheck` must still tell an allowed call from
any other. The form's check that the folder's parent exists (R3) is a read
outside the data directory.

Key assumptions:

- Validated values never start with `-` or hold control characters, so niwa
  can't read one as a flag.

#### Chosen: two typed streaming functions and one read helper

`niwarun` gains `Make(ctx, name, folder, repos)` and `Retry(ctx, root,
instance, repo)`. Each builds a fixed argument list from constants and
values of validated types, starts niwa, and returns a line reader and a wait
function. `readonlycheck`'s existing rule (arguments from constants plus
validated values) stays, and is narrowed: it also checks the leading
constant words of every `niwarun` argument list against a list of the six
allowed command shapes, so `workspace make --json` and `workspace retry
--json` join the four the start-and-talk design allows and nothing else
does. The strace allow-list gains the same two shapes, and the sentinel
gains a scripted make against fake niwa. Each gets a planted-violation
self-test: a `niwarun` function building `workspace destroy` from constants
fails `readonlycheck`, and an unexpected shape fails the strace test.
`fsread` gains `IsDir(path)`, a stat with no open, for the parent check.

#### Alternatives Considered

- **A generic "run niwa and stream" function.** Rejected: `readonlycheck`
  couldn't tell `workspace make` from any other subcommand.
- **A separate helper binary for long runs.** Rejected: a second program to
  guard, ship and allow under strace.

### Decision 4: What ends niwa when bunki ends

Resolved inline.

The PRD says niwa ends with bunki (R15), so the next start can call the make
cut off. The desktop package design ends bunki-core when the app quits, but a
child process survives its parent unless something ends it.

Key assumptions:

- niwa's own git children run in their own sessions (measured on v0.49.0)
  and can finish after niwa ends. The PRD lists this as a known limitation.

#### Chosen: a process group, ended on cancel, with a Linux parent-death signal

`niwarun` starts `Make` and `Retry` in their own process group. Cancelling the
run's context (time limit, core shutdown) sends `SIGTERM` to the group, then
`SIGKILL` after `api.MakeGrace` (11 seconds, since niwa may take 10 to clean
up) or once niwa's output ends, then waits at most `niwarun.KillWait` (half a
second). That's longer than a task start or send gets, and the whole quit, the
make's record written back included, fits in `MakeShutdownLimit` (12 seconds).
bunki-core says so on its standard output as such a quit begins, and the
desktop app then waits past that limit instead of its usual one.
On Linux the child also gets `SIGKILL` as its
parent-death signal, so a core that is killed outright still takes niwa with
it. That signal is tied to the operating-system thread that started the
child, not the process, so the goroutine that starts niwa holds its thread
(`runtime.LockOSThread`) until niwa exits. niwa's git children are in their
own sessions and aren't ended by either path, on either platform. On macOS, where that signal doesn't exist, a core killed outright can
leave niwa running; the next start still treats the record as cut off, so
the page stays truthful, and a later retry gets niwa's answer for whatever
niwa left.

#### Alternatives Considered

- **Letting niwa run on so the make can finish.** Rejected: nobody reads its
  answer, and R15 says niwa ends with bunki.
- **A supervisor process.** Rejected: a new program for a gap the record
  already covers.

### Decision 5: Where the default folder is worked out

Resolved inline.

R2 sets the default folder from niwa's workspace listing, with the home
directory as the fallback. Either the core or the page could compute it.

#### Chosen: the core works out the parent; the page adds the name

`GET /api/makes` answers `default_parent`, computed from the workspaces of
niwa's last session listing (`watch.Loop.Workspaces`: the parents that are
still folders, most workspaces first, then byte order), else the home directory
from the environment. The page shows `<default_parent>/<name>` and follows the name
until the person edits the folder.

#### Alternatives Considered

- **The page computes it from `/api/workspaces`.** Rejected: that route
  deduplicates rows and drops the counts, and the home directory isn't known
  to the page.

## Decision Outcome

bunki-core gains one package, `makes`, that owns a single background run of
`niwa workspace make --json` or `niwa workspace retry --json`. The run reads
niwa's lines as they arrive, keeps a record per make in the data directory
through `appdata`, and serves the current state to a page that polls it
every second while something runs. niwa is started by two new typed
`niwarun` functions in its own process group, so cancelling the run or
ending bunki ends niwa. At start, a record left running is marked cut off
before any request is served, which is what keeps a half-made workspace from
ever showing as ready.

Everything else is the start-and-talk design's: routes go through `guard`,
files through `appdata`, the search path and data directory come from
`appenv.Resolve`, refusal sentences live in `refusal`, and the form, the
not-finished marking and the return to the new-task box are parts of the
existing new-task box. The guards keep their shape, with one self-tested
exception each for the two command shapes.

## Solution Architecture

### Overview

The page's new-task box gains "Make a workspace". The form asks the core for
the default parent, checks its fields, and posts the make. The core checks
the same rules again, checks that the folder's parent is a directory, writes
the record, and starts niwa. While niwa runs, each line updates the run's
state and, at the points Decision 2 names, the record. The page polls
`GET /api/makes` every second and draws steps and repositories. When niwa's
last line arrives, the run ends: a refused make drops its record and the
page shows the refusal on the form; a finished workspace drops its record
and the page goes back to the new-task box with it chosen; anything else
leaves a not-finished workspace whose view offers Retry, "Go on without
them" and dismiss.

### Components

```
core/internal/niwarun   + Make, Retry: streaming, process group, 60/30 min
core/internal/makes     new: run slot, line handling, records, start-up recovery
core/internal/refusal   + make and retry reason tables, clone-reason table
core/internal/fsread    + IsDir (stat only)
core/internal/api       + /api/makes routes; /api/workspaces gains not-finished
core/internal/appdata   as built: Write, Read, Remove, List under makes/,
                        as held/ uses them; + atomic replace if it lacks one
core/cmd/bunki-core     wires makes; runs recovery before serving
core/tools/readonlycheck  + allowed command shapes list, self-test
core/tools/sentinel, e2e strace   + the two shapes, self-tests
ui/src                  MakeForm, MakeView; workspace choice marks; 1 s poll
```

### Key Interfaces

**niwa commands.**

| Function | Command | cwd | Limit |
|---|---|---|---|
| `Make` | `niwa workspace make --json --repo <r1> [--repo <r2> ...] <name> <folder>` | the folder's parent | 60 min |
| `Retry` | `niwa workspace retry --json <instance> <repo>` | the workspace's folder | 30 min |

Both take validated types: `Name` (niwa's name rule), `Folder` (absolute,
cleaned, no control character), `RepoLine` (non-empty, not starting with
`-`, no control character, at most 2048 bytes), `RepoName` (niwa's name
rule). Both run with the start-and-talk design's minimal environment and
return `(lines <-chan Line, wait func() Result)`. A `Line` is one complete,
newline-terminated line of at most 64 KiB; a longer line or a missing final
newline ends the run as unreadable. `Result` carries niwa's exit code,
whether the run was ended by its context (limit or shutdown), and the error
from starting niwa, if any; the answer itself is the last `Line`. niwa's
standard error, where git's own output goes, is drained as it arrives and
only its last 4 KiB kept, so a chatty clone can't fill the pipe and stall
niwa; bunki shows none of it.

**Reading the stream.** Each line is decoded for `schema` and, for
`niwa.create.progress/v1`, `event`. `step-started`/`step-finished` set a
step's state; `repos` lists names and sets them waiting; `repo-started` sets
cloning; `repo-finished` sets cloned or failed with `reason` and `detail`.
Unknown events and fields are ignored. The run's answer is the last line
when its schema is `niwa.workspace.make/v1`, `niwa.workspace.retry/v1` or
`niwa.refusal/v1`; its `repos` list overrides the per-line states. Anything
else at the end, a non-JSON line, or the limit passing gives the PRD's R8
sentence.

**Routes.** All need the credential; the three that change something also
need the exact Origin and same-origin fetch metadata, as `POST /api/tasks`
does.

| Route | Purpose |
|---|---|
| `GET /api/makes` | `{default_parent, current, last, records}`: the run in progress (or null), the latest ended run's answer, and every record |
| `POST /api/makes` | `{name, folder, repos}`: check, write record, start the make; answers the record id, a field error, or "already being made" |
| `POST /api/makes/{id}/retry` | `{repo}`: start a retry of one repository of that record |
| `DELETE /api/makes/{id}` | dismiss a record; refused while a run is live |

`last` holds the most recent ended run's `result` (`finished`,
`not-finished`, `refused` or `unreadable`), `reason`, `detail`, the
workspace's name and folder, and the record id when a record remains. It
lives in memory until the next run starts or bunki restarts, so the page can
show a refusal, or return to the new-task box, after the record is gone.

The run slot is one mutex-guarded field in `makes`. `POST /api/makes` and
the retry route claim it before writing anything, and `DELETE` takes the same
lock, so two requests can't both start a run or dismiss a record under a live
one. Every `{id}` must be 16 lowercase hex characters before it names a
file, and a retry's `repo` must be one of that record's repositories. A
request body is at most 64 KiB and holds at most 20 repository lines (PRD
R3's cap).

`GET /api/workspaces` gains, on a row whose root equals a record's folder,
`not_finished: true` and `missing: [names]`; a record with no listed row is
added as a not-finished row of its own, so the choice lists it (PRD R14).

**Record.** `<data dir>/makes/<id>.json`, `<id>` 16 random lowercase hex
characters:

```json
{"v":1,"id":"...","name":"...","folder":"/abs/path","lines":["..."],
 "listed":true,"repos":[{"name":"...","state":"waiting|cloning|cloned|failed|not-tried|unknown","reason":"","detail":""}],
 "steps":[{"name":"clone","state":"running|done|failed"}],
 "running":"make|retry|","retry_repo":"","no_retry":"instance-unknown|not-listed|",
 "last":{"result":"","reason":"","detail":"","repo":""},
 "created":"<RFC 3339>","updated":"<RFC 3339>"}
```

`listed` is false until niwa's `repos` line; with `listed` false after a
cut-off, `no_retry` is `not-listed` and the view says so (PRD R13). A
record cut off before niwa's first progress line has no lines at all, and the
view shows its name and folder with the same sentence and no repository list,
as R13 says.
`instance-unknown` from a retry sets `no_retry` too, so it holds after a
restart (PRD R10). On every read, the record's name, folder, lines and
repository names are parsed into the same validated types the routes use,
so nothing read back from disk reaches `niwarun` unchecked. A record that
doesn't decode, fails that parse, is over 256 KiB, or whose `id` doesn't
match its file name, is shown by its file name with the dismiss action only
(PRD R18), and recovery leaves it as it is. Only one bunki-core uses a data
directory at a time: `appdata.Open` takes an advisory lock on the directory's
`lock` file and a second core stops with `ErrLocked`, so recovery and the run
slot never race another core over the same records. bunki reads at most 100 records;
past that, the rest are listed as unreadable, and a new make is refused
while 100 records exist. A record file is created owner-only and exclusively
(it must not exist yet), and a symlink under `makes/` is never followed,
since `appdata` opens everything through its root. Each `detail` is cut to
512 bytes before it is stored, so 20 repositories' details can't push a
record past the read limit.

**Sentences.** `refusal` gains three tables beside its dispatch and retask
ones, each falling back to "niwa refused this request (reason: `<word>`)."
or, for clone reasons, the PRD's R6 fallback. niwa prints nothing for a usage
error on these two commands (exit 2 with an empty output), so with niwa
v0.49.0 that case shows the R8 sentence, and since bunki builds the command
itself it means a bug in bunki. `usage` still has its row in both tables, as
the PRD's R7 and R10 ask, for a refusal document that does carry it.

| Make reason | Sentence |
|---|---|
| `repos-empty` | List at least one repository. |
| `name-invalid` | niwa can't use this workspace name. |
| `repo-name-invalid` | niwa can't use a repository name you gave. |
| `derived-name-invalid` | niwa can't make a name from one of these addresses. Give it one with `name=`. |
| `group-name-invalid` | niwa can't use a group name you gave. |
| `repo-name-duplicate` | Two repositories have the same name. |
| `derived-name-duplicate` | Two repositories end up with the same name. Give one a name with `name=`. |
| `url-empty` | A repository line has no address. |
| `url-credentials` | A repository address carries a password or token. Remove it and sign in to the host instead. |
| `url-invalid` | niwa won't use one of these addresses. |
| `folder-invalid` | niwa can't use this folder. |
| `folder-not-empty` | This folder isn't empty. Choose an empty or new folder. |
| `folder-in-workspace` | This folder is inside another workspace. |
| `folder-in-instance` | This folder is inside a workspace's instance. |
| `name-registered` | A workspace with this name already exists elsewhere. Choose another name. |
| `usage` | niwa didn't accept the make command bunki sent. This is a bug in bunki. |
| `failed` | niwa stopped partway and took back what it had made. |

| Retry reason | Sentence |
|---|---|
| `instance-unknown` | niwa didn't record this workspace before it was cut off, so it can't be retried from here. |
| `instance-locked` | Something else is using this workspace right now. Try again shortly. |
| `repo-unknown` | niwa doesn't list this repository in the workspace. |
| `repo-cloned` | This repository is already cloned. |
| `repo-path-occupied` | A leftover copy of this repository is in the workspace's folder, so niwa won't clone over it. Remove that folder and retry. |
| `url-invalid` | niwa won't use this repository's address. |
| `url-credentials` | This repository's address carries a password or token. |
| `repo-name-invalid` | niwa can't use this repository's name. |
| `group-name-invalid` | niwa can't use this repository's group name. |
| `workspace-unknown` | niwa no longer knows this workspace. |
| `not-in-workspace` | This folder isn't a niwa workspace any more. |
| `usage` | niwa didn't accept the retry command bunki sent. This is a bug in bunki. |
| `failed` | niwa stopped partway through the retry. |

### Data Flow

**Start of bunki.** After `appdata.Open`, `makes.Recover` lists `makes/`,
applies Decision 2's ended-without-a-result rule to every readable record
with `running` set (and sets `no_retry` to `not-listed` when `listed` is
false), and writes each back. Then the server starts.

**Making.** The page posts the form. The core re-checks R3's rules, checks
`fsread.IsDir(parent)`, claims the run slot (or refuses: one is live),
writes the record with `running: make` and no lines (or refuses: the write
failed), and starts `niwarun.Make` from the parent. The first progress line
adds the lines to the record; later lines update the run and the record as
Decision 2 says. At the end: a refusal deletes the record and `last` holds
the reason and detail; a result whose repositories are all cloned deletes
the record; a result with some not cloned clears `running` and keeps it; no
result applies Decision 2's ended-without-a-result rule.

**Retrying.** The page posts the repository. The core refuses if a run is
live, the record has `no_retry`, or the repository is cloned; otherwise it
sets `running: retry` and runs `niwarun.Retry` from the record's folder with
the workspace name as the instance. `repo-cloned` marks it cloned;
`instance-unknown` sets `no_retry`. When every repository is cloned, the
record is deleted.

**The page.** The form is part of the new-task box. While `current` is
non-null, the page polls `GET /api/makes` every second and draws
`MakeView`; otherwise it polls with the task list. When a run ends with
every repository cloned, the page returns to the new-task box and chooses
the workspace by its folder in `GET /api/workspaces`. "Go on without them"
does the same with a record still present, so the choice shows "Not
finished" and the note from the row's `missing` list.

**Ending bunki.** The root context is cancelled; the run's niwa group gets
`SIGTERM`, then `SIGKILL`; the run ends with no result, and the core applies
Decision 2's ended-without-a-result rule to its record before exiting. If
bunki is killed before that write, the record still has `running` set and
the next start applies the same rule.

## Implementation Approach

These steps start once the start-and-talk feature has merged, on top of its
packages.

### Phase 0: what the merged packages give

- Read the merged `appdata`, `niwarun`, `refusal`, `guard` and
  `readonlycheck` against this design's assumptions: whether `appdata`
  replaces files atomically and lists a subdirectory, and how
  `readonlycheck` records the allowed niwa calls. Anything missing is added
  in the phase that needs it, inside that package.

### Phase 1: niwa's two commands and their guard

- `core/internal/niwarun`: validated types, `Make`, `Retry`, line reader,
  process group, Linux parent-death signal on a locked thread, limits.
- `core/tools/readonlycheck`: the allowed command shapes list, with the two
  new shapes, and its planted `workspace destroy` self-test, so the new
  process-starting code is guarded from its first commit.
- `core/internal/refusal`: make, retry and clone-reason tables.
- `core/internal/fsread`: `IsDir`.
- Tests with fake niwa: argument lists, cwd, a cut stream, a long line, a
  limit passing, the group ended on cancel.

### Phase 2: the run and its records

- `core/internal/makes`: run slot, line handling, record writes, the
  ended-without-a-result rule, recovery, re-parsing on read, limits, retry
  rules, dismiss, `last`.
- `core/internal/appdata`: atomic replace, if Phase 0 found none.
- Tests: every record transition, recovery of a running record, an
  unreadable or oversized record, a read-only data directory, a refusal
  before any progress line leaving no lines on disk.

### Phase 3: routes

- `core/internal/api`: the four `/api/makes` routes, id and body checks,
  the not-finished fields on `/api/workspaces`, the default parent.
- `core/cmd/bunki-core`: wiring, recovery before serving, schema generation
  for the new documents.
- Tests: guard checks on each route, the one-run rule under concurrent
  requests, tasks still starting during a make.

### Phase 4: the run-time guards

- The sentinel and the strace test learn the two shapes, each with a
  planted-violation self-test.

### Phase 5: the page

- `ui/src`: `MakeForm` (fields, checks, default folder), `MakeView` (steps,
  repositories, Retry, "Go on without them", dismiss with confirmation), the
  workspace choice's "Not finished" mark and note, the 1-second poll, and
  `last` for the refusal and the return to the new-task box.
- Tests for each PRD criterion the page decides.

### Phase 6: end to end

- The end-to-end test drives a make, a retry and a restart against fake
  niwa, with recorded v0.49.0 streams and a stream in the niwa#805 order.
- The walks in the PRD, with niwa v0.49.0, once tsukumogami/bunki#10 is
  fixed.

## Security Considerations

**Who can start a make.** Starting a make clones repositories onto the
person's disk, so it is an acting route like starting a task. All three
changing routes need the start-and-talk credential, the exact Origin and
same-origin fetch metadata, and the read route needs the credential. Another
page in the browser, a DNS-rebinding page and another local user are kept
out by the same checks that guard starting a task. What is new is the reach
of one request: a make can run for an hour and has niwa write into a folder
the request names, outside bunki's data directory. bunki itself still
writes only under its data directory, and the sentinel still fails on any
other write bunki makes; the clone writes are niwa's, in the folder the
person chose.

**What reaches niwa.** The name, folder and repository lines come from the
person's own page, but they become arguments to a program. Each is a
validated type: no value starts with `-`, none holds a control character, the
folder is absolute, and the name follows niwa's rule, so none can be read as
a flag. The same parse runs on everything read back from a record, every
`{id}` is 16 lowercase hex characters before it names a file, and a retry's
repository must be one the record lists. Request bodies, repository counts,
record sizes and the number of records read are bounded, so one oversized
record can't hold up start-up. niwa itself refuses addresses that could make
git run a command (helper transports, leading dashes) and `http` or `https`
addresses carrying a password, user information or a query string, before
any clone. It accepts local paths and `file://` addresses, which clone from
the person's own disk. Repository setup scripts stay off, as niwa's make
sets them.

**What bunki keeps.** The record is written before niwa starts but gets the
repository lines only once niwa prints its first progress line, so a make
niwa refuses up front, a pasted `https` token included, never puts them on
disk. Lines niwa accepts are kept for the record's life. A secret in a shape
niwa doesn't check (an SSH user name, a token in a path) would be kept with
them. Records are owner-only files in the owner-only data directory, never
logged, and the page shows them only behind the credential.

**What bunki shows.** niwa's `detail` fields are shown as text, never as
HTML; the page's CSP from the start-and-talk design stays.

**What bunki runs.** Two more niwa command shapes, each fixed, each enforced
by `readonlycheck` and the strace test with a self-test. The process group
ends niwa when the run is cancelled, and on Linux the parent-death signal
ends it when the core dies; niwa's own git children are in their own
sessions and can outlive it on both platforms.

### Residual risks

- A secret in a repository address that niwa accepts stays in the record
  until the workspace finishes or the record is dismissed, and so can one in
  niwa's failure `detail` text, which niwa doesn't promise is free of
  addresses.
- On macOS, a hard-killed core can leave niwa finishing a make nobody
  watches. Its result is lost; the record says cut off, and a retry asks
  niwa for the truth.
- Clones niwa started can finish after niwa ends, on both platforms, and
  one still writing can race a later retry of the same repository; niwa
  answers that retry with `repo-path-occupied` or `repo-cloned`, and the
  page shows its sentence.
- A dismissed or lost record leaves a half-made workspace that niwa lists
  as `ok`, and the new-task box can then choose it like any other; a task
  started there gets niwa's own refusal or a partial checkout. Dismiss says
  so before it acts.

## Consequences

### Positive

- The page shows a make as it happens without a new transport.
- A make bunki didn't see finish can't be shown as ready, because the record
  is written before niwa starts and cleared only on niwa's own result.
- No second mechanism: one new package, three tables in an existing one, and
  one helper in another.

### Negative

- A 1-second poll while a make runs is five times the usual rate.
- A cut-off make can't be continued from the page on niwa v0.49.0; the page
  can only say so.
- The record and niwa's registry can disagree: a dismissed record makes a
  half-made workspace look like any other.
- bunki can't make a workspace until the start-and-talk feature lands.

### Mitigations

- The fast poll runs only while a run is live and answers a small document.
- The not-finished view names the folder and says it has to be removed with
  niwa; the PRD lists a niwa change that would let a retry continue a
  cut-off make as follow-up work for niwa, not bunki.
- Dismiss asks first and says what it does.
- The implementation phases are written against the start-and-talk
  packages' interfaces, so they start the day that feature merges.
