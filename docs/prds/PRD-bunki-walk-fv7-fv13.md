---
schema: prd/v1
status: In Progress
problem: |
  bunki v0.3.0 ships permission requests and hand-off notices, with the
  question fix from #79, and one window per workspace with no system title bar
  from #101. Both only show their behavior on a real desktop, CI covers neither
  on GNOME or macOS, and nobody has walked them on the released build, so a
  reviewer can't say whether the release holds what those changes promised.
goals: |
  The repository holds a record of every promised behavior walked on v0.3.0,
  clause by clause and platform by platform, with what was seen, the timings the
  clauses name and a link for every defect, plus a procedure the next release's
  walker can follow for the window checks.
absorbed:
  - docs/briefs/BRIEF-bunki-walk-fv7-fv13.md
---

# PRD: bunki release walks for v0.3.0

## Status

In Progress

The walks moved from v0.2.0 to v0.3.0, the latest release when they finished, so the record names one release.

Absorbed [BRIEF-bunki-walk-fv7-fv13](docs/briefs/BRIEF-bunki-walk-fv7-fv13.md); carried in Absorbed Brief.

## Absorbed Brief

The brief framed this as a gap in the record, not in the product: two v0.3.0
changes, permission requests with the question fix and one window per
workspace, only show their behavior at a real desktop, and nobody had walked
them on the released package, so nobody could say whether the release holds
what they promised. The outcome it set: a reviewer opens one results file
next to the earlier walk record and reads, check by check and platform by
platform, whether each promise held, what was seen and how long timed steps
took, with every defect linked to its issue, and the next walker has a
procedure for the window checks. Its three journeys, the owner walking
Ubuntu, the Mac session walking from one issue and a reviewer reading the
record, are the User Stories below; its boundary, walk and record but fix
nothing, is the Requirements and Out of Scope below.

## Problem Statement

bunki v0.3.0 carries two changes whose behavior lives in a desktop window.
Permission requests and hand-off notices mark a task that asks to run
something as waiting on the person and show a card for it; a request bunki
couldn't take shows where to answer it instead, and a toolkit question gets a
notice rather than a card. The question part failed the last walk on Ubuntu,
where it showed as a permission card with raw JSON for about ten seconds
(#70), and #79 fixed it. One window per workspace with no system title bar
(#101) has bunki draw its own top bar, remember which workspace each window
showed, and move, resize and respond to clicks like any other window.

CI runs the installed app headless under openbox on X11. There it covers the
workspace chooser, two windows, the missing title bar, drag, double-click,
the window controls and edge resizing. It covers nothing on GNOME (Wayland or
X11) or on macOS, and it clicks only one of the top bar's own buttons. A real
Claude Code session asking for permission only shows its behavior at a real
desktop. The permission walk procedure in `desktop/test/permission-walks.md`
(from #72) was walked on pre-release builds; the window checks have no
written procedure at all. Nobody has walked either area on the released
v0.3.0 package, so whether the release holds what these changes promised
isn't written down anywhere.

## Goals

- A reviewer reads, for each clause of the thirteen checks and each platform
  it's walked on, whether it held and what was seen, against a named release.
- Every defect the walks find is linked from the clause it broke, and a gap
  already tracked reads as tracked, not as new.
- The next walker of the window checks has a step-by-step procedure to follow.

## User Stories

- As the owner, walking Ubuntu 24.04 in a GNOME VM, I want the permission
  procedure and a window procedure that each say what to do, what to see and
  what to time, so that I can walk every clause, the window ones under both
  Wayland and X11, and write down what I saw.
- As the Mac-side agent session, which can't see this repository's working
  tree, I want one GitHub issue listing every macOS step in order, so that I
  can walk them on v0.3.0 and post what I saw there.
- As a reviewer who wasn't at either desktop, I want one results file next to
  the earlier walk record, so that I can tell which clauses held on which
  platform and follow any defect to its issue.
- As whoever walks the next release, I want the window procedure kept in the
  repository, so that I can repeat the walk without reconstructing it.

## Requirements

Checks are numbered P1 to P5 (permission requests) and W1 to W8 (windows);
each check's clauses are lettered, and a clause is the unit a result is
recorded against.

### Functional

- **R1. Release named.** The results file names the release walked, v0.3.0,
  and per platform the package installed (the `.deb` on Ubuntu; on macOS
  whichever of the dmg or zip was used, with its architecture) and the
  version the system reports for the installed app. A walk on any other
  version is not recorded as a v0.3.0 result.
- **R2. Permission checks**, each walked on Ubuntu 24.04 (either GNOME
  session, recorded) and on macOS:
  - P1. (a) With two tasks started from the page and the asking one not open,
    the asking task is marked in the list as waiting on the person within 5
    seconds of asking. (b) Opening it shows a card naming the action.
  - P2. (a) Deny a request: the session is told no and carries on in the same
    turn. (b) Allow the next: the action happens.
  - P3. (a) Quit while a task works and let it reach a request; on reopening,
    within 5 seconds of the list showing, the task is marked waiting and its
    conversation says where to answer it. (b) Answering there clears the
    notice within 10 seconds. (c) For a task started before the restart, a
    new request arrives as a card.
  - P4. (a) With a card open, Decline and send closes the card within 5
    seconds of Send and the session carries on without the action. (b) With a
    card open, Send when the turn ends leaves the card open and the message
    waiting until the request is answered.
  - P5. (a) A toolkit question marks the task waiting and shows a notice
    saying where to answer it. (b) At no point while the question is open
    does a permission card, the question's raw JSON or an "answered or ended"
    line show. (c) Answering where the notice says clears it within 10
    seconds.
- **R3. Window checks**, each walked on Ubuntu 24.04 under GNOME on Wayland,
  under GNOME on X11, and on macOS, starting from no remembered windows:
  - W1. (a) First start asks which niwa workspace to open, and the picked one
    shows. (b) Quit and start again: the same workspace opens without asking.
  - W2. (a) The top bar's New window button opens a second window that asks
    for a workspace. (b) Picking another workspace, both windows stay open,
    each listing only its own workspace's sessions. Where the second window
    lands on screen isn't judged.
  - W3. With two windows open, quit and start again: both reopen, each on its
    workspace.
  - W4. No system title bar shows above bunki's own top bar.
  - W5. (a) Dragging an empty part of the top bar moves the window. (b)
    Double-clicking it does what the system's title-bar double-click setting
    says (maximize by default).
  - W6. On macOS, (a) close, (b) minimize and (c) full screen sit in the top
    bar and each works. On Linux, (a) close, (b) minimize and (c) maximize
    show over the top bar and each works.
  - W7. Dragging (a) the left, (b) the right, (c) the top and (d) the bottom
    edge, and (e) the bottom-right corner, resizes the window.
  - W8. Clicking each of the top bar's own controls, (a) the wordmark, (b) New
    window and (c) Refresh, does its action, and none of the clicks moves the
    window.
- **R4. Results per clause.** Each clause has one line per platform reading
  held, not held, or not walked, with what was seen. A not-walked line says
  why (for example, the step it depends on failed, or the platform wasn't
  available).
- **R5. Timings.** Each clause above that names a limit (P1a, P3a, P3b, P4a,
  P5c) records the measured time, or says it wasn't timed and why. A time
  over the limit makes the clause not held.
- **R6. Setup recorded.** The results file records, per platform: the
  session type the walker confirmed (Wayland or X11) on each Ubuntu run; the
  GNOME window-button layout as found, and any change made to it; the macOS
  title-bar double-click setting; and how the app was quit for W1 and W3.
- **R7. Window procedure.** A step-by-step procedure for W1 to W8 is
  committed next to the permission procedure. For each clause it names the
  setup, the actions and exactly what should be seen, including how to
  confirm the session type and how to quit so that every open window counts.
- **R8. macOS by issue.** One GitHub issue in tsukumogami/bunki lists every
  macOS step for P1 to P5 and W1 to W8, in order. The Mac session posts its
  results there, and the owner's comment confirming them is the agreement;
  only confirmed results are recorded. The results file links the issue.
- **R9. Defects.** Each new defect is filed as its own issue saying what was
  seen, on which platform, and the steps that produce it, and the clause it
  broke links it. W7a under GNOME on X11 links #102 if the gap shows, and
  isn't filed again. P4a links #71 if the conversation shows niwa's retask
  notice instead of the person's text, and that alone doesn't make P4a not
  held.
- **R10. Results home.** The results land in one file under `desktop/test/`
  next to `permission-walks.md`, in one docs pull request.

### Non-functional

- **R11. Docs only.** The pull request changes documents only: files under
  `docs/` and `desktop/test/` ending in `.md`.
- **R12. One line per result.** Each result in the results file is a single
  list item; setup notes and found defects are the only prose.
- **R13. Public record.** Nothing in the committed documents, the macOS issue
  or the pull request names a repository outside the public tsukumogami
  repositories or a document path in one.

## Acceptance Criteria

- [ ] The results file names v0.3.0 and, per platform, the package installed
      and the version the system reported, and that version is 0.3.0 (R1).
- [ ] The results file has a line for each of the 12 permission clauses (P1a
      to P5c) on Ubuntu and on macOS, 24 lines, each reading held, not held or
      not walked with what was seen (R2, R4).
- [ ] The P5b lines say, per platform, whether a permission card, raw JSON or
      an "answered or ended" line showed while the question was open (R2).
- [ ] The results file has a line for each of the 21 window clauses (W1a to
      W8c) on GNOME Wayland, GNOME X11 and macOS, 63 lines, each reading held,
      not held or not walked with what was seen (R3, R4).
- [ ] Every not-walked line gives a reason (R4).
- [ ] The P1a, P3a, P3b, P4a and P5c lines each give a measured time or a
      reason it wasn't timed, and none over its limit reads held (R5).
- [ ] The results file records the confirmed session type for each Ubuntu
      run, the GNOME button layout found and any change, the macOS
      double-click setting, and how the app was quit (R6).
- [ ] A window procedure is committed under `desktop/test/` with setup,
      actions and expected sight for every clause W1a to W8c, a step that
      confirms the session type, and the quit method (R7).
- [ ] The macOS issue exists in tsukumogami/bunki, lists steps for every
      clause P1a to W8c in order, has the Mac session's results and an owner
      comment confirming them, and the results file links it (R8).
- [ ] Every not-held line links an issue; each new one says what was seen,
      on which platform and how to reproduce it (R9).
- [ ] A W7a GNOME X11 gap, if seen, links #102; a retask notice after Decline
      and send, if seen, links #71; no new issue duplicates either (R9).
- [ ] The results are in one file under `desktop/test/`, and the pull request
      touches only `.md` files under `docs/` and `desktop/test/` (R10, R11).
- [ ] Each result in the results file is one list item (R12).
- [ ] Every repository named in the committed documents, the macOS issue and
      the pull request body is one of the public tsukumogami repositories
      (R13).

## Out of Scope

- Fixing anything the walks find. Each defect gets its own issue and its own
  change later.
- Any code or test change, including making CI cover GNOME or macOS.
- Re-walking after fixes, and builds other than v0.3.0.
- Other v0.3.0 changes, such as the visual design layout and the
  newest-first reading setting.
- Windows, desktops other than GNOME, Ubuntu versions other than 24.04, and
  multi-monitor or display-scaling variants.
- Refiling the X11 left-edge resize gap (#102) or the retask notice (#71).

## Known Limitations

- The page refreshes the task list about every five seconds, so a five-second
  limit timed by hand sits near the refresh interval; a reading is recorded as
  measured.
- The Mac walk is reported by another session, so its observations reach the
  record second hand, through the issue's comments.
- The release's apt repository isn't live, so Ubuntu installs the `.deb` from
  the release page directly.

## Decisions and Trade-offs

- **Linux window buttons.** Stock Ubuntu GNOME may show only close. The walk
  records the layout as found; if minimize or maximize is missing, the walker
  sets GNOME's button layout to show all three as setup and records that.
  Treating the stock layout as a defect was rejected: bunki follows the
  desktop's layout on purpose.
- **macOS double-click.** macOS lets the person choose what a title-bar
  double-click does, so W5b is judged against the recorded setting rather
  than always expecting maximize.
- **How to quit.** bunki quits when its last window closes, and a window
  closed more than about a second and a half before the others drops out of
  the remembered set. On Linux bunki has no menu, so the walk quits by the
  dash's Quit or by closing all windows together; on macOS by Cmd+Q. Closing
  windows one at a time was rejected as a quit method because it tests the
  walker's speed, not W3.
- **Wayland and X11 by observation.** bunki has no branch for Wayland versus
  X11, so the walker confirms and records the session type on each run
  rather than assuming it from the login choice.
- **Permission checks on one Ubuntu session.** The permission behavior
  doesn't touch window chrome, so it's walked once on Ubuntu, under whichever
  GNOME session is recorded, not twice.
- **A new procedure only for the window checks.** The permission checks reuse
  the existing procedure's steps, which still match v0.3.0's labels.
