# The desktop app's windows

Read this before changing the app's windows, navigation, preload bridge, notifications, quitting or fuses, or how bunki-core itself shuts down.

## Workspaces and windows

A window with no workspace, or one niwa's ready or empty answer no longer
lists, shows the chooser (`ui/src/Chooser.tsx`), saying so in the second case;
a failed read leaves the window on its workspace, and so does a workspace niwa
only can't read right now ([ui-views.md](ui-views.md#a-workspace-niwa-cant-read)). A window lists only its
workspace's sessions, names it in the top bar, and presets the new-session
form to it; a session started in another workspace opens or brings forward
that workspace's window, and the start goes with it: the starting window goes
home, unless the person has left the form meanwhile, and leaves the start
under `bunki.started` in `localStorage` (the
workspace's root, the session and the time), and the window on that workspace
takes it when its page loads or on the storage event, removes it, and opens
the session with the Started notice, as a start from its own form does. A
stored start older than a minute (`STARTED_FOR_MS`), for another workspace or
malformed opens nothing. A window opened without the start code waits for
another window's credential in `localStorage`, which the windows share, checking every
500 milliseconds (`CREDENTIAL_WAIT_MS` in `ui/src/Start.tsx`), and skips
every one it was refused with. A refused credential stays in the storage: taking
it out needs a look and a removal, and another window's new one can land between
the two and go with it (bunki#404). It opens nothing, since bunki-core makes a
new one at each start and keeps it in memory only. A refusal of it that arrives
once the page holds a newer one changes nothing: `refused` in
`ui/src/Start.tsx` counts only for the credential it was made for. Main keeps
`windows.json` in the app's own folder, owner-only and written through a
temporary file: `{version: 1, default, open, places}`, the workspace the person
last picked, the windows open (at most 20) and where they were. Only a pick in
a chooser sets `default`; a window counts as open for 1.5 seconds after it
closes (`CLOSE_GRACE_MS`), so closing the last window and quitting keeps it,
and a quit keeps every window. The next start reopens each open window, or one
on `default`, or one chooser.

`places` holds `{root, x, y, width, height, maximized}` for the 20 workspaces
used last (`MAX_PLACES`), open or not, the last used at the end. `open` holds
the first 20, so with more windows than that some reopen without a place. The
box is the unmaximized one, in whole numbers. `parseRecord` drops a place that doesn't
read, takes the last of two with one root, and reads a `places` that isn't a
list as empty; none of these costs the open windows. The record stays at
version 1, so an earlier bunki still opens the same windows, though it writes
the file without the places.

`watchPlace` takes a window's place half a second after its last move or resize
(`PLACE_SETTLE_MS`) and on its `close` event, since a closed window's bounds
can't be read. A quit closes every window before `will-quit`, so the places are
on disk before the wait for niwa starts. When a window showing a workspace
loads another it stays where it is, and that place is kept for both. So a
window saved under a symbolic link to its workspace, which bunki-core sends on
to the folder's address, opens at the link's place and has it kept for the
folder. With no window open under the link, its place isn't found when the
workspace is picked in a chooser. `default` stays the link until the next pick,
since a load isn't one, so a start with no window to bring back opens on the
link, at the link's older place, and that becomes the folder's. A
minimized or full-screen window doesn't say whether it's maximized underneath,
so the kept value stands. On macOS `getNormalBounds` gives the box a window
opened with once the person has zoomed it or made it full screen, so `NormalBox`
remembers the box from while the window is neither. macOS animates both changes,
and the window says it's normal meanwhile, so a box read in the 1.5 seconds
before a window turns out changed (`ZOOM_CHANGE_MS`) is dropped for the one
before it. So a resize followed by a zoom within about two seconds is lost, and
the size before it kept. A quit during the change itself, or a turn to another
workspace then, keeps the box the window was at. On the way back nothing is
read until the window is still and, from full screen, `leave-full-screen` has
come. Only a window whose address names a workspace is remembered, which
includes one showing the chooser because niwa no longer lists that workspace. A
plain chooser, the tool-check page and the stopped-core page aren't: when
bunki-core stops, the places are taken once more before that page loads, and
none after.

A chooser whose picked workspace has a kept place goes there, also when the
window's address still names a workspace niwa no longer lists, fitted as at a
start (`shows` says so, `moveTo` does it), so New window brings a closed window
back; with none kept, the chooser's place becomes the workspace's. It goes 700
milliseconds after the pick (`PICK_SETTLE_MS`, the figure the permission card
uses), and until then main keeps mouse presses from the page (`afterPick`,
through `before-mouse-event`). Moved at once, a double click's second click
would land on whatever came under the pointer: a row, the title bar, which the
page can't guard, or another window. A full-screen chooser goes once it leaves
full screen. Its own place isn't kept while it waits. Keys aren't kept from the
page: they go to what has the focus, wherever the window is.

One workspace can show in two windows, since a pick in a chooser doesn't look
for another window, unlike `window.open` on a workspace. The chooser then stays
where it is, and only the window that came to the workspace first has its place
kept, until it has been closed for `CLOSE_GRACE_MS`. A quit, which closes both,
therefore keeps the first one's.

`fitPlace` cuts a place to the free area of the display that holds most of it
and moves it wholly onto that display, or centres it on the main display when
none holds any of it. The place it's left at then replaces the one it had, so
plugging a display back in doesn't bring a window back to it. No window is
under 480 by 320. Wayland neither tells an app where its window is nor lets it
choose (`systemGivesPlaces`), so there only the size comes back, cut to the
largest display, and the position kept in an X11 session stays as it was. All of
this is in `desktop/src/shared/windows.ts` and tested without Electron;
`desktop/test/installed.test.mjs` checks the real windows under X.

The windows have no system title bar
(`titleBarStyle: 'hidden'` with the window controls overlay, 44 pixels in the
top bar's colours, `desktop/src/shared/titlebar.ts`; macOS keeps its traffic
lights, inset): the top bar is `-webkit-app-region: drag`, its buttons
`no-drag`, and its padding keeps clear of the controls through the
`titlebar-area-*` environment values. The controls follow the desktop's
button layout. One known gap: on GNOME on X11 a drag on the window's left
edge doesn't resize it, wherever the window sits, while the other edges and
the bottom-right corner do. Electron 45 does this with the window controls overlay: the
same window made with `frame: false` and no overlay resizes from its left
edge there, and with the overlay it resizes from every edge on GNOME on
Wayland and under openbox. Closing it means dropping the overlay and drawing
the window controls in the page, which bunki#102 tracks; the first version's walk weighs the gap, since Ubuntu's default session is Wayland.

## Navigation and permissions

Each window stays on bunki-core's origin (`desktop/src/main/navigation.ts`,
also tested under plain Node): page content can't navigate it anywhere else,
an outside `http:` or `https:` link goes to the default browser, and a
`window.open` is always refused. Only a refused `window.open` of bunki-core's
exact origin, path `/`, no fragment and at most a `workspace` query
(`ownWindowAddress`) makes main open a window itself, with the same locks, or
bring forward the one already on that workspace; nothing at bunki-core's
origin goes to the browser. Every permission request and check is denied but one:
bunki-core's own page may write text to the clipboard
(`clipboard-sanitized-write`, `permissionGranted` in navigation.ts), which
the hand-off notice's Copy needs.

## The bridge and notifications

A window showing bunki-core's page has a
sandboxed preload (`desktop/src/preload/`, built to `dist/preload.js`) that,
only on an `http:` page, exposes `window.bunki`: seven functions (`observe`,
`listed`, `onSelect`, `notifyLine`, `onNotifyLine`, `recheck`,
`githubSignIn`) and never the IPC, which `desktop/test/bridge.test.mjs` checks; that holds only while
every window is sandboxed, isolated and without Node, which
`desktop/test/webprefs.test.mjs` holds each `new BrowserWindow` in `src` to,
with planted cases. At the end of each
5-second wait cycle the page sends a snapshot of the needs its band drew
with a stop mark that can tell (`notifyBatch` in `ui/src/notify.ts`, each
with its read's time, raiser, title, body and the task a click selects), and
after each task list whose ids changed, those ids. Main takes a message only
from the main frame of a tracked window at bunki-core's origin, at most one
batch a second per window, and checks each field (a closed set, koto's
grammars, at most 200 needs, finite numbers), dropping a failing message
whole. Its rule, `NotifyState` in `desktop/src/shared/notify.ts` (pure,
tested under plain Node in `desktop/test/notify.test.mjs`, sharing
`testdata/notify/batches.json` with `ui/test/notifybatch.test.ts`), applies
observations in read order, ignores one older than 10 seconds, takes a
raiser's first observation as a baseline when bunki found it already there,
and otherwise notifies when a need becomes stopped-on: transitions within a
second make one notification naming the oldest (" and N more"), nothing
shows while a bunki window has the focus, at most one shows every 30
seconds, and title and body are stripped of control, invisible and markup
characters and cut at 100. A click brings forward the window that sent it
(else the one on that workspace, else a new one) and selects the session.
The first refusal turns notifications off until the app restarts, and the
band's last line then says "Notifications are off".

On macOS bunki also knows whether macOS shows its notifications.
`desktop/native/mac-notify.m` is a native part loaded into bunki's own
process (`desktop/src/main/macnotify.ts`), since macOS answers only bunki
itself about bunki. It has two calls, one that reads the state and one that
asks for the permission, and each answers later or never, so nothing waits on
it: a reading that takes over 2 seconds is gone on without.
`MacPermission` in `desktop/src/shared/permission.ts` (pure, tested in
`desktop/test/permission.test.mjs`) decides the rest:

- It reads when the first workspace page has listed its sessions, when a
  bunki window comes to the front and just before a notification, and asks
  only when macOS says it was never asked.
- While macOS's question is open a reading says refused, as after Don't
  Allow. So only the answer to bunki's own request, or a reading that says
  allowed, ends it. After five minutes with no answer the window stops saying
  macOS is asking; a later answer still counts.
- Its word goes to the page, which holds the sentences (`notifySentence` in
  `ui/src/notify.ts`). None says who turned notifications off, since bunki
  can't know.
- A due notification shows when allowed, is dropped when not, with nothing
  latched, and is kept while the question is open. After Allow the newest kept
  one of each session shows, under the rule above, if a read of the last 10
  seconds still found the session stopped on it.

Electron asks macOS for the permission itself the first time the app touches
its `Notification`, `isSupported()` included, and tells nobody the answer. So
`notifier.ts` isn't reached before macOS has said allowed, but for one case:
bunki can't tell macOS's state, because the native part didn't load or no
reading has said it yet. A reading is waited for two seconds. Then bunki works
as on Linux, latch included, and the window says it can't tell. macOS also
gives each notification its default sound, which Electron asks for.

## Links and menus

On Linux the app
points its own XDG_DATA_HOME and XDG_CACHE_HOME inside its config folder, so
it starts `xdg-open` itself, detached, with the launcher's values put back
(`browserEnv` in navigation.ts); macOS uses `shell.openExternal`. Electron's
default menu, with Reload and Toggle Developer Tools, is replaced: Linux has
none, macOS only the app, Edit and Window menus.

## Quitting

SIGTERM to the main process
(a logout, a shutdown, `kill`) quits the app as closing its last window
does: Electron's own handler for SIGTERM, SIGINT and SIGHUP calls the app's
quit, so `before-quit` and `will-quit` run, and the app adds no signal
handler of its own (Chromium's replaces Node's, so a `process.on` one never
runs); a second signal ends the app at once, and bunki-core then stops on
its closed standard input. When the app quits it closes
bunki-core's standard input and kills it only after 3.5 seconds
(`STOP_TIMEOUT_MS` in `desktop/src/main/core.ts`), longer than bunki-core's
own shutdown of at most 3 seconds (`ShutdownLimit` in
`core/internal/api/runs.go`). In that shutdown a task start or a send still
waiting on niwa (a send from the page, or a held message's delivery, whose
loop counts each retask in through `BeginRun`) gets 2 seconds (`RunGrace`,
beside it), whether the window closed or the app sent SIGTERM,
before bunki-core kills that niwa run's process group and waits up to half a
second for it (`KillWait` in `core/internal/niwarun/niwarun.go`), so no niwa
run outlives it; a send cut off that way is kept as a returned held message,
shown after the next start. A make or a retry in flight gets longer: niwa has
11 seconds to clean up (`MakeGrace`), and bunki-core stops within 12
(`MakeShutdownLimit`), sooner when niwa does. "Sooner" means niwa and every
process it started that holds its output: bunki-core reads that output to its
end and, once it has told niwa to stop, doesn't look for niwa's own exit. So a
process that ignores SIGTERM
and keeps the output open makes the quit take the whole 11 seconds, even when
niwa itself was done at once (measured with a stand-in: 11 seconds, where niwa
was done in 5 milliseconds), and is then killed with niwa's process group,
unless it left that group for a session of its own.
That cost is accepted: what still holds the output may still be cleaning up,
and ending the wait at niwa's own exit would cut it short. When niwa had
already ended by itself before the quit, such a process costs at most about 2.5
seconds. bunki-core prints `CleaningLine` on its standard output as the stop
begins, on every path where it waits for a make: told to stop, or its own
server failed, which stops it the same way but exits 1
(`TestFailedServerSaysNiwaIsCleaningUp`). A make or a retry asked for after the
stop began is refused with "bunki is stopping." (`makes.ErrStopping`). Only the
line makes the app wait longer, up to 12.5 seconds from it, or from the quit
when a failed server's line came first (`CLEANING_LINE` and
`MAKE_STOP_TIMEOUT_MS` in `core.ts`), and after half a second the app opens the
stopped-core page saying what it waits for; closing that window ends nothing,
and opening bunki again while the app waits opens it again, without lengthening
the wait. On macOS that arrives as Electron's `activate`, elsewhere as
`second-instance`; `onOpenedAgain` in `windows.ts` handles both. A second quit
(not a second signal, above) while bunki-core stops, before the line or after
it, waits for the same stop and can't end the app early (`holdQuits` in
`desktop/src/main/quit.ts`). It lengthens nothing, since the limits don't start
again, so a bunki-core that never answers is still killed at them. That holds
for an ordinary stop too: a second quit no longer ends the app before
bunki-core has stopped. Without the line the 3.5 seconds stand. An app that
dies during a make leaves bunki-core holding its data folder for that long.
Before it prints the line,
bunki-core also locks the folder's `cleaning` file (`Dir.Cleaning` in
`core/internal/appdata`), and holds that until it exits. A bunki-core refused at
`lock` looks at that lock: when it's held it ends with `ErrCleaning`, which the
app knows by its text (`FINISHING_ERROR` in `core.ts`) and shows as "bunki is
still cleaning up". When it isn't, `lock` is tried once more, since the earlier
one may just have gone, and only then is the folder said to be in use. The lock
is the record, not the file, so a killed bunki-core leaves nothing that could
mislead a later start. A second start in the moment between the stop signal and
that lock, or beside one still stopping an ordinary start or send (up to 3 seconds), still reads that the
folder is in use. Tests on both sides
hold the line and the limits together (`TestMakeStopLimits` and
`desktop/test/core.test.mjs`). The koto reads in flight are cancelled and
waited for in the same shutdown: the cancel kills each koto's process group
and `kotorun` stops waiting for it soon after, well inside `ShutdownLimit`,
so no koto run outlives bunki-core either. The server's drain closes at
once every connection that hasn't sent a request yet, such as a spare one
Go's HTTP client dialed or a browser's preconnect (`unusedConns` in
`core/internal/api/conns.go`): net/http's Shutdown counts one as busy until
it's 5 seconds old, past `ShutdownLimit`, so a stop with one open used to
exit 1 (bunki#182). `TestStopUnusedConn` and `TestStopWhilePolling` in
`core/cmd/bunki-core/shutdown_test.go` cover it. The task-list and lineage reads,
which run niwa apart from the request that asked, end with the server's
context, and the shutdown waits for them too (`Server.WaitReads` in
`core/internal/api/niwareads.go`), beside the drain and under the same
`ShutdownLimit`: each ends within `KillWait` once its niwa's process group
is killed, so bunki-core never exits before that kill is sent, even with no
page request open (bunki#59; `TestEndToEndExitWithStdinEndsTheListingNiwa`
stops the built binary 40 times on one scheduler thread to check it). A bunki-core the app has to kill
runs none of that, so the kill (`killCore` in `desktop/src/main/core.ts`, used
at the stop, the start limit and a first line that isn't the address) first
stops bunki-core with SIGSTOP, lists with `ps` its children that lead their
own process group, each niwa and koto run, sends each group SIGKILL and
only then kills bunki-core; the list read is limited to 250 milliseconds
(`GROUP_READ_TIMEOUT_MS`), and one that fails kills bunki-core alone. The
four numbers and that read fit inside the 5 seconds the PRD gives a
quit to end every bunki process, with 1.25 seconds left for the app's own
exit, which `npm test` checks. Only a quit during a make or a retry may take
longer. Change the four numbers together, and
`stopTimeout` in `core/cmd/bunki-core/e2e_test.go` with them.

## The runtime's fuses

The packaged
runtime's fuses (`electronFuses` in `electron-builder.yml`) turn off
`ELECTRON_RUN_AS_NODE`, `NODE_OPTIONS` and the `--inspect` arguments and load
the app only from its checked `app.asar`; `scripts/check-fuses.mjs` reads them
back for both package checks.
