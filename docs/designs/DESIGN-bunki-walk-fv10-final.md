---
schema: design/v1
status: Draft
problem: |
  FV10's only walk on file, on v0.3.2, found the Started notice missing for a
  start made from the window that made the workspace, and a reply to a
  busy-read session held for minutes. v0.4.1 ships fixes for both, tested only
  against a fake niwa. The walk has to be repeated on the Ubuntu walk VM with
  the real toolkit, with the two short-lived outcomes observed precisely
  enough to call, and its results and the procedure change landed as docs.
upstream: docs/prds/PRD-bunki-walk-fv10-final.md
---

# DESIGN: bunki FV10 walk on v0.4.1

## Status

Draft

## Context and Problem Statement

The work is a manual acceptance walk, not a code change, so the technical
problem is observation: how an agent driving a VM over ssh sees and times
what the installed app shows, and how the result is written down so a
reviewer who wasn't there can trust it.

The walk runs in the Ubuntu 24.04 VM the v0.3.2 walk used: Xvfb with
openbox, rofi as the launcher, bunki installed from the release's deb, and
the walker reaching the app through screenshots, xdotool and the app's
DevTools port. The procedure lives in
[app-walks.md](../../desktop/test/app-walks.md); results go in a new
`desktop/test/walks-v0.4.1.md` beside
[walks-v0.3.2.md](../../desktop/test/walks-v0.3.2.md), with the same
sections: Release, Ubuntu 24.04, FV10's Evidence clause by clause, and
Defects. Nothing outside `docs/` and `desktop/test/` changes, and only
Markdown files change.

Two checks carry most of the risk, because both outcomes are short-lived or
timed:

- **The Started notice (J1c).** The v0.3.2 walk started a session from the
  window the workspace was made in and saw no "Started. The session shows in
  the list in a moment." in either window. v0.4.1 opens that start in the
  new workspace's own window with the notice. The requirement is exactly one
  such notice across both windows, in the window that then opens the
  session, with the session run as the shirabe skill `scope` (one that runs
  a koto workflow) and both windows captured every half second from Start
  until 15 seconds after the session opens.
- **The busy case (J3e).** On a session niwa retasked into a niwa worktree
  after it ran a git command (J2's session), the walker sends one reply at
  Your turn, lets that turn end, sends a second reply at Your turn and times
  it. It holds when, within 90 seconds of the second send (90 included), the
  next turn answers the reply, or the reply's text is back in the message
  box with bunki's sentence "niwa still reads this session as working though
  its turn has ended, so bunki stopped holding this message." The line has
  to say which outcome, the seconds it took, and whether bunki showed the
  reply as held first; a reply delivered without being held means niwa
  didn't read the session as busy, and the line says the hand-back wasn't
  exercised.

The rest of FV10 walks as before: J1a opens bunki from rofi's pick of the
installed entry, J1b makes a workspace with no Not finished note, J1d reads
the step line's workflow, state and last activity, J2a denies a `touch` and
J2b allows a push to a bare repository served over ssh to localhost with a
key made in the VM, J3a to J3d cover a reply, a held message, a question
answered in a terminal and the return within 30 seconds, and J4 lists every
point of leaving between J1b and J3e, holding only when the J3c terminal is
the one entry.

## Decision Drivers

- **Evidence a reviewer can check.** Each of the 12 sub-clauses gets one
  line, `- <sub-clause>, Ubuntu: <held|not held|not walked>. <what was
  seen>`, every try recorded, and each clause quoted word for word as
  walks-v0.3.2.md quotes it with one Ubuntu verdict that holds only when
  every sub-clause under it held.
- **Precise enough for the two fixed checks.** The notice may show for a
  second or two; the busy case has a 90-second bound and a hand-back that
  #138 makes about 60 to 70 seconds after niwa's first busy refusal. The
  observation method has to count notices per window and time the second
  reply to the second.
- **Release identity first.** The deb's sha256 must match GitHub's digest
  and `checksums.txt`, and `dpkg-query -W bunki` must report 0.4.1, before
  any line can read held; otherwise every line reads not walked with the
  reason.
- **No credential from outside.** The only credential is a key made in the
  VM for the localhost git server; presence checks (`gh auth status`,
  `git config credential.helper`, `ssh-add -l`) are recorded as present or
  absent, and nothing is signed in or copied in.
- **Public record.** The committed files, filed issues and pull request
  name no private repository, session id, home path, account, token or
  screenshot, and reference no `wip/` path.
- **The procedure stays release-free.** app-walks.md gains J1c's start
  window and skill and a J3e step, and still names no bunki release.
- **Defects filed once.** Open bunki issues are searched by the symptom's
  key words first; a match is linked, anything new is filed with what was
  seen, Ubuntu 24.04, v0.4.1 and steps to reproduce.
- **Small change.** One docs pull request, Markdown under `docs/` and
  `desktop/test/` only; fixing anything found is out of scope.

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
