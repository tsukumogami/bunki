---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-walk-fv10-final.md
milestone: "bunki FV10 walk on v0.4.1"
step_count: 1
---

# PLAN: bunki FV10 walk on v0.4.1

## Status

Active

## Scope Summary

The design lands FV10's v0.4.1 Ubuntu walk as docs: a results file a reviewer
can decide FV10 from, and a walk procedure that names J1c's start window and
skill and has a step for a reply to a session niwa reads as busy. The walk
has been run and its results are already committed on the branch as
`desktop/test/walks-v0.4.1.md`, which stays as committed. This plan covers
what remains: the procedure update in `desktop/test/app-walks.md` and the one
docs pull request that carries both files.

## Decomposition Strategy

Walking skeleton with a single step: the one remaining path runs from the
procedure update to an open docs pull request a reviewer can read end to end.
Nothing builds on it, so there are no later steps.

## Steps

### Step 1: a docs pull request carries the v0.4.1 walk and the updated procedure

**Goal**: A reviewer opens one docs pull request and reads FV10's v0.4.1 Ubuntu results in desktop/test/walks-v0.4.1.md, and app-walks.md now names J1c's start window and skill and has a J3e busy-case step.

**Acceptance Criteria**:

- [ ] The pull request's changed files are only Markdown under `docs/` and `desktop/test/`: `git diff --name-only origin/main...` lists nothing else, and `desktop/test/walks-v0.4.1.md` and `desktop/test/app-walks.md` are both in the list.
- [ ] Reading J1c in `desktop/test/app-walks.md`, a walker is told to start the session from the window the workspace was made in with Run as `scope`, and to capture both windows in quick succession from Start until 15 seconds after the session opens; the expected sight is exactly one "Started. The session shows in the list in a moment." in one window, which then opens the session.
- [ ] A "J3e" section sits directly after J3d in `desktop/test/app-walks.md`. It has a first reply at Your turn, the turn allowed to end, a second reply at Your turn timed from the send, and a 90-second bound. It names both outcomes (the next turn answers the reply, or the reply's text is back in the message box with "niwa still reads this session as working though its turn has ended, so bunki stopped holding this message."). It says to record which one, the seconds, and whether the reply showed as held first.
- [ ] J4 in `desktop/test/app-walks.md` reads "J1b to J3e" where it read "J1b to J3d".
- [ ] No bunki release number is added to the procedure: `git diff origin/main... -U0 -- desktop/test/app-walks.md | grep -E '^\+' | grep -nE 'v?[0-9]+\.[0-9]+\.[0-9]+'` prints nothing.
- [ ] `desktop/test/walks-v0.4.1.md` is exactly as already committed on the branch: `git diff d50cf62 HEAD -- desktop/test/walks-v0.4.1.md` is empty, and the pull request shows it as a new file with no later edits.
- [ ] Over both changed files and the PR body (`gh pr view --json body -q .body`), `grep -nE '/home/|/Users/'`, the UUID pattern `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}` (case-insensitive) and `grep -nE 'gh[pousr]_'` each find nothing; no image is added or embedded; and `git grep -n 'wip/'` finds no path-shaped reference in committed content (lines stating the rule itself aside).
- [ ] One pull request is open against main, titled and described as a docs change, and carries both files; `gh pr view` shows it open, its description says what the walk found (all four clauses held on Ubuntu, no new defect) without naming a private repository or adding AI attribution.

**Check**: In the worktree, run `git diff --name-only origin/main...` and see exactly `desktop/test/app-walks.md` and `desktop/test/walks-v0.4.1.md` (plus any `docs/` Markdown already on the branch). Run `grep -nE 'J1c|J3e|J1b to J3e' desktop/test/app-walks.md` and see the J1c start-window text, the new J3e heading after J3d and J4's new range. Run the release-number grep on the added lines and the `/home/`, UUID, `gh[pousr]_` and `wip/` greps over the two files and the PR body, and see no matches. Run `gh pr view --json state,title,body,files` and see state OPEN and the two files.

**Dependencies**: None

**Files**: `desktop/test/app-walks.md` (edit J1c, add J3e after J3d, widen J4); `desktop/test/walks-v0.4.1.md` (already committed, leave as is)
