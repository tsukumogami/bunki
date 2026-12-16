---
schema: design/v1
status: Draft
problem: |
  Recording a manual walk of bunki v0.2.0 across three desktops needs a place
  for a new window procedure, a results file whose 87 result lines stay
  readable, and a route for the Mac session's results through a GitHub issue
  into the same file, all in one docs pull request.
upstream: docs/prds/PRD-bunki-walk-fv7-fv13.md
---

# DESIGN: bunki release walks for v0.2.0

## Status

Draft

## Context and Problem Statement

The work produces documents, not code, but their shape still decides whether
the walk can be done and read. Three things have to exist. A procedure for the
eight window checks (W1 to W8), which has none today, has to sit next to
`desktop/test/permission-walks.md`, which already holds the permission
procedure (its C1 to C5 map onto P1 to P5) along with that walk's old
results. A results file has to record, against v0.2.0, a line per clause per
platform: 12 permission clauses on Ubuntu and macOS (24 lines) and 21 window
clauses on GNOME Wayland, GNOME X11 and macOS (63 lines), each reading held,
not held or not walked with what was seen, plus the setup facts (session type,
GNOME button layout, macOS double-click setting, how the app was quit) and
the measured times for P1a, P3a, P3b, P4a and P5c against their 5- and
10-second limits. And the macOS half has to travel through one GitHub issue
in tsukumogami/bunki: the Mac session can't see this checkout, so the issue
lists every macOS step in order, the Mac session posts results there, the
owner's comment confirms them, and only then are they copied into the file
with a link back.

Some facts from the code constrain the procedure. bunki has no menu on Linux
and no shortcut for a new window: the top bar's New window button is the only
way. It quits when its last window closes, and a window closed more than
about 1.5 seconds before the others drops out of `windows.json`, so W3 needs a
quit that closes every window at once. Linux window controls are Chromium's
window controls overlay and follow GNOME's button layout, which may show only
close. Nothing in the code tells Wayland from X11, so the walker confirms it.

## Decision Drivers

- The PRD's clause numbering (P1a to P5c, W1a to W8c) is the key every
  document shares: the procedure's steps, the issue's steps and the results'
  lines all use it, so a result can be traced to the step that produced it.
- Each result is one list item, and the results file names v0.2.0, the
  package per platform and the version the system reported.
- The pull request touches only `.md` files under `docs/` and `desktop/test/`.
- The Mac session reads only the issue, so the issue has to be complete on
  its own; it can't say "see the file in the branch".
- Short: the walker reads a step and acts, the reviewer scans a list.
- Nothing public names a private repository or document.
- `permission-walks.md` says to delete it once every walk has a result; the
  layout shouldn't make the new walk depend on a file slated for removal
  without saying so.

## Considered Options

Not written yet: a later /design phase replaces this line.

## Decision Outcome

Not written yet: a later /design phase replaces this line.

## Solution Architecture

Not written yet: a later /design phase replaces this line.

## Implementation Approach

Not written yet: a later /design phase replaces this line.

## Security Considerations

Not written yet: a later /design phase replaces this line.

## Consequences

Not written yet: a later /design phase replaces this line.
