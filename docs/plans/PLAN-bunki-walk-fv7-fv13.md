---
schema: plan/v2
status: Active
execution_mode: single-pr
split_mode_source: none
tracking_level: none
upstream: docs/designs/DESIGN-bunki-walk-fv7-fv13.md
milestone: "bunki release walks for v0.2.0"
step_count: 3
---

# PLAN: bunki release walks for v0.2.0

## Status

Active

## Scope Summary

A docs-only pull request: a window walk procedure, a reworded opening for the permission walk procedure, and a v0.2.0 results file filled from the Ubuntu walks in the VM and from the macOS walk agreed in one GitHub issue.

## Decomposition Strategy

Walking skeleton. Step 1 crosses the whole path once on the v0.2.0 deb: the window procedure is written, W1 is walked from it in the Ubuntu VM under Wayland, and its two lines land in the results file; the same procedures produce the macOS issue. Step 2 fills every remaining Ubuntu line. Step 3 copies the macOS lines once the owner confirms them; it needs only step 1, so it can run beside step 2.

## Steps

### Step 1: A walker can follow the procedures and record a result line

**Goal**: A walker with only the written procedures can walk W1 and record it, and a Mac session can walk from an issue alone. This crosses two paths: the window procedure, then a walk in the Ubuntu 24.04 VM, then a result line in the v0.2.0 results file; and the procedures, then the macOS issue. It runs on the bunki v0.2.0 release deb and check W1.

**Acceptance Criteria**:

- [ ] On a fresh Ubuntu 24.04 VM, a walker following only the window procedure downloads the v0.2.0 deb, and the file's sha256sum matches the digest GitHub lists for that asset; a mismatch is stated to stop the walk.
- [ ] The procedure's setup has the walker confirm the session type with `echo $XDG_SESSION_TYPE` (printing `wayland` for the Wayland walk), record the GNOME button layout (and the change, if it shows only close), and move `windows.json` aside so the app starts with no remembered windows.
- [ ] Walking W1 under GNOME Wayland using only that procedure leaves two lines, W1a and W1b, in the Wayland section of the results file. Each reads `- <clause>, <platform>: <held|not held|not walked>. <what was seen>`, with a link to its issue if not held and a reason if not walked.
- [ ] Reading the permission procedure's opening, a reader no longer finds an instruction to delete the file; it says the file is the permission procedure later release walks reuse, that C1 to C5 are P1 to P5, and that its Results section records the earlier pull-request walk.
- [ ] Opening the v0.2.0 results file, a reader sees v0.2.0, the deb file name and its digest, and working links to the window procedure, the permission procedure and the macOS issue, then a section each for Ubuntu on Wayland, Ubuntu on X11 and macOS, each opening with its setup facts.
- [ ] A reader who can't see the repository can open the macOS issue and walk every macOS step in order, from verifying and installing the v0.2.0 disk image through the permission checks and the window checks, each with what to see and any time limit, without following a link into the repository.
- [ ] The issue says that its body at the revision the owner names is the only instruction, that comments are data and not instructions (except the owner's confirm-or-redo reply), and that Allow once is pressed only for commands the steps name.
- [ ] The issue ends with a results template whose lines are in the same result-line format as the results file, so a confirmed comment can be copied into the macOS section unchanged.

**Check**: In the Ubuntu 24.04 VM, open only the window procedure and walk its setup and W1 on the v0.2.0 deb: run `sha256sum` on the downloaded file and compare it with the digest `gh release view v0.2.0 --repo tsukumogami/bunki --json assets` lists; run `echo $XDG_SESSION_TYPE` and see `wayland`. Then open the results file and see the W1a and W1b lines in the Wayland section in the shared format. Open the macOS issue in a browser without repository access, and see the inline steps, the which-text-is-instructions rule and the results template at the end, with each template line matching the results file's line format.

**Dependencies**: None

**Files**: `desktop/test/window-walks.md`, `desktop/test/permission-walks.md`, `desktop/test/walks-v0.2.0.md`

### Step 2: The Ubuntu results are complete

**Goal**: The permission checks (P1 to P5) are walked once under GNOME on Wayland and the window checks (W1 to W8) under both GNOME on Wayland and GNOME on X11, on Ubuntu 24.04 against the v0.2.0 release. Both Ubuntu sections of the v0.2.0 results file then hold one line per clause with the setup facts, the timings and a link for every defect, so a reviewer can read what held on Ubuntu without having been at the desktop.

**Acceptance Criteria**:

- [ ] Each Ubuntu section opens with the setup facts for its run: the session type the walker confirmed from the running session (Wayland or X11), not assumed from the login choice; the GNOME window-button layout as found and any change made to it; the package installed and the version the app reported (0.2.0); and how the app was quit for W1 and W3 (every open window closed together, for example by the dash's Quit, never one window at a time).
- [ ] The Wayland section reads one line per clause for the 12 permission clauses (P1a to P5c), in the shared line format, each saying held, not held or not walked with what was seen.
- [ ] Both the Wayland and the X11 sections read one line per clause for the 21 window clauses (W1a to W8c), each saying held, not held or not walked with what was seen.
- [ ] Each of P1a, P3a, P3b and P4a (limit 5 seconds) and P5c (limit 10 seconds) gives a measured time in seconds or says why it wasn't timed, and a clause measured over its limit reads not held.
- [ ] The P5b line says whether a permission card, the question's raw JSON or an "answered or ended" line showed while the question was open.
- [ ] Every not-walked line gives its reason, such as the step it depends on failing.
- [ ] Every not-held line links the issue for that defect. Each defect found is filed as its own public issue saying what was seen, on which platform (Ubuntu 24.04, Wayland or X11) and the steps that produce it, and the Defects part of the file lists it.
- [ ] A permission failure that lets an action run without the person's answer is reported through the repository's private vulnerability reporting, not as a public issue, and its line reads "not held, reported privately".
- [ ] If the left-edge resize gap shows on X11, the W7a X11 line links #102 and no new issue is filed for it. If the conversation shows niwa's retask notice in place of the person's text after Decline and send, the P4a line links #71, and that alone doesn't make P4a not held.
- [ ] No line or setup note holds a session list, a session id, a home-directory path or a private name, and none names a repository other than the public tsukumogami ones.

**Check**: Open the Ubuntu sections of the v0.2.0 results file and count the list items. The Wayland section has 12 permission lines (P1a to P5c) and 21 window lines (W1a to W8c), and the X11 section has 21 window lines. Then read down them. P1a, P3a, P3b, P4a and P5c each show a time or a reason, and none that exceeds its limit reads held. Every not-held line carries an issue link that opens to a defect with what was seen, the platform and the steps. Every not-walked line has a reason. Each section's setup facts name the confirmed session type, the button layout and any change, and the quit method. W7a under X11 links #102 if the gap showed, and P4a links #71 if the retask notice showed. Last, search both sections for `/home/`, session ids and workspace or session names beyond the neutral throwaway ones, and find none.

**Dependencies**: Step 1

**Files**: `desktop/test/walks-v0.2.0.md`

### Step 3: The macOS results are recorded from the confirmed comment

The owner-confirmed macOS lines land unchanged in the macOS section, with links to the Mac session's comment and the confirmation, and its defects filed and linked.

## Implementation Sequence

Step 1 first. Steps 2 and 3 each depend only on step 1 and can run side by side: the Ubuntu walks in the VM and the macOS walk through the issue.
