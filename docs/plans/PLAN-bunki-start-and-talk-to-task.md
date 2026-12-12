---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-start-and-talk-to-task.md
milestone: "bunki start and talk to a task"
step_count: 6
---

# PLAN: bunki start and talk to a task

## Status

Active

## Scope Summary

Lets a person start niwa tasks and talk to them from bunki's page: typed dispatch and retask, marks from the harness's per-process status, held messages delivered by a loop, a per-start credential on every data request, and one seam for the data directory and the tool search path. The whole plan lands as one pull request. The evidence walks on Linux also need the task list to accept niwa instance names that contain `+`, tracked in tsukumogami/bunki#10, which this plan doesn't fix. Where bunki keeps its files and how an app opened from the launcher finds niwa follow the unsigned desktop package feature's design; until then the seam reads a required `--data-dir` flag and the inherited search path.

## Decomposition Strategy

Walking skeleton. Step 1 sends one message from the page to a task listed by a fake niwa: the page trades the start code for the credential, the core checks the credential and the exact Origin, runs `niwa retask` through a typed function found on the seam's search path, and the build guards accept their first named exception. That crosses every new integration on one real input. Step 2 adds starting a task on the same path, and the later steps thicken it: the marks, held messages, the refusal and failure surfaces, and the end-to-end guarantees on Linux and macOS.

## Steps

### Step 1: Send a message to a task from the page

**Goal**: A person opens the link bunki printed, selects a task, types a message and sends it; the core checks the credential and origin, runs `niwa retask --json -- <target> <text>` from the task's workspace root, and the page shows the message as delivered. The step crosses page to core (code exchange, credential header, exact Origin), core to niwa (the first state-changing command, found through the tool search path seam), and the build guards' first named exception, and it runs on a fake niwa that lists one task.

**Acceptance Criteria**:

- [ ] bunki-core refuses to start without `--data-dir`, and with it creates the directory owner-only (mode 0700) and prints one line of the form `http://127.0.0.1:<port>/#<code>`; the old line warning that any local user can read the page is gone.
- [ ] Opening the printed link shows the task list with no manual step: the page strips the `#<code>` from the address bar, exchanges it once, and lists the fake niwa's task. Reloading the page and opening a second tab on the bare address both still work in the same browser, using the stored credential.
- [ ] Selecting the task, typing "heron" and pressing Send makes the fake niwa record exactly one call, `retask --json -- <target> heron`, run from the task's workspace root, and the page shows "heron" as sent with no error.
- [ ] A second `POST /api/session` with the already-used code answers 403 with reason `link-used`, and a request with an unknown code gets the same answer.
- [ ] A curl `GET /api/tasks` with no credential header, or with a wrong one, answers 403 with reason `credential-refused`; with the right header and no Origin it answers 200. This replaces the read-only page's "no Origin gets 200" expectation for unauthenticated reads.
- [ ] A curl `POST /api/tasks/{id}/messages` with the right credential but no Origin, an Origin of a sibling port (`http://127.0.0.1:<other>`), or `Origin: null` answers 403, and the fake niwa records no call. The same request with `Sec-Fetch-Site: same-site` also answers 403.
- [ ] Every answer from every route, including `GET /` and 403s, carries `Content-Security-Policy: default-src 'self'; frame-ancestors 'none'`, `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`.
- [ ] When the fake niwa refuses the retask with reason `unknown-target`, the page keeps the typed text in the box and shows the fixed sentence for that reason with niwa's `detail` as plain text; a reason word the table doesn't know shows "niwa refused this request (reason: `<word>`)."
- [ ] With the tool search path containing a relative entry (`bin`) and an empty entry, bunki-core still finds the fake niwa on an absolute entry and never runs a `niwa` found relative to its working directory; a planted `./niwa` in the working directory is not started.
- [ ] The build's guards pass on the real code and each fails on its planted violation: lint rejects a file write outside the data-directory package, `readonlycheck` rejects a `niwarun` call whose arguments aren't built from constants and validated values, and the strace test accepts the `retask --json -- <target> <text>` shape and fails on any other niwa subcommand that was not added to its allow-list.

**Check**: Run `go test ./core/cmd/bunki-core -run TestSendMessage`. The test builds the fake niwa with one listed task, starts `bunki-core --data-dir <temp dir>` with the fake niwa's directory first on an absolute PATH, reads the printed `http://127.0.0.1:<port>/#<code>` link, and makes the page's requests from it: the code exchange, the task list with the credential, and a send of "heron". It passes when the fake niwa's call log holds exactly `retask --json -- <target> heron` with the task's workspace root as the working directory, the conversation answer shows "heron" as sent, and the same start answers 403 with no credential, 403 with a sibling-port Origin, and 403 `link-used` when the code is replayed. Then run the repository's lint, `readonlycheck` and strace checks as CI runs them, and see all pass and each planted-violation self-test fail as intended; `npm test` in `ui` covers the page stripping the fragment and sending the header.

**Dependencies**: None

**Files**: `core/cmd/bunki-core/main.go`, `core/cmd/bunki-core/e2e_test.go`, `core/internal/appenv`, `core/internal/appdata`, `core/internal/niwarun`, `core/internal/guard`, `core/internal/refusal`, `core/internal/api`, `core/tools/fakeniwa`, `core/tools/readonlycheck`, `.golangci.yml`, `ui/src/api.ts`

### Step 2: Start a task from the page

**Goal**: The new-task box lists the workspaces niwa reports and the ways to run a task, and starting one dispatches it from the chosen workspace folder with the right prompt. bunki also checks niwa's version when it starts and says so plainly when niwa is missing or too old.

**Acceptance Criteria**:

- [ ] The new-task box lists each workspace niwa reports in state `ok`, one row per folder even when niwa reports the same folder twice. Workspaces in any other state don't appear.
- [ ] When niwa reports no workspace in state `ok`, the box shows "niwa has no workspace on this machine yet." and offers nothing to start.
- [ ] The run-as list shows "Plain request" first, then the shirabe skills as `shirabe:<name>` in alphabetical order, read from the harness's installed-plugins record. With a user-scope shirabe entry, its skills are listed. With only other scopes, the entry with the highest version is used.
- [ ] With no installed-plugins record, no shirabe entry, or an unreadable skills directory, the run-as list shows "Plain request" only and the page still works.
- [ ] Starting a task with a workspace, "Plain request" and the sentence "fix the login redirect" runs one `niwa dispatch --detach --json --interactive --keep-alive=false --environment -` from that workspace folder, and the prompt is exactly the sentence.
- [ ] Starting with `shirabe:work-on` and the same sentence runs one dispatch whose prompt's first line is `/shirabe:work-on fix the login redirect`, with `--skill shirabe:work-on`. For a multi-line sentence, the first line follows the slash command and the remaining lines follow unchanged.
- [ ] A name the person gives is passed as `--name`. With no name given, no `--name` is passed.
- [ ] niwa's standard input for the dispatch is `{"path": [...]}` holding the same search path bunki resolved at start.
- [ ] A workspace that isn't in niwa's latest answer is refused, and no dispatch runs.
- [ ] While a dispatch is running, the box shows "Starting…" and its fields are locked. A second start during that time is refused with "bunki is already starting a task."
- [ ] When niwa refuses the dispatch, or its answer can't be read, the fields unlock, the text stays in the box, and the page shows the one-sentence reason with niwa's detail as plain text beneath it. A reason word bunki has no sentence for shows "niwa refused this request (reason: `<word>`)."
- [ ] A started task appears in the task list within 5 seconds, without the person doing anything.
- [ ] When bunki starts, it runs `niwa sessions --json bunki-version-probe` from `/`. A refusal whose reason isn't `usage` means niwa is v0.49.0 or later and bunki starts normally.
- [ ] When the probe's refusal reason is `usage`, the page says "bunki needs niwa v0.49.0 or later." and starting a task isn't offered.
- [ ] When niwa isn't on the search path, the page says "bunki can't find niwa." and starting a task isn't offered.

**Check**: Run the end-to-end test against the fake niwa and a fixture installed-plugins record that lists shirabe with a `work-on` skill. In the page, choose a workspace and `shirabe:work-on`, enter "fix the login redirect", and start. The fake niwa's call log must hold one dispatch call run from that workspace folder, whose prompt's first line is `/shirabe:work-on fix the login redirect` and whose standard input is `{"path": [...]}` with the search path, and the new task must show in the list within 5 seconds. Then set the fake niwa to answer `usage` to the version probe and start bunki again. The page must say "bunki needs niwa v0.49.0 or later." Last, start bunki with no niwa on the search path and see "bunki can't find niwa."

**Dependencies**: Step 1

**Files**: `core/internal/niwarun`, `core/internal/skills`, `core/internal/api`, `core/tools/fakeniwa`, `ui/src`

### Step 3: The list marks each task Working, Your turn, Not running or Unknown

**Goal**: Every task in the list, and the selected task's conversation header, carries one mark: Working, Your turn, Not running or Unknown. The mark is drawn from the harness's per-process status record, niwa's `exists` field and the kind of the transcript's last turn-bearing line. When bunki can't tell, the mark is Unknown, never Working.

**Acceptance Criteria**:

- [ ] A new `core/internal/marks` package reads, for each listed session, the live per-process record under `<harness home>/sessions/<pid>.json` whose `sessionId` matches. It takes the harness home main.go already resolves, reads through `fsread` only, keeps only `sessionId`, `status` and `waitingFor`, and skips symlinks and anything that isn't a regular file.
- [ ] With no live record, the mark is Not running when niwa answered for the session (whether `exists` is true or false), and Unknown when niwa's answer for it couldn't be read.
- [ ] A record with status `busy` or `shell` gives Working. A record with status `waiting` (a permission request or a question) gives Working and never Your turn.
- [ ] A record with status `idle` gives Your turn when the transcript's last turn-bearing line is a `system` line of subtype `turn_duration`, or when marks has seen the same process `idle` for at least 3 seconds. Otherwise it gives Working.
- [ ] An unreadable record, an unknown status, a record that doesn't match the known shape, or two live records for one session gives Unknown.
- [ ] `transcript` gains a last-turn-line-kind reader that keeps only the line's kind and subtype, never its content. marks keeps one in-memory "idle since" table (session id plus process to the time it was first seen idle), shared by every caller, so the delivery loop in step 4 can use the same marks.
- [ ] The sessions reading keeps niwa's `exists` field per session so marks can tell "niwa answered" from "niwa's answer couldn't be read".
- [ ] `GET /api/tasks` carries a `mark` per task (`working`, `your_turn`, `not_running`, `unknown`), and the schema document is regenerated (`schemagen -check` passes).
- [ ] When the latest reading of a task that was Working fails, that refresh marks it Unknown, not Working. When the session state source can't be read at all, every task is Unknown.
- [ ] The page shows each mark as a text label ("Working", "Your turn", "Not running", "Unknown") in the list and in the selected task's conversation header. Only Your turn entries carry an extra cue (a class or icon). No desktop notification is raised.
- [ ] Reading marks starts no program and writes no file. The sentinel still reports no change, readonlycheck passes, and the strace allow-list doesn't grow.

**Check**: Run `go test ./core/cmd/bunki-core -run TestMarks` against the fake niwa, with harness fixtures for six sessions: one mid-turn (`busy`), one that ended its turn (`idle` plus a `turn_duration` line), one that ended its turn while a subagent still runs (`busy` after `turn_duration`), one waiting on a permission request (`waiting`), one waiting on a question dialog (`waiting`), and one stopped (no live record). `GET /api/tasks` must mark them working, your_turn, working, working, working and not_running. A seventh fixture with an unreadable record must be unknown. Making the sessions directory unreadable on a later refresh must turn a task that was working into unknown. In ui, `npm test` must show each of the four labels and the Your turn cue on that entry alone.

**Dependencies**: Step 2

**Files**: `core/internal/marks`, `core/internal/transcript`, `core/internal/niwarun`, `core/internal/tasks`, `core/internal/api`, `core/cmd/bunki-core`, `core/tools/fixture`, `ui/src`

### Step 4: Hold a message until the turn ends and deliver it, across a restart

**Goal**: A message sent to a Working task can wait for the turn to end. The message box offers "Interrupt and send" and "Send when the turn ends" (the default) while the task is marked Working. A busy answer to a plain send becomes a held message rather than a failure. bunki keeps one held message per task as an owner-only file under `<data dir>/held/`, written through `appdata`, and a delivery loop in bunki-core retasks it when the task's mark allows. A held message survives a bunki restart, can be withdrawn or appended to, and comes back to the message box when niwa refuses it.

**Acceptance Criteria**:

- [ ] `POST /api/tasks/{id}/messages` accepts `mode` `now`, `interrupt` and `hold`; any other mode is refused as a bad request. `interrupt` runs one `niwa retask --json --interrupt` for the task; `hold` runs no niwa command and answers `held`.
- [ ] A `now` send that niwa answers `busy` stores a held message and answers `held`; the page says the message is held because the task is still working, and doesn't show it as a failure.
- [ ] A held message is one file `<data dir>/held/<task id>.json` (mode 0600, directory 0700) with the fields of the design's held-file layout, written atomically (temporary file, fsync, rename). Every read-modify-write of a task's file holds that task's mutex for the file write only, never across a niwa call.
- [ ] Holding a second message while one is held appends the new text after a blank line; text added while an attempt is in flight goes into `pending` and is kept: it becomes the held text after a delivery, and is appended after any other answer.
- [ ] `DELETE /api/tasks/{id}/held` on a waiting message removes the file and answers its text; on a returned message it does the same; on a delivered notice it clears the notice. No niwa command runs.
- [ ] `GET /api/tasks` carries each task's `held` (state `waiting`, `sending`, `delivered` with declined calls, or `returned` with reason, sentence and detail), absent when none. A held message whose task is no longer listed keeps its file and stays shown under the task's last known name.
- [ ] Every second, for each held file in `waiting`, the loop computes the task's mark through the same `marks.Marker` the task list uses (built once in `newServer` and shared, not built a second time), with the task's niwa `exists` set. It writes `sending` and runs one retask when the mark is Your turn or Not running and at least 5 seconds have passed since the last attempt, or when 10 seconds have passed whatever the mark; never more than once every 5 seconds per task.
- [ ] Delivered sets `delivered` with niwa's declined calls; `busy` sets `waiting`; any other refusal sets `returned` with the reason and detail; an unreadable answer or a timeout sets `returned` with reason `unreadable` and is not retried.
- [ ] At start, a file left in `sending` becomes `returned` with reason `unreadable`. A file bunki can't read, or whose `session_id` or `target` isn't a plain token or whose `workspace` isn't a root niwa lists, is left byte-for-byte as it was, and the page says "bunki couldn't read its held messages."
- [ ] The page shows a held message below the conversation's last item, marked as waiting to be sent, with a withdraw control that puts the text back in the message box; a returned message shows its refusal sentence with the text back in the box.
- [ ] Writes stay confined: everything bunki writes goes through `appdata`, and readonlycheck, golangci and the sentinel stay green; the data directory holds `lock` and `held/` and nothing else.

**Check**: Run the end-to-end test against the fake niwa with one fixture task whose process record is `busy`. Send "please continue" with "Send when the turn ends": the answer is `held`, `GET /api/tasks` shows the task's held state `waiting`, and the fake niwa logged no retask. Hold "and add tests" too: the held file's text is both lines separated by a blank line. Stop bunki-core and start it again on the same data directory: the held message is still `waiting`. Flip the process record to `idle` with a last transcript line of `system`/`turn_duration`: within 15 seconds the fake niwa logs exactly one retask whose prompt is the combined text, and the task's held state is `delivered`. Then plant a held file in `sending` and restart: it reads `returned` with reason `unreadable`, and no retask runs for it. Last, plant an unreadable held file and restart: its bytes are unchanged and the page shows "bunki couldn't read its held messages."

**Dependencies**: Step 3

**Files**: `core/internal/held`, `core/internal/api`, `core/internal/marks`, `core/cmd/bunki-core`, `core/tools/fixture`, `core/tools/fakeniwa`, `ui/src`

### Step 5: Refusals, declined calls and lost connections read as sentences

**Goal**: Every way a start or a send can fail reads as a sentence the person can act on, and the page never acts on a connection it has lost. Most of the pieces exist after steps 1-4: `core/internal/refusal` maps each niwa v0.49.0 dispatch and retask reason word to a sentence with the "niwa refused this request (reason: `<word>`)." fallback, the API puts "an unnamed tool" in declined calls with no name, and the message box and held strip show refusal sentences and declined calls. This step closes the gaps: a task that can no longer take messages gets a disabled message box with the reason, and a failed poll shows "Lost connection to bunki.", shows every mark as Unknown and blocks starts and sends until a poll succeeds.

**Acceptance Criteria**:

- [ ] `GET /api/tasks` carries `can_message` per task: false once a retask for that task (a direct send or a held delivery) was refused with `unknown-target`, `job-entry-gone`, `instance-gone` or `transcript-gone`, true otherwise. The page disables the message box and the send choice for such a task and shows the refusal sentence in place of the box; the held strip's withdraw still works.
- [ ] Every reason word niwa v0.49.0 documents for `niwa dispatch` and `niwa retask` has a table test in `core/internal/refusal` checking its sentence, and an unknown word gets the fallback naming the word; niwa's `detail` is rendered under the sentence as escaped plain text on both the new-task box and the message box (a test plants markup in `detail` and finds it escaped).
- [ ] A delivered answer to a send, an interrupt or a held delivery shows each declined call as "niwa declined a call to <tool>" with its label, and "an unnamed tool" where niwa gave no name; a test covers a declined call with no tool name end to end through the fake niwa.
- [ ] An unreadable answer from niwa (malformed JSON, an exit with no document, a timeout) reads as the unreadable sentence on both boxes and keeps the typed text; it never reads as delivered or started.
- [ ] When a task-list poll fails, the page shows "Lost connection to bunki." once, shows every task's mark as Unknown, and disables Start and Send; a later successful poll removes the sentence, restores the marks and re-enables both. No start or message request leaves the page while the connection is marked lost.
- [ ] The guards stay green: readonlycheck, golangci, the sentinel, the strace end-to-end allow-list, and the data directory holds only `lock` and `held/`.

**Check**: Run the ui tests with a fake core: a failed poll shows "Lost connection to bunki.", every mark reads Unknown and Send and Start are disabled; the next successful poll clears it. Run a core end-to-end test against the fake niwa where the retask answers `unknown-target`: the send reads the unknown-target sentence with the text kept, and `GET /api/tasks` then shows `can_message: false` for that task; a send to another task answering delivered with a nameless declined call shows "an unnamed tool". The refusal table test covers every documented reason word plus an unknown one.

**Dependencies**: Step 4

**Files**: `core/internal/refusal`, `core/internal/api`, `core/internal/pagedata`, `core/internal/held`, `core/cmd/bunki-core`, `core/tools/fakeniwa`, `core/tools/fixture`, `schema/`, `ui/src`, `ui/test`

### Step 6: Looking still changes nothing, promptly, on Linux and macOS

**Goal**: Close the feature with the end-to-end guards over everything steps 1-5 added. After step 5 the sentinel (`core/tools/sentinel`) already sends one "now" message and one held message and clears it, and the strace end-to-end test accepts the niwa command shapes in use; neither starts a task, withdraws a held message before delivery, or watches a delivery land. This step turns the sentinel into one scripted session (start, send, hold, withdraw, hold again and let it deliver), runs the strace test over that same script, adds the timed promptness test with 20 listed tasks, and makes the core job's checks run on both Ubuntu and macOS.

**Acceptance Criteria**:

- [ ] The sentinel runs a scripted session against a built bunki-core and the fake niwa: a start (`POST /api/tasks`) that the fake niwa answers as started, a "now" send answered delivered, a held message withdrawn before delivery (the DELETE returns its text), and a second held message delivered once the fixture's turn ends. It fails if any file under the fixture home, harness home or workspace changed, and the data directory holds only `lock` and `held/` afterwards. Its `-expect-change` run still catches a build that writes.
- [ ] The strace end-to-end test (`BUNKI_E2E_STRACE=1`) runs the same script and accepts exactly the four niwa command shapes from the design (`sessions --json [target]`, `workspace list --json`, the fixed `dispatch` shape, `retask --json [--interrupt] -- <target> <prompt>`); a planted extra argument or another program fails it, shown by a self-test.
- [ ] A promptness test with 20 listed tasks checks the four limits: a started task appears in `GET /api/tasks` within 5 seconds of the fake niwa reporting it; a new conversation item within 10 seconds of the transcript recording it; a mark change within 10 seconds of the session's state changing; a held message delivered within 15 seconds of the first moment the fake niwa accepts it. The test measures elapsed time against these limits; it does not shorten the core's intervals to pass.
- [ ] CI's core job runs the unit tests, the sentinel and the promptness test on both `ubuntu-latest` and `macos-latest`; strace stays Linux-only. Any check that skips on macOS says why in the workflow, and the commands CLAUDE.md lists are changed with it.
- [ ] The guards stay green: readonlycheck with both self-tests, golangci with the planted-violation fixture, schemagen -check, `go test -race ./...`, and the UI typecheck, lint, build and tests.

**Check**: Run the sentinel over the scripted session and see it pass with no file changed outside the data directory, then run it with `-expect-change` against the writing build and see it fail as expected. Run the end-to-end test with `BUNKI_E2E_STRACE=1` over the same script and see only the four command shapes. Run the promptness test with 20 tasks and see each of the four timings inside its limit. The core job on both Linux and macOS is judged by the shared pull request's CI once the branch is pushed; the step itself pushes nothing.

**Dependencies**: Step 5

**Files**: `core/tools/sentinel`, `core/cmd/bunki-core/e2e_test.go`, `core/cmd/bunki-core` (promptness test), `core/tools/fakeniwa`, `core/tools/fixture`, `.github/workflows/ci.yml`, `CLAUDE.md`

## Implementation Sequence

The steps run in order, each on the page and core the step before left working. None runs beside another. The plan's owner details step 3 once step 2 reaches its terminal, and each later step the same way, in a commit that touches only this plan.
