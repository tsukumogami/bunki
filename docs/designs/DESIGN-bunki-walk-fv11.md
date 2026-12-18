---
schema: design/v1
status: Draft
problem: |
  The FV11 walk on bunki v0.7.0 hasn't been done. It has to be run in the
  Ubuntu 24.04 walk VM against a niwa workspace built for it, and written
  down as two files: a results file, desktop/test/walks-v0.7.0.md, and a
  release-free J7 section in desktop/test/app-walks.md.
upstream: docs/prds/PRD-bunki-walk-fv11.md
---

# DESIGN: bunki FV11 walk on v0.7.0

## Status

Draft

## Context and Problem Statement

Unlike the FV9 walk, whose notes existed before its documents were written,
the FV11 walk is still to be done. The one implementation step runs it in
the Ubuntu 24.04 walk VM the owner kept for walks on 2026-12-15 (24.04.5
under qemu, Xvfb with openbox, driven over ssh with screenshots, xdotool and
the DevTools port), with bunki v0.7.0 and niwa v0.60.0 installed by tsuku or
the .deb, and then writes what it saw. So the design has to answer two
things: how each of FV11's eleven Evidence clauses is made observable in
that VM, and how the observations are laid down so a reviewer can check
them.

Making the clauses observable is the harder part. Several clauses need a
real niwa workspace of a particular shape: a director over a manager over
workers, a manager with no director, a worker with no manager, a worker
that dispatched its own, a session niwa reports with no role, top-level
sessions of each kind that are Not running, two top-level sessions in one
group made at different times, a session renamed after dispatch, and a
question and a permission request waiting inside a tree. Roles come only
from `niwa dispatch --dispatch-role`, which niwa v0.60.0 records and
reports as `dispatch_role` on `niwa sessions --json`. Others need the VM
bent in ways the app can't tell from a real desktop: the system colour
scheme switched between light and dark on a display with no GNOME session,
the network taken away from the packaged app, the lineage read made to fail
while the rest of niwa keeps answering, and a greyscale view of the page.
Each method has to leave the walk's verdict honest: a method that only
imitates the system (DevTools media emulation, say) can't support a held
line.

Laying the observations down follows the earlier walks. `app-walks.md`
already holds J1 to J6, its four-value result line (held, not held, not
walked, cut by the owner with a date) and a privacy rule allowing links to
tsukumogami's public repositories; FV11 adds J7, with J7a to J7k mapping one
to one onto the eleven clauses, and names no version number. The results
file takes the shape of `walks-v0.6.0.md`: `## Release`, `## Ubuntu 24.04`
(setup prose, then one result line per sub-clause), `## FV11's Evidence,
clause by clause` with each clause quoted word for word, an Ubuntu line
carrying its sub-clause's verdict word and a macOS line reading "cut by the
owner (2026-12-16)", then `## Defects`.

The PRD's requirements set what the files hold. The release facts (R1) are
v0.7.0's publication time and the sha256 of each installed asset and
`checksums.txt`, each equal to GitHub's digest, with how the download was
checked and the installed version. The setup (R2 to R6) names the VM, the
display and the tool versions with niwa at 0.60.0, says no credential from
outside the VM was brought in and nothing under `~/.claude` or
`~/.claude.json` was read, says how bunki was launched and which readings
came from DevTools, keeps screenshots outside the repository, and
describes the walk workspace by role and shape only. J7a to J7k (R7 to R17)
each name the readings that decide them and what is expected, and the
verdict rule is fixed: held when every named reading matched, not held when
any contradicted it (naming the part), not walked when one couldn't be
taken (saying why). Defects in bunki are filed as bunki issues and linked;
a fault in niwa's own output makes the line not walked with a niwa issue
linked (R20). The change is `.md` only under `docs/` and `desktop/test/`,
in one pull request, and holds no session id, home path, VM user name,
token, private repository name or `wip/` path (R21 to R24).

## Decision Drivers

- Every held line has to rest on a reading of the real thing: the system's
  own colour setting, real niwa sessions with roles niwa recorded, the
  packaged app with its network actually gone. A method that imitates one
  of these can only support not walked.
- A reviewer compares J7h and J7d against niwa's own output, so the
  workspace has to be built by niwa dispatches whose parent links and roles
  niwa records, not by hand-edited state.
- The walk mustn't break the VM's ssh link, its existing Claude Code
  sign-in, or the workspace it's measuring; every change it makes (colour
  scheme, firewall rule, stand-in `niwa`) is undone and the undo checked.
- The record keeps the earlier walks' headings, line grammar and tone, and
  `app-walks.md` stays release-free so a later walker can repeat J7.
- Nothing private reaches the public repository: sessions are labelled by
  role, shape and creation order, never by id or name; home paths become
  `~/` paths; the VM's user name appears nowhere.
- Real sessions spend model tokens, so the workspace is as small as the
  clauses allow and its prompts are short.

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
