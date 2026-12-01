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

Everything lands in one pull request. All five steps are written out in full.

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

**Goal**: The page refreshes the task list and the selected task's conversation every 5 seconds and when the refresh control is used, keeps the selected task (by its identity) and the conversation region's scroll offset across every refresh, shows new conversation items below the ones already shown, says "bunki isn't responding." while the core doesn't answer, and leaves the right-hand region empty. Step 1 already polls both resources every 5 seconds from `ui/src/App.tsx`; this step adds the control, one shared refresh path the timer and the control both call, the failure line, and the tests that pin the reader's place. The core needs no change: both endpoints already re-read on every request.

**Acceptance Criteria**:

- [ ] The page has one refresh control, a `<button>` with an accessible name of "Refresh". Activating it fetches `/api/tasks` and, when a task is selected, `/api/tasks/<id>/conversation` at once, without waiting for the next 5-second tick. The timer and the control go through one refresh function, and a refresh started while another is in flight doesn't start a second pair of fetches.
- [ ] With fake timers, a task added to the mocked `/api/tasks` response appears in the list after advancing 5 seconds with no action, and right after the control is used; an item added to the mocked conversation response appears the same way.
- [ ] When either fetch fails (a network error, a non-2xx status, the 503 the core sends when busy, or a body that isn't JSON), the page keeps the list and conversation it shows and adds the line "bunki isn't responding." exactly once; the next refresh that gets both answers removes the line. A test covers each failure kind and the recovery.
- [ ] A refresh keeps the selected task selected by its identity, including when the list's order changes and when the task's session id changes while its dispatch id stays the same. When the selected task drops out of the list, the selection and the conversation region stay as they were until the person selects another task, and the page doesn't crash.
- [ ] A refresh never moves the conversation region's reading position: in a test that sets the region's `scrollTop` and then refreshes with and without new items, `scrollTop` is unchanged, the existing rows are the same DOM nodes (items keyed by id), and new items come after the old ones. A refresh that returns a `closing` item where a `no_closing` item stood replaces that one row in place.
- [ ] Switching to another task resets the conversation region to that task's conversation from the top; a response for the previously selected task that arrives after the switch is dropped, never shown under the new task.
- [ ] The right-hand region still renders empty, with no control or placeholder text.
- [ ] Nothing from a response is rendered as HTML after a refresh; the escaping test from step 3 also runs through a refresh.

**Check**: In the pull request's CI, the `ui` job runs the page tests for the 5-second refresh, the control, each failure kind and the recovery, the selection held by identity, the scroll offset held with and without new items, the stale response dropped after a switch, and the empty right-hand region, all with fake timers and a mocked `fetch`. A person running `bunki-core` with the fake `niwa` and the fixture harness home sees a task appended to the fake listing and a line appended to its record appear within 7 seconds, keeps their place while reading, and sees "bunki isn't responding." after stopping the core, gone again once it's back.

**Dependencies**: Step 3

**Files**: `ui/src/App.tsx`, `ui/src/api.ts`, `ui/src/Conversation.tsx`, `ui/src/TaskList.tsx`, `ui/src/styles.css`, `ui/test/`, `.github/workflows/ci.yml` and `CLAUDE.md` (only if a CI command changes)

### Step 5: a version tag publishes bunki-core for Linux and macOS

**Goal**: Pushing a version tag (`v*`) publishes bunki-core binaries for Linux and macOS on amd64 and arm64, each with the page embedded, plus a checksums file and a build provenance attestation. The release configuration is copied from niwa's and trimmed to bunki-core. Steps 1 to 4 left a binary that serves the page only when built with the `embedui` tag after `ui/dist` exists, so the release builds the page first and passes that tag. Code signing is out of scope; it comes with the desktop shell's packaging.

This step also carries one fix to step 4's refresh, found in its review after its work closed: a core that accepts a request and never answers leaves the refresh in flight for good, so the page never says "bunki isn't responding." and every later refresh is skipped. It is the one page change in this step.

**Acceptance Criteria**:

- [ ] `.goreleaser.yaml` builds `./core/cmd/bunki-core` with `CGO_ENABLED=0` and `-tags embedui` for `linux` and `darwin` on `amd64` and `arm64` (four binaries, no Windows), names the archives by OS and architecture, and writes a checksums file covering every archive. A before-hook or the workflow builds `ui/dist` from the committed lockfile (`npm ci --ignore-scripts`, `npm run build` in `ui/`) before the Go build.
- [ ] `.github/workflows/release.yml` runs only on a pushed tag matching `v*`, never on pull requests or branch pushes. It sets up Node 22 and the Go version from `go.mod`, runs goreleaser, and publishes the archives and checksums to the tag's GitHub release.
- [ ] The workflow produces a build provenance attestation for the published archives with `actions/attest-build-provenance`, granting only the permissions that needs (`contents: write`, `id-token: write`, `attestations: write`) to the release job and nothing broader at the workflow level. Every third-party action is pinned to a full commit SHA.
- [ ] The released binary is the read-only one: the workflow builds from the tagged commit with no build flags beyond those in `.goreleaser.yaml`, and the configuration has no build that skips `embedui`.
- [ ] A CI job on every pull request runs `goreleaser check` and a snapshot build (`goreleaser release --snapshot --clean`) with read-only permissions, so a broken configuration fails before a tag is pushed; bunki's `CLAUDE.md` build-and-test commands gain the same commands.
- [ ] The skeleton job's required-file list includes `.goreleaser.yaml` and `.github/workflows/release.yml`, and actionlint passes on the new workflow.
- [ ] Each fetch the page makes is aborted after a fixed timeout shorter than the 5-second refresh (about 4 seconds), with an `AbortController` and a timer cleared once the fetch settles. An aborted fetch counts as a failed one: it ends the refresh in flight, the page keeps what it shows and adds "bunki isn't responding." once, and the next refresh runs. A test with fake timers and a fetch that never resolves shows the line after the timeout and then sees the next refresh fetch again.

**Check**: In the pull request's CI, the skeleton job finds both new files, actionlint accepts the release workflow, the snapshot job passes `goreleaser check` and builds the four embedded binaries and the checksums file, and the `ui` job runs the hung-fetch test. After merge, outside this pull request, pushing a test tag publishes a release with four archives, a checksums file whose sums match them, and an attestation that `gh attestation verify` accepts for each archive; a downloaded binary serves the page on 127.0.0.1.

**Dependencies**: Step 4

**Files**: `.goreleaser.yaml`, `.github/workflows/release.yml`, `.github/workflows/ci.yml` (skeleton list and the snapshot job), `CLAUDE.md`, `ui/src/api.ts`, `ui/test/`

## Implementation Sequence

Step 1 comes first. Steps 2 and 3 each need only the skeleton, but they run one
after the other in this pull request, step 3 after step 2. Step 4 follows step 3, since refresh has to keep a full conversation's
scroll position, and step 5 comes last.
