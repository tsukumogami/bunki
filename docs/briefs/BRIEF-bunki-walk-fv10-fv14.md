---
schema: brief/v1
status: Draft
problem: |
  FV10 (the four journeys walked in the installed app) and FV14 (gone sessions
  marked and a session removed from bunki) can only be shown done by someone at
  a real desktop on the released package. v0.3.0 carries both, but nobody has
  walked their Evidence clauses on it, so nobody can say whether they hold.
outcome: |
  A reviewer opens one results file and reads, clause by clause on Ubuntu and
  on macOS, whether each FV10 and FV14 clause held on v0.3.0, what was seen,
  why any wasn't walked, and the issue behind every defect; the next walker
  finds written procedures for both walks.
---

# BRIEF: bunki release walks for FV10 and FV14 on v0.3.0

## Status

Draft

## Problem Statement

bunki's first-version roadmap closes each milestone on Evidence: sentences a
reviewer has to be able to check. Two milestones close only at a real desktop.
FV10 asks a person to walk the four journeys in the installed app on macOS and
on Ubuntu: install from FV9's steps, open bunki from the launcher, make a
workspace, start a task as a shirabe skill, answer permission requests, reply
and message a working task, follow a toolkit-question notice out and back, and
list every point where they had to leave the app. FV14 asks a person to see a
gone session marked apart from a Not running one, remove a session from bunki
and watch it leave the list, and see bunki show niwa's refusal when niwa won't
remove one.

bunki v0.3.0, released on 2026-12-16, is the first release that carries both
FV9's install routes and the gone-and-remove change. CI runs the app headless
and drives fixtures; it can't show a real Claude Code session asking for a
credentialed action, a launcher on a desktop, or niwa refusing to lose
unpushed work. Nobody has walked these clauses on v0.3.0, so whether FV10 and
FV14 hold isn't written down anywhere, and the roadmap can't mark either done.

The last release walk showed a second gap. Its macOS half went to an agent
session on a Mac that had no way to see or operate the desktop, so every macOS
clause came back not walked. A Mac walk that depends on the walker having
desktop control has to say so before anything else, or it costs a round trip
and records nothing.

## User Outcome

A reviewer who was at neither desktop opens one results file and reads, for
every FV10 and FV14 Evidence clause on Ubuntu 24.04 and on macOS, whether it
held on v0.3.0, what the walker saw, and why a clause wasn't walked where it
wasn't. Each defect the walks find leads to its own bunki issue. The reviewer
can tell from that file alone whether FV10 and FV14 are done, and which gaps
stand between them and done.

The person driving the Mac half gets one issue that tells them up front what
kind of session can do the walk and what to do if theirs can't, so a walk
either happens or says plainly why it didn't. Whoever walks the next release
finds the procedures for both walks next to the earlier ones and repeats them
without reconstructing anything.

## User Journeys

### The Ubuntu walker records each clause from the VM

An agent driving the existing Ubuntu 24.04 VM over ssh upgrades bunki to the
v0.3.0 package by FV9's steps, opens it the way the procedure settles, and
walks FV10's journeys and FV14's gone, remove and refusal checks with real
Claude Code sessions. For each clause it writes one line: held, not held or not
walked, with what it saw. Where the VM lacks something a clause needs, such as
a git or GitHub credential for the allowed action, it records the clause as not
walked there and says why rather than adding one.

### The Mac session walks from one issue

An agent session or a person on a Mac with no checkout of this repository opens
one GitHub issue. It reads first that the walk needs desktop control or a
person at the keyboard, and what to post if it has neither. It then installs
v0.3.0 from the issue's asset name and checksum, walks each clause from the
steps there, and posts its lines in the issue's template. Once the results are
agreed in the issue's comments, they're copied into the results file as they
were agreed.

### A reviewer decides whether FV10 and FV14 are done

A reviewer of the first-version roadmap, deciding whether to mark FV10 and
FV14 done, opens the results file. They read each clause's line on both
systems, follow any not-held line to its issue, and see FV14's design-order
clause checked from the merge record. They come away knowing which clauses
hold on v0.3.0 and which don't, without having been at either desktop.

### The next walker repeats the walk

Whoever walks the next release opens the procedure files next to the earlier
walk procedures, starts a new results file for their version, and follows the
same steps.

## Scope Boundary

**In scope:**

- Walking every FV10 and FV14 Evidence clause on the released v0.3.0, on
  Ubuntu 24.04 and on macOS, with a result line per clause per system.
- Checking FV14's design-order clause from the repository's merge record.
- Written, release-independent procedures for the FV10 walk in the installed
  app and for the FV14 gone-and-remove walk.
- One results file for v0.3.0, with a section per system.
- One self-contained macOS issue, and the agreement of its results in comments.
- Filing each defect found as its own bunki issue, linked from its line.

**Out of scope:**

- Fixing anything the walks find. Each defect gets its own issue and change.
- Any code, test or CI change in bunki, including making CI cover a real
  desktop.
- Giving the Ubuntu VM a git or GitHub credential to make a clause walkable.
  A credentialed clause the VM can't walk is recorded as not walked.
- Using the second Ubuntu VM, which has GNOME but no signed-in Claude Code.
- Re-walking FV7 to FV13's other checks, or any release other than v0.3.0.
- Windows, Ubuntu versions other than 24.04, and desktops other than the ones
  the walks use.

## Open Questions

- How "opened from the launcher" is met on the VM, which has an X11 display
  from Xvfb with openbox and no graphical launcher as it stands. The PRD or
  design settles it and says why.
- Whether the VM holds a git or GitHub credential for a push. The walker finds
  out without reading any credential; the PRD fixes how either answer is
  recorded.

None of these block the brief.

## References

- The fv7-fv13 walk, scoping pull request
  [bunki#110](https://github.com/tsukumogami/bunki/pull/110), and its macOS
  issue [bunki#111](https://github.com/tsukumogami/bunki/issues/111).
- [PRD-bunki-gone-and-destroy](../prds/PRD-bunki-gone-and-destroy.md), which
  says what FV14's mark, removal and refusal look like.
- The install steps under [docs/install/](../install/).
