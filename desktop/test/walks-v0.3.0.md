# bunki v0.3.0: the release walks

These are the results of walking bunki v0.3.0's permission checks (P1 to
P5, 12 clauses) and window checks (W1 to W8, 19 clauses: W3 and W4 are
single clauses) on the released packages, clause by clause and platform
by platform. Ubuntu was first walked on v0.2.0, where every Ubuntu clause also held, then walked again on v0.3.0, the latest release when the walks finished, so this file names one release.

- Release: [v0.3.0](https://github.com/tsukumogami/bunki/releases/tag/v0.3.0)
- Ubuntu package: `bunki_0.3.0_amd64.deb`, sha256
  `ad99765a1a87d8fd16f0922e1f46620b76b4e448e4e7f512b5196afe8114877f`, the
  digest GitHub lists for that asset.
- macOS image: `bunki-0.3.0-macos-arm64.dmg`, sha256
  `76dbadd69dd4cd5a6552123a519076d74a467fe8ddd1c6f4005a14204422bf3b`, the
  digest GitHub lists for that asset.
- The window procedure: [window-walks.md](window-walks.md).
- The permission procedure: [permission-walks.md](permission-walks.md),
  whose C1 to C5 are P1 to P5.
- The macOS walk: [bunki#111](https://github.com/tsukumogami/bunki/issues/111).

Each result is one line:

```text
- <clause>, <platform>: <held|not held|not walked>. <what was seen>
```

A timed clause adds its measured time, a not-walked line says why, and a
not-held line links its issue.

## Ubuntu 24.04, permission requests

Setup: a second Ubuntu 24.04.5 VM, since these checks need a signed-in
Claude Code and real sessions. Its display was X11 from Xvfb with the
openbox window manager, not a GNOME session; permission requests are drawn
by the page and don't depend on the desktop. `bunki_0.3.0_amd64.deb` was
installed with apt and `dpkg-query -W bunki` reported 0.3.0. Toolkit: niwa
0.56.0, koto 0.51.0, shirabe 0.67.0 and Claude Code 2.1.348. The walk used
one throwaway workspace: the first start showed the chooser and the walk
picked it. Older test sessions were stopped first, so the band started
empty. Times came from a recorder in the page sampling it every 100 ms.

- P1a, Ubuntu: held. With another session open at Your turn and the asking session in the background, the asking row went from first reading Working to Waiting on you in 4.9, 2.0 and 2.1 s (three runs, limit 5 s), measured as the macOS walk measured it; from the hook process starting it took 3.6, 1.6 and 1.7 s. The first run came close to the limit; the slow background mark is [bunki#121](https://github.com/tsukumogami/bunki/issues/121), filed from the macOS walk.
- P1b, Ubuntu: held. Opening it showed the card "Asks to use Bash" with `touch /tmp/bunki-walk/one`, Allow once and Deny; Allow once left the line "Allowed Bash: ..." and the file existed.
- P2a, Ubuntu: held. Deny on `ls /tmp/bunki-walk` left a "Denied Bash" line, and the next card (`touch /tmp/bunki-walk/two`) came 4.4 s later in the same turn.
- P2b, Ubuntu: held. Allow once on the `touch` card created the file, and the `ls -a` card was allowed too; the closing message reported the refusal, and the lines came in order.
- P3a, Ubuntu: held. With bunki quit, the session asked for a Bash call in a terminal attached with `claude attach`; the prompt was left unanswered there, the terminal closed and bunki started. The list showed 1.0 s after launch with the session already Waiting on you, and the conversation showed the notice "bunki didn't receive this request" with `claude attach <id>` and Copy, and no card. Copy then paste gave exactly `claude attach <id>`.
- P3b, Ubuntu: held. Answered in a re-attached terminal; the notice was gone 2.4 s later (limit 10 s), the row read Your turn and the file was created.
- P3c, Ubuntu: held. A message sent from bunki's box brought the next request as a card in bunki 4.6 s later; Allow once created the file.
- P4a, Ubuntu: held. Decline and send closed the card 1.7 s after Send (limit 5 s); the box said "The permission request was declined by this message.", the line read "Bash request declined by your message: touch /tmp/bunki-walk/five", the reply was "skipped" and there was no file five. The prompt shown after the decline was niwa's retask notice rather than the text ([bunki#71](https://github.com/tsukumogami/bunki/issues/71)), which doesn't make the clause not held.
- P4b, Ubuntu: held. Send when the turn ends with the card open held the message ("Waiting to be sent when the turn ends", with Withdraw), and the card stayed answerable; the message wasn't delivered while the card was open. Allow once at 18:15:34, the turn ended at 18:15:35.7, and the held message was delivered at 18:15:42.5 with the reply "finished".
- P5a, Ubuntu: held. The row read Waiting on you 3.7 s after Start, and the conversation showed the notice "This session is waiting on a question. The page can't answer it." with `claude attach <id>`, and no card.
- P5b, Ubuntu: held. The question stood open about 112 s, with a visit to the home view, where it was listed under Waiting on you. Sampled every 100 ms, the page never showed a permission card, raw JSON, the tool's name or an "answered or ended" line.
- P5c, Ubuntu: held. Answered in the terminal; the notice was gone 1.8 s later (limit 10 s), the row read Working, then the reply came.

## Ubuntu 24.04 on Wayland

Setup: an Ubuntu 24.04.5 VM with GNOME Shell 46.0 on a 1280x800 screen,
and a stand-in niwa listing two fixture workspaces.
`bunki_0.3.0_amd64.deb` installed with `sudo apt install`;
`dpkg-query -W bunki` reported 0.3.0.
`echo $XDG_SESSION_TYPE` printed `wayland` in the running session. GNOME's
button layout as found was `':minimize,maximize,close'`, left unchanged;
the title-bar double-click setting was `'toggle-maximize'`. `windows.json`
was moved aside before each run. The app was quit with the dash's Quit,
which closes every window together ("Quit 2 Windows" with two open).
Because the stand-in niwa has no lineage, the rail said "The session tree
can't be read for this workspace."; that comes from the stand-in, not a
defect.

- W1a, Ubuntu Wayland: held. The first start showed the chooser listing both workspaces; picking one showed its session.
- W1b, Ubuntu Wayland: held. After quitting, with no bunki or bunki-core process left, it reopened on that workspace without the chooser.
- W2a, Ubuntu Wayland: held. New window opened a second window showing the chooser.
- W2b, Ubuntu Wayland: held. After picking the second workspace both windows stayed open, each listing only its own workspace's session.
- W3, Ubuntu Wayland: held. Quit 2 Windows left no bunki and no bunki-core process; the next start reopened both windows, each on its workspace.
- W4, Ubuntu Wayland: held. No system title bar; bunki's top bar is the window's top, with minimize, maximize and close at its right.
- W5a, Ubuntu Wayland: held. Dragging the top bar moved the window by +50,+100.
- W5b, Ubuntu Wayland: held. A double-click on the top bar maximized the window, and another restored it.
- W6a, Ubuntu Wayland: held. Close closed a third window, and the other two stayed.
- W6b, Ubuntu Wayland: held. Minimize hid the window, and the dock brought it back.
- W6c, Ubuntu Wayland: held. Maximize filled the screen, and the same control, now restore, brought it back.
- W7a, Ubuntu Wayland: held. Dragging the left edge changed the width from 1200 to 1100; the right edge stayed put.
- W7b, Ubuntu Wayland: held. Dragging the right edge moved it from x 1166 to x 1066, so the width went from 1100 to 1000.
- W7c, Ubuntu Wayland: held. Dragging the top edge moved it from y 95 to y 145; the bottom edge stayed at y 671.
- W7d, Ubuntu Wayland: held. Dragging the bottom edge moved it from y 671 to y 601.
- W7e, Ubuntu Wayland: held. Dragging the bottom-right corner moved it from 1066,601 to 1016,551, so both width and height shrank by 50.
- W8a, Ubuntu Wayland: held. The wordmark went home, and the window's frame didn't move.
- W8b, Ubuntu Wayland: held. New window opened a window with the chooser, and the first window didn't move.
- W8c, Ubuntu Wayland: held. This VM's niwa is a stand-in that can't dispatch, so in place of a dispatched session the walk counted the session reads Refresh made: five Refresh clicks in about 11 s gave 11 session reads, against 4 in 10 s idle, and the window didn't move.

## Ubuntu 24.04 on X11

Setup: the same VM, screen, stand-in niwa and `bunki_0.3.0_amd64.deb` as
the Wayland walk, logged in to "Ubuntu on Xorg"; `echo $XDG_SESSION_TYPE`
printed `x11`. GNOME's button layout as found was
`':minimize,maximize,close'`, left unchanged; the title-bar double-click
setting was `'toggle-maximize'`. `windows.json` was moved aside before each
run. The app was quit with the dash's Quit ("Quit 2 Windows" with two
open). Window geometry was read with `xdotool` and `xprop`. The rail's
"The session tree can't be read for this workspace." came from the
stand-in, as on Wayland.

- W1a, Ubuntu X11: held. The first start showed the chooser; the walk picked the fixture workspace.
- W1b, Ubuntu X11: held. After quitting, with no bunki or bunki-core process left, it reopened on that workspace without asking.
- W2a, Ubuntu X11: held. New window opened a window showing the chooser.
- W2b, Ubuntu X11: held. Both windows were open, each listing only its own workspace's session.
- W3, Ubuntu X11: held. Quit 2 Windows left no process; the next start reopened both windows on their workspaces.
- W4, Ubuntu X11: held. No title bar; `_MOTIF_WM_HINTS` asks for no decorations, and `_GTK_FRAME_EXTENTS` reads 16,16,10,32.
- W5a, Ubuntu X11: held. A top-bar drag moved the window from 57,85 to 102,175, its size unchanged at 1232x618.
- W5b, Ubuntu X11: held. A double-click maximized the window (`_NET_WM_STATE_MAXIMIZED_HORZ` and `_VERT`, 1214x768), and another restored it to 1232x618.
- W6a, Ubuntu X11: held. Close closed a third window, leaving two.
- W6b, Ubuntu X11: held. Minimize gave `_NET_WM_STATE_HIDDEN`, and the dock brought the window back at the same place and size, 50,144 at 1041x478.
- W6c, Ubuntu X11: held. The maximize control maximized the window (1214x768), and the restore control restored it to 1232x618.
- W7a, Ubuntu X11: held. The left edge, pressed 5 px outside the visible edge and dragged 100 px, moved x from 199 to 299 and the width from 1232 to 1132; pressing 1, 3 and 6 px outside the edge resized it each time. The gap [bunki#102](https://github.com/tsukumogami/bunki/issues/102) tracks didn't show here.
- W7b, Ubuntu X11: held. The right edge took the width from 1132 to 1032.
- W7c, Ubuntu X11: held. The top edge moved from 94 to 144, the height from 618 to 568.
- W7d, Ubuntu X11: held. The bottom edge took the height from 568 to 528.
- W7e, Ubuntu X11: held. The corner took the window from 1032x528 to 982x478.
- W8a, Ubuntu X11: held. The wordmark went home, and the window stayed at 50,144 at 1041x478. That is the window W6b minimized, at the place and size W6b recorded for it, not the one W7 resized.
- W8b, Ubuntu X11: held. New window opened a chooser window, and the first stayed at 50,144.
- W8c, Ubuntu X11: held. Counted as on Wayland, with the same stand-in niwa: five Refresh clicks in 12 s gave 9 session reads, against 4 in 10 s idle, and the window stayed put.

## macOS

Setup: macOS 27.0 (26A425), Apple Silicon. bunki-0.3.0-macos-arm64.dmg,
digest matched: yes. App version: 0.3.0. Title-bar double-click setting:
Zoom. Quit with Cmd+Q. Toolkit at the start: niwa 0.56.0 (tsuku updated it
to 0.57.0 during the walk), koto 0.51.0, Claude Code 2.1.348 and shirabe
0.67.0. The walk used two scratch workspaces, A and B, made with bunki's
"Make a workspace" form.

The lines below are recorded as posted in the Mac session's
[results comment](https://github.com/tsukumogami/bunki/issues/111#issuecomment-7780664363),
in its order. Its follow-up questions went unanswered, and the coordinator
chose to record the lines as posted
([the note on #111](https://github.com/tsukumogami/bunki/issues/111#issuecomment-7786745067)).
W2b held only weakly: neither workspace had sessions to tell the windows
apart, and the recheck with sessions couldn't finish. The notes the W2b
and P5c lines point to are under Notes from the macOS walk, below.

- W1a, macOS: held. The chooser listed A and B (and a third workspace); I picked A and its page showed "No sessions yet".
- W1b, macOS: held. A opened without asking.
- W2a, macOS: held. A second window opened asking for a workspace. It landed exactly on top of the first window, at the same position.
- W2b, macOS: held, weakly. Both windows were open at once, each showing its own workspace. Neither workspace had sessions yet, so "only A's sessions" wasn't really tested. A recheck at the end, with A holding 8 sessions, couldn't finish: both windows showed "niwa: couldn't run niwa sessions --json: niwa didn't finish within 10s" (see the notes below).
- W3, macOS: held. Both windows came back, each on its workspace, again stacked at the same default position.
- W4, macOS: held. Neither window had a system title bar; the traffic lights sit inside bunki's dark top bar.
- W5a, macOS: held. A 300 px drag on the top bar moved the window 300 px, and dragging back restored it.
- W5b, macOS: held. A double-click zoomed the window to fill the screen below the menu bar (5120x1320); a second double-click restored 1200x800 at the old position.
- W6a, macOS: held. With A and B open, closing A's window left B's open and the app running.
- W6b, macOS: held. Minimize sent the window to its own Dock tile, and clicking the tile brought it back.
- W6c, macOS: held through the button. Full screen filled the screen (5120x1440). Esc did not leave full screen. The green button, shown by moving the pointer to the top edge, brought the window back.
- W7a, macOS: held. Dragging the left edge 60 px left made the window 1260 wide.
- W7b, macOS: held. Dragging the right edge 60 px made it 1320 wide.
- W7c, macOS: held. Dragging the top edge 40 px up made it 840 tall.
- W7d, macOS: held. Dragging the bottom edge 50 px down made it 890 tall.
- W7e, macOS: held. Dragging the corner 50 px up and left made it 1270x840.
- W8a, macOS: held. With a session open, clicking the wordmark showed the home view ("0 working · 5 waiting on you" and the list). The window didn't move.
- W8b, macOS: held. New window opened a window asking for a workspace. The first window stayed put; I closed the new one.
- W8c, macOS: held, with a caveat. After Refresh the list was complete and current and the window didn't move, but nothing visibly reloaded (no flash or loading text), so I can't tell a reload from a no-op by eye.
- P1a, macOS: not held, by a small margin. p1-two showed Working at 17:43:15.9 and was marked Waiting on you, in the list and the band, at 17:43:21.25: 5.3 s. Its transcript records the Bash call at 17:43:16.1, so the mark came about 5.1 s after it asked. p1-one stayed Your turn. On a first attempt I left p1-two open instead of selecting p1-one, so I walked the step again with a second p1-two. With the session open, the mark came 0.3 s after the ask (tool call 17:41:55.2, mark 17:41:55.5), so only a session in the background seems to take about 5 s. [bunki#121](https://github.com/tsukumogami/bunki/issues/121). On Ubuntu, measured the same way from Working to Waiting on you with the session in the background, it took 4.9, 2.0 and 2.1 s.
- P1b, macOS: held. The card read "Asks to use Bash" with touch /tmp/bunki-walk/one, plus Allow once and Deny. After Allow once, one existed.
- P2a, macOS: held. Deny removed the card, the line "Denied Bash: ls /tmp/bunki-walk" appeared, and the touch card came next in the same turn.
- P2b, macOS: held. After Allow once I got "Allowed Bash: touch /tmp/bunki-walk/two" and two existed. Allowing the ls -a card gave "Allowed Bash: ls -a /tmp/bunki-walk".
- P3a, macOS: held. The terminal showed the permission prompt; I left it unanswered and closed the terminal. When bunki started, the list's first frame (17:47:27.5, under 2.3 s after it was still "Loading sessions...") already showed p3 marked Waiting on you, and the band had it by 17:47:28.96. The conversation said "This session is waiting on a permission request. bunki didn't receive this request, so the page can't answer it.", with claude attach &lt;id&gt; and Copy, and showed no card. Copy and paste gave exactly claude attach &lt;id&gt;.
- P3b, macOS: held. I allowed in the attached terminal at 17:48:51.25; by 17:48:51.94 (0.7 s) the notice was gone and the page said "The session is working". It then went to Your turn, and three existed.
- P3c, macOS: held. The request came as a card in bunki, not in the terminal. The terminal's attach client exited by itself when bunki sent the message (it printed "Resume this session with: claude --resume &lt;id&gt;"). After Allow once, four existed.
- P4a, macOS: held. The card was gone 3.2 to 4.3 s after Send. Then came "Bash request declined by your message: touch /tmp/bunki-walk/five" and the reply "skipped". The prompt shown after the decline was niwa's retask notice ([#71](https://github.com/tsukumogami/bunki/issues/71)). There was no five.
- P4b, macOS: held. After Send the card stayed and the message showed "Waiting to be sent when the turn ends". After Allow once, six was created and the turn ended. Then "Now say finished." was delivered and the reply was "finished".
- P5a, macOS: held. p5 was marked Waiting on you, and the conversation said "This session is waiting on a question. The page can't answer it.", with claude attach &lt;id&gt; and Copy.
- P5b, macOS: held. I watched for 76 s (17:54:16 to 17:55:32), going to the home view and back to p5 partway. At no point was there a permission card, raw JSON, AskUserQuestion, or an "answered or ended" line.
- P5c, macOS: held. I attached with the command from Copy and answered at 17:57:13.5. By 17:57:16.7 (3.2 s) the notice was gone and p5 was Working; it then went to Your turn ("You picked red."). No permission line was added. Terminal.app was stuck at this point (see the notes), so the attached terminal was a pty driven from a shell.

### Notes from the macOS walk

- A and B were two scratch workspaces made with bunki's "Make a workspace" form, both trusted for sessions. The form took the repository only as a full `https://` address; a bare `github.com/org/repo` address failed with "repository does not exist".
- tsuku updated niwa to 0.57.0 in the background during the walk, so by the end bunki's niwa calls ran 0.57.0.
- This build of v0.3.0 had already been granted removable-volume access on that Mac, so sessions started without a prompt. [bunki#113](https://github.com/tsukumogami/bunki/issues/113) is about having to grant that again for every release.
- After the P3 attach, macOS asked "Terminal would like to access files on a removable volume", and the prompt was left unanswered. While it stood, a freshly started bunki couldn't list sessions: its `niwa sessions --json` calls hit the 10 s limit with a thread blocked in `open()`, though the same command from a shell took 1.7 s. That stopped the W2b recheck. In that state the windows for A and B both showed a held message addressed to a session in a third workspace, under "Messages for sessions no longer listed", with "bunki couldn't tell whether niwa got this held message, so it gave it back".
- Closing messages show markdown raw: `**` shows literally, and backticks around a path come out as accent marks on the neighbouring letters.
- A new window always opens at the same default spot, on top of any window already there, and window positions aren't kept across a quit.
- Opening bunki with `open` from a shell passes that shell's environment through to bunki-core and on to the sessions it starts. That matters for anyone who launches bunki from an agent's shell.

## Defects

- [bunki#121](https://github.com/tsukumogami/bunki/issues/121): P1a on
  macOS is not held. A session in the background took 5.3 s to read
  Waiting on you, against the 5 s limit.

Still listed:

- [bunki#112](https://github.com/tsukumogami/bunki/issues/112): Start
  replaces a session the person selected while the new session is still
  being listed.

Noted from the Mac walk:

- [bunki#113](https://github.com/tsukumogami/bunki/issues/113): macOS
  permissions granted to bunki don't carry over to the next release. While
  macOS's removable-volume prompt stood unanswered, bunki couldn't list
  sessions, which stopped the W2b recheck (see the notes above).
