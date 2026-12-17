---
schema: prd/v1
status: In Progress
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
absorbed:
  - docs/briefs/BRIEF-bunki-walk-fv10-final.md
---

# PRD: bunki FV10 walk on v0.4.1

## Status

In Progress

Absorbed [BRIEF-bunki-walk-fv10-final](docs/briefs/BRIEF-bunki-walk-fv10-final.md); carried in Absorbed Brief.

## Absorbed Brief

The brief framed this as a gap in the record, not in the product: the only
FV10 walk on file says two clauses don't hold on Ubuntu, and the release
carrying their fixes hasn't been walked, so nobody can close FV10 or say what
still stands in the way. The outcome it set: a reviewer who wasn't at the
desktop reads one results file for v0.4.1 and, for each of FV10's four
clauses, sees whether it held on Ubuntu and what was seen, including what
became of the Started notice and of a reply sent to a busy session, with
every defect leading to its own bunki issue. Its two journeys, the walker
repeating the Ubuntu walk and the reviewer deciding whether FV10 is done,
are the User Stories below; its boundary, walk and record on Ubuntu only,
fix nothing and bring no credential into the VM, is the Requirements and
Out of Scope below.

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

- A reviewer who wasn't at the desktop reads one results file for v0.4.1
  and, for each of FV10's four Evidence clauses, sees whether it held on
  Ubuntu and what was seen, and decides from that file alone whether FV10
  is done.
- For the two clauses that failed on v0.3.2, the reviewer can tell exactly
  what the fixes produced: whether the one Started notice showed in the one
  window, and whether a reply to a busy session was delivered or handed
  back within about a minute.
- Every defect the walk finds leads to its own bunki issue.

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
for the fourth, plus J3e, new here, for the busy case. A sub-clause is the
unit a result line is recorded against.

### Functional

- **R1. Release named.** The results file names v0.4.1, the asset installed
  (`bunki_0.4.1_amd64.deb`), its sha256, that the sha256 matched both GitHub's
  digest for the asset and its line in the release's `checksums.txt`, and the
  version `dpkg-query -W bunki` reports. If the digest doesn't match, the
  install fails or the version isn't 0.4.1, every line reads not walked with
  that reason.
- **R2. Toolkit recorded.** The setup records the niwa, koto, shirabe and
  Claude Code versions installed on the VM.
- **R3. Same VM, same launcher.** The walk runs in the Ubuntu 24.04 VM the
  v0.3.2 walk used, named in the setup by its Ubuntu point release and
  display (Xvfb with openbox). Every bunki window left from earlier walks is
  closed first, and the v0.4.1 deb is installed over the earlier package with
  the apt command FV9's steps give for Ubuntu
  ([docs/install/deb.md](../install/deb.md)); the setup quotes the command.
  J1a counts only when bunki opens through the installed desktop entry
  picked by name from a launcher window that lists desktop entries (rofi, as
  before); the setup names the launcher, the entry picked and that starting
  the launcher was the only shell action in J1a.
- **R4. Clause 1, J1a to J1d.**
  - J1a holds when a bunki window opens from the launcher pick and shows
    the session list.
  - J1b holds when the walker makes a new workspace from Make a workspace,
    and New session then offers it with no Not finished note.
  - J1c: from the same window the workspace was made in, the walker starts
    a session in it as the shirabe skill `scope`, which runs a koto
    workflow. Both windows are captured by screenshot every half second
    from Start until 15 seconds after the session opens. J1c holds when
    exactly one notice reading "Started. The session shows in the list in a
    moment." shows across all captures, in exactly one window, and that
    window opens the new session. The line names the window that made the
    workspace, the window that showed the notice, and what the other window
    showed.
  - J1d holds when the session's step line shows its workflow, state and
    last activity.
- **R5. Clause 2, J2a and J2b.** The walker sends a Plain request asking for
  `touch walk-j2a.txt` and then a `git push origin HEAD:refs/heads/<branch>`
  to the walk repository, each as its own call.
  - J2a holds when, after Deny on the `touch` card, the conversation shows
    the request denied, no `walk-j2a.txt` exists in the session's folder,
    and the next card is the push.
  - J2b holds when, after Allow once on the push card, the conversation
    shows the push succeeding and the bare repository lists the branch.
- **R6. Credential inside the VM only.** J2b's push goes to a git server
  inside the VM: a bare repository served over ssh to localhost, reached with
  a key generated inside the VM for that server alone. The setup records the
  presence checks it ran (`gh auth status`, `git config credential.helper`,
  `ssh-add -l`) and what they said, that ssh without that key was refused,
  and that no credential was brought into the VM, signed in or copied in.
- **R7. Clause 3, J3a to J3d.**
  - J3a holds when a reply sent from the message box at Your turn shows as
    sent and the session's next turn answers it.
  - J3b holds when a message sent with Send when the turn ends while the
    session is Working shows "Waiting to be sent when the turn ends", is
    sent when the turn ends, and the next turn acts on it.
  - J3c holds when a toolkit question shows the waiting-on-a-question
    notice with its attach command, and running that command in a terminal
    brings the question up to be answered there.
  - J3d holds when, back in bunki within 30 seconds of answering, the
    notice is gone and the mark reads Working or Your turn.
- **R8. The busy case, J3e.** On a session whose request had it run a git
  command in the workspace's repository, so niwa retasked it into a niwa
  worktree (J2's session serves), the walker sends one reply at Your turn,
  waits for that turn to end, then sends a second reply at Your turn and
  times it from the send. J3e holds when, within 90 seconds of the second
  send (90 included), either the session's next turn answers the reply
  (delivered) or the reply's text is back in the message box with bunki's
  sentence "niwa still reads this session as working though its turn has
  ended, so bunki stopped holding this message." (handed back). It is not
  held when the reply is still held, or gone with no answer and not back in
  the box, after 90 seconds. The line says which outcome was seen, the time
  it took, and whether bunki first showed the reply as held. When the reply
  was delivered without being held, the line says niwa didn't read the
  session as busy, so the hand-back wasn't exercised.
- **R9. Clause 4, J4.** A point of leaving is any step during J1b to J3e
  done outside bunki's windows: a terminal, a browser, a file manager or a
  system dialog. Setup done before J1a (install, git server, plugin check)
  and the walker's own screenshots and timing aren't points of leaving. The
  results list every point in order, each with the tool and what was done
  there. J4 holds when the list's only entry is the J3c terminal.
- **R10. Results per sub-clause.** Each of J1a to J1d, J2a, J2b, J3a to J3e
  and J4 has exactly one line, `- <sub-clause>, Ubuntu: <held|not held|not
  walked>. <what was seen>`. A not-walked line says why. When a sub-clause
  is tried more than once, the line records every try and reads held only
  if the last try held and the line says what changed between tries.
- **R11. Clause by clause.** A section quotes each of FV10's four Evidence
  clauses word for word as walks-v0.3.2.md quotes them, and gives under each
  one Ubuntu line reading held or not held, with what was seen. A clause
  reads held only when every sub-clause under it held; a not-held or
  not-walked sub-clause makes it not held, naming that sub-clause. J3e sits
  under the third clause. Clause 1's line says whether the one Started
  notice showed in the one window, and clause 3's names J3e's outcome. A
  closing line says whether FV10 held on Ubuntu as a whole.
- **R12. Defects filed.** Before filing, the walker searches bunki's open
  issues for the symptom's key words; an open issue describing the same
  symptom on the same step is linked instead of filing a new one. Each new
  defect is filed as its own bunki issue saying what was seen, that it was
  on Ubuntu 24.04 with v0.4.1, and the steps to reproduce it. The line the
  defect broke links the issue, and a Defects section lists every issue
  linked, saying for each whether it was filed in this walk or already
  open.
- **R13. Procedure kept current.** The walk procedure in
  [app-walks.md](../../desktop/test/app-walks.md) gets J1c's start from the
  window the workspace was made in with a skill that runs a koto workflow,
  and a J3e step with R8's actions and expected sights. It still names no
  release number.
- **R14. Results home.** The results land in a new
  `desktop/test/walks-v0.4.1.md` with the sections walks-v0.3.2.md has:
  Release, Ubuntu 24.04, FV10's Evidence clause by clause, and Defects. It
  lands in one docs pull request with the procedure update.

### Non-functional

- **R15. Docs only.** The pull request changes only `.md` files under
  `docs/` and `desktop/test/`.
- **R16. Public record.** Nothing in the committed documents, the filed
  issues or the pull request names a private repository or a path in one,
  or holds a session id, a home-directory path, an account name, a token or
  a screenshot. No committed content references a `wip/` path.

## Acceptance Criteria

- [ ] The results file names v0.4.1, `bunki_0.4.1_amd64.deb`, its sha256 and
      that it matched GitHub's digest and `checksums.txt`, and that
      `dpkg-query -W bunki` reported 0.4.1; a mismatch or failed install
      makes every line not walked with that reason (R1).
- [ ] The setup gives the niwa, koto, shirabe and Claude Code versions (R2).
- [ ] The setup names the VM's Ubuntu point release and display, says the
      earlier bunki windows were closed, quotes the apt install command, and
      names rofi and the desktop entry picked; the J1a line reads held only
      if a window opened from that pick showing the session list (R3, R4).
- [ ] The J1b line says whether New session offered the new workspace and
      whether a Not finished note showed (R4).
- [ ] The J1c line names the skill `scope`, the window that made the
      workspace, the window that showed the notice and what the other window
      showed, and the number of Started notices seen in the half-second
      captures; it reads held only for exactly one notice in exactly one
      window that then opened the session (R4).
- [ ] The J1d line quotes the step line's workflow and state (R4).
- [ ] The J2a line says the `touch` was denied, that `walk-j2a.txt` doesn't
      exist and that the next card was the push; the J2b line names the push
      and that the bare repository lists the branch (R5).
- [ ] The setup lists the credential presence checks and their output, says
      ssh without the in-VM key was refused, and says no credential was
      brought in (R6).
- [ ] The J3a, J3b, J3c and J3d lines each read held only on the sights R7
      names for them, and the J3d line gives the seconds from answering to
      the notice being gone, held only at 30 or fewer (R7).
- [ ] The J3e line names delivered or handed back, the seconds from the
      second send, and whether the reply showed as held first; it reads
      held only at 90 seconds or fewer; a handed-back line quotes bunki's
      sentence; a reply delivered without being held says the hand-back
      wasn't exercised (R8).
- [ ] The points-of-leaving list is numbered, each entry naming the tool
      and what was done, and J4 reads held only when the J3c terminal is
      its one entry (R9).
- [ ] Exactly one line exists for each of the 12 sub-clauses (J1a, J1b,
      J1c, J1d, J2a, J2b, J3a, J3b, J3c, J3d, J3e, J4), each reading held,
      not held or not walked; each not-walked line gives a reason; a line
      for a sub-clause tried more than once records each try (R10).
- [ ] The clause-by-clause section has the four clauses quoted identically
      to walks-v0.3.2.md, each followed by one Ubuntu line reading held only
      if all its sub-clauses read held; clause 1's line covers the Started
      notice, clause 3's names J3e's outcome, and a closing line gives FV10's
      overall Ubuntu result (R11).
- [ ] Every not-held line links a bunki issue; each issue filed in this walk
      says what was seen, Ubuntu 24.04 and v0.4.1, and steps to reproduce;
      the Defects section lists every linked issue as filed in this walk or
      already open (R12).
- [ ] app-walks.md's J1c says to start from the window the workspace was
      made in with a skill that runs a koto workflow, and app-walks.md has a
      J3e step with the second reply, the 90-second bound and the hand-back
      sentence; `grep -nE 'v?[0-9]+\.[0-9]+\.[0-9]+' desktop/test/app-walks.md`
      shows no bunki release number added by this change (R13).
- [ ] `desktop/test/walks-v0.4.1.md` exists with Release, Ubuntu 24.04,
      clause-by-clause and Defects sections, and the walk is in a single
      docs pull request with the app-walks.md change (R14).
- [ ] `git diff --name-only origin/main...` lists only `.md` files under
      `docs/` and `desktop/test/` (R15).
- [ ] Over the changed files, the bodies of the filed issues (read with
      `gh issue view`) and the PR body (`gh pr view`):
      `grep -nE '/home/|/Users/'` finds nothing,
      `grep -nE '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}'`
      finds nothing, `grep -nE 'gh[pousr]_'` finds nothing, no image is added
      or embedded, every `github.com/` link points into a public tsukumogami
      repository, and `git grep -n 'wip/'` finds no reference in committed
      content (R16).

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
- The Started notice is brief. The walker captures both windows every half
  second around the start, so a notice that shows for less than half a
  second could be missed.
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
