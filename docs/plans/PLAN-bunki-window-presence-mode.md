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

- [ ] After `{"workspace":<fixture root>,"task":<fixture task>,"state":"present"}`, the fake koto's log records `session mode lease <session id> --holder bunki:<16 lower-case hex> --for 120`, run from `/`, and the holder matches SHA-256 of the clean workspace root
- [ ] That run's recorded environment holds `KOTO_SESSION_BACKEND=local` and no `CLAUDE_CODE_SESSION_ID`, no `KOTO_ANCHOR` and no other `KOTO_SESSION_` variable, even when bunki-core itself was started with all three set
- [ ] A following `left` for the same task makes the fake koto record `session mode lease <session id> --holder <same holder> --release`, from `/`, within 5 seconds
- [ ] `present` with `"task":null` answers 400 with code `bad-request`, and the fake koto records no lease run
- [ ] A workspace niwa doesn't list, or a task absent from that workspace's latest listing on this host, is refused with a 4xx error and no koto run
- [ ] The answer is `{"lease":"held"}` once a take succeeds, `{"lease":"pending"}` before the first take and when koto answers `{"error":{"code":"no_anchor"}}` with exit 2, `{"lease":"failed"}` for any other refusal, a time-out or unreadable output, and `{"lease":"none"}` after `left`
- [ ] `go run ./tools/readonlycheck -self-test` prints `readonlycheck: self-test passed`, and reports each planted lease variant as caught: `--for 60`, no `--for`, an added flag, a holder literal, a `session mode set`, a `session mode activity`; the real tree still passes with no findings
- [ ] `go test ./cmd/bunki-core -run TestStraceAllowList` passes with both lease shapes admitted, and fails a planted lease run whose environment carries `CLAUDE_CODE_SESSION_ID`
- [ ] The desktop tool check lists koto 0.55.x as too old with 0.56.0 as the minimum, and accepts 0.56.0 (`npm test` in `desktop/`)

**Check**: from `core/`, run `go build -o /tmp/bunki-core ./cmd/bunki-core && BUNKI_CORE_BIN=/tmp/bunki-core go test ./cmd/bunki-core -run '^TestEndToEndPresenceLease$' -v`; the test posts `present` then `left`, reads `koto-calls.log`, and the output shows `--- PASS: TestEndToEndPresenceLease` (not `SKIP`), with the `present` answer `{"lease":"held"}`.

**Dependencies**: None

**Files**: `core/internal/presence/`, `core/internal/api/presence.go`, `core/internal/kotorun/kotorun.go`, `core/cmd/bunki-core/main.go`, `core/cmd/bunki-core/e2e_test.go`, `core/cmd/bunki-core/trace_test.go`, `core/tools/readonlycheck/`, `core/tools/fixture/`, `desktop/src/main/toolkit.ts`

### Step 2: the open conversation in a focused, recently used window reads as present, and a failed lease shows a notice

**Goal**: The page tells bunki-core whether the owner is in the open session. A session counts as present while its conversation is open (picked from the rail, opened from the band or the home view, or opened after a start), the window has focus, and the last trusted key, press, wheel or moved pointer is under 300 seconds old. When bunki-core answers that the lease for the open task failed, the conversation says so.

**Acceptance Criteria**:

- [ ] Opening a conversation in a window that has focus at load posts `{"workspace":<root>,"task":<id>,"state":"present"}` to `POST /api/presence` with the credential header; opening one in an unfocused window posts `away`, and focus coming back posts `present`
- [ ] While present, the page posts `present` again every 10 seconds, and no beat is posted while the state is `away` or after `left`
- [ ] A `blur` posts `away` at once and stops the beat
- [ ] With no counted input for 300 seconds the page posts `away` at the 300-second mark; a later trusted key, press, wheel or moved pointer posts `present` again
- [ ] Input that arrives while the window lacks focus doesn't count, and a `keydown` or `pointerdown` that arrives while unfocused doesn't keep presence after focus returns past the 300-second mark
- [ ] Agent output streaming into a focused, untouched window doesn't keep presence: `scroll` events, `pointermove` events at an unchanged screen position, and events with `isTrusted` false all leave the 300-second mark where it was, so `away` is still posted on time
- [ ] Selecting another session posts `left` for the old task before `present` for the new one; going to the home view posts `left` for the open task and nothing more until a conversation opens again
- [ ] On `pagehide` the page posts `left` for the open task with `keepalive: true` and the credential header
- [ ] A post is sent only on a change of state or task, plus the beat; a second `focus` while already present sends nothing extra
- [ ] When an answer for the open task is `{"lease":"failed"}`, the conversation shows "bunki can't tell koto you're here, so this session may be treated as unattended"; a later `held` answer removes it, `pending` and `none` never show it, and a failed answer for a task no longer open doesn't show it on the one that is
- [ ] A refused or unreadable answer from the route (step 1's 400 `bad-request`, 404 `workspace-unknown` or `session-unknown`, 503 `workspaces-unreadable`, `sessions-unreadable` or `presence-unavailable`, or no answer at all) neither shows nor clears the notice and stops nothing: the next change or beat posts again; a 401 or 403 takes the page's existing credential path
- [ ] The tracker's posts go through one helper in `ui/src/api.ts`, like `removeSession`, carrying the credential header; every word the notice shows says "session", never "task" (`ui/test/words.test.tsx` passes)

**Check**: Run `npm test` in `ui/` (it runs `node scripts/test.mjs`, which bundles `ui/test/*.test.ts(x)` and runs them under `node --test`). The presence tests drive focus, blur, input events and timers through fakes and record every request to the fake core. Look for the presence tests by name in the output and a final summary with `# fail 0`.

**Dependencies**: Step 1

**Files**: `ui/src/presence.ts`, `ui/src/App.tsx`, `ui/src/Conversation.tsx`, `ui/src/api.ts`, `ui/test/presence.test.tsx`, `ui/test/dom.ts`

### Step 3: a lease is renewed every 40 seconds while the owner stays, lapses when the page says away or goes quiet for 30 seconds, and follows the session id when it changes

Renewal, the away and page-silence cutoffs, one take and one release in flight per holder, and session-id changes, each shown on a fake clock against a row of the design's bound table. Step 1 left the route checking the task listing for `left` and `away` too, so a `left` for a task that has dropped off the listing is refused and its held lease is never released; this step lets a `left` or `away` naming the holder's held task through without the listing check, so the release still runs.

### Step 4: shutdown releases every held lease inside the quit limit, and no lease is taken once bunki-core's context ends

An interrupt, a quit or standard input closing releases all held leases within api.ShutdownLimit, and the loop starts no take after its context ends.

### Step 5: the launch write and the dispatch form without --interactive are admitted exactly by the guards, with nothing yet choosing them

The launch shape and the four dispatch argument lists without --interactive pass the guards and the fake koto and fake niwa answer them, the seam the held-back auto launch builds on.

## Implementation Sequence

The steps run in order. Steps 2, 3 and 5 each need only step 1, so any of them can run beside another once step 1 is in; step 4 follows step 3.
