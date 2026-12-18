---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-window-presence-mode.md
milestone: "window presence and the session mode"
step_count: 5
---

# PLAN: window presence and the session mode

## Status

Active

## Scope Summary

bunki holds a koto presence lease on the session the owner is actually in from a bunki window, and lets it lapse on its own by every route. The page works out presence from the open conversation, window focus and recent input and tells bunki-core, which takes, renews and releases the lease through three new koto shapes that the guards admit exactly. This plan covers the design's first three phases (the koto shapes and their guards, the presence loop and `POST /api/presence`, the page tracker and its notice) and lands them in one pull request.

Two parts of the design are out of scope here and stay follow-up work. The auto launch (the design's fourth phase: the start condition readers, `start.go` choosing the dispatch form, pending launches in the loop, and the raised niwa minimum) waits for a niwa release that carries the mode question from tsukumogami/niwa#1192. The walks against a real koto and the `CLAUDE.md` State update (the fifth phase) come after it. Step 5 leaves the seam for that work: the launch shape and the dispatch form without `--interactive` exist and pass the guards, but nothing chooses them yet, so every window start keeps `--interactive`.

## Decomposition Strategy

Walking skeleton. Step 1 sends one `present` and one `left` to a running bunki-core on the fixture workspace and watches the fake koto receive the lease take and the release. That run crosses the new route, the presence table and loop, the two lease shapes in `kotorun`, and the readonlycheck and strace guards that admit them. Step 2 adds the page side that sends those words for real, and the later steps harden the loop (renewal, cutoffs, session-id changes, shutdown) and add the launch shape the follow-up work will use.

## Steps

### Step 1: a present word holds a koto lease on the open session and a left word releases it

**Goal**: A `POST /api/presence` from the page now reaches a presence table and a one-second loop in bunki-core, which takes a 120-second koto lease on the open task's session and releases it when the page says `left`. The skeleton runs end to end on the fixture workspace with the fake koto, crossing the route, the loop, the two new koto runs and the guards that admit them.

**Acceptance Criteria**:

- [x] After `{"workspace":<fixture root>,"task":<fixture task>,"state":"present"}`, the fake koto's log records `session mode lease <session id> --holder bunki:<16 lower-case hex> --for 120`, run from `/`, and the holder matches SHA-256 of the clean workspace root
- [x] That run's recorded environment holds `KOTO_SESSION_BACKEND=local` and no `CLAUDE_CODE_SESSION_ID`, no `KOTO_ANCHOR` and no other `KOTO_SESSION_` variable, even when bunki-core itself was started with all three set
- [x] A following `left` for the same task makes the fake koto record `session mode lease <session id> --holder <same holder> --release`, from `/`, within 5 seconds
- [x] `present` with `"task":null` answers 400 with code `bad-request`, and the fake koto records no lease run
- [x] A workspace niwa doesn't list, or a task absent from that workspace's latest listing on this host, is refused with a 4xx error and no koto run
- [x] The answer is `{"lease":"held"}` once a take succeeds, `{"lease":"pending"}` before the first take and when koto answers `{"error":{"code":"no_anchor"}}` with exit 2, `{"lease":"failed"}` for any other refusal, a time-out or unreadable output, and `{"lease":"none"}` after `left`
- [x] `go run ./tools/readonlycheck -self-test` prints `readonlycheck: self-test passed`, and reports each planted lease variant as caught: `--for 60`, no `--for`, an added flag, a holder literal, a `session mode set`, a `session mode activity`; the real tree still passes with no findings
- [x] `go test ./cmd/bunki-core -run TestStraceAllowList` passes with both lease shapes admitted, and fails a planted lease run whose environment carries `CLAUDE_CODE_SESSION_ID`
- [x] The desktop tool check lists koto 0.55.x as too old with 0.56.0 as the minimum, and accepts 0.56.0 (`npm test` in `desktop/`)

**Check**: from `core/`, run `go build -o /tmp/bunki-core ./cmd/bunki-core && BUNKI_CORE_BIN=/tmp/bunki-core go test ./cmd/bunki-core -run '^TestEndToEndPresenceLease$' -v`; the test posts `present` then `left`, reads `koto-calls.log`, and the output shows `--- PASS: TestEndToEndPresenceLease` (not `SKIP`), with the `present` answer `{"lease":"held"}`.

**Dependencies**: None

**Files**: `core/internal/presence/`, `core/internal/api/presence.go`, `core/internal/kotorun/kotorun.go`, `core/cmd/bunki-core/main.go`, `core/cmd/bunki-core/e2e_test.go`, `core/cmd/bunki-core/trace_test.go`, `core/tools/readonlycheck/`, `core/tools/fixture/`, `desktop/src/main/toolkit.ts`

### Step 2: the open conversation in a focused, recently used window reads as present, and a failed lease shows a notice

**Goal**: The page tells bunki-core whether the owner is in the open session. A session counts as present while its conversation is open (picked from the rail, opened from the band or the home view, or opened after a start), the window has focus, and the last trusted key, press, wheel or moved pointer is under 300 seconds old. When bunki-core answers that the lease for the open task failed, the conversation says so.

**Acceptance Criteria**:

- [x] Opening a conversation in a window that has focus at load posts `{"workspace":<root>,"task":<id>,"state":"present"}` to `POST /api/presence` with the credential header; opening one in an unfocused window posts `away`, and focus coming back posts `present`
- [x] While present, the page posts `present` again every 10 seconds, and no beat is posted while the state is `away` or after `left`
- [x] A `blur` posts `away` at once and stops the beat
- [x] With no counted input for 300 seconds the page posts `away` at the 300-second mark; a later trusted key, press, wheel or moved pointer posts `present` again
- [x] Input that arrives while the window lacks focus doesn't count, and a `keydown` or `pointerdown` that arrives while unfocused doesn't keep presence after focus returns past the 300-second mark
- [x] Agent output streaming into a focused, untouched window doesn't keep presence: `scroll` events, `pointermove` events at an unchanged screen position, and events with `isTrusted` false all leave the 300-second mark where it was, so `away` is still posted on time
- [x] Selecting another session posts `left` for the old task before `present` for the new one; going to the home view posts `left` for the open task and nothing more until a conversation opens again
- [x] On `pagehide` the page posts `left` for the open task with `keepalive: true` and the credential header
- [x] A post is sent only on a change of state or task, plus the beat; a second `focus` while already present sends nothing extra
- [x] When an answer for the open task is `{"lease":"failed"}`, the conversation shows "bunki can't tell koto you're here, so this session may be treated as unattended"; a later `held` answer removes it, `pending` and `none` never show it, and a failed answer for a task no longer open doesn't show it on the one that is
- [x] A refused or unreadable answer from the route (step 1's 400 `bad-request`, 404 `workspace-unknown` or `session-unknown`, 503 `workspaces-unreadable`, `sessions-unreadable` or `presence-unavailable`, or no answer at all) neither shows nor clears the notice and stops nothing: the next change or beat posts again; a 401 or 403 takes the page's existing credential path
- [x] The tracker's posts go through one helper in `ui/src/api.ts`, like `removeSession`, carrying the credential header; every word the notice shows says "session", never "task" (`ui/test/words.test.tsx` passes)

**Check**: Run `npm test` in `ui/` (it runs `node scripts/test.mjs`, which bundles `ui/test/*.test.ts(x)` and runs them under `node --test`). The presence tests drive focus, blur, input events and timers through fakes and record every request to the fake core. Look for the presence tests by name in the output and a final summary with `# fail 0`.

**Dependencies**: Step 1

**Files**: `ui/src/presence.ts`, `ui/src/App.tsx`, `ui/src/Conversation.tsx`, `ui/src/api.ts`, `ui/test/presence.test.tsx`, `ui/test/dom.ts`

### Step 3: a lease is renewed every 40 seconds while the owner stays, lapses when the page says away or goes quiet for 30 seconds, and follows the session id when it changes

**Goal**: The presence table in `core/internal/presence` keeps the lease alive only while the evidence of presence lasts. While the page says `present` and its last word is under 30 seconds old, the loop renews the holder's lease every 40 seconds from the start of the last successful take. `away`, or a last word 30 or more seconds old, stops renewal so the lease lapses on koto's clock. At each renewal the loop resolves the task's session id from the listing again, and when it has changed (a resume or a cleared context) the old id is released and the new one taken. The page from step 2 already says `present` every 10 seconds while present, says `away` with the task still named, and says `left` for the old task before anything for a new one, so nothing on the page changes here. The route stops refusing a `left` or `away` that names the holder's held task once that task has dropped off the listing, so its release still runs.

**Acceptance Criteria**:

- [x] On a fake clock with the page saying `present` every 10 seconds, the fake koto records a take at 0 s and one more at each 40 s after the last successful take started (40, 80, 120 s), each `session mode lease <id> --holder <holder> --for 120`, and no take between them
- [x] A take answered `pending` (no anchor) is tried again on the next tick, and the 40-second renewal clock starts from the first take that answered `held`
- [x] After `away`, no take starts at or after the next tick, and none at the 40-second mark; a later `present` takes on the next tick, within 1 second
- [x] With no word for 30 seconds after the last `present`, no take starts from then on; a `present` after that takes on the next tick
- [x] A take already running when `away` arrives, or when the 30-second cutoff passes, finishes and its `held` is recorded; nothing kills it and no renewal follows it
- [x] A take or renewal that answers `failed` makes the next answer `{"lease":"failed"}` and is tried again at the next renewal, 40 seconds after that take started (or on the next tick when the task or state changes); a later `held` makes the answer `held` again; one that answers `pending` is tried on the next tick
- [x] When the listing names a different session id for the open task at a renewal, the fake koto records a release of the old id and a take of the new one, with the same holder, and the answer stays `held` once the new take holds
- [x] A task the listing names with no session id stays `pending` and is looked up again on each tick, and the listing is read only when presence for the task starts, at each renewal and while a take is pending, never on every tick of a held lease
- [x] At most one take and one release are in flight per holder at any tick: a slow fake take or release (held open across several ticks) never has a second of its kind started beside it
- [x] A holder's entry is dropped once it holds no lease and its last word is 30 or more seconds old, as well as after `left`
- [x] `left` or `away` naming the task the holder holds a lease on is accepted by `POST /api/presence` after that task has dropped off the listing, and the fake koto records the release; the same word naming any other task absent from the listing is still refused with 404 `session-unknown` and no koto run; `present` is always checked against the listing
- [x] Each row of the design's bound table that this step covers holds on the fake clock: focus lost or idle leaves no take started after the change, so the lease is gone 123 s after it; a page that stops speaking leaves no take started after last word + 30 s

**Check**: from `core/`, run `go test ./internal/presence ./internal/api -run 'Presence|Renew|Lapse|Cutoff|Session' -v`. The presence tests drive a fake clock and the harness's tick by hand and read the fake koto's recorded runs; the output shows each renewal, cutoff, session-change and listing-bypass test by name as `--- PASS` and ends with `ok` for both packages.

**Dependencies**: Step 2

**Files**: `core/internal/presence/presence.go`, `core/internal/presence/presence_test.go`, `core/internal/api/presence.go`, `core/internal/api/presence_test.go`

### Step 4: shutdown releases every held lease inside the quit limit, and no lease is taken once bunki-core's context ends

**Goal**: When bunki-core's context ends (an interrupt, a quit, or standard input closing because the main process died), the presence loop starts no take, waits for the takes and releases in flight, and then releases every lease the table holds or has queued, all at once, on a fresh context bounded so that bunki-core still exits within `api.ShutdownLimit` (3 seconds). Today `Run` waits on `runs` and returns: a lease still held then lapses on koto's clock, and a take that finished after the context ended, or a release queued but not yet started, is run by no later tick. `main.go`'s comment ("a lease still held then lapses on koto's clock") changes to say the leases are released at shutdown.

**Acceptance Criteria**:

- [x] With a lease held (the fake koto answered the take), cancelling the loop's context makes the fake koto record `release <session id> <holder>` for that session before `Run` returns, and `Run` returns within `api.ShutdownLimit`
- [x] With two workspaces' holders each holding a lease, shutdown releases both, and the releases run at the same time (with a release fake that takes 1 s each, both finish and `Run` returns in under 2 s)
- [x] A release already queued but not started when the context ends (the page said `left` or switched task, with no tick since) is run at shutdown
- [x] A take in flight when the context ends is not killed by the shutdown path before it answers. If it comes back `held`, its session is released at shutdown; if it doesn't come back within the bound, nothing waits past `api.ShutdownLimit`
- [x] After the context ends, no `session mode lease ... --for 120` starts: a `present` recorded after cancellation, and any tick after it, start no take (the fake koto records none)
- [x] A release fake that blocks past the bound is cut off and `Run` still returns within `api.ShutdownLimit`; the cut-off release isn't retried
- [x] The shutdown releases use the same exact koto shape the guards already admit (`session mode lease <id> --holder bunki:<16 hex> --release`, from `/`, with no `CLAUDE_CODE_SESSION_ID`, `KOTO_ANCHOR` or other `KOTO_SESSION_` variable), so `go run ./tools/readonlycheck` and `TestStraceAllowList` need no new shape
- [x] End to end: bunki-core started on the fixture workspace, sent `present` until the fake koto records the take, then interrupted (or its standard input closed), records the release in `koto-calls.log` and exits within `api.ShutdownLimit`

**Check**: from `core/`, run `go test ./internal/presence -run 'Shutdown' -v`; the shutdown tests cancel the loop's context with leases held, queued and in flight, read the fake koto's recorded runs, and time `Run`'s return, and the output shows each by name as `--- PASS`, ending with `ok`. Then run `go build -o /tmp/bunki-core ./cmd/bunki-core && BUNKI_CORE_BIN=/tmp/bunki-core go test ./cmd/bunki-core -run '^TestEndToEndPresenceLease$' -v` and see the release recorded after the interrupt, with `--- PASS` (not `SKIP`).

**Dependencies**: Step 3

**Files**: `core/internal/presence/presence.go`, `core/internal/presence/presence_test.go`, `core/cmd/bunki-core/main.go`, `core/cmd/bunki-core/e2e_test.go`

### Step 5: the launch write and the dispatch form without --interactive are admitted exactly by the guards, with nothing yet choosing them

**Goal**: The seam the held-back auto launch builds on exists and passes every guard, while nothing in bunki-core chooses it yet. `kotorun` gains `LaunchTime`, made only by `LaunchTimeOf(time.Time)` (UTC, milliseconds, `Z`), and `Launch(ctx, id niwarun.SessionID, at LaunchTime)`, which runs `koto session mode launch <id> --mode auto --by person --at <at> --label dispatch` from `/` with `kotorun.Env`, the same way `Lease` and `Release` do. `niwarun.DispatchRequest` gains `Auto`; when it is set, `Dispatch` runs the same four argument lists (name and skill, name only, skill only, neither) with `--interactive` left out and nothing else changed. No caller sets `Auto` or calls `Launch`: `start.go` and the presence loop stay as they are, so every window start keeps `--interactive`, and the presence loop's shutdown release from step 4 is untouched.

**Acceptance Criteria**:

- [x] `kotorun.Launch` with a valid session id and `LaunchTimeOf(t)` makes the fake koto record exactly `session mode launch <id> --mode auto --by person --at <t as UTC, milliseconds, Z> --label dispatch`, run from `/`; an empty session id or a zero `LaunchTime` returns an error and starts nothing
- [x] `LaunchTimeOf` renders a non-UTC time in UTC with exactly three fractional digits and a `Z` (for example `2026-12-17T20:00:00.123Z`), and is the only way to build a non-zero `LaunchTime`
- [x] The launch run's recorded environment holds `KOTO_SESSION_BACKEND=local` and no `CLAUDE_CODE_SESSION_ID`, no `KOTO_ANCHOR` and no other `KOTO_SESSION_` variable, even when bunki-core's own environment carries all three
- [x] `Dispatch` with `Auto` set runs, for each of the four name and skill combinations, the argument list it runs today with `--interactive` removed and every other argument in the same order; with `Auto` unset the four lists are unchanged (`go test ./internal/niwarun -run Dispatch`)
- [x] No code outside tests sets `DispatchRequest.Auto` or calls `kotorun.Launch`; a window start through `POST /api/tasks` still dispatches with `--interactive`
- [x] `go run ./tools/readonlycheck -self-test` prints `readonlycheck: self-test passed` and reports each planted launch variant as caught: an added flag, `--mode interactive`, `--by agent`, another `--label`, an `--at` literal, no `--at`; and each planted dispatch variant without `--interactive` that adds or reorders a flag; the real tree still passes with no findings (`go run ./core/tools/readonlycheck` needs `ui/dist`: build it first with `npm ci --ignore-scripts` and `npm run build` in `ui/`, two separate commands)
- [x] `go test ./cmd/bunki-core -run TestStraceAllowList` passes with the launch shape and the dispatch without `--interactive` admitted, and fails a planted launch run whose environment carries `CLAUDE_CODE_SESSION_ID`
- [x] The end-to-end strace run's rule that every allow-listed shape is seen (`len(niwaShapes) + len(kotoShapes)` in `e2e_test.go`) leaves out exactly these two not-yet-called shapes, through one named list with a comment saying the auto launch removes them from it once it calls them; the run still fails if any other shape goes unseen, and still fails if bunki-core runs either of the two
- [x] The fake koto answers `session mode launch` with an answer object, and the fake niwa answers a dispatch without `--interactive` the way it answers one with it, each covered by a fake-level test (the scripted session drives neither, since bunki-core calls neither yet)

**Check**: from `core/`, run `go test ./internal/kotorun ./internal/niwarun -run 'Launch|Dispatch' -v` and `go run ./tools/readonlycheck -self-test`; the output shows the launch and dispatch tests by name as `--- PASS` ending with `ok` for both packages, and `readonlycheck: self-test passed`. Then run `go build -o /tmp/bunki-core ./cmd/bunki-core && BUNKI_CORE_BIN=/tmp/bunki-core go test ./cmd/bunki-core -run 'TestStraceAllowList' -v` and see `--- PASS` (not `SKIP`).

**Dependencies**: Step 4

**Files**: `core/internal/kotorun/kotorun.go`, `core/internal/kotorun/kotorun_test.go`, `core/internal/niwarun/dispatch.go`, `core/internal/niwarun/dispatch_test.go`, `core/tools/readonlycheck/`, `core/cmd/bunki-core/trace_test.go`, `core/cmd/bunki-core/e2e_test.go`, `core/tools/fakeniwa/`, `core/tools/fixture/`

## Implementation Sequence

The steps run in order, each after the one before it. Steps 3 and 5 build on step 1's lease code alone, but each is detailed against what the steps before it landed, so they stay in sequence.

## Progress

Steps 1 to 5 are built, which covers the design's first three phases and the seam for the fourth. Two phases stay open:

- [ ] The design's fourth phase, the auto launch: the start condition readers, `start.go` choosing `DispatchRequest.Auto` and calling `kotorun.Launch`, pending launches in the loop, emptying the end-to-end strace run's list of not-yet-called shapes, and the raised niwa minimum. It waits for a niwa release that carries tsukumogami/niwa#1192; niwa v0.60.0 doesn't.
- [ ] The design's fifth phase: the walks against a real koto and the `CLAUDE.md` State update, after the fourth.
