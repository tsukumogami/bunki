---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-gone-and-destroy.md
milestone: "bunki gone and removed sessions"
step_count: 5
---

# PLAN: bunki gone and removed sessions

## Status

Active

## Scope Summary

A session niwa reports with `exists: no` gets its own mark, `gone`, drawn as Session gone and kept apart from Not running: it sorts last in the rail, stays out of the band and the home view, refuses messages with its own sentence, and has any held message handed back without running niwa. On top of that, bunki can remove a session: one new route runs `niwa cleanup --json -- <session-id>` from the workspace root after a confirm in the conversation header, and shows niwa's refusal when niwa refuses. readonlycheck, the strace allow-list and the scripted call check widen by exactly that one command shape.

## Decomposition Strategy

Walking skeleton. Step 1 carries one gone session from the scripted niwa's listing through the built bunki-core's marks and task-list API to the page's rail, checked by the end-to-end test on that one input. Step 2 makes the same session refuse messages everywhere. Steps 3 to 5 add removal on top: the guarded niwa command, then the route, then the page's button. Each step adds one behaviour a person can see, and its tests and docs land with it.

## Steps

### Step 1: a session niwa reports as gone shows Session gone in the rail

**Goal**: A session whose niwa listing says `exists` `no`, with no live process record, reaches the page as mark `gone` and draws the Session gone row, sorted last in the rail and absent from the band and the home view. It is the walking skeleton: it crosses niwa's session listing, bunki-core's marks, the task-list API and the page's rail on one real input.

**Acceptance Criteria**:

- [ ] `GET /api/tasks` reports `mark: "gone"` for a session niwa lists with `exists` `no` and no process record, and that document validates against `schema/bunki.task-list.v1.json`, whose mark enum now lists `gone`
- [ ] A session niwa lists with `exists` `no` that has a live process record reads the record's mark (for example `working`), not `gone`
- [ ] A session with `exists` `no` in a reading that has stray process records reads `unknown`, not `gone`
- [ ] A session with no process record whose `exists` is anything other than `no` (`yes`, `unknown`) reads `not_running`; `marks_test.go`'s `gone-no` case expects `gone`
- [ ] When a session holding a permission request reads `gone`, the permission table ends that held request and forgets its hand-off exactly as it does when the session reads `not_running`
- [ ] A `gone` task in the rail draws the `m-gone` symbol with the word "Session gone", in the Not running colours, in both light and dark themes, and `npm run contrast` passes with the gone colour pairs present
- [ ] `ui/test/mark.test.tsx` draws `gone` as a seventh state with symbol `m-gone`, and its shapes-differ test fails on any matching pair of shapes except gone and refused
- [ ] In the rail, a `gone` session sorts after every non-gone sibling, siblings within each group stay newest-first, in both the tree and the flat run, and a `gone` parent still shows its children beneath it
- [ ] A `gone` session appears in neither the band nor the home view and is not counted in either's totals
- [ ] The scripted end-to-end session lists a second session with `exists` `no`, and TestEndToEnd's task-list read asserts and logs `mark: gone` for it while the fixture task keeps its existing marks
- [ ] CLAUDE.md's list of marks names `gone` and says when a session reads it

**Check**: From the repository root, build the page and then the core with the page embedded, and run the end-to-end test with the task-list body saved to a file:

```bash
(cd ui && npm ci && npm run build)
CGO_ENABLED=0 go build -tags embedui -o "$RUNNER_TEMP/bunki-core" ./core/cmd/bunki-core
BUNKI_CORE_BIN="$RUNNER_TEMP/bunki-core" BUNKI_E2E_TASK_LIST="$RUNNER_TEMP/task-list.json" \
  go test -run 'TestEndToEnd$' -v ./core/cmd/bunki-core
```

Look for the `task list` subtest passing with a log line naming the gone session and `mark: gone`, and for `$RUNNER_TEMP/task-list.json` holding that same document with the gone entry's `"mark":"gone"`. Then render the rail from that file:

```bash
(cd ui && BUNKI_TASK_LIST_DOC="$RUNNER_TEMP/task-list.json" npm test)
```

Look for the rail test that reads `BUNKI_TASK_LIST_DOC` passing: it renders `TaskList` from the saved document and finds the "Session gone" row with `m-gone` as the last row of its workspace, below the fixture task, and no gone entry in the band. Also run `go test ./core/...` and `(cd ui && npm run contrast)` and see both pass.

**Dependencies**: None

**Files**: `core/internal/pagedata/`, `schema/bunki.task-list.v1.json`, `core/internal/marks/marks.go`, `core/internal/marks/marks_test.go`, `core/internal/permreq/`, `core/tools/fixture/script.go`, `core/cmd/bunki-core/e2e_test.go`, `ui/src/types.ts`, `ui/src/Mark.tsx`, `ui/src/styles.css`, `ui/contrast.json`, `ui/src/lineage.ts`, `ui/src/TaskList.tsx`, `ui/test/mark.test.tsx`, `ui/test/rail.test.tsx`, `ui/test/home.test.tsx`, `CLAUDE.md`

### Step 2: a gone session can't be messaged and its held message comes back

**Goal**: Sending to a gone session is refused with `session-gone` and its sentence ("This session was removed from Claude Code, so it can't be resumed or messaged."), a held message is handed back as `returned`/`session-gone` without running niwa, a gone session's held message counts as held elsewhere, and the conversation shows the cannot-message paragraph instead of the message box.

**Acceptance Criteria**:

- [ ] A POST to `/api/tasks/<id>/messages` for a session whose mark reads `gone` answers 200 with `{"result":"refused","reason":"session-gone"}` and the sentence "This session was removed from Claude Code, so it can't be resumed or messaged.", for each of the modes `now`, `interrupt`, `decline` and `hold`.
- [ ] For that refused send the fake niwa records no `retask` call, and with mode `hold` no message is added to the held store.
- [ ] The same POST for a session whose mark reads `not_running` or `waiting` is not refused with `session-gone` and runs niwa as before.
- [ ] A held message waiting for a session that turns `gone` is reported on the held loop's next pass with state `returned`, reason `session-gone` and the same sentence, and the fake niwa records no call for it.
- [ ] The task list puts a gone session's held message under `held_elsewhere`, with its returned text and withdraw, and the session's own entry lists no held message.
- [ ] Selecting a gone session in the page shows a paragraph with class `cannot-message` holding the sentence, and no textarea, send buttons or held message appear in the conversation.
- [ ] Selecting a stopped or working session still shows the message box with its textarea.

**Check**: From the repo root run `go test ./...` and see it pass, including the messages-route case in `core/internal/api/api_test.go` that sends each of the four modes to a `gone` session and asserts `refused`/`session-gone` with zero recorded niwa calls, and the `core/internal/held/held_test.go` case that asserts a `gone` session's waiting message comes back `returned`/`session-gone` with no niwa run. Then from `ui/` run `npm run typecheck && npm test` and see it pass, including the App test that renders a selected `gone` session and finds the `.cannot-message` paragraph with the sentence and no `textarea`.

**Dependencies**: Step 1

**Files**: `core/internal/api/api.go`, `core/internal/api/held.go`, `core/internal/held/`, `core/internal/refusal/`, `ui/src/App.tsx`, `ui/test/`

### Step 3: bunki-core can run niwa cleanup for one session, and the guards admit only that shape

**Goal**: bunki-core's niwarun gains `Remove(ctx, root Folder, id SessionID) Answer`, which runs exactly `niwa cleanup --json -- <session-id>` from the session's workspace root and reads niwa's answer by schema (`niwa.cleanup/v1` is removed, `niwa.refusal/v1` with a reason word is refused, anything else unreadable). readonlycheck, the strace allow-list and the scripted call check admit exactly that shape and fail on every planted widening. No route calls `Remove` yet; step 4 adds it.

**Acceptance Criteria**:

- [ ] `core/internal/niwarun/remove.go` defines `SessionID`/`NewSessionID` (accepts `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$` without `..`, so a lowercase UUID passes and a dash-led value, `+`, or an empty value is refused), `RemoveTimeout = 5 * time.Minute`, `Removed Outcome = "removed"`, and `Remove`, which builds one keyed `invocation` literal with args `cleanup --json -- <id.Arg()>` and `dir: root.Arg()`
- [ ] `Remove` answers `Unreadable` without running niwa for a zero `Folder` or `SessionID`; a fake niwa printing `niwa.cleanup/v1` on exit 0 reads `removed`; a `niwa.refusal/v1` with a reason word reads `refused` with that word and the detail cut at `maxDetail`; any other output, a timeout, or a cancelled run reads `unreadable`; niwarun tests pin each, and the run's working folder and argv
- [ ] `Target`, retask and the seven existing niwa shapes are unchanged
- [ ] readonlycheck gains `exactShapes` with niwarun's one entry (`cleanup --json --`, one value from a `SessionID` parameter, `dir` from a `Folder` parameter, a keyed literal, no append, no reassignment); `go run ./core/tools/readonlycheck` passes on the tree and `-self-test` fails every planted violation the design lists (`--discard-unpushed`, `--force`, `--keep-session`, no or two values, no `--json`, a string or `Target` value, appended flag or value, a missing, string or derived `dir`, an unkeyed literal, a literal `exec.CommandContext(ctx, "niwa", "cleanup", ...)`), with the real `Remove` as the passing control and `workspace destroy` still failing
- [ ] The strace matcher gains a `(...)` placeholder matching one argument that doesn't start with `-`, and `niwaShapes` gains `{"cleanup", "--json", "--", "(session)"}`; TestStraceAllowList accepts a UUID and a value holding `+`, refuses `--discard-unpushed`, `--force`, `--keep-session`, a dash-led value, no value, two values, no `--json`, no `--` and `-w /w`, still refuses `workspace destroy --json`, and its clean-trace count goes from eight to nine
- [ ] The fixture writes cleanup answer files for one removed and one refused session; `checkScriptCalls` and the end-to-end "niwa calls" subtest hold every `cleanup` call to exactly `cleanup --json -- <expected id>` in the workspace folder, with a count, and planted call logs with an extra flag or another folder fail
- [ ] CLAUDE.md's niwa shapes list names `cleanup --json -- <session-id>`

**Check**: From the repository root run `go test ./core/...` and see it pass, including the niwarun `Remove` tests and `TestStraceAllowList` with nine clean-trace shapes. Then run `go run ./core/tools/readonlycheck`, `go run ./core/tools/readonlycheck -self-test` and `go run ./core/tools/readonlycheck -self-test-deps` and see each pass, the self-test reporting every planted cleanup violation as caught and the real `Remove` as accepted.

**Dependencies**: Step 2

**Files**: `core/internal/niwarun/remove.go`, `core/internal/niwarun/niwarun_test.go`, `core/tools/readonlycheck/check.go`, `core/tools/readonlycheck/selftest.go`, `core/cmd/bunki-core/e2e_test.go`, `core/cmd/bunki-core/send_test.go`, `core/tools/fixture/`, `CLAUDE.md`

### Step 4: POST /api/tasks/{id}/remove removes a session or reports niwa's refusal

**Goal**: bunki-core gains the route `POST /api/tasks/{id}/remove`. It looks the id up in the task list, calls `niwarun.Runner.Remove` through a `Remover` interface with the session's workspace root and `SessionID`, and answers removed, refused with a sentence from `refusal.RemoveSentence`, or unreadable. Only one removal per session runs at a time. Step 3 already landed `Remove`, `SessionID`/`NewSessionID`, `RemoveTimeout`, the `Removed` outcome, the readonlycheck `exactShapes` rule, the strace `cleanup --json -- (session)` shape, the fixture's cleanup answer files (`RemovedSessionID` removed, `RefusedRemovalID` refused with reason `session-running`), `fixture.CheckCleanupCall`, and the stand-ins `fixture.ScriptCleanups = 0` and e2e `unrunShapes = {cleanupShape}`. This step replaces both stand-ins.

**Acceptance Criteria**:

- [ ] `core/internal/api/remove.go` adds the route and a `Remover` interface (`Remove(ctx, root niwarun.Folder, id niwarun.SessionID) niwarun.Answer`) that `niwarun.Runner` satisfies. The handler calls nothing else in niwarun to remove.
- [ ] The body must be empty or `{}` and at most 64 bytes; anything else is 400 bad-request. An id the task list doesn't hold is 404, and niwa does not run.
- [ ] A 200 answer is `{"result":"removed","declined":[]}`, or `refused` with reason, sentence and detail, or `unreadable` with `UnreadableSentence`. A run cut off by `RemoveTimeout`, or by shutdown inside `ShutdownLimit`, answers unreadable.
- [ ] A listed task whose session id or workspace root doesn't validate as a `SessionID` or `Folder` answers `unreadable` with no niwa run, as the messages route does.
- [ ] On `removed`, the server's memory-only `gone` map entry for the id is dropped; a held message for the id is left alone and shows under `held_elsewhere` once the session isn't listed.
- [ ] A second removal of a session while one is running is refused with reason `removal-running` and doesn't run niwa again. The removing set is cleared when the run ends, whatever the outcome.
- [ ] After any answer, the next task-list read is fresh. The cached `sharedRead` result is cleared only if it started before the removal ended.
- [ ] `refusal.RemoveSentence` maps each reason word in the design's table (removal-running, session-running, unpushed-work, instance-shared, instance-in-use, removal-gate, cleanup-incomplete, removal-record-unwritten, short-id-shared, ambiguous-target, unknown-target, state-unknown, invalid-record, concurrency, agent-unsupported, workspace-unknown, not-in-workspace, usage) to its sentence. An unknown word gets the general sentence. A test pins each one.
- [ ] `fixture.RunScript` ends by removing one session (removed) and one more (refused). `fixture.ScriptCleanups` becomes 2, `cleanupShape` leaves e2e `unrunShapes`, and the end-to-end "niwa calls" subtest and the strace run see exactly two cleanup calls in the exact shape from the workspace folder.
- [ ] The sentinel run still passes. `go run ./core/tools/readonlycheck` still reports no violation, and `-self-test` still catches every plant.

**Check**: From the repository root, run `go test ./core/...` and see it pass. That includes the api route tests for body limits, 404, removal-running, shutdown, timeout-as-unreadable and a fresh list read, and the end-to-end run with two cleanups. Then run `go run ./core/tools/readonlycheck`, `-self-test` and `-self-test-deps`, and see each pass.

**Dependencies**: Step 3

**Files**: `core/internal/api/remove.go`, `core/internal/api/remove_test.go`, `core/internal/api/api.go`, `core/internal/refusal/refusal.go`, `core/internal/refusal/refusal_test.go`, `core/tools/fixture/script.go`, `core/cmd/bunki-core/e2e_test.go`, `core/cmd/bunki-core/main.go`

### Step 5: the conversation header's Remove session button removes the session after a confirm

**Goal**: The page gains the removal step 4's route serves. The conversation header of every listed session has a "Remove session" button that opens an in-page confirmation, following the forget-a-make confirm in `MakeView.tsx` (a `role="alertdialog"` with the sentence and two buttons; no `window.confirm`). Confirming posts `{}` to `POST /api/tasks/{id}/remove` through a new `removeSession` in `ui/src/api.ts`. On `removed` the window goes home and reads the session list at once; on `refused` the header shows bunki-core's sentence and niwa's detail and leaves the session as it was; on `unreadable` or a request the page can't read, it says it can't tell and reads the list. Every new word says "session".

**Acceptance Criteria**:

- [ ] `ui/src/api.ts` gains `removeSession(fetchFn, id): Promise<RemoveResult>`, posting `{}` with the credential and Origin rules the other acting calls use, and reading `removed`, `refused` (with `sentence` and `detail`) and `unreadable`; a network failure, a non-200 answer other than 401 or 403, or a body it can't read reads as `unreadable`, and 401 or 403 takes the existing credential-refusal path (`onRefused`).
- [ ] `ui/src/Conversation.tsx` shows a "Remove session" button in the conversation header of every listed session, gone ones included, and hides it while the connection is lost. Its state is `idle | confirming | removing | refused | unknown`.
- [ ] Pressing it opens a `role="alertdialog"` under the header reading "Remove <rail name>? niwa removes this session's instance folder and its Claude Code entry. Sessions it started stay. If the instance holds work that isn't pushed, niwa refuses and nothing is removed." with "Remove session" and "Cancel" buttons; Cancel and Escape close it and send no request.
- [ ] After confirming, the dialog reads "Removing the session…" and the header's button is disabled until the answer; one confirm sends exactly one request.
- [ ] On `removed` the window calls `goHome()` and starts a session-list read at once.
- [ ] On `refused` a notice under the header shows the core's sentence and, under it in mono, niwa's detail as text; the session's row, mark and message box are unchanged and the button is offered again.
- [ ] On `unreadable`, or a request that doesn't reach the core or answers something the page can't read, the notice says "bunki can't tell whether the session was removed. Check the session list." and the page starts a list read; if the session is still listed the button is offered again, and if not the conversation shows the existing "This session is no longer listed."
- [ ] `ui/src/App.tsx` passes the conversation the session's rail name, `goHome`, a callback that reads the list now, and `onRefused`.
- [ ] Any new colour rule uses tokens only; a refusal notice's danger colour sits on a selector listed in `DANGER_CLASSES` in `ui/scripts/css.mjs`. `npm run lint` and `npm run contrast` pass.
- [ ] Page tests cover each answer (`removed`, `refused`, `unreadable`, a network failure, 401), Cancel, Escape, the disabled button while removing, and the hidden button while the connection is lost; `ui/test/words.test.tsx` renders the dialog and the notices and passes.
- [ ] CLAUDE.md says the conversation header offers "Remove session" with its in-page confirm and what each answer does.

**Check**: From `ui/` run `npm ci --ignore-scripts`, `npm run typecheck`, `npm run lint`, `npm run contrast` and `npm test`, and see each pass, including the new removal tests and `words.test.tsx`. Then from the repository root run `go test ./core/...` and see it pass (wordcheck reads bunki-core's sentences, which this step doesn't change).

**Dependencies**: Step 4

**Files**: `ui/src/api.ts`, `ui/src/types.ts`, `ui/src/Conversation.tsx`, `ui/src/App.tsx`, `ui/src/styles.css`, `ui/scripts/css.mjs`, `ui/test/`, `CLAUDE.md`

## Implementation Sequence

The steps run in order, 1 to 5, in one pull request. Step 3 needs nothing from steps 1 and 2 and could run beside them, but runs after them so the branch builds in one order. The plan's owner details step 3 after step 2's work reaches its terminal, and each later step the same way.
