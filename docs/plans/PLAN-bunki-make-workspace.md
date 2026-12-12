---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-make-workspace.md
milestone: "bunki make a workspace"
step_count: 6
---

# PLAN: bunki make a workspace

## Status

Active

## Scope Summary

Lets a person make a niwa workspace from bunki's new-task box: the page shows the folder before anything runs, bunki-core runs `niwa workspace make --json`, the page shows each step and repository as niwa reports it, one repository can be retried with `niwa workspace retry --json`, and the person lands back in the new-task box with the workspace chosen. bunki keeps a record of each make in its own data directory so a make it didn't see finish never shows as ready. The plan builds on the start-and-talk feature (tsukumogami/bunki#11) and starts once that feature has merged; it reuses its credential, data directory and search path, typed niwa commands, refusal sentences and new-task box. The whole plan lands as one pull request. The Linux walks also need tsukumogami/bunki#10 fixed, which this plan doesn't do.

## Decomposition Strategy

Walking skeleton. Step 1 makes a workspace from the page against a fake niwa that replays a recorded v0.49.0 make stream: the page posts the form on a credential-guarded route, the core runs the make through a new typed `niwarun` function, writes the record through `appdata`, serves progress that the page polls every second, and the build guard accepts the new command shape with a planted-violation self-test. That crosses every new integration on one real input. Step 2 adds the not-finished path on the same run: a failed repository, Retry, "Go on without them" and dismiss. The later steps thicken it: the record across a restart, the form's checks and every refusal sentence, ending niwa with bunki and the time limits, and the run-time guards and end-to-end runs on Linux and macOS.

## Steps

### Step 1: Make a workspace from the page and watch each repository clone

**Goal**: A person opens "Make a workspace" in the new-task box, enters a name, a folder and two repository lines, and presses Make; bunki-core runs `niwa workspace make --json --repo <r1> --repo <r2> <name> <folder>`, the page shows each step and each repository move from waiting to cloning to cloned as niwa prints them, and when the make finishes the page is back in the new-task box with the new workspace chosen. The step crosses page to core (a new credential-guarded acting route), core to niwa (a long-running streaming command through a new typed `niwarun` function), the record in bunki's data directory, and the build guard that allows the new command shape. It runs on a fake niwa that replays a recorded v0.49.0 make stream with a pause between lines. It builds on the start-and-talk core as merged in tsukumogami/bunki#11: the record is written and read through `appdata.Dir`'s `WriteFile`, `ReadFile`, `List` and `Remove`, the new routes check `guard.Guard.Check`, niwa runs through a new `niwarun.Runner` method beside `Dispatch`, and refusals read through `refusal`.

**Acceptance Criteria**:

- [ ] Pressing Make with name `acme`, folder `<temp>/acme` and the lines `https://example.test/api.git` and `https://example.test/web.git` makes the fake niwa record exactly one call, `workspace make --json --repo https://example.test/api.git --repo https://example.test/web.git acme <temp>/acme`, run from `<temp>`.
- [ ] While the fake niwa pauses between lines, `GET /api/makes` answers a `current` run whose steps and repositories match the lines printed so far, within 2 seconds of each line; the page polls every second while the run is live and draws the same states.
- [ ] Before niwa's first progress line (niwa v0.49.0 prints none until its fill of the host mirror ends; a niwa with tsukumogami/niwa#805 prints them as the fill goes), `current` answers the run with its name and folder and no steps, and the page shows "Starting: niwa is preparing the workspace." with no repository rows; the fake niwa's long pause before its first line shows that state, and its first line replaces it.
- [ ] While the make runs, `<data dir>/makes/` holds one owner-only (0600) record whose `running` is `make`; after the `niwa.workspace.make/v1` line with both repositories cloned, the record is gone and `last.result` is `finished`.
- [ ] After the make finishes, the page shows the new-task box with the workspace whose folder is `<temp>/acme` chosen, and sending a task from there makes the fake niwa record one `dispatch` call run from `<temp>/acme`.
- [ ] A second `POST /api/makes` while the first runs answers "A workspace is already being made. Wait for it to finish." and the fake niwa records no second call; `GET /api/tasks` and `POST /api/tasks` keep answering during the make.
- [ ] `POST /api/makes` with no credential, a wrong credential, no Origin or a sibling-port Origin answers 403 and the fake niwa records no call.
- [ ] `readonlycheck` passes on the real code and fails on its planted violation, a `niwarun` function that builds `workspace destroy` from constants; the strace test accepts the `workspace make --json` shape.

**Check**: Run `go test ./core/cmd/bunki-core -run TestMakeWorkspace`. The test starts bunki-core with a temporary data directory and the fake niwa first on the search path, exchanges the start code for the credential, posts the make, and polls `GET /api/makes` once a second while the fake niwa replays its stream. It passes when the fake niwa's call log holds exactly the make command above with `<temp>` as the working directory, each line's state shows up in a poll within 2 seconds, the record exists with mode 0600 during the run and is gone after it, and `last.result` is `finished`. Then run `go run ./core/tools/readonlycheck` and `go run ./core/tools/readonlycheck -self-test` and see the first pass and the planted `workspace destroy` fail as intended; `npm test` in `ui` covers the form, the progress view and the return to the new-task box.

**Dependencies**: None

**Files**: `core/internal/niwarun`, `core/internal/makes`, `core/internal/api`, `core/cmd/bunki-core/main.go`, `core/cmd/bunki-core/e2e_test.go`, `core/tools/fakeniwa`, `core/tools/readonlycheck`, `ui/src/MakeForm.tsx`, `ui/src/MakeView.tsx`

### Step 2: Retry a repository that didn't clone, or go on without it

**Goal**: When a make ends with a repository not cloned (niwa exits 7), the page shows that repository as failed with the sentence for niwa's clone reason and offers Retry; pressing it runs `niwa workspace retry --json <name> <repo>` from the workspace's folder and shows the repository move to cloned. A person can instead go on without it, and the workspace then shows as "Not finished" in the new-task box until every repository is cloned.

**Acceptance Criteria**:

- [ ] When the fake niwa's make stream ends with `web` failed with reason `unreachable` and exit 7, the page shows `web` as failed with the sentence for `unreachable` and niwa's `detail` as plain text under it, `api` as cloned, and a Retry button for `web` only.
- [ ] Pressing Retry for `web` makes the fake niwa record exactly `workspace retry --json acme web`, run from `<temp>/acme`; when its stream ends with `web` cloned, the record is gone and the page returns to the new-task box with the workspace chosen.
- [ ] A retry the fake niwa refuses with `repo-path-occupied` shows that reason's sentence and keeps Retry; one refused with `instance-unknown` shows its sentence naming the folder, offers no Retry, and still offers no Retry after bunki restarts.
- [ ] A retry answered `repo-cloned` marks the repository cloned.
- [ ] Pressing "Go on without them" (offered only while nothing runs) returns to the new-task box with the workspace chosen, marked "Not finished", with the note "A task can't start here until these clone." and a Retry that opens the same view.
- [ ] Dismissing the record asks "Forget bunki's record of this workspace? It will then show like any other workspace niwa lists, and nothing niwa made is changed or removed." and, once confirmed, removes the record; the workspace then shows like any other niwa lists. `DELETE /api/makes/{id}` while a run is live is refused.
- [ ] When the record can't be rewritten with `running: retry` (the record file made read-only in the test), the retry answers "bunki couldn't save its record of this workspace, so nothing was started." and the fake niwa records no call, the same way `makes.Manager.Start` refuses a make with `ErrRecord`.
- [ ] `POST /api/makes/{id}/retry` with an id that isn't 16 lowercase hex characters, or a repository the record doesn't list, answers 400 and the fake niwa records no call; the strace test accepts the `workspace retry --json` shape.

**Check**: Run `go test ./core/cmd/bunki-core -run TestRetryRepository`. The test makes a workspace against a fake niwa stream that fails `web` with `unreachable` and exits 7, posts a retry for `web`, and replays a retry stream that clones it. It passes when the call log holds the make and then exactly `workspace retry --json acme web` with `<temp>/acme` as the working directory, the record shows `web` failed before the retry and is gone after it, and a second run with `instance-unknown` leaves the record with no retry offered across a restart of bunki-core. `npm test` in `ui` covers the failed row, Retry, "Go on without them", the "Not finished" mark and note, and the dismiss confirmation.

**Dependencies**: Step 1

**Files**: `core/internal/niwarun/make.go` (a `Runner.Retry` beside `Runner.Make`), `core/internal/makes` (the retry, the kept record of an unfinished make, dismiss), `core/internal/refusal`, `core/internal/api/makes.go` (`POST /api/makes/{id}/retry`, `DELETE /api/makes/{id}`), `core/tools/fakeniwa`, `core/tools/readonlycheck`, `core/cmd/bunki-core/make_test.go`, `core/cmd/bunki-core/send_test.go` (the strace shape), `testdata/niwa/v0.49.0/`, `ui/src/MakeView.tsx`, `ui/src/NewTask.tsx`

### Step 3: A make bunki didn't see finish reads as not finished after a restart

**Goal**: The record survives bunki ending. When bunki-core starts and finds a record still marked `running: make` or `running: retry`, it treats the run as cut off: repositories that were waiting or cloning become unknown, `running` is cleared, and the record shows as not finished with Retry for the unknown repositories. A make cut off before niwa's `repos` line (`listed` false) sets `no_retry: not-listed` and says it can't be retried from here, with no repository list when no line was seen. A record that can't be read, is over 256 KiB, doesn't decode, fails the validated-type parse, or whose id doesn't match its file name shows by its file name with dismiss only. A data directory bunki can't write refuses a make before niwa runs. It builds on step 2's `makes.Manager.Load` (called in `main.go` before serving; today it skips unparseable records and keeps a loaded `running` field as is), `State().Records`, `Dismiss`, `GET /api/workspaces`' `not_finished`/`missing`/`make_id` rows (which today skip a record whose make is running), and the page's record view in `ui/src/MakeView.tsx`.

**Acceptance Criteria**:

- [ ] A record left with `running: make`, `listed: true`, `api` cloned and `web` cloning reads after a restart as not finished: `running` is empty, `web` is `unknown`, the page offers Retry for `web`, and `GET /api/workspaces` marks the workspace `not_finished` with `missing: ["web"]`; the rewritten record is on disk before the server answers.
- [ ] A record left with `running: retry` for `web` reads the same way, with `web` unknown and the other repositories as they were.
- [ ] A record left `running: make` with `listed: false` reads with `no_retry: not-listed`, the page shows its name and folder with the not-listed sentence, no repository list when it has none, and no Retry, before and after a second restart; `POST /api/makes/{id}/retry` is refused for it with no niwa call.
- [ ] A record file that doesn't decode, one over 256 KiB, one whose `id` differs from its file name, and one whose folder fails `niwarun.NewFolder` each show in `GET /api/makes` by file name as unreadable with dismiss only; Retry is refused for them and dismiss removes the file. Recovery leaves their bytes unchanged.
- [ ] bunki reads at most 100 records; past that the rest are listed as unreadable and a new make is refused while 100 records exist.
- [ ] With `<data dir>/makes` not writable, `POST /api/makes` answers the record-unwritable refusal and the fake niwa records no call.
- [ ] A make refused by niwa before any progress line leaves no record and no lines on disk.
- [ ] A make ended inside bunki without niwa's answer (the run's context cancelled, as a graceful quit does, between niwa's first progress line and its `repos` line) gets the same rule as a recovered one before the record is written for the last time: `running` cleared, waiting and cloning repositories unknown, and `no_retry: not-listed` while `listed` is false. After a restart the view shows the not-listed sentence with no Retry.
- [ ] A second bunki-core started on the same data directory stops at `appdata.Open` with `appdata.ErrLocked` before it serves or recovers anything, so recovery never touches a record a live core holds; a test pins this with two cores on one temporary data directory.

**Check**: Run `go test ./core/cmd/bunki-core -run TestMakeAfterRestart`. The test writes records into a data directory (running make listed, running retry, running make not listed, a garbage file, an oversized file, an id mismatch), starts bunki-core on it against the fake niwa, and passes when `GET /api/makes` and `GET /api/workspaces` show each as the criteria say, the fake niwa's call log is empty after retries of the not-listed and unreadable records, dismiss removes the unreadable file, and a make with `makes/` read-only is refused with no niwa call. `npm test` in `ui` covers the unknown rows with Retry, the not-listed view without Retry, and the unreadable row with dismiss only.

**Dependencies**: Step 2

**Files**: `core/internal/makes/makes.go` (recovery in `Load`, unreadable entries, the 100-record limit), `core/internal/makes` tests, `core/internal/refusal` (the not-listed and unreadable sentences), `core/internal/api/makes.go`, `core/internal/api/start.go` (rows for recovered records), `core/cmd/bunki-core/make_test.go`, `ui/src/MakeView.tsx`, `ui/src/NewTask.tsx`, `ui/src/types.ts`, `ui/test/`

### Step 4: The form checks its fields, picks a default folder, and every refusal reads as a sentence

**Goal**: The form suggests `<parent>/<name>` from niwa's workspace listing, checks the name, the folder, its parent and the 20-repository cap before niwa runs, and every make, retry and clone reason word shows its fixed sentence with niwa's detail under it. It builds on what steps 1 to 3 left: `POST /api/makes` in `core/internal/api/makes.go` already validates through `niwarun.NewWorkspaceName`, `NewFolder` and `NewRepoLines` and answers a bare `{"reason":"bad-request","field","detail"}` 400 with the Go error text; `GET /api/makes` has no `default_parent`; `ui/src/MakeForm.tsx` only disables Start on an empty name, folder or repository list and never fills the folder; a make refusal takes its sentence from `refusal.Sentence`, the start-and-talk table, so most make words fall back to the generic sentence. Retry sentences (`refusal.RetrySentence`), clone sentences (`refusal.CloneSentence`) and the no-retry words (`refusal.NoRetrySentence`, including step 3's `not-listed` and `unreadable`) already exist and stay as they are.

**Acceptance Criteria**:

- [ ] `GET /api/makes` answers `default_parent`: the parent shared by the most `ok` rows of `niwa workspace list --json` (the same `niwarun.Workspaces` answer `GET /api/workspaces` uses), ties broken by byte order, else the home directory when no row is `ok` or the listing fails or can't be read. A test covers a majority parent, a tie, only non-`ok` rows, and a failing listing.
- [ ] The form fills the folder with `<default_parent>/<name>` and follows the name as it is typed until the person edits the folder; after an edit it no longer follows.
- [ ] Each R3 case is refused without niwa running, with its fixed sentence next to the field at fault, both in the page before posting and in `POST /api/makes` (which answers the field and the sentence, not the Go error text): empty name, a name breaking niwa's name rule (including `.git` and `.niwa`), zero or more than 20 repository lines, an empty line or one starting with `-` or holding a control character (next to that line), a folder that isn't an absolute path, and a folder whose parent isn't a directory (checked through `fsread.Stat`, which the start-and-talk core already has). bunki creates no directory, and the fake niwa's call log stays empty for every case.
- [ ] Each make reason word niwa v0.49.0 lists (`repos-empty`, `name-invalid`, `repo-name-invalid`, `derived-name-invalid`, `group-name-invalid`, `repo-name-duplicate`, `derived-name-duplicate`, `url-empty`, `url-credentials`, `url-invalid`, `folder-invalid`, `folder-not-empty`, `folder-in-workspace`, `folder-in-instance`, `name-registered`, `usage`, `failed`) shows the design's sentence, chosen by the word alone from a make table in `core/internal/refusal`, with niwa's `detail` as plain text beneath it; any other word gets "niwa refused this request (reason: `<word>`)." The form keeps the name, repositories and folder as typed.
- [ ] Each retry reason word and clone reason word shows its sentence with niwa's detail beneath it, as plain text; an unknown clone word gets "This repository didn't clone (reason: `<word>`)." A test pins every word in each table against the design's text, including step 3's not-listed and unreadable sentences.
- [ ] niwa's `detail` and every reason word render as text, never as markup: a detail holding HTML shows literally.

**Check**: Run `go test ./core/internal/refusal ./core/internal/api ./core/cmd/bunki-core -run 'TestMakeForm|TestDefaultParent|TestMakeRefusals'`. The test posts each R3 case and checks the field, the sentence and an empty fake-niwa call log; serves fixture listings and checks `default_parent`; and replays a refusal for every make word, checking `last.sentence` and `last.detail`. `npm test` in `ui` covers the folder following the name until edited, each field message next to its field, and a refusal shown under the form with the fields kept.

**Dependencies**: Step 3

**Files**: `core/internal/refusal/refusal.go` (make sentences and field sentences), `core/internal/refusal` tests, `core/internal/makes/stream.go` (make refusals use the make table), `core/internal/api/makes.go` (field sentences, the parent check, `default_parent`), `core/internal/api` tests, `core/internal/niwarun/make.go` (name rule if `.git`/`.niwa` or the 20-line cap are missing), `core/cmd/bunki-core/make_test.go`, `ui/src/MakeForm.tsx`, `ui/src/MakeView.tsx`, `ui/src/types.ts`, `ui/test/`

### Step 5: niwa ends when bunki ends, and a make or retry that runs too long is stopped

**Goal**: A make that runs past 60 minutes or a retry past 30 is ended by bunki and reads as "bunki couldn't read niwa's answer. The workspace may be partly made."; quitting bunki ends a running niwa, and on Linux a core killed outright takes niwa with it. It builds on what steps 1 to 4 left: `niwarun.Runner.stream` in `core/internal/niwarun/make.go` already starts `Make` and `Retry` with `Setpgid`, and its `cmd.Cancel` sends `SIGKILL` to the group at once (the design asks for `SIGTERM`, then `SIGKILL` after 5 seconds), with no parent-death signal and no `runtime.LockOSThread`. Both runs use the manager's context from `makes.New(ctx, ...)` with no time limit. `decide` in `core/internal/makes/stream.go` reads any ended context (`StreamResult.Cancelled`) as cut off (`CutOffSentence`), so a time limit added as a context deadline would read as cut off rather than unreadable unless the two are told apart. `core/cmd/bunki-core/main.go` ends its context only on `os.Interrupt`. Recovery of a record left running, the cut-off sentence and its no-retry rules (step 3's `TestMakeAfterRestart`) and the form and refusal sentences (step 4) stay as they are.

**Acceptance Criteria**:

- [ ] A make still running when its limit passes (60 minutes; a test shortens it) and a retry past its limit (30 minutes) are ended, the process group included, and the run ends `unreadable` with `UnreadableSentence`, not the cut-off sentence. Repositories niwa reported cloned or failed keep that state; the rest become unknown, and the workspace is not finished.
- [ ] Ending a run, whether by its limit or by bunki ending, sends `SIGTERM` to niwa's process group and `SIGKILL` `api.RunGrace` (2 seconds) later if it is still running, then waits at most `niwarun.KillWait`; the whole quit fits in `ShutdownLimit` (3 seconds). A fake niwa that ignores `SIGTERM` is still gone within a few seconds after that; one child it leaves in the group (standing in for git) ends too.
- [ ] On Linux, niwa is started with `SIGKILL` as its parent-death signal, from a goroutine that holds its operating-system thread (`runtime.LockOSThread`) until niwa exits. A test that kills the starting process outright finds the fake niwa ended. On macOS the build compiles without the signal and the record recovery from step 3 still marks the make cut off at the next start.
- [ ] Quitting bunki (an interrupt, or the termination signal the desktop app sends) ends a running make: the record is written back as cut off before the data directory is closed, fake niwa was ended, and the next start shows the step 3 cut-off view.
- [ ] The read-only guards stay green: `readonlycheck`, the sentinel and the end-to-end test under `strace` see no program started but niwa, and no new exception is added.

**Check**: Run `go test ./core/internal/niwarun ./core/internal/makes ./core/cmd/bunki-core -run 'TestMakeTimeLimit|TestRetryTimeLimit|TestEndingNiwa|TestParentDeath|TestQuitEndsTheMake'`. The tests shorten the limits, check the run's result is `unreadable` with R8's sentence and that the fake niwa and its child are gone, check a fake niwa that ignores `SIGTERM` is killed after the grace period, kill a parent outright on Linux and check niwa ended, and stop bunki mid-make and check the record reads cut off on the next start.

**Dependencies**: Step 4

**Files**: `core/internal/niwarun/make.go` (stream: the SIGTERM-then-SIGKILL cancel, the locked thread), a Linux and an other-platform file in `core/internal/niwarun` for the parent-death signal, `core/internal/niwarun` tests, `core/internal/makes/makes.go` and `stream.go` (the 60 and 30 minute limits, a limit read as unreadable and bunki ending read as cut off), `core/internal/makes` tests, `core/cmd/bunki-core/main.go` (the termination signal), `core/cmd/bunki-core/make_test.go`

### Step 6: Making a workspace still writes only bunki's own files, on Linux and macOS

**Goal**: The run-time guards cover making a workspace. The sentinel and the strace end-to-end test run a scripted make and retry. The end-to-end test replays the recorded v0.49.0 streams in both line orders on Linux and macOS, the hand-written failed-make and retry streams are checked against a real niwa v0.49.0 run, and the PRD's walks run against niwa v0.49.0. Steps 1 to 5 left these pieces to build on. `core/tools/fixture/script.go` drives the scripted session the sentinel and `TestEndToEnd` share (a start, a send, a held message withdrawn and one delivered), and it has no make or retry yet. The fake niwa (`core/tools/fakeniwa`) replays `workspace.make.*` and `workspace.retry.*` streams with `pauses.txt`, can ignore SIGTERM (`ignore-term.txt`), and logs each call's pid. The strace allow-list and `readonlycheck` already accept `workspace make --json --repo <line> ... <name> <folder>` and `workspace retry --json <name> <repo>`. bunki-core ends on an interrupt or SIGTERM within `ShutdownLimit` (3 s), and niwa within `api.RunGrace` (2 s), passed down from `main.go`, plus `niwarun.KillWait` (0.5 s). These are the start-and-talk core's quit constants and the only ones; this step adds none.

**Acceptance Criteria**:

- [ ] The scripted session in `core/tools/fixture/script.go` adds a make of two repositories in which one fails, a retry of the failed one that clones it, and the page's poll of `GET /api/makes` until the record is gone. The sentinel runs it and finds no file changed under the fixture home, harness home or workspace. bunki's own `makes/` record exists only under the data directory, owner-only.
- [ ] Under `BUNKI_E2E_STRACE=1`, the end-to-end test runs the same script and the strace check sees only niwa started, with the make and retry in the allow-listed shapes. `TestStraceAllowList` still fails on a planted `workspace destroy` and on a make with an extra argument. No new exception is added to `readonlycheck`, golangci-lint or the strace allow-list.
- [ ] The end-to-end test replays the recorded v0.49.0 make stream in both orders niwa prints repository lines (web before api, and api before web), on Linux and macOS. Both end with the workspace finished and chosen in the new-task box.
- [ ] The writer build (`BUNKI_CORE_AS_WRITER=1`) is still caught by the sentinel, and the sentinel's run of the script ends the core by its normal signal within `ShutdownLimit`.
- [ ] A real niwa v0.49.0 (installed with tsuku next to the 0.50.0 already on the machine, and called by its full path) is run once for a make of two public repositories in which one fails to clone, and once for a retry of that repository, in a scratch folder outside every repository. Their `--json` output is recorded under `testdata/niwa/v0.49.0/` in place of the hand-written failed-make and retry streams, with only home paths rewritten to a fixed placeholder. Every test that replays them still passes. If v0.49.0 can't be installed or run, the hand-written streams stay, and the step's summary says so plainly so the pull request body can state that they were not checked against a real run.
- [ ] The PRD's walks are run against that real niwa v0.49.0 on Linux, with bunki-core built per CLAUDE.md: making a workspace, a failed repository retried, and quitting mid-make. Their outcome goes in the step's summary for the pull request body.

**Check**: Build per CLAUDE.md, then run `go run ./core/tools/sentinel -bin "$RUNNER_TEMP/bunki-core"`, `BUNKI_E2E_STRACE=1 BUNKI_CORE_BIN="$RUNNER_TEMP/bunki-core" go test -run 'TestEndToEnd|TestStraceAllowList' -v ./core/cmd/bunki-core`, and the writer sentinel with `-expect-change -env BUNKI_CORE_AS_WRITER=1`. Each passes, and the sentinel's output names the make and retry steps. CI runs the end-to-end test on macOS too.

**Dependencies**: Step 5

**Files**: `core/tools/fixture/script.go`, `core/tools/fixture/make.go` (a second-order stream if not recorded), `testdata/niwa/v0.49.0/` (the other line order), `core/tools/sentinel`, `core/cmd/bunki-core/e2e_test.go`, the strace allow-list test, `.github/workflows/ci.yml` only if a step changes (and CLAUDE.md's commands with it)

## Implementation Sequence

The steps run in order, each on the page and core the step before left working. None runs beside another. The plan's owner details step 3 once step 2 reaches its terminal, and each later step the same way, in a commit that touches only this plan.
