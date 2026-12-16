# bunki v0.2.0: the release walks

These are the results of walking bunki v0.2.0's permission checks (P1 to
P5, 12 clauses) and window checks (W1 to W8, 19 clauses: W3 and W4 are
single clauses) on the released packages, clause by clause and platform
by platform.

- Release: [v0.2.0](https://github.com/tsukumogami/bunki/releases/tag/v0.2.0)
- Ubuntu package: `bunki_0.2.0_amd64.deb`, sha256
  `bc281d57fe3174dec3c27d295ae28b395727555717e34e4eae01dfcb9b530030`, the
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
by the page and don't depend on the desktop. `bunki_0.2.0_amd64.deb` was
installed with apt and `dpkg-query -W bunki` reported 0.2.0. Toolkit: niwa
0.56.0, koto 0.51.0, shirabe 0.67.0 and Claude Code 2.1.348. The walk used
one throwaway workspace: the first start showed the chooser and the walk
picked it. Times were measured by a recorder in the page sampling it every
100 ms, against the hook process's start time for P1a, or for some times by a
poller reading once a second.

- P1a, Ubuntu: held. With another session open at Your turn and the asking session not open, the asking row read Waiting on you 4.0, 3.3 and 2.6 s after its hook started (three runs, limit 5 s); the band read "Waiting on you 2", holding it (Waiting) and the open one (Your turn).
- P1b, Ubuntu: held. Opening it showed the card "Asks to use Bash" with `touch /tmp/bunki-walk/one`, Allow once and Deny; Allow once left the line "Allowed Bash: touch ..." and the file existed.
- P2a, Ubuntu: held. Deny on `ls /tmp/bunki-walk` closed the card with a Denied line, and the next card (`touch /tmp/bunki-walk/two`) came 2.5 s later in the same turn; the closing message reported the refusal.
- P2b, Ubuntu: held. Allow once on that next card created the file; a later `ls -a` card was allowed too.
- P3a, Ubuntu: held. Quit while the session was at Your turn, then asked it for a Bash call from a terminal attached with `claude attach`, where the prompt stood. On restart the list showed 0.8 s after launch, on the workspace with no chooser, and the row read Waiting on you at its first drawing, well under the 5 s limit. The conversation showed the notice "This session is waiting on a permission request. bunki didn't receive this request, so the page can't answer it. Answer it in a terminal attached to the session: claude attach <id>" with Copy and no card; Copy said "Copied." and pasting gave exactly `claude attach <id>`.
- P3b, Ubuntu: held. Answered Yes in the attached terminal; the notice was gone about 3.4 s later (limit 10 s), the row read Your turn and the file was created.
- P3c, Ubuntu: held. A message sent from bunki's box to that session asked for another Bash call, which came as a card in bunki 4.4 s later; Allow once created the file.
- P4a, Ubuntu: held. Decline and send with "Don't run that. Instead reply with the word skipped." closed the card about 1.5 s after Send (limit 5 s); the line read "Bash request declined by your message: touch /tmp/bunki-walk/five", the box said "The permission request was declined by this message.", the reply was "skipped" and the file wasn't created. The prompt shown after the decline was niwa's retask notice rather than the text ([bunki#71](https://github.com/tsukumogami/bunki/issues/71)), which doesn't make the clause not held.
- P4b, Ubuntu: held. Send when the turn ends with the card open left the card standing and said "bunki sends this message when the session's turn ends."; after Allow once the file was created, the turn closed and the held message was delivered about 2.4 s later, with the reply "finished".
- P5a, Ubuntu: held. A session asked a multiple-choice question with the question tool; its row read Waiting on you 6.6 s after Start, and the conversation showed "This session is waiting on a question. The page can't answer it. Answer it in a terminal attached to the session: claude attach <id>" with Copy and no card.
- P5b, Ubuntu: held. The recorder sampled the page every 100 ms for the whole 2 minutes the question stood open, the home view included: no permission card, no raw JSON, no "AskUserQuestion" and no "answered or ended" line showed in any sample.
- P5c, Ubuntu: held. Answered in the attached terminal; the notice was gone 1.1 s later (limit 10 s), the row read Working then Your turn, and no permission line was added.

## Ubuntu 24.04 on Wayland

Setup: an Ubuntu 24.04.5 VM with GNOME Shell 46.0 on a 1280x800 screen,
and a stand-in niwa listing two fixture workspaces.
`bunki_0.2.0_amd64.deb` installed with `sudo apt install`, its sha256sum
matching the listed digest; `dpkg-query -W bunki` reported 0.2.0.
`echo $XDG_SESSION_TYPE` printed `wayland` in the running session, and
`loginctl` reported the session's type as wayland. GNOME's button layout
as found was `':minimize,maximize,close'`, left unchanged; the title-bar
double-click setting was `'toggle-maximize'`. `windows.json` was moved
aside before each run. The app was quit with the dash's Quit, which closes
every window together ("Quit 2 Windows" with two open). Because the
stand-in niwa has no lineage, the rail said "The session tree can't be
read for this workspace."; that comes from the stand-in, not a defect.

- W1a, Ubuntu Wayland: held. The first start showed the chooser asking which workspace to open, listing the walk's workspaces; picking one showed that workspace's sessions.
- W1b, Ubuntu Wayland: held. After quitting with no bunki process left and starting again, the same workspace opened without the chooser.
- W2a, Ubuntu Wayland: held. New window opened a second window showing the chooser.
- W2b, Ubuntu Wayland: held. After picking the second workspace both windows stayed open, each listing only its own workspace's sessions.
- W3, Ubuntu Wayland: held. With both open, Quit 2 Windows, then start: both reopened, each on its workspace.
- W4, Ubuntu Wayland: held. No system title bar; bunki's top bar is the window's top, with minimize, maximize and close drawn at its right.
- W5a, Ubuntu Wayland: held. Dragging empty top bar moved the window (by -100, +120).
- W5b, Ubuntu Wayland: held. Double-clicking empty top bar maximized the window; doing it again restored it.
- W6a, Ubuntu Wayland: held. Close closed that window and the other stayed.
- W6b, Ubuntu Wayland: held. Minimize hid the window and the dock brought it back.
- W6c, Ubuntu Wayland: held. Maximize filled the screen, and the same control, now restore, brought it back.
- W7a, Ubuntu Wayland: held. Dragging the left edge changed the width (x from 216 to 316).
- W7b, Ubuntu Wayland: held. Dragging the right edge resized the window (1166 to 966).
- W7c, Ubuntu Wayland: held. Dragging the top edge resized the window (155 to 205).
- W7d, Ubuntu Wayland: held. Dragging the bottom edge resized the window (790 to 690).
- W7e, Ubuntu Wayland: held. Dragging the bottom-right corner resized the window both ways.
- W8a, Ubuntu Wayland: held. With a session open, the wordmark went home; the window's frame didn't move.
- W8b, Ubuntu Wayland: held. New window opened a window with the chooser; the first window didn't move.
- W8c, Ubuntu Wayland: held. Refresh reloaded: the stand-in logged 11 session reads in about 9 s with five clicks, against 4 in 10 s idle; the window didn't move.

## Ubuntu 24.04 on X11

Setup: the same VM, screen, stand-in niwa and `bunki_0.2.0_amd64.deb` as
the Wayland walk, logged in to "Ubuntu on Xorg"; `echo $XDG_SESSION_TYPE`
printed `x11`. GNOME's button layout as found was
`':minimize,maximize,close'`, left unchanged; the title-bar double-click
setting was `'toggle-maximize'`. `windows.json` was moved aside before each
run. The app was quit with the dash's Quit ("Quit 2 Windows" with two
open). Window geometry was read with `xdotool`, `xwininfo` and `xprop`.
The rail's "The session tree can't be read for this workspace." came from
the stand-in, as on Wayland.

- W1a, Ubuntu X11: held. The first start showed the chooser; the walk picked the fixture workspace.
- W1b, Ubuntu X11: held. After quitting, it reopened on that workspace without asking.
- W2a, Ubuntu X11: held. New window opened a window showing the chooser.
- W2b, Ubuntu X11: held. With both windows open, each listed only its own workspace's sessions.
- W3, Ubuntu X11: held. Quit 2 Windows, then start: both reopened on their workspaces.
- W4, Ubuntu X11: held. No title bar; `_MOTIF_WM_HINTS` asks for no decorations and `_GTK_FRAME_EXTENTS` reads 16,16,10,32.
- W5a, Ubuntu X11: held. Dragging the top bar moved the window from 57,85 to 99,119.
- W5b, Ubuntu X11: held. Double-click maximized the window (`_NET_WM_STATE_MAXIMIZED`, 1214x768), and again restored it to 1232x618.
- W6a, Ubuntu X11: held. Close closed one window and left the two others.
- W6b, Ubuntu X11: held. Minimize gave `_NET_WM_STATE_HIDDEN`.
- W6c, Ubuntu X11: held. The maximize control maximized the window and the restore control restored it.
- W7a, Ubuntu X11: held. The left edge resized the window (x 288 to 228, width 932 to 992) when pressed 1 to 9 px outside the visible edge, so the gap [bunki#102](https://github.com/tsukumogami/bunki/issues/102) tracks didn't show here; the measurement is commented on that issue.
- W7b, Ubuntu X11: held. The right edge resized the window (width 1232 to 1032).
- W7c, Ubuntu X11: held. The top edge resized the window (height 518 to 468).
- W7d, Ubuntu X11: held. The bottom edge resized the window (height 468 to 428).
- W7e, Ubuntu X11: held. The bottom-right corner resized the window (892x428 to 842x388).
- W8a, Ubuntu X11: held. The wordmark went home and the window stayed at 208,195.
- W8b, Ubuntu X11: held. New window opened a window showing the chooser.
- W8c, Ubuntu X11: held. Refresh: five clicks gave 8 session reads, against 2 idle in 10 s, and the window stayed at 208,195.

## macOS

Setup: the macOS results come from
[bunki#111](https://github.com/tsukumogami/bunki/issues/111) once the owner
confirms the Mac session's comment there; its setup facts and lines are
copied here unchanged, with links to that comment and the confirmation.

## Defects

No clause was found not held on Ubuntu.

Filed during the walk:

- [bunki#112](https://github.com/tsukumogami/bunki/issues/112): Start
  replaces a session the person selected while the new session is still
  being listed.
