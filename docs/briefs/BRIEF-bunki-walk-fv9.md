---
schema: brief/v1
status: Accepted
problem: |
  The reviewer deciding whether FV9 of bunki's first-version roadmap holds
  has no record of a person installing v0.6.0 by each written route on
  Ubuntu 24.04 and opening it from the launcher. CI checks the packages on
  runners and stand-ins; nobody has written down what a real install asked.
outcome: |
  A reviewer who wasn't at the desktop reads one results file for v0.6.0
  and decides, clause by clause, whether FV9 holds on Ubuntu, with each
  route's prompts, the launcher, sandbox and close checks shown, the owner's
  cuts marked as cuts, and every defect leading to its issue.
---

# BRIEF: bunki FV9 walk on v0.6.0

## Status

Accepted

## Problem Statement

FV9 of bunki's first-version roadmap says a person installs bunki Desktop
from an unsigned package and opens it from the launcher. Its Evidence asks a
reviewer on an Ubuntu 24.04 machine that didn't build the package to install
it once by each route, be asked for exactly what the written steps say, find
bunki in the launcher, see the renderer sandboxed where the package carries
an AppArmor profile, see the notice at the end of the tsuku install, scroll a
conversation of several hundred messages, see the app refuse to start without
a usable niwa, and see no bunki process after closing the window.

Every one of those is checked somewhere already, but not the way the clause
asks. CI installs the deb and the tsuku recipe on hosted runners, against
proxies and stand-ins, with passwordless sudo and no launcher a person picks
from. The install guides under `docs/install/` list each prompt, but nobody
has recorded a released package being installed by them and compared what
was asked with what was written. Until that record is in the repository,
FV9 can't be closed or kept open on evidence.

The walk itself has happened: on 2026-12-17 a person installed v0.6.0 on
Ubuntu 24.04 by the tsuku route, the .deb and the install script, and
checked each clause. Its notes sit outside the repository, where a reviewer
can't read them and a later walker can't repeat them.

The roadmap has also narrowed since FV9 was written. The owner cut apt and
Homebrew from the first version and cut macOS walks from this roadmap, so
four of the routes the clause names won't be walked. A record that leaves
them blank, or calls them not held, would misstate why they're missing.

## User Outcome

A reviewer who wasn't at the desktop opens one results file for v0.6.0 and
can call FV9 on Ubuntu from it alone. Each Evidence clause is quoted, then
answered held or not held with what was seen, and each walked route shows
what it asked, in order, beside what its guide says it asks.

The reviewer can tell the owner's cuts from failures at a glance: apt,
Homebrew, the .dmg and the Mac lines read as cut by the owner, with the date
of the decision, never as not held. Output the guides don't list, which asks
the person for nothing, reads as a defect with its issue rather than as a
change to the verdict.

A later walker who wants to repeat a route finds the steps, the commands and
the readings that decided each line, and a defect found in the walk leads
straight to its issue in the repository it belongs to.

## User Journeys

- **The reviewer calls FV9.** The roadmap's owner, deciding whether FV9 is
  done for the first version, opens the results file, reads each quoted
  clause and its Ubuntu line, and closes or keeps open FV9 without asking
  the walker anything.
- **A walker repeats a route.** Someone checking a later release on Ubuntu
  reads how the tsuku, .deb or install-script route was walked (the reset
  between routes, the launcher used, how the sandbox and the close were
  read) and repeats it against the new package.
- **A defect reaches its owner.** A bunki or tsuku maintainer reading a
  line that mentions unlisted output follows its link to the issue: the install script's
  debconf lines in bunki, or tsuku's checksum note and Linux warnings in
  tsuku.

## Scope Boundary

**In:**

- A results file for the v0.6.0 FV9 walk on Ubuntu 24.04, in the shape of
  the earlier walks' results files.
- Every FV9 Evidence clause quoted, with an Ubuntu line held or not held and
  what was seen.
- The three walked routes: tsuku, the .deb and the install script, each with
  its steps, prompts, launcher, sandbox or notice reading and close check.
- The long conversation, the missing-niwa and too-old-niwa checks, and the
  no-process-after-close check.
- apt, Homebrew, the .dmg and macOS marked as cut by the owner.
- Links to the defects filed for this walk.

**Out:**

- Walking apt, Homebrew, the .dmg or any route on macOS: the owner cut
  them, and this record doesn't reopen that.
- Fixing the defects the walk found; each is its own issue.
- Changing the install guides, the packages, the tsuku recipe or tsuku
  itself.
- A second walk on a later release.
- Any other first-version roadmap feature.
