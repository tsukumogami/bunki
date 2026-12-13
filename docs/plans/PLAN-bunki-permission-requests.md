---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-permission-requests.md
milestone: "A person answers permission requests in bunki and is told where other waits are answered"
step_count: 6
---

# PLAN: bunki-permission-requests

## Status

Active

## Scope Summary

A person allows or denies a running task's permission request from a card in
bunki's page, and is told, with the command to use, when a task waits on
something bunki can't answer: a toolkit question, another dialog, or a request
raised while bunki was closed. Every task bunki starts is started so its
requests reach bunki, and no desktop notification is ever shown.

## Decomposition Strategy

Walking skeleton. Step 1 crosses every integration the design adds on one
real input, a Bash request from the scripted fixture session: a dispatch
carrying `--permission-mode default` and bunki's plugin, the harness running
`bunki-core hook`, the hook dialing `<data dir>/hook.sock`, `permreq` holding
the request, the answer endpoint, and a plain card in the page. The socket and
the hook are the riskiest new paths, so they come first, with the guards
widened only as far as that one dial and that one unix-socket listen.

Each later step adds one behaviour on top: the Waiting mark and hand-off
notices (step 2), every way a request can't be held ending as a hand-off
(step 3), the card's full safety rules (step 4), sending while a task waits
(step 5), and the walks against the packaged app (step 6). This departs from
the design's phase order only by moving a thin cut of its phases 2 to 4 ahead
of its phase 1; the design's rule that no released bunki starts tasks in
`default` mode without cards holds, since every step lands in the one pull
request.

## Steps

### Step 1: a Bash request from a task bunki started is answered from a card in the page

**Goal**: One Bash permission request from the scripted fixture session goes the whole way from the session to the page and back. The task is dispatched with `--permission-mode default` and `plugin_dirs: ["<data dir>/plugin"]` in its environment document. At start bunki-core writes the plugin and `hook-path` through `appdata` and listens on `<data dir>/hook.sock`. The harness's hook command runs `bunki-core hook`, which reads the request and dials the socket; in the end-to-end test the test process plays the harness, running the hook outside bunki-core's process tree so the strace check still sees only niwa started by the core. `core/internal/permreq` holds one request per session, matched to a listed task by `session_id`. The conversation document carries a plain card, the page shows it in a minimal `PermissionCard`, and the person's Allow once or Deny goes through `POST /api/tasks/{id}/requests/{request}`, behind `core/internal/guard`, back down the same connection to the hook's output. Card text rules (escaping, the 2,000-character cut, Show all gating, the data-directory warning), dropping decoy cards, the 45-minute standing time and the failure paths all come in later steps. Every existing guard stays green with the new shapes. Until step 2 holds messages back while a task waits, the scripted session never has a held message due while a card is open.

**Acceptance Criteria**:

- [ ] A task started from the page reaches niwa as `dispatch --detach --json --interactive --keep-alive=false --permission-mode default --environment - ... -- <prompt>`, with `plugin_dirs` naming `<data dir>/plugin` in the environment document on stdin. The fake niwa's log, the end-to-end test's stdin check and the strace allow-list all accept this shape and refuse the old one.
- [ ] After bunki-core starts, `<data dir>/hook-path` names the running bunki-core executable, and `<data dir>/plugin/hooks/hooks.json` holds a `PermissionRequest` hook with matcher `*` and `"timeout": 2760` whose command reads `hook-path`, changes to the data directory and runs the pointer with `hook`, always exiting 0, and `<data dir>/plugin/.claude-plugin/plugin.json` names the plugin. `bunki-core hook` ends with no output when it gets SIGTERM, catching it with a bare `signal.Notify` so it imports no `syscall`. The end-to-end test runs that exact command string from `hooks.json` through `sh -c`, started from a working directory outside the data directory.
- [ ] When the scripted session raises a Bash request, the next `GET /api/tasks/{id}/conversation` holds a `card` with an `id`, `tool` set to `Bash`, and `text` equal to the command, and the page shows that card with Allow once and Deny buttons.
- [ ] Before the person answers, posting `{"answer":"deny"}` for that request under another listed task's id returns 409 `{"applied": false, "reason": "ended"}`, the hook prints nothing yet, and the card is still in the first task's conversation. Then posting `{"answer":"deny"}` under the right task returns 200 `{"applied": true}`. The hook then prints exactly one line, byte for byte `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"deny","message":"The person denied this in bunki."}}}`, exits 0, and the test (playing the harness) compares that line exactly.
- [ ] On a second Bash request from the same session, posting `{"answer":"allow"}` returns 200 `{"applied": true}`. The hook prints exactly `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow"}}}`, with no `updatedPermissions`, which the test compares exactly.
- [ ] Posting an answer again for a request already answered returns 409 `{"applied": false, "reason": "ended"}`. An answer posted without the credential, or with a different Origin, is refused by the guard and the hook gets no decision.
- [ ] A request whose `session_id` matches no task niwa lists gets no card, and the hook exits 0 with no output.
- [ ] `go run ./core/tools/readonlycheck` passes. Its self-tests fail on a planted call to `permreq`'s answer method from anywhere but the answer endpoint's handler in `core/internal/api`, on a planted second dial outside `core/internal/hookclient`, a dial to a name other than `hook.sock`, and a `unix` listen outside `appdata`, while bunki-core's existing TCP listener in `main.go` still passes. `golangci-lint run ./...` and `go run ./core/tools/lintfixture golangci-lint` pass with the dial's one exclusion in place.
- [ ] After the scripted session, the sentinel and the data-directory tests find the data directory holding exactly `held`, `hook-path`, `lock`, `makes` and `plugin` once bunki-core has exited, with `hook.sock` present as well only while it runs, and no file outside it changed.
- [ ] `go run ./core/tools/schemagen -check` passes with the conversation schema carrying the card.

**Check**: Build the page and core as CLAUDE.md says, then run the scripted session end to end with strace on, followed by the sentinel: `RUNNER_TEMP=$(mktemp -d); (cd ui && npm ci --ignore-scripts && npm test && npm run build) && go test -race ./... && go run ./core/tools/schemagen -check && golangci-lint run ./... && go run ./core/tools/lintfixture golangci-lint && go run ./core/tools/readonlycheck && go run ./core/tools/readonlycheck -self-test && go run ./core/tools/readonlycheck -self-test-deps && CGO_ENABLED=0 go build -tags embedui -o "$RUNNER_TEMP/bunki-core" ./core/cmd/bunki-core && BUNKI_E2E_STRACE=1 BUNKI_CORE_BIN="$RUNNER_TEMP/bunki-core" go test -run 'TestEndToEnd|TestStraceAllowList' -v ./core/cmd/bunki-core && go run ./core/tools/sentinel -bin "$RUNNER_TEMP/bunki-core"`. In TestEndToEnd's output, the scripted session raises a Bash request, the conversation document's card names the command, Deny makes the hook print exactly the deny line above, and Allow once on the second request makes it print exactly the allow line. The sentinel should report no change outside the data directory.

**Dependencies**: None

**Files**: core/internal/niwarun/dispatch.go, core/internal/niwarun/dispatch_test.go, core/cmd/bunki-core/start_test.go and send_test.go (each hard-codes the old dispatch shape), core/internal/appdata, core/internal/hookclient (new), core/internal/permreq (new), core/cmd/bunki-core/main.go, core/internal/api, core/internal/pagedata, schema/bunki.conversation.v1.json, core/tools/readonlycheck, .golangci.yml, core/tools/fixture/script.go, core/tools/fakeniwa, core/tools/sentinel/main.go, core/cmd/bunki-core/e2e_test.go, core/cmd/bunki-core/held_test.go (its data-directory listing gains the new names), ui/src/PermissionCard.tsx (new), ui/src/Conversation.tsx, ui/src/api.ts, ui/src/types.ts, CLAUDE.md

### Step 2: a task waiting on anything is marked Waiting, and a wait bunki can't answer is handed off with the command to use

**Goal**: When a task's status record reads `status` `waiting`, or bunki-core holds a live permission request for its session, the task list and the conversation header show it as "Waiting on you" with the kind of wait (permission, question or another dialog), and the heading counts it. A Waiting task with no card shows a hand-off notice: what kind of wait it is, that the page can't answer it, and `claude attach <short id>` with a copy button. A held message waits until the task leaves Waiting, and the message box warns that sending now would decline the wait. `core/internal/marks` learns of a held request through a function it is given (step 1's `permreq.Table.Card`, keyed by task id), so it doesn't import `permreq`; the task list and the held loop compute the mark through that same `marks.Marker`.

**Acceptance Criteria**:

- [ ] A task whose current status record reads `status` `waiting` is listed with `"mark": "waiting"` and a `wait` object, whose `card` is true only while bunki-core holds the session's request: kind `permission` for `waitingFor` `permission prompt`, `question` for `input needed`, and `dialog` for any other string, an object, or an absent or null `waitingFor`; a `waitingFor` of any other type (a number, say) keeps today's reading and makes the mark `unknown`.
- [ ] A task whose record holds `waitingFor` but not `status` `waiting`, or whose record isn't from the latest reading, is not marked Waiting unless bunki-core holds a live permission request for its session; otherwise it reads as Working, Your turn, Not running or Unknown under the existing rules.
- [ ] A task with an unreadable status record is marked `unknown`, never `working` or `your_turn`, unless bunki-core holds a live permission request for its session, in which case it's marked `waiting` with kind `permission` and its conversation shows the card from Step 1 rather than a notice.
- [ ] A task waiting on `input needed` (a toolkit question), including one bunki started, has no card and its conversation carries a `notice` of kind `question`; the notice is gone, and the mark follows the session again, within 10 seconds of the record leaving `waiting`.
- [ ] A permission wait bunki holds no request for (raised while bunki-core wasn't running, or from a task bunki didn't start, which carries no hook) carries a `notice` of kind `permission` with reason `not_held` instead of a card; `not_held` and `stood_too_long` are the only reasons, and a `question` or `dialog` notice carries no `reason`; step 2 declares `stood_too_long` in the schema, and step 3 is what first produces it.
- [ ] The notice's `attach` is `claude attach <short id>`, built from the task's niwa row's `short_id` (the `session_id` when `short_id` is empty; `core/internal/tasks/listing` gains the field), and is absent when that id doesn't match `^[A-Za-z0-9][A-Za-z0-9-]{0,63}$`; the page then shows the notice with no command and no copy button.
- [ ] The page shows "Waiting on you" with an icon no other mark uses in the list and the conversation header, the heading reads "N waiting on you" while N tasks are Waiting and loses the count when none are, and the notice's copy button puts the exact command on the clipboard.
- [ ] A message held for a Waiting task is not delivered while the mark stays `waiting`, including past the 10-second retry, and is delivered once the mark leaves `waiting`.
- [ ] For a Waiting task with a notice, the message box says sending now would decline the wait and offers "Send when the turn ends" (the default, which holds the message) and "Decline and send".
- [ ] `go run ./core/tools/schemagen -check` passes, with `waiting`, `wait` and `notice` in `schema/bunki.task-list.v1.json` and `schema/bunki.conversation.v1.json`.
- [ ] `npm run lint` in `ui/` and `npm test` in `desktop/` fail on a planted use of a desktop notification, sound or badge interface (`Notification`, `new Audio`, `setBadgeCount`, `dock.setBadge`, `dock.bounce`, `flashFrame`, `setOverlayIcon`, `shell.beep`) in `ui/src` or `desktop/src`, and pass on the tree as built: a wait shows only in the page.

**Check**: From the repository root, run `go test -race ./core/internal/marks ./core/internal/held ./core/internal/pagedata` and see the marks tests pass for status records with `waitingFor` `permission prompt`, `input needed`, another string, a missing one and a number, plus an unreadable record (unknown, or waiting with a held request) and a stale one (not waiting), and the held `due()` test show no delivery while Waiting. Then `go run ./core/tools/schemagen -check`, `go test -run 'TestMarks|TestTaskListFixtures|TestConversationFixtures|TestHeldMessages' -v ./core/cmd/bunki-core` (each waiting fixture listed with its kind, its conversation carrying the notice and the `claude attach` command, a held message kept while waiting and delivered once the record reads idle) and `go test -run TestPromptness -v ./core/cmd/bunki-core`, which reports a task shown as Waiting within 5 seconds of its record reading `waiting`, and leaving Waiting within 10 seconds of the record leaving it. In `ui/`, `npm test` passes with tests showing the label, icon and heading count, the notice with and without a command, the copy button's clipboard text, and the message box's warning with "Send when the turn ends" selected; `npm run lint` there and `npm test` in `desktop/` pass, their self-tests failing on a planted notification call.

**Dependencies**: Step 1

**Files**: `core/internal/marks/`, `core/internal/pagedata/`, `core/internal/held/`, `core/internal/permreq/`, `core/cmd/bunki-core/` (existing marks fixtures that use `waitingFor` `"permission"` or `"question"` move to `"permission prompt"` or `"input needed"` where they mean those kinds), `core/internal/tasks/listing/` (the row's `short_id`), `schema/`, `ui/src/TaskList.tsx`, `ui/src/Conversation.tsx`, `ui/src/MessageBox.tsx`, `ui/src/HandOffNotice.tsx` (new), `ui/src/types.ts`, `ui/test/`, `ui/scripts/lint.mjs` (the notification guard and its planted self-test), `desktop/test/` (a new notification-guard test over `desktop/src`), `CLAUDE.md`

### Step 3: a request bunki can't hold stands in the session and is handed off

**Goal**: The first two harness behaviours the design assumed were measured (a hook exiting 0 with no output leaves the dialog standing: true; the hook is ended when its request is answered in the session: false), and decision 4 was revised so the status record's readings end a request answered in the session. Before its failure paths land, the step measures the two behaviours that revision rests on, and stops for another revision if either is false. With no server, a server holding the lock, a hook killed mid-hold, the 45-minute standing time (`permreq.StandingTime`) or bunki quitting, the hook (`core/internal/hookclient`) exits 0 with no output, the request stands in the session, and the page shows the hand-off notice step 2 built: the task is Waiting with kind `permission` and no card, and its conversation's `notice` carries reason `stood_too_long` when bunki held the request until the standing time ran out, `not_held` otherwise. `permreq.Table` remembers, in memory only, which session's request it dropped at the standing time, until that session's record leaves `waiting` or a new request arrives for it; `marks.NoticeFor` learns of it through a function it is given (as `marks.HeldCard` is), so `marks` still doesn't import `permreq`. The guards fail any other dial, listen or connect: the strace check fails on any connect by the server's own process, with `TestStraceAllowList` planting one, and a test shows a connection from another user account is refused at the socket. The end-to-end cases shorten the standing time through `BUNKI_TEST_STANDING_SECONDS`, read only by the test-built core (as `BUNKI_CORE_AS_WRITER` is). When `WritePlugin` or `ListenHook` fails, the page says requests stay in each task's terminal and the task is dispatched without `plugin_dirs`.

**Acceptance Criteria**:

- [ ] Measured and recorded in the design (commit a3e13e6): on Claude Code 2.1.346, (a) a hook that exits 0 with no output leaves the permission dialog standing, true; (b) answering in the session ends a holding hook, false, so decision 4 was revised to end such a request from the status record's readings. Before any failure path lands, the two behaviours that revision rests on are measured the same way (the installed `claude`, interactive under a pseudo-terminal such as `script`, in a throwaway folder outside every workspace, `--permission-mode default`, the plugin step 1 writes loaded through `--plugin-dir`, `bunki-core hook` holding against a socket the test holds): (c) after the first Bash request is answered in the session and the hook lingers, the session's next Bash request starts a new hook that connects; (d) the socket's holder then closing the lingering hook's connection (the hook exits 0 with no output) changes nothing in the session, which goes on as it was. The measurement reads no settings or credential file and prints no environment, and records each result and the harness version in the design's list of harness behaviours. If either is false, the step builds nothing else and ends blocked with the finding.
- [ ] With no bunki-core running, with another bunki-core holding the data directory's lock, and with a hook killed while its request is held, the hook exits 0 with no output, the request stands in the session, and the task is listed Waiting with kind `permission`, `card: false`, its conversation carrying a `notice` with reason `not_held` and the `claude attach` command.
- [ ] A request held for the standing time is dropped, its hook exits 0 with no output, the card is gone, and the conversation's `notice` carries reason `stood_too_long` until the session's record leaves `waiting` or a new request for the session is held; that memory is not written to the data directory, which still holds only what it held before.
- [ ] When bunki-core quits with a request held, the hook exits 0 with no output within bunki-core's shutdown limit and the request stands in the session.
- [ ] `BUNKI_TEST_STANDING_SECONDS` shortens the standing time only in the test-built core; the release binary ignores it, which `readonlycheck` or a test shows.
- [ ] The strace check fails on any connect, listen or bind by bunki-core's own process other than the hook socket, and `TestStraceAllowList` plants one and sees it caught; a connection to the hook socket from another user account is refused.
- [ ] When `WritePlugin` or `ListenHook` fails, bunki-core still starts, tasks are dispatched without `plugin_dirs`, and the page says permission requests stay in each task's terminal.
- [ ] CLAUDE.md describes the failure paths, the `stood_too_long` reason and the test-only standing-time override.

**Check**: From the repository root, run `go test -race ./core/internal/permreq ./core/internal/hookclient ./core/internal/marks` and see the hook exit 0 with no output for no server, a held lock, a killed hold and a quit, and the standing-time drop give `stood_too_long`. Then build the test core and run `BUNKI_CORE_BIN=... go test -run TestEndToEnd -v ./core/cmd/bunki-core` with `BUNKI_TEST_STANDING_SECONDS` set low, showing a held request's card replaced by a `stood_too_long` notice, and the `WritePlugin`/`ListenHook` failure case dispatching without `plugin_dirs`; `go test -run TestStraceAllowList -v ./core/cmd/bunki-core` catching the planted connect; and in `ui/`, `npm test` showing the page's sentence for requests staying in each terminal.

**Dependencies**: Step 2

**Files**: `docs/designs/DESIGN-bunki-permission-requests.md` (its two lists of unconfirmed harness behaviours become one, with the measured result), `core/internal/permreq/`, `core/internal/hookclient/`, `core/internal/marks/` (`NoticeFor` takes the stood-too-long answer), `core/internal/api/`, `core/internal/appdata/`, `core/internal/pagedata/`, `core/cmd/bunki-core/` (main.go wiring, e2e, strace allow-list and quit tests), `core/tools/readonlycheck/`, `core/tools/fixture/`, `schema/` if the page gains a field for the hook being unavailable, `ui/src/`, `ui/test/`, `CLAUDE.md`

### Step 4: the card shows any tool's request safely and closes when the request ends elsewhere

**Goal**: Steps 1 to 3 hold one request per session and show its card, but the card's text is a Bash command or raw indented JSON, a second request for a held session is always refused, and a request answered in the session keeps its card until its 45-minute standing time, because the harness doesn't end a hook whose request was answered there (measured). This step builds decision 4 as revised and decisions 6 and 7's line. `permreq` builds the card's text per tool (a Bash command, with its own line when the call asks to run outside the sandbox; the file path then the new content for `Edit`, `Write` and `NotebookEdit`; indented JSON for anything else), shows control, bidirectional and other invisible format characters as escapes, cuts it at 2,000 characters marking it shortened, and flags a text naming bunki's data directory. Each held request is checked against the session's status record at every reading taken after its card was shown: one reading out of `waiting` marks it ended in the session, and a new connection for the session then replaces it, closing the old connection unanswered (the lingering hook exits 0 with no output) and its card becoming the "answered or ended in the session" line; a new connection while the held request isn't marked ended is still closed unanswered. Two readings in a row with no permission wait for the session close the card and the lingering hook's connection unanswered; an unreadable reading counts as no permission wait for closing but never marks a request ended. The `marks.Marker` reading drives this through a function it is given (as `LeftWaiting` is today), so `marks` still doesn't import `permreq`, and the marker passes a per-session reading result rather than a bare "left waiting" call, so `permreq` can tell one reading from two in a row and a held session reading busy from one reading `waiting`. A card the person answers, or one that ended elsewhere, becomes one line in the conversation (tool, shortened text, outcome, time), kept in memory only per task and gone when bunki quits.

**Acceptance Criteria**:

- [ ] The card's text for `Bash` is the command, with a separate line saying so when `dangerouslyDisableSandbox` is true; for `Edit`, `Write` and `NotebookEdit` the file path followed by the new content; for any other tool the input as indented JSON. Control characters, bidirectional overrides and isolates, zero-width and other invisible format characters are shown as visible escapes (`\u202e` for a right-to-left override, say), and a text past 2,000 characters is cut there with the card marked `shortened` and the full escaped text available to the page.
- [ ] A card whose text names bunki's data directory (its absolute path, the symlink-resolved path included) carries a warning flag, and the page shows that it touches bunki's own files.
- [ ] The page's `PermissionCard` renders the text as text (never HTML), says "(shortened)" and offers "Show all" on a shortened card, and keeps Allow once disabled until the whole text has been shown; Deny is always enabled.
- [ ] With a request held, a second connection for the same session is closed unanswered and the held card stays until one status reading taken after the card was shown sees the session's record out of `waiting`; after that reading a second connection replaces the held one: the old connection is closed unanswered (its hook exits 0 with no output), the new request's card shows, and the old card becomes an "answered or ended in the session" line.
- [ ] Two status readings in a row, taken after the card was shown, that show no permission wait for the session close the card and the hook's connection unanswered (the hook exits 0 with no output) within 10 seconds of the record leaving the wait, leaving the "answered or ended in the session" line; an unreadable reading counts toward the two but doesn't mark the request ended for a newcomer.
- [ ] A session whose request bunki holds but whose record reads `busy` is still marked Waiting with the card (step 2's rule), and that reading counts as out of `waiting` for decision 4; `marks` doesn't import `permreq`, and `readonlycheck` or `go list` shows it.
- [ ] An answered card becomes one line in the conversation document saying what was allowed or denied, with the tool, shortened text and time; a card whose connection closed first says it was answered or ended in the session. The lines are kept per task in memory only: the data directory holds only what it held before, and after a restart they are gone.
- [ ] `schema/bunki.conversation.v1.json` gains the card's `shortened`, `full_text` and `touches_bunki` fields (names may differ) and the answered line's item kind, regenerated by `go run ./core/tools/schemagen`.
- [ ] `TestPromptness` gains a card shown within 5 seconds of its request and gone within 10 seconds of a request answered in the session (two readings); the fixture's scripted session gains a request answered in the session that is closed by the readings, and a second request that replaces a held one after one reading out of `waiting`; the sentinel and `TestEndToEnd` still pass with it.
- [ ] CLAUDE.md describes the card's text rules, the replacement and two-readings close, and the answered lines.

**Check**: From the repository root, run `go test -race ./core/internal/permreq ./core/internal/marks` and see the card text cases (Bash, Bash outside the sandbox, Edit, Write, NotebookEdit, another tool, a planted right-to-left override and zero-width character shown escaped, a 3,000-character command cut at 2,000 and marked shortened, a path in the data directory flagged), a second request refused before any reading and replacing the held one after one reading out of `waiting`, and a card closed with its hook's connection after two readings with no permission wait. Then `go run ./core/tools/schemagen -check`, `go test -run 'TestPromptness|TestConversationFixtures' -v ./core/cmd/bunki-core`, and build the core and run `BUNKI_CORE_BIN=... go test -run TestEndToEnd -v ./core/cmd/bunki-core`, whose scripted session shows a request answered in the session closed by the readings and a replacement after one reading. In `ui/`, `npm test` shows a shortened card's Allow once disabled until "Show all", the data-directory warning, the text rendered as text, and the answered line.

**Dependencies**: Step 3

**Files**: `core/internal/permreq/` (card text, readings-driven end and replacement, answered lines), `core/internal/marks/` (the per-session reading it hands `permreq`), `core/internal/pagedata/`, `core/internal/api/`, `core/cmd/bunki-core/` (main.go wiring, promptness, e2e, fixtures), `core/tools/fixture/` (the scripted session's new requests), `schema/`, `ui/src/PermissionCard.tsx`, `ui/src/Conversation.tsx`, `ui/src/types.ts`, `ui/test/`, `CLAUDE.md`

### Step 5: a message sent while a task waits declines the card or waits behind it, as the person chose

The message box offers "Decline and send" or holding the message for a card as it does for a notice, the card closes as declined when the send returns, and the session acts on the message.

### Step 6: the packaged app answers and hands off requests on Linux and macOS

The installed-app test shows, answers and closes a card and copies a hand-off notice, the PRD's walks pass against the Linux and macOS packages, and the install guides name the plugin folder in the data directory; the installed-app process check ignores `bunki-core hook` processes, which the harness starts.


## Implementation Sequence

The steps run in order, each on the one before. Step 2's mark and notices
don't touch the hook path and could run beside step 1, except the rule that a
held request counts as a reading, which needs step 1's `permreq`. The plan's
owner details step 3 after step 2's work ends, and each later step the same
way, in a commit that touches only this plan.

The feature is done when the five cases below pass. Each names the step that
completes it and the check a reviewer runs; the walks run against the app
built from the pull request's head, on Linux and on macOS, and the scripted
checks run from the repository root as CLAUDE.md's build section says.

| Case | Completed by | Reviewer's check |
|------|--------------|------------------|
| With two tasks, the one that asks is marked Waiting and its card names the action | Steps 1, 2, 4 | Walk: start two tasks from the page, have the second ask to run a command its rules don't allow; within 5 seconds the list marks only it "Waiting on you" and its card names the tool and the command. Scripted: after building `bunki-core` with `-tags embedui` as CLAUDE.md says, `BUNKI_CORE_BIN="$RUNNER_TEMP/bunki-core" go test -run TestEndToEnd -v ./core/cmd/bunki-core` and `go test -run TestPromptness -v ./core/cmd/bunki-core` show the card and the 5-second figure. |
| Deny tells the session no and it carries on; Allow once next makes the action happen | Steps 1, 4 | Walk: Deny, then read the session's record for the denial and a new item in the same turn; on the next request, Allow once, and see the command's output in the conversation and the same command later raise a new card. Scripted: the end-to-end test's permission round trip records a deny and then an allow from the fixture's hook. |
| After quitting the app, a request raised while it was closed shows Waiting and where to answer it; a task started before the restart gets its next request as a card | Steps 2, 3 | Walk: quit bunki, let a running task ask, start bunki; within 5 seconds the task shows Waiting with a notice holding `claude attach <id>`; answer in that terminal, see the notice clear within 10 seconds, and see the same task's next request arrive as a card. Scripted: the end-to-end cases for the hook with no server and for a hook killed mid-hold end in a hand-off notice, and a case that stops and restarts the scripted server shows a task started before the restart getting its next request as a card. |
| With a card open, sending a message closes the card as declined, or keeps it open, and the session does what the page said | Step 5 | Walk: with a card open, choose "Decline and send" and see the card close as declined, the command not run and the session act on the message; in a second run choose "Send when the turn ends" and see the card stay open and the message deliver after the card is answered. Scripted: the end-to-end test's Decline-and-send and held-behind-a-card cases. |
| A toolkit question is marked and gets a notice, not a card; answering it there clears the notice | Step 2 | Walk: run a task as a shirabe skill that asks a question; it shows Waiting with a question notice and no card; answer in the attached terminal and the notice clears within 10 seconds. Scripted: `go test ./core/internal/marks/...` with a status record whose `waitingFor` reads "input needed" gives the question kind, and the conversation fixture carries a notice and no card. |
