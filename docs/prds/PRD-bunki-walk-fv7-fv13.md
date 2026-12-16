---
schema: prd/v1
status: Draft
problem: |
  bunki v0.2.0 ships permission requests and hand-off notices, with the
  question fix from #79, and one window per workspace with no system title bar
  from #101. Both only show their behavior on a real desktop, CI covers neither
  on GNOME or macOS, and nobody has walked them on the released build, so a
  reviewer can't say whether the release holds what those changes promised.
goals: |
  The repository holds a record of every promised behavior walked on v0.2.0,
  check by check and platform by platform, with what was seen, the timings the
  checks name and a link for every defect, plus a procedure the next release's
  walker can follow for the window checks.
upstream: docs/briefs/BRIEF-bunki-walk-fv7-fv13.md
---

# PRD: bunki release walks for v0.2.0

## Status

Draft

## Problem Statement

bunki v0.2.0 carries two changes whose behavior lives in a desktop window.
Permission requests and hand-off notices mark a task that asks to run
something as waiting on the person and show a card for it; a request bunki
couldn't take shows where to answer it instead, and a toolkit question gets a
notice rather than a card. The question part failed the last walk on Ubuntu,
where it showed as a permission card with raw JSON for about ten seconds
(#70), and #79 fixed it. One window per workspace with no system title bar
(#101) has bunki draw its own top bar, remember which workspace each window
showed, and move, resize and respond to clicks like any other window.

CI runs the installed app headless under openbox on X11. It covers the window
record and most of the window checks there, but nothing on GNOME (Wayland or
X11) or macOS, and a real Claude Code session asking for permission only
shows its behavior at a real desktop. The permission walk procedure in
`desktop/test/permission-walks.md` (from #72) was walked on pre-release
builds; the window checks have no written procedure at all. Nobody has walked
either area on the released v0.2.0 package, so whether the release holds what
these changes promised isn't written down anywhere.

## Goals

- A reviewer reads, for each of the thirteen checks and each platform it's
  walked on, whether it held and what was seen, against a named release.
- Every defect the walks find is linked from the check it broke, and a gap
  already tracked reads as tracked, not as new.
- The next walker of the window checks has a step-by-step procedure to follow.

## User Stories

- As the owner, walking Ubuntu 24.04 in a GNOME VM, I want one procedure for
  both areas with the exact things to look for and time, so that I can walk
  every check under Wayland and under X11 and write down what I saw.
- As the owner working the Mac through a separate agent session that can't
  see this repository's working tree, I want one GitHub issue listing every
  macOS step, so that the Mac session can walk them on v0.2.0 and we can agree
  the results in that issue's comments.
- As a reviewer who wasn't at either desktop, I want one results file next to
  the earlier walk record, so that I can tell which checks held on which
  platform and follow any defect to its issue.

## Requirements

### Functional

- **R1. Release named.** The record names the release walked, v0.2.0, and the
  package each platform installed (the `.deb` on Ubuntu, the dmg or zip and
  its architecture on macOS), with the installed version as the system
  reports it.
- **R2. Permission checks.** The five permission request and hand-off notice
  checks are each walked on Ubuntu 24.04 and on macOS:
  1. With two tasks started from the page and the one that will ask not open,
     the asking task is marked in the list as waiting on the person; opening
     it shows a card naming the action.
  2. Deny a request: the session is told no and carries on. Allow the next:
     the action happens.
  3. Quit the app while a task works, let it reach a permission request,
     reopen: the task is marked waiting with where to answer it. For a task
     started before the restart, a new request arrives as a card.
  4. With a card open, send the task a message: the card either closes as
     declined or stays open, and the session then carries on without the
     action or keeps waiting, as the page said.
  5. For a toolkit question, the task is marked and a notice says where to
     answer it, not a card; answering there clears the notice. At no point
     while the question is open does a permission card, raw JSON or an early
     "answered or ended" line show.
- **R3. Window checks.** The eight window checks are each walked on Ubuntu
  24.04 under GNOME on Wayland, under GNOME on X11, and on macOS:
  1. First start asks which niwa workspace to open; the picked one shows.
     Quit and start again: the same workspace opens without asking.
  2. A new window, set to another workspace, opens beside the first; each
     shows its own workspace's sessions.
  3. With two windows open, quit and start again: both reopen on their
     workspaces.
  4. No system title bar shows above bunki's own top bar.
  5. Dragging the top bar moves the window; double-clicking it maximizes.
  6. On macOS, the close, minimize and full-screen traffic lights sit in the
     top bar and each works. On Linux, minimize, maximize and close show over
     the top bar and each works.
  7. Dragging each edge and a corner resizes the window.
  8. Each of the top bar's own controls acts on a click, and no click on one
     is taken as a window drag.
- **R4. Clause by clause.** Each check's result is recorded per clause, not
  as one verdict for the check: each clause is held or not held, with what
  was seen. A clause that holds on one platform and not another says so on
  its own line per platform.
- **R5. Timings.** Where a check's procedure names a time limit, the record
  gives the measured time, or says it wasn't timed and why.
- **R6. Window procedure.** A step-by-step procedure for the eight window
  checks is committed next to the permission procedure, naming the setup,
  each action and exactly what should be seen, including how to tell whether
  the session is Wayland or X11.
- **R7. macOS by issue.** One GitHub issue in tsukumogami/bunki lists every
  macOS step for both areas, in order, and the macOS results are agreed in its
  comments before they're recorded. The results file links that issue.
- **R8. Defects.** Each new defect found is filed as its own issue with what
  was seen and how to reproduce it, and linked from the clause it broke.
  The GNOME on X11 left-edge resize gap links #102 and isn't filed again; the
  retask notice shown after Decline and send links #71.
- **R9. Results home.** The results land in one file under `desktop/test/`
  next to `permission-walks.md`, in one docs pull request.

### Non-functional

- **R10. Docs only.** The pull request changes documents only: no code, test
  or build file.
- **R11. Short.** The procedure and the results are written to be read in a
  few minutes; the results list clauses and observations, not running prose.
- **R12. Public record.** Nothing in the committed documents, the macOS issue
  or the pull request names a private repository or a private planning
  document.

## Acceptance Criteria

- [ ] The results file names v0.2.0 and, per platform, the package installed
      and the version the system reported (R1).
- [ ] For each of the five permission checks, the results file has a line per
      clause for Ubuntu 24.04 and for macOS, each marked held or not held with
      what was seen (R2, R4).
- [ ] For check 5, the record says explicitly whether a permission card, raw
      JSON or an "answered or ended" line showed while the question was open,
      on each platform (R2).
- [ ] For each of the eight window checks, the results file has a line per
      clause for GNOME on Wayland, GNOME on X11 and macOS, each marked held or
      not held with what was seen (R3, R4).
- [ ] Every clause whose procedure names a time limit has a measured time or
      a stated reason it wasn't timed (R5).
- [ ] A window walk procedure is committed under `desktop/test/`, covering all
      eight checks with setup, actions and expected sight, and a step that
      confirms the session type (R6).
- [ ] The macOS issue exists in tsukumogami/bunki, lists every macOS step for
      both areas, and its comments hold the agreed results; the results file
      links it (R7).
- [ ] Every clause marked not held links an issue; the X11 left-edge gap
      links #102, and no duplicate of #102 or #71 was filed (R8).
- [ ] The results are in one file under `desktop/test/`, and the pull request
      that adds it touches no file outside `docs/` and `desktop/test/*.md`
      (R9, R10).
- [ ] A search of the committed documents, the macOS issue and the pull
      request body finds no private repository name or private document path
      (R12).

## Out of Scope

- Fixing anything the walks find. Each defect gets its own issue and its own
  change later.
- Any code or test change, including making CI cover GNOME or macOS.
- Other v0.2.0 changes, such as the visual design layout and the
  newest-first reading setting.
- Windows, desktops other than GNOME, and Ubuntu versions other than 24.04.
- Refiling the X11 left-edge resize gap, which #102 tracks.

## Known Limitations

- The page refreshes the task list about every five seconds, so a five-second
  limit timed by hand sits near the refresh interval; a reading just over it
  is recorded as measured, not rounded.
- The Mac walk is reported by another session, so its observations reach the
  record second hand, through the issue's comments.
- The release's apt repository isn't live, so Ubuntu installs the `.deb` from
  the release page directly.

## Decisions and Trade-offs

- **Linux window buttons.** Stock Ubuntu GNOME may show only close. The walk
  records the button layout as found; if minimize or maximize is missing, the
  walker sets GNOME's button layout to show all three as setup, records that
  it did, and walks the rest. Treating the stock layout as a defect was
  rejected: bunki follows the desktop's layout on purpose.
- **macOS double-click.** macOS lets the person choose what a title-bar
  double-click does. The walk records that setting and judges check 5's
  double-click against it, rather than expecting maximize regardless.
- **Quitting for check 3.** bunki quits when its last window closes, and
  windows closed more than about a second and a half apart drop out of the
  remembered set. The walk quits with the app's Quit command, so check 3
  tests what it says rather than how fast someone closes windows.
- **Wayland and X11 by observation.** bunki has no branch for Wayland versus
  X11, so the session type is confirmed by the walker on each run and
  recorded, not assumed from the login choice.
- **A new procedure only for the window checks.** The permission checks reuse
  the existing procedure's steps, which still match v0.2.0's labels; only the
  window checks get a new procedure.
