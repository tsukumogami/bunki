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

**Goal**: A walker with only the written procedures can walk W1 and record it, and a Mac session can walk from an issue alone. The walk itself already ran: the session that owns this plan walked W1 in the Ubuntu 24.04 VM under GNOME on Wayland on the v0.2.0 deb, and filed the macOS issue as #111. This step writes the procedures and the results file those walks follow and feed, and records the two W1 Wayland lines from the facts below. It makes no walk of its own.

**Facts from the Wayland walk** (record these; don't re-walk them):

- Release v0.2.0, package `bunki_0.2.0_amd64.deb`, sha256 `bc281d57fe3174dec3c27d295ae28b395727555717e34e4eae01dfcb9b530030`, which matched the digest GitHub lists for the asset. `dpkg-query -W bunki` reported 0.2.0.
- Session type confirmed in the running session: `echo $XDG_SESSION_TYPE` printed `wayland` (and `loginctl` reported Type=wayland). GNOME button layout as found: `:minimize,maximize,close`, unchanged. Title-bar double-click setting: `toggle-maximize`. `windows.json` was moved aside before the first start.
- The app was quit with the dash's right-click Quit, which closes every window together ("Quit 2 Windows" with two open).
- W1a held: the first start showed the chooser asking which workspace to open, listing the fixture workspaces; picking one showed that workspace's sessions.
- W1b held: after quitting (no bunki process left) and starting again, the same workspace opened without the chooser.

**Acceptance Criteria**:

- [ ] The window procedure, `desktop/test/window-walks.md`, starts from the v0.2.0 deb and has the walker check its sha256sum against the digest `gh release view v0.2.0 --repo tsukumogami/bunki --json assets` lists for that asset; a mismatch is stated to stop the walk.
- [ ] Its setup has the walker confirm the session type with `echo $XDG_SESSION_TYPE` (`wayland` or `x11`), record the GNOME button layout (and change it, saying so, if it shows only close), record the title-bar double-click setting, and move `windows.json` aside so the app starts with no remembered windows. It says how to quit so every open window counts (the dash's Quit on Ubuntu, Cmd+Q on macOS), never one window at a time.
- [ ] For each clause W1a to W8c it names the setup, the actions and exactly what should be seen, as the PRD's window checks state them. W7a notes the GNOME on X11 left-edge gap tracked in #102.
- [ ] The Wayland section of the results file holds the W1a and W1b lines from the facts above, each reading `- <clause>, <platform>: <held|not held|not walked>. <what was seen>`.
- [ ] Reading the permission procedure's opening, a reader no longer finds an instruction to delete the file; it says the file is the permission procedure later release walks reuse, that C1 to C5 are P1 to P5, and that its Results section records the earlier pull-request walk.
- [ ] Opening the v0.2.0 results file, `desktop/test/walks-v0.2.0.md`, a reader sees v0.2.0, the deb file name and its digest, working links to the window procedure, the permission procedure and the macOS issue (https://github.com/tsukumogami/bunki/issues/111), then a section each for Ubuntu on Wayland, Ubuntu on X11 and macOS, each opening with its setup facts (the macOS one saying its results come from #111 once the owner confirms them).
- [ ] The results file names no session id, no home-directory path and no repository other than the public tsukumogami ones.

**Check**: Read `desktop/test/window-walks.md` from top to bottom as a walker with nothing else: the deb check, the session-type check, the button layout, the move of `windows.json`, the quit method and a step with an expected sight for every clause W1a to W8c are all there. Read the permission procedure's opening and find no delete instruction. Open `desktop/test/walks-v0.2.0.md` and see v0.2.0, the deb name and digest, the three links (each resolving to an existing file or to issue #111), the three sections with setup facts, and the W1a and W1b lines in the Wayland section in the shared format. `git grep -n '/home/' desktop/test/walks-v0.2.0.md` finds nothing.

**Dependencies**: None

**Files**: `desktop/test/window-walks.md`, `desktop/test/permission-walks.md`, `desktop/test/walks-v0.2.0.md`

### Step 2: The Ubuntu results are complete

**Goal**: The Ubuntu sections of `desktop/test/walks-v0.2.0.md` hold one line per clause, with setup facts, timings and links, so a reviewer can read what held on Ubuntu 24.04 without having been at the desktop. The walks already ran: the session that owns this plan walked the permission checks (P1 to P5) and the window checks (W1 to W8) under GNOME on Wayland and GNOME on X11, on the v0.2.0 deb, and its facts are below. This step records them; it makes no walk of its own.

W3 and W4 are single clauses, so W1 to W8 hold 19 window clauses (W1a, W1b, W2a, W2b, W3, W4, W5a, W5b, W6a to W6c, W7a to W7e, W8a to W8c), not the 21 the PRD's count says; the file says 19 where it gives a count.

The permission checks ran in a second Ubuntu 24.04 VM, under X11 from Xvfb with openbox rather than a GNOME session, because they need a signed-in Claude Code. They go in their own section, "Ubuntu 24.04, permission requests", placed before the two window sections, with that setup stated plainly, not in the Wayland section.

**Facts from the Ubuntu walks** (all on v0.2.0, `bunki_0.2.0_amd64.deb` installed with apt, `dpkg-query -W bunki` 0.2.0; record these, don't re-walk them):

Permission walk setup: a second Ubuntu 24.04.5 VM, because the checks need a signed-in Claude Code and real sessions. Its display was X11 from Xvfb with the openbox window manager, not a GNOME session (permission requests are drawn by the page and don't depend on the desktop). Toolkit: niwa 0.56.0, koto 0.51.0, shirabe 0.67.0, Claude Code 2.1.348. One throwaway workspace; first start showed the chooser and the walk picked it. Times were measured by an in-page recorder sampling every 100 ms against the hook process's start time (P1a), or a 1 s poller where noted.

- P1a held: with another session open (at Your turn) and the asking session not open, the asking row read Waiting on you 4.0, 3.3 and 2.6 s after its hook started (three runs, limit 5 s); the band read "Waiting on you 2", holding it (Waiting) and the open one (Your turn).
- P1b held: opening it showed the card "Asks to use Bash" with `touch /tmp/bunki-walk/one`, Allow once and Deny; Allow once gave the line "Allowed Bash: touch ..." and the file existed.
- P2a held: Deny on `ls /tmp/bunki-walk` closed the card with a Denied line and the next card (`touch .../two`) came 2.5 s later in the same turn; the closing message reported the refusal.
- P2b held: Allow once on the next card created the file; a later `ls -a` card was allowed too.
- P3a held: quit while the session was at Your turn; asked for a Bash call from a terminal attached with `claude attach`, the prompt stood in that terminal; on restart the list showed 0.8 s after launch, reopened on the workspace with no chooser, and the row read Waiting on you at its first drawing (well under 5 s). The conversation showed the notice "This session is waiting on a permission request. bunki didn't receive this request, so the page can't answer it. Answer it in a terminal attached to the session: claude attach <id>" with Copy and no card; Copy said "Copied." and pasting gave exactly `claude attach <id>`.
- P3b held: answered Yes in the attached terminal; the notice was gone about 3.4 s later (limit 10 s), the row Your turn, the file created.
- P3c held: a message sent from bunki's box to that session asked for another Bash call, which came as a card in bunki 4.4 s later; Allow once created the file.
- P4a held: Decline and send with "Don't run that. Instead reply with the word skipped." closed the card about 1.5 s after Send (limit 5 s); the line read "Bash request declined by your message: touch /tmp/bunki-walk/five", the box said "The permission request was declined by this message.", the reply was "skipped" and the file wasn't created. The prompt shown after the decline was niwa's retask notice rather than the text (#71).
- P4b held: Send when the turn ends with the card open left the card standing and said "bunki sends this message when the session's turn ends."; after Allow once the file was created, the turn closed, and the held message was delivered about 2.4 s later, reply "finished".
- P5a held: a session asked a multiple-choice question with the question tool; its row read Waiting on you 6.6 s after Start and the conversation showed "This session is waiting on a question. The page can't answer it. Answer it in a terminal attached to the session: claude attach <id>" with Copy, and no card.
- P5b held: an in-page recorder sampled the page every 100 ms for the whole 2 minutes the question stood open, the home view included: no permission card, no raw JSON, no "AskUserQuestion" and no "answered or ended" line in any sample.
- P5c held: answered in the attached terminal; the notice was gone 1.1 s later (limit 10 s), the row Working then Your turn, and no permission line was added.

Window walks setup (both GNOME sessions): Ubuntu 24.04.5 VM, GNOME Shell 46.0, 1280x800 screen, stand-in niwa listing two fixture workspaces. Button layout as found `:minimize,maximize,close`, unchanged; title-bar double-click `toggle-maximize`. `windows.json` moved aside before each run. Quit with the dash's right-click Quit ("Quit 2 Windows" with two open). Stand-in artefact, not a defect: the rail said "The session tree can't be read for this workspace." since the stand-in has no lineage.

GNOME on Wayland (`echo $XDG_SESSION_TYPE` printed `wayland`):
- W1a held (see step 1). W1b held (see step 1).
- W2a held: New window opened a second window showing the chooser.
- W2b held: picking the second workspace, both windows stayed open, each listing only its own workspace's sessions.
- W3 held: with both open, Quit 2 Windows, then start: both reopened, each on its workspace.
- W4 held: no system title bar; bunki's top bar is the window's top, with minimize, maximize and close drawn at its right.
- W5a held: dragging empty top bar moved the window (by -100, +120).
- W5b held: double-clicking empty top bar maximized it; again restored it.
- W6a held: close closed that window, the other stayed. W6b held: minimize hid it, the dock brought it back. W6c held: maximize filled the screen, the same control (now restore) brought it back.
- W7a held: left edge dragged, width changed (x 216 to 316). W7b held: right edge (1166 to 966). W7c held: top edge (155 to 205). W7d held: bottom edge (790 to 690). W7e held: bottom-right corner resized both ways.
- W8a held: with a session open, the wordmark went home; the window's frame didn't move. W8b held: New window opened a window with the chooser; the first didn't move. W8c held: Refresh reloaded (the stand-in logged 11 session reads in about 9 s with five clicks against 4 in 10 s idle); the window didn't move.

GNOME on X11 (logged in to "Ubuntu on Xorg"; `echo $XDG_SESSION_TYPE` printed `x11`; geometry read with xdotool/xwininfo/xprop):
- W1a held: first start showed the chooser; picked the fixture workspace. W1b held: after quit, it reopened without asking.
- W2a held: New window opened a chooser window. W2b held: both windows open, each with its own sessions.
- W3 held: Quit 2 Windows, start: both reopened on their workspaces.
- W4 held: no title bar; `_MOTIF_WM_HINTS` asks for no decorations, `_GTK_FRAME_EXTENTS` 16,16,10,32.
- W5a held: drag moved the window from 57,85 to 99,119. W5b held: double-click maximized it (_NET_WM_STATE_MAXIMIZED, 1214x768) and again restored 1232x618.
- W6a held: close closed one window, two others left. W6b held: minimize gave _NET_WM_STATE_HIDDEN. W6c held: maximize control maximized, restore control restored.
- W7a held: the left edge resized (x 288 to 228, width 932 to 992) when pressed 1 to 9 px outside the visible edge; #102's gap didn't show here (measurement commented on #102). W7b held: right edge (width 1232 to 1032). W7c held: top edge (height 518 to 468). W7d held: bottom edge (468 to 428). W7e held: bottom-right corner (892x428 to 842x388).
- W8a held: wordmark went home, window stayed at 208,195. W8b held: New window opened a chooser window. W8c held: Refresh, five clicks gave 8 session reads against 2 idle in 10 s, window stayed at 208,195.

Defects found: none that make a clause not held. Filed while walking: #112 (Start replaces a session selected while the new one is being listed).

**Acceptance Criteria**:

- [ ] A new section "Ubuntu 24.04, permission requests" opens with its setup facts (the second VM, X11 from Xvfb with openbox and not a GNOME session, the toolkit versions, the package and version 0.2.0, how times were measured) and reads one line per clause for P1a to P5c, 12 lines, in the shared line format, from the facts above.
- [ ] P1a, P3a, P3b and P4a (limit 5 s) and P5c (limit 10 s) each give their measured time in seconds. P4a links #71 for the retask notice, which doesn't make it not held. P5b says no permission card, no raw JSON and no "answered or ended" line showed while the question was open.
- [ ] The Wayland section keeps its setup and its W1a and W1b lines and adds W2a to W8c, 19 window lines in all, from the facts above.
- [ ] The X11 section's placeholder setup is replaced by the X11 setup facts (confirmed `x11`, button layout unchanged, double-click setting, quit method), followed by 19 window lines from the facts above; W7a says the left edge resized and links #102, where the measurement was commented.
- [ ] The Defects part says no clause was found not held, and lists #112 as filed during the walk, with one sentence on what it is.
- [ ] No line or setup note holds a session id, a home-directory path, a session or workspace name beyond neutral throwaway ones, or a repository other than the public tsukumogami ones; `<id>` stands in for the attach command's id.

**Check**: Count the list items: 12 P lines in the permission section and 19 W lines in each of the Wayland and X11 sections, each reading held with what was seen. Read P1a, P3a, P3b, P4a and P5c and find a time in seconds under its limit. Find #71 on P4a, #102 on W7a X11 and #112 in Defects, each a working link. `git grep -nE '/home/|/Users/' desktop/test/walks-v0.2.0.md` finds nothing.

**Dependencies**: Step 1

**Files**: `desktop/test/walks-v0.2.0.md`

### Step 3: The macOS results are recorded from the confirmed comment

The owner-confirmed macOS lines land unchanged in the macOS section, with links to the Mac session's comment and the confirmation, and its defects filed and linked.

## Implementation Sequence

Step 1 first. Steps 2 and 3 each depend only on step 1 and can run side by side: the Ubuntu walks in the VM and the macOS walk through the issue.
