---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-window-waits.md
milestone: "the window shows what each stopped session waits for"
step_count: 6
---

# PLAN: window-waits

## Status

Active

## Scope Summary

bunki-core gains three pinned, read-only koto reads (a session's wait by harness id, a raiser's wait by name, and a session's mode) behind three bounded routes. The page turns those reads into a mark and a line for each stopped session and a stop mark for each need. The desktop main process raises one deduplicated notification when a need becomes stopped-on while no bunki window has focus. The fake koto stands in for the koto release the reads need until that release lands.

## Decomposition Strategy

Walking skeleton. Step 1 takes one stopped session on the fixture workspace, whose fake koto answers with an armed `checks` wait, and shows "Waiting on checks: build, lint" in its rail row. On the way it crosses the harness wait read in kotorun, the read-only and strace guards that admit the new shape, the status mapping in `core/internal/waits`, `GET /api/tasks/{id}/wait`, the keyed poller and `sessionWait`. Step 2 widens that read to every lead kind, the new "Waiting" mark and every answer that can't tell. Later steps add the mode read and the Unarmed mark, the raiser reads and need stop marks, the desktop notification, and the load bounds, each built on the read path step 1 proves.

## Steps

### Step 1: a stopped session waiting on checks shows "Waiting on checks: build, lint" in its rail row

**Goal**: A listed session marked Your turn, whose fake koto answers `wait show --harness-session <id> --format v1` with an armed `checks` wait (checks `build` and `lint`, `met: "unknown"`), shows "Waiting on checks: build, lint" as a second line in its rail row. This is the walking skeleton for wait lines, and it runs end to end on the fixture workspace with the fake koto. On the core side it crosses kotorun's `HarnessID`/`HarnessIDFor` and `WaitByHarness`, the read-only check's exact shape (including the longest-match `exactShapeOf`), the strace sentinel's `kotoShapes`, `core/internal/waits` mapping koto's answer to `bunki.wait/v1`, and `GET /api/tasks/{id}/wait` with its own `WaitSlots = 4` shared reads. On the page side it crosses the fake koto's `wait.*` and `wait-at/<value>/` answer files, the keyed poller grown from `needsPoll.ts`, `sessionWait` in `ui/src/waits.ts` for a `checks` lead, and the row's second span. The by-name raiser read, the mode read, the other lead kinds' words, the new marks, stop marks and the notification stay out of this step.

**Acceptance Criteria**:

- [ ] After `fixture.EndTurn`, with the fake koto's `wait.stdout.txt` holding `{"v":1,"session":"anchor-<fixture session id>","armed":true,"reason":"koto","wait":{"id":"w1","source":"koto","recorded_at":"2026-12-17T20:40:00Z","activity_hook":"seen","items":[{"kind":"checks","checks":["build","lint"],"met":"unknown"}],"ended_at":null},"needs":[]}`, `GET /api/tasks/<fixture task id>/wait` answers 200 with `"status":"ok"`, `"armed":true`, `"reason":"koto"`, `"session":"anchor-<fixture session id>"` and that one `checks` item unchanged. The body validates against `schema/bunki.wait.v1.json`, and the schema refuses the same body with `status` taken out or set to `running`.
- [ ] That read leaves exactly one new line in `koto-calls.log`: arguments `wait show --harness-session 7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b --format v1`, working folder `/`, and `KOTO_SESSION_BACKEND=local` as its only `KOTO_SESSION_` variable, even though bunki-core was started with `KOTO_SESSION_E2E_CANARY` set.
- [ ] Before the turn ends, while the task list marks the fixture task Working, the same route answers 200 `{"status":"not_stopped"}`. A task id niwa doesn't list answers 404, and a request without the credential answers 403. None of the three adds a `wait` line to `koto-calls.log`.
- [ ] A listed, stopped session whose id passes niwa's rule but not koto's token rule (for example one holding a `.`) answers `{"status":"unreadable"}` and adds no line to `koto-calls.log`. `go test ./core/internal/kotorun` shows `HarnessIDFor` giving the zero value for a dotted id, a 129-character id and an id starting with `-` or `_`, and `WaitByHarness` returning `ErrNoHarness` for the zero value with the fake koto's log still empty.
- [ ] The route maps koto's other answers to their closed status, and only `ok` carries more than `status`: exit 2 reads `{"status":"update_koto"}`; exit 1 with `{"v":1,"error":{"code":"no_anchor"}}`, exit 3, `"v":2`, an unknown `reason`, a non-boolean `armed`, a body over 1 MiB and a koto still running at 3 seconds all read `{"status":"unreadable"}`; and a wait in effect with `"activity_hook":"unseen"` reads `{"status":"unconfirmed"}`. koto's strings reach the page escaped by `shown`, so a check name holding U+202E arrives as `\u202e`.
- [ ] With `wait.sleep.txt` holding 1, three wait requests for one session made while its read runs share one koto run and all three get the same answer. With 4 stopped sessions' reads holding every wait slot, a fifth session's wait request answers 503 within 500 ms, while a needs read and a steps read for that fifth session still answer 200.
- [ ] `go run ./core/tools/readonlycheck` passes on the real tree with no findings. `go run ./core/tools/readonlycheck -self-test` prints `readonlycheck: self-test passed, every planted violation was caught`, with a `caught:` line for each planted wait-read variant: an added `--dialog-text` after the id, a changed word (`wait list`), a plain string, a `Dir` and an `Anchor` passed as the value, a `HarnessID` literal built outside `HarnessIDFor`, a `dir:` other than `RootDir`, and an added `KOTO_SESSION_` variable. A further plant that lists a shorter `wait show` shape ahead of the harness form still has the `--dialog-text` variant caught and the unchanged harness-form call pass.
- [ ] `go test ./core/cmd/bunki-core -run '^TestStraceAllowList$'` passes with `wait show --harness-session <id> --format v1` admitted for a token-rule id. The same shape is refused with an id starting with `-`, an id holding `.`, `--dialog-text x` added, and `--format v1` left off.
- [ ] `sessionWait` gives kind `other` and the line `Waiting on checks: build, lint` for a Your-turn session whose wait answer is that `ok` armed `checks` wait. A Working session with the same answer gives kind `none` and no line (unit test under `npm test` in `ui/`).
- [ ] In the rail test, `App` is drawn against a fake fetch that lists one Your-turn session and one Working session and answers that session's `/api/tasks/<id>/wait` with the `ok` checks wait. Within one 5-second cycle, the Your-turn row's button carries a second span reading `Waiting on checks: build, lint`, and the button's accessible name includes that text. The Working row has no second span, and the page makes no wait request for it.
- [ ] The keyed poller asks each stopped session's wait at most once per 5-second cycle, never has more than 4 wait requests in flight, and retries a 503 once after 1 second. The needs poller keeps its 2 in flight, and the existing `needs.test.ts` and `lineage.test.tsx` cases pass unchanged.

**Check**: From the repo root, run `go build -o /tmp/bunki-core ./core/cmd/bunki-core && BUNKI_CORE_BIN=/tmp/bunki-core go test ./core/cmd/bunki-core -run '^(TestEndToEndWait|TestStraceAllowList)$' -v`. `TestEndToEndWait` runs the built binary on the fixture with the fake koto: it reads the route while the task is Working, ends the turn, reads it again and then reads `koto-calls.log`. Look for `--- PASS: TestEndToEndWait` (not `--- SKIP`) with the `ok` answer logged, and `--- PASS: TestStraceAllowList`. Then run `go run ./core/tools/readonlycheck -self-test` and look for `readonlycheck: self-test passed, every planted violation was caught`. Finally, run `npm test` in `ui/` and look for an `ok` line naming the rail test for the checks wait line, ending with `# fail 0`.

**Dependencies**: None

**Files**: `core/internal/kotorun/kotorun.go`, `core/internal/waits/`, `core/internal/api/waits.go`, `schema/bunki.wait.v1.json`, `core/tools/readonlycheck/`, `core/tools/fakeniwa/main.go`, `core/tools/fixture/fixture.go`, `core/cmd/bunki-core/e2e_test.go`, `core/cmd/bunki-core/send_test.go`, `ui/src/api.ts`, `ui/src/poller.ts`, `ui/src/waits.ts`, `ui/src/TaskList.tsx`, `ui/src/App.tsx`, `ui/test/rail.test.tsx`, `ui/test/waits.test.ts`

### Step 2: every stopped session's mark and line follow its wait, and a read that can't tell says so

**Goal**: Step 1 drew one wait line, for a checks lead. This step covers every row of the wait read's status table and the first four of `sessionWait`'s rules. In bunki-core, each koto answer maps to `ok`, `unconfirmed`, `unreadable` or `update_koto`, and only `ok` carries koto's fields. On the page, every lead kind gets its words in lead order, along with " +N more", the 120 code point cut, harness holds, Working sessions with no line, and the three "Can't tell what it waits for" lines. The step also adds the new "Waiting" mark, carries the line into the conversation header and the band's tree heading, and gives the selected session's header the full item list. Until later steps add the mode read, an `ok` answer that is `armed: false`, or whose wait is null or ended, counts as pending. The session then keeps its harness mark (gold "Your turn") and shows no wait line, and a top with no item stays under "Turn ended". The mode read, the "Unarmed" mark, raiser reads, need stop marks, the narrowed "Turn ended" and the notification belong to later steps.

**Acceptance Criteria**:

- [ ] `GET /api/tasks/{id}/wait` for a listed "Your turn" session answers, through the fake koto's wait files: `{"status":"update_koto"}` for exit 2; `{"status":"unreadable"}` for exit 1 with `unknown_session` or `no_anchor`, for exit 3 with `store_unreadable`, for an answer that isn't a JSON object, for one with an `error` member, for `"v":2`, for a `reason` outside koto's eight, and for `armed` that isn't a boolean; `{"status":"unconfirmed"}` for a wait in effect (`ended_at` null) with `activity_hook: unseen`; and `ok` with `armed`, `reason`, `wait` and `needs` for `wait: null`, for an ended wait (even one marked `unseen`), and for `session: null`. No status other than `ok` has any member besides `status`.
- [ ] An `ok` answer whose `session` item names `anchor-<id>` of a listed session carries that session's task id beside the name. An item of a kind bunki doesn't know (say `"kind":"webhook"`) still answers `ok` with the item kept. A Working session answers `{"status":"not_stopped"}`, and the fake koto's `koto-calls.log` shows no new call.
- [ ] Each lead kind shows its line in the rail row: "Waiting on you: Ask Pick a port" (the kind word and need text from the needs answer, or "Waiting on you: Ask" when no ok needs answer holds that need), "Waiting for your next instruction", "Waiting on fix-docs" for one session listed as fix-docs (koto's name when it isn't listed), "Waiting on 3 sessions", "Waiting on checks: build, lint", "Waiting on a background task", "Waiting on: deploy-done" for an event, and "Waiting on: webhook" for an unknown kind.
- [ ] A `time` lead at 14:30 local time today reads "Waiting until 14:30", and one on another day reads "Waiting until 18 Dec 14:30". The pure tests pin the time zone and the clock to show both.
- [ ] With unmet items of several kinds the lead follows the order need, next-instruction, session, checks, task, time, event, then other kinds, whatever koto's order. An item with `met: "unknown"` counts as unmet, one with `met: true` is skipped, and the line ends " +2 more" when two other unmet items remain. A `need` item naming three needs reads its first open one, and the other two don't count toward " +N more".
- [ ] A line longer than 120 code points (a 300-character check name, or a run of emoji) is cut to exactly 120 code points ending "...". When an escape such as `\u202e` would straddle the cut, the cut drops the whole escape and never ends inside one.
- [ ] A need lead or a harness hold shows the gold "Waiting on you" mark. A next-instruction lead shows the gold "Your turn" mark. Any other armed lead (session, checks, task, time, event, unknown kind) shows the new "Waiting" mark: a ring with a clock hand in the idle colour, never gold. A session whose need lead shows "Waiting on you" adds no harness-wait item to the band, and the band's count is the same as with no wait answer.
- [ ] A session the harness holds keeps "Waiting on you" whatever its wait answer says, `update_koto` and `unreadable` included. Its line is the tagged need's line ("Waiting on you: Ask Pick a port") when `dialog_needs` names a need an ok needs answer holds. Otherwise it reads "Permission prompt", "Question" or "Dialog" by hold kind.
- [ ] A stopped session with no hold keeps its harness mark when its wait answer is `update_koto`, `unreadable` or `unconfirmed`, and reads "Can't tell what it waits for. Update koto to read it.", "Can't tell what it waits for" or "Can't tell what it waits for (its record can't be confirmed)" in turn. A failed request and an armed wait with no unmet item read "Can't tell what it waits for" too. None of them shows the "Waiting" mark.
- [ ] A session marked Working shows no wait line and its Working mark, even when the last wait answer the page holds is `ok` and armed with a checks lead. An `ok` answer that is `armed: false`, or whose wait is null or ended, shows the harness mark and no line, and so does a stopped session whose first wait answer hasn't arrived.
- [ ] The wait line is in the rail row's button, so the row's accessible name holds the name, the mark word once and the line, and Tab reaches it. The conversation header shows the session's wait mark and its line under the title, with `aria-labelledby` covering title, mark word and line. The band's tree heading for a top with a wait line carries that line.
- [ ] The selected session's header lists every item in the line words: unmet items first, then met ones ending " (done)", each group in lead order. It ends "Recorded 5m" for a `recorded_at` five minutes before now, in the rail's age form. A session that isn't selected shows only its one line.
- [ ] The mark test's shape comparison now covers eight drawings and still finds every one distinct (gone and refused stay the one shared pair). `contrast.json` holds the "Waiting" mark's colour on every surface it's drawn on, and `npm run contrast` passes in light and dark. `npm run lint`'s self-test fails a planted rule that gives the "Waiting" mark's class a gold token.
- [ ] The words test passes with "Waiting on a background task" rendered, the only place "task" may appear, and it still catches a "task" planted anywhere else.
- [ ] A wait answer never moves a row. A cycle that brings the same answers leaves the rail's order and the band's order and count unchanged. So does a cycle where a session's wait read fails, can't tell or hasn't answered after an earlier `ok`: its row stays where the last good read placed it, and only its mark and line change, to the harness mark and the can't-tell words. Every sort the step adds or touches ends in a stable, total tie-break: rail order, then age, then koto's order, then the id. A test in `waitlines.test.tsx` draws the rail and band twice with identical answers, and again with one answer turned `unreadable`, and checks the order and count each time.

**Check**: From the repo root, run `go test -run 'TestWaitFixtures|TestWaitRoute' -v ./core/cmd/bunki-core`. Each status row above is its own `t.Run` (named after the koto answer, such as "exit 2 is update_koto", "exit 3 is unreadable", "v 2 is unreadable", "unseen wait in effect is unconfirmed", "ended wait is ok", "Working session is not_stopped without koto"), and the run should end in `ok`. Then, in `ui/`, run the step's named test files the way `scripts/test.mjs` does: bundle with esbuild and run under `node --test`. The files are `sessionwait.test.ts` (or step 1's `waits.test.ts`, extended) for each kind, order, " +N more", cut and time form; `waitlines.test.tsx` for the rail row, header, band heading, holds, Working, can't-tell lines and the stable order; and `mark.test.tsx`, `words.test.tsx`, `rail.test.tsx`, `needs.test.ts` and `lineage.test.tsx`, which keep their names. Look for `# fail 0`. Then run `npm run lint` and `npm run contrast`, and both should exit 0. The unfiltered `npm test` and `go test ./...` runs are held for the host's turn, which the session that started the step schedules.

**Dependencies**: Step 1

**Files**: `core/internal/waits/`, `core/internal/api/waits.go`, `core/cmd/bunki-core/waits_test.go`, `core/tools/fakeniwa/main.go`, `core/tools/fixture/fixture.go`, `ui/src/waits.ts`, `ui/src/Mark.tsx`, `ui/src/TaskList.tsx`, `ui/src/Conversation.tsx`, `ui/src/Band.tsx`, `ui/src/lineage.ts`, `ui/src/App.tsx`, `ui/src/styles.css`, `ui/contrast.json`, `ui/scripts/css.mjs`, `ui/test/sessionwait.test.ts`, `ui/test/waitlines.test.tsx`, `ui/test/mark.test.tsx`, `ui/test/words.test.tsx`

### Step 3: an unarmed stop reads as a fault only when the mode read says the session isn't interactive

The mode read and its route and slots, the Unarmed mark in the danger colour with its reason lines, "Turn ended" for an interactive stop, and the collapsed node's unarmed count.

### Step 4: each need in the band says whether its raiser is held up on it, in the new order

The raiser-name map, the by-name wait read and its route, the Holding up and Not holding up marks, the new order within a tree and the narrowed "Turn ended".

### Step 5: a need that becomes stopped-on while no bunki window has focus raises one desktop notification

The need text for notifications, the preload bridge, the main-process state machine and notifier, the click that selects the raiser, "Notifications are off", and the notification lint's exact allow-list.

### Step 6: twenty trees with forty stopped sessions keep every change inside ten seconds

The scripted session through the fake koto, the promptness additions for a wait appearing and leaving, and the load run whose koto call log shows the slot and time bounds.

## Implementation Sequence

The steps run in order. Step 1 comes first and step 2 builds on it. Once step 2 is done, steps 3 and 4 can run beside each other, since the mode read and the raiser reads touch different routes and marks. Step 5 needs step 4's need stop marks, and step 6 measures everything before it, so it runs last.
