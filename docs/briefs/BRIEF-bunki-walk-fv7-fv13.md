---
schema: brief/v1
status: Accepted
problem: |
  bunki v0.2.0 ships permission requests with the question fix, and one window
  per workspace with no system title bar. Both only show their behavior at a
  real desktop, and nobody has walked them on the released build, so a
  reviewer can't say whether the release keeps what those changes promised.
outcome: |
  A reviewer opens one file in the repository and reads, check by check and
  platform by platform, whether v0.2.0 held each promise, what the walker saw,
  how long the timed steps took, and which defects turned up, each linked to
  its own issue.
---

# BRIEF: bunki release walks for v0.2.0

## Status

Accepted

## Problem Statement

bunki v0.2.0 carries two changes whose behavior lives in a desktop window.
The first is permission requests and hand-off notices: a task that asks to
run something is marked as waiting on the person and shows a card, a request
bunki couldn't take shows where to answer it instead, and a toolkit question
gets a notice rather than a card. The question part was broken in the last
walk (issue #70) and fixed by #79. The second is one window per workspace with
no system title bar (#101): bunki draws its own top bar, remembers which
workspace each window showed, and has to move, resize and respond to clicks
like a normal window on GNOME and on macOS.

CI tests some of this headless, but window chrome, dragging, resizing and a
real Claude Code session asking for permission only show their behavior on a
real desktop. The earlier permission walk (`desktop/test/permission-walks.md`,
from #72) ran against pre-release builds, and #101 has no written walk at all.
Nobody has walked either area on the released package.

So when someone asks whether v0.2.0 holds what these changes promised, there's
no answer in the repository. The person who'd know has to repeat the walks
from memory, and a defect found on one platform has nowhere to be recorded
next to the check it broke.

## User Outcome

A reviewer, or the owner deciding whether v0.2.0 is good to point people at,
opens one results file next to the earlier walk record and reads each check
as it was walked: held or not held, what was seen, and the time it took
wherever the check names a time. Each platform has its own line, so a check
that holds on Wayland but not on X11 says so.

Every defect the walks find is linked from the check it broke, so the
reviewer can follow it to an issue without hunting. Anyone walking a later
release has a step-by-step procedure for the window checks to start from,
alongside the existing one for permission requests.

## User Journeys

### The owner walks Ubuntu

The owner starts an Ubuntu 24.04 GNOME VM, installs the v0.2.0 package, and
walks every check, the window checks once under GNOME on Wayland and once
under GNOME on X11. They note what they saw and time the steps that name a
time, and the results go into the file.

### The Mac session walks macOS through an issue

The owner works the Mac through a separate agent session on that machine,
which can't see this repository's working tree, so it gets
one GitHub issue listing every macOS step for both areas. It walks them on
v0.2.0 and reports in the issue's comments; once the results are agreed
there, they're copied into the file with a link back to the issue.

### A reviewer checks the release

A reviewer who wasn't at either desktop reads the results file, sees which
checks held on which platform, and follows any defect link to its issue. A
known gap, such as the X11 left-edge resize already tracked in #102, reads as
already filed rather than as a new finding.

## Scope Boundary

**In scope:**

- The five permission request and hand-off notice checks, on Ubuntu 24.04 and
  macOS.
- The eight one-window-per-workspace checks, on Ubuntu 24.04 under GNOME on
  Wayland, under GNOME on X11, and on macOS.
- A step-by-step walk procedure for the window checks, which has none today.
- The macOS step list as one GitHub issue, and its agreed results.
- A results file recording each check per platform against v0.2.0, with
  defects linked.
- Filing an issue for each new defect the walks find.

**Out of scope:**

- Fixing anything the walks find. Each defect gets its own issue and its own
  change later.
- Any code or test change. This is a record of what the release does.
- Other features in v0.2.0, such as the visual design layout or the newest-first
  reading setting. They weren't asked to be walked.
- Windows, other Linux desktops than GNOME, and other Ubuntu versions.
- Refiling the X11 left-edge resize gap, which #102 already tracks.

## References

- `desktop/test/permission-walks.md` — the earlier permission walk procedure
  and its results, which the permission checks here follow.
- `docs/prds/PRD-bunki-permission-requests.md` — what permission requests and
  hand-off notices promise.
