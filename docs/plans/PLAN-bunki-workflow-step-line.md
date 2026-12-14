---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-workflow-step-line.md
milestone: "bunki workflow step line"
step_count: 5
---

# PLAN: bunki workflow step line

## Status

Active

## Scope Summary

bunki-core starts koto as a second program, in one shape only:
`koto session list --execution-dir <folder>`, run through a new runner
package that every read-only guard holds to that shape. It serves the selected
task's running root workflows on `GET /api/tasks/{id}/steps` as a
`bunki.steps/v1` document, and the page shows each one's id, state and last
activity directly under the conversation header. Passed steps wait for a koto
release that answers `--steps`, and get their own plan.

## Decomposition Strategy

Walking skeleton. Step 1 crosses the whole path on one fixture task: the page's
step line, the new route, the step read, the koto runner and a fake koto
answering one running root workflow, with every read-only guard taught koto's
one shape in the same step, since CI fails as soon as bunki-core starts a
program the guards don't know. Step 2 adds the cases where nothing is shown or
the fixed sentence is shown. Later steps keep the line true to the selected
task, bound the koto reads under load, and update the docs that say bunki-core
runs only niwa. Everything lands in one pull request, so no merged commit says
"only niwa" while koto runs.

## Steps

### Step 1: the selected task shows its running workflow's step under the conversation header

**Goal**: Selecting a task whose instance folder has one running root workflow shows that workflow's id, raw state name and last-activity time directly under the conversation header. This crosses the whole path once: the page's `StepLine` under the header, the route `GET /api/tasks/{id}/steps` answering a `bunki.steps/v1` document, the step read in `core/internal/steps`, and the new runner `core/internal/kotorun`, which runs `koto session list --execution-dir <folder>` with that folder as its working folder. The input is the test fixture's task whose instance folder the fake koto (`core/tools/fakekoto`) answers with one running root row. Since bunki-core now starts koto, every read-only guard admits koto in exactly that one shape in this same step, and nothing else.

**Acceptance Criteria**:

- [ ] With the built `embedui` binary serving the fixture, selecting the fixture task shows, directly under its conversation header (its name and mark) and above the first conversation item, one line reading `<id> <state> last activity <finished_at>` with the fake koto's row values unchanged (for example `scope-x hop_prd last activity 2026-12-13T14:27:37.960Z`); the task list rows, the mark and the message box are unchanged.
- [ ] `GET /api/tasks/<fixture task id>/steps` with the page's credential answers 200 with `schema` `bunki.steps/v1`, the requested `task_id`, `status` `running`, and `runs` holding exactly one entry whose `id`, `state` and `last_activity` equal the fake row's `id`, `state` and `finished_at`; the same request without the credential is refused as other `/api/` reads are.
- [ ] After the end-to-end run, the fake koto's `koto-calls.log` holds only calls whose argument list is exactly `session list --execution-dir <folder>` and whose working folder is that same `<folder>`, the fixture task's instance path from niwa's listing; one step read produces exactly one such call.
- [ ] The end-to-end test's koto calls subtest shows koto receiving niwa's environment plus `KOTO_SESSION_*`: `KOTO_SESSION_E2E_CANARY` reaches koto and not niwa, and `BUNKI_E2E_CANARY` reaches neither.
- [ ] On Linux with `BUNKI_E2E_STRACE=1`, the end-to-end test passes with koto started in that one shape, and `TestStraceAllowList` fails its planted traces: `koto next`, an extra argument after the folder, and koto's shape run under niwa's name.
- [ ] `go run ./core/tools/readonlycheck` exits 0 on the tree, and `go run ./core/tools/readonlycheck -self-test` exits 0 only because each planted violation is reported: koto started from `core/internal/niwarun`, niwa started from `core/internal/kotorun`, `koto session delete` and `koto next` built from constants, an extra argument after the folder, `--execution-dir` given a plain string, a working folder taken from a different value than the argument, and `cmd.Path` set from anything but the package's own lookup; the controls for the real call are not reported.
- [ ] `golangci-lint run ./...` reports nothing on the tree, and `go run ./core/tools/lintfixture golangci-lint` still shows a process start or `os/exec` import planted outside both runner packages reported with the message `runner-only: only core/internal/niwarun starts niwa and only core/internal/kotorun starts koto`.
- [ ] `go run ./core/tools/sentinel -bin <built binary>` exits 0 and reports no file changed under the fixture's home while its scripted session reads the selected task's steps, so the koto path is covered; the writer build with `-expect-change` still reports a change.
- [ ] `go run ./core/tools/schemagen -check` exits 0 with `schema/bunki.steps.v1.json` among the documents it checks, and exits nonzero if that file is edited by hand; the fixture test validates the route's answer against it.
- [ ] The page change is additive: `StepLine` is a new component, and the edits to `ui/src/Conversation.tsx`, `ui/src/App.tsx`, `ui/src/api.ts` and `ui/src/types.ts` only add (a mount point, a fetch, types), with no existing element restyled, moved or renamed, since other pull requests are changing the same page. No count of steps appears in the document or on the page, and nothing on the page stands for passed steps yet; the later `--steps` change plugs in at the places the design names after Decision 3 (a shape, an optional field, a fallback, a list), each kept in one named spot in core and page.

**Check**: From the repository root with `RUNNER_TEMP` set to a scratch directory, build the page (`cd ui && npm ci --ignore-scripts && npm run build`), then run `CGO_ENABLED=0 go build -tags embedui -o "$RUNNER_TEMP/bunki-core" ./core/cmd/bunki-core` and `BUNKI_CORE_BIN="$RUNNER_TEMP/bunki-core" BUNKI_E2E_STRACE=1 go test -run TestEndToEnd -v ./core/cmd/bunki-core`; look for the steps subtest showing `status` `running` with the fixture row, the page check finding the `<id> <state> last activity <finished_at>` line under the header, and the koto calls subtest passing with the single shape and matching working folder. Then run `go run ./core/tools/readonlycheck`, `go run ./core/tools/readonlycheck -self-test`, `go run ./core/tools/readonlycheck -self-test-deps`, `golangci-lint run ./...`, `go run ./core/tools/lintfixture golangci-lint`, `go run ./core/tools/schemagen -check`, `go run ./core/tools/sentinel -bin "$RUNNER_TEMP/bunki-core"`, and the writer sentinel from CLAUDE.md; every one exits 0, the sentinel reporting no changed file and the self-tests reporting each planted koto violation as caught. Finally `go test -race ./...` passes.

**Dependencies**: None

**Files**: `core/internal/kotorun/`, `core/internal/steps/`, `core/internal/api/`, `core/internal/pagedata/`, `core/tools/fakekoto/`, `core/tools/fixture/`, `core/tools/readonlycheck/`, `core/tools/sentinel/`, `core/tools/schemagen/`, `schema/bunki.steps.v1.json`, `core/cmd/bunki-core/`, `.golangci.yml`, `ui/src/StepLine.tsx`, `ui/src/Conversation.tsx`, `ui/src/App.tsx`, `ui/src/api.ts`, `ui/src/types.ts`

### Step 2: a task with no running workflow shows nothing, and a read that fails shows the fixed sentence

**Goal**: The step line shows only a task's running root workflows, latest first, and stays out of the way otherwise. A task whose folder holds no running workflow, or has no folder to read, shows no step line at all, and every way the koto read can fail shows "The workflow step can't be read." with no id, state or time, so nothing on the page is a step bunki didn't just read.

**Acceptance Criteria**:

- [ ] With a fake koto listing that holds `scope-x` (running, `parent_workflow` null, kind not `anchor`, state `hop_prd`) beside an anchor row, a row with a parent workflow, a terminal row, a cancelled row and a running root row in state `open`, `GET /api/tasks/{id}/steps` answers `status: running` with exactly one run, `scope-x`, and the page shows only `scope-x`, `hop_prd` and `last activity` with its time.
- [ ] With two kept rows, the route's `runs` and the page's lines put the later `finished_at` first, one line per row; with equal `finished_at` times, `a-run` comes before `b-run`.
- [ ] A listing that keeps no row (empty `sessions`, or only anchor, child, terminal and `open` rows) answers `status: none` with no `runs`, and the page renders no step-line element and no text about a workflow under the conversation header.
- [ ] For a task niwa lists without an instance path, and for one whose instance path is clean but names a folder that doesn't exist, the route answers `status: none`, the page shows no step-line element, and the fake koto's call log holds no call for that task.
- [ ] A task whose instance path is `/a/../b` answers `status: unreadable` whether or not that path exists, and the fake koto's call log holds no call for it.
- [ ] Each of these answers `status: unreadable` with no `runs`, and the page shows exactly "The workflow step can't be read." with no `id`, state or time: no `koto` on bunki-core's search path; a fake koto exiting 3; a fake koto exiting 2; a fake koto printing `not json`; one printing a JSON object without a `sessions` array; one printing 2 MiB; one printing a row the running-root filter would keep but without `id`, without `state`, or without `finished_at`; and a listing holding `scope-x` beside a root, non-anchor row with `status: unreadable`.
- [ ] A listing holding `scope-x` beside an `unreadable` row that has a parent workflow, and beside an `unreadable` anchor row, answers `running` with `scope-x` and the page doesn't show the sentence.
- [ ] A fake koto that sleeps 10 seconds makes the route answer `status: unreadable` within 4 seconds of the request; a fake koto that ignores SIGTERM and sleeps leaves no process of its group running 4 seconds after the read started.

**Check**: From the repository root, run `go test -run 'TestStepsFixtures|TestStepsRoute' -v ./core/cmd/bunki-core` and see a passing subtest for each filter, order, `none` and `unreadable` case above, including the call-log checks that koto wasn't run for the missing-path, missing-folder and `/a/../b` cases, and the timeout case answering within 4 seconds with no process left behind. Then, from `ui/`, run `npx vitest run test/steps.test.tsx` and see passing tests that render nothing for `none`, exactly the sentence for `unreadable`, and lines in the route's order for `running`.

**Dependencies**: Step 1

**Files**: `core/internal/steps/`, `core/internal/kotorun/`, `core/tools/fakeniwa/` (the fake koto is the fake niwa built as `koto` in the fixture's `KotoDir`), `core/tools/fixture/`, `core/cmd/bunki-core/`, `ui/src/StepLine.tsx`, `ui/test/steps.test.tsx`

### Step 3: the step line stays true to the selected task

**Goal**: The step line shows only the latest read for the task that's selected now. Selecting a task clears the line at once and starts a read for it; an answer for an earlier selection is dropped; while the page has lost its connection (the task list read fails), a line that showed runs or the sentence shows the sentence and an empty line stays empty; a 404 clears it; the line refreshes on every 5-second poll while the task stays selected; and a slow or failing step read never delays or empties the task list or the conversation. Steps 1 and 2 already put the selection generation check, the per-generation in-flight guard and the 404 rule in `loadSteps` in `ui/src/App.tsx`; the lost-connection rule is not built yet (`lost` currently changes only the mark), and the page test harness (`selected()` in `ui/test/steps.test.tsx`) answers every fetch at once, so it needs a fake core whose step answers can be held and released out of order.

**Acceptance Criteria**:

- [ ] Selecting task A, then task B before A's step read answers, then letting A's answer arrive with `running` runs: the page never shows A's runs under B's header, and shows B's answer once it arrives.
- [ ] Switching from a task whose line shows runs to another task removes the line from the page before the new task's step read answers (no element while it's pending).
- [ ] With the task list read failing, a line that showed runs now shows exactly "The workflow step can't be read.", a line that showed the sentence keeps it, and a task that showed no line still shows none; the next successful step read replaces it.
- [ ] A step read answering 404 removes the line; a non-2xx other than 404, a timeout or a body that isn't a `bunki.steps/v1` document shows the sentence.
- [ ] While a task stays selected, each poll makes one step read for it (none while one is still in flight), and a change in the fake core's step answer shows on the page by the next poll.
- [ ] A step read held for longer than a poll doesn't delay the task list's or the conversation's update on that poll, and their content is unchanged by any step answer.

**Check**: From `ui/`, run `npm test` (the page's node:test suite; there is no vitest) and see passing tests in `ui/test/steps.test.tsx` for the out-of-order answer, the clear on reselect, the lost-connection cases, 404 and failures, the per-poll refresh with its in-flight guard, and the held step read leaving list and conversation updates on time. Then `npm run typecheck` and `npm run lint` pass.

**Dependencies**: Step 2

**Files**: `ui/src/App.tsx`, `ui/src/StepLine.tsx`, `ui/src/api.ts`, `ui/test/steps.test.tsx`, `ui/test/dom.ts`

### Step 4: koto reads stay bounded when many are asked for

**Goal**: However many pages ask, bunki-core runs at most one koto read per instance folder at a time and at most two reads that start koto at once; a read refused for that limit answers 503 at once, which the page already shows as the sentence until its next poll (step 3 made the page read the step on every poll with one read in flight per selection, and a failed read shows the sentence). Today `taskSteps` in `core/internal/api/steps.go` takes a `StepSlots` slot for every request, before `steps.Read` even decides whether koto runs, and runs `steps.Read(r.Context(), ...)` per request, so two pages on one task start two overlapping koto runs, a read that runs no koto (no path, missing folder, unclean path) still uses a slot, and a request cancelled at quit cuts its own run. This step adds a per-folder single flight: a request for a folder whose read is in flight waits for that read's answer, the shared read runs under the server's life context (`s.life`) bounded by `kotorun.Timeout`, so one waiter giving up doesn't end it for the others and a read at quit stays inside `ShutdownLimit`, and each waiter's document carries its own `task_id`. `steps.Read` splits so the path checks that start no koto (no path, unclean path, not a folder) answer before any slot or flight is taken, and only a read that will start koto takes a slot.

**Acceptance Criteria**:

- [ ] Two requests for one task's steps made while its koto read is in flight (fake koto sleeping 1 second) produce one koto call in `koto-calls.log`, and both get the same `running` runs.
- [ ] Two tasks sharing one instance folder, read at once, produce one koto call, and each answer carries its own `task_id`.
- [ ] With two reads for two different folders holding both slots, a read for a third folder answers 503 at once (well under a second), and the page shows the sentence for it; once a slot frees, the next read for that folder starts koto.
- [ ] A read that starts no koto (no instance path, missing folder, unclean path) answers while both slots are held, and takes no slot.
- [ ] A waiter whose request is cancelled leaves the shared read running: the other waiter still gets its answer, and koto isn't started again.
- [ ] A read in flight when bunki-core is told to stop ends within `ShutdownLimit`, its koto process group gone.
- [ ] Over one minute with 20 listed tasks, one selected and two pages polling, the fake koto's call log holds calls only for the selected task's folder, never two overlapping, and at most one per 5-second poll per page plus one per selection.

**Check**: `go test -race ./...` passes, including new tests in `core/internal/api` (or `core/internal/steps`) for the single flight, the per-waiter `task_id`, the slot limit counting only reads that start koto, the 503, and the cancelled waiter; `go test -run 'TestStepsFixtures|TestStepsRoute' -v ./core/cmd/bunki-core` passes with the overlap and 503 cases reading `koto-calls.log`; the e2e test and the sentinel (which interrupts the core and checks it exits within `ShutdownLimit`) pass; `golangci-lint run ./...`, `go run ./core/tools/readonlycheck` and its self-tests pass.

**Dependencies**: Step 3

**Files**: `core/internal/api/steps.go`, `core/internal/api/api.go`, `core/internal/steps/steps.go`, `core/internal/steps/steps_test.go`, `core/internal/api/steps_test.go`, `core/cmd/bunki-core/steps_test.go`, `core/cmd/bunki-core/stepsfixtures_test.go`, `core/tools/fixture/`

### Step 5: the docs say bunki-core runs niwa and koto in one shape

**Goal**: Every statement that bunki-core starts no program but niwa names koto and its one shape, `koto session list --execution-dir <folder>` run from that folder, found on the same absolute search-path directories as niwa, and started only by `core/internal/kotorun`. Steps 1 to 4 built the steps read: `GET /api/tasks/<id>/steps` (`schema/bunki.steps.v1.json`), at most one koto read per instance folder at a time and at most two that start koto at once (`StepSlots`), each bounded by `kotorun.Timeout` (3 seconds), a refused read answering 503. Step 4 also made `StopRuns` cancel the steps reads in flight and wait for them, beside the runs it already ended, so a koto read ends inside `ShutdownLimit` like a niwa run does; and the fake niwa's and the fixture's logged calls now carry `at`, each run's start time, which the overlap checks read. The docs still say bunki-core runs only niwa, and the shutdown paragraph in CLAUDE.md names only niwa runs. This step is docs, the CI skeleton list and two small follow-ups from step 4's review; no page behaviour changes. The owner settled the release as the current step only: the PRD still promises passed steps for a koto that answers `--steps`, which waits on tsukumogami/koto#943 and gets its own plan.

**Acceptance Criteria**:

- [ ] CLAUDE.md names koto and its one shape wherever it says bunki-core runs no program but niwa (the State paragraph on what bunki-core writes and runs, the `.golangci.yml` and readonlycheck guard sentences naming `core/internal/kotorun` beside `core/internal/niwarun`, and the strace allow-list sentence, which gains the koto shape), and describes the steps read: the route, its schema, the per-folder single read, the two-slot limit with its 503, and `kotorun.Timeout`.
- [ ] CLAUDE.md's shutdown paragraph says the steps reads in flight are cancelled and waited for at quit, each koto's process group killed by `kotorun` inside `ShutdownLimit`; the four shutdown numbers stay as they are.
- [ ] CLAUDE.md's description of the fixture call log mentions the `at` start time the overlap checks read, and its build-and-test commands list `go test -run 'TestStepsFixtures|TestStepsRoute' -v ./core/cmd/bunki-core`, with the CI `core` job running the same command (the commands and the CI steps change together).
- [ ] README.md names koto beside niwa where it says bunki-core runs no program but niwa, with koto's minimum as `toolkit.ts` holds it (0.48.0, unchanged).
- [ ] The package comments of `core/cmd/bunki-core/main.go` and `core/internal/niwarun`, the `.golangci.yml` header, readonlycheck's doc and the end-to-end test's comments no longer say niwa is the only program; `niwarun`'s says kotorun starts koto.
- [ ] The current designs `DESIGN-bunki-start-and-talk-to-task.md`, `DESIGN-bunki-read-only-page.md` and `DESIGN-bunki-unsigned-desktop-package.md` each carry a short note that their program list grew by koto in this one shape and nothing else.
- [ ] CI's `skeleton` job lists `schema/bunki.steps.v1.json`.
- [ ] `docs/prds/PRD-bunki-workflow-step-line.md` promises exactly what ships: the current step of each running root workflow with its last-activity time, the sentence "The workflow step can't be read." when the read fails, and no line for a session with no workflow. Its passed-steps requirements and every acceptance line marked "When `--steps` is in use" leave the release's requirements and acceptance criteria and are named once, as a follow-up waiting on tsukumogami/koto#943, with no count of steps promised anywhere; the remaining acceptance lines each name a check that exists in the tree (route, fixture, page test or end-to-end subtest).
- [ ] The `stopSteps` comment in `core/internal/api` credits the bound on a koto read at quit to `kotorun` (its timeout and process-group kill), not to niwarun's `KillWait`, and CLAUDE.md says the same; the read goroutine's `recover` path either gets a unit test that shows a panicking lister answers `unreadable` and frees its slot and flight, or is removed if nothing can panic there.
- [ ] No committed file references a `wip/` path, and no string a person reads in core or page says "task" where the word check forbids it.

**Check**: `git grep -n -e 'no program but niwa' -e 'only niwa' -e 'runs only niwa' -- CLAUDE.md README.md .golangci.yml core docs/designs/current` shows no line that leaves koto out; `actionlint` passes on `.github/workflows/ci.yml` and the skeleton loop passes locally over its file list; `gofmt -l .`, `go vet ./...`, `golangci-lint run ./...`, `go run ./core/tools/readonlycheck` and its self-tests, and `go test ./core/tools/wordcheck/...` pass; `git grep -n 'wip/'` finds nothing committed outside `wip/` itself.

**Dependencies**: Step 4

**Files**: `docs/prds/PRD-bunki-workflow-step-line.md`, `core/internal/api/steps.go`, `core/internal/api/steps_test.go`, `CLAUDE.md`, `README.md`, `.github/workflows/ci.yml`, `.golangci.yml`, `core/cmd/bunki-core/main.go`, `core/cmd/bunki-core/e2e_test.go`, `core/internal/niwarun/niwarun.go`, `core/tools/readonlycheck/`, `docs/designs/current/DESIGN-bunki-start-and-talk-to-task.md`, `docs/designs/current/DESIGN-bunki-read-only-page.md`, `docs/designs/current/DESIGN-bunki-unsigned-desktop-package.md`

## Implementation Sequence

The steps run in order. Steps 3, 4 and 5 each need only what step 1 built, but
each is detailed after the step before it reaches its terminal, so they run one
after another in this pull request.
