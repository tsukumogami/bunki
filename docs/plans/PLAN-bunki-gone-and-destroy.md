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

Removal runs `niwa cleanup --json -- <session-id>` from the workspace root, and readonlycheck, the strace allow-list and the scripted call check accept exactly that shape while their planted violations fail.

### Step 4: POST /api/tasks/{id}/remove removes a session or reports niwa's refusal

The removal route answers removed, refused with its sentence, or unreadable, one removal per session at a time, proven end to end against the scripted niwa.

### Step 5: the conversation header's Remove session button removes the session after a confirm

A confirm dialog runs the removal, goes home on removed, and shows niwa's refusal or the can't-tell sentence otherwise.

## Implementation Sequence

The steps run in order, 1 to 5, in one pull request. Step 3 needs nothing from steps 1 and 2 and could run beside them, but runs after them so the branch builds in one order. The plan's owner details step 3 after step 2's work reaches its terminal, and each later step the same way.
