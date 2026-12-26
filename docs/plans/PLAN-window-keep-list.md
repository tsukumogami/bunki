---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-window-keep-list.md
milestone: "Window Keep List"
step_count: 5
---

# PLAN: window keep list

## Status

Active

## Scope Summary

bunki's repository gains one list of everything a person can see and do in the window on a
niwa session, each item naming the check that proves it. A pull request that breaks a
proof, or changes one without a look at the list, fails. A release is refused until an agent
session has run the hand steps for its minor version of bunki, on the latest minor version of
Claude Code and at most 7 days before. A newer niwa, koto or shirabe is a warning.

Nothing that ships changes: no page, desktop or bunki-core code. A defect found on the way
is reported, not fixed.

## Decomposition Strategy

**Walking skeleton.** Step 1 runs on one real group of the list, "Acting on a session", and
crosses every joint the design adds: the list to the tests it names, the list to `ci.yml`,
the list to the release check, and the release check to `prepare-release.yml`. It holds
both workflow pieces, so the exact lines can be read on the draft pull request while the
rest is still being built.

Step 2 fills the list. Step 3 builds the command that produces the record the release check
asks for, step 4 tells releasers and contributors about it, and step 5 is the first real
run. Everything lands in one pull request, since the list, its check and the release check
are only useful together.

Only single short tests run on the building machine; the pull request's own jobs run the
suites. Steps 3 and 5 start a real session, so each waits for word that the machine is free.
The pull request isn't finished until the three macOS jobs, which a draft skips, have run
and passed at its final head.

## Steps

### Step 1: a changed proof fails the pull request, and a release without a hand-run record is refused

**Goal**: A pull request that changes a test a person's use of the window rests on fails in
`core (ubuntu-latest)`, and a release is refused until the hand steps have a record. This
crosses the list to the test source it names, to `ci.yml`, to the release check, and from
there to `prepare-release.yml`. It runs on one real group of `docs/window-list.md`, "Acting
on a session", and the tests that already cover it.

**Acceptance Criteria**:

- [ ] `go run ./core/tools/windowlist` exits 0 on the delivered checkout. The list it reads
      holds the group's ten entries under the ids the design gives, seven of them with a
      `hand:` line (all but `told-why-not-sent`, `read-what-is-asked` and `remove-a-session`). Its opening text
      says how to change an entry and names the five things the check can't notice: a
      behaviour that changed while its test still passes, a new thing nobody listed, a
      change in a helper a test calls, a fingerprint refreshed without rewording, and an
      entry deleted with its test.
- [ ] The command exits 1 and names the line and entry for each of these: an entry whose only
      proof was removed, two entries with one id, `hand:` beside `eye:`, a second `hand:`
      line, a proof line that doesn't parse, and a `- ` line starting with any other word. A
      list with two of these faults gets both printed in one run.
- [ ] A listed test that was renamed or deleted, or whose name now matches two tests in its
      file, fails the command with the file and name. So does a page or app test whose end
      can't be found. A path that is absolute, holds `..` or is outside `core/`, `ui/test/`
      and `desktop/test/` is refused without being opened.
- [ ] A listed test that always skips fails the command, in Go and in JavaScript. One that
      skips only when an environment variable is unset passes if the `ci.yml` step that runs
      it sets that variable: `TestEndToEnd` passes as `ci.yml` stands, and fails once
      `BUNKI_CORE_BIN` is taken off its step. The page test conditioned on
      `BUNKI_TASK_LIST_DOC`, which only a step that pipes its test run sets, is refused. A skip
      inside a Go subtest doesn't count against the test around it.
- [ ] A listed test no step runs fails the command: an app test whose file is dropped from
      the scripts in `desktop/package.json`, a page test in a subfolder of `ui/test/`, or any
      page test once `npm test` is gone from the `ui` job. When `ci.yml` doesn't have the
      shape expected, the command exits 1 and says what it looked for.
- [ ] Changing one line inside a listed test makes the command exit 1. The message holds the
      list's line, the entry's id and wording, the test's file and name, and both cases: if
      a person can still do exactly that, run
      `go run ./core/tools/windowlist -refresh`; if what they can do has changed, first
      reword the entry, then run the same command.
- [ ] Changing a test no entry lists, in a file that also holds a listed one, leaves the
      command at exit 0. So does changing a listed Go test's doc comment.
- [ ] After a listed test changes, `-refresh` alone brings the command back to exit 0 and
      prints the entry it touched with its wording. `git diff` on the list then shows only
      that fingerprint's 12 digits. With an entry that also names a missing test, `-refresh`
      still exits 1 and reports it.
- [ ] `scripts/check-window-record.sh <version>` exits 1 when the record is missing, and when
      a key is missing, repeated or not in its form. Each refusal names what's wrong and what
      to run or edit. A record value holding shell text, such as a command substitution, is
      refused and printed quoted, and nothing in it runs.
- [ ] For each of niwa, koto, shirabe, Claude Code and bunki, a record one minor version
      behind is reported as the tool's row in the policy table says, and the message names the
      tool, both versions and the hand-run command. Step 4 sets which rows stop a release and
      which warn. A record behind by a patch only, or newer, passes. Numbers compare as numbers,
      so 0.9 is behind 0.10. A record made for bunki 0.12.0 lets 0.12.0 and 0.12.1 through, and
      refuses 0.13.0 and 0.13.0-rc.1.
- [ ] When the newest version of niwa, koto, shirabe or Claude Code can't be read (`gh` fails,
      or lists no plain version), the script says which one, and stops or warns as its row says.
      Drafts and prereleases are passed over, and the highest version wins even when a patch to
      an older minor version was published after it.
- [ ] A hand step in the list with no result in the record exits 1 and names the entry, and so
      does a result for an id that has no hand step. A failed result passes only with all
      five waiver lines and a waiver for exactly the version given; one missing any line, or
      made for another version, is refused and says so. An entry with only an `eye:` line
      asks for no result.
- [ ] The policy table and the age limit at the top of the script are the one place that says
      what stops a release. In a copy where a row says `warn`, a record behind on that tool
      prints the warning and exits 0; where it says `stop`, it exits 1. A record older than the
      limit is refused. The rows and the limit a release is held to are step 4's.
- [ ] Given a commit, the script reads the list and the record at that commit, even when the
      working tree's copies differ. A commit the clone doesn't have exits 1 and says to
      fetch. No version, a version or commit not in its form, or a missing program exits 2.
- [ ] The two workflow pieces match the lines in the design's "Where they run" exactly,
      comments included, because a person reads them before the rest of the work is ready.
      They're readable on the draft pull request once this step lands: the "Window list" step
      after the read-only checks in `ci.yml`'s core job, on Linux only, and the
      `window-record` job in `prepare-release.yml`, with `release` waiting on
      `[readme-version, window-record]`. `window-record` has no dry-run condition and never
      names `RELEASE_PAT`.
- [ ] On the draft pull request, `core (ubuntu-latest)` is green with "Window list" run and
      the list tool's own tests run by "Unit tests". "Release required checks" is green and
      its log shows `scripts/check-window-record_test.sh` passing, and a change to either
      `docs/window-list.md` or `docs/window-hand-run.md` alone is in its paths. `skeleton` is
      green and fails if the list, the script or its test is missing. `CLAUDE.md`'s command
      list shows `go run ./core/tools/windowlist` where `ci.yml` runs it.

**Check**: From the repository root, with a clean working tree:

1. Run `go run ./core/tools/windowlist; echo "exit $?"` and see `exit 0`.
2. In `core/cmd/bunki-core/held_test.go`, change the text "please continue" inside
   `TestHeldMessages`, which `hold-a-message` lists. Run the command again. It ends with
   `exit status 1`, and the message names `hold-a-message`, its wording, the file and test,
   the refresh command, and what to do if the behaviour changed.
3. Run `go run ./core/tools/windowlist -refresh`, then the command from 1: it exits 0, and
   `git diff docs/window-list.md` shows one fingerprint changed. Undo both edits with
   `git restore core/cmd/bunki-core/held_test.go docs/window-list.md`; 1 passes again.
4. Run `bash scripts/check-window-record.sh 0.11.0; echo "exit $?"` and see `exit 1`, with a
   message that there's no `docs/window-hand-run.md` and how to get one.
5. Write a scratch `docs/window-hand-run.md` by hand, in the design's form, for bunki 0.11.0
   and the newest niwa, koto, shirabe and Claude Code, with a pass for every hand step except
   `hold-a-message`. The command from 4 exits 1 and names `hold-a-message`. Add its pass and
   it exits 0. Delete the scratch file; it's never committed, and `git status --short` is
   empty.
6. Push, and on the draft pull request see "Window list" green in `core (ubuntu-latest)`, and
   "Release required checks" and `skeleton` green. Read both workflow pieces in the
   pull request's diff beside the design's "Where they run".

**Dependencies**: None

**Files**: `docs/window-list.md`, `core/tools/windowlist/`,
`scripts/check-window-record.sh`, `scripts/check-window-record_test.sh`,
`.github/workflows/ci.yml`, `.github/workflows/prepare-release.yml`,
`.github/workflows/release-required-checks.yml`, `CLAUDE.md`, `docs/notes/releases.md`

### Step 2: the list names everything a person can do in the window

**Goal**: Someone deciding what they may change finds every thing the window does on a
niwa session in one file, with the check that proves it. Step 1 landed the check and one
group, "Acting on a session", with ten entries. The six groups it left out are written from
what the window does today, read screen by screen in `ui/src` and `desktop/src`, and each
entry names existing tests with their fingerprints: a new `test:` line takes 12 zeros, and
`-refresh` fills them in. The check's messages also say the right next thing in three cases
where Step 1's don't.

**Acceptance Criteria**:

- [ ] `grep '^## ' docs/window-list.md` prints all seven groups: Opening the app, Windows
      and moving around, The session list, What waits on the person, Reading a
      conversation, Acting on a session, and Starting work, after the headings that explain
      the list. Each has entries under it, and every id in the design's table is there or
      the step's summary says why it was merged, renamed or left out. The ten entries Step 1
      wrote stay, reworded only where the walk shows they're wrong.
- [ ] A new entry, `answer-only-on-purpose`, says a permission card doesn't take a click or
      key press meant for what was there before. It covers a card that appears or moves
      under the pointer, and a second click where "Show all" was. It rests on the fewest
      tests that hold both: from `ui/test/misclick.test.tsx`, and "a second click where Show
      all was reaches neither Allow once nor Deny, however wide the window" in
      `desktop/test/installed.test.mjs`. With `SETTLE_MS` in `ui/src/cardPlace.tsx` set to 0,
      at least one of the page tests it names fails.
- [ ] The step's `summary.md` holds a walk of the window, which the session that owns the
      pull request posts there as a comment: one line for every
      control, menu, shortcut and notification found in `ui/src` and `desktop/src`, giving
      the id of the entry that covers it or the line of the PRD's Out of Scope that leaves
      it out. A reviewer who picks any `<button`, `<select`, `<input`, `<textarea` or key
      handler from a search of `ui/src`, the macOS menu, or a button on the tool-check
      page finds its line. So do the messages held for sessions no longer listed and the
      workspace records bunki couldn't read. No line is blank or says "missing".
- [ ] Read against the running code, no entry promises what doesn't work today: none says
      the window reopens at its last size or place, or that the edge of the session list
      can be dragged. Every such defect met on the walk is listed after it, with what a
      person sees, and isn't fixed.
- [ ] Each entry's wording is one or two sentences a person could try in the window, and
      still holds if a colour, a label or the layout changes. A reviewer who reads the
      wording beside its named tests finds that losing the behaviour would fail at least
      one of them, or that the entry's hand step or person's-eye line says what the tests
      leave unproved.
- [ ] `go run ./core/tools/windowlist` exits 0 on the whole list, and running it with
      `-refresh` right after leaves `git diff` empty. Once the step is pushed, the "Window
      list" step of `core (ubuntu-latest)` is green at the same commit.
- [ ] The proofs are tests the repository already had:
      `git diff --stat origin/main...HEAD -- ui desktop core/cmd core/internal` prints
      nothing. If a behaviour turns out to have no test that would fail without it, a test
      file may show there, and the summary names the entry and says why no existing test did.
- [ ] Every hand step says what is done, what counts as a pass, and what hosted tests
      can't show about it. That of `start-a-session` says niwa is called directly, so bunki's
      own start isn't what's tried, and that of `follow-workflow-steps` says koto answers for
      a session with no workflow. `remove-a-session` has none and rests on its tests.
- [ ] `get-notified` and `open-from-notification` each have a person's-eye line saying why
      no other proof will do and that it doesn't block a release, beside the tests that
      hold the rule, and no hand step. In a scratch clone with a throwaway record on
      current versions that passes every hand step and names neither,
      `scripts/check-window-record.sh` exits 0. With the `read-a-conversation` result
      taken out it exits 1 and names that entry.
- [ ] For one listed test in each of Go, TypeScript (`ui/test/`) and JavaScript
      (`desktop/test/`), skipping it always makes the list check exit 1, naming the entry
      and saying the test is skipped. Renaming it makes the check exit 1, naming the entry
      and saying the test can't be found. Both still exit 1 after `-refresh`, so a stale
      fingerprint isn't what was caught.
- [ ] The message for a renamed test also says what to do about a rename: change the name
      on the entry's `test:` line in `docs/window-list.md`, then run `-refresh`.
- [ ] The message for a newly skipped test doesn't also tell the reader to refresh the
      list, because refreshing doesn't settle a skip. A test that changed and isn't skipped
      still gets that advice, unchanged.
- [ ] A step whose command is piped, such as `go test ./core/x | tee log`, still doesn't
      count as running a test, and the message says so. When the only other step that runs
      the test doesn't set a variable the test needs, the message doesn't give the missing
      variable as the whole reason: it also says a command that is piped, sent to the
      background or followed by `||` doesn't count.
- [ ] `TestReadGoTest` has a row that fails when the refusal of a `-run` pattern holding a
      slash is taken out of `core/tools/windowlist/ci.go`; today's row, `-run TestHeld/part`,
      passes without it. The three message changes each have a test in the same package that
      fails without them.
- [ ] A listed test that no step runs makes the check exit 1, naming the entry and what
      was looked for, in all three languages: `test/notify.test.mjs` taken out of the
      `test` script in `desktop/package.json`; a listed page test's file moved to a
      subfolder of `ui/test/`, with the list pointing at its new path; and the "End to
      end" step's `-run` pattern in `ci.yml` changed so it no longer matches
      `TestEndToEndTerminalSession`.
- [ ] With bunki-core changed so it no longer loads held messages when it starts,
      `TestHeldMessages`, the test `hold-a-message` lists, fails when run alone. The
      delivered branch never holds the change. After the step, the session that owns the pull
      request pushes the same change to a throwaway branch with a draft pull request of its
      own, never merged, and `core (ubuntu-latest)`, which `prepare-release.yml` requires,
      fails there with `--- FAIL: TestHeldMessages` in its log.

**Check**: from the repository root, with the work committed:

1. Run `go run ./core/tools/windowlist; echo $?` and see `0`. Run
   `go test ./core/tools/windowlist` and see it pass.
2. Run `grep -rnE '<button|<select|<input|<textarea|addEventListener\("keydown"' ui/src`
   and read `setAppMenu` in `desktop/src/main/window.ts`, `desktop/src/main/notifier.ts`
   and `desktop/src/pages/tool-check.ts`. Match each thing a person can use to its line in
   the walk, then open the entry it names and see that it says so.
3. In `desktop/package.json`, take `test/notify.test.mjs` out of the `test` script and run
   the list check. See exit 1 and `get-notified` named. Undo it with
   `git restore desktop/package.json`, and try the skip, the rename and the other two "no
   step runs it" cases the same way, one at a time, restoring after each. The rename's
   message says to change the list's line, and the skip's message holds no refresh advice.
4. In `core/tools/windowlist/ci.go`, take out the refusal of a slash in a `-run` pattern
   and run `go test -run '^TestReadGoTest$' ./core/tools/windowlist`. See it fail on the
   row with the slash, and undo the edit with `git restore core/tools/windowlist/ci.go`.
5. Make `Load` in `core/internal/held/held.go` return a store with no messages, and run
   `go test -run '^TestHeldMessages$' ./core/cmd/bunki-core`. See
   `--- FAIL: TestHeldMessages` with "after a restart the held message is", and undo the
   edit with `git restore core/internal/held/held.go`.
6. Set `SETTLE_MS` in `ui/src/cardPlace.tsx` to 0 and run `npm --prefix ui test`. See a test
   that `answer-only-on-purpose` names fail, and undo the edit with
   `git restore ui/src/cardPlace.tsx`.

**Dependencies**: Step 1

**Files**: `docs/window-list.md`, `core/tools/windowlist/`

### Step 3: one command takes a real session through every hand step, removes it and writes the record

**Goal**: An agent session preparing a release runs `scripts/hand-run.sh <version>` and, with no
screen, has bunki-core tried against real niwa, koto and Claude Code and
`docs/window-hand-run.md` written. That takes up to five minutes for the checks and the build,
then up to 25 from bunki-core's first start, removal included, so 30 at most. The list's
thirteen hand entries each get a result, and the one session the command started is gone, or the
record names it and says why niwa kept it, which stops no release. The design's split is ten minutes for the steps and fifteen for the removal, most of which is a wait
for a program of the machine's own setup that can use the session's folder for several minutes, or
for the workspace's own check before a removal. This step builds the command and proves it against the stand-in niwa; the first
real run is step 5's.

**Acceptance Criteria**:

- [ ] Before anything else, main is merged as it stands. It holds #327 (e08531e1), which shows
      every field of a Bash or Write call on its request. That changes three tests the list
      names: `TestDenyAndAllow` in
      `answer-a-permission-request`, `TestCardText` in `read-what-is-asked` and `TestPromptness` in
      `stay-up-to-date`. Each entry that names one is read beside the changed test before
      `go run ./core/tools/windowlist -refresh` is run, and the summary says what each still holds
      and whether an entry's words changed. Any other listed test main changed is read the same
      way. The line numbers below are those before that merge.
- [ ] `scripts/hand-run.sh <version> [--instance <folder>]` builds `core/tools/handrun` into a new private folder
      and replaces itself with it, so signals and the exit status reach the caller. Exit 0 is
      every step passed, 1 a step failed, 2 there's no new record. A session that couldn't be
      removed changes none of them.
      `scripts/hand-run_test.sh` holds those statuses and the signals with a stand-in command.
- [ ] It exits 2 with nothing started when the checkout has an uncommitted change outside
      `docs/`, when niwa, koto or git isn't on the search path, when `NIWA_CALLER_KEY` isn't
      set, or when `niwa authority check --json --session <id> -C <folder>` doesn't answer
      `"state": "bound"`. The id is `CLAUDE_CODE_SESSION_ID`. The folder has to be in the
      session's own instance: it's the checkout unless `--instance <folder>` names another.
      Each has a test, and each message says what to put right.
- [ ] It starts its own bunki-core on a free port, with a new data folder of mode 0700 and
      `--exit-with-stdin`. It never calls `/api/presence` and never connects to port 7471.
- [ ] It starts one session, named `bunki-release-check-` and eight random hexadecimal digits. A test
      runs bunki's own start and the command's against the stand-in niwa, compares the
      arguments, the environment and the environment document, and allows one difference by
      name in the arguments, `--model opus`, and one in niwa's environment, `NIWA_CALLER_KEY`.
- [ ] The steps are the eleven of the design's table, and between them they give a result to
      every entry of `docs/window-list.md` with a `hand:` line. A test reads the list and
      fails when an entry with a hand step has no result, or a result names an entry without
      one. An entry two steps cover passes only when both do.
- [ ] Each step does and passes on what its entry's `hand:` line says. Where the design's
      table and the line differ, the line is corrected here or the summary says why not.
- [ ] niwa lists a session under a slug of the name it's given, `bunki_release_check_<digits>-` and a
      suffix of its own. The first step compares that form, not the name as typed.
- [ ] `follow-workflow-steps` needs koto to know the session, which its start hook sees to.
      Without that, koto's answers read as unreadable, and the step fails and says koto
      doesn't know the session, so it isn't taken for a change in koto's answers.
- [ ] A permission request is allowed only when it's this session's, for the shell tool,
      unshortened, and its whole text is the `hold.sh` command asked for. Any other is denied
      and recorded as a failure. A command that runs with no request ends the steps.
- [ ] The dispatch and the steps stop at ten minutes whatever is running, and removal ends
      by 25. A step that never finishes is recorded as failed and the session is removed. A
      test holds both with a clock it controls.
- [ ] On every way out, `SIGINT`, `SIGTERM` and `SIGHUP` included, it releases every
      `hold.sh`, stops and cleans up that one session, closes bunki-core's input and removes
      its folder. Before either niwa verb it reads the session back and goes on only when the
      id and the name both match. With a second session listed by the stand-in niwa, a test
      finds no message, stop or cleanup for it.
- [ ] A cleanup refused for `instance-in-use`, for `removal-gate`, or for both and nothing else, is
      tried again about every ten seconds for at most 13 minutes. It goes by those words, never by
      niwa's texts. Any other reason stops it at once, and so does an answer it can't read. Then it
      prints the id, what niwa says is in the way and the plain `niwa cleanup -- <id>`, and writes
      the record, whose line on the removal has the session's name and niwa's reason words. The exit
      status is the one the steps give. It never prints niwa's option that discards
      unpushed work. Tests cover each reason that clears, each that doesn't and different ones.
- [ ] The record is in the form `scripts/check-window-record.sh` accepts: a test writes one
      with every step passing and the check takes it, with the newest versions supplied to
      it. A run that couldn't try the steps writes nothing. A failure's text comes from fixed
      sentences, and holds no path, workspace, session name or line of the conversation.
- [ ] A version that can't be read, or isn't in a strict form, is exit 2. Claude Code's comes
      from the session's own conversation record.
- [ ] `core/tools/handrun` has the `TestMain` that runs its tests through `core/tools/offreal`,
      as every Go test package must, and `core/tools/windowlist` shows its form. Its tests put
      the stand-in niwa on `PATH`, with stand-ins for koto and Claude Code where they're
      started, and set `HOME` and `CLAUDE_CONFIG_DIR` themselves, so none reaches a decoy.
- [ ] Each gap below, the only ones step 2's search left, is settled as "What each gap gets", after
      the Check, proposes: a new test or a new row in the test named here, which its entry then
      names, or a change to the entry's words. The search read every entry and asked which named test
      fails if the core stops setting a value the page draws, or the page stops handing it on. It
      was done by reading; no break was run. So for each new test, the line is broken once, the
      test is seen to fail, and the line is put back.
      - `see-what-waits-on-me` and `see-home-summary`: the page handing each session's wait to the
        rule for what's listed (`ui/src/App.tsx` 343, 344). One assertion in "the page asks for
        the mode of an unarmed stop only, and draws its answer" (`ui/test/modepoll.test.tsx`)
        holds both: the session waiting on something else isn't under Turn ended.
      - `see-which-need-blocks`: the core saying a question doesn't hold its session up
        (`core/internal/waits/waits.go` 373). No Go test has one; a second need in
        `TestRaiserRoute`.
      - `see-what-it-waits-for`: a wait for a time, with that time (`waits.go` 348, 349), and
        `spot-a-stuck-session`: the reason of a stop with nothing to wake it (`waits.go` 228 to
        268). A row each in `TestWaitRouteOK`.
      - `get-notified` and `open-from-notification`: the app receiving what waits, showing the
        notification and acting on the click (`desktop/src/main/main.ts` 430 to 499,
        `notifier.ts` 23 to 39). No test runs these lines: `desktop/test/notifications.test.mjs`
        181 only reads `notifier.ts` as text, and `main.ts` exports nothing a test can import. Their
        eye lines are reworded to say what a person has to look for.
      - `sessions-know-i-am-here`: the page being given the browser to watch
        (`ui/src/main.tsx` 33, `Start.tsx` 103). Every presence test passes a stand-in.
      - `read-a-conversation`: the 200-line limit (`core/internal/permreq/permreq.go` 478 to 480).
      - `show-tool-calls`: the next conversation opening with them hidden after they were shown
        in this one (`App.tsx` 991).
      - `told-when-out-of-date`: Start going off once the list is lost (`App.tsx` 1049,
        `NewTask.tsx` 691, 816).
      - `hold-a-message` and `told-why-not-sent`: clearing or taking back the message of a session
        no longer listed (`App.tsx` 950, 952). One test through the page holds both.
      - `read-what-is-asked`: a started core being told its own data folder
        (`core/cmd/bunki-core/main.go` 299), without which no request gets the warning.
      - `told-what-to-install`: a page opened with no code asking for the check as it opens
        (`Start.tsx`, `checkOnOpen`).
      `use-the-macos-menu` has no test either; its eye line says why, and that stands.
- [ ] The words of these entries are settled in the list, or the summary says why not. All were
      found by reading.
      - `read-a-conversation` says that lines are also dropped once more than 256 sessions have
        some, or drops the number 200, or a test holds both limits
        (`core/internal/permreq/permreq.go` 98 to 101 and 461 to 482). It also says, or leaves
        out for a reason, that a request nobody answers for 45 minutes gets no line.
      - `settle-an-unfinished-workspace` says a repository can be retried where bunki still can,
        since some records offer no Retry and say so.
      - `open-from-notification`'s eye line says the tests start from the click. They don't: what
        the app does with the click runs in no test.
      - `get-notified` leaves out one more case: a first question raised before bunki started, by a
        session bunki doesn't list.
      - `told-what-to-install`: "too old" is told of the tools, not of the plugin, and a tool bunki
        couldn't check is reported too.
      - `see-who-started-whom`: the order follows the role niwa reports, so a session that started
        others and has no role sits with the workers, and a session not running goes after the
        running ones only when some session has a role.
      - `answer-a-permission-request`: a press on a request that couldn't be answered just then is
        said to have sent no answer, not that the request has ended.
- [ ] The rest of step 2's last review is settled, or the summary says why not.
      - The test `read-start-warnings` names is changed to compare with 20. Today it compares with
        the constant itself, `MAX_KEPT_STARTS` (`ui/test/home.test.tsx` 1181 to 1189).
      - `follow-system-dark-mode` has a test, or the summary says so, that the window's own controls
        change colour when the system does (`desktop/src/main/window.ts` 133 to 141).
        `desktop/test/windows.test.mjs` 144 holds both sets of colours, and the entry can name it,
        but it never runs the change.
      - The list's words on what the check can't notice include a test that never really runs
        because a condition or a list outside its own lines ends it early. Its words on naming a
        test say that a part of the page tested alone doesn't show the page hands it what it needs.
      - The PRD and the design say three entries rest on a person's eye, `use-the-macos-menu`
        the third, and the design no longer says that no step sets `BUNKI_TASK_LIST_DOC`. The
        design's table of entries, or a line under it, gives the list's 54 rather than 52: it
        lacks `use-the-macos-menu` and `settle-an-unfinished-workspace`.
      - The list check's "no step runs it" message also says what makes it pass over a step that is
        there (an `if:`, `continue-on-error`, a `working-directory`) and over a Go file that isn't
        built on Linux, and a comment says its pattern for page test files mirrors
        `ui/scripts/test.mjs` (`core/tools/windowlist/ci.go` 459 to 497).
      - Two comments are put right: what `skipped` means in `core/tools/windowlist/main.go` 134 to
        158, which is set for every refused test, and what the 20 rounds wait for in
        `ui/test/makeskills.test.tsx` 134.
- [ ] What bunki does isn't changed: `git diff --stat` over `ui/src`, `desktop/src` and
      `core/internal` shows only what the comparison test needs exported, if anything, and the
      summary names it.

**Check**: from the repository root, with the work committed and no real session started:

1. Run `scripts/hand-run_test.sh` and see it pass. Run `go test ./core/tools/handrun` and see
   it pass. Both use the stand-in niwa or a stand-in command. Run
   `go test -run '^TestEveryTestPackageUsesRun$' ./core/tools/offreal` and see it pass.
2. Run `env -u NIWA_CALLER_KEY scripts/hand-run.sh 0.0.0; echo $?`. See `2`, a message naming
   the missing key, no session started and no `docs/window-hand-run.md`.
3. Add a throwaway entry with a `hand:` line to `docs/window-list.md` and run the tests of
   `core/tools/handrun`. See one fail and name the entry. Undo it.
4. In the command, leave out the wait for a refused cleanup, then the comparison of the name
   before removal, one at a time. See a test fail for each, and undo each.
5. Run `go run ./core/tools/windowlist` and see it exit 0. Run `shellcheck scripts/*.sh` and
   the lint, read-only and guard checks `CLAUDE.md` lists, and see them pass: the command is a
   new place in the repository that starts niwa.

**What each gap gets**, as step 2 proposes it. None goes to the hand run: it opens no window, and a
hosted test can hold every one of these that isn't about the desktop itself.

- `see-what-waits-on-me`: a test is written. One assertion in a page test that already draws the list
  holds it.
- `see-home-summary`: a test is written. The same assertion holds it, since both take the wait from
  the same two lines.
- `see-which-need-blocks`: a test is written. The core alone decides this, and one more need in
  `TestRaiserRoute` shows it.
- `see-what-it-waits-for`: a test is written. A row in `TestWaitRouteOK` gives a wait for a time.
- `spot-a-stuck-session`: a test is written. A row in the same test gives a stop with nothing to wake
  it.
- `get-notified`: reworded. The eye line should say that no test runs the app's part, from what the
  page sends to the notification, because a person has to see it on a real desktop anyway.
- `open-from-notification`: reworded. The eye line says the tests start from the click, which isn't
  so; the person's look has to cover the click, the window coming forward and the session opening.
- `sessions-know-i-am-here`: a test is written. A page started the way the window starts it, with the
  test's own browser, shows that it's watched; no stand-in can.
- `read-a-conversation`: a test is written, for the 200 lines, since a core test can add 201. The 256
  sessions go into the words, or the number leaves them, as the next criterion says.
- `show-tool-calls`: a test is written. A page test can show the calls in one conversation, open
  another and look.
- `told-when-out-of-date`: a test is written. A page test can fail the list with the form open and
  see Start go off.
- `hold-a-message`: a test is written. Pressing Withdraw and Clear on messages of a session no longer
  listed is a page test.
- `told-why-not-sent`: a test is written, the same one, with a message handed back.
- `read-what-is-asked`: a test is written. A started core given a request that names its data folder
  shows the warning, and losing it would matter most of all these.
- `told-what-to-install`, only possibly a gap: a test is written. Opening the page with no code and
  seeing it ask for the check is a small page test, and settles the doubt.

**What step 2's search found**, for every entry of the list. The search is done and isn't repeated;
the full titles are in the list. "Named" is a test step 2 added to the entry because of it.

Already held by the tests they name, nothing missing:

- `open-to-sessions`, `told-to-sign-in`, `reopen-running-app`, `choose-workspace`,
  `several-windows`, `move-and-size-window`, `follow-system-dark-mode` (but for the window's own
  controls, above), `get-around-by-keyboard`, `see-workspace-sessions`, `switch-to-flat-list`,
  `read-back-to-the-start`, `read-formatted-messages`, `follow-workflow-steps`,
  `stay-up-to-date`, `remove-a-session`, `answer-only-on-purpose`, `decline-with-a-message`,
  `start-a-session`, `read-start-warnings`.
- `keep-sessions-after-quitting`: its test and its hand step.

Named, nothing missing:

- `told-why-it-stopped`: `TestExchange`.
- `open-links-in-browser`: the misclick test of a card arriving under the pointer.
- `see-who-started-whom`: "a dispatched task is drawn inside the item of the task that dispatched
  it", `TestTaskListFixtures`.
- `fold-a-branch`: "Esc outside a field goes home ...", the `modepoll` test, `TestEndToEndMode`.
- `tell-session-state`: `TestEndToEnd` and two of `lost.test.tsx`, a failed poll and a task whose
  instance is gone.
- `recognise-by-name-and-age`: `TestTaskListFixtures`.
- `told-what-cannot-be-read`: "a root whose lineage can't be read ...", "treeRead keeps ok, ...",
  `TestTaskListFixtures`, `TestLineageEndToEnd`, `TestNeedsFixtures`, `TestHeldMessages`.
- `read-a-need-in-full`: `TestReadShowsTextAndChoicesThroughShown`.
- `told-why-nothing-shows`: `TestConversationShowsAnUnknownCommand`, `TestGuard`, "a selected task
  that drops out of the list keeps its conversation ...".
- `send-a-message`: "Decline and send on a Waiting task ...".
- `interrupt-a-session`: the misclick test.
- `answer-a-permission-request`: `TestAnswerNotDelivered`, `TestAnswerOutcomes`.
- `answer-in-the-terminal`: `TestHookUnavailableDispatchesWithoutPlugin`.
- `choose-how-it-runs`: "starting a session closes the form ...", `TestStartTaskShapes`,
  `TestWorkspacesSayWhichRunSkills`.
- `keep-a-draft`: two of `setup.test.tsx`, a start that fails while signed out and Check again on
  the band, and `TestStartTaskShapes`.
- `start-in-another-workspace`: "two windows on two workspaces each list their own sessions, ...".
- `make-a-workspace`: `TestMakeRefusals`.
- `settle-an-unfinished-workspace`: "page: a retry niwa refuses ...", `TestDismissMake`,
  `TestMakeAfterRestart`.

Something missing, with no existing test; what is missing is in the criterion above:

- `told-what-to-install`: named two of `toolcheck.test.mjs`, one each of `installed.test.mjs` and
  `setup.test.tsx`, `TestSetupSecondLineTurnsARefusedStartIntoAnAcceptedOne` and
  `TestResolveKeepsOnlyExistingDirectories`.
- `see-what-it-waits-for`: named `TestWaitRouteOK`, "a Your-turn row waiting on checks ..." and
  "the wait lines are worked out against a clock that moves on: ...".
- `spot-a-stuck-session`: named `TestScriptWaits` and the `modepoll` test.
- `see-home-summary`: named "three trees, each with one item, ...", `TestMarks`,
  `TestNeedsFixtures`, `TestWaitRouteOK`, `TestLineageEndToEnd`, `TestConversationFixtures`.
- `see-what-waits-on-me`: named "on opening, the main area shows the home view: ...", "a second
  click on the selected session, ...", `TestMarks`, `TestWaitRouteOK`, `TestLineageEndToEnd`.
- `see-which-need-blocks`: named "the page reads each need's raiser by name under its tree, ...".
- `get-notified`: named two of `ui/test/bridge.test.tsx` and one each of
  `desktop/test/bridge.test.mjs`, `notify.test.mjs` and `installed.test.mjs`.
- `open-from-notification`: named "a listener hears only what it expects, ...".
- `sessions-know-i-am-here`: named `TestAFailedTakeIsFailedAndNotRunAgain`.
- `show-tool-calls`: named `TestConversationFixtures`.
- `hold-a-message`: named the misclick test, a double click with a permission request waiting, "a
  task that can't take messages ..." and `TestHeldElsewhereCarriesTheState`.
- `told-why-not-sent`: named "a send that didn't go keeps the Interrupt choice ...", "a task that
  can't take messages ...", `TestRefusalsAndDeclined`, `TestEndToEnd`.
- `read-what-is-asked`: named `TestTouchesBunki`, `TestTouchesBunkiSpellings`,
  `TestEditTouchesBunki`.
- `read-a-conversation`, `told-when-out-of-date`: nothing to name; the rest is already held.
- `use-the-macos-menu`: no test, an eye line only.

**Dependencies**: Step 2

**Files**: `scripts/hand-run.sh`, `scripts/hand-run_test.sh`, `core/tools/handrun/`,
`core/tools/fakeniwa/` where a refusal or the name's form is missing,
`.github/workflows/ci.yml` (the wrapper's test, and the new files in the `skeleton` job's
list), `CLAUDE.md` for any command CI gains, `docs/notes/` for the notes on the command, and
`docs/window-list.md` for the tests its entries gain and any wording or `hand:` line corrected,
`core/tools/windowlist/` for the message and its comments,
`docs/prds/PRD-window-keep-list.md`, `docs/designs/DESIGN-window-keep-list.md`, and `ui/test/`, `desktop/test/`,
`core/cmd/bunki-core/` and `core/internal/permreq/` for the new tests and rows

### Step 4: a releaser and a contributor are told the rule where they already look

**Goal**: Someone cutting a release learns on their own machine, before a draft release exists, that
the hand part is missing, more than 7 days old, or done for an older minor version of bunki or on
an older one of Claude Code. A newer niwa, koto or shirabe is a warning and holds nothing up: each
ships a minor version every few days, and a record at most a week old has met a recent one. Someone
changing the window reads, in the rules they already follow, that the list's entry changes in the
same pull request. No page code and no behaviour of the window changes.

**Acceptance Criteria**:

What stops a release and what warns:

- [ ] In the policy table of `scripts/check-window-record.sh`, `claude code` and `bunki` say `stop`;
      `niwa`, `koto` and `shirabe` say `warn`. The age limit beside it is 7 days. The table and the
      limit are still the one place a change of rule is made.
- [ ] A record made for an older minor version of bunki than the release exits 1, and so does one
      made on an older minor version of Claude Code than the latest release. Each message names the
      tool, both versions and the hand-run command.
- [ ] A newer minor version of niwa, koto or shirabe than the record names prints a warning that
      names the tool and both versions, and the exit is 0. Each of the three has its own test.
- [ ] A patch version never counts, for any of the five. 0.13.2 passes on a record made for 0.13.0.
      A Claude Code patch newer than the record's passes and prints no warning.
- [ ] When Claude Code's latest version can't be read, the check exits 1 and says so. When niwa's,
      koto's or shirabe's can't, it warns that the version couldn't be read, so nobody takes it for
      up to date, and exits 0.
- [ ] A missing record exits 1, and so does one that can't be parsed.

The record's age:

- [ ] The record's `date` is a UTC time to the second, `2027-01-12T09:30:00Z`, written by the hand
      run when its steps are over. No record is committed yet, so the check reads only this form and
      refuses a bare date. `waived on` stays a date. `handrun`'s test that has the real check read
      the record it writes still passes, and one reads the time from the record.
- [ ] A record exactly 7 days old passes, and one a minute older exits 1 with its time and the limit
      in the message. The comparison is of times, not of whole days, and works with both GNU's and
      macOS's `date`. The tests fix the time now, so neither edge depends on how fast they run. The
      check takes no time from its caller's environment.
- [ ] A record dated more than five minutes ahead exits 1 and says why: it would never grow old.

What a pass says:

- [ ] When the check passes it prints the commit the record was made on next to the commit being
      released: the one given, or the work tree's `HEAD`. A difference stops nothing, because the
      record's own pull request moves main past the commit it names. A test has two different
      commits and exit 0.
- [ ] The design and `docs/notes/releases.md` state the limit that goes with that: the version in the
      record is what the caller of the hand run said it was preparing, and nothing proves the code
      became that release. The printed commits are what a releaser can compare.

The releaser's machine:

- [ ] With `RELEASE_VERSION` set, `scripts/release-preflight.sh` runs the record's check with that
      version and a commit: `RELEASE_COMMIT`, or the full sha of `HEAD` when that is unset or empty.
      The commit is never left out, because without one the check reads the work tree, where a
      record that isn't committed yet would pass. With `RELEASE_VERSION` unset the preflight prints a
      note that the hand part wasn't checked, and doesn't fail for it.
- [ ] A refusal by the check, or its exit 2, makes the preflight exit 1, and the check's own
      sentences are what the releaser reads. A warning is printed and fails nothing. The preflight's
      other checks still run and print. A commit the clone doesn't have fails and says to fetch.
- [ ] `scripts/release-preflight_test.sh` holds: no version, a record that covers the version, one
      that warns, one that's missing, one that's behind, one that's only in the work tree, a commit
      whose record is older than the tip's, an empty `RELEASE_COMMIT`, and a commit the clone doesn't
      have. The cases there today pass whatever `RELEASE_VERSION` the caller's environment holds.

The rule and the pages:

- [ ] `CLAUDE.md` gains one short paragraph under "Rules for every change": a change to what a person
      can do in the window edits its entry in `docs/window-list.md` in the same pull request, a new
      thing gets an entry, and an entry is retired by deleting it in the pull request that takes the
      behaviour away, whose description says why. The file stays under 16000 bytes; it had 14375
      before this step.
- [ ] `docs/notes/releases.md` says what stops a release and what warns, how a patch release passes,
      the 7 days, that the preflight checks the record first, and where the hand run's own note is.
      It says what to do for the first release of a minor version: run `scripts/hand-run.sh <version>`
      on the code to be released, merge the record, then cut it. Nothing in the source changes first,
      since the command is given the version. The design says the same.
- [ ] `.claude/shirabe-extensions/release.md` says under "Before a release" that a dispatched agent
      session runs the hand part, not the owner; the command, with `--instance <folder>` for a
      checkout in another instance than the session's; what its three exit statuses mean; that the
      record has to be merged within the 7 days; the waiver's five lines; and that a failed step
      blocks the release unless the owner waives it for that one version. "Release checks" lists the
      new check beside the others.
- [ ] `docs/walks/WALK-terminal-sessions.md` says at its top that the command now covers its steps,
      and names them. Its procedure and its record stay as they are.

Nothing states the old rule:

- [ ] The PRD's releaser story, its requirements and criteria on stopping a release and its trade-off
      on how often the tools release, the design's summary, Decision Outcome, example record, policy
      table with its bullets, refusal example and Consequences, the check's own header, the comments
      in `prepare-release.yml` and `docs/notes/releases.md` all state the rule above. This plan's own
      entries were changed with this one and are its owner's to change.
- [ ] `prepare-release.yml`'s comments and the design's "Where they run" change together and stay the
      same text. No line of the workflow that runs changes.
- [ ] The PRD's requirement on time and its acceptance check state both limits and their sum: up to
      five minutes for the checks and bunki-core's build, then up to 25 from bunki-core's
      first start, session removal included, so 30 at most, and the run stops itself at each. So does
      `docs/notes/releases.md` where it gives a time. The PRD's user story says "within half an
      hour", which step 5 checks against the real run. The command isn't changed.
- [ ] Before the step closes, the whole tree is searched for "minor", "newest", "current versions",
      "behind", "out of date", "all five", "age limit", "max_age_days" and "stop or warn", and every
      hit is read. The summary says which were changed.

**Check**: from the repository root, with the work committed and no real session started:

1. Run `bash scripts/check-window-record_test.sh` and `bash scripts/release-preflight_test.sh`, and
   see both pass. Run `go test ./core/tools/handrun` and see it pass with the record's new time.
2. In the check, one at a time: set the age limit to 8, change `bunki`'s row to `warn`, change
   `claude code`'s row to `warn`, change each of the other three to `stop`, and take out the refusal
   of a time ahead. In the preflight, leave the commit out of the call. See a test fail for each, and
   undo each.
3. Write a scratch `docs/window-hand-run.md` for bunki 0.13.0 with the time now, today's Claude Code,
   a niwa one minor version behind and a pass for every hand step.
   `bash scripts/check-window-record.sh 0.13.2; echo "exit $?"` prints one warning, naming niwa and
   both versions, then both commits and `exit 0`. Put the time 8 days back and see `exit 1`. Delete
   the file; it's never committed.
4. Run `RELEASE_VERSION=0.13.0 bash scripts/release-preflight.sh; echo "exit $?"` with no record
   committed. See the check's message that there's no record, and `exit 1`. Run it with no variable
   set and see the note.
5. Run `shellcheck scripts/*.sh`, `go run ./core/tools/windowlist` and `wc -c CLAUDE.md`. Push, and
   see "Release required checks" and `core (ubuntu-latest)` green at that head.

**Dependencies**: Step 3

**Files**: `scripts/check-window-record.sh`, `scripts/check-window-record_test.sh`,
`scripts/release-preflight.sh`, `scripts/release-preflight_test.sh`, `core/tools/handrun/`,
`.github/workflows/prepare-release.yml` and `.github/workflows/release-required-checks.yml` (comments
only), `CLAUDE.md`, `docs/notes/releases.md`, `.claude/shirabe-extensions/release.md`,
`docs/walks/WALK-terminal-sessions.md`, `docs/prds/PRD-window-keep-list.md`,
`docs/designs/DESIGN-window-keep-list.md`

### Step 5: the first real hand run lets a release through

**Goal**: An agent session does the hand part for real, for bunki 0.13.0, on code that holds main, with
niwa 0.70.0 or later and the installed koto, shirabe and Claude Code. The record it writes is
committed, and `scripts/check-window-record.sh` accepts it for 0.13.0. Until then everything about the
hand part was shown with stand-ins only. First the list takes in what main changed in the window, and
three sentences step 4 left inexact are put right. No page code and no behaviour of the window changes.

**Acceptance Criteria**:

The list holds what main brought:

- [ ] The branch holds main at f61f454f or later, with #341, #343 and #344 in it.
- [ ] `get-around-by-keyboard` and `see-home-summary` name the desktop test "the window opens on the
      home view, the keyboard reaches every control with its outline, and the wordmark, Esc and a
      second click go home", which #343 changed. Each entry is read against the changed test before
      its fingerprint is refreshed, and reworded if it no longer says what a person can do.
- [ ] A new entry says what #343 lets a person do: text typed to a session and not sent is still in its
      message box after they open another session or go home, until the page is loaded again. It names
      the tests in `ui/test/drafts.test.tsx` and `ui/test/home.test.tsx` that show it. `keep-a-draft`
      is about the form for a new session and stays as it is.
- [ ] `answer-a-permission-request` is read against #344, and names `TestCardAnswerAfterReadings` in
      `core/internal/permreq/reopened_test.go` if that test shows what the entry says.
- [ ] Anything else main brought that changes what a person can do in the window has its entry.
- [ ] `go run ./core/tools/windowlist` passes.

Three sentences:

- [ ] `docs/notes/releases.md` no longer says that a record dated ahead "would never grow old". It
      would pass for longer than 7 days, and the page says that. The check's own message and the other
      places that say it are read too, and agree.
- [ ] The comment by `max_age_days` in `scripts/check-window-record.sh` leads to every place that states
      the limit. A search for "7 days" misses the script's own "at most a week ago", and the design's
      summary, where the number and the word are on two lines.
- [ ] The header of `scripts/release-preflight.sh` names `date` among the programs it needs.

Before the run:

- [ ] The changes above are committed and pushed, and all ten jobs of `ci.yml` and "Release required
      checks" have passed at that commit, the three macOS jobs among them. The pull request is marked
      ready for review for that, since a draft skips them.
- [ ] At least three reviewers have read the whole pull request at that commit, and nothing they found
      is left that would change code. A change to code after the run asks for a new run.

The run:

- [ ] A dispatched agent session makes it in the background at that commit, with a clean tree, and the
      record names that commit.
- [ ] The versions are read just before it. niwa is 0.70.0 or later, and Claude Code is on its latest
      minor version.
- [ ] The command exits 0, and the record has a pass for every `hand:` line of the list. It's committed
      as the command wrote it, with nothing edited or retyped.
- [ ] Afterwards the session it started isn't listed, or the record says it wasn't removed; every session listed before the run is still
      there unless its own owner ended it, the installed bunki still answers, and the command's own
      folder in `/tmp` is gone.
- [ ] The time from dispatch to the end is compared with "within half an hour" in the PRD's
      user story. If it's clearly different, that story and `docs/notes/releases.md` are corrected. The limits of
      five minutes and 25 don't change.
- [ ] If a step fails, the step stops there and the failure is reported. The defect isn't fixed here,
      the record isn't changed by hand, and only the owner can waive a failed step. A session that
      couldn't be removed is no failed step: its id and the command that removes it are reported, and
      the record counts.

After the run:

- [ ] Only the record, wording and a merge of main are added. A merge that changes a listed test or
      `core/tools/handrun` is reported before anything goes on.
- [ ] The check exits 0 for 0.13.0 on the record's commit. A warning is reported and stops nothing.
      For 0.14.0 it exits 1 and names bunki, since that release needs a hand run on its own code.

**Check**: from the repository root:

1. With the list and the sentences committed, run `go run ./core/tools/windowlist`,
   `bash scripts/check-window-record_test.sh`, `bash scripts/release-preflight_test.sh`,
   `go test ./core/tools/handrun` and `shellcheck scripts/*.sh`, and see each pass. Push, and read
   every hosted job at that commit.
2. Run `bash scripts/hand-run.sh 0.13.0; echo "exit $?"` from a dispatched agent session, in the
   background, with `--instance <folder>` when the checkout is in another instance than the session's.
   See `exit 0` and a new `docs/window-hand-run.md`. Note when it began and ended.
3. Commit the record and nothing else. Run
   `bash scripts/check-window-record.sh 0.13.0 "$(git rev-parse HEAD)"; echo "exit $?"`, and see both
   commits and `exit 0`. Run it for 0.14.0 and see `exit 1`.
4. Run `RELEASE_VERSION=0.13.0 bash scripts/release-preflight.sh`, and see it say nothing against the
   record. Its other checks are about the release itself and may still refuse.
5. Push, and see "Release required checks" and all ten jobs of `ci.yml` pass at that head.

**Dependencies**: Step 4

**Files**: `docs/window-hand-run.md`, `docs/window-list.md`, `docs/notes/releases.md`,
`scripts/check-window-record.sh` and `scripts/release-preflight.sh` (wording only), a test that holds
a changed sentence, and, if the time differs, `docs/prds/PRD-window-keep-list.md`

## Implementation Sequence

The steps run in order. The preflight half of step 4 needs only step 1, so it can move
earlier if step 3 is held up. Step 5 is last because the record names a commit whose code
has to be final.
