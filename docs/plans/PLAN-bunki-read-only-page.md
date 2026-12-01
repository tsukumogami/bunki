---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-read-only-page.md
milestone: "bunki read-only page"
step_count: 5
---

# PLAN: bunki read-only page

## Status

Active

## Scope Summary

This plan builds what the design specifies: `bunki-core`, a Go binary that serves
an embedded React page and two versioned JSON documents, a task list and a
conversation, on a guarded loopback port, polled by the page every 5 seconds. It
also builds the read-only guarantee the build enforces (lint bans, an AST test, a
dependency allowlist and a sentinel-home run, each shown failing on purpose), the
CI jobs that run it all beside the existing `skeleton` job, and a release
configuration for Linux and macOS.

Everything lands in one pull request. Steps 1 to 3 are written out in full; steps 4
and 5 are one line each until the steps before them are done.

## Decomposition Strategy

Walking skeleton. Step 1 runs the whole path once: the built `bunki-core`, started
with a fake `niwa` first on `PATH` and a fixture harness home, serves the page; the
page lists the one task the fake listing reports and, once it's selected, shows that
task's request read from its record. That crosses the embedded page, the guarded
API, the `niwa` runner, the shaping function, the read-only file reader and the
harness record on one input.

The read-only guard lands complete in step 1, all four layers, so every later
package is written under the bans from its first commit. The skeleton already
serves both endpoints, so the sentinel-home run lands with the other three layers
and the whole guard sits in one step's acceptance criteria. Later steps thicken one behaviour each: the task list in every `niwa`
case, full conversation turns, refresh without losing the reader's place, and a
tagged release.

## Steps

### Step 1: bunki-core lists a niwa task and shows its request in the browser, under the read-only guard

**Goal**: Starting the built `bunki-core` binary with a fake `niwa` first on `PATH` and a fixture harness home, a browser opening the printed address sees the one task the fake listing reports and, after selecting it, that task's request read from its record. The path crosses the embedded page, the guarded loopback API, the `niwa` runner, the shaping function, the read-only file reader and the harness record. Every layer of the read-only guard lands in this step, each shown failing on purpose, so every later step is written under it.

**Acceptance Criteria**:

- [ ] Starting `bunki-core --port <free port>` prints `http://127.0.0.1:<port>/`, then a line saying any local user can read the page and it shouldn't be run on a shared machine; `GET /` at that address returns the page.
- [ ] Starting it on a port another process holds exits non-zero with a message naming that port, and connecting to the machine's non-loopback address on the listening port is refused.
- [ ] A request whose Host isn't exactly `127.0.0.1:<port>` gets 403; an `/api/` request whose Origin isn't `http://127.0.0.1:<port>` gets 403; an `/api/` request with `Sec-Fetch-Site: cross-site` gets 403; an `/api/` request with no Origin, or the core's own, gets 200; a POST to any route gets 405.
- [ ] Every response carries `Content-Security-Policy: default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'`, `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`; API responses also carry `Cache-Control: no-store`; no response sets a cookie or any CORS header.
- [ ] With two conversation requests held in flight, a third gets 503 at once; with one `niwa` run held in flight, a request needing another gets 503 at once.
- [ ] With a fake `niwa` that prints a `niwa.session.list/v1` document holding one Claude session, `GET /api/tasks` returns a `bunki.task-list/v1` document with `mode` `listing` and one task named by that session's name.
- [ ] `GET /api/tasks/<that task's id>/conversation` returns a `bunki.conversation/v1` document with status `ok` whose first item is a `prompt` with `request: true` holding the fixture record's first person prompt; an id not in the current list gets 404.
- [ ] In a browser, the page shows the task in the left-hand region; selecting it shows the task's name in the conversation header and its request below, rendered as text.
- [ ] Lint guard: golangci-lint (`forbidigo` and `depguard`) fails on a fixture package that calls `os.Create`, `os.WriteFile`, `os.OpenFile` with `O_WRONLY`, `O_RDWR`, `O_CREATE` or `O_APPEND`, `os.Remove`, `os.Rename`, `os.Mkdir`, `os.Chmod`, `os.Link`, `os.Symlink`, `os.Truncate`, `os.Setenv`, `os.StartProcess`, `syscall.Exec` and `exec.Command("sh")`, reporting each of those calls, and passes on every non-test package under `core/cmd` and `core/internal`.
- [ ] Network guard: the same lint rules ban outbound network clients in every package (`net.Dial`, a `net.Dialer` and its `DialContext`, `http.Get`, `http.Post`, an `http.Client`, `Client.Do` and `http.DefaultClient`); the fixture plants each and the lint run reports each, while the `niwa` runner's `os/exec` stays allowed by package name.
- [ ] AST guard: `readonlycheck --self-test` plants a write call, an `os.OpenFile` with write flags, a non-literal program name in the `niwa` runner, an `os/exec` import outside the runner, a `//nolint` and an `import "C"`, and exits 0 only when it reports every planted violation; `readonlycheck` on the real tree exits 0.
- [ ] Dependency guard: the allowlist check fails on a planted module outside the list and on a `core/tools` package in the `bunki-core` binary's `go list -deps` output, and passes on the real binary.
- [ ] Sentinel-home guard: the built binary runs with `HOME` and `CLAUDE_CONFIG_DIR` pointing at fixture directories and serves one task-list read and three conversation reads; a listing of path, size, modification time and content hash of every file under those directories and the fixture workspace roots is identical before and after. A deliberately writing test build run through the same check makes it fail, naming the file it wrote.
- [ ] With a fake `niwa` that logs its calls and the core's process launches recorded, the only program the core starts is that `niwa`, with arguments `sessions --json` and an environment holding only `PATH`, `HOME`, `LANG`, `LC_*`, `XDG_CONFIG_HOME`, `XDG_STATE_HOME` and `XDG_DATA_HOME`.
- [ ] On a pull request the `skeleton` job runs unchanged beside two new jobs: `ui` (install from the lockfile with scripts disabled, type check, lint, unit tests, build) and `core` (format, vet, lint with the read-only rules, `readonlycheck` and its self-test, the allowlist and its planted failures, govulncheck, `go test -race` on Ubuntu and macOS, the end-to-end test and the sentinel-home run against a binary embedding the `ui` job's page). Each guard's failing-on-purpose run is a step whose failure fails the job.
- [ ] bunki's `CLAUDE.md` lists the build and test commands, and they are the same commands the `ui` and `core` jobs run.

**Check**: In the pull request's CI, the `core` job's end-to-end step starts the built binary with the fake `niwa` and the fixture home, fetches `/`, `/api/tasks` and the task's conversation, and prints the task name and the request text it found; the sentinel-home step reports no change for the real binary and names the written file for the writing build; the lint fixture, `readonlycheck --self-test` and allowlist self-test steps each print every planted violation as caught. A person with the fake `niwa` first on `PATH` can run `bunki-core --port 7471`, open `http://127.0.0.1:7471/`, select the task and read its request.

**Dependencies**: None

**Files**: `go.mod`, `core/cmd/bunki-core/`, `core/internal/api/`, `core/internal/fsread/`, `core/internal/niwarun/`, `core/internal/tasks/`, `core/internal/tasks/listing/`, `core/internal/transcript/`, `core/internal/pagedata/`, `core/internal/lintfixture/`, `core/tools/readonlycheck/`, `core/tools/lintfixture/`, `core/tools/sentinel/`, `core/tools/fixture/`, `core/tools/fakeniwa/`, `.golangci.yml`, `ui/`, `testdata/`, `.github/workflows/`, `.github/dependabot.yml`, `CLAUDE.md`, `README.md`

### Step 2: the task list shows the right tasks in every niwa case, with or without niwa's listing

**Goal**: The task list shows exactly the developer's tasks whether or not the installed `niwa` offers its session listing: one entry per task, named and ordered the same way from either source, limited to the roots the developer named, and with every failure named in the list region instead of an empty list.

**Acceptance Criteria**:

- [ ] With three sessions recorded across two registered workspaces, the list shows three entries ordered newest first; two sessions with the same creation time are ordered by session id ascending, and a session with no creation time is listed last.
- [ ] A session with a display name shows it; one without shows its instance name; one without either shows the first 8 characters of its session id.
- [ ] Two sessions sharing a dispatch id show as one entry using the more recently created one, and a task whose session id changes between two refreshes while its dispatch id stays the same keeps the same task id and stays selected.
- [ ] Started with `--workspace-root` naming one root, only that workspace's sessions are listed; naming two roots, both are; naming a root that doesn't exist, the list region names that root as unreadable.
- [ ] With a fake `niwa` that has no session listing (as v0.45.0) and roots named, the list region says "Reading niwa's session records directly." and shows the same entries the listing produced for the same roots; with no roots named, it names the `--workspace-root` option and shows no entries.
- [ ] With `niwa` absent from `PATH`, the list region names the `niwa` command and the error; with a fake `niwa` that prints a refusal and exits 1, it shows the refusal's message; with one of two workspaces unreadable, the other's sessions still show beside a message naming the unreadable root; with both unreadable, it names both.
- [ ] With a fake `niwa` that returns no sessions, the list region says "No tasks yet."
- [ ] Session ids and dispatch ids must be plain tokens (only letters, digits, `.`, `_` and `-`, and never `..`), and instance paths and workspace roots must be absolute. A table test feeds the shaping function, from both the listing and the record files, ids holding `..`, `/`, `\`, a space, `;`, `$`, a newline, a NUL, a non-ASCII letter and the empty string, and instance paths that are relative, `.`-led or empty; each comes back as a problem entry naming the session and the rule, never a task, and a valid session beside them still shows. `niwa` output over 32 MB shows as a failed listing.
- [ ] The task-list response for every fixture validates against the committed `schema/bunki.task-list.v1.json`, a response missing a required field fails validation, and the `core` job fails when the schema regenerated from the core's response types differs from the committed file.
- [ ] On the CI runner, a task-list request over 100 session records answers in under 1 second, median of 5.

**Check**: In the pull request's CI, the `core` job runs the task-list fixture tests (listing, v0.45.0 fake, refusal, absent `niwa`, unreadable and missing roots, empty listing, shared dispatch ids) and prints each case's list entries and messages, runs the schema regenerate-and-compare step with no difference, and prints the 100-session benchmark's median under 1 second. A person can run `bunki-core --workspace-root <fixture root>` with the v0.45.0 fake `niwa` first on `PATH` and see "Reading niwa's session records directly." above that root's tasks.

**Dependencies**: Step 1

**Files**: `core/internal/tasks/`, `core/internal/tasks/listing/`, `core/internal/tasks/records/`, `core/internal/pagedata/`, `core/tools/schemagen/`, `core/tools/fakeniwa/`, `schema/bunki.task-list.v1.json`, `testdata/niwa/`, `ui/src/`, `.github/workflows/ci.yml`, `CLAUDE.md` (when a CI command changes)

### Step 3: the conversation shows every prompt, one line per tool burst and each turn's closing message

**Goal**: Selecting a task shows its whole conversation read from the harness record: every prompt a person typed or queued, one line per burst of tool calls, and each turn's closing message, with harness bookkeeping left out. The reader stays inside the read-only guard: it opens only the one record, only through `core/internal/fsread`, and refuses any record that isn't a regular file under `<harness home>/projects/`, returning an unreadable status instead of content.

**Acceptance Criteria**:

- [ ] For a fixture record holding two turns, `GET /api/tasks/<id>/conversation` returns status `ok` and, in order: each turn's `prompt` item (the first with `request: true`, each with its line's time); one `burst` item per run of consecutive tool calls, carrying the call count and the tool names in first-use order; and the turn's `closing` item holding the assistant's last text, with its line's time. Text followed by more tool calls in the same turn is not a closing message; a turn that ends with no text after its last burst gets a `no_closing` item.
- [ ] Events before the first prompt form a turn with no prompt, and its `no_closing` item, if any, has the id `start:no-closing`. Every other item's id is stable across two reads of the same record: a prompt's or closing's line `uuid`, a burst's first tool line `uuid`, and a `no_closing` item's prompt id with `:no-closing` appended.
- [ ] Lines the harness writes itself produce no item. That covers system lines, lines marked `isSidechain`, `isMeta` or `isCompactSummary`, `user` lines holding only `tool_result` blocks, `thinking` blocks, and, on lines with no `origin`, strings that start with `<task-notification`, `<command-name`, `<command-message`, `<local-command-` or `<system-reminder`, or with the interruption marker. A `user` line whose `origin.kind` isn't `human` is not a prompt either. A fixture holding each kind shows only the person's prompts, bursts and closings. A line that isn't valid JSON is skipped, and a last line with no newline is held back.
- [ ] A task whose record doesn't exist, or whose record's first conversation line carries another session's id, returns status `nothing_recorded`, and the page says "Nothing recorded yet."; a task whose agent isn't `claude` returns `other_agent` without opening any file, and the page says the conversation can't be shown for that agent.
- [ ] Each of the following returns status `unreadable`, with an error naming the record and no items, and each has its own test: a record path that resolves outside `<harness home>/projects/` through a symlinked directory; one that escapes through `..` segments in the instance path or the home; a record file that is itself a symlink, even one pointing inside `projects/`, refused by a no-follow check on the unresolved path before any resolving; and a record that is a FIFO or another non-regular file. The FIFO case returns within 1 second without blocking.
- [ ] A line over 16 MB is skipped and the items around it still show; reading stops at 256 MB. A 20 MB fixture record, generated at test time, is read and shaped in under 2 seconds on the CI runner, median of 5.
- [ ] Every conversation response for the fixtures validates against a committed `schema/bunki.conversation.v1.json`, generated from the `pagedata` types by `core/tools/schemagen` and checked by its `-check` step in the `core` job, as the task-list schema is; a response missing a required field fails validation.
- [ ] In the browser, the conversation region shows prompts and closings as text and each burst as one line naming its call count and tools; nothing from a record is rendered as HTML.

**Check**: In the pull request's CI, the `core` job runs the conversation fixture tests (two-turn record, turn before the first prompt, bookkeeping lines, missing record, another session's record, other agent, symlinked directory, `..` escape, symlinked record, FIFO, oversized line) and prints each case's items or status, runs the regenerate-and-compare step for both schemas with no difference, and prints the 20 MB median under 2 seconds. A person running `bunki-core` with the fake `niwa` and the fixture harness home can select the fixture task and read its prompts, bursts and closings.

**Dependencies**: Step 2

**Files**: `core/internal/transcript/`, `core/internal/fsread/`, `core/internal/pagedata/`, `core/internal/api/`, `core/tools/schemagen/`, `core/tools/fixture/`, `schema/bunki.conversation.v1.json`, `testdata/harness/`, `ui/src/`, `ui/test/`, `.github/workflows/ci.yml`, `CLAUDE.md` (when a CI command changes)

### Step 4: the page refreshes on its own and on request without losing the reader's place

The page refreshes every 5 seconds and on the refresh control, keeps the selected task and scroll position, says "bunki isn't responding." when the core is gone, and leaves the right-hand region empty.

### Step 5: a version tag publishes bunki-core for Linux and macOS

Pushing a version tag publishes bunki-core binaries for Linux and macOS on amd64 and arm64 with checksums and a build provenance attestation.

## Implementation Sequence

Step 1 comes first. Steps 2 and 3 each need only the skeleton, but they run one
after the other in this pull request, step 3 after step 2. Step 4 follows step 3, since refresh has to keep a full conversation's
scroll position, and step 5 comes last.
