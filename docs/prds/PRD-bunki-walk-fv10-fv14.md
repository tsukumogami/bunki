---
schema: prd/v1
status: Draft
problem: |
  FV10 of bunki's first-version roadmap (the four journeys walked in the
  installed app on macOS and Ubuntu) and FV14 (gone sessions marked apart and a
  session removed from bunki) close only on a person walking the released app
  at a real desktop. v0.3.0 carries both, and nobody has walked their Evidence
  clauses on it, so nobody can say whether either milestone holds. The last
  macOS walk came back empty because its session couldn't operate the desktop.
goals: |
  The repository holds a record of every FV10 and FV14 Evidence clause walked
  on v0.3.0, clause by clause on Ubuntu 24.04 and on macOS, with what was seen,
  why any clause wasn't walked and a link for every defect, plus procedures the
  next walker can follow and a macOS issue a desktop-capable session can walk
  from alone.
upstream: docs/briefs/BRIEF-bunki-walk-fv10-fv14.md
---

# PRD: bunki release walks for FV10 and FV14 on v0.3.0

## Status

Draft

## Problem Statement

bunki's first-version roadmap closes each milestone on Evidence clauses a
reviewer can check. Two of them close only at a real desktop. FV10 asks a
person to install the released package by FV9's steps, open bunki from the
launcher, make a workspace, start a session as a shirabe skill and see its
step, deny one permission request and allow the next (one that needs their git
or GitHub credential), reply at a turn's end and message a working session,
follow a toolkit-question notice out and back, and list every point where they
had to leave the app. FV14 asks a person to see a gone session marked apart
from a Not running one with no message box, remove a session from bunki after
confirming and watch it leave the list, see bunki show niwa's refusal when
niwa won't remove one, and check that the removal's design was accepted before
the removal was built.

bunki v0.3.0, released on 2026-12-16, is the first release carrying FV9's
install routes and the gone-and-remove change (#108's design, #109's build).
CI drives the app headless against a fake niwa; it can't show a launcher, a
real Claude Code session asking to push with a real credential, or niwa
refusing to lose unpushed work. Nobody has walked these clauses on v0.3.0, so
neither milestone can be marked done.

The previous release walk had a second lesson. Its macOS half
([bunki#111](https://github.com/tsukumogami/bunki/issues/111)) went to an
agent session with no desktop-control tools, which walked no clause at all. A
Mac walk issue has to say first what kind of session can walk it.

## Goals

- A reviewer reads, for each FV10 and FV14 Evidence clause and each of Ubuntu
  24.04 and macOS, whether it held on v0.3.0, what was seen, and why where it
  wasn't walked, and can tell from that alone whether FV10 and FV14 are done.
- Every defect the walks find leads to its own bunki issue; a gap already
  tracked reads as tracked, not as new.
- The Mac half either gets walked or says plainly why not, in one round trip.
- The next walker repeats both walks from written procedures.

## User Stories

- As the Ubuntu walker, an agent driving the existing Ubuntu 24.04 VM over
  ssh with screenshots, xdotool and the app's DevTools port, I want procedures
  that say what to set up, do and expect for every clause, so that I can walk
  FV10 and FV14 on v0.3.0 and record each line, and record a clause as not
  walked with its reason where the VM lacks what it needs.
- As the Mac-side session, with no checkout of this repository, I want one
  GitHub issue that tells me first whether I can walk it at all and then gives
  me the release, the asset and its checksum, the steps and a template, so
  that I either walk every clause or post plainly why I couldn't.
- As a reviewer of the first-version roadmap deciding whether FV10 and FV14
  are done, I want one results file with a line per clause per system and a
  link for every defect, so that I can decide without having been at either
  desktop.
- As whoever walks the next release, I want the procedures kept in the
  repository without release numbers in their steps, so that I start a new
  results file and follow them as they are.

## Requirements

Clauses are named J (FV10's journeys) and G (FV14's gone and remove), split
into lettered sub-clauses where one Evidence clause holds several checks. A
sub-clause is the unit a result is recorded against.

### Functional

- **R1. Release named.** The results file names v0.3.0 and, per system, the
  asset installed (`bunki_0.3.0_amd64.deb` on Ubuntu; on macOS the dmg for the
  Mac's chip, `bunki-0.3.0-macos-arm64.dmg` or `bunki-0.3.0-macos-x64.dmg`),
  that its sha256 matched the digest the release lists, and the version the
  system reports for the installed app. A walk on any other version isn't
  recorded as a v0.3.0 result.
- **R2. Toolkit recorded.** Each system's setup records the niwa, koto,
  shirabe and Claude Code versions. niwa is 0.56.0 or newer; a walk on an
  older niwa isn't recorded.
- **R3. FV10 clauses**, each walked on Ubuntu 24.04 and on macOS:
  - J1a. The app installed by FV9's steps for that system opens from the
    system's launcher (R7 says what counts on each).
  - J1b. The walker makes a workspace from bunki's Make a workspace form, and
    it becomes usable for sessions.
  - J1c. The walker starts a session in that workspace, from the New session
    form, with Run as set to a shirabe skill.
  - J1d. The walker sees that session's workflow step under its header.
  - J2a. The walker denies one permission request from the page; the session
    hears no and carries on.
  - J2b. The walker allows the next request, whose action needs the walker's
    git or GitHub credential, and sees the action succeed.
  - J3a. At a turn's end (Your turn), the walker sends a reply and sees the
    session act on it.
  - J3b. While the session works, the walker sends it a message and sees the
    session act on it.
  - J3c. A toolkit question shows a notice; the walker follows it and answers
    where it says.
  - J3d. Back in the app, the notice is gone and the session is working (or
    has moved on to Your turn).
  - J4. The walker's list of every point where they had to leave the app
    during J1b to J3d holds only the hand-off J3c names.
- **R4. FV14 clauses**, each walked on Ubuntu 24.04 and on macOS:
  - G1a. With a session whose Claude Code job is gone and a Not running
    session that can be resumed listed together, the gone one is marked
    differently from the Not running mark.
  - G1b. Opening the gone one shows no message box.
  - G2a. The walker removes a session from bunki and confirms when asked.
  - G2b. The removed session leaves the list.
  - G3a. With niwa made to refuse a removal, the walker removes a session and
    bunki shows the refusal.
  - G3b. The refused session stays as it was: listed, with the same mark,
    conversation and message box.
  - G4. The design for removing a session from bunki was accepted before the
    removal was built. This one is checked once, from the repository's
    record, and needs neither system.
- **R5. Results per clause.** Each sub-clause in R3 and R4 has one line per
  system reading held, not held or not walked, with what was seen. A
  not-walked line says why. G4 has one line, under its own heading.
- **R6. Credentials stay where they are.** J2b uses only a git or GitHub
  credential already present where the walk runs. On the Mac that is the
  person's own sign-in. On Ubuntu, the walker checks whether the VM has one
  without reading any credential; if it has none, J2b reads not walked there
  with that reason. No credential is ever put into the VM.
- **R7. Launcher.** On macOS, J1a counts when bunki opens from Launchpad or
  from Applications in Finder, with the first-open prompts recorded. On
  Ubuntu, J1a counts only when bunki opens through the desktop entry the
  `.deb` installed, from a launcher a person would use; running the binary
  from a shell doesn't count. The design settles how the VM, which has no
  graphical launcher as it stands, meets this, and the results file records
  what was used.
- **R8. Points of leaving.** The results file lists, per system, every point
  where the walker had to leave the app during J1b to J3d, in order, with what
  they did there. Points before the app is first opened (download, checksum,
  install, first-open prompts) are recorded in setup and aren't part of J4.
- **R9. Gone and refusal setup.** The procedure says how a walker brings
  about a gone session (its Claude Code job removed while niwa keeps listing
  it) and a resumable Not running one, and how to make niwa refuse a removal
  without bunki doing anything unusual (for example a session whose instance
  holds a commit nobody pushed). Setup records the method used.
- **R10. Procedures.** Release-independent procedures for the FV10 walk and
  the FV14 walk are committed under `desktop/test/`, next to the earlier walk
  procedures. For each sub-clause they name the setup, the actions and exactly
  what should be seen, in bunki v0.3.0's own words.
- **R11. macOS by one issue.** One GitHub issue in tsukumogami/bunki carries
  the whole macOS walk on its own: release v0.3.0, the asset names and sha256
  digests for both chips, exact steps, a pass condition per sub-clause, and a
  results template in the results file's line format. It relies on nothing on
  this host or in this branch. Its body is never edited once its link is
  sent.
- **R12. Desktop control stated first.** The issue's setup opens by saying the
  walk needs a session that can see and operate the GUI (computer use) or a
  person at the Mac, and what to post if the session has neither: one comment
  saying so, with every line not walked and that reason, and no further steps.
- **R13. Agreement in comments.** The Mac session posts its results in the
  issue; the results are agreed with it in the issue's comments, and only
  agreed lines are copied into the results file, unchanged, with links to the
  results comment and the agreeing comment.
- **R14. Defects.** Each new defect is filed as its own bunki issue saying
  what was seen, on which system and how to reproduce it, and the line it
  broke links it. A finding an open issue already tracks links that issue and
  isn't filed again (for example #71 for niwa's retask notice, #88 for raw
  command tags in a skill session's first request). A linked known issue
  alone doesn't make a clause not held unless it breaks what the clause
  checks.
- **R15. Results home.** The results land in one file under `desktop/test/`,
  with a section per system and a section for G4, in the same docs pull
  request as the procedures.

### Non-functional

- **R16. Docs only.** The pull request changes documents only: `.md` files
  under `docs/` and `desktop/test/`.
- **R17. One line per result.** Each result is a single list item in the
  shared format; setup notes, the points-of-leaving list and the defects part
  are the only prose.
- **R18. Public record.** Nothing in the committed documents, the macOS issue
  or the pull request names a private repository or a path in one, or holds a
  session id, a home-directory path, an account name, a token or a
  screenshot. The roadmap is named only as the first-version roadmap and its
  milestones as FV9, FV10 and FV14.

## Acceptance Criteria

- [ ] The results file names v0.3.0 and, per system, the asset installed,
      that its sha256 matched the listed digest, and an app version of 0.3.0
      (R1).
- [ ] Each system's setup gives the niwa, koto, shirabe and Claude Code
      versions, with niwa at 0.56.0 or newer (R2).
- [ ] The Ubuntu section and the macOS section each hold 11 J lines (J1a,
      J1b, J1c, J1d, J2a, J2b, J3a, J3b, J3c, J3d, J4) and 6 G lines (G1a,
      G1b, G2a, G2b, G3a, G3b), 34 lines in all, each reading held, not held
      or not walked with what was seen (R3, R4, R5).
- [ ] G4 has one line under its own heading, citing #108's and #109's merge
      commits and times and the design's status at #108's merge (R4).
- [ ] Every not-walked line gives a reason (R5).
- [ ] The J2b lines name the action allowed without naming an account; a
      not-walked Ubuntu J2b says the VM had no credential, and nothing in the
      record or the VM's history shows a credential added (R6).
- [ ] The J1a lines say what was clicked or typed to open bunki; the Ubuntu
      setup names the launcher and the desktop entry it opened, and doesn't
      read held for a shell run of the binary (R7).
- [ ] Each system's section has a points-of-leaving list for J1b to J3d, and
      a J4 reading held names only the J3c hand-off in it (R8).
- [ ] The setup says how the gone session, the Not running session and the
      refused removal were brought about (R9).
- [ ] Procedures for FV10 and FV14 are committed under `desktop/test/`, each
      sub-clause with setup, actions and expected sight, and neither names a
      release in its steps (R10).
- [ ] The macOS issue exists in tsukumogami/bunki with v0.3.0, both dmg names
      and digests, steps and a pass condition for every sub-clause, and a
      template in the results file's format; its body shows no edit after
      its link was sent (R11).
- [ ] The issue's setup opens with the desktop-control requirement and the
      no-control comment to post (R12).
- [ ] The macOS section's lines match, word for word, the issue comment they
      were agreed in, and link that comment and the agreeing one (R13).
- [ ] Every not-held line links an issue; each new one says what was seen, on
      which system and how to reproduce it; no new issue duplicates an open
      one (R14).
- [ ] The results are in one file under `desktop/test/` with Ubuntu, macOS
      and G4 sections, and the pull request touches only `.md` files under
      `docs/` and `desktop/test/` (R15, R16).
- [ ] Each result is one list item (R17).
- [ ] `git grep -nE '/home/|/Users/'` over the new files finds nothing, and no
      committed file, issue or PR body names a private repository (R18).

## Out of Scope

- Fixing anything the walks find. Each defect gets its own issue and change.
- Any code, test or CI change, including making CI cover a real desktop.
- Putting a git or GitHub credential into the Ubuntu VM.
- Using the second Ubuntu VM, which has GNOME but no signed-in Claude Code
  and must not be given a credential.
- Re-walking FV7 to FV13's permission and window checks, and any release other
  than v0.3.0.
- Closing #92 and #93 or marking FV10 and FV14 done on the roadmap; the
  results are the input to that, made by the roadmap's owner.
- Windows, Ubuntu versions other than 24.04, and desktops other than the ones
  the walks use.

## Known Limitations

- The Ubuntu walker drives the VM through ssh, screenshots, xdotool and the
  app's DevTools port, not with a person's hands. What it sees is what the page
  shows, but a person's sense of where they "left the app" is read off the
  steps, not felt.
- The VM's display is X11 from Xvfb with openbox, not a GNOME session, so the
  Ubuntu J1a can't use GNOME's app grid that the install docs describe.
- The Mac results reach the record second hand, through the issue's comments.
- Whether the VM holds a git or GitHub credential isn't known until the walk;
  J2b on Ubuntu may read not walked.

## Decisions and Trade-offs

- **Sub-clauses.** FV10's and FV14's Evidence clauses each hold several
  checks, so they're split into lettered sub-clauses (J1a to J4, G1a to G4),
  as the previous walk split its checks, so a result names exactly what held.
- **G4 once, from the record.** The design-order clause is about the
  repository's history, not the app, so it's one line, checked from #108's and
  #109's merges. The design reached Planned inside #108, past its acceptance
  commit, which counts as accepted; the line says so.
- **Message while working.** J3b uses the message box's default while the
  session works, Send when the turn ends, and judges the session acting on the
  held message once delivered. Interrupt and send is the other choice; the
  procedure may walk it too but J3b doesn't depend on it.
- **Credential on Ubuntu.** The brief's boundary keeps credentials out of the
  VM, so a missing credential costs J2b on Ubuntu rather than adding one.
- **Refusal by unpushed work.** niwa refuses a removal of a session whose
  instance holds an unpushed commit, which is the refusal FV14's PRD names and
  needs no change to niwa or bunki. A running session would also be refused,
  but that doesn't show the protection that matters.
- **The launcher on the VM.** Left to the design, which has to choose between
  giving the VM a launcher that reads installed desktop entries and launching
  the `.deb`'s entry by command as a recorded qualification.
