---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-walk-fv9.md
milestone: "bunki FV9 walk on v0.6.0"
step_count: 2
---

# PLAN: bunki FV9 walk on v0.6.0

## Status

Active

## Scope Summary

Record the FV9 walk of bunki v0.6.0 on Ubuntu 24.04: a release-free J6
procedure in `desktop/test/app-walks.md` and the results file
`desktop/test/walks-v0.6.0.md`, in one docs pull request.

## Decomposition Strategy

Walking skeleton. Step 1 crosses from the J6 procedure to the results file on
one real input, the .deb route, so the result grammar, the cut value and the
clause map are exercised on real readings before the other routes are
written. Step 2 adds the remaining routes and checks, completes every clause
line and the Defects section, and runs the privacy greps.

## Steps

### Step 1: a reader follows J6b from the procedure to a held .deb line in the v0.6.0 results

**Goal**: A reader of the walk files can take the J6 procedure for the .deb route, compare it with the recorded v0.6.0 walk, and find a held J6b line with the prompts asked set beside the prompts the install guide lists. This is the walking skeleton crossing from procedure to results on one real input, the .deb route of v0.6.0 on Ubuntu 24.04.

**Acceptance Criteria**:

- [ ] The walks procedure file has a section headed "J6: FV9, installing and opening on Ubuntu" with sub-clauses J6a to J6f, a table mapping each of FV9's six clauses to the sub-clauses it rests on, and a title and intro that name FV9. Its result-line rule lists four values, the fourth reading "cut by the owner (<date>)", and its link rule allows issue and pull request links in any of tsukumogami's public repositories.
- [ ] The v0.6.0 results file has a Release section with a digest for each of the four release files (the Linux tarball, the .deb, `install.sh` and `checksums.txt`), and each digest equals the one the release page reports for that file.
- [ ] The results file's Ubuntu 24.04 section holds the setup, then a J6b line reading "held" followed by three items in this order: Asked (each question with its answer), The guide lists, and Also printed. The Asked and The guide lists items name the same prompts, in the same order, as `docs/install/deb.md`.
- [ ] The apt and Homebrew lines read "cut by the owner (2026-12-17)" and the .dmg line reads "cut by the owner (2026-12-16)", each in the one-line result grammar.
- [ ] The results file quotes FV9's six clauses as blockquotes, each followed by an Ubuntu line naming the sub-clauses it rests on and a macOS line reading "cut by the owner (2026-12-16)".
- [ ] Grepping the lines this change adds to the procedure file for a version number prints nothing.

**Check**: Open J6b in the procedure file beside the J6b line in the results file, and see that the Asked and The guide lists items follow the prompts of `docs/install/deb.md` in order. Run `gh release view v0.6.0 --repo tsukumogami/bunki --json assets` and see that each digest in the Release section equals the one printed for the same file name. Run `git diff origin/main -- desktop/test/app-walks.md | grep -E '^\+.*[0-9]+\.[0-9]+\.[0-9]+'` and see no output.

**Dependencies**: None

**Files**: `desktop/test/app-walks.md`, `desktop/test/walks-v0.6.0.md`

### Step 2: every FV9 clause reads a verdict traced to walked sub-clauses

**Goal**: A reader of `desktop/test/walks-v0.6.0.md` finds a result line for the tsuku route, the install script route, the 330-message conversation, niwa missing and too old, and the close, and finds each of FV9's six clauses with an Ubuntu verdict that names the sub-clauses it rests on and a macOS line cut by the owner. The three defects are listed and linked from the lines that saw them, and nothing private is in the file.

**Acceptance Criteria**:

- [ ] The J6a line reads a verdict for the tsuku route and shows, indented under it, the single question it asked with the answer, the guide's prompts, and the output the guide doesn't list, with the unlisted output linked to tsuku#2871 and tsuku#2872.
- [ ] The J6a line quotes the tsuku notice, reads that the system journal showed no sudo, and reads that the renderer ran with `--no-sandbox` and `Seccomp` 0 because the sysctl read 1, so the route is not read as sandboxed.
- [ ] The J6c line reads the 17:37:28 to 17:37:50 run, the password asked once, the sandbox readings (`Seccomp` 2, own namespaces, a broker) and the 17:38:47 opening, and links bunki#160 on the debconf lines it lists as unlisted output.
- [ ] The J6d line reads 330 numbered messages, 340 items counted with notes 1 to 330 in order and none missing, and the J6e line reads the missing-niwa row (`not found`) and the too-old row (`too old`, `~/.local/bin/niwa`) with no bunki-core either time and niwa restored.
- [ ] The J6f line gives one no-process span per route with its close time and its first and last sample times: tsuku 17:27:52.476, 17:27:52.979 to 17:27:58.7; .deb 17:33:20.416, 17:33:20.920 to 17:33:23.484; script 17:39:08.655, 17:39:09.158 to 17:39:11.717. No time reads "not read", and the setup's koto version stays 0.51.0, as step 1 recorded it.
- [ ] The J6b line's "Also printed" item no longer names the `N: Download is performed unsandboxed as root` notice, which its "The guide lists" item already holds; its other entries stay.
- [ ] Each of the six clause quotes is followed by an `Ubuntu:` line naming sub-clauses per the design's map (clause 1 on J6a, J6b, J6c; clauses 2 and 3 on J6a, J6b, J6c with apt cut named; clause 4 on J6d; clause 5 on J6e; clause 6 on J6f) and by the line `macOS: cut by the owner (2026-12-16).`
- [ ] The Defects section lists bunki#160, tsuku#2871 and tsuku#2872 as links into tsukumogami's public repositories, each filed for this walk and changing no FV9 verdict.
- [ ] The file holds no home path, no user-named sudo prompt (the prompt reads `[sudo] password for <user>:`), no identifier of the VM and no token.

**Check**: Open `desktop/test/walks-v0.6.0.md` and, for each of the six clause quotes, read the sub-clauses its Ubuntu line names and find a result line above for every one of them. Then run `grep -nE '/home/|/Users/|[0-9a-f]{8}-[0-9a-f]{4}-|(ghp|gho|github_pat)_|\bsk-[A-Za-z0-9]{20,}|password for [^<]|wip/' desktop/test/walks-v0.6.0.md` and see no output. Then run `grep -c 'cut by the owner' desktop/test/walks-v0.6.0.md` and see a count that covers the three route lines (apt, Homebrew, .dmg) and the six macOS clause lines. Finally run `grep -n 'bunki#160\|tsuku#2871\|tsuku#2872' desktop/test/walks-v0.6.0.md` and see each issue on both a result line and a Defects line.

**Dependencies**: Step 1

**Files**: `desktop/test/walks-v0.6.0.md`

## Implementation Sequence

Step 2 builds on step 1's files and runs after it.
