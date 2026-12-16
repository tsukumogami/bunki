---
schema: design/v1
status: Draft
problem: |
  Walking FV10 and FV14 on bunki v0.3.0 needs two written procedures that
  quote the app's own words, a results file holding 34 per-system lines plus
  the design-order line, a way to open bunki "from the launcher" on an Ubuntu
  VM that has only openbox and no launcher, and a macOS issue a desktop-capable
  session can walk alone, all landing in one docs pull request.
upstream: docs/prds/PRD-bunki-walk-fv10-fv14.md
---

# DESIGN: bunki release walks for FV10 and FV14 on v0.3.0

## Status

Draft

## Context and Problem Statement

The work produces documents and one GitHub issue, not code, but their shape
decides whether the walks can be done and read. Four things have to exist.

A procedure for the FV10 walk in the installed app: install by FV9's steps,
open bunki from the launcher, make a workspace, start a session as a shirabe
skill and see its step line, deny one permission request and allow the next
(an action that needs a git or GitHub credential), reply at Your turn,
message a Working session, follow a question notice out to a terminal and
back, and list each point of leaving. None exists. The closest,
`desktop/test/permission-walks.md`, predates v0.3.0's words: it says "task"
where the app now says "session" and quotes an older band heading.

A procedure for the FV14 walk: bring about a gone session and a resumable Not
running one side by side, open the gone one, remove a session after the
confirmation, and remove one niwa refuses. None exists either, and it needs
real state to set up: niwa reports a session's Claude Code job as gone
(`exists: no`) only once the job entry is removed, for example with
`claude rm`, and bunki marks it gone only when no live process record
overrides that. niwa refuses a removal whose instance holds a commit nobody
pushed, which bunki shows as "This session's instance holds work that isn't
pushed, so niwa didn't remove the session."

A results file for v0.3.0 that names the release and the assets and digests
used, and holds, per system, eleven FV10 lines (J1a to J4) and six FV14 lines
(G1a to G3b), each held, not held or not walked with what was seen, plus one
line for the design-order clause (G4) checked from the merge record: #108,
which carried the gone-and-remove design, merged at 02:24:43Z on 2026-12-16
as 0877bc3 with the design at Planned, and #109, which built the removal,
merged at 05:39:01Z as 7162438.

A macOS issue in tsukumogami/bunki that a session on a Mac, with no checkout
of this repository, walks from alone. The previous walk's issue (#111) went
to a session that couldn't operate the desktop and walked nothing, so this
one has to open with that requirement.

The Ubuntu walk runs on an existing Ubuntu 24.04.5 VM, driven by an agent over
ssh with screenshots, xdotool and the app's DevTools port. Its display is X11
from Xvfb with openbox and no panel, dock or app grid. The deb installs
`/usr/share/applications/bunki.desktop` (`Name=bunki`,
`Exec=/opt/bunki/bunki %U`), and the install docs say to open bunki from
GNOME's app grid, which this VM doesn't have. Whether the VM holds a git or
GitHub credential isn't known, and none may be added.

## Decision Drivers

- The PRD's clause names (J1a to J4 for FV10, G1a to G4 for FV14) are the key
  every document shares: procedure steps, issue steps and result lines all use
  them, so a result traces back to the step that produced it.
- Each result is one list item naming its clause, system and result (held,
  not held, not walked) with what was seen; a not-walked line says why.
- J1a counts on Ubuntu only when bunki opens through the deb's desktop entry,
  picked by name in a launcher window that lists installed entries; a shell
  launch doesn't count.
- The credentialed action uses only a credential already present: the Mac
  person's own sign-in, and on Ubuntu whatever the VM already has, checked
  without printing a secret. None is added.
- The gone session, the Not running one and the refusal come from real state
  (a removed job entry, a stopped session, an unpushed commit), with no
  change to bunki or niwa.
- The Mac session reads only the issue, so the issue has to stand alone, open
  with the desktop-control requirement, carry v0.3.0's asset names and
  digests, and end in a template in the results file's format. Its body is
  never edited once its link is sent.
- The pull request touches only `.md` files under `docs/` and `desktop/test/`.
- Procedures name no release, so the next walk reuses them.
- Nothing public names a private repository, a session id, a home path, an
  account or a token, or holds a screenshot.
- Short: the walker reads a step and acts; the reviewer scans a list.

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
