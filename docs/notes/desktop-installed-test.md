# The installed-app test

Read this before changing `npm run test:installed`, `npm run test:feed` ([at the end](#the-shared-worker-in-the-packaged-app)) or something they check. They follow the package commands in [CLAUDE.md](../../CLAUDE.md#build-and-test).

The installed-app test then runs `/opt/bunki/bunki` (or the app
`BUNKI_APP` names) as a launcher would, with `PATH=/usr/bin:/bin` and the
tools in `~/.tsuku/tools/current` (a stand-in koto answering the needs read
with nothing open) and the fixture's installed-plugins record
in `~/.claude`: with a fake niwa, where the window shows
the task list; with niwa missing and koto too old, where it shows the
tool-check page and no bunki-core runs; with that record removed, where the
tool-check page names the shirabe plugin and its commands and no bunki-core
runs; with niwa missing until it's put in `~/.niwa/bin`, where "Check again"
opens the session list with one bunki-core; with Claude Code signed out, where
the band shows and a start still goes through, until "Check again" on the band
clears it; in the smallest window with a conversation open, where Send stays whole under
one item, four missing tools and the four longest items, the fours put into the page's own
read of the workspaces, and the band scrolls for the longest and not for one item, nor for
four in a window with room; with a stand-in `gh` first on the launch
PATH that exits 1, where picking a kind that opens a pull request shows the
GitHub notice and Start still starts it, and then exits 0, where the next
start shows none; and through the failure cases (the
main process killed, SIGTERM while a send's niwa hangs, which must quit as a
window close does, giving niwa bunki-core's grace and ending it, a
bunki-core that ignores the stop, killed with its hanging niwa's process
group, a second launch, port 7471 taken, bunki-core exiting,
silent or killed, and an empty task list), then the window itself (the exact
link bunki-core prints, its start code and an added query included; outside links reaching a
stand-in `xdg-open`, which must see the launcher's XDG data and cache
folders, not bunki's, while refused navigations leave the window put; every
permission denied but the clipboard write; `ELECTRON_RUN_AS_NODE=1` not
running Node; a 500-item conversation, from `go run ./core/tools/fixturedir
-items 500`, scrolled item by item to its last; one of 25 turns, opened on its
last message with the box's field and Send at the same place at five scroll
positions and as items, a request, a question and a notice arrive, then scrolled
up, with the line being read measured on every frame while ten items, a request
and a question arrive, and the button that goes to the end; the Working mark, whose arc
turns and, under reduced motion, stops but stays drawn; the rail opening as a
tree, keeping Flat across a reload and reading any other stored value as Tree;
gold drawn only on the permission request's Waiting on you mark, the count, the
session's card on the Waiting screen and the edges of the permission and question cards, checked
with a session at its turn (under Replied, with no number over the list) and
again with a permission request open, on Overview, which shows no card, on the
Waiting screen, where the card shows in place, and in the conversation; rail
rows one line of 30 pixels at 1440 pixels, light and dark, a stopped
session's included, the mark first and the state's word last and whole; a
Waiting on you row at the tree's third level showing at least 12 characters
of a long name, and the whole of one before an ending of a dash and eight
characters, over made-up answers to the page's reads (`deepnames.mjs`; off
macOS in the font bunki ships, since a runner's own can be far wider); the
outer pixel on both sides of a branch's arrow folding it and bringing it back, at
rest and just after a scroll, since a scrollbar or the list's edge over the arrow
would take the press and the page's own tests lay nothing out; Overview
on opening, with the main
area's right edge 8 pixels from the window's, Tab reaching the wordmark, the rail's
controls and rows and Overview's entry with a 2 pixel outline of `--accent`,
on the rail as in the main area, the wordmark and Esc going home, a
second click on a session's row leaving it open, and the form in the main
area; the type scale's sizes and the wordmark drawn in Shippori Mincho B1 alone), then the windows (the
first start on the chooser and the next on the picked workspace, two windows
on two workspaces each listing their own sessions and both reopened after a
quit, a second window opened only for bunki-core's exact origin and with the
same locks while every other `window.open` opens nothing, a workspace niwa no
longer lists opening on the chooser with its sentence and the record kept
until a pick, and, driven through the X server, no decorations and no frame,
a top-bar control taking its click without moving the window, a drag moving
it, a double-click maximizing and restoring it, the window controls
maximizing, restoring, minimizing and closing it, with GTK's button layout
pinned to minimize, maximize and close, every edge and a corner resizing it,
and a corner dragged in stopping at the app's smallest size, under openbox, so CI can't see the GNOME on X11 left-edge gap), then a task's permission
requests, raised by running the exact command from the data folder's
`plugin/hooks/hooks.json` through `sh -c`: the task marked Waiting on you
in its row and counted over the list (the only count), its card
naming the tool and command, Allow once and Deny printing the
allow and deny lines from the hook and leaving `allowed` and `denied`
lines, Decline and send under a message held meanwhile running a `retask` without `--interrupt`, closing
the card within 5 seconds and leaving the hook exiting 0 with no output,
a hook still held when the window closes ending the same way, and a second
click where a long request's "Show all" was reaching neither button at 1280,
960, 720, 640 and 480 pixels; and a
hand-off notice for an `input needed` record, whose Copy puts exactly
`claude attach <id>` on the clipboard, read back by pasting into the
message box. Every process check leaves out `bunki-core hook` processes,
which belong to a task's session, and a case of its own checks that a
leftover `bunki-core` is still caught. The fuses turn off Node's inspector, so the test starts the
app with `--remote-debugging-port=0` and drives the window over the DevTools
protocol; it can't reach the main process. The cases that need a failing or
altered bunki-core swap a stand-in into the app's resources and put the real
one back, using `sudo -n` when the file isn't writable, as under `/opt/bunki`.
It needs a display with a window manager (`xvfb-run` with openbox in CI),
`xdotool`, `xwininfo` and `xprop`, through which some cases place, minimize,
close or drag a window as a person would and read it back, and port 7471 free.
A case that checks what the app does on a window's `close` event closes it that
way too: closing it over the DevTools protocol may skip the event. The first
key press on an X server is lost now and then, so such a case presses Alt+F4
through `desktop/test/pressclose.mjs`. A lost key reaches the page, so the
helper presses again only when the page heard F4, at most 3 times in all and
only while the window under test is the active one, and the case prints how many
presses it took. A window still open 2 seconds after a key its page never heard
fails at once, in words of its own: look at the app then, and not at the key. When a reopened window lists no
session in time, the case prints what `desktop/test/windowreport.mjs` reads from it: its address and text,
whether it asks for the printed link, its last reads of `/api/tasks` and what
that answers now. CI's logs are public, so use that only where the sessions are
the fixture's; it never prints the credential or the start code. `npm test`
checks it on stand-in pages. Without a display,
`BUNKI_APP_ARGS="--ozone-platform=headless --ozone-override-screen-size=1600,1000"`
runs every case but the ones that use `xdotool`, with the windows at their real
size.

## The shared worker in the packaged app

`npm run test:feed` (`desktop/test/feedworker.test.mjs`) runs on Linux and on macOS, with
the packaged app, its own bunki-core and the worker the page's build ships. Two windows on
two workspaces read the feed. It checks that they share one worker with one feed request,
that a window whose main thread is busy 19 of every 20 seconds, with a conversation of
about 16 MB waiting for it, holds up neither the feed nor the other window, and that both
windows say so when bunki-core dies and get lines again after a new start of the app. It
then gives each window a worker, and has the busy window read the feed itself, and its own
checks have to notice both.

Not covered:

- The page starting the live updates itself, and its store. Nothing in the page does so
  yet, so the test puts `ui/src/feed/client.ts` into each window. It fails unless every
  source file it built that from has the hash git has at the commit, and unless the
  packaged worker is what the commit's files give.
- A new bunki-core under open windows, which the app doesn't start.
- A window that's frozen for more than 30 seconds, which the worker drops.

A worker's requests are seen only over a DevTools connection of its own, which has to be
there before the first window says hello: the test starts the worker, connects to it, and
only then starts the clients. It prints how long each change took to reach the other window
and how much waited for the busy one, so read those first when it's red. The limits are
bunki-core's own, 2 seconds for a reply and 5 for a new session. It ends itself after 8
minutes. On a Mac it refuses to run outside GitHub Actions, since the app takes port 7471,
which a person's own bunki uses. There it sets `CFFIXED_USER_HOME` beside `HOME`, by which
macOS says where the app's data goes.
