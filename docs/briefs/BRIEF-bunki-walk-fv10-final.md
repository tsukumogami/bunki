---
schema: brief/v1
status: Draft
problem: |
  The last FV10 walk, on v0.3.2, found two of its four Evidence clauses not
  held on Ubuntu (bunki#134, bunki#135). v0.4.1 carries the fixes, but nobody
  has walked FV10 on it, so the record still says FV10 doesn't hold and nobody
  can say whether the fixes close it.
outcome: |
  A reviewer who wasn't at the desktop opens one results file for v0.4.1 and
  reads, for each of FV10's four Evidence clauses, whether it held on Ubuntu
  and what was seen, with every defect found leading to its own bunki issue,
  and can decide from that file alone whether FV10 is done.
---

# BRIEF: bunki FV10 walk on v0.4.1

## Status

Draft

## Problem Statement

FV10 of bunki's first-version roadmap closes only when a reviewer, at a real
desktop, sees its four Evidence clauses hold on the released package: install
by FV9's steps and open from the launcher, make a workspace and start a
shirabe skill, deny one permission request and allow a credentialed one,
reply and message a working session and follow a toolkit-question notice out
and back, and list every point where they had to leave the app.

The last walk, recorded in
[walks-v0.3.2.md](../../desktop/test/walks-v0.3.2.md), found two of those
clauses not held on Ubuntu. A start made from the window the workspace was
made in showed no Started notice in either window
([bunki#134](https://github.com/tsukumogami/bunki/issues/134)). A reply sent
at Your turn, on a session niwa read as busy after a retask, stayed held
without end ([bunki#135](https://github.com/tsukumogami/bunki/issues/135)).
Fixes for both landed in
[bunki#137](https://github.com/tsukumogami/bunki/pull/137) and
[bunki#138](https://github.com/tsukumogami/bunki/pull/138) and shipped in
v0.4.1. A fix that passed its own tests isn't the same thing as a clause a
person saw hold, though, and the only record in the repository still says
FV10 doesn't hold. Until someone walks it again on v0.4.1, nobody can close
FV10 or name what's still in the way.

## User Outcome

A reviewer who was not at the desktop opens one results file for v0.4.1 and
reads each of FV10's four Evidence clauses, quoted, with an Ubuntu line saying
held or not held and what was seen. For the two clauses that failed last time
they can tell exactly what happened: whether the one Started notice showed in
the one window before the session opened, and whether a message sent to a
busy session was held and then delivered or handed back within about a
minute. Anything that went wrong leads to its own bunki issue. From that file
alone they can decide whether FV10 is done.

## User Journeys

### The walker repeats the Ubuntu walk on v0.4.1

The walker, with the Ubuntu walk VM from the earlier walks, downloads the
v0.4.1 deb, checks its digest, installs it by FV9's steps and opens bunki
from the launcher. They walk J1a to J4 from
[app-walks.md](../../desktop/test/app-walks.md) as the v0.3.2 walk did, with
the git server inside the VM for the credentialed push, and write down what
they saw at each step. The walk ends with a results file and an issue for
each defect.

### The reviewer decides whether FV10 is done

A reviewer, triggered by the docs pull request, reads the new results file
next to walks-v0.3.2.md. For each clause they find the quote, the Ubuntu
verdict and the evidence, and for the two clauses that failed last time they
see which outcome the fix produced. They reach a verdict on FV10 without
re-running the walk.

## Scope Boundary

**In:**

- One walk of FV10's four Evidence clauses on Ubuntu, on bunki v0.4.1
  installed by FV9's steps and opened from the launcher, in the existing
  walk VM.
- The credentialed step against a git server inside the VM: a bare
  repository over ssh to localhost, reached with a key generated in the VM
  for that server alone.
- A new results file, `desktop/test/walks-v0.4.1.md`, shaped like
  walks-v0.3.2.md, recording each clause, held or not, with what was seen.
- A bunki issue for each defect the walk finds, linked from the results.

**Out:**

- Fixing anything the walk finds; that's later work against the issues.
- macOS: macOS walks were cut from this roadmap.
- FV14 and any walk other than FV10.
- Bringing any credential into the VM from outside it.
- Changing the walk procedure in app-walks.md beyond what recording this
  walk needs.

## References

- [walks-v0.3.2.md](../../desktop/test/walks-v0.3.2.md): the previous FV10
  walk and the shape this one follows.
- [app-walks.md](../../desktop/test/app-walks.md): the walk procedure.
- [PRD-bunki-walk-fv10-fv14](../prds/PRD-bunki-walk-fv10-fv14.md): the first
  FV10 walk's requirements.
