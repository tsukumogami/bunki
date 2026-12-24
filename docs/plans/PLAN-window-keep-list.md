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
session has run the hand steps on current versions of niwa, koto, shirabe and Claude Code.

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
      holds the group's ten entries under the ids the design gives, eight of them with a
      `hand:` line (all but `told-why-not-sent` and `read-what-is-asked`). Its opening text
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
      `BUNKI_TASK_LIST_DOC`, which no step sets, is refused. A skip inside a Go subtest
      doesn't count against the test around it.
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
      behind exits 1, and the message names the tool, both versions and the hand-run command.
      A record behind by a patch only, or newer, passes. Numbers compare as numbers, so 0.9
      is behind 0.10. A record made for bunki 0.12.0 lets 0.12.0 and 0.12.1 through, and
      refuses 0.13.0 and 0.13.0-rc.1.
- [ ] When the newest version of niwa, koto, shirabe or Claude Code can't be read (`gh` fails,
      or lists no plain version), the script exits 1 and says which one. Drafts and
      prereleases are passed over, and the highest version wins even when a patch to an older
      minor version was published after it.
- [ ] A hand step in the list with no result in the record exits 1 and names the entry, and so
      does a result for an id that has no hand step. A failed result passes only with all
      five waiver lines and a waiver for exactly the version given; one missing any line, or
      made for another version, is refused and says so. An entry with only an `eye:` line
      asks for no result.
- [ ] All five rows of the policy table at the top of the script say `stop`, and the age limit
      beside it is 0, so an old record on current versions passes. In a copy with only
      niwa's row changed to `warn`, a record behind on niwa prints the warning and exits 0.
      In a copy with only the age limit set, that old record is refused.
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
      can't show about it. Those of `start-a-session` and `remove-a-session` say niwa is
      called directly, so bunki's own start and removal aren't what's tried, and that of
      `follow-workflow-steps` says koto answers for a session with no workflow.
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

`scripts/hand-run.sh <version>`, run by an agent session, starts one real session, tries every hand step on it within ten minutes, removes only that session and writes the dated record, after a timed start and removal has shown the ten minutes hold.

### Step 4: a releaser and a contributor are told the rule where they already look

`scripts/release-preflight.sh` refuses at the released commit before a draft exists when the record is missing or behind, and `CLAUDE.md`'s rules, `docs/notes/releases.md`, the release page and the walk page say how an item is changed, who runs the hand part and how the owner waives a failed step.

### Step 5: the first real hand run lets a release through

An agent session runs the command on the newest niwa, koto, shirabe and Claude Code, the record it writes is committed, and `scripts/check-window-record.sh` accepts it for the version being prepared.

## Implementation Sequence

The steps run in order. The preflight half of step 4 needs only step 1, so it can move
earlier if step 3 is held up. Step 5 is last because the record names a commit whose code
has to be final.
