---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-walk-fv15.md
milestone: "bunki FV15 walk on v0.5.0"
step_count: 1
---

# PLAN: bunki FV15 walk on v0.5.0

## Status

Active

## Scope Summary

Walk FV15 clause 1, and the checks for bunki#140, bunki#141 and bunki#142, on
the installed v0.5.0 deb in the Ubuntu 24.04 walk VM, then record the results
in `desktop/test/walks-v0.5.0.md` and a J5 section in
`desktop/test/app-walks.md`, in one docs pull request. Fixing anything found,
FV15 clause 2 and macOS are out of scope.

## Decomposition Strategy

Walking skeleton with a single step. The walk's evidence exists only once the
whole walk has run, and the J5 procedure is written from what the walk
actually did, so step 1 crosses the full path on the real release: download
and digest check, apt install in the VM, bunki opened from rofi with a
DevTools port, a real long conversation, J5a to J5e read, defects searched
and filed, and both files landed in one pull request.

## Steps

### Step 1: The FV15 walk on v0.5.0 is recorded in a docs pull request

**Goal**: A reviewer who wasn't at the desktop can open one docs pull request in tsukumogami/bunki and decide from it whether FV15 clause 1 holds on Ubuntu for v0.5.0. The walk crosses the whole path: the v0.5.0 deb is downloaded and digest-checked against GitHub's asset digest and `checksums.txt`, installed with apt in the existing Ubuntu 24.04 walk VM (Xvfb and openbox, driven over ssh), bunki is opened from rofi with the installed entry, a real long conversation is made in a session through bunki's message box, J5a to J5e are read with screenshots and DevTools, defects are searched for and filed as bunki issues, and the results and a J5 procedure land in one pull request.

**Status of the walk**: The session that owns this plan has already run the walk on 2026-12-17 and filed its two defects, bunki#151 and bunki#154. Its measured results are stored in that session's koto context, `koto context get execute-bunki-walk-fv15 walk/results.md`. This step doesn't walk again: it writes those results up as `walks-v0.5.0.md` and adds the J5 procedure, and every criterion below is judged against those stored results. The stored notes name the VM's user, home paths and the session's id; none of that goes into the files. Where they describe the DevTools run, the J5 procedure says to start `/opt/bunki/bunki` with the launcher's environment plus `--remote-debugging-port=<port>` after the launcher-opened checks.

**Acceptance Criteria**:

- [ ] The Release section names v0.5.0, `bunki_0.5.0_amd64.deb`, its sha256, that the sha256 matched both GitHub's digest for the asset and its line in the release's `checksums.txt`, and that `dpkg-query -W bunki` reported 0.5.0. If any of these failed, every result line and the clause line read "not walked" and give that reason.
- [ ] The setup under the Ubuntu 24.04 heading names the VM's Ubuntu point release and its display (Xvfb with openbox), says earlier bunki windows were closed first, quotes the apt install command that was run, and names rofi and the installed desktop entry that was picked. It gives the niwa, koto, shirabe and Claude Code versions and says whether a default web browser is set.
- [ ] The setup lists `gh auth status`, `git config credential.helper` and `ssh-add -l` with what each printed, and says no git or GitHub credential was brought onto the VM and Claude Code's existing sign-in was left as it was.
- [ ] The setup says the conversation was made in a real session through bunki's message box, and gives the number of turns, of numbered messages (60 or more, counted from the session's own record rather than from bunki), and of tool calls. It names the numbered message written between two tool calls, lists the Markdown message's elements (heading, bulleted list, bold text, inline code, fenced code block, table, https link, HTML tag), says which numbers were skipped or re-asked if any, and says Earlier messages showed when the conversation opened.
- [ ] The setup says what the order control showed when the conversation first opened and whether Oldest first had to be picked before J5a.
- [ ] The J5a line (setting off) names the first and last numbered message in the window and where the message box, the tool-call control and Earlier messages sat. It reads "held" only if the items ran oldest to newest downward, the message box was below them and Earlier messages was above them.
- [ ] The J5b line (setting on) gives the order from the top of the message box, any permission card or hand-off notice, the tool-call control and the items, names the first and last numbered message, places Earlier messages, and gives the scroll position read through DevTools right after the switch. It reads "held" only if the message box came first, the items ran newest to oldest downward, Earlier messages was below them and the scroll position was 0. If no DevTools port was listening, the line reads "not walked" and says so.
- [ ] The J5c line gives how many numbered messages were written, how many showed after loading back to the start of the record, and which, if any, were missing. It reads "held" only if none was missing, the one written between tool calls included.
- [ ] The J5d line names each rendered element and how it showed, how the HTML tag showed, and what the system did with the link click (a browser opened, or nothing opened because no browser is set). It reads "held" only if no element showed its Markdown marks, the tag showed as literal text and bunki's window stayed on the conversation.
- [ ] The J5e line covers both orders, each opened afresh (another session selected, then this one again), says where the loaded items went in each and gives the numbers either side of the seam. It reads "held" only if, in both orders, the loaded items sat at the old end (above the items oldest first, below them newest first) and the numbers ran with no gap or repeat.
- [ ] Under the Ubuntu 24.04 heading there is exactly one line for each of J5a, J5b, J5c, J5d and J5e, in the form `- <sub-clause>, Ubuntu: <held|not held|not walked>. <what was seen>`. Each not-walked line gives a reason, a sub-clause tried more than once records every try and what changed between them, and every sub-clause after a not-held one still has its own line.
- [ ] The FV15 clause 1 section quotes the clause word for word as the PRD's Problem Statement does, followed by one Ubuntu line. That line reads "held" when J5a and J5b both held, "not walked" when either was not walked and neither was not held, and "not held" otherwise, naming the sub-clause not held. Below it are three lines, one each for bunki#140, bunki#141 and bunki#142, each linking the issue and saying what v0.5.0 showed, taken from J5c, J5d and J5e.
- [ ] Every not-held line, and every not-walked line caused by a defect, links a bunki issue. Each issue filed in this walk names the sub-clause or step, what was seen, Ubuntu 24.04, v0.5.0 and steps to reproduce, and was filed only after a search of open bunki issues by the symptom's key words found no match; a matching open issue is linked instead. A defect seen at install or launch is linked from the setup. The Defects section lists every linked issue as filed in this walk or already open (with the search that found it), or says none.
- [ ] The app-walks.md diff adds a J5 section after J4 with J5a to J5e, each giving its actions and expected sights, and the way to make the long conversation and open bunki with the DevTools port. J1 to J4 are unchanged, and the diff names no bunki release number.
- [ ] `walks-v0.5.0.md` carries exactly the four headings `## Release`, `## Ubuntu 24.04`, `## FV15 clause 1` and `## Defects`, and `gh pr list` in tsukumogami/bunki shows exactly one open pull request carrying it and the app-walks.md change.
- [ ] The pull request's changed-file list contains only `.md` files under `docs/` and `desktop/test/`, and no image is added or embedded.
- [ ] Over the added lines under `desktop/test/`, the bodies of the filed issues and the pull request body, the greps for home-directory paths, UUIDs, `gh[pousr]_` token prefixes, email addresses, IP addresses and the VM's user name find nothing. Every `github.com/` link points into one of tsukumogami's public repositories, nothing names a private repository or quotes a tool-call path, and `git grep -n 'wip/'` finds no reference outside the PRD's and design's own rule text.
- [ ] The pull request is left open: nothing is merged, tagged or closed, no defect is fixed, FV15 clause 2 is not judged, and no macOS result is recorded.

**Check**: Open the pull request and read `desktop/test/walks-v0.5.0.md`. See the four headings, exactly one line for each of J5a to J5e, the FV15 clause 1 quote with its one Ubuntu line, the three fix lines and the Defects section, and every linked issue resolving to a public bunki issue. Then run these in a checkout of the pull request branch: `git diff origin/main... -- desktop/test/app-walks.md | grep -E '^\+.*v?0\.[0-9]+\.[0-9]+'` prints nothing; `git diff --name-only origin/main...` lists only `.md` files under `docs/` and `desktop/test/`; the PRD's public-record greps (`/home/`, `/Users/`, UUID, `gh[pousr]_`, email address, IP address, the VM's user name) over the added `desktop/test/` lines, the filed issue bodies and the pull request body print nothing; and `git grep -n 'wip/'` finds nothing outside the PRD's and design's own rule text.

**Dependencies**: None

**Files**: `desktop/test/walks-v0.5.0.md`, `desktop/test/app-walks.md`
