---
schema: prd/v1
status: Draft
problem: |
  The reviewer deciding whether FV10 of bunki's first-version roadmap is done
  has only the v0.3.2 walk, which found two of FV10's four Evidence clauses not
  held on Ubuntu (bunki#134, bunki#135). v0.4.1 ships fixes for both, but
  nobody has walked FV10 on it, so FV10 can't be closed or kept open on
  evidence.
goals: |
  The repository holds a record of FV10 walked on v0.4.1 on Ubuntu, clause by
  clause, saying held or not held with what was seen, including which outcome
  the two fixed clauses produced, with a bunki issue for every defect found,
  so a reviewer can decide from it alone whether FV10 is done.
upstream: docs/briefs/BRIEF-bunki-walk-fv10-final.md
---

# PRD: bunki FV10 walk on v0.4.1

## Status

Draft

## Problem Statement

FV10 of bunki's first-version roadmap closes only when a reviewer, at a real
desktop, sees its four Evidence clauses hold on the released package. The
last walk, recorded in
[walks-v0.3.2.md](../../desktop/test/walks-v0.3.2.md), walked them on Ubuntu
24.04 on v0.3.2 and found two not held. A start made from the window the
workspace was made in showed no Started notice in either window
([bunki#134](https://github.com/tsukumogami/bunki/issues/134)), and a reply
sent at Your turn, on a session niwa read as busy after a retask into a niwa
worktree, stayed held for more than seven minutes
([bunki#135](https://github.com/tsukumogami/bunki/issues/135)).

v0.4.1, released on 2026-12-17, carries the fixes:
[bunki#137](https://github.com/tsukumogami/bunki/pull/137) opens such a start
in the new workspace's own window with the Started notice, and
[bunki#138](https://github.com/tsukumogami/bunki/pull/138) hands a held reply
back to the message box when niwa keeps refusing it as busy after the turn
ended. Their tests run against a fake niwa in a headless app. Nobody has
walked FV10 on v0.4.1, so the only record still says FV10 doesn't hold.

## Goals

The goals are the brief's outcome, cited here rather than restated: a
reviewer who wasn't at the desktop reads one results file for v0.4.1 and
decides from it whether FV10 is done. See the
[BRIEF](../briefs/BRIEF-bunki-walk-fv10-final.md)'s User Outcome.

## User Stories

- As the walker, an agent driving the existing Ubuntu 24.04 walk VM over ssh
  with screenshots, xdotool and the app's DevTools port, I want to repeat the
  v0.3.2 walk on v0.4.1 from the written procedure, with the two checks that
  failed last time spelled out, so that I can record each line and say which
  outcome the fixes produced.
- As a reviewer of the first-version roadmap deciding whether FV10 is done, I
  want one results file with a line per sub-clause, the four clauses quoted
  with an Ubuntu verdict each, and a link for every defect, so that I can
  decide without having been at the desktop.

## Requirements

Sub-clauses keep the names the earlier walks used: J1a to J1d for the first
Evidence clause, J2a and J2b for the second, J3a to J3d for the third and J4
for the fourth. A sub-clause is the unit a result line is recorded against.

### Functional

- **R1. Release named.** The results file names v0.4.1, the asset installed
  (`bunki_0.4.1_amd64.deb`), its sha256, that the sha256 matched both GitHub's
  digest for the asset and its line in the release's `checksums.txt`, and the
  version `dpkg-query -W bunki` reports. If the digest doesn't match or the
  version isn't 0.4.1, every line reads not walked with that reason.
- **R2. Toolkit recorded.** The setup records the niwa, koto, shirabe and
  Claude Code versions installed on the VM.
- **R3. Same VM, same launcher.** The walk runs in the Ubuntu 24.04 VM the
  v0.3.2 walk used. Any bunki window left from earlier walks is closed first.
  The deb is installed by FV9's steps for Ubuntu
  ([docs/install/deb.md](../install/deb.md)), and J1a counts only when bunki
  opens through the installed desktop entry picked by name from a launcher
  window that lists desktop entries (rofi on the VM's openbox display, as
  before); the setup names the launcher and that it was the only shell
  action in J1a.
- **R4. Clause 1, J1a to J1d.** J1a: bunki opens from the launcher. J1b: the
  walker makes a new workspace from Make a workspace, and New session then
  offers it without a Not finished note. J1c: from the same window the
  workspace was made in, the walker starts a session in it as a shirabe
  skill that runs a koto workflow; it holds when exactly one notice reading
  "Started. The session shows in the list in a moment." shows, in exactly
  one window, and that window opens the new session. The line names which
  window showed the notice and what the other window showed. J1d: the
  session's step line shows its workflow, state and last activity.
- **R5. Clause 2, J2a and J2b.** J2a: the walker presses Deny on one
  permission card; the conversation shows it denied and the next action isn't
  the denied one. J2b: the walker presses Allow once on the next card, a
  `git push` to the walk repository, and the conversation shows the push
  succeeding and the repository lists the pushed branch.
- **R6. Credential inside the VM only.** J2b's push goes to a git server
  inside the VM: a bare repository served over ssh to localhost, reached with
  a key generated inside the VM for that server alone. The setup records that
  ssh without that key is refused, and that no credential was brought into
  the VM from outside, signed in or copied in.
- **R7. Clause 3, J3a to J3d.** J3a: at Your turn, a reply sent from the
  message box is answered by the session's next turn. J3b: while the session
  is Working, a message sent with Send when the turn ends shows held, is sent
  when the turn ends, and the next turn acts on it. J3c: a toolkit question
  shows the waiting-on-a-question notice with its attach command, which the
  walker runs in a terminal to answer. J3d: back in bunki within 30 seconds
  of answering, the notice is gone and the mark reads Working or Your turn.
- **R8. The busy case.** On the session J3a used, after it was retasked
  into a niwa worktree, the walker sends a second reply at Your turn and
  times it from the send. It holds when, within 90 seconds of the send,
  either the next turn answers the reply (delivered) or the reply is back in
  the message box with bunki's sentence that niwa still reads the session as
  working (handed back). It is not held when the reply is still held, or
  gone without an answer, after 90 seconds. The line says which outcome was
  seen, how long it took, and whether bunki showed the reply as held first.
- **R9. Clause 4, J4.** The results list, in order, every point during J1b to
  J3d where the walker left bunki's windows to get a step done (a terminal,
  a browser, a file manager, a system dialog), each with what was done
  there. J4 holds when the list's only entry is the J3c terminal.
- **R10. Results per sub-clause.** Each of J1a to J4 has one line reading
  held, not held or not walked, with what was seen; the busy case of R8 is
  recorded in J3a's line or a line of its own. A not-walked line says why.
- **R11. Clause by clause.** A section quotes each of FV10's four Evidence
  clauses word for word and gives under each one Ubuntu line saying held or
  not held, with what was seen. A clause is held only when every sub-clause
  under it held. Clause 1's line says whether the one Started notice showed
  in the one window, and clause 3's says which busy-case outcome was seen.
- **R12. Defects filed.** Each new defect is filed as its own bunki issue
  saying what was seen, on which system and how to reproduce it, after a
  search of bunki's open issues for the symptom; a finding an open issue
  already tracks links that issue instead. The line the defect broke links
  the issue, and a Defects section lists every issue linked.
- **R13. Procedure kept current.** Where the walk procedure in
  [app-walks.md](../../desktop/test/app-walks.md) doesn't say what this walk
  checks (J1c's start from the window the workspace was made in, the
  skill's koto workflow, and R8's busy case), it is updated so the next
  walker repeats the check; it still names no release number.
- **R14. Results home.** The results land in a new
  `desktop/test/walks-v0.4.1.md`, shaped like walks-v0.3.2.md, in one docs
  pull request with any procedure update.

### Non-functional

- **R15. Docs only.** The pull request changes only `.md` files under
  `docs/` and `desktop/test/`.
- **R16. Public record.** Nothing in the committed documents, the filed
  issues or the pull request names a private repository or a path in one,
  or holds a session id, a home-directory path, an account name, a token or
  a screenshot. No committed content references a `wip/` path.

## Acceptance Criteria

- [ ] The results file names v0.4.1, `bunki_0.4.1_amd64.deb`, its sha256 and
      that it matched GitHub's digest and `checksums.txt`, and the version
      `dpkg-query -W bunki` reported; a mismatch makes every line not walked
      with that reason (R1).
- [ ] The setup gives the niwa, koto, shirabe and Claude Code versions (R2).
- [ ] The setup names the VM as the one the v0.3.2 walk used, the launcher
      window and the desktop entry picked; a J1a line reporting a shell
      launch doesn't read held (R3).
- [ ] The J1c line says from which window the start was made, how many
      Started notices showed and in which window, and that the new session
      opened in that window; it reads held only for exactly one notice in
      exactly one window (R4).
- [ ] The J2b line names the push allowed and that the bare repository in
      the VM lists the pushed branch; the setup says ssh without the
      in-VM key was refused and that no credential was brought in (R5, R6).
- [ ] Lines for J3a, J3b, J3c and J3d each read held, not held or not
      walked with what was seen (R7).
- [ ] The busy-case result says whether the reply was delivered or handed
      back, the time from send to that outcome, and reads held only when it
      was 90 seconds or less (R8).
- [ ] The points-of-leaving list for J1b to J3d is numbered and names each
      window or tool and what was done; a held J4 has one entry, the J3c
      terminal (R9).
- [ ] Every sub-clause J1a to J4 has exactly one line, each reading held,
      not held or not walked, and each not-walked line gives a reason (R10).
- [ ] The clause-by-clause section has four quoted clauses, each followed by
      one Ubuntu line reading held or not held; a clause reads held only if
      all its sub-clauses did; clause 1's line covers the Started notice and
      clause 3's names the busy-case outcome (R11).
- [ ] Every not-held line links a bunki issue; each newly filed issue says
      what was seen and how to reproduce it; the Defects section lists every
      linked issue (R12).
- [ ] app-walks.md's J1c says to start from the window the workspace was
      made in with a skill that runs a koto workflow, and it has a step for
      the busy case; `grep -nE '0\.4\.1' desktop/test/app-walks.md` finds
      nothing (R13).
- [ ] `desktop/test/walks-v0.4.1.md` exists with Release, Ubuntu 24.04,
      clause-by-clause and Defects sections (R14).
- [ ] `git diff --name-only origin/main...` lists only `.md` files under
      `docs/` and `desktop/test/` (R15).
- [ ] Over the changed files, the issue bodies and the PR body,
      `grep -nE '/home/|/Users/'` and a lowercase-UUID search find nothing,
      no image is added or embedded, no private repository is named, and
      `git grep -n 'wip/'` finds no reference in committed content (R16).

## Out of Scope

- Fixing anything the walk finds; each defect gets its own issue and later
  change.
- macOS, which was cut from this roadmap's walks.
- FV14, FV7 to FV13 and any walk other than FV10, and any release but
  v0.4.1.
- Bringing any git or GitHub credential into the VM, or signing in there.
- Fixing niwa's stale busy reading behind bunki#135; the walk records what
  bunki does with it.
- Marking FV10 done on the roadmap or closing its issues; the results are
  the input to that, made by the roadmap's owner.

## Known Limitations

- The busy case depends on niwa still reading the session as busy after its
  turn ended, which is niwa's behavior and not bunki's. If the installed
  niwa delivers the second reply at once, the walk sees only the delivered
  outcome and can't show the hand-back.
- The Started notice is brief. The walker samples both windows often around
  the start, so a notice that shows for less than the sampling interval
  could be missed.
- The VM's display is Xvfb with openbox, not a GNOME session, so J1a uses
  rofi rather than GNOME's app grid.
- The walker is an agent driving the VM, not a person's hands; points of
  leaving are read off the steps taken.

## Decisions and Trade-offs

- **Same shape as v0.3.2.** The results follow walks-v0.3.2.md section for
  section, so a reviewer can read the two walks side by side. A shorter
  file covering only the two fixed clauses was rejected: the task asks for
  all four clauses walked on v0.4.1.
- **A 90-second bound for the busy case.** #138 hands a reply back about 60
  to 70 seconds after niwa's first busy refusal, and the task says "within
  about a minute". 90 seconds from the send leaves room for the retry
  interval without accepting the minutes-long hold of #135.
- **The procedure is updated.** app-walks.md doesn't name the window a J1c
  start is made from, uses a skill with no koto workflow as its example, and
  has no busy-case step. Recording only in the results file was rejected,
  since the next walker would miss both checks; the update stays limited to
  what this walk checks.
- **Defects are filed.** The task allows filing a bunki issue for each
  defect found and asks that each be linked from the results, so new
  defects are filed rather than only proposed.
