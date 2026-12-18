---
schema: brief/v1
status: Accepted
problem: |
  Every piece of FV11, bunki in its own visual design, is merged and shipped
  in v0.7.0, but nobody has checked the released app on a desktop against
  FV11's eleven Evidence clauses, so the owner can't call FV11 on evidence and
  the two clauses that waited on niwa have never been seen against a release.
outcome: |
  A reviewer who wasn't at the desktop reads one results file and calls FV11
  on Ubuntu clause by clause, with macOS marked as the owner's cut, the tree's
  order checked against what niwa itself reports, and each defect leading to
  its own bunki issue; a later walker can repeat the walk from the procedure.
---

# BRIEF: bunki FV11 walk on v0.7.0

## Status

Accepted

## Problem Statement

FV11 of bunki's first-version roadmap says a person works in bunki in its own
visual design: light and dark colours that follow the system, the design's
type and fonts, a mark for each session state that reads without colour, the
sessions waiting on the person in a band on top, a tree of who dispatched whom
with a flat list as the other choice, a home view to get back to, tool calls
hidden behind one shortcut, and each session under its current name. Its
Evidence has eleven clauses, and two of them waited on niwa: one on niwa
reporting the role a session was dispatched with, one on niwa reporting a
session's current name.

All of that code has merged. bunki v0.7.0, released on 2026-12-17, carries the
last of it: the tree's top level grouped by dispatch role, the renamed session
shown under its current name, and the conversation reading newest first as its
only order. niwa v0.60.0, released on 2026-12-18, adds the role a session was
dispatched with to `niwa sessions --json`. CI checks the page's colour pairs
and the page's behaviour against stand-ins, but it never opens the packaged
app, never drives real sessions that niwa dispatched with a role, and never
renames one.

So nobody has seen the released app do what FV11 says, on a real desktop,
against real niwa sessions. The owner can't close FV11 or keep it open on
evidence, and a defect that only shows with a real workspace would go
unfound until a person hits it. The roadmap has also narrowed: the owner cut
macOS walks on 2026-12-16, so a record that leaves macOS blank or calls it
not held would misstate why it's missing.

## User Outcome

The roadmap's owner reads one results file for v0.7.0 and decides, clause by
clause, whether FV11 holds on Ubuntu, without asking whoever walked it. Each
clause is quoted with what was seen, so the call rests on the page rather than
on trust. macOS reads as cut by the owner with the date, not as a failure.

The tree-order clause and the current-name clause, the two that waited on
niwa, are judged against what niwa itself reports in the same workspace, so a
reader can tell a bunki defect from a niwa one. Anything that went wrong leads
to its own bunki issue, and a maintainer picks it up from the symptom the walk
saw.

A walker checking a later release finds the FV11 walk written down without a
release number beside the earlier walks, and repeats it the same way.

## User Journeys

### The owner calls FV11

The roadmap's owner, deciding whether FV11 is done for the first version,
opens the v0.7.0 results file after the walk's pull request is up. They read
each quoted Evidence clause with its Ubuntu line and its macOS line, and close
FV11 or keep it open from that file alone.

### A walker repeats the walk

A walker checking a release after v0.7.0 on Ubuntu opens the FV11 section of
the app-walks procedure. They build the same kind of workspace, take the same
readings and write the same result lines, ending with a results file they can
compare line for line with v0.7.0's.

### A maintainer follows a defect

A bunki maintainer sees a clause line reading not held, or a held line that
names something off on the way. They follow its link to the bunki issue filed
for it, which says what the walk saw and on which release.

## Scope Boundary

**IN:**

- Walking all eleven FV11 Evidence clauses on Ubuntu 24.04 against the
  released bunki v0.7.0, installed with tsuku or the .deb, with niwa v0.60.0,
  in the existing walk VM.
- A workspace in that VM holding a director with its tree, a manager with no
  director and its tree, a worker with no manager, a worker that dispatched
  its own, top-level sessions of each kind that are Not running, and a session
  renamed after dispatch, each given its role by niwa when it was dispatched.
- Comparing the tree's order with what niwa reports for the same workspace.
- One results file for v0.7.0, a new FV11 section in the app-walks procedure,
  and the scoping documents, in one docs pull request.
- Filing each defect the walk finds as its own bunki issue and linking it.

**OUT:**

- Walking on macOS: the owner cut macOS walks on 2026-12-16, and each macOS
  line says so.
- Fixing any defect the walk finds; each is its own issue.
- Changing bunki's code, the visual design, niwa or the install guides.
- Re-deciding the conversation's order (newest first only, bunki#159) or how
  niwa reports roles; both are settled.
- Updating the roadmap or FV11's status there, cutting a release, tagging,
  merging the pull request or closing issues.
- Any other first-version roadmap feature.

## References

- `docs/prds/PRD-bunki-walk-fv9.md` and
  `docs/designs/current/DESIGN-bunki-walk-fv9.md`: the FV9 walk this one
  follows in shape.
- `docs/prds/PRD-bunki-walk-fv15.md` and `desktop/test/walks-v0.5.0.md`: the
  FV15 walk and its results.
- `desktop/test/app-walks.md`: the procedure the FV11 section joins.
- `docs/prds/PRD-bunki-visual-design-adoption.md`: the requirements FV11's
  code was built to.
