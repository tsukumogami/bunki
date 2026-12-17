---
schema: design/v1
status: Accepted
problem: |
  FV10's only walk on file, on v0.3.2, found the Started notice missing for a
  start made from the window that made the workspace, and a reply to a
  busy-read session held for minutes. v0.4.1 ships fixes for both, tested only
  against a fake niwa. The walk has to be repeated on the Ubuntu walk VM with
  the real toolkit, with the two short-lived outcomes observed precisely
  enough to call, and its results and the procedure change landed as docs.
decision: |
  Walk FV10 on the same Ubuntu 24.04 VM with the checked v0.4.1 deb,
  observing J1c's Started notice and J3e's busy-case reply through stamped
  screenshot bursts with DevTools reads where text is in doubt. Gather
  defects during the walk and link or file them before writing the results.
  Record the results in walks-v0.4.1.md in walks-v0.3.2.md's shape (done),
  amend app-walks.md's J1c and add a J3e step, and land both in one docs
  pull request.
rationale: |
  Screenshots keep each line about what a person would see, and stamped
  captures plus DevTools text make the notice count and the 90-second
  timing exact; DevTools alone could count hidden nodes and watching live
  leaves no record. Amending the procedure in place keeps it in walk order
  for the next walker, where an appendix would be missed. Filing defects
  after the walk keeps timed steps uninterrupted and lets the results be
  written once with every link.
upstream: docs/prds/PRD-bunki-walk-fv10-final.md
decision_provenance: inline-resolved
---

# DESIGN: bunki FV10 walk on v0.4.1

## Status

Accepted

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

### Decision 1: How the walker sees and times the short-lived outcomes

Resolved inline.

J1c's notice may show for a second or two, in either of two windows, and
J3e's outcome has to be timed against a 90-second bound with a hand-back
that #138 makes about a minute after niwa's first busy refusal. The
question is what the walker reads to count notices and time the reply.

Key assumptions:

- The app's DevTools port is reachable inside the VM, as it was on v0.3.2.
- A notice shorter than the gap between captures can still be missed; the
  PRD names this as a known limitation.

#### Chosen: Timed screenshot bursts, with DevTools reads for exact text

Both windows are captured in quick succession, each capture stamped with
the time, through J1c's interval and through J3e from the second send to
an outcome. Where an image leaves text in doubt, the walker reads the
window's visible text over the DevTools port. Notice counts and J3e's
seconds come from the stamped captures, and what each line describes is
what was on screen, so a DOM node that exists but isn't shown doesn't
count.

#### Alternatives Considered

- **DevTools only.** Exact, but the clause is about what a person sees,
  and a node can be present while hidden or off-screen.
- **Watching live.** Leaves no record, and the walker is an agent.

### Decision 2: How the procedure update is laid out

Resolved inline.

app-walks.md has one section per sub-clause in walk order, and results
files follow that order. Its J1c doesn't say which window the start is made
from and uses `explore` as its example skill; it has no busy-case step, and
J4 lists points of leaving "during J1b to J3d".

Key assumptions:

- Changing J1c's example skill doesn't affect earlier results files, which
  record what they walked.

#### Chosen: Amend J1c in place, add a J3e section after J3d

J1c's Do says to start from the window the workspace was made in, with Run
as `scope`, and to capture both windows in quick succession from Start
until 15 seconds after the session opens; its Expect says exactly one
Started notice, in one window, which then opens the session. A new "J3e: A
reply to a session niwa reads as busy" section follows J3d with the two
replies, the 90-second bound, both outcomes and the hand-back sentence.
J4's range becomes J1b to J3e. No release number is added.

#### Alternatives Considered

- **An appendix for the v0.4.1 checks.** The next walker would read J1c
  without its start window and miss the appendix.
- **Only in the results file.** The PRD rejected this: the procedure is
  what the next walk follows.

### Decision 3: When defects are filed

Resolved inline.

A not-held line has to link its issue, and the PRD wants an open-issue
search before each filing.

#### Chosen: Note during the walk, file before the results are written

The walker notes each defect as it happens, finishes the walk, then
searches bunki's open issues for each symptom and links or files, so the
results are written once with every link in place.

#### Alternatives Considered

- **File as each defect is seen.** Interrupts timed steps such as J3e.
- **Propose issues in the report only.** The PRD decided defects are filed.

## Decision Outcome

The walk runs on the same Ubuntu 24.04 VM with v0.4.1 installed over the
earlier package once its digest checks out. The two timed checks are
observed by stamped screenshot bursts, with DevTools reads where text is in
doubt, which gives a reviewer what was on screen with counts and seconds.
Defects are gathered during the walk and linked or filed before the
results are written, so walks-v0.4.1.md is written once in walks-v0.3.2.md's
shape. app-walks.md carries J1c's start window and skill and a J3e step for
the next walker. Both files land in one docs pull request.

The walk has been run and its results are committed on this branch as
`desktop/test/walks-v0.4.1.md`: all four clauses held on Ubuntu, the
Started notice showed once in the new workspace's window, a reply niwa kept
refusing as busy was handed back about 70 seconds after it was sent, and no
new defect was found. What remains is the procedure update and the pull
request.

## Solution Architecture

### Overview

No product code changes. The deliverable is two Markdown files in one pull
request: the new results file, already committed, and the updated
procedure. The walk itself ran in the VM and produced the evidence the
results file describes.

### Components

- **Walk VM.** Ubuntu 24.04 under Xvfb with openbox, reached over ssh;
  rofi as the launcher; bunki from `bunki_0.4.1_amd64.deb` installed with
  `sudo apt install ./bunki_0.4.1_amd64.deb` as docs/install/deb.md gives
  it; niwa, koto, shirabe and Claude Code as installed there.
- **Localhost git server.** A bare repository owned by a locked-password
  user, served over ssh to localhost, reached by a key made in the VM for
  that server alone; the J1b workspace clones it and J2b pushes to it.
- **Observation.** Stamped screenshots of the display and the app's
  DevTools port, read from the walker's side over ssh.
- **`desktop/test/walks-v0.4.1.md`** (new, committed). Release, Ubuntu
  24.04 (setup notes, a line per sub-clause, the recreated busy case and
  the points of leaving), FV10's Evidence clause by clause, Defects.
- **`desktop/test/app-walks.md`** (to change). J1c amended, a J3e section
  added after J3d, J4's range extended to J3e.
- **bunki issues.** One per new defect, or a link to a matching open one;
  this walk found none new.

### Key Interfaces

- **Result line:** `- <sub-clause>, Ubuntu: <held|not held|not walked>.
  <what was seen>[ <issue link>]`, one per sub-clause.
- **Clause verdict:** each of the four Evidence clauses quoted word for
  word as walks-v0.3.2.md quotes them, followed by one Ubuntu line, held
  only when every sub-clause under it held, and a closing FV10 line.
- **Release block:** v0.4.1, the asset, its sha256 checked against
  GitHub's digest and `checksums.txt`, and `dpkg-query -W bunki`'s version.
- **J1c procedure:** start from the window the workspace was made in, Run
  as `scope`, capture both windows from Start until 15 seconds after the
  session opens; expect exactly one "Started. The session shows in the
  list in a moment." in one window, which then opens the session.
- **J3e procedure:** on J2's session, a first reply at Your turn, the turn
  allowed to end, a second reply at Your turn timed from the send; expect
  within 90 seconds either the next turn answering it or its text back in
  the message box with "niwa still reads this session as working though
  its turn has ended, so bunki stopped holding this message."; the line
  says which, the seconds, and whether the reply was held first.

The procedure text in app-walks.md uses bunki's own words for the notice
and the hand-back sentence, and the same wording walks-v0.4.1.md records,
so the next walker compares like with like.

### Data Flow

1. Check and install v0.4.1, record toolkit versions and the credential
   presence checks, confirm ssh without the in-VM key is refused.
2. Walk J1a to J4 with stamped captures kept in scratch space outside the
   repository, noting defects and points of leaving.
3. Search open bunki issues per defect; link or file.
4. Write walks-v0.4.1.md (done) and update app-walks.md.
5. Run the public-record greps over the changed files and the PR body and
   open one docs pull request.

## Implementation Approach

### Phase 1: Walk and record (done)

Install and check v0.4.1, walk J1a to J4 on the VM, search for defects and
write the results file.

Deliverables:

- `desktop/test/walks-v0.4.1.md` (committed on this branch)

### Phase 2: Update the procedure and open the pull request

Amend J1c and add J3e in app-walks.md, run the public-record checks, and
open one docs pull request carrying both files.

Deliverables:

- `desktop/test/app-walks.md`
- one docs pull request

## Security Considerations

**Downloaded package.** The walk installs `bunki_0.4.1_amd64.deb` as root,
so a tampered or wrong asset is the main risk. Its sha256 is checked
against GitHub's digest for the asset and the release's `checksums.txt`
before install, and `dpkg-query -W bunki` must report 0.4.1; any mismatch
makes every line not walked. The install happens only in the disposable
walk VM.

**Permissions.** Root in the VM is used for apt and for the git user. The
one action a session is allowed to take, J2b's push, is allowed once only
when the card's full command is exactly that push; any other command,
remote, chained command or extra argument is denied and noted. The push
goes to a bare repository on localhost reached by a key made in the VM for
that server alone.

**Credentials.** No git or GitHub credential is brought into the VM or
signed in there. `gh auth status`, `git config credential.helper` and
`ssh-add -l` are recorded as present or absent only, never their output's
accounts or scopes, and ssh without the in-VM key must be refused. The
walker's own ssh connection to the VM forwards no agent, so no outside key
is reachable from inside. Claude Code in the VM runs on the sign-in the
walk VM already holds for its sessions; the walk adds none, and since a
session acts with that sign-in, the only repository its workspace clones is
the localhost one.

**Observation channel.** The app's DevTools port listens on the VM's
loopback only and is reached through the walker's ssh connection, never
exposed on another interface. Captures and notes stay in scratch space
outside the repository and are deleted once the results are written.

**Release checks.** GitHub's asset digest and `checksums.txt` come from the
same release, so together they catch a corrupted or swapped download but
not a compromised release; the walk trusts the release as published, which
is what it is testing.

**Toolkit.** niwa, koto, shirabe and Claude Code in the VM come from their
own releases and their versions are recorded. Nothing from the VM flows
back into the repository except Markdown the walker writes.

**Public record.** The results, any filed issues and the pull request are
public. Before committing and before opening the PR, the walker greps the
changed files, issue bodies and PR body for home-directory paths, UUIDs in
either case, token prefixes, email addresses, IP addresses, `github.com/`
links outside public tsukumogami repositories and `wip/` references, and
commits no screenshot. That includes the results file already committed on
the branch. Residual risk is an identifier the greps don't match, such as
an account or host name in quoted app text; the walker reads each line for
that before the pull request opens.

## Consequences

### Positive

- A reviewer gets one file that decides FV10 on Ubuntu for v0.4.1, read
  side by side with v0.3.2's.
- The two fixed checks have stamped times and counts behind their lines.
- The next walk inherits a procedure that names the J1c start window and
  the busy case.

### Negative

- The busy case had to be recreated, since it depends on niwa still
  reading a finished turn as busy, which is niwa's behavior.
- A notice shorter than the gap between captures could be missed.
- The walk uses Xvfb with openbox and rofi, not a GNOME desktop.
- Captures aren't committed, so the record rests on the walker's
  descriptions.

### Mitigations

- The results file has a section saying how the busy case was recreated,
  so a reviewer knows what was shown.
- DevTools reads narrow the window for a missed notice, and the PRD's known
  limitations say what remains.
- The setup names the display and launcher, as the v0.3.2 walk did.
- Each line states what was seen in words precise enough to check against
  a re-walk.
